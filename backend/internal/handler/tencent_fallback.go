package handler

// tencent_fallback.go —— 腾讯财经兜底数据源（2026-12-02 新增）
//
// 背景（本机实测）：东财 push2.eastmoney.com 与 push2his.eastmoney.com 已经
// 完全不可达（RemoteDisconnected / EOF，重试无用），凡是只挂这两个域名的
// 接口都会返回空或 500。腾讯的
//   - qt.gtimg.cn            批量实时行情（700 只/请求，0.1~0.3s）
//   - web.ifzq.gtimg.cn      日/周/月 K 线（fqkline）、五日分时（day/query）
// 从宿主机和 backend 容器内都稳定可用，统一在这里做兜底。
//
// 注意：腾讯返回 GBK，中文名会乱码 —— 名称一律从 ts_stock_basics 取
// （stockNameFromDB / rtLoadUniverse），这里只解析 ASCII 数值字段。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"quantmind/internal/model"
	"quantmind/internal/repository"

	"github.com/gin-gonic/gin"
)

const tcHTTPTimeout = 12 * time.Second

// tcSymbol 600519 -> sh600519 / 000001 -> sz000001 / 830799 -> bj830799，
// 也接受 600519.SH、sh600519 这类写法。
func tcSymbol(code string) string {
	s := strings.TrimSpace(strings.ToLower(code))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "sh") || strings.HasPrefix(s, "sz") || strings.HasPrefix(s, "bj") {
		return s
	}
	if i := strings.Index(s, "."); i > 0 {
		num, suf := s[:i], strings.ToUpper(s[i+1:])
		switch suf {
		case "SH":
			return "sh" + num
		case "SZ":
			return "sz" + num
		case "BJ":
			return "bj" + num
		}
	}
	if len(s) == 6 {
		switch {
		case strings.HasPrefix(s, "6"):
			return "sh" + s
		case strings.HasPrefix(s, "0"), strings.HasPrefix(s, "3"):
			return "sz" + s
		case strings.HasPrefix(s, "4"), strings.HasPrefix(s, "8"), strings.HasPrefix(s, "9"):
			return "bj" + s
		}
	}
	return ""
}

// tcPeriod 把 101/102/103、daily/weekly/monthly 统一成 day/week/month。
func tcPeriod(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "week", "weekly", "102", "w":
		return "week"
	case "month", "monthly", "103", "m":
		return "month"
	default:
		return "day"
	}
}

// tcGet 带 Referer/UA、禁用 gzip（与腾讯/新浪大请求下的老问题保持一致的客户端配置）。
// 腾讯域名偶发 DNS 抖动（Name or service not known），失败重试 3 次。
func tcGet(rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), tcHTTPTimeout)
		req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		req.Header.Set("Referer", "https://gu.qq.com/")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0")
		resp, err := rtHTTPClient.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != 200 {
			lastErr = fmt.Errorf("http %d", resp.StatusCode)
			continue
		}
		if isHTMLResponse(body) {
			lastErr = fmt.Errorf("返回HTML")
			continue
		}
		return body, nil
	}
	return nil, lastErr
}

// tcFetchKline 取日/周/月前复权 K 线，返回按日期升序的
// [{date, open, close, high, low, volume(手), amount(元), change_pct}]。
// 数据源顺序：腾讯 fqkline（多域名轮询）→ 新浪 getKLineData（日线，周/月聚合）。
// 腾讯 fqkline 在请求量大时会返回 501 反爬挑战页，所以域名轮询 + 新浪兜底 + 10 分钟缓存。
func tcFetchKline(code, period string, count int) ([]map[string]interface{}, error) {
	sym := tcSymbol(code)
	if sym == "" {
		return nil, fmt.Errorf("无法识别股票代码 %s", code)
	}
	if count <= 0 || count > 800 {
		count = 120
	}
	p := tcPeriod(period)

	// 10 分钟内存缓存：大雄精选一次进入会并发请求几十条 K 线，缓存能显著降噪
	cacheKey := fmt.Sprintf("%s|%s|%d", sym, p, count)
	tcKlineMu.Lock()
	if v, ok := tcKlineCache[cacheKey]; ok && time.Since(v.at) < tcKlineTTL {
		data := v.data
		tcKlineMu.Unlock()
		return data, nil
	}
	tcKlineMu.Unlock()

	klines, err := tcFetchKlineNoCache(code, period, count)
	if err != nil {
		return nil, err
	}

	tcKlineMu.Lock()
	tcKlineCache[cacheKey] = tcKlineEntry{at: time.Now(), data: klines}
	tcKlineMu.Unlock()
	return klines, nil
}

