package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"quantmind/internal/middleware"
	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== 收盘后看板数据快照（17:00 后只读库） ====================
//
// 背景：看板大屏的多个模块（大盘速览 / 成交分析 / 板块排行 / 连板天梯 / 资金流向 …）
// 盘中走实时源。收盘后行情不再变化，但原逻辑仍会在每次打开页面时重新打上游 API：
// 实时快照后台每 20 秒拉 5581 只股票，其它模块也会重复请求腾讯/新浪/Tushare。
//
// 策略（2026-12-04）：
//   - 交易日 17:00 前：完全保持原有逻辑，不动。
//   - 交易日 17:00 后：启动一次「收盘快照」任务，把看板各模块的响应原样落库
//     （dashboard_snapshots，按 trade_date + module + 参数 唯一）。
//   - 17:00 后前端再请求这些接口：直接返回库里的快照，不再触发任何上游请求；
//     若某个参数组合没预生成（如翻到第 2 页），首次访问会回源一次并立即入库存档。
//   - 周末/节假日同样按「最近一个交易日」读快照。
//
// 这样 17:00 后上游压力只剩一次，页面数据仍是收盘定格值。

var cstZone = time.FixedZone("CST", 8*3600)

const dashboardSnapshotDoneModule = "__eod_done__"

// DashboardSnapshot 看板接口的收盘快照（payload 为该接口 data 字段的原样 JSON）
type DashboardSnapshot struct {
	ID        uint      `gorm:"primaryKey" json:"-"`
	TradeDate string    `gorm:"size:8;not null;uniqueIndex:uk_dash_snap" json:"trade_date"`
	Module    string    `gorm:"size:128;not null;uniqueIndex:uk_dash_snap" json:"module"`
	ParamKey  string    `gorm:"size:191;not null;uniqueIndex:uk_dash_snap" json:"param_key"`
	Payload   string    `gorm:"type:longtext" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func AutoMigrateDashboardSnapshot(db *gorm.DB) {
	if err := db.AutoMigrate(&DashboardSnapshot{}); err != nil {
		log.Printf("[EODSnapshot] migrate failed: %v", err)
	}
}

// 参与收盘快照的看板接口（/api/dashboard 本身就是纯库查询，不在列表里）
var dashboardSnapshotPaths = map[string]bool{
	"/api/market/dashboard-overview": true,
	"/api/market/amount-analysis":    true,
	"/api/market/amount-trend":       true,
	"/api/market/board-rank":         true,
	"/api/market/concept-heat":       true,
	"/api/market/sector-heat":        true,
	"/api/market/sector-fund-flow":   true,
	"/api/market/ts-limit-stats":     true,
	"/api/market/ts-limit-step":      true,
	"/api/market/ts-moneyflow":       true,
	"/api/market/ts-realtime-stats":  true,
	"/api/market/intraday-anomaly":   true,
}

func snapshotModuleName(path string) string {
	return strings.TrimPrefix(path, "/api/")
}

// snapshotParamKey 生成稳定的参数键：排序、去掉刷新/缓存穿透参数，日期统一为 YYYYMMDD。
func snapshotParamKey(c *gin.Context, tradeDate string) string {
	q := c.Request.URL.Query()
	for _, k := range []string{"refresh", "_", "_t", "t", "nonce", "amountTrendNonce"} {
		q.Del(k)
	}
	for _, k := range []string{"date", "trade_date"} {
		if q.Get(k) != "" {
			q.Set(k, tradeDate)
		}
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	key := strings.Join(parts, "&")
	if len(key) > 190 {
		key = key[:190]
	}
	return key
}

// latestMarketTradeDate 取最近一个交易日的日期（优先腾讯指数行情里的日期；失败再看实时快照）。
// 结果缓存 5 分钟，避免 17:00 后每个看板请求都去打一次腾讯。
var (
	latestDateMu  sync.Mutex
	latestDateVal string
	latestDateAt  time.Time
)

func latestMarketTradeDate() string {
	latestDateMu.Lock()
	defer latestDateMu.Unlock()
	if latestDateVal != "" && time.Since(latestDateAt) < 5*time.Minute {
		return latestDateVal
	}

	if body, err := tcGet("http://qt.gtimg.cn/q=sh000001"); err == nil {
		for _, line := range strings.Split(string(body), ";") {
			s := strings.TrimSpace(line)
			if !strings.HasPrefix(s, "v_") {
				continue
			}
			eq := strings.Index(s, "=")
			if eq < 0 {
				continue
			}
			f := strings.Split(strings.Trim(s[eq+1:], "\""), "~")
			if len(f) > 30 && len(f[30]) >= 8 {
				d := f[30][:8]
				if _, err := time.Parse("20060102", d); err == nil {
					latestDateVal, latestDateAt = d, time.Now()
					return d
				}
			}
		}
	}
	rtMu.Lock()
	snap := rtCache
	rtMu.Unlock()
	if snap != nil && snap.TradeDate != "" {
		latestDateVal, latestDateAt = snap.TradeDate, time.Now()
		return snap.TradeDate
	}
	// 最后兜底：工作日取今天，周末往前找周五
	d := time.Now().In(cstZone)
	for i := 0; i < 7; i++ {
		ds := d.Format("20060102")
		if isWeekdayDate(ds) {
			latestDateVal, latestDateAt = ds, time.Now()
			return ds
		}
		d = d.AddDate(0, 0, -1)
	}
	return ""
}

// dashboardEODWindow 是否已过「收盘读库」时间点：工作日 17:00 后，或周末全天。
func dashboardEODWindow(now time.Time) bool {
	now = now.In(cstZone)
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return true
	}
	return now.Hour() >= 17
}

// dashboardEODGate 判断当前请求是否应走收盘快照。
// 只拦截「最近一个交易日」的请求；点历史日期仍然走原来的历史查询逻辑。
func dashboardEODGate(c *gin.Context) (tradeDate string, ok bool) {
	if !dashboardSnapshotPaths[c.Request.URL.Path] {
		return "", false
	}
	now := time.Now().In(cstZone)
	if !dashboardEODWindow(now) {
		return "", false
	}
	latest := latestMarketTradeDate()
	if latest == "" {
		return "", false
	}
	req := c.Query("trade_date")
	if req == "" {
		req = c.Query("date")
	}
	if req == "" {
		req = latest
	}
	req = strings.ReplaceAll(req, "-", "")
	if len(req) != 8 {
		return "", false
	}
	// 请求的日期早于最近交易日 → 历史数据，保持原逻辑
	if req < latest {
		return "", false
	}
	return latest, true
}

func loadDashboardSnapshot(tradeDate, module, paramKey string) (string, bool) {
	var row DashboardSnapshot
	if err := repository.DB.Where("trade_date = ? AND module = ? AND param_key = ?", tradeDate, module, paramKey).
		First(&row).Error; err != nil {
		return "", false
	}
	return row.Payload, row.Payload != ""
}

func saveDashboardSnapshot(tradeDate, module, paramKey, payload string) {
	if payload == "" {
		return
	}
	row := DashboardSnapshot{
		TradeDate: tradeDate,
		Module:    module,
		ParamKey:  paramKey,
		Payload:   payload,
	}
	if err := repository.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "trade_date"}, {Name: "module"}, {Name: "param_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"payload", "updated_at"}),
	}).Create(&row).Error; err != nil {
		log.Printf("[EODSnapshot] save %s %s failed: %v", module, paramKey, err)
	}
}

// dashboardSnapWriter 把 handler 写出的响应同时抄一份，用于首次回源后入库存档。
type dashboardSnapWriter struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *dashboardSnapWriter) Write(b []byte) (int, error) {
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *dashboardSnapWriter) WriteString(s string) (int, error) {
	w.buf.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// DashboardEODSnapshot 全局中间件：17:00 后看板接口直接读库。
func DashboardEODSnapshot() gin.HandlerFunc {
	return func(c *gin.Context) {
		tradeDate, ok := dashboardEODGate(c)
		if !ok {
			c.Next()
			return
		}
		module := snapshotModuleName(c.Request.URL.Path)
		key := snapshotParamKey(c, tradeDate)

		if payload, found := loadDashboardSnapshot(tradeDate, module, key); found {
			response.Success(c, json.RawMessage(payload))
			c.Abort()
			return
		}

		// 没预生成：正常回源一次（当天最后一次上游请求），响应顺手入库存档
		orig := c.Writer
		sw := &dashboardSnapWriter{ResponseWriter: orig}
		c.Writer = sw
		defer func() { c.Writer = orig }()
		c.Next()

		if orig.Status() != http.StatusOK {
			return
		}
		var resp struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(sw.buf.Bytes(), &resp); err != nil || resp.Code != 0 || len(resp.Data) == 0 {
			return
		}
		saveDashboardSnapshot(tradeDate, module, key, string(resp.Data))
		log.Printf("[EODSnapshot] captured %s %s (%d bytes)", module, key, len(resp.Data))
	}
}

// ==================== 17:00 收盘快照任务 ====================

// 预生成看板默认视图所需的接口；其它参数组合首次访问时按需回源并入库。
func dashboardSnapshotWarmURLs(date string) []string {
	return []string{
		"/api/market/dashboard-overview?trade_date=" + date,
		"/api/market/amount-analysis?trade_date=" + date,
		"/api/market/amount-trend?trade_date=" + date + "&days=30",
		"/api/market/amount-trend?trade_date=" + date + "&days=7",
		"/api/market/board-rank?tab=all&rule=pct&period=1&level=all&dir=desc&date=" + date + "&limit=20",
		"/api/market/board-rank?tab=industry&rule=pct&period=1&level=all&dir=desc&date=" + date + "&limit=20",
		"/api/market/board-rank?tab=concept&rule=pct&period=1&level=all&dir=desc&date=" + date + "&limit=20",
		"/api/market/concept-heat?page=1&page_size=100",
		"/api/market/sector-heat?page=1&page_size=100",
		"/api/market/sector-fund-flow?category=sector&page=1&page_size=100",
		"/api/market/sector-fund-flow?category=concept&page=1&page_size=100",
		"/api/market/ts-realtime-stats?trade_date=" + date,
		"/api/market/ts-limit-stats?trade_date=" + date,
		"/api/market/ts-limit-step?trade_date=" + date,
		"/api/market/ts-moneyflow?trade_date=" + date + "&category=stock&page=1&page_size=15",
		"/api/market/intraday-anomaly?trade_date=" + date,
	}
}

func dashboardSnapshotDone(date string) bool {
	var n int64
	repository.DB.Model(&DashboardSnapshot{}).
		Where("trade_date = ? AND module = ?", date, dashboardSnapshotDoneModule).Count(&n)
	return n > 0
}

// warmDashboardSnapshots 收盘后抓一次全量数据并入库存档。
func warmDashboardSnapshots(date string) {
	start := time.Now()
	log.Printf("[EODSnapshot] warming dashboard snapshots for %s", date)

	// 收盘快照：先确保全市场实时快照是当天的（之后 20 秒轮询会停掉）
	rtMu.Lock()
	needRefresh := rtCache == nil || rtCache.TradeDate != date
	rtMu.Unlock()
	if needRefresh {
		rtRefresh()
	}

	token, err := middleware.GenerateToken(1, "eod-snapshot", "admin")
	if err != nil {
		log.Printf("[EODSnapshot] token error: %v", err)
		return
	}
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = "8080"
	}
	base := "http://127.0.0.1:" + port
	client := &http.Client{Timeout: 120 * time.Second}

	okCount, failCount := 0, 0
	for _, u := range dashboardSnapshotWarmURLs(date) {
		req, err := http.NewRequest(http.MethodGet, base+u, nil)
		if err != nil {
			failCount++
			continue
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			failCount++
			log.Printf("[EODSnapshot] warm %s failed: %v", u, err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(`"code":0`)) {
			failCount++
			log.Printf("[EODSnapshot] warm %s status=%d body=%s", u, resp.StatusCode, strings.TrimSpace(string(body)))
			continue
		}
		okCount++
	}
	saveDashboardSnapshot(date, dashboardSnapshotDoneModule, "", "1")
	log.Printf("[EODSnapshot] done for %s in %dms (ok=%d fail=%d)", date, time.Since(start).Milliseconds(), okCount, failCount)

	// 只保留最近 60 天，避免表无限增长
	cutoff := time.Now().In(cstZone).AddDate(0, 0, -60).Format("20060102")
	if err := repository.DB.Where("trade_date < ?", cutoff).Delete(&DashboardSnapshot{}).Error; err != nil {
		log.Printf("[EODSnapshot] cleanup failed: %v", err)
	}
}

// maybeWarmToday 仅在「今天是交易日且已过 17:00 且今天还没跑过」时执行。
func maybeWarmToday() {
	now := time.Now().In(cstZone)
	if !dashboardEODWindow(now) {
		return
	}
	latest := latestMarketTradeDate()
	today := now.Format("20060102")
	if latest != today {
		// 周末/节假日：不生成快照，页面会读最近交易日的快照
		return
	}
	if dashboardSnapshotDone(today) {
		return
	}
	warmDashboardSnapshots(today)
}

// StartDashboardEODSnapshotScheduler 每天 17:00 收盘后生成一次看板快照；启动时若已过点会补跑。
func StartDashboardEODSnapshotScheduler() {
	go func() {
		// 等 HTTP server 起来后再做启动补跑
		time.Sleep(45 * time.Second)
		maybeWarmToday()

		for {
			now := time.Now().In(cstZone)
			next := time.Date(now.Year(), now.Month(), now.Day(), 17, 0, 5, 0, cstZone)
			if !next.After(now) {
				next = next.AddDate(0, 0, 1)
			}
			time.Sleep(time.Until(next))
			maybeWarmToday()
			time.Sleep(time.Minute) // 防止同一分钟内重复触发
		}
	}()
}
