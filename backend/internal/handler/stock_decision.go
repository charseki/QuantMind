package handler

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"quantmind/internal/model"
	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
)

// StockDecision stores AI analysis results for individual stocks
type StockDecision struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Code       string    `gorm:"size:20;index:idx_sd_code_date" json:"code"`
	Name       string    `gorm:"size:100" json:"name"`
	Price      float64   `json:"price"`
	ChangePct  float64   `json:"change_pct"`
	Insights   string    `gorm:"type:longtext" json:"insights"` // AI分析文本
	Suggestion string    `gorm:"size:20" json:"suggestion"`     // 买入/卖出/观望/加仓
	Trend      string    `gorm:"size:20" json:"trend"`          // 上涨/下跌/震荡/反弹
	Sentiment  int       `json:"sentiment"`                     // 0-100 情绪分
	BuyPrice1  float64   `json:"buy_price_1"`                   // 理想买入价
	BuyPrice2  float64   `json:"buy_price_2"`                   // 二次买入价
	StopLoss   float64   `json:"stop_loss"`                     // 止损位
	TakeProfit float64   `json:"take_profit"`                   // 止盈目标
	Reason     string    `gorm:"type:text" json:"reason"`       // 涨停原因/关键事件
	TradeDate  string    `gorm:"size:20;index:idx_sd_code_date" json:"trade_date"`
	AnalyzedAt time.Time `json:"analyzed_at"`
	CreatedAt  time.Time `json:"created_at"`

	// 不落库，仅返回给前端说明行情口径（腾讯实时源才有 QuoteTime）
	QuoteTime   string `gorm:"-" json:"quote_time,omitempty"`
	QuoteSource string `gorm:"-" json:"quote_source,omitempty"`
}

// MarketReview stores daily market review
type MarketReview struct {
	ID           uint    `gorm:"primaryKey" json:"id"`
	TradeDate    string  `gorm:"size:20;uniqueIndex" json:"trade_date"`
	Summary      string  `gorm:"type:longtext" json:"summary"` // 大盘总结
	IndexSH      float64 `json:"index_sh"`                     // 上证
	IndexSZ      float64 `json:"index_sz"`                     // 深证
	IndexCYB     float64 `json:"index_cyb"`                    // 创业板
	IndexSHPct   float64 `json:"index_sh_pct"`
	IndexSZPct   float64 `json:"index_sz_pct"`
	IndexCYBPct  float64 `json:"index_cyb_pct"`
	UpCount      int     `json:"up_count"`
	DownCount    int     `json:"down_count"`
	LimitUp      int     `json:"limit_up"`
	LimitDown    int     `json:"limit_down"`
	FlatCount    int     `json:"flat_count"`
	BrokenCount  int     `json:"broken_count"`
	HighestBoard int     `json:"highest_board"`

	// 图表用：三大指数近 N 日收盘 + 两市成交额 + 涨跌分布（不落库，读接口时按需计算）
	IndexTrend   []gin.H   `gorm:"-" json:"index_trend,omitempty"`
	VolumeTrend  []gin.H   `gorm:"-" json:"volume_trend,omitempty"`
	Distribution []gin.H   `gorm:"-" json:"distribution,omitempty"`
	Suggestion   string    `gorm:"size:20" json:"suggestion"`    // 加仓/减仓/观望
	MarketTrend  string    `gorm:"size:20" json:"market_trend"`  // 多头/空头/震荡
	HotSectors   string    `gorm:"type:text" json:"hot_sectors"` // 热点板块 JSON
	CreatedAt    time.Time `json:"created_at"`
}

// PushConfig stores push notification settings
type PushConfig struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Channel    string    `gorm:"size:50;uniqueIndex" json:"channel"` // email
	Enabled    bool      `gorm:"default:false" json:"enabled"`
	WebhookURL string    `gorm:"size:500" json:"webhook_url"` // 邮箱渠道存收件地址（逗号分隔多个）
	Extra      string    `gorm:"type:text" json:"extra"`      // JSON: smtp_host, smtp_port, email_from, email_pass
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func init() {
	// Will be migrated in AutoMigrateDashboardModels
}

// AutoMigrateDecisionModels migrates decision-related models
func AutoMigrateDecisionModels(db interface {
	AutoMigrate(dst ...interface{}) error
}) {
	db.AutoMigrate(
		&StockDecision{},
		&MarketReview{},
		&PushConfig{},
	)
	log.Println("[Decision] Stock decision models migrated")
}

// ==================== API Handlers ====================

// AnalyzeStock handles POST /api/decision/analyze
func (h *Handler) AnalyzeStock(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		var body struct {
			Code string `json:"code"`
		}
		if err := c.BindJSON(&body); err == nil {
			code = body.Code
		}
	}
	if code == "" {
		response.Error(c, 400, "股票代码不能为空")
		return
	}

	// Normalize code
	code = strings.TrimSpace(code)

	// 1. Get stock quote
	quote := fetchStockQuoteForDecision(code)
	if quote == nil {
		response.Error(c, 404, "获取股票数据失败，请检查代码")
		return
	}

	// 2. Call AI for analysis
	analysis := callAIForStockAnalysis(code, quote)

	// 3. Save to DB
	tradeDate := time.Now().Format("2006-01-02")
	decision := StockDecision{
		Code:       code,
		Name:       quote.Name,
		Price:      quote.Price,
		ChangePct:  quote.ChangePct,
		Insights:   analysis.Insights,
		Suggestion: analysis.Suggestion,
		Trend:      analysis.Trend,
		Sentiment:  analysis.Sentiment,
		BuyPrice1:  analysis.BuyPrice1,
		BuyPrice2:  analysis.BuyPrice2,
		StopLoss:   analysis.StopLoss,
		TakeProfit: analysis.TakeProfit,
		Reason:     analysis.Reason,
		TradeDate:  tradeDate,
		AnalyzedAt: time.Now(),

		QuoteTime:   quote.QuoteTime,
		QuoteSource: quote.Source,
	}

	// Upsert
	var existing StockDecision
	if err := repository.DB.Where("code = ? AND trade_date = ?", code, tradeDate).
		Order("analyzed_at DESC").First(&existing).Error; err == nil {
		repository.DB.Model(&existing).Updates(map[string]interface{}{
			"price":       decision.Price,
			"change_pct":  decision.ChangePct,
			"insights":    decision.Insights,
			"suggestion":  decision.Suggestion,
			"trend":       decision.Trend,
			"sentiment":   decision.Sentiment,
			"buy_price_1": decision.BuyPrice1,
			"buy_price_2": decision.BuyPrice2,
			"stop_loss":   decision.StopLoss,
			"take_profit": decision.TakeProfit,
			"reason":      decision.Reason,
			"analyzed_at": decision.AnalyzedAt,
		})
		decision.ID = existing.ID
	} else {
		repository.DB.Create(&decision)
	}

	response.Success(c, decision)
}

// GetStockDecisionHistory handles GET /api/decision/history
func (h *Handler) GetStockDecisionHistory(c *gin.Context) {
	code := c.Query("code")
	limit := 20

	decisions := make([]StockDecision, 0)
	query := repository.DB.Order("analyzed_at DESC").Limit(limit)
	if code != "" {
		query = query.Where("code = ?", code)
	}
	query.Find(&decisions)

	response.Success(c, decisions)
}

// GetMarketReviewAPI handles GET /api/decision/market-review
func (h *Handler) GetMarketReviewAPI(c *gin.Context) {
	tradeDate := c.DefaultQuery("trade_date", "")

	var review MarketReview
	query := repository.DB.Order("trade_date DESC")
	if tradeDate != "" {
		query = query.Where("trade_date = ?", tradeDate)
	}

	if err := query.First(&review).Error; err != nil {
		// Generate fresh market review
		review = generateMarketReview()
		if review.TradeDate != "" {
			repository.DB.Create(&review)
		}
	}

	// 图表/统计字段每次读都按真实数据重算（不落库）
	enrichMarketReview(&review)

	response.Success(c, review)
}

