package handler

// realtime_market.go —— 全市场实时快照（2026-12-01 新增）
//
// 背景（本机实测）：
//   - Tushare 的 daily 是「日终」数据，当天数据要等收盘后才发布；盘中查当天只会拿到空，
//     原实现于是回退到上一交易日，大屏显示的是 T-1 收盘口径。
//   - 东财 push2.eastmoney.com 从本机完全不可达（curl 空响应 / 容器内 EOF），
//     导致 fetchMajorIndicesFromPush2 三连失败、indices 为空、指数显示 ---。
//   - 腾讯 qt.gtimg.cn（指数）与新浪 hq.sinajs.cn（个股批量）从本机都很快：
//     新浪一次 800 只 0.37s，全市场 5500 只约 8 个请求、3 秒内取完。
//
// 这里用这两个源在盘中直接算：涨跌家数、涨跌分布、成交额、涨停/跌停/炸板数、涨跌停个股。
// 名称一律取数据库 ts_stock_basics.name（腾讯/新浪返回 GBK，直接解析会乱码），数值字段是 ASCII。
// 连板天梯、概念热度依赖历史连板数据，仍沿用原 Tushare 口径（T-1）。

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

const (
	rtSnapTTL     = 20 * time.Second
	rtUniverseTTL = time.Hour
	rtBatchSize   = 700
	rtWorkers     = 3
	rtHTTPTimeout = 6 * time.Second
)

type rtUniverseItem struct {
	Code     string // sh600000 / sz000001 / bj920067
	Name     string
	Industry string
	ListDate string // 20261120
}

type rtQuote struct {
	Code      string
	PrevClose float64
	Price     float64
	High      float64
	Volume    float64 // 股
	Amount    float64 // 元
	Date      string  // yyyymmdd
	Time      string  // HH:MM:SS
}

type realtimeSnapshot struct {
	TradeDate        string // yyyymmdd
	AsOf             string // HH:MM:SS
	UpCount          int
	DownCount        int
	FlatCount        int
	TotalAmountWanYi float64 // 万亿
	LimitUp          int
	LimitDown        int
	Broken           int
	Distribution     []gin.H
	LimitStocks      gin.H
}

type rtLimitItem struct {
	code     string
	name     string
	industry string
	price    float64
	pct      float64
	amount   float64 // 元
}

var (
	rtMu        sync.Mutex
	rtStamp     time.Time
	rtCache     *realtimeSnapshot
	rtRefreshing bool
	rtUniMu    sync.Mutex
	rtUniStamp time.Time
	rtUniverse []rtUniverseItem
)

// 强制 HTTP/1.1：实测 Go 走 h2 连 hq.sinajs.cn 会卡住不回头，
// 而同样的并发（4×400 只）用 HTTP/1.1 只要 1 秒。
var rtHTTPClient = &http.Client{
	Timeout: rtHTTPTimeout,
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		ForceAttemptHTTP2:   false,
		DisableCompression:  true, // 关键：走 gzip 时新浪对大请求会一直不回头（实测 >10s 超时），不压缩 500 只只要 0.3s
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	},
}

// ---------- 股票池 ----------

func rtLoadUniverse() []rtUniverseItem {
	rtUniMu.Lock()
	defer rtUniMu.Unlock()
	if len(rtUniverse) > 0 && time.Since(rtUniStamp) < rtUniverseTTL {
		return rtUniverse
	}
	type row struct {
		TsCode   string
		Name     string
		Industry string
		ListDate string
	}
	var rows []row
	err := repository.DB.Raw(
		"SELECT ts_code, name, COALESCE(industry, '') AS industry, COALESCE(list_date, '') AS list_date "+
			"FROM ts_stock_basics WHERE list_status = 'L'",
	).Scan(&rows).Error
	if err != nil {
		log.Printf("[Realtime] universe query failed: %v", err)
		return rtUniverse
	}
	out := make([]rtUniverseItem, 0, len(rows))
	for _, r := range rows {
		code := rtSinaCode(r.TsCode)
		if code == "" {
			continue
		}
		out = append(out, rtUniverseItem{Code: code, Name: r.Name, Industry: r.Industry, ListDate: r.ListDate})
	}
	if len(out) > 0 {
		rtUniverse = out
		rtUniStamp = time.Now()
		log.Printf("[Realtime] universe loaded: %d stocks", len(out))
	}
	return rtUniverse
}

