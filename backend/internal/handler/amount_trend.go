package handler

import (
	"io"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

// ==================== 成交分析 · 近 30 日趋势 ====================
//
// 双轴图数据：
//   - 柱状图：近 30 个交易日 A 股总成交额（沪 + 深 + 北，万亿元）
//   - 折线：上证指数收盘点位
//   - 虚线：30 日平均成交额
//
// 数据源：Tushare index_daily（000001.SH / 399106.SZ / 899050.BJ）+ moneyflow。
// 沪深成交额使用全市场指数（上证综指 / 深证综指），京市用北证 50 代理，合计与
// 看板「三市总成交额」口径一致（2026-12-02 实测 1.835 万亿）。

const amountTrendCacheTTL = 5 * time.Minute

type amountTrendPoint struct {
	Date       string  `json:"date"`        // YYYYMMDD
	Amount     float64 `json:"amount"`      // 万亿元
	IndexClose float64 `json:"index_close"` // 上证指数收盘
}

type amountTrendResp struct {
	TradeDate       string             `json:"trade_date"`
	Days            int                `json:"days"` // 视图窗口（7 / 30）
	Points          []amountTrendPoint `json:"points"`
	TodayAmount     float64            `json:"today_amount"`
	YesterdayAmount float64            `json:"yesterday_amount"`
	AvgAmount       float64            `json:"avg_amount"`
	MainNet         float64            `json:"main_net"` // 沪深主力净流入（亿元）
	Source          string             `json:"source"`
}

var (
	amountTrendMu    sync.Mutex
	amountTrendCache = map[string]*amountTrendResp{}
	amountTrendStamp = map[string]time.Time{}
)

// atIndexDaily 拉取单个指数区间的日线收盘 / 成交额（千元）
func atIndexDaily(code, startDate, endDate string) (map[string]float64, map[string]float64) {
	resp, err := callTushareAPI("index_daily", map[string]string{
		"ts_code":    code,
		"start_date": startDate,
		"end_date":   endDate,
	}, "trade_date,close,amount")
	if err != nil {
		log.Printf("[AmountTrend] index_daily %s error: %v", code, err)
		return nil, nil
	}
	closeMap := map[string]float64{}
	amountMap := map[string]float64{}
	for _, row := range tushareDataToMap(resp) {
		d := tsString(row, "trade_date")
		if d == "" {
			continue
		}
		closeMap[d] = tsFloat(row, "close")
		amountMap[d] = tsFloat(row, "amount")
	}
	return closeMap, amountMap
}

// atMainNet 沪深两市主力净流入（亿元）：（大单 + 超大单买入）-（大单 + 超大单卖出）
func atMainNet(tradeDate string) float64 {
	resp, err := callTushareAPI("moneyflow", map[string]string{
		"trade_date": tradeDate,
	}, "ts_code,buy_lg_amount,sell_lg_amount,buy_elg_amount,sell_elg_amount")
	if err != nil {
		log.Printf("[AmountTrend] moneyflow(%s) error: %v", tradeDate, err)
		return 0
	}
	total := 0.0
	for _, row := range tushareDataToMap(resp) {
		code := tsString(row, "ts_code")
		// 与东方财富「主力净流入」口径一致：仅沪深两市，不含北交所
		if !(len(code) > 3 && (code[len(code)-3:] == ".SH" || code[len(code)-3:] == ".SZ")) {
			continue
		}
		buy := tsFloat(row, "buy_lg_amount") + tsFloat(row, "buy_elg_amount")
		sell := tsFloat(row, "sell_lg_amount") + tsFloat(row, "sell_elg_amount")
		total += buy - sell // 万元
	}
	return math.Round(total/1e4*100) / 100 // 亿元
}

// atTencentBJAmount 北证50 当日成交额（亿元），仅当日盘中/收盘后实时有效
func atTencentBJAmount() float64 {
	resp, err := rtHTTPClient.Get("http://qt.gtimg.cn/q=bj899050")
	if err != nil {
		log.Printf("[AmountTrend] tencent bj899050 error: %v", err)
		return 0
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(body), "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "v_bj899050") {
			continue
		}
		eq := strings.Index(s, "=")
		if eq < 0 {
			return 0
		}
		f := strings.Split(strings.Trim(s[eq+1:], "\";"), "~")
		// 37 成交额(万元)
		if len(f) < 38 {
			return 0
		}
		return rtAtof(f[37]) / 1e4 // 万元 -> 亿元
	}
	return 0
}

// atTencentDayPoint Tushare index_daily 当日日线尚未入库（一般 17:00 后才更新）时，
// 用腾讯分时补齐一个日数据点，避免「近N日」图缺当天。
// 只在收盘后（15:00 及以后）补点：盘中不画当日柱子，避免出现逐步长高的半根柱。
//
// 口径校验：腾讯 sh000001 / sz399001 的 15:00 累计成交额等于全市场成交额，
// 与 Tushare 000001.SH / 399106.SZ 的 amount 完全一致（2026-12-03 实测 7287.20 / 8995.50 亿）。
// 京市：Tushare 899050.BJ → 腾讯北证50实时成交额 → 按最近一日京市占沪深比例折算。
func atTencentDayPoint(sh, sz *tencentDaySeries, date string, bjAmount, shAmount, szAmount map[string]float64) *amountTrendPoint {
	if sh == nil || sz == nil {
		return nil
	}
	shDay, szDay := sh.Cum[date], sz.Cum[date]
	if len(shDay) == 0 || len(szDay) == 0 {
		return nil
	}
	cst := time.FixedZone("CST", 8*3600)
	now := time.Now().In(cst)
	if now.Format("1504") < "1500" {
		return nil // 未收盘不补点
	}
	shAmt, ok1 := shDay["1500"]
	szAmt, ok2 := szDay["1500"]
	if !ok1 || !ok2 || shAmt <= 0 || szAmt <= 0 {
		return nil
	}
	hsYi := (shAmt + szAmt) / 1e8

	bjYi := bjAmount[date] / 1e5 // 千元 -> 亿元
	if bjYi <= 0 && date == time.Now().In(cst).Format("20060102") {
		bjYi = atTencentBJAmount()
	}
	if bjYi <= 0 {
		// 京市日线同样可能未入库：按最近一个交易日 京市/沪深 占比折算
		candidates := make([]string, 0, len(bjAmount))
		for d, v := range bjAmount {
			if d < date && v > 0 {
				candidates = append(candidates, d)
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(candidates)))
		for _, d := range candidates {
			base := (shAmount[d] + szAmount[d]) / 1e5
			if base > 0 {
				bjYi = hsYi * (bjAmount[d] / 1e5) / base
				break
			}
		}
	}

	amount := math.Round((hsYi+bjYi)/1e4*10000) / 10000
	return &amountTrendPoint{
		Date:       date,
		Amount:     amount,
		IndexClose: math.Round(sh.Close[date]*100) / 100,
	}
}

