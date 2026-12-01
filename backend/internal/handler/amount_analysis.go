package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

// ==================== 成交分析（大盘速览下方卡片） ====================
//
// 数据口径（与 2026-12-01 看板大屏验收样例一致）：
//   - 沪市：腾讯上证指数(sh000001) 分钟累计成交额（该指数覆盖沪市全部股票）
//   - 深市：腾讯深证成指(sz399001) 分钟累计成交额（与看板既有口径一致）
//   - 京市：腾讯分钟数据只有成交量、没有成交额，按当日 Tushare daily
//     (.BJ 个股 amount 合计) 的占比，对 沪深累计成交额 等比折算
//   - 收盘(15:00)一列直接用 Tushare daily 全部个股 amount 合计，取精确值
//
// 分钟序列来自腾讯 5 日分时：https://web.ifzq.gtimg.cn/appstock/app/day/query?code=sh000001

const amountAnalysisCacheTTL = 60 * time.Second

var (
	amountAnalysisMu    sync.Mutex
	amountAnalysisCache = map[string]*amountAnalysisResp{}
	amountAnalysisStamp = map[string]time.Time{}
)

type amountCutoff struct {
	Label string   `json:"label"`
	Key   string   `json:"key"`
	Today *float64 `json:"today"` // 亿元；未到该时间点或数据缺失为 null
	Prev  *float64 `json:"prev"`
	Trend *float64 `json:"trend"` // 今日 - 前日（亿元），任一为空则为 null
}

type amountSummary struct {
	VolumeText    string `json:"volume_text"`
	PriceText     string `json:"price_text"`
	CompareText   string `json:"compare_text"`
	RelationTitle string `json:"relation_title"`
	RelationText  string `json:"relation_text"`
}

type amountAnalysisResp struct {
	TradeDate string          `json:"trade_date"`
	PrevDate  string          `json:"prev_date"`
	Cutoffs   []amountCutoff  `json:"cutoffs"`
	Summary   amountSummary   `json:"summary"`
	Series    *intradaySeries `json:"series,omitempty"`
	Source    string          `json:"source"`
}

// tencentDaySeries 腾讯 5 日分时序列
type tencentDaySeries struct {
	Days  []string                      // 交易日，新 -> 旧
	Cum   map[string]map[string]float64 // 日期 -> HHMM -> 累计成交额(元)
	Close map[string]float64            // 日期 -> 收盘价
}