// 600000.SH -> sh600000
func rtSinaCode(tsCode string) string {
	tsCode = strings.TrimSpace(tsCode)
	dot := strings.Index(tsCode, ".")
	if dot <= 0 {
		return ""
	}
	num, suffix := tsCode[:dot], strings.ToUpper(tsCode[dot+1:])
	switch suffix {
	case "SH":
		return "sh" + num
	case "SZ":
		return "sz" + num
	case "BJ":
		return "bj" + num
	}
	return ""
}

func rtAtof(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

func rtRound2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ---------- 新浪批量行情 ----------

func rtFetchSinaBatch(codes []string) map[string]*rtQuote {
	url := "https://hq.sinajs.cn/list=" + strings.Join(codes, ",")
	ctx, cancel := context.WithTimeout(context.Background(), rtHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil
	}
	// 新浪要求带 Referer，否则 403
	req.Header.Set("Referer", "https://finance.sina.com.cn/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")

	resp, err := rtHTTPClient.Do(req)
	if err != nil {
		log.Printf("[Realtime] sina batch(%d) error: %v", len(codes), err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	out := make(map[string]*rtQuote, len(codes))
	for _, line := range strings.Split(string(body), "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "var hq_str_") {
			continue
		}
		eq := strings.Index(s, "=")
		if eq < 0 {
			continue
		}
		code := s[len("var hq_str_"):eq]
		payload := strings.Trim(s[eq+1:], "\";")
		f := strings.Split(payload, ",")
		// 0 名称(GBK) 1 今开 2 昨收 3 现价 4 最高 5 最低 6 买一 7 卖一 8 成交量(股) 9 成交额(元)
		// 30 日期 31 时间
		if len(f) < 32 {
			continue
		}
		out[code] = &rtQuote{
			Code:      code,
			PrevClose: rtAtof(f[2]),
			Price:     rtAtof(f[3]),
			High:      rtAtof(f[4]),
			Volume:    rtAtof(f[8]),
			Amount:    rtAtof(f[9]),
			Date:      strings.ReplaceAll(f[30], "-", ""),
			Time:      f[31],
		}
	}
	return out
}

// rtLimitRatio 该股票的涨跌幅限制比例（北交所 30%、科创/创业 20%、主板 ST 5%、其余 10%）。
func rtLimitRatio(code, name string) float64 {
	num := code
	if len(num) > 2 {
		num = num[2:]
	}
	switch {
	case strings.HasPrefix(code, "bj"):
		return 0.30
	case strings.HasPrefix(code, "sh") && (strings.HasPrefix(num, "688") || strings.HasPrefix(num, "689")):
		return 0.20
	case strings.HasPrefix(code, "sz") && (strings.HasPrefix(num, "300") || strings.HasPrefix(num, "301") || strings.HasPrefix(num, "302")):
		return 0.20
	}
	if strings.Contains(strings.ToUpper(name), "ST") {
		return 0.05
	}
	return 0.10
}

// ---------- 快照 ----------

func rtBuildSnapshot(uni []rtUniverseItem, quotes map[string]*rtQuote) *realtimeSnapshot {
	var (
		upLimit, downLimit, broken            int
		bUp5, bUp1to5, bUp0to1, bFlat         int
		bDown0to1, bDown1to5, bDown5          int
		totalAmount                           float64
		asOf                                  string
	)
	snap := &realtimeSnapshot{}
	dateCount := map[string]int{}
	upList := make([]rtLimitItem, 0, 64)
	downList := make([]rtLimitItem, 0, 16)
	brokenList := make([]rtLimitItem, 0, 64)

	today := time.Now().Format("20060102")

	for _, u := range uni {
		q := quotes[u.Code]
		if q == nil || q.Price <= 0 || q.PrevClose <= 0 {
			continue // 停牌 / 无成交
		}
		if q.Date != "" {
			dateCount[q.Date]++
		}
		if q.Time > asOf {
			asOf = q.Time
		}

		pct := (q.Price - q.PrevClose) / q.PrevClose * 100
		totalAmount += q.Amount

		ratio := rtLimitRatio(u.Code, u.Name)
		limitUpPrice := rtRound2(q.PrevClose * (1 + ratio))
		limitDownPrice := rtRound2(q.PrevClose * (1 - ratio))
		isNew := u.ListDate != "" && u.ListDate == today

		isLimitUp := !isNew && q.Price >= limitUpPrice-0.001
		isLimitDown := !isNew && q.Price <= limitDownPrice+0.001
		if !isNew && !isLimitUp && q.High >= limitUpPrice-0.001 {
			broken++
			brokenList = append(brokenList, rtLimitItem{code: u.Code, name: u.Name, industry: u.Industry, price: q.Price, pct: pct, amount: q.Amount})
		}
		if isLimitUp {
			upLimit++
			upList = append(upList, rtLimitItem{code: u.Code, name: u.Name, industry: u.Industry, price: q.Price, pct: pct, amount: q.Amount})
		} else if isLimitDown {
			downLimit++
			downList = append(downList, rtLimitItem{code: u.Code, name: u.Name, industry: u.Industry, price: q.Price, pct: pct, amount: q.Amount})
		}

		switch {
		case isLimitUp, isLimitDown:
			// 已计入涨跌停桶
		case pct >= 5:
			bUp5++
		case pct >= 1:
			bUp1to5++
		case pct > 0:
			bUp0to1++
		case pct == 0:
			bFlat++
		case pct > -1:
			bDown0to1++
		case pct > -5:
			bDown1to5++
		default:
			bDown5++
		}

		if pct > 0 {
			snap.UpCount++
		} else if pct < 0 {
			snap.DownCount++
		} else {
			snap.FlatCount++
		}
	}

	snap.LimitUp = upLimit
	snap.LimitDown = downLimit
	snap.Broken = broken
	snap.TotalAmountWanYi = totalAmount / 1e12 // 元 -> 万亿
	snap.AsOf = asOf

	// 出现次数最多的日期 = 快照交易日
	best, bestN := "", 0
	for d, n := range dateCount {
		if n > bestN {
			best, bestN = d, n
		}
	}
	snap.TradeDate = best

	snap.Distribution = []gin.H{
		{"label": "涨停", "value": upLimit, "color": "#DC2626"},
		{"label": "涨停~5%", "value": bUp5, "color": "#EF4444"},
		{"label": "5%~1%", "value": bUp1to5, "color": "#F87171"},
		{"label": "1%~0%", "value": bUp0to1, "color": "#FCA5A5"},
		{"label": "平盘", "value": bFlat, "color": "#D1D5DB"},
		{"label": "0%~-1%", "value": bDown0to1, "color": "#86EFAC"},
		{"label": "-1%~-5%", "value": bDown1to5, "color": "#4ADE80"},
		{"label": "-5%~跌停", "value": bDown5, "color": "#22C55E"},
		{"label": "跌停", "value": downLimit, "color": "#16A34A"},
	}

	toGin := func(items []rtLimitItem, max int, status string) []gin.H {
		sort.Slice(items, func(i, j int) bool { return items[i].amount > items[j].amount })
		if len(items) > max {
			items = items[:max]
		}
		out := make([]gin.H, 0, len(items))
		for _, it := range items {
			// 同时给新旧两套字段名：前端表格读 close/pct_chg/tag/status，其它地方读 price/change_pct
			out = append(out, gin.H{
				"code":       it.code[2:],
				"name":       it.name,
				"close":      rtRound2(it.price),
				"price":      rtRound2(it.price),
				"pct_chg":    rtRound2(it.pct),
				"change_pct": rtRound2(it.pct),
				"amount":     it.amount, // 元，前端 formatAmount 按元换算成亿/万
				"tag":        it.industry,
				"status":     status, // 实时口径不知道连板数，只标涨停/跌停/炸板
			})
		}
		return out
	}
	snap.LimitStocks = gin.H{
		"up_stocks":     toGin(upList, 200, "涨停"),
		"down_stocks":   toGin(downList, 200, "跌停"),
		"broken_stocks": toGin(brokenList, 200, "炸板"),
	}

	log.Printf("[Realtime] snapshot %s asOf=%s: up=%d down=%d flat=%d limitUp=%d limitDown=%d broken=%d amount=%.4f万亿",
		snap.TradeDate, snap.AsOf, snap.UpCount, snap.DownCount, snap.FlatCount,
		snap.LimitUp, snap.LimitDown, snap.Broken, snap.TotalAmountWanYi)

	return snap
}

// rtFetchTencentBatch 腾讯批量行情（主源）。
// 实测同一批 700 只：腾讯 0.13s 稳定返回；新浪对大请求会随机卡住不回头（>10s 超时）。
// 字段（0 基）：3 现价 4 昨收 5 今开 6 成交量(手) 30 时间(yyyymmddHHMMSS)
//              31 涨跌 32 涨跌幅 33 最高 34 最低 37 成交额(万元)
func rtFetchTencentBatch(codes []string) map[string]*rtQuote {
	url := "http://qt.gtimg.cn/q=" + strings.Join(codes, ",")
	ctx, cancel := context.WithTimeout(context.Background(), rtHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Referer", "https://gu.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0")

	resp, err := rtHTTPClient.Do(req)
	if err != nil {
		log.Printf("[Realtime] tencent batch(%d) error: %v", len(codes), err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	out := make(map[string]*rtQuote, len(codes))
	for _, line := range strings.Split(string(body), ";") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "v_") {
			continue
		}
		eq := strings.Index(s, "=")
		if eq < 0 {
			continue
		}
		code := strings.TrimPrefix(s[:eq], "v_")
		payload := strings.Trim(s[eq+1:], "\"")
		f := strings.Split(payload, "~")
		if len(f) < 38 {
			continue
		}
		ts := f[30] // 20261201130436
		date, clock := "", ""
		if len(ts) >= 14 {
			date, clock = ts[:8], ts[8:10]+":"+ts[10:12]+":"+ts[12:14]
		}
		out[code] = &rtQuote{
			Code:      code,
			PrevClose: rtAtof(f[4]),
			Price:     rtAtof(f[3]),
			High:      rtAtof(f[33]),
			Volume:    rtAtof(f[36]) * 100,      // 手 -> 股
			Amount:    rtAtof(f[37]) * 10000,    // 万元 -> 元
			Date:      date,
			Time:      clock,
		}
	}
	return out
}

// rtFetchBatchRetry 单批失败重试：腾讯优先，失败退回新浪。
func rtFetchBatchRetry(codes []string) map[string]*rtQuote {
	for attempt := 0; attempt < 3; attempt++ {
		if m := rtFetchTencentBatch(codes); len(m) > 0 {
			return m
		}
		if m := rtFetchSinaBatch(codes); len(m) > 0 {
			return m
		}
		time.Sleep(150 * time.Millisecond)
	}
	return nil
}

// rtFetchAll 抓全市场，缺失的代码补抓一轮。
func rtFetchAll(codes []string) map[string]*rtQuote {
	quotes := make(map[string]*rtQuote, len(codes))
	var mu sync.Mutex

	runBatch := func(batch []string, wg *sync.WaitGroup, sem chan struct{}) {
		defer wg.Done()
		defer func() { <-sem }()
		part := rtFetchBatchRetry(batch)
		if len(part) == 0 {
			return
		}
		mu.Lock()
		for k, v := range part {
			quotes[k] = v
		}
		mu.Unlock()
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, rtWorkers)
	for i := 0; i < len(codes); i += rtBatchSize {
		end := i + rtBatchSize
		if end > len(codes) {
			end = len(codes)
		}
		wg.Add(1)
		sem <- struct{}{}
		go runBatch(codes[i:end], &wg, sem)
	}
	wg.Wait()

	missing := make([]string, 0, 64)
	for _, c := range codes {
		if _, ok := quotes[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		log.Printf("[Realtime] retrying %d missing codes", len(missing))
		for i := 0; i < len(missing); i += rtBatchSize {
			end := i + rtBatchSize
			if end > len(missing) {
				end = len(missing)
			}
			wg.Add(1)
			sem <- struct{}{}
			go runBatch(missing[i:end], &wg, sem)
		}
		wg.Wait()
	}
	return quotes
}

// rtRefresh 同步抓一次全市场并刷新缓存。
func rtRefresh() *realtimeSnapshot {
	uni := rtLoadUniverse()
	if len(uni) == 0 {
		return nil
	}
	codes := make([]string, 0, len(uni))
	for _, u := range uni {
		codes = append(codes, u.Code)
	}

	start := time.Now()
	quotes := rtFetchAll(codes)
	if len(quotes) < 4000 {
		log.Printf("[Realtime] only %d/%d quotes, too few, skip", len(quotes), len(codes))
		return nil
	}
	snap := rtBuildSnapshot(uni, quotes)
	log.Printf("[Realtime] refreshed %d/%d quotes in %.1fs", len(quotes), len(codes), time.Since(start).Seconds())

	rtMu.Lock()
	rtCache = snap
	rtStamp = time.Now()
	rtMu.Unlock()
	return snap
}

// rtPollingAllowed 20 秒全市场轮询只在交易日 09:00–17:00 开启。
// 17:00 后行情已定格，17:00 的收盘快照任务会拉最后一次并落库，之后不再打新浪/腾讯。
func rtPollingAllowed(t time.Time) bool {
	t = t.In(cstZone)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return false
	}
	mins := t.Hour()*60 + t.Minute()
	return mins >= 9*60 && mins <= 17*60
}

// getRealtimeSnapshot 缓存 20 秒；过期时先返回旧值并异步刷新，只有首个请求需要同步等待。
func getRealtimeSnapshot() *realtimeSnapshot {
	rtMu.Lock()
	cached := rtCache
	fresh := cached != nil && time.Since(rtStamp) < rtSnapTTL
	busy := rtRefreshing
	rtMu.Unlock()
	if fresh {
		return cached
	}
	if busy {
		return cached
	}

	// 17:00 后 / 夜间 / 周末不再主动轮询：有缓存直接返回（收盘定格值），
	// 没缓存只做一次性同步刷新，不启动 20 秒循环。
	if !rtPollingAllowed(time.Now()) {
		if cached != nil {
			return cached
		}
		rtMu.Lock()
		if rtRefreshing {
			rtMu.Unlock()
			return nil
		}
		rtRefreshing = true
		rtMu.Unlock()
		defer func() {
			rtMu.Lock()
			rtRefreshing = false
			rtMu.Unlock()
		}()
		return rtRefresh()
	}

	rtMu.Lock()
	rtRefreshing = true
	rtMu.Unlock()

	done := func() {
		rtMu.Lock()
		rtRefreshing = false
		rtMu.Unlock()
	}

	if cached != nil {
		go func() {
			defer done()
			rtRefresh()
		}()
		return cached
	}

	defer done()
	snap := rtRefresh()
	if snap != nil {
		rtStartWarmLoop()
	}
	return snap
}

var rtWarmOnce sync.Once

// rtStartWarmLoop 后台每 20 秒预热一次，让页面请求永远命中缓存。
func rtStartWarmLoop() {
	rtWarmOnce.Do(func() {
		go func() {
			for {
				time.Sleep(20 * time.Second)
				if !rtPollingAllowed(time.Now()) {
					// 收盘后/夜间/周末：不再每 20 秒打上游
					time.Sleep(30 * time.Second)
					continue
				}
				rtMu.Lock()
				stale := rtCache == nil || time.Since(rtStamp) >= rtSnapTTL
				busy := rtRefreshing
				rtMu.Unlock()
				if busy || !stale {
					continue
				}
				rtMu.Lock()
				rtRefreshing = true
				rtMu.Unlock()
				rtRefresh()
				rtMu.Lock()
				rtRefreshing = false
				rtMu.Unlock()
			}
		}()
		log.Printf("[Realtime] warm loop started (20s)")
	})
}

// ---------- 指数（腾讯 qt.gtimg.cn） ----------

// fetchTencentIndices 上证 / 深证成指 / 创业板指 实时行情。
// 腾讯返回 GBK，中文名会乱码，故名称写死，只解析数值字段。
func fetchTencentIndices() []gin.H {
	resp, err := rtHTTPClient.Get("http://qt.gtimg.cn/q=sh000001,sz399001,sz399006")
	if err != nil {
		log.Printf("[Indices] tencent error: %v", err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	names := map[string]string{
		"sh000001": "上证指数",
		"sz399001": "深证成指",
		"sz399006": "创业板指",
	}
	out := make([]gin.H, 0, 3)
	for _, line := range strings.Split(string(body), "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "v_") {
			continue
		}
		eq := strings.Index(s, "=")
		if eq < 0 {
			continue
		}
		code := strings.TrimPrefix(s[:eq], "v_")
		name := names[code]
		if name == "" {
			continue
		}
		payload := strings.Trim(s[eq+1:], "\";")
		f := strings.Split(payload, "~")
		// 3 现价 4 昨收 5 今开 30 时间 31 涨跌 32 涨跌幅 37 成交额(万元)
		if len(f) < 38 {
			continue
		}
		price := rtAtof(f[3])
		if price <= 0 {
			continue
		}
		out = append(out, gin.H{
			"code":       code[2:],
			"name":       name,
			"price":      rtRound2(price),
			"change":     rtRound2(rtAtof(f[31])),
			"change_pct": rtRound2(rtAtof(f[32])),
			"amount":     rtRound2(rtAtof(f[37]) / 1e4), // 万元 -> 亿元
		})
	}
	if len(out) > 0 {
		log.Printf("[Indices] got %d indices from tencent", len(out))
	}
	return out
}

// ---------- 数据源连通性（系统设置用） ----------

// GetDataSourceStatus 逐个探活数据源，给系统设置页显示"能用/不能用"。
// 东财 push2 从这台机器时通时不通，所以不能只按配置文案判断。
func (h *Handler) GetDataSourceStatus(c *gin.Context) {
	type item struct {
		Key       string `json:"key"`
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		OK        bool   `json:"ok"`
		LatencyMs int64  `json:"latency_ms"`
		Detail    string `json:"detail"`
	}

	probe := func(url string, headers map[string]string, limit int64) (bool, int64, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return false, 0, err.Error()
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		start := time.Now()
		resp, err := rtHTTPClient.Do(req)
		if err != nil {
			return false, time.Since(start).Milliseconds(), "连接失败: " + err.Error()
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		ms := time.Since(start).Milliseconds()
		if resp.StatusCode != 200 {
			return false, ms, "HTTP " + strconv.Itoa(resp.StatusCode)
		}
		if len(body) == 0 {
			return false, ms, "返回空响应"
		}
		return true, ms, ""
	}

	items := make([]item, 0, 4)

	// 腾讯
	ok, ms, detail := probe("http://qt.gtimg.cn/q=sh000001,sz399001,sz399006",
		map[string]string{"Referer": "https://gu.qq.com/"}, 64*1024)
	note := "指数/个股实时报价 · 全市场快照兜底"
	if !ok {
		note = detail
	}
	items = append(items, item{Key: "tencent", Name: "腾讯财经", Kind: "实时数据", OK: ok, LatencyMs: ms, Detail: note})

	// 东方财富
	ok, ms, detail = probe("https://push2.eastmoney.com/api/qt/ulist.np/get?secids=1.000001,0.399001&fields=f2,f3,f4,f12,f14", nil, 64*1024)
	note = "分时图/涨停池/筹码峰"
	if !ok {
		note = detail
	}
	items = append(items, item{Key: "eastmoney", Name: "东方财富", Kind: "实时数据", OK: ok, LatencyMs: ms, Detail: note})

	// Tushare：只确认 Token 是否配置（真实调用会消耗配额，且它只有日终数据）
	tk := getTushareToken()
	tsNote := "Token 已配置 · 日K/涨跌停/龙虎榜/资金流向（日终）"
	tsOK := tk != ""
	if !tsOK {
		tsNote = "未配置 Token"
	}
	items = append(items, item{Key: "tushare", Name: "Tushare Pro", Kind: "主数据源", OK: tsOK, LatencyMs: 0, Detail: tsNote})

	// 数据库（SQLite/MySQL 缓存）
	dbOK, dbMs, dbErr := false, int64(0), ""
	{
		start := time.Now()
		var one int
		if err := repository.DB.Raw("SELECT 1").Scan(&one).Error; err != nil {
			dbErr = err.Error()
		} else {
			dbOK = true
		}
		dbMs = time.Since(start).Milliseconds()
	}
	dbNote := "历史数据/情绪/连板天梯/概念热力"
	if !dbOK {
		dbNote = dbErr
	}
	if dbOK {
		dbNote = "MySQL 缓存 · " + dbNote
	}
	items = append(items, item{Key: "db", Name: "数据库缓存", Kind: "持久化", OK: dbOK, LatencyMs: dbMs, Detail: dbNote})

	response.Success(c, gin.H{
		"items":      items,
		"checked_at": time.Now().Format("15:04:05"),
	})
}

// fetchTencentTrend 腾讯分时（东财 push2his 从本机时通时断，用来兜底）。
// 返回结构与 GetTrendChart 一致：{code,name,pre_close,trends:[{time,price,avg,volume,amount}]}
// 腾讯分钟数据每行："HHMM 价格 累计成交量(手) 累计成交额(元)"
func fetchTencentTrend(code string) gin.H {
	prefix := "sz"
	switch {
	case strings.HasPrefix(code, "6"), strings.HasPrefix(code, "5"), strings.HasPrefix(code, "9"):
		prefix = "sh"
	case strings.HasPrefix(code, "4"), strings.HasPrefix(code, "8"), strings.HasPrefix(code, "92"):
		prefix = "bj"
	}
	symbol := prefix + code
	url := "https://web.ifzq.gtimg.cn/appstock/app/minute/query?code=" + symbol

	ctx, cancel := context.WithTimeout(context.Background(), rtHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Referer", "https://gu.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0")
	resp, err := rtHTTPClient.Do(req)
	if err != nil {
		log.Printf("[TrendChart] tencent error: %v", err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	var raw struct {
		Data map[string]struct {
			Data struct {
				Data []string `json:"data"`
				Date string   `json:"date"`
			} `json:"data"`
			Qt map[string][]string `json:"qt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		log.Printf("[TrendChart] tencent parse error: %v", err)
		return nil
	}
	node, ok := raw.Data[symbol]
	if !ok || len(node.Data.Data) == 0 {
		return nil
	}
	day := node.Data.Date // 20261201
	preClose := 0.0
	if q, ok := node.Qt[symbol]; ok && len(q) > 4 {
		preClose = rtAtof(q[4])
	}

	trends := make([]gin.H, 0, len(node.Data.Data))
	for _, line := range node.Data.Data {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		hhmm := f[0]
		price := rtAtof(f[1])
		cumVol := rtAtof(f[2]) // 手
		cumAmt := rtAtof(f[3]) // 元
		avg := 0.0
		if cumVol > 0 {
			avg = cumAmt / (cumVol * 100)
		}
		ts := ""
		if len(hhmm) == 4 && len(day) == 8 {
			ts = day[0:4] + "-" + day[4:6] + "-" + day[6:8] + " " + hhmm[0:2] + ":" + hhmm[2:4]
		}
		trends = append(trends, gin.H{
			"time":   ts,
			"price":  price,
			"avg":    rtRound2(avg),
			"volume": cumVol * 100, // 手 -> 股
			"amount": cumAmt,
		})
	}
	if len(trends) == 0 {
		return nil
	}
	log.Printf("[TrendChart] tencent fallback ok: %d points", len(trends))
	return gin.H{
		"code":      code,
		"name":      stockNameFromDB(code),
		"pre_close": preClose,
		"trends":    trends,
	}
}

// fetchTushareDailyKlines 取近 days 个交易日的日线（真实数据），用于筹码分布计算。
// 东财 push2his 的 kline 接口从本机时通时断，断的时候原来会生成"模拟K线"，
// 算出来的筹码价格区间完全是假的 —— 这里改用 Tushare 日线兜底。
func fetchTushareDailyKlines(code string, days int) (klines []gin.H, closes, volumes []float64, name string) {
	tsCode := code
	if !strings.Contains(code, ".") {
		if strings.HasPrefix(code, "6") || strings.HasPrefix(code, "5") || strings.HasPrefix(code, "9") {
			tsCode = code + ".SH"
		} else {
			tsCode = code + ".SZ"
		}
	}
	end := time.Now().Format("20060102")
	start := time.Now().AddDate(0, 0, -days*2).Format("20060102")

	resp, err := callTushareAPI("daily", map[string]string{
		"ts_code": tsCode, "start_date": start, "end_date": end,
	}, "trade_date,open,high,low,close,vol,amount")
	if err != nil {
		log.Printf("[ChipDistribution] tushare kline failed: %v", err)
		return nil, nil, nil, ""
	}

	type bar struct {
		date    string
		o, h, l, c, vol, amt float64
	}
	bars := make([]bar, 0, len(resp.Data.Items))
	for _, it := range resp.Data.Items {
		if len(it) < 7 {
			continue
		}
		val := func(i int) float64 {
			switch v := it[i].(type) {
			case float64:
				return v
			case string:
				return rtAtof(v)
			}
			return 0
		}
		str := func(i int) string {
			if s, ok := it[i].(string); ok {
				return s
			}
			return ""
		}
		bars = append(bars, bar{
			date: str(0), o: val(1), h: val(2), l: val(3), c: val(4), vol: val(5), amt: val(6),
		})
	}
	if len(bars) == 0 {
		return nil, nil, nil, ""
	}
	// Tushare 默认倒序，转成日期升序
	sort.Slice(bars, func(i, j int) bool { return bars[i].date < bars[j].date })
	if len(bars) > days {
		bars = bars[len(bars)-days:]
	}

	name = stockNameFromDB(code)
	if name == "" {
		name = getStockNameFromTushare(code)
	}

	klines = make([]gin.H, 0, len(bars))
	closes = make([]float64, 0, len(bars))
	volumes = make([]float64, 0, len(bars))
	for i, b := range bars {
		chg := 0.0
		if i > 0 && bars[i-1].c > 0 {
			chg = (b.c - bars[i-1].c) / bars[i-1].c * 100
		}
		klines = append(klines, gin.H{
			"date":       b.date,
			"open":       b.o,
			"high":       b.h,
			"low":        b.l,
			"close":      b.c,
			"volume":     b.vol * 100,  // 手 -> 股
			"amount":     b.amt * 1000, // 千元 -> 元
			"change_pct": rtRound2(chg),
		})
		closes = append(closes, b.c)
		volumes = append(volumes, b.vol*100)
	}
	log.Printf("[ChipDistribution] tushare klines ok: %d days", len(klines))
	return klines, closes, volumes, name
}

// fetchTushareFundFlow 个股资金流向（Tushare moneyflow，近 days 个交易日）。
// 东财 fflow 接口时通时断，断了以后页面就是空的 —— 这里用 Tushare 兜底。
// 金额单位：Tushare 返回万元，这里统一换成元（前端按元换算成万/亿）。
func fetchTushareFundFlow(code string, days int) []gin.H {
	tsCode := code
	if !strings.Contains(code, ".") {
		if strings.HasPrefix(code, "6") || strings.HasPrefix(code, "5") || strings.HasPrefix(code, "9") {
			tsCode = code + ".SH"
		} else {
			tsCode = code + ".SZ"
		}
	}
	end := time.Now().Format("20060102")
	start := time.Now().AddDate(0, 0, -days*2).Format("20060102")

	resp, err := callTushareAPI("moneyflow", map[string]string{
		"ts_code": tsCode, "start_date": start, "end_date": end,
	}, "trade_date,buy_sm_amount,sell_sm_amount,buy_md_amount,sell_md_amount,buy_lg_amount,sell_lg_amount,buy_elg_amount,sell_elg_amount")
	if err != nil {
		log.Printf("[FundFlow] tushare moneyflow failed: %v", err)
		return nil
	}

	type row struct {
		date string
		v    [8]float64 // sm买, sm卖, md买, md卖, lg买, lg卖, elg买, elg卖（万元）
	}
	rows := make([]row, 0, len(resp.Data.Items))
	for _, it := range resp.Data.Items {
		if len(it) < 9 {
			continue
		}
		var r row
		if s, ok := it[0].(string); ok {
			r.date = s
		}
		for i := 0; i < 8; i++ {
			switch v := it[i+1].(type) {
			case float64:
				r.v[i] = v
			case string:
				r.v[i] = rtAtof(v)
			}
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].date < rows[j].date })
	if len(rows) > days {
		rows = rows[len(rows)-days:]
	}

	out := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		toYuan := 10000.0 // 万元 -> 元
		elg := (r.v[6] - r.v[7]) * toYuan
		lg := (r.v[4] - r.v[5]) * toYuan
		md := (r.v[2] - r.v[3]) * toYuan
		sm := (r.v[0] - r.v[1]) * toYuan
		out = append(out, gin.H{
			"date":       r.date,
			"super_big":  elg,
			"big":        lg,
			"mid":        md,
			"main_net":   elg + lg,
			"retail_net": md + sm,
		})
	}
	log.Printf("[FundFlow] tushare moneyflow ok: %d days", len(out))
	return out
}
