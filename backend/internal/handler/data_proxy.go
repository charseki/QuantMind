package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

// ==================== 数据服务代理 - Data Service Proxy ====================
// Proxies requests to the unified Python data service (mootdx + tencent + akshare + cninfo + eastmoney)

var dataServiceClient = &http.Client{Timeout: 30 * time.Second}

// proxyToDataService forwards request to the Python data service and returns JSON response
func proxyToDataService(c *gin.Context, path string, params map[string]string) {
	baseURL := getAkShareServiceURL()
	reqURL := fmt.Sprintf("%s%s", baseURL, path)

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": -1, "error": "创建请求失败"})
		return
	}

	q := req.URL.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	req.URL.RawQuery = q.Encode()

	resp, err := dataServiceClient.Do(req)
	if err != nil {
		log.Printf("[DataProxy] Request to %s failed: %v", reqURL, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": -1, "error": "数据服务不可用"})
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": -1, "error": "读取响应失败"})
		return
	}

	var result interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": -1, "error": "解析响应失败"})
		return
	}

	c.JSON(resp.StatusCode, result)
}

// GetDataQuote - 获取行情（盘中：腾讯实时；盘后：优先读 stock_quotes 库）
func (h *Handler) GetDataQuote(c *gin.Context) {
	rawCodes := c.Query("codes")
	if strings.TrimSpace(rawCodes) == "" {
		response.BadRequest(c, "请提供股票代码")
		return
	}
	codes := []string{}
	seen := map[string]bool{}
	for _, c := range strings.Split(rawCodes, ",") {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		codes = append(codes, c)
	}

	closed := !inTradingSession()
	dateKey := eodDateKey()
	byCode := map[string]map[string]interface{}{}
	missing := []string{}

	if closed {
		for _, code := range codes {
			if row := quoteRowFromDB(code, dateKey); row != nil {
				byCode[code] = row
			} else {
				missing = append(missing, code)
			}
		}
	} else {
		missing = codes
	}

	source := "db"
	if len(missing) > 0 {
		source = "tencent"
		if qs := tcFetchQuoteModels(missing); len(qs) > 0 {
			for _, code := range missing {
				q, ok := qs[code]
				if !ok || q.Price <= 0 {
					continue
				}
				byCode[code] = map[string]interface{}{
					"code": q.Code, "name": q.Name, "price": q.Price,
					"pre_close": q.PreClose, "open": q.Open,
					"high": q.High, "low": q.Low,
					"volume": q.Volume, "amount": q.Amount / 10000, // 元 -> 万元，与 akshare 口径一致
					"change_amt": q.Change, "change_pct": q.ChangePct,
					"turnover_rate": 0,
				}
				if closed {
					saveQuoteRow(q, dateKey)
				}
			}
		}
	}

	out := make([]map[string]interface{}, 0, len(codes))
	for _, code := range codes {
		if row, ok := byCode[code]; ok {
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		// 实时源也没拿到：退回 akshare 代理
		proxyToDataService(c, "/quote", map[string]string{"codes": rawCodes})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "count": len(out), "data": out, "source": source})
}

// GetDataKline - 获取K线数据
// 盘中：AkShare → 腾讯实时；盘后：先读 k_line_data 库，缺了才回源并落库。
func (h *Handler) GetDataKline(c *gin.Context) {
	code := c.Query("code")
	period := c.DefaultQuery("period", "day")
	countStr := c.DefaultQuery("count", "120")
	if code == "" {
		response.BadRequest(c, "请提供股票代码")
		return
	}
	count, _ := strconv.Atoi(countStr)
	if count <= 0 || count > 800 {
		count = 120
	}

	freqMap := map[string]string{
		"day": "daily", "week": "weekly", "month": "monthly", "year": "monthly",
		"daily": "daily", "weekly": "weekly", "monthly": "monthly",
	}
	freq := freqMap[period]
	if freq == "" {
		freq = "daily"
	}

	closed := !inTradingSession()

	// 盘后：优先读库
	if closed {
		if dbKlines := klineRowsFromDB(code, tcPeriod(period), count); len(dbKlines) > 0 {
			c.JSON(http.StatusOK, gin.H{"code": 0, "count": len(dbKlines), "data": dbKlines, "source": "db", "data_mode": "eod"})
			return
		}
	}

	klines := []map[string]interface{}{}
	source := ""
	if err := akFetchData("/kline", map[string]string{
		"code": code, "freq": freq, "count": countStr,
	}, &klines); err == nil && len(klines) > 0 {
		source = "akshare"
	}

	if len(klines) == 0 {
		tc, err := tcFetchKline(code, period, count)
		if err != nil {
			log.Printf("[DataKline] 腾讯兜底失败: %v", err)
			response.Error(c, http.StatusBadGateway, "K线数据获取失败: AkShare 与腾讯均不可用")
			return
		}
		klines = tc
		source = "tencent"
	}

	// 盘后回源的数据立即落库，下次直接读库
	if closed && len(klines) > 0 {
		saveKlineRowsToDB(code, tcPeriod(period), klines)
		source = source + "+db"
	}

	c.JSON(http.StatusOK, gin.H{"code": 0, "count": len(klines), "data": klines, "source": source})
}

