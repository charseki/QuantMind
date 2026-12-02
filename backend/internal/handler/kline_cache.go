package handler

// kline_cache.go —— 大雄精选（/data/*）的「盘中实时 / 盘后读库」缓存层
//
// 规则（机主要求）：
//   - 盘中（交易日 09:15–15:05）：一律走实时源（腾讯 → 新浪），不读库；
//   - 盘后（收盘后 / 非交易日）：优先读数据库，只有库里没有才回源抓取并落库；
//   - 每天 15:05 由后台任务把大雄精选所有股票的日/周/月K、当日分时、收盘快照写入库，
//     这样盘后第一次打开页面就走数据库，不再打数据源 API。
//
// 复用表：k_line_data（period = day/week/month/1m）、stock_quotes。

import (
	"fmt"
	"log"
	"strings"
	"time"

	"quantmind/internal/model"
	"quantmind/internal/repository"
)

// inTradingSession 交易日 09:15–15:05（CST）视为盘中。
func inTradingSession() bool {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(loc)
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false
	}
	hm := now.Format("1504")
	return hm >= "0915" && hm <= "1505"
}

// eodDateKey 返回当前应该读写的交易日（YYYY-MM-DD）。非交易日取最近一个工作日。
func eodDateKey() string {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	if loc == nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(loc)
	// 交易日但在 09:15 之前：仍然看上一交易日
	for i := 0; i < 10; i++ {
		d := now.AddDate(0, 0, -i)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		if i == 0 && now.Format("1504") < "0915" {
			continue
		}
		return d.Format("2006-01-02")
	}
	return now.Format("2006-01-02")
}

// ---------- K 线缓存（k_line_data） ----------