// RunMarketReview handles POST /api/decision/market-review
func (h *Handler) RunMarketReview(c *gin.Context) {
	review := generateMarketReview()
	if review.TradeDate != "" {
		var existing MarketReview
		if err := repository.DB.Where("trade_date = ?", review.TradeDate).First(&existing).Error; err == nil {
			repository.DB.Model(&existing).Updates(map[string]interface{}{
				"summary":       review.Summary,
				"index_sh":      review.IndexSH,
				"index_sz":      review.IndexSZ,
				"index_cyb":     review.IndexCYB,
				"index_sh_pct":  review.IndexSHPct,
				"index_sz_pct":  review.IndexSZPct,
				"index_cyb_pct": review.IndexCYBPct,
				"up_count":      review.UpCount,
				"down_count":    review.DownCount,
				"limit_up":      review.LimitUp,
				"highest_board": review.HighestBoard,
				"suggestion":    review.Suggestion,
				"market_trend":  review.MarketTrend,
				"hot_sectors":   review.HotSectors,
			})
			review.ID = existing.ID
		} else {
			repository.DB.Create(&review)
		}
	}
	enrichMarketReview(&review)
	response.Success(c, review)
}

// GetPushConfigs handles GET /api/decision/push-configs
func (h *Handler) GetPushConfigs(c *gin.Context) {
	configs := make([]PushConfig, 0)
	repository.DB.Where("channel = ?", "email").Find(&configs)

	// Ensure default channels exist
	channels := []string{"email"}
	for _, ch := range channels {
		found := false
		for _, cfg := range configs {
			if cfg.Channel == ch {
				found = true
				break
			}
		}
		if !found {
			newCfg := PushConfig{Channel: ch, Enabled: false}
			repository.DB.Create(&newCfg)
			configs = append(configs, newCfg)
		}
	}

	response.Success(c, configs)
}

// UpdatePushConfig handles PUT /api/decision/push-configs/:channel
func (h *Handler) UpdatePushConfig(c *gin.Context) {
	channel := c.Param("channel")
	if channel != "email" {
		response.Error(c, 400, "不支持的推送渠道")
		return
	}
	var body struct {
		Enabled    *bool   `json:"enabled"`
		WebhookURL *string `json:"webhook_url"`
		Extra      *string `json:"extra"`
	}
	if err := c.BindJSON(&body); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}

	var config PushConfig
	if err := repository.DB.Where("channel = ?", channel).First(&config).Error; err != nil {
		config = PushConfig{Channel: channel}
		repository.DB.Create(&config)
	}

	// 只更新请求里出现的字段，避免保存模板时把邮箱/SMTP 配置清空
	updates := map[string]interface{}{}
	if body.Enabled != nil {
		updates["enabled"] = *body.Enabled
	}
	if body.WebhookURL != nil {
		updates["webhook_url"] = *body.WebhookURL
	}
	if body.Extra != nil {
		updates["extra"] = *body.Extra
	}
	if len(updates) > 0 {
		repository.DB.Model(&config).Updates(updates)
	}

	// Reload to return fresh data
	repository.DB.Where("channel = ?", channel).First(&config)
	response.Success(c, config)
}

// TestPushNotification handles POST /api/decision/push-test/:channel
func (h *Handler) TestPushNotification(c *gin.Context) {
	channel := c.Param("channel")

	var config PushConfig
	if err := repository.DB.Where("channel = ?", channel).First(&config).Error; err != nil {
		response.Error(c, 404, "推送渠道未配置")
		return
	}

	err := sendTestNotification(config)
	if err != nil {
		response.Error(c, 500, fmt.Sprintf("推送测试失败: %v", err))
		return
	}

	response.Success(c, gin.H{"message": "测试推送已发送"})
}

// ==================== AI Analysis Logic ====================

type stockQuoteInfo struct {
	Code      string
	Name      string
	Price     float64
	ChangePct float64
	PreClose  float64
	High      float64
	Low       float64
	Volume    float64
	Amount    float64
	QuoteTime string // 行情时间 HH:MM:SS（腾讯实时源才有）
	Source    string // realtime / eod
}

type aiAnalysisResult struct {
	Insights   string
	Suggestion string
	Trend      string
	Sentiment  int
	BuyPrice1  float64
	BuyPrice2  float64
	StopLoss   float64
	TakeProfit float64
	Reason     string
}

// stockNameFromDB 从 ts_stock_basics 取股票名（腾讯/新浪返回 GBK，直接解析会乱码）。
func stockNameFromDB(code string) string {
	var name string
	repository.DB.Raw("SELECT name FROM ts_stock_basics WHERE symbol = ? LIMIT 1", code).Scan(&name)
	return strings.TrimSpace(name)
}

