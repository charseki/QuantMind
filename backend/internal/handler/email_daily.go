package handler

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"quantmind/internal/middleware"
	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

// ==================== 收盘看板邮件 ====================
//
// 每个交易日收盘后（15:05，留 5 分钟给行情/看板落库），
// 截取「看板大屏」的三个模块并以 inline 图片形式发送到配置的邮箱：
//   1. 大盘速览   id=dash-overview
//   2. 成交分析   id=dash-amount
//   3. 热力板块 + 热力概念 id=dash-heat

type dashboardShot struct {
	Section  string
	Caption  string
	CID      string
	Filename string
	Data     []byte
}

const collectShotCount = 3

var dailyEmailMutex sync.Mutex
var lastDailyEmailAt time.Time

// 手动发送任务状态（前端点击后立即返回，再轮询这里）
type dailyEmailJob struct {
	mu          sync.Mutex
	running     bool
	startedAt   time.Time
	finishedAt  time.Time
	lastSuccess bool
	lastError   string
}

var dailyJob dailyEmailJob

// startDailyEmailAsync 启动一次异步发送；已有任务在跑时返回 false
func startDailyEmailAsync(force bool) bool {
	dailyJob.mu.Lock()
	if dailyJob.running {
		dailyJob.mu.Unlock()
		return false
	}
	dailyJob.running = true
	dailyJob.startedAt = time.Now()
	dailyJob.lastSuccess = false
	dailyJob.lastError = ""
	dailyJob.mu.Unlock()

	go func() {
		err := runDailyDashboardEmail(force)

		dailyJob.mu.Lock()
		dailyJob.running = false
		dailyJob.finishedAt = time.Now()
		if err != nil {
			dailyJob.lastSuccess = false
			dailyJob.lastError = err.Error()
		} else {
			dailyJob.lastSuccess = true
			dailyJob.lastError = ""
		}
		dailyJob.mu.Unlock()
	}()
	return true
}

