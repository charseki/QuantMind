package handler

// 大盘异动：上证指数分时 + 二级行业盘中异动 + 异动详情（盘中快讯/收盘复盘）
// ------------------------------------------------------------------
// 数据源：
//   - 指数分时/成交量：腾讯（akshare 微服务 /index_minute）
//   - 90 个二级行业分时：同花顺（akshare 微服务 /board_minute_all）
//   - 盘中快讯：同花顺全球财经直播（akshare 微服务 /news/intraday）
//   - 涨停家数/龙头：东财涨停池（akshare 微服务 /limit_up）
//
// 异动标签算法：
//   每 5 分钟检查一次行业近 5 分钟涨速（百分点变化），取涨速最强/最弱的二级行业；
//   同一行业 45 分钟内不重复，标签最小间隔 15 分钟，阈值 0.6 个百分点。

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"quantmind/internal/model"
	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

const cstOffset = 8 * 3600

type iaIndexPoint struct {
	T      string  `json:"t"`
	Price  float64 `json:"price"`
	Pct    float64 `json:"pct"`
	Vol    float64 `json:"vol"`
	Amount float64 `json:"amount"`
}

type iaIndexPayload struct {
	Code     string         `json:"code"`
	Name     string         `json:"name"`
	Date     string         `json:"date"`
	PreClose float64        `json:"pre_close"`
	Price    float64        `json:"price"`
	Pct      float64        `json:"pct"`
	Amount   float64        `json:"amount"`
	Points   []iaIndexPoint `json:"points"`
}

type iaBoardSeries struct {
	Name     string    `json:"name"`
	Code     string    `json:"code"`
	PreClose float64   `json:"pre_close"`
	Date     string    `json:"date"`
	Times    []string  `json:"times"`
	Prices   []float64 `json:"prices"`
}

type iaBoardsPayload struct {
	Date  string          `json:"date"`
	Items []iaBoardSeries `json:"items"`
}

type iaNewsRaw struct {
	Time     string `json:"time"`
	Datetime string `json:"datetime"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	URL      string `json:"url"`
}

type iaNewsPayload struct {
	Items []iaNewsRaw `json:"items"`
}

type iaLimitStock struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Industry      string  `json:"industry"`
	Tag           string  `json:"tag"`
	Status        string  `json:"status"`
	PctChg        float64 `json:"pct_chg"`
	Close         float64 `json:"close"`
	Amount        float64 `json:"amount"`
	TurnoverRatio float64 `json:"turnover_ratio"`
	LimitTimes    int     `json:"limit_times"`
}

type iaLimitPayload struct {
	Stocks []iaLimitStock `json:"stocks"`
}

type iaEvent struct {
	T     string  `json:"t"`
	Name  string  `json:"name"`
	Pct   float64 `json:"pct"`
	Mom   float64 `json:"mom"`
	Dir   int     `json:"dir"`
	Price float64 `json:"price"`
	Idx   int     `json:"idx"`
}

type iaIndustryPct struct {
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

type iaNewsItem struct {
	Time    string `json:"time"`
	Tag     string `json:"tag"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
}

type iaResp struct {
	TradeDate     string          `json:"trade_date"`
	DataMode      string          `json:"data_mode"` // realtime / close
	AsOf          string          `json:"as_of"`     // 行情时间 HH:MM
	Index         iaIndexPayload  `json:"index"`
	Points        []iaIndexPoint  `json:"points"`
	Events        []iaEvent       `json:"events"`
	TopIndustries []iaIndustryPct `json:"top_industries"`
	TailUp        []iaIndustryPct `json:"tail_up"`
	TailDown      []iaIndustryPct `json:"tail_down"`
	News          []iaNewsItem    `json:"news"`
}

type iaCacheEntry struct {
	key string
	val *iaResp
	at  time.Time
}

var (
	iaCacheMu sync.Mutex
	iaCache   iaCacheEntry
)

func hhmmMin(t string) int {
	if len(t) < 4 {
		return 0
	}
	h, _ := strconv.Atoi(t[:2])
	m, _ := strconv.Atoi(t[2:4])
	return h*60 + m
}

func fmtHHMM(t string) string {
	if len(t) < 4 {
		return t
	}
	return t[:2] + ":" + t[2:4]
}

func weekDayCST(t time.Time) bool {
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
}