// fetchQuoteFromTencent 腾讯实时行情（本机唯一稳定可用的盘中实时源）。
// 实测：东财 push2 从本机不可达，Tushare daily 只有日终数据 —— 不加这一步，
// 买卖决策盘中就会显示上一交易日收盘价。
func fetchQuoteFromTencent(code string) *stockQuoteInfo {
	prefix := "sz"
	switch {
	case strings.HasPrefix(code, "6"), strings.HasPrefix(code, "5"), strings.HasPrefix(code, "9"):
		prefix = "sh"
	case strings.HasPrefix(code, "4"), strings.HasPrefix(code, "8"), strings.HasPrefix(code, "92"):
		prefix = "bj"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://qt.gtimg.cn/q="+prefix+code, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Referer", "https://gu.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0")

	resp, err := rtHTTPClient.Do(req)
	if err != nil {
		log.Printf("[Decision] tencent quote error: %v", err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	raw := string(body)
	idx := strings.Index(raw, "=\"")
	if idx < 0 {
		return nil
	}
	payload := strings.Trim(raw[idx+2:], "\";\n ")
	f := strings.Split(payload, "~")
	// 3 现价 4 昨收 32 涨跌幅 33 最高 34 最低 36 成交量(手) 37 成交额(万元)
	if len(f) < 38 {
		return nil
	}
	price := rtAtof(f[3])
	if price <= 0 {
		return nil
	}
	name := stockNameFromDB(code)
	if name == "" {
		name = getStockNameFromTushare(code)
	}
	quoteTime := ""
	if ts := f[30]; len(ts) >= 14 { // 20261201133436
		quoteTime = ts[8:10] + ":" + ts[10:12] + ":" + ts[12:14]
	}
	return &stockQuoteInfo{
		Code:      code,
		Name:      name,
		Price:     price,
		ChangePct: rtAtof(f[32]),
		PreClose:  rtAtof(f[4]),
		High:      rtAtof(f[33]),
		Low:       rtAtof(f[34]),
		Volume:    rtAtof(f[36]) * 100,   // 手 -> 股
		Amount:    rtAtof(f[37]) * 10000, // 万元 -> 元
		QuoteTime: quoteTime,
		Source:    "realtime",
	}
}

func fetchStockQuoteForDecision(code string) *stockQuoteInfo {
	// Normalize code - remove market prefix
	pureCode := code
	secid := ""
	if strings.HasPrefix(code, "6") || strings.HasPrefix(code, "5") {
		secid = "1." + code
	} else if strings.HasPrefix(code, "0") || strings.HasPrefix(code, "3") {
		secid = "0." + code
	} else if strings.HasPrefix(code, "sh") || strings.HasPrefix(code, "sz") {
		if strings.HasPrefix(code, "sh") {
			secid = "1." + code[2:]
			pureCode = code[2:]
		} else {
			secid = "0." + code[2:]
			pureCode = code[2:]
		}
	} else {
		secid = "1." + code // default to SH
	}

	log.Printf("[Decision] Fetching quote for code=%s pureCode=%s secid=%s", code, pureCode, secid)

	// Method 0: 腾讯实时（盘中唯一能拿到"当天"的数据；Tushare daily 只有日终）
	if rtQuote := fetchQuoteFromTencent(pureCode); rtQuote != nil {
		log.Printf("[Decision] Got realtime quote from Tencent: %s(%.2f %+.2f%%)", rtQuote.Name, rtQuote.Price, rtQuote.ChangePct)
		return rtQuote
	}

	// Method 1: Tushare daily API - 日终数据，收盘后才有当天值
	quote := fetchQuoteFromTushareDaily(pureCode)
	if quote != nil {
		log.Printf("[Decision] Got quote from Tushare daily API: %s(%.2f)", quote.Name, quote.Price)
		return quote
	}

	// Method 2: push2.eastmoney.com
	quote = fetchQuoteFromPush2(secid, pureCode)
	if quote != nil {
		return quote
	}

	// Method 3: Try the other market prefix (SH<->SZ)
	altSecid := ""
	if strings.HasPrefix(secid, "1.") {
		altSecid = "0." + pureCode
	} else {
		altSecid = "1." + pureCode
	}
	quote = fetchQuoteFromPush2(altSecid, pureCode)
	if quote != nil {
		return quote
	}

	// Method 4: push2his.eastmoney.com (alternative endpoint)
	quote = fetchQuoteFromPush2His(secid, pureCode)
	if quote != nil {
		return quote
	}

	// Method 5: AkShare microservice fallback
	quote = fetchQuoteFromAkShare(pureCode)
	if quote != nil {
		return quote
	}

	// Method 6: AkShare individual stock info (doesn't rely on real-time spot)
	quote = fetchQuoteFromAkShareIndividual(pureCode)
	if quote != nil {
		return quote
	}

	log.Printf("[Decision] All quote fetch methods failed for code=%s", code)
	return nil
}

// fetchQuoteFromTushareDaily gets stock quote from Tushare daily API
// This is the MOST RELIABLE method when running on a Chinese server with Tushare access
func fetchQuoteFromTushareDaily(code string) *stockQuoteInfo {
	// Convert to Tushare ts_code format: 600519 -> 600519.SH, 000001 -> 000001.SZ
	tsCode := code
	if !strings.Contains(code, ".") {
		if strings.HasPrefix(code, "6") || strings.HasPrefix(code, "5") || strings.HasPrefix(code, "9") {
			tsCode = code + ".SH"
		} else {
			tsCode = code + ".SZ"
		}
	}

	// Try today first, then look back up to 10 days for the latest trading data
	now := time.Now()
	for i := 0; i < 10; i++ {
		d := now.AddDate(0, 0, -i)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		tradeDate := d.Format("20060102")

		resp, err := callTushareAPI("daily", map[string]string{
			"ts_code":    tsCode,
			"trade_date": tradeDate,
		}, "ts_code,trade_date,open,high,low,close,pre_close,change,pct_chg,vol,amount")
		if err != nil {
			log.Printf("[Decision] Tushare daily error for %s on %s: %v", tsCode, tradeDate, err)
			continue
		}

		rows := tushareDataToMap(resp)
		if len(rows) == 0 {
			continue
		}

		row := rows[0]
		price := tsFloat(row, "close")
		if price == 0 {
			continue
		}

		// Get stock name from Tushare stock_basic
		name := getStockNameFromTushare(tsCode)
		if name == "" {
			name = code
		}

		log.Printf("[Decision] Tushare Quote OK: %s(%s) price=%.2f date=%s", name, code, price, tradeDate)
		return &stockQuoteInfo{
			Code:      code,
			Name:      name,
			Price:     price,
			ChangePct: tsFloat(row, "pct_chg"),
			PreClose:  tsFloat(row, "pre_close"),
			High:      tsFloat(row, "high"),
			Low:       tsFloat(row, "low"),
			Volume:    tsFloat(row, "vol"),
			Amount:    tsFloat(row, "amount"),
		}
	}

	log.Printf("[Decision] Tushare daily: no data found for %s", tsCode)
	return nil
}

// getStockNameFromTushare gets stock name using Tushare stock_basic API
func getStockNameFromTushare(tsCode string) string {
	resp, err := callTushareAPI("stock_basic", map[string]string{
		"ts_code": tsCode,
	}, "ts_code,name")
	if err != nil {
		return ""
	}
	rows := tushareDataToMap(resp)
	if len(rows) == 0 {
		return ""
	}
	return tsString(rows[0], "name")
}

// fetchQuoteFromAkShare gets stock quote from the AkShare Python microservice
func fetchQuoteFromAkShare(code string) *stockQuoteInfo {
	url := fmt.Sprintf("http://127.0.0.1:9090/stock_quote?code=%s", code)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("[Decision] AkShare quote error: %v", err)
		return nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		log.Printf("[Decision] AkShare quote parse error: %v", err)
		return nil
	}

	respCode, _ := raw["code"].(float64)
	if respCode != 0 {
		log.Printf("[Decision] AkShare quote not found for %s", code)
		return nil
	}

	data, ok := raw["data"].(map[string]interface{})
	if !ok || data == nil {
		return nil
	}

	price := safeFloat(data, "price")
	if price == 0 {
		return nil
	}

	name := safeString(data, "name")
	changePct := safeFloat(data, "change_pct")
	preClose := safeFloat(data, "pre_close")
	high := safeFloat(data, "high")
	low := safeFloat(data, "low")
	volume := safeFloat(data, "volume")
	amount := safeFloat(data, "amount")
	stockCode := safeString(data, "code")
	if stockCode == "" {
		stockCode = code
	}

	log.Printf("[Decision] AkShare Quote OK: %s(%s) price=%.2f pct=%.2f%%", name, stockCode, price, changePct)
	return &stockQuoteInfo{
		Code:      stockCode,
		Name:      name,
		Price:     price,
		ChangePct: changePct,
		PreClose:  preClose,
		High:      high,
		Low:       low,
		Volume:    volume,
		Amount:    amount,
	}
}

// fetchQuoteFromAkShareIndividual gets stock quote from AkShare using stock_individual_info_em
// This endpoint queries a single stock directly, more reliable than full market spot
func fetchQuoteFromAkShareIndividual(code string) *stockQuoteInfo {
	url := fmt.Sprintf("http://127.0.0.1:9090/stock_individual?code=%s", code)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("[Decision] AkShare individual error: %v", err)
		return nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}

	respCode, _ := raw["code"].(float64)
	if respCode != 0 {
		return nil
	}

	data, ok := raw["data"].(map[string]interface{})
	if !ok || data == nil {
		return nil
	}

	price := safeFloat(data, "price")
	if price == 0 {
		return nil
	}

	name := safeString(data, "name")
	log.Printf("[Decision] AkShare Individual OK: %s(%s) price=%.2f", name, code, price)
	return &stockQuoteInfo{
		Code:      code,
		Name:      name,
		Price:     price,
		ChangePct: safeFloat(data, "change_pct"),
		PreClose:  safeFloat(data, "pre_close"),
		High:      safeFloat(data, "high"),
		Low:       safeFloat(data, "low"),
		Volume:    safeFloat(data, "volume"),
		Amount:    safeFloat(data, "amount"),
	}
}

func fetchQuoteFromPush2(secid, code string) *stockQuoteInfo {
	url := fmt.Sprintf("https://push2.eastmoney.com/api/qt/stock/get?secid=%s&fields=f43,f44,f45,f46,f47,f48,f57,f58,f60,f170", secid)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("[Decision] push2 quote fetch error: %v", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		log.Printf("[Decision] push2 HTTP status %d for secid=%s", resp.StatusCode, secid)
		return nil
	}

	body, _ := io.ReadAll(resp.Body)
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		log.Printf("[Decision] push2 parse error: %v, body=%s", err, string(body[:min(200, len(body))]))
		return nil
	}

	data, ok := raw["data"].(map[string]interface{})
	if !ok || data == nil {
		log.Printf("[Decision] push2 no data for secid=%s", secid)
		return nil
	}

	// Handle the case where f43 might be "-" (non-trading or suspended stock)
	price := decisionSafeFloat(data, "f43")
	if price == 0 {
		log.Printf("[Decision] push2 price=0 for secid=%s (possible holiday or suspended)", secid)
		return nil
	}

	// Eastmoney returns price fields in cents (divided by 100)
	price = price / 100
	preClose := decisionSafeFloat(data, "f60") / 100
	high := decisionSafeFloat(data, "f44") / 100
	low := decisionSafeFloat(data, "f45") / 100
	volume := decisionSafeFloat(data, "f47")
	amount := decisionSafeFloat(data, "f48")
	changePct := decisionSafeFloat(data, "f170") / 100
	name := decisionSafeString(data, "f58")
	stockCode := decisionSafeString(data, "f57")
	if stockCode == "" {
		stockCode = code
	}

	if name == "" {
		log.Printf("[Decision] push2 no name for secid=%s", secid)
		return nil
	}

	log.Printf("[Decision] Quote OK: %s(%s) price=%.2f pct=%.2f%%", name, stockCode, price, changePct)
	return &stockQuoteInfo{
		Code:      stockCode,
		Name:      name,
		Price:     price,
		ChangePct: changePct,
		PreClose:  preClose,
		High:      high,
		Low:       low,
		Volume:    volume,
		Amount:    amount,
	}
}

// decisionSafeFloat safely extracts float from Eastmoney API response
// Handles: float64, int, string (including "-" or "--" for no-data)
func decisionSafeFloat(d map[string]interface{}, key string) float64 {
	v, ok := d[key]
	if !ok || v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		if val == "-" || val == "--" || val == "" {
			return 0
		}
		f, _ := strconv.ParseFloat(val, 64)
		return f
	case json.Number:
		f, _ := val.Float64()
		return f
	}
	return 0
}