func screenshotServiceURL() string {
	if v := strings.TrimSpace(os.Getenv("SCREENSHOT_SERVICE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://screenshot:9090"
}

// fetchDashboardShot 调截图服务抓取指定模块的 PNG
func fetchDashboardShot(token, section string) ([]byte, error) {
	q := url.Values{}
	q.Set("section", section)
	q.Set("token", token)
	q.Set("user", `{"id":1,"username":"admin","display_name":"管理员","role":"admin","email":"","avatar":""}`)

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(screenshotServiceURL() + "/shot?" + q.Encode())
	if err != nil {
		return nil, fmt.Errorf("请求截图服务失败: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取截图失败: %v", err)
	}
	if resp.StatusCode != 200 {
		snippet := string(body)
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("截图服务返回 %d: %s", resp.StatusCode, snippet)
	}
	if len(body) < 3000 || !strings.HasPrefix(string(body[:4]), "\x89PNG") {
		return nil, fmt.Errorf("截图数据异常（%d bytes）", len(body))
	}
	return body, nil
}

// collectDashboardShots 依次抓取三个模块截图；单个失败不阻断其它模块
func collectDashboardShots() ([]dashboardShot, []string) {
	token, err := middleware.GenerateToken(1, "admin", "admin")
	if err != nil {
		return nil, []string{fmt.Sprintf("生成截图令牌失败: %v", err)}
	}

	defs := []struct {
		section string
		caption string
	}{
		{"overview", "图一：大盘速览"},
		{"amount", "图二：成交分析"},
		{"heat", "图三：热力板块/概念"},
	}

	var shots []dashboardShot
	var errs []string
	for _, d := range defs {
		data, err := fetchDashboardShot(token, d.section)
		if err != nil {
			log.Printf("[DailyEmail] 截图失败 section=%s: %v", d.section, err)
			errs = append(errs, fmt.Sprintf("%s: %v", d.caption, err))
			continue
		}
		shots = append(shots, dashboardShot{
			Section:  d.section,
			Caption:  d.caption,
			CID:      "shot-" + d.section,
			Filename: d.section + ".png",
			Data:     data,
		})
		log.Printf("[DailyEmail] 截图成功 section=%s (%d bytes)", d.section, len(data))
	}
	return shots, errs
}

// runDailyDashboardEmail 生成并发送收盘看板邮件；force=true 时忽略「启用」开关（仅供手动测试）
func runDailyDashboardEmail(force bool) error {
	dailyEmailMutex.Lock()
	defer dailyEmailMutex.Unlock()

	var config PushConfig
	if err := repository.DB.Where("channel = ?", "email").First(&config).Error; err != nil {
		return fmt.Errorf("邮箱推送未配置")
	}
	if !force && !config.Enabled {
		log.Println("[DailyEmail] 邮箱推送未启用，跳过本轮")
		return nil
	}
	if strings.TrimSpace(config.WebhookURL) == "" {
		return fmt.Errorf("收件邮箱未配置")
	}

	// 三张截图必须全部就绪且为当天数据；未就绪则稍后重试，绝不发送缺图/空图邮件
	var shots []dashboardShot
	var shotErrs []string
	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		shots, shotErrs = collectDashboardShots()
		if len(shots) == collectShotCount {
			break
		}
		if attempt < maxAttempts {
			log.Printf("[DailyEmail] 截图未全部就绪（%d/%d），30 秒后重试（第 %d 次）", len(shots), collectShotCount, attempt)
			time.Sleep(30 * time.Second)
		}
	}
	if len(shots) < collectShotCount {
		return fmt.Errorf("看板截图未全部就绪（%d/%d）: %s", len(shots), collectShotCount, strings.Join(shotErrs, "; "))
	}

	message := "A股行情已于当日15:00收盘，以下为看板快照。"
	if len(shotErrs) > 0 {
		message += fmt.Sprintf("\n\n（%d 个模块截图失败，详见服务日志）", len(shotErrs))
	}

	if err := sendEmailMessageWithImages(config, message, false, shots); err != nil {
		return err
	}
	lastDailyEmailAt = time.Now()
	log.Printf("[DailyEmail] 收盘看板邮件已发送 (%d 张截图)", len(shots))
	return nil
}

// PushDailyEmail handles POST /api/decision/push-daily（管理员手动触发，忽略启用开关）
// 立即返回，避免浏览器/代理在 20~90 秒的截图发送期间超时；结果通过 /push-daily/status 查询。
func (h *Handler) PushDailyEmail(c *gin.Context) {
	if !startDailyEmailAsync(true) {
		response.Error(c, 409, "复盘邮件正在发送中，请稍候")
		return
	}
	response.Success(c, gin.H{"message": "已开始发送复盘邮件"})
}

// GetDailyEmailStatus handles GET /api/decision/push-daily/status
func (h *Handler) GetDailyEmailStatus(c *gin.Context) {
	dailyJob.mu.Lock()
	defer dailyJob.mu.Unlock()

	resp := gin.H{
		"running":      dailyJob.running,
		"last_success": dailyJob.lastSuccess,
		"last_error":   dailyJob.lastError,
	}
	if !dailyJob.startedAt.IsZero() {
		resp["started_at"] = dailyJob.startedAt.Format("2006-01-02 15:04:05")
	}
	if !dailyJob.finishedAt.IsZero() {
		resp["finished_at"] = dailyJob.finishedAt.Format("2006-01-02 15:04:05")
	}
	response.Success(c, resp)
}

// StartDailyEmailScheduler 每交易日 15:05（Asia/Shanghai）发送收盘看板邮件
func StartDailyEmailScheduler() {
	go func() {
		log.Println("[DailyEmail] 收盘邮件调度器已启动 - 交易日 15:05 发送看板截图")
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			loc, _ := time.LoadLocation("Asia/Shanghai")
			now := time.Now().In(loc)
			if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
				continue
			}
			if now.Hour() != 15 || now.Minute() != 5 {
				continue
			}
			if !isTradingDayNow() {
				continue
			}
			if !lastDailyEmailAt.IsZero() && time.Since(lastDailyEmailAt) < 6*time.Hour {
				continue
			}
			log.Printf("[DailyEmail] 定时触发 %s", now.Format("2006-01-02 15:04"))
			if !startDailyEmailAsync(false) {
				log.Println("[DailyEmail] 已有发送任务在执行，跳过本轮定时")
			}
		}
	}()
}