// GetDataMinute - 获取分时数据
// 盘中：AkShare → 腾讯实时；盘后：先读 k_line_data(period=1m) 库，缺了才回源并落库。
func (h *Handler) GetDataMinute(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		response.BadRequest(c, "请提供股票代码")
		return
	}

	closed := !inTradingSession()
	dateKey := eodDateKey()

	if closed {
		if dbMinutes := minuteRowsFromDB(code, dateKey); len(dbMinutes) > 0 {
			c.JSON(http.StatusOK, gin.H{"code": 0, "count": len(dbMinutes), "data": dbMinutes, "source": "db", "data_mode": "eod"})
			return
		}
	}

	minutes := []map[string]interface{}{}
	source := ""
	if err := akFetchData("/minute", map[string]string{"code": code}, &minutes); err == nil && len(minutes) > 0 {
		source = "akshare"
	}
	if len(minutes) == 0 {
		tc, err := tcFetchMinuteToday(code)
		if err != nil {
			log.Printf("[DataMinute] 腾讯兜底失败: %v", err)
			response.Error(c, http.StatusBadGateway, "分时数据获取失败: AkShare 与腾讯均不可用")
			return
		}
		minutes = tc
		source = "tencent"
	}

	if closed && len(minutes) > 0 {
		saveMinuteRowsToDB(code, dateKey, minutes)
		source = source + "+db"
	}

	c.JSON(http.StatusOK, gin.H{"code": 0, "count": len(minutes), "data": minutes, "source": source})
}

// GetDataResearch - 获取研报数据 (eastmoney)
func (h *Handler) GetDataResearch(c *gin.Context) {
	proxyToDataService(c, "/research", map[string]string{
		"code":      c.Query("code"),
		"page_size": c.Query("page_size"),
		"page":      c.Query("page"),
	})
}

// GetDataNews - 获取新闻数据 (akshare)
func (h *Handler) GetDataNews(c *gin.Context) {
	proxyToDataService(c, "/news", map[string]string{
		"code": c.Query("code"),
	})
}

// GetDataGuba - 获取股吧讨论 (eastmoney)
func (h *Handler) GetDataGuba(c *gin.Context) {
	proxyToDataService(c, "/guba", map[string]string{
		"code":      c.Query("code"),
		"page":      c.Query("page"),
		"page_size": c.Query("page_size"),
	})
}

// GetDataF10 - 获取F10基础数据 (mootdx finance)
func (h *Handler) GetDataF10(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		response.BadRequest(c, "请提供股票代码")
		return
	}

	info := map[string]interface{}{}
	source := ""
	// AkShare /f10（mootdx，本机常空）
	if err := akFetchData("/f10", map[string]string{"code": code}, &info); err == nil && len(info) > 0 {
		source = "akshare"
	}
	// 兜底：本地 ts_stock_basics 基础资料（真实数据，不造假）
	if len(info) == 0 {
		pure := tcSymbol(code)
		if len(pure) > 2 {
			pure = pure[2:]
		}
		var row struct {
			Symbol   string
			Name     string
			Area     string
			Industry string
			Market   string
			ListDate string
		}
		repository.DB.Raw(
			"SELECT symbol, name, COALESCE(area,'') AS area, COALESCE(industry,'') AS industry, "+
				"COALESCE(market,'') AS market, COALESCE(list_date,'') AS list_date "+
				"FROM ts_stock_basics WHERE symbol = ? LIMIT 1", pure).Scan(&row)
		if row.Name != "" {
			info = map[string]interface{}{
				"code": row.Symbol, "name": row.Name, "area": row.Area,
				"industry": row.Industry, "market": row.Market, "list_date": row.ListDate,
			}
			source = "ts_stock_basics"
		}
	}
	if len(info) == 0 {
		response.Error(c, http.StatusBadGateway, "F10 基础资料获取失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": info, "source": source})
}

// GetDataAnnounce - 获取公告数据 (cninfo 巨潮资讯)
func (h *Handler) GetDataAnnounce(c *gin.Context) {
	proxyToDataService(c, "/announce", map[string]string{
		"code":      c.Query("code"),
		"page_size": c.Query("page_size"),
		"page":      c.Query("page"),
	})
}

// ValidateStockCode - 验证股票代码并返回真实名称
// 调用腾讯/通达信接口验证代码有效性
func (h *Handler) ValidateStockCode(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": -1, "error": "股票代码不能为空"})
		return
	}

	log.Printf("[DataProxy] ValidateStockCode: code=%s", code)

	baseURL := getAkShareServiceURL()
	reqURL := fmt.Sprintf("%s/quote?codes=%s", baseURL, code)

	resp, err := dataServiceClient.Get(reqURL)
	if err != nil {
		log.Printf("[DataProxy] ValidateStock request failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": -1, "error": "数据服务不可用", "valid": false})
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": -1, "error": "读取响应失败", "valid": false})
		return
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": -1, "error": "解析响应失败", "valid": false})
		return
	}

	// Check if quote data contains valid name
	if data, ok := result["data"]; ok {
		if quotes, ok := data.([]interface{}); ok && len(quotes) > 0 {
			if q, ok := quotes[0].(map[string]interface{}); ok {
				name, _ := q["name"].(string)
				price, _ := q["price"].(float64)
				if name != "" && name != "---" && price > 0 {
					log.Printf("[DataProxy] ValidateStock success: code=%s, name=%s", code, name)
					c.JSON(http.StatusOK, gin.H{"code": 0, "valid": true, "name": name, "price": price})
					return
				}
			}
		}
		// Also handle single quote object
		if q, ok := data.(map[string]interface{}); ok {
			name, _ := q["name"].(string)
			price, _ := q["price"].(float64)
			if name != "" && name != "---" && price > 0 {
				log.Printf("[DataProxy] ValidateStock success: code=%s, name=%s", code, name)
				c.JSON(http.StatusOK, gin.H{"code": 0, "valid": true, "name": name, "price": price})
				return
			}
		}
	}

	log.Printf("[DataProxy] ValidateStock invalid: code=%s", code)
	c.JSON(http.StatusOK, gin.H{"code": 0, "valid": false, "error": "无效的股票代码"})
}