// decisionSafeString safely extracts string from Eastmoney API response
func decisionSafeString(d map[string]interface{}, key string) string {
	v, ok := d[key]
	if !ok || v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		if val == "-" || val == "--" {
			return ""
		}
		return val
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	}
	return fmt.Sprintf("%v", v)
}

func fetchQuoteFromPush2His(secid, code string) *stockQuoteInfo {
	// Use push2his for historical/alternative quote
	url := fmt.Sprintf("https://push2his.eastmoney.com/api/qt/stock/get?secid=%s&fields=f43,f44,f45,f46,f47,f48,f57,f58,f60,f170", secid)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil
	}

	body, _ := io.ReadAll(resp.Body)
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}

	data, ok := raw["data"].(map[string]interface{})
	if !ok || data == nil {
		return nil
	}

	price := decisionSafeFloat(data, "f43")
	if price == 0 {
		return nil
	}
	price = price / 100
	name := decisionSafeString(data, "f58")
	if name == "" {
		return nil
	}

	preClose := decisionSafeFloat(data, "f60") / 100
	high := decisionSafeFloat(data, "f44") / 100
	low := decisionSafeFloat(data, "f45") / 100
	volume := decisionSafeFloat(data, "f47")
	amount := decisionSafeFloat(data, "f48")
	changePct := decisionSafeFloat(data, "f170") / 100
	stockCode := decisionSafeString(data, "f57")
	if stockCode == "" {
		stockCode = code
	}

	return &stockQuoteInfo{
		Code:      stockCode,
		Name:      name,
		Price:     price,
		ChangePct: changePct,
		PreClose:  preClose,
		High:      high,
		Low:       low,
		Volume:    volume,
		Amount:    amount,
	}
}

func callAIForStockAnalysis(code string, quote *stockQuoteInfo) aiAnalysisResult {
	// Get AI provider config
	aiBaseURL, aiKey, aiModel := getDecisionAIConfig()

	if aiBaseURL == "" || aiKey == "" {
		// Return a template-based analysis if AI not configured
		return generateTemplateAnalysis(quote)
	}

	prompt := fmt.Sprintf(`你是一位专业的A股分析师。请分析以下股票并给出交易建议。

股票信息：
- 名称: %s
- 代码: %s  
- 当前价: %.2f
- 涨跌幅: %.2f%%
- 昨收价: %.2f
- 最高价: %.2f
- 最低价: %.2f

请以JSON格式返回分析结果（不要包含markdown标记）:
{
  "insights": "50-150字的分析要点，包含技术面和消息面",
  "suggestion": "买入/卖出/观望/加仓 (四选一)",
  "trend": "上涨/下跌/震荡/反弹 (四选一)",
  "sentiment": 0-100的情绪分数,
  "buy_price_1": 理想买入价(数字),
  "buy_price_2": 二次买入价(数字),
  "stop_loss": 止损价(数字),
  "take_profit": 止盈目标价(数字),
  "reason": "20字以内的关键分析理由"
}`, quote.Name, code, quote.Price, quote.ChangePct, quote.PreClose, quote.High, quote.Low)

	result := callLLMAPI(aiBaseURL, aiKey, aiModel, prompt)
	if result == "" {
		return generateTemplateAnalysis(quote)
	}

	// Parse AI response
	var parsed struct {
		Insights   string  `json:"insights"`
		Suggestion string  `json:"suggestion"`
		Trend      string  `json:"trend"`
		Sentiment  int     `json:"sentiment"`
		BuyPrice1  float64 `json:"buy_price_1"`
		BuyPrice2  float64 `json:"buy_price_2"`
		StopLoss   float64 `json:"stop_loss"`
		TakeProfit float64 `json:"take_profit"`
		Reason     string  `json:"reason"`
	}

	// Clean response - remove markdown code blocks if present
	cleaned := strings.TrimSpace(result)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		log.Printf("[Decision] AI response parse error: %v, raw: %s", err, result[:min(200, len(result))])
		return generateTemplateAnalysis(quote)
	}

	return aiAnalysisResult{
		Insights:   parsed.Insights,
		Suggestion: parsed.Suggestion,
		Trend:      parsed.Trend,
		Sentiment:  parsed.Sentiment,
		BuyPrice1:  parsed.BuyPrice1,
		BuyPrice2:  parsed.BuyPrice2,
		StopLoss:   parsed.StopLoss,
		TakeProfit: parsed.TakeProfit,
		Reason:     parsed.Reason,
	}
}

func generateTemplateAnalysis(quote *stockQuoteInfo) aiAnalysisResult {
	// Heuristic-based template analysis when AI is not configured
	suggestion := "观望"
	trend := "震荡"
	sentiment := 50

	if quote.ChangePct > 5 {
		suggestion = "观望"
		trend = "上涨"
		sentiment = 75
	} else if quote.ChangePct > 2 {
		suggestion = "观望"
		trend = "上涨"
		sentiment = 65
	} else if quote.ChangePct < -5 {
		suggestion = "观望"
		trend = "下跌"
		sentiment = 25
	} else if quote.ChangePct < -2 {
		suggestion = "观望"
		trend = "下跌"
		sentiment = 35
	}

	// Calculate strategy points
	buyPrice1 := quote.Price * 0.97
	buyPrice2 := quote.Price * 0.95
	stopLoss := quote.Price * 0.92
	takeProfit := quote.Price * 1.08

	insights := fmt.Sprintf("%s（%s）当前价%.2f元，涨跌幅%.2f%%。技术面分析：股价处于%s趋势，建议%s。请配置AI模型后获取更精准的分析结果。",
		quote.Name, quote.Code, quote.Price, quote.ChangePct, trend, suggestion)

	return aiAnalysisResult{
		Insights:   insights,
		Suggestion: suggestion,
		Trend:      trend,
		Sentiment:  sentiment,
		BuyPrice1:  buyPrice1,
		BuyPrice2:  buyPrice2,
		StopLoss:   stopLoss,
		TakeProfit: takeProfit,
		Reason:     "模板分析，请配置AI模型",
	}
}

// Built-in Deepseek V4 model configuration (hardcoded fallback)
var (
	builtinAIBaseURL    = "https://api.deepseek.com"
	builtinAIAPIKey     = os.Getenv("AI_DECISION_API_KEY") // 仅从环境变量读取
	builtinAIModel      = "deepseek-v4-pro"
	builtinAIFlashModel = "deepseek-v4-flash" // 快速模型用于资讯生成
)

func getDecisionAIConfig() (baseURL, apiKey, modelName string) {
	// Priority: Check system_configs for decision AI settings
	var configs []model.SystemConfig
	repository.DB.Where("config_key LIKE 'ai_decision_%'").Find(&configs)

	for _, cfg := range configs {
		switch cfg.ConfigKey {
		case "ai_decision_base_url":
			baseURL = cfg.ConfigValue
		case "ai_decision_api_key":
			apiKey = cfg.ConfigValue
		case "ai_decision_model":
			modelName = cfg.ConfigValue
		}
	}

	// Fallback to AI providers table
	if baseURL == "" || apiKey == "" {
		var provider model.AIProvider
		if err := repository.DB.Where("is_enabled = ? AND category = 'llm'", true).
			Order("is_default DESC").First(&provider).Error; err == nil {
			if baseURL == "" {
				baseURL = provider.BaseURL
			}
			if apiKey == "" {
				apiKey = provider.APIKey
			}
			if modelName == "" {
				modelName = provider.Model
			}
		}
	}

	// Final fallback: built-in Deepseek V4 config
	if baseURL == "" {
		baseURL = builtinAIBaseURL
	}
	if apiKey == "" {
		apiKey = builtinAIAPIKey
	}
	if modelName == "" {
		modelName = builtinAIModel
	}

	return
}