// tcFetchKlineNoCache 不走内存缓存，直接回源（盘后落库任务用，避免拿到盘前/盘中缓存）。
func tcFetchKlineNoCache(code, period string, count int) ([]map[string]interface{}, error) {
	sym := tcSymbol(code)
	if sym == "" {
		return nil, fmt.Errorf("无法识别股票代码 %s", code)
	}
	if count <= 0 || count > 800 {
		count = 120
	}
	p := tcPeriod(period)

	var klines []map[string]interface{}
	var lastErr error

	// 1) 腾讯 fqkline，多个镜像域名轮询（web.ifzq 会返回 501 反爬页）
	hosts := []string{
		"https://ifzq.gtimg.cn/appstock/app/fqkline/get?param=%s,%s,,,%d,qfq",
		"https://proxy.finance.qq.com/ifzqgtimg/appstock/app/fqkline/get?param=%s,%s,,,%d,qfq",
		"https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=%s,%s,,,%d,qfq",
	}
	for _, h := range hosts {
		body, err := tcGet(fmt.Sprintf(h, sym, p, count))
		if err != nil {
			lastErr = err
			continue
		}
		rows, err := tcParseFqkline(body, sym, p)
		if err != nil {
			lastErr = err
			continue
		}
		klines = tcBuildKlines(rows)
		if len(klines) > 0 {
			break
		}
	}

	// 2) 新浪日线（周/月由日线聚合）
	if len(klines) == 0 {
		sinaKlines, err := sinaFetchKline(sym, p, count)
		if err != nil {
			lastErr = err
		} else {
			klines = sinaKlines
		}
	}

	if len(klines) == 0 {
		if lastErr == nil {
			lastErr = fmt.Errorf("腾讯与新浪均无数据")
		}
		return nil, fmt.Errorf("K线获取失败(%s,%s): %v", sym, p, lastErr)
	}

	sort.SliceStable(klines, func(i, j int) bool {
		return fmt.Sprint(klines[i]["date"]) < fmt.Sprint(klines[j]["date"])
	})
	return klines, nil
}

var (
	tcKlineMu    sync.Mutex
	tcKlineTTL   = 10 * time.Minute
	tcKlineCache = map[string]tcKlineEntry{}
)

type tcKlineEntry struct {
	at   time.Time
	data []map[string]interface{}
}