// GetAmountTrend 成交分析-近 N 日（7 / 30）：每日成交额柱 + 上证指数折线 + N 日均额
func (h *Handler) GetAmountTrend(c *gin.Context) {
	reqDate := normTradeDate(c.DefaultQuery("trade_date", ""))
	refresh := c.DefaultQuery("refresh", "false") == "true"
	if reqDate == "" {
		reqDate = time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102")
	}
	// 视图窗口：近30日 / 近7日
	days := 30
	if v, err := strconv.Atoi(c.DefaultQuery("days", "30")); err == nil && v > 0 {
		days = v
	}
	if days > 60 {
		days = 60
	}

	cacheKey := reqDate + "|" + strconv.Itoa(days)
	if !refresh {
		amountTrendMu.Lock()
		if cached, ok := amountTrendCache[cacheKey]; ok && time.Since(amountTrendStamp[cacheKey]) < amountTrendCacheTTL {
			amountTrendMu.Unlock()
			response.Success(c, cached)
			return
		}
		amountTrendMu.Unlock()
	}

	// 多取 90 个自然日，保证覆盖 30 个交易日
	t, err := time.Parse("20060102", reqDate)
	if err != nil {
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Days: days, Points: []amountTrendPoint{}, Source: "invalid_date"})
		return
	}
	startDate := t.AddDate(0, 0, -90).Format("20060102")

	shClose, shAmount := atIndexDaily("000001.SH", startDate, reqDate)
	_, szAmount := atIndexDaily("399106.SZ", startDate, reqDate)
	_, bjAmount := atIndexDaily("899050.BJ", startDate, reqDate)
	if len(shAmount) == 0 || len(szAmount) == 0 {
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Days: days, Points: []amountTrendPoint{}, Source: "unavailable"})
		return
	}

	dates := make([]string, 0, len(shAmount))
	for d := range shAmount {
		if _, ok := szAmount[d]; ok && d <= reqDate {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)
	if len(dates) > days {
		dates = dates[len(dates)-days:]
	}
	points := make([]amountTrendPoint, 0, len(dates))
	for _, d := range dates {
		// 千元 -> 万亿元；北交所缺失按 0 计（占比很小）
		amount := (shAmount[d] + szAmount[d] + bjAmount[d]) / 1e9
		points = append(points, amountTrendPoint{
			Date:       d,
			Amount:     math.Round(amount*10000) / 10000,
			IndexClose: math.Round(shClose[d]*100) / 100,
		})
	}
	if len(points) == 0 {
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Points: []amountTrendPoint{}, Source: "unavailable"})
		return
	}

	// Tushare index_daily 当日日线一般 17:00 后才入库：收盘后到入库前这段空档，
	// 用腾讯分时补齐当日数据点，避免「近30日」图停在昨天。
	lastDate := points[len(points)-1].Date
	if lastDate < reqDate {
		shT := fetchTencentDaySeries("sh000001")
		szT := fetchTencentDaySeries("sz399001")
		if shT != nil && szT != nil {
			for _, d := range shT.Days { // 新 -> 旧
				if d > reqDate || d <= lastDate {
					continue
				}
				if p := atTencentDayPoint(shT, szT, d, bjAmount, shAmount, szAmount); p != nil {
					points = append(points, *p)
					lastDate = d
					log.Printf("[AmountTrend] 补当日点 %s = %.4f 万亿（腾讯分时）", d, p.Amount)
				}
				break
			}
		}
	}
	if len(points) > days {
		points = points[len(points)-days:]
	}

	sum := 0.0
	for _, p := range points {
		sum += p.Amount
	}

	last := points[len(points)-1]
	todayAmount := last.Amount
	yesterdayAmount := 0.0
	if len(points) >= 2 {
		yesterdayAmount = points[len(points)-2].Amount
	}
	avgAmount := sum / float64(len(points))

	resp := &amountTrendResp{
		TradeDate:       formatTradeDateForDisplay(last.Date),
		Days:            days,
		Points:          points,
		TodayAmount:     math.Round(todayAmount*10000) / 10000,
		YesterdayAmount: math.Round(yesterdayAmount*10000) / 10000,
		AvgAmount:       math.Round(avgAmount*10000) / 10000,
		MainNet:         atMainNet(last.Date),
		Source:          "tushare_index_daily+moneyflow",
	}

	amountTrendMu.Lock()
	amountTrendCache[cacheKey] = resp
	amountTrendStamp[cacheKey] = time.Now()
	amountTrendMu.Unlock()

	response.Success(c, resp)
}