// buildIAEvents 根据二级行业分时计算盘中异动点
func buildIAEvents(boards []iaBoardSeries, idxPts []iaIndexPoint) []iaEvent {
	if len(boards) == 0 {
		return []iaEvent{}
	}
	pctMaps := make([]map[string]float64, len(boards))
	for i, b := range boards {
		m := make(map[string]float64, len(b.Times))
		if b.PreClose > 0 {
			for j, t := range b.Times {
				if j < len(b.Prices) {
					m[t] = (b.Prices[j]/b.PreClose - 1) * 100
				}
			}
		}
		pctMaps[i] = m
	}

	times := boards[0].Times
	idxPrice := make(map[string]float64, len(idxPts))
	idxAt := make(map[string]int, len(idxPts))
	for i, p := range idxPts {
		idxPrice[p.T] = p.Price
		idxAt[p.T] = i
	}

	const (
		step      = 5
		lookback  = 5
		minGap    = 15
		dedupeGap = 45
		threshold = 0.6
	)
	events := make([]iaEvent, 0, 14)
	lastAt := ""
	lastNameAt := map[string]string{}

	for i := lookback; i < len(times); i += step {
		t, tp := times[i], times[i-lookback]
		bestPos := struct {
			name string
			mom  float64
			pct  float64
		}{mom: math.Inf(-1)}
		bestNeg := struct {
			name string
			mom  float64
			pct  float64
		}{mom: math.Inf(1)}

		for bi, b := range boards {
			m := pctMaps[bi]
			cur, ok1 := m[t]
			prev, ok2 := m[tp]
			if !ok1 || !ok2 {
				continue
			}
			if lt, ok := lastNameAt[b.Name]; ok && hhmmMin(t)-hhmmMin(lt) < dedupeGap {
				continue
			}
			mom := cur - prev
			if mom > bestPos.mom {
				bestPos.name, bestPos.mom, bestPos.pct = b.Name, mom, cur
			}
			if mom < bestNeg.mom {
				bestNeg.name, bestNeg.mom, bestNeg.pct = b.Name, mom, cur
			}
		}

		// 显式选择：涨速绝对值更大的方向
		name, mom, pct := bestPos.name, bestPos.mom, bestPos.pct
		if math.Abs(bestNeg.mom) > math.Abs(bestPos.mom) {
			name, mom, pct = bestNeg.name, bestNeg.mom, bestNeg.pct
		}
		if name == "" || math.Abs(mom) < threshold {
			continue
		}
		if lastAt != "" && hhmmMin(t)-hhmmMin(lastAt) < minGap {
			continue
		}
		dir := 1
		if pct < 0 {
			dir = -1
		}
		events = append(events, iaEvent{
			T: t, Name: name, Pct: round2(pct), Mom: round2(mom), Dir: dir,
			Price: idxPrice[t], Idx: idxAt[t],
		})
		lastAt = t
		lastNameAt[name] = t
		if len(events) >= 14 {
			break
		}
	}
	return events
}

func iaTailMovers(boards []iaBoardSeries, startT, endT string) ([]iaIndustryPct, []iaIndustryPct) {
	up := make([]iaIndustryPct, 0, len(boards))
	down := make([]iaIndustryPct, 0, len(boards))
	for _, b := range boards {
		if b.PreClose <= 0 || len(b.Times) == 0 {
			continue
		}
		start, end := 0.0, 0.0
		okS, okE := false, false
		for i, t := range b.Times {
			if i >= len(b.Prices) {
				continue
			}
			if t == startT {
				start, okS = b.Prices[i], true
			}
			if t == endT {
				end, okE = b.Prices[i], true
			}
		}
		if !okS || !okE || start <= 0 {
			continue
		}
		pct := round2((end/start - 1) * 100)
		if pct >= 0 {
			up = append(up, iaIndustryPct{Name: b.Name, Pct: pct})
		} else {
			down = append(down, iaIndustryPct{Name: b.Name, Pct: pct})
		}
	}
	sort.Slice(up, func(i, j int) bool { return up[i].Pct > up[j].Pct })
	sort.Slice(down, func(i, j int) bool { return down[i].Pct < down[j].Pct })
	return up, down
}