// tcParseFqkline 解析腾讯 fqkline 的 data.<sym> 节点，返回原始行 [日期,开,收,高,低,量]。
func tcParseFqkline(body []byte, sym, p string) ([][]string, error) {
	var raw struct {
		Code int                        `json:"code"`
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("腾讯K线JSON解析失败: %v", err)
	}
	nodeRaw, ok := raw.Data[sym]
	if !ok {
		return nil, fmt.Errorf("腾讯K线缺少 %s 节点", sym)
	}
	var node map[string]json.RawMessage
	if err := json.Unmarshal(nodeRaw, &node); err != nil {
		return nil, fmt.Errorf("腾讯K线节点解析失败: %v", err)
	}
	var rows [][]string
	for _, key := range []string{"qfq" + p, p} {
		if v, ok := node[key]; ok {
			_ = json.Unmarshal(v, &rows)
			if len(rows) > 0 {
				break
			}
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("腾讯K线为空(%s,%s)", sym, p)
	}
	return rows, nil
}

// tcBuildKlines 把 [日期,开,收,高,低,量(手)] 行转成统一结构。
func tcBuildKlines(rows [][]string) []map[string]interface{} {
	klines := make([]map[string]interface{}, 0, len(rows))
	var prevClose float64
	for _, row := range rows {
		if len(row) < 6 {
			continue
		}
		open := rtAtof(row[1])
		closeP := rtAtof(row[2])
		high := rtAtof(row[3])
		low := rtAtof(row[4])
		vol := rtAtof(row[5]) // 手
		if closeP <= 0 {
			continue
		}
		k := map[string]interface{}{
			"date":   row[0],
			"open":   open,
			"close":  closeP,
			"high":   high,
			"low":    low,
			"volume": vol,
			"amount": rtRound2(vol * 100 * closeP),
		}
		if prevClose > 0 {
			k["change_pct"] = rtRound2((closeP - prevClose) / prevClose * 100)
		} else {
			k["change_pct"] = 0.0
		}
		prevClose = closeP
		klines = append(klines, k)
	}
	return klines
}

// sinaFetchKline 新浪日 K（scale=240），周/月由日线聚合。
func sinaFetchKline(sym, period string, count int) ([]map[string]interface{}, error) {
	datalen := count
	switch period {
	case "week":
		datalen = count * 7
	case "month":
		datalen = count * 25
	}
	if datalen > 2000 {
		datalen = 2000
	}
	url := fmt.Sprintf("https://money.finance.sina.com.cn/quotes_service/api/json_v2.php/CN_MarketData.getKLineData?symbol=%s&scale=240&ma=no&datalen=%d", sym, datalen)

	var lastErr error
	var body []byte
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 300 * time.Millisecond)
		}
		b, err := tcGet(url)
		if err == nil && len(b) > 0 {
			body = b
			break
		}
		lastErr = err
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("新浪K线请求失败: %v", lastErr)
	}

	var rows []struct {
		Day    string `json:"day"`
		Open   string `json:"open"`
		High   string `json:"high"`
		Low    string `json:"low"`
		Close  string `json:"close"`
		Volume string `json:"volume"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("新浪K线解析失败: %v", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("新浪K线为空(%s)", sym)
	}

	daily := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		closeP := rtAtof(r.Close)
		if closeP <= 0 {
			continue
		}
		vol := rtAtof(r.Volume) / 100 // 股 -> 手
		daily = append(daily, map[string]interface{}{
			"date":   r.Day,
			"open":   rtAtof(r.Open),
			"close":  closeP,
			"high":   rtAtof(r.High),
			"low":    rtAtof(r.Low),
			"volume": vol,
			"amount": rtRound2(vol * 100 * closeP),
		})
	}
	if len(daily) == 0 {
		return nil, fmt.Errorf("新浪K线无可解析数据(%s)", sym)
	}
	sort.SliceStable(daily, func(i, j int) bool {
		return fmt.Sprint(daily[i]["date"]) < fmt.Sprint(daily[j]["date"])
	})

	if period == "day" {
		return tcTail(daily, count), nil
	}

	// 按周/月聚合
	agg := map[string]map[string]interface{}{}
	order := []string{}
	for _, d := range daily {
		ds := fmt.Sprint(d["date"]) // 2026-12-02
		t, err := time.Parse("2006-01-02", ds)
		if err != nil {
			continue
		}
		var key string
		if period == "week" {
			y, w := t.ISOWeek()
			key = fmt.Sprintf("%04d-W%02d", y, w)
		} else {
			key = ds[:7]
		}
		cur, ok := agg[key]
		if !ok {
			agg[key] = map[string]interface{}{
				"date": ds, "open": d["open"], "close": d["close"],
				"high": d["high"], "low": d["low"],
				"volume": d["volume"], "amount": d["amount"],
			}
			order = append(order, key)
			continue
		}
		cur["date"] = ds
		cur["close"] = d["close"]
		if rtAtof(fmt.Sprint(d["high"])) > rtAtof(fmt.Sprint(cur["high"])) {
			cur["high"] = d["high"]
		}
		if rtAtof(fmt.Sprint(d["low"])) < rtAtof(fmt.Sprint(cur["low"])) {
			cur["low"] = d["low"]
		}
		cur["volume"] = rtAtof(fmt.Sprint(cur["volume"])) + rtAtof(fmt.Sprint(d["volume"]))
		cur["amount"] = rtAtof(fmt.Sprint(cur["amount"])) + rtAtof(fmt.Sprint(d["amount"]))
	}
	out := make([]map[string]interface{}, 0, len(order))
	for _, k := range order {
		out = append(out, agg[k])
	}
	// 补 change_pct
	var prev float64
	for _, k := range out {
		c := rtAtof(fmt.Sprint(k["close"]))
		if prev > 0 {
			k["change_pct"] = rtRound2((c - prev) / prev * 100)
		} else {
			k["change_pct"] = 0.0
		}
		prev = c
	}
	return tcTail(out, count), nil
}

func tcTail(rows []map[string]interface{}, n int) []map[string]interface{} {
	if n > 0 && len(rows) > n {
		return rows[len(rows)-n:]
	}
	return rows
}

// tcFetchQuoteModels 腾讯批量实时报价（qt.gtimg.cn，700 只/批），返回按代码索引的 StockQuote。
// 名称统一取自 ts_stock_basics（腾讯返回 GBK，直接解析会乱码）。
func tcFetchQuoteModels(codes []string) map[string]*model.StockQuote {
	out := make(map[string]*model.StockQuote, len(codes))
	if len(codes) == 0 {
		return out
	}
	nameMap := map[string]string{}
	type nameRow struct {
		Symbol string
		Name   string
	}
	var nrows []nameRow
	repository.DB.Raw("SELECT symbol, name FROM ts_stock_basics WHERE symbol IN ?", codes).Scan(&nrows)
	for _, r := range nrows {
		nameMap[r.Symbol] = r.Name
	}

	const batch = 700
	for i := 0; i < len(codes); i += batch {
		j := i + batch
		if j > len(codes) {
			j = len(codes)
		}
		syms := make([]string, 0, j-i)
		for _, c := range codes[i:j] {
			if s := tcSymbol(c); s != "" {
				syms = append(syms, s)
			}
		}
		if len(syms) == 0 {
			continue
		}
		var body []byte
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			body, err = tcGet("http://qt.gtimg.cn/q=" + strings.Join(syms, ","))
			if err == nil && len(body) > 0 {
				break
			}
		}
		if err != nil {
			log.Printf("[TencentQuote] 批量报价失败: %v", err)
			continue
		}
		for _, line := range strings.Split(string(body), ";") {
			s := strings.TrimSpace(line)
			if !strings.HasPrefix(s, "v_") {
				continue
			}
			eq := strings.Index(s, "=")
			if eq < 0 {
				continue
			}
			sym := strings.TrimPrefix(s[:eq], "v_")
			f := strings.Split(strings.Trim(s[eq+1:], "\""), "~")
			if len(f) < 38 {
				continue
			}
			code := sym[2:]
			out[code] = &model.StockQuote{
				Code:      code,
				Name:      nameMap[code],
				Price:     rtAtof(f[3]),
				PreClose:  rtAtof(f[4]),
				Open:      rtAtof(f[5]),
				High:      rtAtof(f[33]),
				Low:       rtAtof(f[34]),
				Change:    rtAtof(f[31]),
				ChangePct: rtAtof(f[32]),
				Volume:    rtAtof(f[36]) * 100,   // 手 -> 股
				Amount:    rtAtof(f[37]) * 10000, // 万元 -> 元
			}
		}
	}
	return out
}

// tcFetchTrend5Day 五日分时（腾讯 day/query），输出结构与东财 trends2 一致：
// {code, name, pre_close, trends:[{time:"YYYY-MM-DD HH:MM", price, avg, volume, amount}]}
func tcFetchTrend5Day(code string) (gin.H, error) {
	sym := tcSymbol(code)
	if sym == "" {
		return nil, fmt.Errorf("无法识别股票代码 %s", code)
	}
	body, err := tcGet("https://web.ifzq.gtimg.cn/appstock/app/day/query?code=" + sym)
	if err != nil {
		return nil, fmt.Errorf("腾讯五日分时请求失败: %v", err)
	}

	var raw struct {
		Code int `json:"code"`
		Data map[string]struct {
			Data []struct {
				Date string   `json:"date"`
				Data []string `json:"data"`
				Prec string   `json:"prec"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("腾讯五日分时JSON解析失败: %v", err)
	}
	node, ok := raw.Data[sym]
	if !ok || len(node.Data) == 0 {
		return nil, fmt.Errorf("腾讯五日分时为空(%s)", sym)
	}

	// 腾讯按「最新在前」返回，转成升序
	days := node.Data
	sort.SliceStable(days, func(i, j int) bool { return days[i].Date < days[j].Date })

	preClose := rtAtof(days[0].Prec)
	trends := make([]gin.H, 0, 1200)
	for _, day := range days {
		d := day.Date
		if len(d) == 8 {
			d = d[:4] + "-" + d[4:6] + "-" + d[6:]
		}
		var prevVol, prevAmt float64
		for _, line := range day.Data {
			parts := strings.Fields(line)
			if len(parts) < 4 {
				continue
			}
			hhmm := parts[0]
			if len(hhmm) < 4 {
				continue
			}
			price := rtAtof(parts[1])
			if price <= 0 {
				continue
			}
			cumVol := rtAtof(parts[2]) // 手
			cumAmt := rtAtof(parts[3]) // 元
			vol := cumVol - prevVol
			if vol < 0 {
				vol = 0
			}
			amt := cumAmt - prevAmt
			if amt < 0 {
				amt = 0
			}
			prevVol, prevAmt = cumVol, cumAmt
			avg := 0.0
			if cumVol > 0 {
				avg = rtRound2(cumAmt / (cumVol * 100))
			}
			trends = append(trends, gin.H{
				"time":   d + " " + hhmm[:2] + ":" + hhmm[2:4],
				"price":  price,
				"avg":    avg,
				"volume": vol,
				"amount": rtRound2(amt),
			})
		}
	}
	if len(trends) == 0 {
		return nil, fmt.Errorf("腾讯五日分时无可解析数据(%s)", sym)
	}
	return gin.H{
		"code":      code,
		"name":      stockNameFromDB(code),
		"pre_close": rtRound2(preClose),
		"trends":    trends,
	}, nil
}