// callLLMForReview calls the LLM with a plain-text system prompt for market review
// This avoids the JSON-output system prompt used in callLLMAPI
func callLLMForReview(baseURL, apiKey, model, prompt string) string {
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
			{"role": "system", "content": "你是专业A股分析师，请用简洁的纯文本回答，不要使用JSON格式或markdown格式。"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
		"max_tokens":  1000,
	}

	if strings.Contains(strings.ToLower(model), "deepseek") {
		reqBody["temperature"] = 0
		delete(reqBody, "max_tokens")
		reqBody["max_completion_tokens"] = 1000
	}

	jsonBody, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", endpoint, strings.NewReader(string(jsonBody)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[Decision] Review AI API error: %v", err)
		return ""
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		log.Printf("[Decision] Review AI API status %d: %s", resp.StatusCode, string(body[:min(200, len(body))]))
		return ""
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return ""
	}
	if len(result.Choices) > 0 {
		content := result.Choices[0].Message.Content
		if content == "" && result.Choices[0].Message.ReasoningContent != "" {
			content = result.Choices[0].Message.ReasoningContent
		}
		return content
	}
	return ""
}

func callLLMAPI(baseURL, apiKey, model, prompt string) string {
	if baseURL == "" || apiKey == "" {
		return ""
	}

	// Ensure baseURL ends with /v1/chat/completions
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
			{"role": "system", "content": "你是专业A股分析师，严格按JSON格式输出分析结果。不要使用markdown代码块，直接输出纯JSON。"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
		"max_tokens":  4000,
	}

	// For Deepseek V4, adjust parameters to ensure content is returned properly
	if strings.Contains(strings.ToLower(model), "deepseek") {
		reqBody["temperature"] = 0
		// Deepseek V4 doesn't need max_tokens, uses max_completion_tokens
		delete(reqBody, "max_tokens")
		reqBody["max_completion_tokens"] = 4000
	}

	jsonBody, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", endpoint, strings.NewReader(string(jsonBody)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[Decision] AI API error: %v", err)
		return ""
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		log.Printf("[Decision] AI API status %d: %s", resp.StatusCode, string(body[:min(200, len(body))]))
		return ""
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		log.Printf("[Decision] AI response unmarshal error: %v, body: %s", err, string(body[:min(300, len(body))]))
		return ""
	}
	if len(result.Choices) > 0 {
		content := result.Choices[0].Message.Content
		// Deepseek V4 may return analysis in reasoning_content when content is empty
		if content == "" && result.Choices[0].Message.ReasoningContent != "" {
			content = result.Choices[0].Message.ReasoningContent
			log.Printf("[Decision] Using reasoning_content from Deepseek V4 (content was empty)")
		}
		if content != "" {
			log.Printf("[Decision] AI response received, length=%d", len(content))
		}
		return content
	}
	log.Printf("[Decision] AI response has no choices")
	return ""
}

// ==================== Market Review ====================

// ==================== 大盘复盘 · 图表数据（真实值，不用随机数） ====================

type mrChartEntry struct {
	at     time.Time
	index  []gin.H
	volume []gin.H
}

var (
	mrChartMu    sync.Mutex
	mrChartCache = map[string]mrChartEntry{}
)

// fetchMarketReviewTrends 三大指数近 N 个交易日收盘 + 两市每日总成交额（亿元）。
// 数据源：Tushare index_daily（000001.SH / 399001.SZ / 399006.SZ + 399106.SZ / 899050.BJ 成交额）。
func fetchMarketReviewTrends(dateKey string, days int) ([]gin.H, []gin.H) {
	if days <= 0 || days > 30 {
		days = 5
	}
	cacheKey := dateKey + "|" + strconv.Itoa(days)
	mrChartMu.Lock()
	if e, ok := mrChartCache[cacheKey]; ok && time.Since(e.at) < 5*time.Minute {
		mrChartMu.Unlock()
		return e.index, e.volume
	}
	mrChartMu.Unlock()

	t, err := time.Parse("20060102", dateKey)
	if err != nil {
		return nil, nil
	}
	start := t.AddDate(0, 0, -25).Format("20060102")

	shClose, shAmount := atIndexDaily("000001.SH", start, dateKey)
	szClose, _ := atIndexDaily("399001.SZ", start, dateKey)
	cybClose, _ := atIndexDaily("399006.SZ", start, dateKey)
	_, szAmount := atIndexDaily("399106.SZ", start, dateKey)
	_, bjAmount := atIndexDaily("899050.BJ", start, dateKey)
	if len(shClose) == 0 {
		return nil, nil
	}

	dates := make([]string, 0, len(shClose))
	for d := range shClose {
		if d <= dateKey {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)
	if len(dates) > days {
		dates = dates[len(dates)-days:]
	}

	index := make([]gin.H, 0, len(dates))
	volume := make([]gin.H, 0, len(dates))
	for _, d := range dates {
		index = append(index, gin.H{
			"date": d,
			"sh":   math.Round(shClose[d]*100) / 100,
			"sz":   math.Round(szClose[d]*100) / 100,
			"cyb":  math.Round(cybClose[d]*100) / 100,
		})
		// 千元 -> 亿元
		amountYi := (shAmount[d] + szAmount[d] + bjAmount[d]) / 1e5
		volume = append(volume, gin.H{
			"date":      d,
			"amount_yi": math.Round(amountYi),
		})
	}

	mrChartMu.Lock()
	mrChartCache[cacheKey] = mrChartEntry{at: time.Now(), index: index, volume: volume}
	mrChartMu.Unlock()
	return index, volume
}

// enrichMarketReview 给复盘补上真实统计口径：跌停数 / 平盘数 / 最高连板 / 三大指数走势 / 成交额走势。
// 落库行里没有这些，所以每次读接口都重新算（带 5 分钟缓存）。
func enrichMarketReview(review *MarketReview) {
	dateKey := strings.ReplaceAll(review.TradeDate, "-", "")
	if len(dateKey) != 8 {
		dateKey = findLatestTradeDateStr()
	}

	// 1) 涨停池：跌停数 / 最高连板（ts_limit_lists，同花顺口径）
	var upCount, downCount int64
	repository.DB.Model(&TsLimitList{}).Where("trade_date = ? AND `limit` = 'U'", dateKey).Count(&upCount)
	repository.DB.Model(&TsLimitList{}).Where("trade_date = ? AND `limit` = 'D'", dateKey).Count(&downCount)
	var maxTimes int
	repository.DB.Model(&TsLimitList{}).Where("trade_date = ? AND `limit` = 'U'", dateKey).
		Select("COALESCE(MAX(limit_times),0)").Scan(&maxTimes)
	if downCount > 0 {
		review.LimitDown = int(downCount)
	}
	if maxTimes > review.HighestBoard {
		review.HighestBoard = maxTimes
	}

	// 2) 情绪快照（平盘数 / 跌停 / 最高板兜底）
	var senti model.MarketSentiment
	if err := repository.DB.Where("trade_date = ?", review.TradeDate).First(&senti).Error; err == nil {
		if review.FlatCount == 0 {
			review.FlatCount = senti.FlatCount
		}
		if review.LimitDown == 0 {
			review.LimitDown = senti.LimitDownCount
		}
		if review.BrokenCount == 0 {
			review.BrokenCount = senti.BrokenCount
		}
		if review.HighestBoard == 0 {
			review.HighestBoard = senti.HighestBoard
		}
	}

	// 3) 今天：用实时快照覆盖（涨跌家数/跌停/平盘/涨停）
	if dateKey == time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102") {
		if snap := getRealtimeSnapshot(); snap != nil && snap.TradeDate == dateKey {
			review.UpCount = snap.UpCount
			review.DownCount = snap.DownCount
			review.FlatCount = snap.FlatCount
			review.LimitDown = snap.LimitDown
			review.LimitUp = snap.LimitUp
			review.BrokenCount = snap.Broken
			review.Distribution = snap.Distribution
		}
	}

	// 4) 图表：三大指数近 5 日走势 + 每日成交额
	review.IndexTrend, review.VolumeTrend = fetchMarketReviewTrends(dateKey, 5)
}