func fetchTencentDaySeries(code string) *tencentDaySeries {
	url := "https://web.ifzq.gtimg.cn/appstock/app/day/query?code=" + code
	resp, err := rtHTTPClient.Get(url)
	if err != nil {
		log.Printf("[AmountAnalysis] tencent %s error: %v", code, err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	var raw struct {
		Data map[string]struct {
			Data []struct {
				Date string   `json:"date"`
				Data []string `json:"data"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		log.Printf("[AmountAnalysis] tencent %s parse error: %v", code, err)
		return nil
	}
	node, ok := raw.Data[code]
	if !ok || len(node.Data) == 0 {
		return nil
	}

	s := &tencentDaySeries{Cum: map[string]map[string]float64{}, Close: map[string]float64{}}
	for _, day := range node.Data {
		s.Days = append(s.Days, day.Date)
		m := map[string]float64{}
		for _, line := range day.Data {
			f := strings.Fields(line)
			if len(f) < 4 {
				continue // 京市指数等只有 时间/价格/成交量 三列
			}
			var amount, price float64
			fmt.Sscanf(f[3], "%f", &amount)
			fmt.Sscanf(f[1], "%f", &price)
			m[f[0]] = amount
			if price > 0 {
				s.Close[day.Date] = price
			}
		}
		s.Cum[day.Date] = m
	}
	return s
}

// marketAmountEOD 指定交易日 Tushare daily 分市场成交额（亿元）
type marketAmountEOD struct {
	SH, SZ, BJ float64
}

func (m marketAmountEOD) Total() float64 { return m.SH + m.SZ + m.BJ }

func fetchMarketAmountEOD(tradeDate string) *marketAmountEOD {
	resp, err := callTushareAPI("daily", map[string]string{
		"trade_date": tradeDate,
	}, "ts_code,amount")
	if err != nil {
		log.Printf("[AmountAnalysis] tushare daily(%s) error: %v", tradeDate, err)
		return nil
	}
	rows := tushareDataToMap(resp)
	if len(rows) == 0 {
		return nil
	}
	m := &marketAmountEOD{}
	for _, row := range rows {
		// amount 单位：千元 -> 亿元
		amountYi := tsFloat(row, "amount") / 1e5
		code := tsString(row, "ts_code")
		switch {
		case strings.HasSuffix(code, ".SH"):
			m.SH += amountYi
		case strings.HasSuffix(code, ".SZ"):
			m.SZ += amountYi
		case strings.HasSuffix(code, ".BJ"):
			m.BJ += amountYi
		}
	}
	if m.Total() <= 0 {
		return nil
	}
	return m
}

// 沪市/深市收盘成交额：腾讯指数分时 15:00 的值（与看板"成交"口径一致）
func tencentEODAmount(s *tencentDaySeries, date string) float64 {
	if s == nil {
		return 0
	}
	if v, ok := s.Cum[date]["1500"]; ok {
		return v / 1e8 // 元 -> 亿
	}
	return 0
}

// cumulative3Market 返回 沪深京三市在指定时间点的累计成交额（亿元）
// scaleEOD 用于按京市占比折算（收盘前用前一日的占比代理）；
// exactEOD 非空且时点为 15:00 时，直接用 Tushare 全市场精确值。
func cumulative3Market(sh, sz *tencentDaySeries, date, hhmm string, scaleEOD, exactEOD *marketAmountEOD) (float64, bool) {
	if sh == nil || sz == nil {
		if exactEOD != nil && hhmm == "1500" {
			return exactEOD.Total(), true
		}
		return 0, false
	}
	shCum, ok1 := sh.Cum[date][hhmm]
	szCum, ok2 := sz.Cum[date][hhmm]
	if !ok1 || !ok2 {
		return 0, false
	}
	if hhmm == "1500" && exactEOD != nil {
		// 收盘一列用 Tushare 全市场精确值
		return exactEOD.Total(), true
	}
	hs := (shCum + szCum) / 1e8
	if scaleEOD == nil {
		return hs, true
	}
	base := scaleEOD.SH + scaleEOD.SZ
	if base <= 0 {
		return hs, true
	}
	return hs * (1 + scaleEOD.BJ/base), true
}

// intradaySeries 分时累计成交额序列（亿元），今日未更新的时点为 null
type intradaySeries struct {
	Times []string   `json:"times"`
	Today []*float64 `json:"today"`
	Prev  []*float64 `json:"prev"`
}

// buildIntradaySeries 生成 9:30-15:00 分时累计成交额（今日/前日），今日按已更新的分钟给值
func buildIntradaySeries(sh, sz *tencentDaySeries, tradeDate, prevDate string, todayScale, todayExact, prevEOD *marketAmountEOD) *intradaySeries {
	if sh == nil || sz == nil {
		return nil
	}
	grid := sh.Cum[prevDate]
	if len(grid) == 0 {
		grid = sh.Cum[tradeDate]
	}
	if len(grid) == 0 {
		return nil
	}
	keys := make([]string, 0, len(grid))
	for k := range grid {
		if k >= "0930" && k <= "1500" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)

	cst := time.FixedZone("CST", 8*3600)
	nowHHMM := time.Now().In(cst).Format("1504")
	isToday := tradeDate == time.Now().In(cst).Format("20060102")

	out := &intradaySeries{Times: keys, Today: make([]*float64, len(keys)), Prev: make([]*float64, len(keys))}
	for i, t := range keys {
		// 今日：只给已经走到的分钟，后面留空（更新多少补多少）
		if !isToday || t <= nowHHMM {
			if v, ok := cumulative3Market(sh, sz, tradeDate, t, todayScale, todayExact); ok {
				vv := v
				out.Today[i] = &vv
			}
		}
		if prevDate != "" {
			if v, ok := cumulative3Market(sh, sz, prevDate, t, prevEOD, prevEOD); ok {
				vv := v
				out.Prev[i] = &vv
			}
		}
	}
	return out
}

func fmtDateCN(d string) string {
	if len(d) != 8 {
		return d
	}
	t, err := time.Parse("20060102", d)
	if err != nil {
		return d
	}
	return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
}

// GetAmountAnalysis 成交分析：每小时累计成交额（今日/前一日）+ 量价一句话总结
func (h *Handler) GetAmountAnalysis(c *gin.Context) {
	reqDate := normTradeDate(c.DefaultQuery("trade_date", ""))
	refresh := c.DefaultQuery("refresh", "false") == "true"

	if reqDate == "" {
		reqDate = time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102")
	}
	cacheKey := reqDate
	if !refresh {
		amountAnalysisMu.Lock()
		if cached, ok := amountAnalysisCache[cacheKey]; ok && time.Since(amountAnalysisStamp[cacheKey]) < amountAnalysisCacheTTL {
			amountAnalysisMu.Unlock()
			response.Success(c, cached)
			return
		}
		amountAnalysisMu.Unlock()
	}

	sh := fetchTencentDaySeries("sh000001")
	sz := fetchTencentDaySeries("sz399001")
	cyb := fetchTencentDaySeries("sz399006")
	if sh == nil || sz == nil || len(sh.Days) == 0 {
		response.Success(c, gin.H{
			"trade_date": formatTradeDateForDisplay(reqDate),
			"cutoffs":    []amountCutoff{},
			"summary":    amountSummary{},
			"source":     "unavailable",
		})
		return
	}

	// 腾讯 5 日分时里没有请求日 → 取最近的、不晚于请求日的交易日（节假日顺延）；
	// 请求日早于整个窗口时不返回数据，避免把别的交易日当成请求日展示。
	tradeDate := ""
	idx := -1
	for i, d := range sh.Days {
		if d == reqDate {
			tradeDate, idx = d, i
			break
		}
		if tradeDate == "" && d < reqDate {
			tradeDate, idx = d, i
			break
		}
	}
	if tradeDate == "" {
		response.Success(c, gin.H{
			"trade_date": formatTradeDateForDisplay(reqDate),
			"cutoffs":    []amountCutoff{},
			"summary":    amountSummary{},
			"source":     "unavailable",
		})
		return
	}
	prevDate := ""
	if idx+1 < len(sh.Days) {
		prevDate = sh.Days[idx+1]
	}

	todayEOD := fetchMarketAmountEOD(tradeDate)
	var prevEOD *marketAmountEOD
	if prevDate != "" {
		prevEOD = fetchMarketAmountEOD(prevDate)
	}
	// 盘中当日日终数据还没出，京市占比先用前一交易日的代理
	scaleEOD := todayEOD
	if scaleEOD == nil {
		scaleEOD = prevEOD
	}

	now := time.Now().In(time.FixedZone("CST", 8*3600))
	isToday := tradeDate == now.Format("20060102")
	nowHHMM := now.Format("1504")

	cutoffDefs := []struct{ key, label string }{
		{"1030", "10:30"},
		{"1130", "11:30"},
		{"1400", "14:00"},
		{"1500", "15:00"},
	}
	cutoffs := make([]amountCutoff, 0, len(cutoffDefs))
	for _, def := range cutoffDefs {
		item := amountCutoff{Key: def.key, Label: def.label}
		// 今日：未到该时间点显示 ---（收盘前不能提前给出未来数据）
		if !isToday || nowHHMM >= def.key {
			if v, ok := cumulative3Market(sh, sz, tradeDate, def.key, scaleEOD, todayEOD); ok {
				item.Today = &v
			}
		}
		if prevDate != "" {
			if v, ok := cumulative3Market(sh, sz, prevDate, def.key, prevEOD, prevEOD); ok {
				item.Prev = &v
			}
		}
		// 趋势 = 今日 - 前日（同一时点累计成交额之差）
		if item.Today != nil && item.Prev != nil {
			v := *item.Today - *item.Prev
			item.Trend = &v
		}
		cutoffs = append(cutoffs, item)
	}

	// 最近一个已到时间且有数据的时点（盘中总结口径）
	latestKey, latestLabel := "", ""
	for _, c := range cutoffs {
		if c.Today != nil {
			latestKey, latestLabel = c.Key, c.Label
		}
	}

	sum := buildAmountSummary(sh, sz, cyb, tradeDate, prevDate, idx, latestKey, latestLabel, todayEOD, prevEOD)

	// 【量价关系解读】优先用 AI 生成（按当日成交量+指数表现解读），失败时保留模板文案
	if prevEOD != nil {
		shPct, szPct, cybPct := amountIndexPcts(sh, sz, cyb, tradeDate, prevDate)
		prompt := buildAmountAIPrompt(sh, sz, tradeDate, prevDate, idx, cutoffs, latestLabel, todayEOD, prevEOD, shPct, szPct, cybPct)
		key := tradeDate + "|" + latestKey
		if aiText := amountAIRelation(key, prompt); aiText != "" {
			sum.RelationText = aiText
		}
	}

	resp := &amountAnalysisResp{
		TradeDate: formatTradeDateForDisplay(tradeDate),
		PrevDate:  formatTradeDateForDisplay(prevDate),
		Cutoffs:   cutoffs,
		Summary:   sum,
		Series:    buildIntradaySeries(sh, sz, tradeDate, prevDate, scaleEOD, todayEOD, prevEOD),
		Source:    "tencent_minute+tushare_daily",
	}

	amountAnalysisMu.Lock()
	amountAnalysisCache[cacheKey] = resp
	amountAnalysisStamp[cacheKey] = time.Now()
	amountAnalysisMu.Unlock()

	response.Success(c, resp)
}

// buildAmountSummary 生成"一句量价总结"的三段数据 + 量价关系解读
// latestKey/latestLabel 为今日最近一个已到时间的时点（盘中用；收盘后为 15:00）
func buildAmountSummary(sh, sz, cyb *tencentDaySeries, tradeDate, prevDate string, idx int, latestKey, latestLabel string, todayEOD, prevEOD *marketAmountEOD) amountSummary {
	var s amountSummary
	if prevEOD == nil {
		return s
	}

	// 三大指数涨跌幅：用分时序列按交易日计算（当天盘中/收盘、历史日期都成立）
	pctOr := func(s *tencentDaySeries, fallback float64) float64 {
		if v, ok := pctFromSeries(s, tradeDate, prevDate); ok {
			return v
		}
		return fallback
	}
	realtime := realtimeIndexPcts()
	shPct := pctOr(sh, realtime["上证指数"])
	szPct := pctOr(sz, realtime["深证成指"])
	cybPct := pctOr(cyb, realtime["创业板指"])

	// 2. 价格表现（三大指数）
	s.PriceText = buildPriceText(shPct, szPct, cybPct)

	// ===== 盘中：当日日终数据还没出，用"截至最近时点"的口径做总结 =====
	if todayEOD == nil {
		if latestKey == "" {
			return s
		}
		shCum := sh.Cum[tradeDate][latestKey] / 1e8
		szCum := sz.Cum[tradeDate][latestKey] / 1e8
		hs := shCum + szCum
		if hs <= 0 {
			return s
		}
		all := scaleWithBJ(hs, prevEOD)
		prevHS := sh.Cum[prevDate][latestKey]/1e8 + sz.Cum[prevDate][latestKey]/1e8
		prevAll := scaleWithBJ(prevHS, prevEOD)
		if prevAll <= 0 {
			return s
		}

		s.VolumeText = fmt.Sprintf("截至 %s，沪深京三市成交额约 %.2f 万亿。其中，沪市成交约 %d 亿元，深市成交约 %d 亿元。",
			latestLabel, all/1e4, int(math.Round(shCum)), int(math.Round(szCum)))

		word := "缩量"
		if all >= prevAll {
			word = "放量"
		}
		s.CompareText = fmt.Sprintf("相比前一日同期（%s）%.2f 万亿的成交额，今天%s了约 %d 亿元。",
			latestLabel, prevAll/1e4, word, int(math.Round(math.Abs(prevAll-all))))

		title, text := buildRelationText(sh, sz, idx, shPct, all < prevAll)
		s.RelationTitle = title
		s.RelationText = text
		return s
	}

	// ===== 收盘/历史日期：完整日终口径 =====
	shEOD := tencentEODAmount(sh, tradeDate)
	szEOD := tencentEODAmount(sz, tradeDate)
	hsTotal := shEOD + szEOD
	allTotal := todayEOD.Total()

	// 1. 成交量能
	s.VolumeText = fmt.Sprintf("沪深京三市成交额在 %.2f 万亿至 %.2f 万亿之间。其中，沪市成交约 %d 亿元，深市成交约 %d 亿元。",
		hsTotal/1e4, allTotal/1e4, int(math.Round(shEOD)), int(math.Round(szEOD)))

	// 3. 量能对比（区间取 沪深口径 ~ 三市口径）
	prevTotal := prevEOD.Total()
	prevHS := tencentEODAmount(sh, prevDate) + tencentEODAmount(sz, prevDate)
	diffHigh := math.Abs(prevTotal - allTotal)
	diffLow := math.Abs(prevHS - hsTotal)
	if diffLow > diffHigh {
		diffLow, diffHigh = diffHigh, diffLow
	}
	low, high := int(math.Round(diffLow)), int(math.Round(diffHigh))
	if low == high {
		if low > 0 {
			low = high - 7
		}
	}
	word := "缩量"
	if allTotal >= prevTotal {
		word = "放量"
	}
	s.CompareText = fmt.Sprintf("相比前一日（%s）%.2f 万亿的成交额，今天%s了约 %d 亿至 %d 亿元。",
		fmtDateCN(prevDate), prevTotal/1e4, word, low, high)

	// 4. 量价关系解读
	shrink := allTotal < prevTotal
	title, text := buildRelationText(sh, sz, idx, shPct, shrink)
	s.RelationTitle = title
	s.RelationText = text
	return s
}

// scaleWithBJ 用前一交易日的京市占比，把 沪深累计成交额 折算成 沪深京三市口径
func scaleWithBJ(hs float64, eod *marketAmountEOD) float64 {
	if eod == nil {
		return hs
	}
	base := eod.SH + eod.SZ
	if base <= 0 {
		return hs
	}
	return hs * (1 + eod.BJ/base)
}

// pctFromSeries 用分时序列算指数涨跌幅：close(date) / close(prevDate) - 1
func pctFromSeries(s *tencentDaySeries, date, prevDate string) (float64, bool) {
	if s == nil || date == "" || prevDate == "" {
		return 0, false
	}
	c1, ok1 := s.Close[date]
	c2, ok2 := s.Close[prevDate]
	if !ok1 || !ok2 || c2 <= 0 {
		return 0, false
	}
	return (c1/c2 - 1) * 100, true
}

// realtimeIndexPcts 腾讯实时指数涨跌幅（分时序列缺失时兜底）
func realtimeIndexPcts() map[string]float64 {
	out := map[string]float64{}
	for _, idx := range fetchTencentIndices() {
		name := fmt.Sprint(idx["name"])
		if v, ok := idx["change_pct"].(float64); ok {
			out[name] = v
		}
	}
	return out
}

func buildPriceText(shPct, szPct, cybPct float64) string {
	dirWord := func(v float64) string {
		if v >= 0 {
			return "涨"
		}
		return "跌"
	}
	sortDir := func(v float64) string {
		if v >= 0 {
			return "涨幅"
		}
		return "跌幅"
	}

	var lead string
	allUp := shPct > 0 && szPct > 0 && cybPct > 0
	allDown := shPct < 0 && szPct < 0 && cybPct < 0
	switch {
	case allUp:
		lead = "三大指数集体上涨"
	case allDown:
		lead = "三大指数集体回调"
	default:
		lead = "三大指数涨跌互现"
	}

	cybAbs := math.Abs(cybPct)
	cybMax := cybAbs >= math.Abs(shPct) && cybAbs >= math.Abs(szPct)
	var cybPart string
	if cybMax && cybAbs >= 2 {
		cybPart = fmt.Sprintf("创业板指%s较大，达 %.2f%%", sortDir(cybPct), cybAbs)
	} else {
		cybPart = fmt.Sprintf("创业板指%s %.2f%%", dirWord(cybPct), cybAbs)
	}

	return fmt.Sprintf("%s，沪指%s %.2f%%，深证成指%s %.2f%%，%s。",
		lead, dirWord(shPct), math.Abs(shPct), dirWord(szPct), math.Abs(szPct), cybPart)
}

// buildRelationText 量价关系：标题 + 解读正文
func buildRelationText(sh, sz *tencentDaySeries, idx int, shPct float64, shrink bool) (string, string) {
	// 前两日是否"连续放量上涨"（沪深口径成交额比前一日放大 3% 以上，且指数收涨）
	prevTwoVolumeUp := false
	if sh != nil && sz != nil && idx+3 < len(sh.Days) {
		amt := func(d string) float64 { return sh.Cum[d]["1500"] + sz.Cum[d]["1500"] }
		up := func(d1, d2 string) bool { return sh.Close[d1] > sh.Close[d2] }
		d1, d2, d3 := sh.Days[idx+1], sh.Days[idx+2], sh.Days[idx+3]
		prevTwoVolumeUp = amt(d1) > amt(d2)*1.03 && amt(d2) > amt(d3)*1.03 && up(d1, d2) && up(d2, d3)
	}
	bg := ""
	if prevTwoVolumeUp {
		bg = "结合前两日市场连续放量大涨的背景，"
	}

	if shrink && shPct < 0 {
		title := "缩量回调"
		text := "今天呈现出 “" + title + "” 的特征。" + bg
		if prevTwoVolumeUp {
			text += "这种缩量下跌通常被解读为：在快速上涨后，部分获利盘选择兑现，但并没有引发恐慌性的抛售潮，抛压相对温和，更多属于上涨过程中的技术性休整或回踩确认。"
		} else {
			text += "这种缩量下跌通常被解读为：抛压逐步衰减、多空转向观望，属于调整过程中的缩量整理，方向选择仍需等待放量信号。"
		}
		return title, text
	}
	if shrink && shPct >= 0 {
		title := "缩量上涨"
		return title, "今天呈现出 “" + title + "” 的特征。上涨主要依靠存量资金推动，追高意愿有限，量能未能同步放大，涨势的持续性需要观察后续量能能否补上。"
	}
	if !shrink && shPct >= 0 {
		title := "放量上涨"
		return title, "今天呈现出 “" + title + "” 的特征。资金入场意愿明显增强，属于量价齐升的健康形态，若后续量能延续，行情有望进一步展开。"
	}
	title := "放量下跌"
	return title, "今天呈现出 “" + title + "” 的特征。抛压集中释放，恐慌情绪有所升温，短期需警惕趋势走弱，关注下方支撑能否承接。"
}

// ==================== AI 量价关系解读 ====================

const amountAIRelTTL = 8 * time.Minute

var (
	amountAIRelMu    sync.Mutex
	amountAIRelCache = map[string]string{}
	amountAIRelAt    = map[string]time.Time{}
)

// amountIndexPcts 三大指数涨跌幅（按分时序列算，失败退回实时）
func amountIndexPcts(sh, sz, cyb *tencentDaySeries, tradeDate, prevDate string) (float64, float64, float64) {
	get := func(s *tencentDaySeries, fallback float64) float64 {
		if v, ok := pctFromSeries(s, tradeDate, prevDate); ok {
			return v
		}
		return fallback
	}
	rt := realtimeIndexPcts()
	return get(sh, rt["上证指数"]), get(sz, rt["深证成指"]), get(cyb, rt["创业板指"])
}

// buildAmountAIPrompt 拼 AI 解读提示词（量价模板 + 当日数据）
func buildAmountAIPrompt(sh, sz *tencentDaySeries, tradeDate, prevDate string, idx int,
	cutoffs []amountCutoff, latestLabel string, todayEOD, prevEOD *marketAmountEOD,
	shPct, szPct, cybPct float64) string {

	todayAmt, prevAmt := 0.0, 0.0
	scope := ""
	if todayEOD != nil {
		todayAmt = todayEOD.Total()
		prevAmt = prevEOD.Total()
		scope = "全天"
	} else {
		// 盘中：用最近一个已到时点的累计值对比
		for _, c := range cutoffs {
			if c.Today != nil && c.Prev != nil {
				todayAmt, prevAmt = *c.Today, *c.Prev
			}
		}
		scope = "盘中，截至" + latestLabel
	}
	if todayAmt <= 0 || prevAmt <= 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("请根据下面的A股成交数据，写一段【量价关系解读】（中文，120-220字，纯文本一段，不要标题、不要编号、不要markdown）。\n\n")
	b.WriteString("写作要求：\n")
	b.WriteString("- 先判断今天属于哪种量价组合：量增价涨（放量上涨）/ 量增价跌（放量下跌）/ 量缩价涨（缩量上涨）/ 量缩价跌（缩量下跌），并据此给出定性。\n")
	b.WriteString("- 用今日与前一日成交额、分时累计对比、三大指数涨跌来判断；成交额明显小于前一日说“缩量”，反之“放量”。\n")
	b.WriteString("- 可选用这些术语，但只在确实匹配时使用，不要堆砌：放量、缩量、地量、天量、量价齐升、量价背离、缩量回调、放量突破、无量反弹、高位放量滞涨、低位放量止跌。\n")
	b.WriteString("- 客观中立，不给买卖建议、不预测点位，不用“必然/一定”。\n\n")
	b.WriteString("数据：\n")
	fmt.Fprintf(&b, "交易日：%s（前一日 %s，%s数据）\n", fmtDateCN(tradeDate), fmtDateCN(prevDate), scope)
	fmt.Fprintf(&b, "三市成交额：今日 %.2f 万亿元，前一日 %.2f 万亿元，变化 %+.0f 亿元（%+.2f%%）\n",
		todayAmt/1e4, prevAmt/1e4, todayAmt-prevAmt, (todayAmt-prevAmt)/prevAmt*100)
	b.WriteString("分时累计（今日 / 前一日，亿元）：\n")
	for _, c := range cutoffs {
		if c.Today == nil || c.Prev == nil {
			continue
		}
		fmt.Fprintf(&b, "- 截止 %s：%.2f / %.2f（%+.2f）\n", c.Label, *c.Today, *c.Prev, *c.Today-*c.Prev)
	}
	fmt.Fprintf(&b, "三大指数：上证指数 %+.2f%%，深证成指 %+.2f%%，创业板指 %+.2f%%\n", shPct, szPct, cybPct)

	// 近几日量能变化（只给环比百分比，避免与三市口径的绝对值混淆）
	var recent []string
	for i := idx + 1; i < len(sh.Days) && i <= idx+3; i++ {
		d := sh.Days[i]
		amt := (sh.Cum[d]["1500"] + sz.Cum[d]["1500"]) / 1e8
		if amt <= 0 || i+1 >= len(sh.Days) {
			continue
		}
		pd := sh.Days[i+1]
		pamt := (sh.Cum[pd]["1500"] + sz.Cum[pd]["1500"]) / 1e8
		if pamt <= 0 {
			continue
		}
		recent = append(recent, fmt.Sprintf("%s较前一日 %+.0f%%", fmtDateCN(d), (amt-pamt)/pamt*100))
	}
	if len(recent) > 0 {
		fmt.Fprintf(&b, "前两个交易日量能环比：%s\n", strings.Join(recent, "；"))
	}

	// 涨跌家数（仅当天实时快照可用时）
	if tradeDate == time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102") {
		if rt := getRealtimeSnapshot(); rt != nil && rt.TradeDate == tradeDate {
			fmt.Fprintf(&b, "涨跌家数：上涨 %d 家，下跌 %d 家\n", rt.UpCount, rt.DownCount)
		}
	}

	b.WriteString("\n只输出那一段解读文本。")
	return b.String()
}

// amountAIRelation 调用 AI（带 8 分钟缓存 + 失败兜底）
func amountAIRelation(key, prompt string) string {
	if prompt == "" {
		return ""
	}
	amountAIRelMu.Lock()
	if v, ok := amountAIRelCache[key]; ok && time.Since(amountAIRelAt[key]) < amountAIRelTTL {
		amountAIRelMu.Unlock()
		return v
	}
	amountAIRelMu.Unlock()

	baseURL, apiKey, model := getDecisionAIConfig()
	text := callAmountLLM(baseURL, apiKey, model, prompt)
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "【量价关系解读】")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) > 600 {
		text = string([]rune(text)[:600])
	}
	if text == "" {
		return ""
	}

	amountAIRelMu.Lock()
	amountAIRelCache[key] = text
	amountAIRelAt[key] = time.Now()
	amountAIRelMu.Unlock()
	return text
}

// callAmountLLM 调用 OpenAI 兼容接口，15 秒超时
func callAmountLLM(baseURL, apiKey, model, prompt string) string {
	if baseURL == "" || apiKey == "" {
		return ""
	}
	endpoint := strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		if !strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/v1"
		}
		endpoint += "/chat/completions"
	}

	reqBody := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": "你是专业A股市场分析师，只输出一段简洁的中文纯文本解读，不要标题、不要markdown、不要列表。"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
		"max_tokens":  500,
	}
	if strings.Contains(strings.ToLower(model), "deepseek") {
		reqBody["temperature"] = 0.2
		delete(reqBody, "max_tokens")
		reqBody["max_completion_tokens"] = 500
	}

	raw, _ := json.Marshal(reqBody)
	req, err := http.NewRequest("POST", endpoint, strings.NewReader(string(raw)))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[AmountAnalysis] AI error: %v", err)
		return ""
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		log.Printf("[AmountAnalysis] AI status %d: %.200s", resp.StatusCode, string(respBody))
		return ""
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(respBody, &out) != nil || len(out.Choices) == 0 {
		return ""
	}
	return strings.TrimSpace(out.Choices[0].Message.Content)
}