func iaTopIndustries(boards []iaBoardSeries) []iaIndustryPct {
	rows := make([]iaIndustryPct, 0, len(boards))
	for _, b := range boards {
		if b.PreClose <= 0 || len(b.Prices) == 0 {
			continue
		}
		rows = append(rows, iaIndustryPct{
			Name: b.Name,
			Pct:  round2((b.Prices[len(b.Prices)-1]/b.PreClose - 1) * 100),
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Pct > rows[j].Pct })
	if len(rows) > 5 {
		rows = rows[:5]
	}
	return rows
}

func iaNormDate(v string) string {
	s := strings.ReplaceAll(strings.TrimSpace(v), "-", "")
	if len(s) != 8 {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

// iaHistoricalIndustries 历史日期的二级行业涨跌幅（读板块排行收盘快照）。
// 同花顺免费分时只保留最新交易日，历史异动标签用「行业日涨跌幅 + 当日快讯」降级生成。
func iaHistoricalIndustries(date string) (map[string]float64, []iaIndustryPct, []iaIndustryPct) {
	pctMap := map[string]float64{}
	rows := []iaIndustryPct{}
	if repository.DB == nil || date == "" {
		return pctMap, rows, rows
	}
	var recs []model.BoardRankDaily
	err := repository.DB.
		Select("board_name, pct_chg").
		Where("trade_date = ? AND category = ? AND level = ?", date, "industry", 2).
		Find(&recs).Error
	if err != nil {
		log.Printf("[IntradayAnomaly] board daily %s: %v", date, err)
		return pctMap, rows, rows
	}
	for _, r := range recs {
		if r.BoardName == "" {
			continue
		}
		pctMap[r.BoardName] = round2(r.PctChg)
		rows = append(rows, iaIndustryPct{Name: r.BoardName, Pct: round2(r.PctChg)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Pct > rows[j].Pct })
	up, down := []iaIndustryPct{}, []iaIndustryPct{}
	if len(rows) > 0 {
		n := len(rows)
		if n > 5 {
			n = 5
		}
		up = append(up, rows[:n]...)
		for i := len(rows) - 1; i >= 0 && len(down) < 3; i-- {
			down = append(down, rows[i])
		}
	}
	return pctMap, up, down
}

func iaIndexAt(idxPts []iaIndexPoint, t string) (int, float64) {
	best := -1
	for i, p := range idxPts {
		if p.T == t {
			return i, p.Price
		}
		if p.T < t {
			best = i
			continue
		}
		break
	}
	if best >= 0 {
		return best, idxPts[best].Price
	}
	if len(idxPts) > 0 {
		return 0, idxPts[0].Price
	}
	return -1, 0
}

// buildIANewsEvents 历史日期降级标签：从当日快讯标题中匹配二级行业名称，
// 以该行业当日收盘涨跌幅着色，按快讯时间挂到指数分时上。
func buildIANewsEvents(raw []iaNewsRaw, pctMap map[string]float64, idxPts []iaIndexPoint) []iaEvent {
	if len(raw) == 0 || len(pctMap) == 0 || len(idxPts) == 0 {
		return []iaEvent{}
	}
	names := make([]string, 0, len(pctMap))
	for n := range pctMap {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len([]rune(names[i])) > len([]rune(names[j])) })

	type cand struct {
		t      string
		name   string
		pct    float64
		price  float64
		idx    int
		bucket int
		score  int
	}
	keywordHit := func(s string) bool {
		for _, k := range []string{"板块", "行业", "概念", "ETF", "指数", "题材", "赛道"} {
			if strings.Contains(s, k) {
				return true
			}
		}
		return false
	}
	cands := make([]cand, 0, 24)
	for _, n := range raw {
		t := strings.ReplaceAll(strings.TrimSpace(n.Time), ":", "")
		if len(t) > 4 {
			t = t[:4]
		}
		if t < "0930" || t > "1500" || !keywordHit(n.Title) {
			continue
		}
		name := ""
		for _, nm := range names {
			if strings.Contains(n.Title, nm) {
				name = nm
				break
			}
		}
		if name == "" {
			continue
		}
		i, price := iaIndexAt(idxPts, t)
		if i < 0 || price <= 0 {
			continue
		}
		pct := pctMap[name]
		score := int(math.Abs(pct)*10) + 4
		if strings.Contains(n.Title, "板块") {
			score += 6
		}
		if strings.Contains(n.Title, "ETF") {
			score += 2
		}
		cands = append(cands, cand{
			t: t, name: name, pct: pct, price: price, idx: i,
			bucket: hhmmMin(t) / 10, score: score,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].t != cands[j].t {
			return cands[i].t < cands[j].t
		}
		return cands[i].score > cands[j].score
	})

	out := make([]iaEvent, 0, 12)
	lastAt, lastBucket := -999, -1
	lastNameAt := map[string]int{}
	for _, c := range cands {
		m := hhmmMin(c.t)
		if c.bucket == lastBucket || m-lastAt < 8 {
			continue
		}
		if prev, ok := lastNameAt[c.name]; ok && m-prev < 45 {
			continue
		}
		dir := 1
		if c.pct < 0 {
			dir = -1
		}
		out = append(out, iaEvent{
			T: c.t, Name: c.name, Pct: round2(c.pct), Mom: 0, Dir: dir,
			Price: c.price, Idx: c.idx,
		})
		lastAt, lastBucket = m, c.bucket
		lastNameAt[c.name] = m
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func iaNewsTag(title, content string) string {
	s := title + content
	bull := []string{"印发", "支持", "鼓励", "补贴", "降准", "降息", "中标", "突破", "涨价", "增长", "回暖", "获批", "签约", "合作", "增持", "回购", "利好"}
	bear := []string{"调查", "处罚", "暂停", "取消", "下调", "下跌", "亏损", "管制", "关税", "减持", "风险", "暴跌", "利空", "退市"}
	for _, k := range bull {
		if strings.Contains(s, k) {
			return "利好"
		}
	}
	for _, k := range bear {
		if strings.Contains(s, k) {
			return "利空"
		}
	}
	return "快讯"
}

func iaNewsScore(item iaNewsRaw, events []iaEvent) int {
	score := 0
	keys := []string{"板块", "涨停", "拉升", "走高", "异动", "收评", "午评", "政策", "印发", "方案", "会议", "央行", "证监会", "发改委", "财政部", "工信部", "降准", "降息", "补贴", "关税", "出口", "管制", "中标", "突破", "涨价", "签约", "订单"}
	for _, k := range keys {
		if strings.Contains(item.Title, k) {
			score += 3
		}
	}
	if len([]rune(item.Content)) > 40 {
		score++
	}
	it := hhmmMin(strings.ReplaceAll(item.Time, ":", ""))
	for _, ev := range events {
		if absInt(it-hhmmMin(ev.T)) <= 12 {
			score += 2
			break
		}
	}
	return score
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func trimRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func buildIANews(tradeDate string, idx iaIndexPayload, events []iaEvent, raw []iaNewsRaw,
	limits []iaLimitStock, top []iaIndustryPct, tailUp, tailDown []iaIndustryPct) []iaNewsItem {

	now := time.Now().In(time.FixedZone("CST", cstOffset))
	today := now.Format("20060102")
	nowHM := now.Format("1504")
	closed := tradeDate != today || nowHM >= "1500"
	afterClose := tradeDate != today || nowHM >= "1505"

	out := make([]iaNewsItem, 0, 10)

	// 15:30 涨停复盘
	if closed && len(limits) > 0 {
		// 涨停池可能按不同口径重复返回同一只股票，按代码去重
		uniq := make([]iaLimitStock, 0, len(limits))
		seen := map[string]bool{}
		for _, s := range limits {
			k := s.Code
			if k == "" {
				k = s.Name
			}
			if seen[k] {
				continue
			}
			seen[k] = true
			uniq = append(uniq, s)
		}
		maxBoard := 0
		for _, s := range uniq {
			if s.LimitTimes > maxBoard {
				maxBoard = s.LimitTimes
			}
		}
		sorted := append([]iaLimitStock(nil), uniq...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].LimitTimes != sorted[j].LimitTimes {
				return sorted[i].LimitTimes > sorted[j].LimitTimes
			}
			return sorted[i].Amount > sorted[j].Amount
		})
		leaders := make([]string, 0, 3)
		for _, s := range sorted {
			if len(leaders) >= 3 {
				break
			}
			tag := s.Tag
			if tag == "" {
				tag = s.Industry
			}
			if tag != "" {
				leaders = append(leaders, fmt.Sprintf("%s（%s）", s.Name, tag))
			} else {
				leaders = append(leaders, s.Name)
			}
		}
		summary := fmt.Sprintf("今日涨停%d家，最高%d连板。涨停龙头：%s。",
			len(uniq), maxBoard, strings.Join(leaders, "、"))
		out = append(out, iaNewsItem{
			Time: "15:30", Tag: "涨停复盘", Title: "今日涨停情况分析",
			Summary: summary, URL: "https://data.10jqka.com.cn/market/ztstock/",
		})
	}

	// 15:05 收盘播报
	if afterClose {
		title := "今日收盘播报"
		url := "https://news.10jqka.com.cn/realtimenews.html"
		for _, n := range raw {
			if strings.Contains(n.Title, "A股收评") || strings.Contains(n.Title, "A股收盘") {
				title = n.Title
				if n.URL != "" {
					url = n.URL
				}
				break
			}
		}
		names := make([]string, 0, 3)
		for _, t := range top {
			if len(names) >= 3 {
				break
			}
			names = append(names, t.Name)
		}
		dir := "涨"
		if idx.Pct < 0 {
			dir = "跌"
		}
		summary := fmt.Sprintf("沪指%s%.2f%%，收报%.2f点，沪市成交%.0f亿元；%s板块涨幅居前。",
			dir, math.Abs(idx.Pct), idx.Price, idx.Amount/1e8, strings.Join(names, "、"))
		out = append(out, iaNewsItem{
			Time: "15:05", Tag: "收盘播报", Title: title, Summary: summary, URL: url,
		})
	}

	// 15:00 尾盘异动
	if closed && len(tailUp) > 0 && len(tailDown) > 0 {
		leader := tailUp[0]
		laggard := tailDown[0]
		if leader.Pct >= 0.15 {
			follow := make([]string, 0, 2)
			for _, x := range tailUp[1:] {
				if len(follow) >= 2 {
					break
				}
				follow = append(follow, x.Name)
			}
			title := fmt.Sprintf("尾盘异动：%s板块尾盘拉升%.2f%%", leader.Name, leader.Pct)
			summary := fmt.Sprintf("14:30-15:00，%s上涨%.2f%%", leader.Name, leader.Pct)
			if len(follow) > 0 {
				summary += fmt.Sprintf("，%s跟涨", strings.Join(follow, "、"))
			}
			summary += fmt.Sprintf("；%s板块领跌%.2f%%。", laggard.Name, math.Abs(laggard.Pct))
			out = append(out, iaNewsItem{
				Time: "15:00", Tag: "尾盘播报", Title: title, Summary: summary,
				URL: "https://news.10jqka.com.cn/realtimenews.html",
			})
		} else if laggard.Pct <= -0.15 {
			title := fmt.Sprintf("尾盘异动：%s板块尾盘走弱", laggard.Name)
			summary := fmt.Sprintf("14:30-15:00，%s下跌%.2f%%，%s板块逆势拉升%.2f%%。",
				laggard.Name, math.Abs(laggard.Pct), leader.Name, leader.Pct)
			out = append(out, iaNewsItem{
				Time: "15:00", Tag: "尾盘播报", Title: title, Summary: summary,
				URL: "https://news.10jqka.com.cn/realtimenews.html",
			})
		}
	}

	// 盘中快讯：按市场相关度打分，最多 5 条，间隔 >= 20 分钟
	cands := make([]iaNewsRaw, 0, len(raw))
	for _, n := range raw {
		if n.Time >= "15:00" || n.Time < "09:15" {
			continue
		}
		if strings.Contains(n.Title, "A股收评") {
			continue
		}
		if len([]rune(n.Title)) < 6 {
			continue
		}
		cands = append(cands, n)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		si, sj := iaNewsScore(cands[i], events), iaNewsScore(cands[j], events)
		if si != sj {
			return si > sj
		}
		return cands[i].Time > cands[j].Time
	})
	picked := make([]iaNewsRaw, 0, 5)
	for _, n := range cands {
		if len(picked) >= 5 {
			break
		}
		conflict := false
		for _, p := range picked {
			if absInt(hhmmMin(strings.ReplaceAll(n.Time, ":", ""))-hhmmMin(strings.ReplaceAll(p.Time, ":", ""))) < 20 {
				conflict = true
				break
			}
		}
		if conflict || iaNewsScore(n, events) <= 0 {
			continue
		}
		picked = append(picked, n)
	}
	for _, n := range picked {
		summary := trimRunes(n.Content, 110)
		if summary == trimRunes(n.Title, 110) {
			summary = ""
		}
		out = append(out, iaNewsItem{
			Time: n.Time, Tag: iaNewsTag(n.Title, n.Content), Title: n.Title,
			Summary: summary, URL: n.URL,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Time != out[j].Time {
			return out[i].Time > out[j].Time
		}
		return out[i].Tag == "涨停复盘"
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

// GetIntradayAnomaly 大盘异动
func (h *Handler) GetIntradayAnomaly(c *gin.Context) {
	refresh := c.Query("refresh") == "true"
	now := time.Now().In(time.FixedZone("CST", cstOffset))
	today := now.Format("20060102")
	reqDate := iaNormDate(c.Query("trade_date"))

	cacheKey := reqDate
	if cacheKey == "" {
		cacheKey = today
	}
	cacheTTL := 30 * time.Second
	if reqDate != "" && reqDate != today {
		cacheTTL = 10 * time.Minute
	}

	iaCacheMu.Lock()
	if !refresh && iaCache.val != nil && iaCache.key == cacheKey && time.Since(iaCache.at) < cacheTTL {
		val := iaCache.val
		iaCacheMu.Unlock()
		response.Success(c, val)
		return
	}
	iaCacheMu.Unlock()

	var (
		idx    iaIndexPayload
		boards iaBoardsPayload
		news   iaNewsPayload
		limits iaLimitPayload
		wg     sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		p := map[string]string{"code": "sh000001"}
		if reqDate != "" {
			p["date"] = reqDate
		}
		if err := akFetchData("/index_minute", p, &idx); err != nil {
			log.Printf("[IntradayAnomaly] index_minute %s: %v", reqDate, err)
		}
	}()
	// 同花顺免费分时仅提供最新交易日，历史日期不抓 90 个行业分时
	if reqDate == "" || reqDate == today {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := akFetchData("/board_minute_all", nil, &boards); err != nil {
				log.Printf("[IntradayAnomaly] board_minute_all: %v", err)
			}
		}()
	}
	wg.Wait()

	if len(idx.Points) == 0 {
		if reqDate != "" {
			response.Error(c, http.StatusNotFound, fmt.Sprintf("%s 该交易日分时数据暂不可用", reqDate))
		} else {
			response.Error(c, http.StatusServiceUnavailable, "分时数据暂不可用")
		}
		return
	}

	tradeDate := reqDate
	if tradeDate == "" {
		tradeDate = idx.Date
	}
	if tradeDate == "" {
		tradeDate = today
	}
	if reqDate != "" && idx.Date != "" && idx.Date != reqDate {
		response.Error(c, http.StatusNotFound, fmt.Sprintf("%s 该交易日分时数据暂不可用", reqDate))
		return
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := akFetchData("/news/intraday", map[string]string{"date": tradeDate}, &news); err != nil {
			log.Printf("[IntradayAnomaly] news/intraday %s: %v", tradeDate, err)
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := akFetchData("/limit_up", map[string]string{"trade_date": tradeDate}, &limits); err != nil {
			log.Printf("[IntradayAnomaly] limit_up %s: %v", tradeDate, err)
		}
	}()
	wg.Wait()

	// 当前交易日用 90 个行业分时算涨速异动；历史日期用「行业日涨跌 + 当日快讯」降级。
	pctMap, histTop, _ := iaHistoricalIndustries(tradeDate)
	events := buildIAEvents(boards.Items, idx.Points)
	top := iaTopIndustries(boards.Items)
	tailUp, tailDown := []iaIndustryPct{}, []iaIndustryPct{}
	if len(boards.Items) > 0 {
		times := boards.Items[0].Times
		endT := ""
		if len(times) > 0 {
			endT = times[len(times)-1]
		}
		tailUp, tailDown = iaTailMovers(boards.Items, "1430", endT)
	} else if len(histTop) > 0 {
		top = histTop
	}
	if len(events) == 0 && len(pctMap) > 0 && len(news.Items) > 0 {
		events = buildIANewsEvents(news.Items, pctMap, idx.Points)
	}

	dataMode := "close"
	if tradeDate == today && weekDayCST(now) {
		hm := now.Format("1504")
		if hm >= "0925" && hm <= "1505" {
			dataMode = "realtime"
		}
	}
	asOf := ""
	if len(idx.Points) > 0 {
		asOf = fmtHHMM(idx.Points[len(idx.Points)-1].T)
	}

	resp := &iaResp{
		TradeDate: tradeDate, DataMode: dataMode, AsOf: asOf,
		Index: idx, Points: idx.Points, Events: events,
		TopIndustries: top, TailUp: tailUp, TailDown: tailDown,
		News: buildIANews(tradeDate, idx, events, news.Items, limits.Stocks, top, tailUp, tailDown),
	}

	iaCacheMu.Lock()
	iaCache = iaCacheEntry{key: cacheKey, val: resp, at: time.Now()}
	iaCacheMu.Unlock()

	response.Success(c, resp)
}