func generateMarketReview() MarketReview {
	tradeDate := findLatestTradeDateStr()
	displayDate := formatTradeDateForDisplay(tradeDate)

	// Get market data from Tushare daily
	snapshot := fetchTushareMarketDaily(tradeDate)

	review := MarketReview{
		TradeDate: displayDate,
	}

	if snapshot != nil {
		review.UpCount = snapshot.UpCount
		review.DownCount = snapshot.DownCount
		review.LimitUp = snapshot.LimitUpCount
	}

	// Fallback: AkShare for up/down counts if Tushare returned zeros
	if review.UpCount == 0 && review.DownCount == 0 {
		// Try Eastmoney up/down index fields first
		emUp, emDown, _ := fetchUpDownFromIndices()
		if emUp > 0 || emDown > 0 {
			review.UpCount = emUp
			review.DownCount = emDown
			log.Printf("[MarketReview] Up/Down from Eastmoney: up=%d, down=%d", emUp, emDown)
		}
	}

	// Fallback: AkShare market_overview for up/down counts
	if review.UpCount == 0 && review.DownCount == 0 {
		akOverview := fetchAkShareMarketOverview(tradeDate)
		if akOverview != nil {
			if up, ok := akOverview["up_count"].(int); ok && up > 0 {
				review.UpCount = up
			}
			if down, ok := akOverview["down_count"].(int); ok && down > 0 {
				review.DownCount = down
			}
			log.Printf("[MarketReview] Up/Down from AkShare overview: up=%d, down=%d", review.UpCount, review.DownCount)
		}
	}

	// Fallback: AkShare for limit_up/down counts
	if review.LimitUp == 0 {
		akUp, akDown, _, akHighest, _, _ := fetchAkShareMarketStats(tradeDate)
		if akUp > 0 {
			review.LimitUp = akUp
			if akHighest > review.HighestBoard {
				review.HighestBoard = akHighest
			}
			log.Printf("[MarketReview] LimitUp from AkShare: up=%d, down=%d, highest=%d", akUp, akDown, akHighest)
		}
	}

	// Get indices
	indices := fetchMajorIndicesRobust()
	for _, idx := range indices {
		code, _ := idx["code"].(string)
		price, _ := idx["price"].(float64)
		pct, _ := idx["change_pct"].(float64)
		switch code {
		case "000001":
			review.IndexSH = price
			review.IndexSHPct = pct
		case "399001":
			review.IndexSZ = price
			review.IndexSZPct = pct
		case "399006":
			review.IndexCYB = price
			review.IndexCYBPct = pct
		}
	}

	// Get sentiment from DB
	var sentiment model.MarketSentiment
	if err := repository.DB.Where("trade_date = ?", displayDate).First(&sentiment).Error; err == nil {
		review.HighestBoard = sentiment.HighestBoard
		if review.LimitUp == 0 {
			review.LimitUp = sentiment.LimitUpCount
		}
		if review.UpCount == 0 {
			review.UpCount = sentiment.UpCount
		}
		if review.DownCount == 0 {
			review.DownCount = sentiment.DownCount
		}
	}

	// Get hot sectors
	conceptHeat := fetchTushareIndustryHeat(tradeDate)
	if len(conceptHeat) == 0 {
		conceptHeat = fetchConceptHeatFromEastmoney()
	}
	if len(conceptHeat) > 5 {
		conceptHeat = conceptHeat[:5]
	}
	if conceptHeat == nil {
		conceptHeat = []gin.H{}
	}
	if hotJSON, err := json.Marshal(conceptHeat); err == nil {
		review.HotSectors = string(hotJSON)
	}

	// Generate AI summary
	aiBaseURL, aiKey, aiModel := getDecisionAIConfig()
	if aiBaseURL != "" && aiKey != "" {
		prompt := fmt.Sprintf(`请对今日A股大盘进行简短复盘总结（100字以内）。数据：
- 上证指数: %.2f (%.2f%%)
- 深证成指: %.2f (%.2f%%)
- 创业板指: %.2f (%.2f%%)
- 上涨: %d家, 下跌: %d家
- 涨停: %d只, 最高板: %d连板
请以纯文本形式给出复盘总结，不要使用JSON格式。在最后一行单独标注"操作建议：加仓/减仓/观望"和"市场趋势：多头/空头/震荡"`,
			review.IndexSH, review.IndexSHPct,
			review.IndexSZ, review.IndexSZPct,
			review.IndexCYB, review.IndexCYBPct,
			review.UpCount, review.DownCount,
			review.LimitUp, review.HighestBoard)

		aiResult := callLLMForReview(aiBaseURL, aiKey, aiModel, prompt)
		if aiResult != "" {
			// Check if AI returned JSON format (e.g. {"summary":"...", "operation":"观望"})
			// If so, extract the summary text
			cleaned := strings.TrimSpace(aiResult)
			if strings.HasPrefix(cleaned, "{") {
				var parsed map[string]interface{}
				if err := json.Unmarshal([]byte(cleaned), &parsed); err == nil {
					if s, ok := parsed["summary"].(string); ok && s != "" {
						review.Summary = s
					}
					if op, ok := parsed["operation"].(string); ok && op != "" {
						review.Suggestion = op
					}
					if tr, ok := parsed["trend"].(string); ok && tr != "" {
						review.MarketTrend = tr
					}
				} else {
					// Not valid JSON, use as-is
					review.Summary = cleaned
				}
			} else {
				review.Summary = cleaned
			}

			// Extract suggestion and trend from text if not already set
			if review.Suggestion == "" {
				if strings.Contains(aiResult, "加仓") {
					review.Suggestion = "加仓"
				} else if strings.Contains(aiResult, "减仓") {
					review.Suggestion = "减仓"
				} else {
					review.Suggestion = "观望"
				}
			}
			if review.MarketTrend == "" {
				if strings.Contains(aiResult, "多头") {
					review.MarketTrend = "多头"
				} else if strings.Contains(aiResult, "空头") {
					review.MarketTrend = "空头"
				} else {
					review.MarketTrend = "震荡"
				}
			}
		}
	}

	if review.Summary == "" {
		// Template summary
		direction := "震荡"
		if review.IndexSHPct > 1 {
			direction = "上涨"
		} else if review.IndexSHPct < -1 {
			direction = "下跌"
		}
		review.Summary = fmt.Sprintf("今日大盘%s，上证指数%.2f点(%.2f%%)，上涨%d家/下跌%d家，涨停%d只。请配置AI模型获取更详细复盘。",
			direction, review.IndexSH, review.IndexSHPct, review.UpCount, review.DownCount, review.LimitUp)
		review.Suggestion = "观望"
		review.MarketTrend = "震荡"
	}

	return review
}

// ==================== Push Notification ====================

func sendTestNotification(config PushConfig) error {
	message := fmt.Sprintf("SMTP 配置验证成功，这是一封测试邮件。\n\n- 时间: %s\n- 渠道: %s",
		time.Now().Format("2006-01-02 15:04:05"), config.Channel)

	if config.Channel != "email" {
		return fmt.Errorf("未知推送渠道: %s", config.Channel)
	}
	return sendEmailMessage(config, message, true)
}