func klineRowsFromDB(code, period string, limit int) []map[string]interface{} {
	if limit <= 0 {
		limit = 120
	}
	var rows []model.KLineData
	repository.DB.Where("code = ? AND period = ?", code, period).
		Order("trade_date desc").Limit(limit).Find(&rows)
	if len(rows) == 0 {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- { // 转成升序
		r := rows[i]
		var prev float64
		out = append(out, map[string]interface{}{
			"date": r.TradeDate, "open": r.Open, "close": r.Close,
			"high": r.High, "low": r.Low, "volume": r.Volume,
			"amount": r.Amount, "change_pct": prev,
		})
	}
	// 补 change_pct
	for i := range out {
		if i == 0 {
			out[i]["change_pct"] = 0.0
			continue
		}
		prevClose := rtAtof(fmt.Sprint(out[i-1]["close"]))
		cur := rtAtof(fmt.Sprint(out[i]["close"]))
		if prevClose > 0 {
			out[i]["change_pct"] = rtRound2((cur - prevClose) / prevClose * 100)
		}
	}
	return out
}

func saveKlineRowsToDB(code, period string, klines []map[string]interface{}) {
	if len(klines) == 0 {
		return
	}
	// 只写「库里还没有的」+「最后一根（当天可能被修正）」，
	// 避免每天把 400 根历史 K 线全量重插。
	var maxDate string
	repository.DB.Raw("SELECT COALESCE(MAX(trade_date),'') FROM k_line_data WHERE code = ? AND period = ?", code, period).Scan(&maxDate)

	rows := make([]model.KLineData, 0, len(klines))
	for _, k := range klines {
		date := fmt.Sprint(k["date"])
		if date == "" {
			continue
		}
		if maxDate != "" && date < maxDate {
			continue
		}
		rows = append(rows, model.KLineData{
			Code: code, Period: period, TradeDate: date,
			Open:  rtAtof(fmt.Sprint(k["open"])),
			Close: rtAtof(fmt.Sprint(k["close"])),
			High:  rtAtof(fmt.Sprint(k["high"])),
			Low:   rtAtof(fmt.Sprint(k["low"])),
			Volume: rtAtof(fmt.Sprint(k["volume"])),
			Amount: rtAtof(fmt.Sprint(k["amount"])),
		})
	}
	if len(rows) == 0 {
		return
	}
	// 同 code+period+date 覆盖写
	tx := repository.DB.Begin()
	if tx.Error != nil {
		return
	}
	for _, r := range rows {
		tx.Where("code = ? AND period = ? AND trade_date = ?", r.Code, r.Period, r.TradeDate).
			Delete(&model.KLineData{})
	}
	if err := tx.CreateInBatches(&rows, 200).Error; err != nil {
		tx.Rollback()
		log.Printf("[KlineCache] 写入失败 %s/%s: %v", code, period, err)
		return
	}
	tx.Commit()
}

// ---------- 分时缓存（k_line_data, period=1m） ----------

func minuteRowsFromDB(code, dateKey string) []map[string]interface{} {
	var rows []model.KLineData
	repository.DB.Where("code = ? AND period = ? AND trade_date LIKE ?", code, "1m", dateKey+" %").
		Order("trade_date asc").Find(&rows)
	if len(rows) == 0 {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		parts := strings.SplitN(r.TradeDate, " ", 2)
		clock := ""
		if len(parts) == 2 {
			clock = parts[1]
		}
		out = append(out, map[string]interface{}{
			"time": clock, "price": r.Close, "avg_price": r.Open,
			"volume": r.Volume, "amount": r.Amount,
		})
	}
	return out
}

func saveMinuteRowsToDB(code, dateKey string, minutes []map[string]interface{}) {
	if len(minutes) == 0 {
		return
	}
	rows := make([]model.KLineData, 0, len(minutes))
	for _, m := range minutes {
		clock := fmt.Sprint(m["time"])
		if clock == "" {
			continue
		}
		rows = append(rows, model.KLineData{
			Code: code, Period: "1m", TradeDate: dateKey + " " + clock,
			Open:  rtAtof(fmt.Sprint(m["avg_price"])),
			Close: rtAtof(fmt.Sprint(m["price"])),
			High:  rtAtof(fmt.Sprint(m["price"])),
			Low:   rtAtof(fmt.Sprint(m["price"])),
			Volume: rtAtof(fmt.Sprint(m["volume"])),
			Amount: rtAtof(fmt.Sprint(m["amount"])),
		})
	}
	if len(rows) == 0 {
		return
	}
	tx := repository.DB.Begin()
	if tx.Error != nil {
		return
	}
	tx.Where("code = ? AND period = ? AND trade_date LIKE ?", code, "1m", dateKey+" %").Delete(&model.KLineData{})
	if err := tx.CreateInBatches(&rows, 500).Error; err != nil {
		tx.Rollback()
		log.Printf("[MinuteCache] 写入失败 %s: %v", code, err)
		return
	}
	tx.Commit()
}

// ---------- 收盘快照（stock_quotes） ----------

func quoteRowFromDB(code, dateKey string) map[string]interface{} {
	var q model.StockQuote
	if err := repository.DB.Where("code = ? AND trade_date = ?", code, dateKey).
		Order("id desc").First(&q).Error; err != nil {
		return nil
	}
	return map[string]interface{}{
		"code": q.Code, "name": q.Name, "price": q.Price,
		"pre_close": q.PreClose, "open": q.Open,
		"high": q.High, "low": q.Low,
		"volume": q.Volume, "amount": q.Amount,
		"change_amt": q.Change, "change_pct": q.ChangePct,
		"turnover_rate": q.Turnover,
	}
}

func saveQuoteRow(q *model.StockQuote, dateKey string) {
	if q == nil || q.Code == "" {
		return
	}
	q.TradeDate = dateKey
	q.Source = "tencent"
	repository.DB.Where("code = ? AND trade_date = ?", q.Code, dateKey).Delete(&model.StockQuote{})
	repository.DB.Create(q)
}

// ---------- 盘后定时落库 ----------

// StartXiaofanEODCache 每个交易日 15:05 把大雄精选所有股票的日/周/月K、当日分时、收盘快照落库。
func StartXiaofanEODCache() {
	go func() {
		log.Println("[XiaofanCache] 盘后落库任务已启动 - 交易日 15:05 自动执行")
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		lastRunKey := ""
		for range ticker.C {
			loc, _ := time.LoadLocation("Asia/Shanghai")
			now := time.Now().In(loc)
			if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
				continue
			}
			if now.Format("1504") != "1505" {
				continue
			}
			if !isTradingDayNow() {
				continue
			}
			key := now.Format("20060102")
			if lastRunKey == key {
				continue
			}
			lastRunKey = key
			go warmXiaofanEOD()
		}
	}()
}

// warmXiaofanEOD 拉取并落库大雄精选股票（失败不影响其它股票）。
func warmXiaofanEOD() {
	var codes []string
	repository.DB.Raw("SELECT DISTINCT code FROM xiaofan_stocks").Scan(&codes)
	if len(codes) == 0 {
		log.Println("[XiaofanCache] 没有大雄精选股票，跳过")
		return
	}
	dateKey := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	saved := 0
	for _, code := range codes {
		for _, period := range []string{"day", "week", "month"} {
			if kl, err := tcFetchKlineNoCache(code, period, 400); err == nil {
				saveKlineRowsToDB(code, period, kl)
				saved++
			} else {
				log.Printf("[XiaofanCache] %s/%s K线落库失败: %v", code, period, err)
			}
		}
		if mins, err := tcFetchMinuteToday(code); err == nil {
			saveMinuteRowsToDB(code, dateKey, mins)
		}
		if quotes := tcFetchQuoteModels([]string{code}); len(quotes) > 0 {
			if q, ok := quotes[code]; ok {
				saveQuoteRow(q, dateKey)
			}
		}
	}
	log.Printf("[XiaofanCache] 盘后落库完成：%d 只股票，%d 条 K 线批次", len(codes), saved)
}
