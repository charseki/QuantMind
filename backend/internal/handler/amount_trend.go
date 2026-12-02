package handler

import (
	"log"
	"math"
	"sort"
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
	TradeDate      string             `json:"trade_date"`
	Points         []amountTrendPoint `json:"points"`
	TodayAmount    float64            `json:"today_amount"`
	YesterdayAmount float64           `json:"yesterday_amount"`
	AvgAmount      float64            `json:"avg_amount"`
	MainNet        float64            `json:"main_net"` // 沪深主力净流入（亿元）
	Source         string             `json:"source"`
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

// GetAmountTrend 成交分析-近 30 日：每日成交额柱 + 上证指数折线 + 30 日均额
func (h *Handler) GetAmountTrend(c *gin.Context) {
	reqDate := normTradeDate(c.DefaultQuery("trade_date", ""))
	refresh := c.DefaultQuery("refresh", "false") == "true"
	if reqDate == "" {
		reqDate = time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102")
	}

	cacheKey := reqDate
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
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Points: []amountTrendPoint{}, Source: "invalid_date"})
		return
	}
	startDate := t.AddDate(0, 0, -90).Format("20060102")

	shClose, shAmount := atIndexDaily("000001.SH", startDate, reqDate)
	_, szAmount := atIndexDaily("399106.SZ", startDate, reqDate)
	_, bjAmount := atIndexDaily("899050.BJ", startDate, reqDate)
	if len(shAmount) == 0 || len(szAmount) == 0 {
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Points: []amountTrendPoint{}, Source: "unavailable"})
		return
	}

	dates := make([]string, 0, len(shAmount))
	for d := range shAmount {
		if _, ok := szAmount[d]; ok && d <= reqDate {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)
	if len(dates) > 30 {
		dates = dates[len(dates)-30:]
	}
	points := make([]amountTrendPoint, 0, len(dates))
	sum := 0.0
	for _, d := range dates {
		// 千元 -> 万亿元；北交所缺失按 0 计（占比很小）
		amount := (shAmount[d] + szAmount[d] + bjAmount[d]) / 1e9
		points = append(points, amountTrendPoint{
			Date:       d,
			Amount:     math.Round(amount*10000) / 10000,
			IndexClose: math.Round(shClose[d]*100) / 100,
		})
		sum += amount
	}
	if len(points) == 0 {
		response.Success(c, &amountTrendResp{TradeDate: formatTradeDateForDisplay(reqDate), Points: []amountTrendPoint{}, Source: "unavailable"})
		return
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