// buildEmailContent 生成固定版式：标题 + 收盘说明 + 三张截图
func buildEmailContent(config PushConfig, message string, isTest bool, shots []dashboardShot) (subject, plain, html string) {
	dateStr := time.Now().Format("2006-01-02")

	var sb strings.Builder
	if isTest {
		subject = "【QuantMind】邮件推送测试"
		sb.WriteString(fmt.Sprintf("## 【%s】收盘看板\n\n这是一封测试邮件，用于验证 SMTP 配置。\n", dateStr))
	} else {
		subject = fmt.Sprintf("【QuantMind】%s 收盘看板", dateStr)
		sb.WriteString(fmt.Sprintf("## 【%s】收盘看板\n\n%s\n\n", dateStr, message))
	}
	for i := range shots {
		sb.WriteString(fmt.Sprintf("**%s**\n\n{{SHOT%d}}\n\n", shots[i].Caption, i))
	}

	mdSrc := sb.String()
	md := goldmark.New()
	var buf bytes.Buffer
	if err := md.Convert([]byte(mdSrc), &buf); err != nil {
		html = "<pre>" + htmlEscape(mdSrc) + "</pre>"
	} else {
		html = buf.String()
	}
	for i, s := range shots {
		img := `<img src="cid:` + s.CID + `" alt="` + htmlEscape(s.Caption) + `" style="width:100%;border:1px solid #e5e7eb;border-radius:8px;display:block">`
		for _, token := range []string{"<p>{{SHOT" + fmt.Sprint(i) + "}}</p>", "{{SHOT" + fmt.Sprint(i) + "}}"} {
			html = strings.Replace(html, token, img, 1)
		}
	}

	// 纯文本版
	var pt strings.Builder
	if isTest {
		pt.WriteString(fmt.Sprintf("【%s】收盘看板\n\n这是一封测试邮件，用于验证 SMTP 配置。\n", dateStr))
	} else {
		pt.WriteString(fmt.Sprintf("【%s】收盘看板\n\n%s\n", dateStr, message))
	}
	for _, s := range shots {
		pt.WriteString("\n" + s.Caption + "\n[截图]\n")
	}
	plain = pt.String()

	html = `<div style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;font-size:14px;line-height:1.7;color:#1f2328;max-width:1000px;margin:0 auto;padding:8px 4px">` + html + `</div>`
	return subject, plain, html
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// writeBase64Body 按 RFC 5321 每行 76 字符折行（smtp.Data 限制单行 ≤ 998 octets）
func writeBase64Body(b *strings.Builder, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	const width = 76
	for len(enc) > width {
		b.WriteString(enc[:width])
		b.WriteString("\r\n")
		enc = enc[width:]
	}
	b.WriteString(enc)
	b.WriteString("\r\n")
}

func sendEmailMessage(config PushConfig, message string, isTest bool) error {
	return sendEmailMessageWithImages(config, message, isTest, nil)
}

type emailEnvelope struct {
	From       string
	Pass       string
	Recipients []string
	Host       string
	Port       string
	Raw        string
}

func buildEmailMessage(config PushConfig, message string, isTest bool, shots []dashboardShot) (emailEnvelope, error) {
	to := strings.TrimSpace(config.WebhookURL)
	if to == "" {
		return emailEnvelope{}, fmt.Errorf("收件邮箱未配置")
	}
	if strings.TrimSpace(config.Extra) == "" {
		return emailEnvelope{}, fmt.Errorf("SMTP配置信息未填写")
	}

	// 兼容 smtp_port 写成字符串 "465" 或数字 465 两种 JSON 形式
	var raw struct {
		SMTPHost  string      `json:"smtp_host"`
		SMTPPort  interface{} `json:"smtp_port"`
		EmailFrom string      `json:"email_from"`
		EmailPass string      `json:"email_pass"`
	}
	if err := json.Unmarshal([]byte(config.Extra), &raw); err != nil {
		return emailEnvelope{}, fmt.Errorf("SMTP配置JSON解析失败: %v", err)
	}

	host := strings.TrimSpace(raw.SMTPHost)
	from := strings.TrimSpace(raw.EmailFrom)
	pass := raw.EmailPass
	port := "465"
	if raw.SMTPPort != nil {
		if p := strings.TrimSpace(fmt.Sprint(raw.SMTPPort)); p != "" {
			port = p
		}
	}
	if host == "" || from == "" || pass == "" {
		return emailEnvelope{}, fmt.Errorf("SMTP配置不完整（需要 smtp_host / email_from / email_pass）")
	}

	// 支持多个收件人：按逗号 / 分号拆分并去重
	recipients := []string{}
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(to, func(r rune) bool { return r == ',' || r == ';' || r == '，' || r == '；' || r == ' ' }) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		recipients = append(recipients, p)
	}
	if len(recipients) == 0 {
		return emailEnvelope{}, fmt.Errorf("收件邮箱未配置")
	}

	subject, plain, html := buildEmailContent(config, message, isTest, shots)
	subjectEnc := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	boundary := fmt.Sprintf("qm-%d", time.Now().UnixNano())

	var msg strings.Builder
	msg.WriteString("From: " + from + "\r\n")
	msg.WriteString("To: " + strings.Join(recipients, ", ") + "\r\n")
	msg.WriteString("Subject: " + subjectEnc + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")

	if len(shots) == 0 {
		msg.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n")
		msg.WriteString("\r\n")
		msg.WriteString("--" + boundary + "\r\n")
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Body(&msg, []byte(plain))
		msg.WriteString("--" + boundary + "\r\n")
		msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Body(&msg, []byte(html))
		msg.WriteString("--" + boundary + "--\r\n")
	} else {
		// multipart/related：正文 alternative + inline 截图（cid）
		altBoundary := boundary + "-alt"
		msg.WriteString("Content-Type: multipart/related; boundary=\"" + boundary + "\"; type=\"multipart/alternative\"\r\n")
		msg.WriteString("\r\n")
		msg.WriteString("--" + boundary + "\r\n")
		msg.WriteString("Content-Type: multipart/alternative; boundary=\"" + altBoundary + "\"\r\n")
		msg.WriteString("\r\n")
		msg.WriteString("--" + altBoundary + "\r\n")
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Body(&msg, []byte(plain))
		msg.WriteString("--" + altBoundary + "\r\n")
		msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Body(&msg, []byte(html))
		msg.WriteString("--" + altBoundary + "--\r\n")
		for _, s := range shots {
			msg.WriteString("--" + boundary + "\r\n")
			msg.WriteString("Content-Type: image/png; name=\"" + s.Filename + "\"\r\n")
			msg.WriteString("Content-Transfer-Encoding: base64\r\n")
			msg.WriteString("Content-ID: <" + s.CID + ">\r\n")
			msg.WriteString("Content-Disposition: inline; filename=\"" + s.Filename + "\"\r\n\r\n")
			writeBase64Body(&msg, s.Data)
		}
		msg.WriteString("--" + boundary + "--\r\n")
	}

	return emailEnvelope{From: from, Pass: pass, Recipients: recipients, Host: host, Port: port, Raw: msg.String()}, nil
}

func sendEmailMessageWithImages(config PushConfig, message string, isTest bool, shots []dashboardShot) error {
	env, err := buildEmailMessage(config, message, isTest, shots)
	if err != nil {
		return err
	}
	from := env.From
	pass := env.Pass
	recipients := env.Recipients
	host := env.Host
	port := env.Port

	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: host}

	var client *smtp.Client
	// 465/994 为隐式 SSL（SMTPS）；其余端口按明文连接后尝试 STARTTLS
	if port == "465" || port == "994" {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
		if err != nil {
			return fmt.Errorf("连接SMTP服务器 %s 失败: %v", addr, err)
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			conn.Close()
			return fmt.Errorf("初始化SMTP客户端失败: %v", err)
		}
		client = c
	} else {
		conn, err := dialer.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("连接SMTP服务器 %s 失败: %v", addr, err)
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			conn.Close()
			return fmt.Errorf("初始化SMTP客户端失败: %v", err)
		}
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err != nil {
				c.Close()
				return fmt.Errorf("STARTTLS失败: %v", err)
			}
		}
		client = c
	}
	defer client.Close()

	if ok, _ := client.Extension("AUTH"); ok {
		if err := client.Auth(smtp.PlainAuth("", from, pass, host)); err != nil {
			return fmt.Errorf("SMTP登录失败（请确认使用邮箱授权码而非登录密码）: %v", err)
		}
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("设置发件人失败: %v", err)
	}
	for _, rcpt := range recipients {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("设置收件人 %s 失败: %v", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("准备邮件正文失败: %v", err)
	}
	if _, err := w.Write([]byte(env.Raw)); err != nil {
		w.Close()
		return fmt.Errorf("写入邮件正文失败: %v", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("发送邮件失败: %v", err)
	}
	_ = client.Quit()

	log.Printf("[Push] Email sent to %s via %s:%s", strings.Join(recipients, ","), host, port)
	return nil
}

// ==================== Stock News Feed ====================

// GetStockNews handles GET /api/decision/news?code=xxx
func (h *Handler) GetStockNews(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		response.Success(c, []gin.H{})
		return
	}

	// Get stock name for search
	name := ""
	var decision StockDecision
	if err := repository.DB.Where("code = ?", code).Order("analyzed_at DESC").First(&decision).Error; err == nil {
		name = decision.Name
	}

	news := fetchStockNewsFromEastmoney(code, name)
	response.Success(c, news)
}

func fetchStockNewsFromEastmoney(code, name string) []gin.H {
	// Use Eastmoney stock comment/news API
	searchKey := code
	if name != "" {
		searchKey = name
	}

	url := fmt.Sprintf("https://searchapi.eastmoney.com/api/Info/Search?appkey=600a9aa1e5084a1ba41720e7bd0f5b0c&type=1&searchkey=%s&pageindex=1&pagesize=8", searchKey)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("[Decision] News fetch error: %v", err)
		return fetchNewsFromDeepseek(code, name)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		log.Printf("[Decision] News API HTTP %d", resp.StatusCode)
		return fetchNewsFromDeepseek(code, name)
	}

	body, _ := io.ReadAll(resp.Body)
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return fetchNewsFromDeepseek(code, name)
	}

	var news []gin.H
	if dataList, ok := raw["Data"].([]interface{}); ok {
		for _, item := range dataList {
			if m, ok := item.(map[string]interface{}); ok {
				title := ""
				summary := ""
				source := ""
				dateStr := ""
				link := ""

				if t, ok := m["Title"].(string); ok {
					title = t
				}
				if s, ok := m["Content"].(string); ok {
					summary = s
					if len(summary) > 120 {
						summary = summary[:120] + "..."
					}
				}
				if s, ok := m["SourceName"].(string); ok {
					source = s
				}
				if d, ok := m["Date"].(string); ok {
					dateStr = d
				}
				if u, ok := m["ArticleUrl"].(string); ok {
					link = u
				}

				if title != "" {
					news = append(news, gin.H{
						"title":   title,
						"summary": summary,
						"source":  source,
						"date":    dateStr,
						"link":    link,
					})
				}
			}
		}
	}

	if len(news) == 0 {
		return fetchNewsFromDeepseek(code, name)
	}

	return news
}