// tcFetchFullMarketStocks 用腾讯批量行情 + ts_stock_basics 股票池拼出全市场快照，
// 字段口径对齐东财 clist（Volume 手、Amount 亿、TotalMV/CircMV 亿）。
func tcFetchFullMarketStocks() ([]dailyStock, error) {
	uni := rtLoadUniverse()
	if len(uni) == 0 {
		return nil, fmt.Errorf("股票池为空(ts_stock_basics)")
	}

	type tcRow struct {
		Open, High, Low, Close, PreClose, Pct float64
		Volume, Amount                        float64 // 手 / 亿
		Turnover, VolumeRatio                 float64
		TotalMV, CircMV                       float64 // 亿
	}
	quotes := make(map[string]*tcRow, len(uni))

	const batch = 700
	for i := 0; i < len(uni); i += batch {
		j := i + batch
		if j > len(uni) {
			j = len(uni)
		}
		codes := make([]string, 0, j-i)
		for _, u := range uni[i:j] {
			codes = append(codes, u.Code) // sh600000
		}
		var body []byte
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			body, err = tcGet("http://qt.gtimg.cn/q=" + strings.Join(codes, ","))
			if err == nil && len(body) > 0 {
				break
			}
		}
		if err != nil {
			log.Printf("[隔夜套利] 腾讯批量行情(%d)失败: %v", len(codes), err)
			continue
		}
		for _, line := range strings.Split(string(body), ";") {
			s := strings.TrimSpace(line)
			if !strings.HasPrefix(s, "v_") {
				continue
			}
			eq := strings.Index(s, "=")
			if eq < 0 {
				continue
			}
			sym := strings.TrimPrefix(s[:eq], "v_")
			f := strings.Split(strings.Trim(s[eq+1:], "\""), "~")
			if len(f) < 50 {
				continue
			}
			price := rtAtof(f[3])
			if price <= 0 { // 停牌/退市
				continue
			}
			quotes[sym] = &tcRow{
				Open:        rtAtof(f[5]),
				High:        rtAtof(f[33]),
				Low:         rtAtof(f[34]),
				Close:       price,
				PreClose:    rtAtof(f[4]),
				Pct:         rtAtof(f[32]),
				Volume:      rtAtof(f[36]),
				Amount:      rtAtof(f[37]) / 1e4, // 万元 -> 亿
				Turnover:    rtAtof(f[38]),
				TotalMV:     rtAtof(f[45]),
				CircMV:      rtAtof(f[44]),
				VolumeRatio: rtAtof(f[49]),
			}
		}
	}

	out := make([]dailyStock, 0, len(quotes))
	for _, u := range uni {
		q, ok := quotes[u.Code]
		if !ok {
			continue
		}
		out = append(out, dailyStock{
			Code:         u.Code[2:], // sh600519 -> 600519（与东财 f12 口径一致）
			Name:         u.Name,
			Industry:     u.Industry,
			Open:         q.Open,
			High:         q.High,
			Low:          q.Low,
			Close:        q.Close,
			PreClose:     q.PreClose,
			PctChg:       q.Pct,
			Volume:       q.Volume,
			Amount:       q.Amount,
			TurnoverRate: q.Turnover,
			VolumeRatio:  q.VolumeRatio,
			TotalMV:      q.TotalMV,
			CircMV:       q.CircMV,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("腾讯批量行情未解析到任何股票")
	}
	log.Printf("[隔夜套利] 腾讯批量行情解析到 %d 只", len(out))
	return out, nil
}

// tcFetchMinuteToday 今日分时（腾讯 minute/query），
// 输出 [{time:"09:30", price, avg_price, volume, amount}]，供 /data/minute 兜底。
func tcFetchMinuteToday(code string) ([]map[string]interface{}, error) {
	sym := tcSymbol(code)
	if sym == "" {
		return nil, fmt.Errorf("无法识别股票代码 %s", code)
	}
	body, err := tcGet("https://web.ifzq.gtimg.cn/appstock/app/minute/query?code=" + sym)
	if err != nil {
		return nil, fmt.Errorf("腾讯分时请求失败: %v", err)
	}
	var raw struct {
		Code int `json:"code"`
		Data map[string]struct {
			Data struct {
				Data []string `json:"data"`
				Date string   `json:"date"`
			} `json:"data"`
			Qt map[string][]string `json:"qt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("腾讯分时JSON解析失败: %v", err)
	}
	node, ok := raw.Data[sym]
	if !ok || len(node.Data.Data) == 0 {
		return nil, fmt.Errorf("腾讯分时为空(%s)", sym)
	}

	out := make([]map[string]interface{}, 0, len(node.Data.Data))
	var prevVol, prevAmt float64
	for _, line := range node.Data.Data {
		parts := strings.Fields(line)
		if len(parts) < 4 {
			continue
		}
		hhmm := parts[0]
		if len(hhmm) < 4 {
			continue
		}
		price := rtAtof(parts[1])
		if price <= 0 {
			continue
		}
		cumVol := rtAtof(parts[2]) // 手
		cumAmt := rtAtof(parts[3]) // 元
		vol := cumVol - prevVol
		if vol < 0 {
			vol = 0
		}
		amt := cumAmt - prevAmt
		if amt < 0 {
			amt = 0
		}
		prevVol, prevAmt = cumVol, cumAmt
		avg := price
		if cumVol > 0 {
			avg = rtRound2(cumAmt / (cumVol * 100))
		}
		out = append(out, map[string]interface{}{
			"time":      hhmm[:2] + ":" + hhmm[2:4],
			"price":     price,
			"avg_price": avg,
			"volume":    vol,
			"amount":    rtRound2(amt),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("腾讯分时无可解析数据(%s)", sym)
	}
	return out, nil
}