// fetchNewsFromDeepseek uses Deepseek AI to generate stock-related news/analysis
// Called as fallback when Eastmoney news API is unavailable
func fetchNewsFromDeepseek(code, name string) []gin.H {
	if name == "" {
		name = code
	}

	log.Printf("[Decision] Fetching news from Deepseek for %s(%s)", name, code)

	// Use the built-in flash model for news (faster and cheaper)
	baseURL := builtinAIBaseURL
	apiKey := builtinAIAPIKey
	model := builtinAIFlashModel

	prompt := fmt.Sprintf(`请为A股股票 %s（代码：%s）提供最近的相关资讯分析。

请以JSON数组格式返回5-8条资讯，每条包含title、summary、source、date字段。
内容应包括：行业动态、公司基本面、技术面分析、政策影响、市场情绪等方面。
确保信息专业、有参考价值。日期使用今天的日期。

严格按以下JSON格式输出（不要markdown代码块）：
[
  {"title": "标题", "summary": "50-80字摘要", "source": "来源名称", "date": "%s"},
  ...
]`, name, code, time.Now().Format("2006-01-02"))

	result := callLLMAPI(baseURL, apiKey, model, prompt)
	if result == "" {
		log.Printf("[Decision] Deepseek news generation failed for %s", code)
		return generateStaticFallbackNews(code, name)
	}

	// Parse AI response - it should be a JSON array
	cleaned := strings.TrimSpace(result)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var newsItems []struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
		Source  string `json:"source"`
		Date    string `json:"date"`
	}

	if err := json.Unmarshal([]byte(cleaned), &newsItems); err != nil {
		log.Printf("[Decision] Deepseek news parse error: %v, raw: %s", err, cleaned[:min(200, len(cleaned))])
		// Try to extract from possible wrapper object
		var wrapper map[string]interface{}
		if err2 := json.Unmarshal([]byte(cleaned), &wrapper); err2 == nil {
			// Maybe it returned {"news": [...]} or similar
			for _, v := range wrapper {
				if arr, ok := v.([]interface{}); ok {
					resultJSON, _ := json.Marshal(arr)
					json.Unmarshal(resultJSON, &newsItems)
					break
				}
			}
		}
		if len(newsItems) == 0 {
			return generateStaticFallbackNews(code, name)
		}
	}

	news := make([]gin.H, 0, len(newsItems))
	for _, item := range newsItems {
		if item.Title == "" {
			continue
		}
		if item.Date == "" {
			item.Date = time.Now().Format("2006-01-02")
		}
		if item.Source == "" {
			item.Source = "AI分析"
		}
		news = append(news, gin.H{
			"title":   item.Title,
			"summary": item.Summary,
			"source":  item.Source,
			"date":    item.Date,
			"link":    fmt.Sprintf("https://quote.eastmoney.com/%s.html", code),
		})
	}

	if len(news) == 0 {
		return generateStaticFallbackNews(code, name)
	}

	log.Printf("[Decision] Deepseek generated %d news items for %s(%s)", len(news), name, code)
	return news
}

// generateStaticFallbackNews returns a minimal static fallback (last resort)
func generateStaticFallbackNews(code, name string) []gin.H {
	if name == "" {
		name = code
	}
	now := time.Now().Format("2006-01-02")
	return []gin.H{
		{
			"title":   fmt.Sprintf("%s(%s) - 综合分析", name, code),
			"summary": "AI资讯服务暂时不可用，请稍后重试。",
			"source":  "系统提示",
			"date":    now,
			"link":    fmt.Sprintf("https://quote.eastmoney.com/%s.html", code),
		},
	}
}

// ==================== Master Judge (大师研判) ====================

// MasterJudgeAnalyze handles POST /api/decision/master-judge
func (h *Handler) MasterJudgeAnalyze(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		var body struct {
			Code string `json:"code"`
		}
		if err := c.BindJSON(&body); err == nil {
			code = body.Code
		}
	}
	if code == "" {
		response.Error(c, 400, "股票代码不能为空")
		return
	}

	code = strings.TrimSpace(code)

	// 1. Get stock quote
	quote := fetchStockQuoteForDecision(code)

	// 2. Get AI config (server-side, unmasked)
	aiBaseURL, aiKey, aiModel := getDecisionAIConfig()
	if aiKey == "" {
		response.Error(c, 500, "AI模型未配置，请在系统设置中配置API Key")
		return
	}

	// Build comprehensive prompt for 65-master panel analysis
	stockInfo := ""
	if quote != nil {
		stockInfo = fmt.Sprintf(`股票：%s（%s），现价：%.2f，涨跌幅：%.2f%%，昨收：%.2f，最高：%.2f，最低：%.2f`,
			quote.Name, code, quote.Price, quote.ChangePct, quote.PreClose, quote.High, quote.Low)
	} else {
		stockInfo = fmt.Sprintf("股票代码：%s", code)
	}

	prompt := fmt.Sprintf(`你是一个专业的A股分析系统，模拟65位投资大师组成的评审团进行多维度深度研判。

%s

请严格按照以下JSON格式返回分析结果（只返回JSON，不要其他内容，不要markdown代码块）：
{
  "stock_name": "股票名称",
  "overall_score": 65,
  "verdict": "看多或看空或中性",
  "core_conclusion": "一句话核心结论(30字以内)",
  "dimensions": [
    {"name": "估值", "score": 70, "comment": "简短评价(20字)"},
    {"name": "趋势", "score": 60, "comment": "简短评价"},
    {"name": "资金", "score": 55, "comment": "简短评价"},
    {"name": "基本面", "score": 75, "comment": "简短评价"},
    {"name": "情绪", "score": 50, "comment": "简短评价"},
    {"name": "技术", "score": 65, "comment": "简短评价"},
    {"name": "行业", "score": 70, "comment": "简短评价"},
    {"name": "风险", "score": 45, "comment": "简短评价"}
  ],
  "bull_count": 38,
  "bear_count": 18,
  "neutral_count": 9,
  "key_risks": ["风险1", "风险2", "风险3"],
  "catalysts": ["催化剂1", "催化剂2"],
  "target_price": {"bull": 0, "base": 0, "bear": 0},
  "investment_horizon": "短期或中期或长期",
  "confidence": 75
}

分析要求：
1. overall_score: 0-100综合评分，基于8个维度加权
2. verdict: 根据评分>60看多, <40看空, 其余中性
3. bull_count + bear_count + neutral_count = 65
4. dimensions中每个score在0-100之间
5. target_price的三个价格要合理(基于现价估算)
6. confidence在50-95之间`, stockInfo)

	// Call AI
	result := callLLMAPI(aiBaseURL, aiKey, aiModel, prompt)
	if result == "" {
		response.Error(c, 500, "AI分析请求失败，请检查AI模型配置")
		return
	}

	// Parse response
	cleaned := strings.TrimSpace(result)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	// Try to extract JSON object
	startIdx := strings.Index(cleaned, "{")
	endIdx := strings.LastIndex(cleaned, "}")
	if startIdx >= 0 && endIdx > startIdx {
		cleaned = cleaned[startIdx : endIdx+1]
	}

	var analysisResult map[string]interface{}
	if err := json.Unmarshal([]byte(cleaned), &analysisResult); err != nil {
		log.Printf("[MasterJudge] AI response parse error: %v, raw: %s", err, cleaned[:min(300, len(cleaned))])
		response.Error(c, 500, "AI返回结果解析失败")
		return
	}

	// Add stock name from quote if not present
	if quote != nil {
		if _, ok := analysisResult["stock_name"]; !ok || analysisResult["stock_name"] == "" {
			analysisResult["stock_name"] = quote.Name
		}
	}

	response.Success(c, analysisResult)
}
