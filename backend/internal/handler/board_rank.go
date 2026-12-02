package handler

// 板块排行（同花顺 行业/概念）
// ------------------------------------------------------------------
// 数据源：
//   - 板块列表 / 实时涨跌幅 / 主力净流入：同花顺（akshare 微服务 /board_lists、/board_fund_flow）
//   - 3/5/20 日涨跌幅：同花顺板块指数历史（/board_index_hist），收盘后落库
//   - 涨跌停家数：东财涨停池/跌停池（akshare 微服务 /limit_up、/limit_down），按行业归集
//
// 数据口径：
//   - 行业二级 = 同花顺 90 个行业板块；行业一级 = 31 个申万一级（由下辖二级等权汇总）
//   - 概念 = 同花顺概念板块（约 375 个），概念无成分股涨停统计，涨停家数显示 “—”
//   - 历史日期（非当日）一律读 MySQL 快照，收盘后不再变化

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"quantmind/internal/model"
	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== 常量与静态映射 ====================

type brL1Def struct {
	Code string
	Name string
}

// 申万一级行业（31 个）
var swL1Boards = []brL1Def{
	{"801010.SI", "农林牧渔"}, {"801030.SI", "基础化工"}, {"801040.SI", "钢铁"},
	{"801050.SI", "有色金属"}, {"801080.SI", "电子"}, {"801110.SI", "家用电器"},
	{"801120.SI", "食品饮料"}, {"801130.SI", "纺织服饰"}, {"801140.SI", "轻工制造"},
	{"801150.SI", "医药生物"}, {"801160.SI", "公用事业"}, {"801170.SI", "交通运输"},
	{"801180.SI", "房地产"}, {"801200.SI", "商贸零售"}, {"801210.SI", "社会服务"},
	{"801230.SI", "综合"}, {"801710.SI", "建筑材料"}, {"801720.SI", "建筑装饰"},
	{"801730.SI", "电力设备"}, {"801740.SI", "国防军工"}, {"801750.SI", "计算机"},
	{"801760.SI", "传媒"}, {"801770.SI", "通信"}, {"801780.SI", "银行"},
	{"801790.SI", "非银金融"}, {"801880.SI", "汽车"}, {"801890.SI", "机械设备"},
	{"801950.SI", "煤炭"}, {"801960.SI", "石油石化"}, {"801970.SI", "环保"},
	{"801980.SI", "美容护理"},
}

// 同花顺 90 个行业板块 → 申万一级行业
var thsIndustryToL1 = map[string]string{
	"半导体": "电子", "白酒": "食品饮料", "白色家电": "家用电器", "保险": "非银金融",
	"包装印刷": "轻工制造", "厨卫电器": "家用电器", "电池": "电力设备", "电机": "电力设备",
	"电力": "公用事业", "电网设备": "电力设备", "多元金融": "非银金融", "电子化学品": "电子",
	"房地产": "房地产", "风电设备": "电力设备", "非金属材料": "基础化工", "服装家纺": "纺织服饰",
	"纺织制造": "纺织服饰", "工程机械": "机械设备", "光伏设备": "电力设备", "贵金属": "有色金属",
	"轨交设备": "机械设备", "港口航运": "交通运输", "公路铁路运输": "交通运输", "钢铁": "钢铁",
	"光学光电子": "电子", "工业金属": "有色金属", "环保设备": "环保", "环境治理": "环保",
	"互联网电商": "商贸零售", "黑色家电": "家用电器", "化学纤维": "基础化工", "化学原料": "基础化工",
	"化学制品": "基础化工", "化学制药": "医药生物", "IT服务": "计算机", "机场航运": "交通运输",
	"军工电子": "国防军工", "军工装备": "国防军工", "家居用品": "轻工制造", "计算机设备": "计算机",
	"金属新材料": "有色金属", "教育": "社会服务", "建筑材料": "建筑材料", "建筑装饰": "建筑装饰",
	"零售": "商贸零售", "旅游及酒店": "社会服务", "美容护理": "美容护理", "煤炭开采加工": "煤炭",
	"贸易": "商贸零售", "农产品加工": "农林牧渔", "农化制品": "基础化工", "能源金属": "有色金属",
	"汽车服务及其他": "汽车", "汽车零部件": "汽车", "汽车整车": "汽车", "其他电源设备": "电力设备",
	"其他电子": "电子", "其他社会服务": "社会服务", "软件开发": "计算机", "燃气": "公用事业",
	"塑料制品": "基础化工", "食品加工制造": "食品饮料", "生物制品": "医药生物", "石油加工贸易": "石油石化",
	"通信服务": "通信", "通信设备": "通信", "通用设备": "机械设备", "文化传媒": "传媒",
	"物流": "交通运输", "消费电子": "电子", "小家电": "家用电器", "小金属": "有色金属",
	"橡胶制品": "基础化工", "元件": "电子", "医疗服务": "医药生物", "医疗器械": "医药生物",
	"饮料制造": "食品饮料", "油气开采及服务": "石油石化", "影视院线": "传媒", "游戏": "传媒",
	"银行": "银行", "医药商业": "医药生物", "养殖业": "农林牧渔", "自动化设备": "机械设备",
	"综合": "综合", "证券": "非银金融", "中药": "医药生物", "专用设备": "机械设备",
	"造纸": "轻工制造", "种植业与林业": "农林牧渔",
}

// ==================== 数据结构 ====================

type brBoard struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Level      int      `json:"level"`
	ParentCode string   `json:"parent_code"`
	ParentName string   `json:"parent_name"`
	PctChg     float64  `json:"pct_chg"`
	Pct1       *float64 `json:"pct_1"`
	Pct3       *float64 `json:"pct_3"`
	Pct5       *float64 `json:"pct_5"`
	Pct20      *float64 `json:"pct_20"`
	NetAmount  *float64 `json:"net_amount"`
	LimitUp    *int     `json:"limit_up"`
	LimitDown  *int     `json:"limit_down"`
	LeadStock  string   `json:"lead_stock"`
	LeadPct    float64  `json:"lead_pct"`
	Companies  int      `json:"companies"`
	IndexValue float64  `json:"index_value"`
	NoData     bool     `json:"no_data,omitempty"`
	Children   []brBoard `json:"children,omitempty"`
}

type brFFRow struct {
	Name       string  `json:"name"`
	Pct        float64 `json:"pct"`
	NetAmount  float64 `json:"net_amount"`
	IndexValue float64 `json:"index_value"`
	Companies  int     `json:"companies"`
	LeadStock  string  `json:"lead_stock"`
	LeadPct    float64 `json:"lead_pct"`
}

type brFFPayload struct {
	AsOf     string    `json:"as_of"`
	Industry []brFFRow `json:"industry"`
	Concept  []brFFRow `json:"concept"`
}

type brListEntry struct {
	Name     string `json:"name"`
	Code     string `json:"code"`
	Category string `json:"category"`
}

type brHistRow struct {
	Date   string  `json:"date"`
	Close  float64 `json:"close"`
	Amount float64 `json:"amount"`
}

type brPayload struct {
	Date   string
	Mode   string // realtime / eod
	AsOf   string
	Boards []brBoard
}

// ==================== 缓存 ====================

var brListMu sync.Mutex
var brListItems []brListEntry
var brListAt time.Time

var brFFMu sync.Mutex
var brFFVal *brFFPayload
var brFFAt time.Time

var brLimitMu sync.Mutex
var brLimitDate string
var brLimitAt time.Time
var brLimitUp = map[string]int{}
var brLimitDown = map[string]int{}

// ==================== akshare 微服务调用 ====================

func akFetchData(path string, params map[string]string, out interface{}) error {
	base := getAkShareServiceURL()
	u := strings.TrimRight(base, "/") + path
	if len(params) > 0 {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		u += "?" + q.Encode()
	}
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var wrap struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return fmt.Errorf("akshare %s 解析失败: %w", path, err)
	}
	if wrap.Code != 0 {
		s := string(body)
		if len(s) > 200 {
			s = s[:200]
		}
		return fmt.Errorf("akshare %s 返回错误: %s", path, s)
	}
	if out != nil && len(wrap.Data) > 0 {
		return json.Unmarshal(wrap.Data, out)
	}
	return nil
}

// getBoardLists 同花顺行业+概念板块列表（6 小时缓存）
func getBoardLists(force bool) []brListEntry {
	brListMu.Lock()
	defer brListMu.Unlock()
	if !force && len(brListItems) > 0 && time.Since(brListAt) < 6*time.Hour {
		return brListItems
	}
	var data struct {
		Items []brListEntry `json:"items"`
	}
	if err := akFetchData("/board_lists", nil, &data); err != nil {
		log.Printf("[BoardRank] 获取板块列表失败: %v", err)
		return brListItems
	}
	if len(data.Items) > 0 {
		brListItems = data.Items
		brListAt = time.Now()
	}
	return brListItems
}

// getBoardFF 同花顺行业+概念实时资金流（45 秒缓存）
func getBoardFF(force bool) (*brFFPayload, error) {
	brFFMu.Lock()
	defer brFFMu.Unlock()
	if !force && brFFVal != nil && time.Since(brFFAt) < 45*time.Second {
		return brFFVal, nil
	}
	var data brFFPayload
	if err := akFetchData("/board_fund_flow", nil, &data); err != nil {
		if brFFVal != nil {
			return brFFVal, nil
		}
		return nil, err
	}
	if len(data.Industry) > 0 || len(data.Concept) > 0 {
		brFFVal = &data
		brFFAt = time.Now()
	}
	return brFFVal, nil
}

type brLimitCounts struct {
	Up   map[string]int
	Down map[string]int
}

// fetchLimitCountsRaw 拉取指定交易日的涨停/跌停家数（按东财行业名）
func fetchLimitCountsRaw(tradeDate string) *brLimitCounts {
	out := &brLimitCounts{Up: map[string]int{}, Down: map[string]int{}}
	var upData struct {
		Stocks []struct {
			Industry string `json:"industry"`
		} `json:"stocks"`
	}
	if err := akFetchData("/limit_up", map[string]string{"trade_date": tradeDate}, &upData); err != nil {
		log.Printf("[BoardRank] 获取涨停池失败(%s): %v", tradeDate, err)
	}
	for _, s := range upData.Stocks {
		if n := normalizeIndustryName(s.Industry); n != "" {
			out.Up[n]++
		}
	}
	var downData struct {
		Stocks []struct {
			Industry string `json:"industry"`
		} `json:"stocks"`
	}
	if err := akFetchData("/limit_down", map[string]string{"trade_date": tradeDate}, &downData); err != nil {
		log.Printf("[BoardRank] 获取跌停池失败(%s): %v", tradeDate, err)
	}
	for _, s := range downData.Stocks {
		if n := normalizeIndustryName(s.Industry); n != "" {
			out.Down[n]++
		}
	}
	return out
}

// getLimitCounts 当日涨停/跌停家数（5 分钟缓存）
func getLimitCounts(tradeDate string) *brLimitCounts {
	brLimitMu.Lock()
	defer brLimitMu.Unlock()
	if brLimitDate == tradeDate && time.Since(brLimitAt) < 5*time.Minute {
		return &brLimitCounts{Up: brLimitUp, Down: brLimitDown}
	}
	counts := fetchLimitCountsRaw(tradeDate)
	brLimitDate = tradeDate
	brLimitAt = time.Now()
	brLimitUp = counts.Up
	brLimitDown = counts.Down
	return counts
}

// normalizeIndustryName 去掉 Ⅱ/Ⅲ 层级后缀
func normalizeIndustryName(name string) string {
	s := strings.TrimSpace(name)
	for _, suffix := range []string{"Ⅲ", "Ⅱ", "Ⅰ", "III", "II"} {
		s = strings.ReplaceAll(s, suffix, "")
	}
	return strings.TrimSpace(s)
}

// matchIndustry 把东财涨停池的行业名对齐到同花顺行业板块名
func matchIndustry(name string, thsSet map[string]bool) string {
	n := normalizeIndustryName(name)
	if n == "" {
		return ""
	}
	if thsSet[n] {
		return n
	}
	best := ""
	for ths := range thsSet {
		if strings.Contains(n, ths) || strings.Contains(ths, n) {
			if len(ths) > len(best) {
				best = ths
			}
		}
	}
	return best
}

// ==================== 概念板块涨停家数（个股 → 概念反查） ====================

var (
	brStockConceptMu    sync.Mutex
	brStockConceptCache = map[string]brStockConceptEntry{}

	brConceptLimitMu   sync.Mutex
	brConceptLimitDate string
	brConceptLimitAt   time.Time
	brConceptLimitUp   = map[string]int{}
	brConceptLimitDown = map[string]int{}
	brConceptLimitBusy atomic.Bool
)

type brStockConceptEntry struct {
	Names []string
	At    time.Time
}

func getStockConcepts(code string) []string {
	brStockConceptMu.Lock()
	e, ok := brStockConceptCache[code]
	brStockConceptMu.Unlock()
	if ok && time.Since(e.At) < 6*time.Hour {
		return e.Names
	}
	var data struct {
		Concepts []string `json:"concepts"`
	}
	if err := akFetchData("/stock_concepts", map[string]string{"code": code}, &data); err != nil {
		return nil
	}
	brStockConceptMu.Lock()
	brStockConceptCache[code] = brStockConceptEntry{Names: data.Concepts, At: time.Now()}
	brStockConceptMu.Unlock()
	return data.Concepts
}

func fetchLimitStockCodes(date string) ([]string, []string) {
	var up, down []string
	var upData struct {
		Stocks []struct {
			Code string `json:"code"`
		} `json:"stocks"`
	}
	if err := akFetchData("/limit_up", map[string]string{"trade_date": date}, &upData); err == nil {
		for _, s := range upData.Stocks {
			if s.Code != "" {
				up = append(up, s.Code)
			}
		}
	}
	var downData struct {
		Stocks []struct {
			Code string `json:"code"`
		} `json:"stocks"`
	}
	if err := akFetchData("/limit_down", map[string]string{"trade_date": date}, &downData); err == nil {
		for _, s := range downData.Stocks {
			if s.Code != "" {
				down = append(down, s.Code)
			}
		}
	}
	return up, down
}

func cachedConceptLimits(date string) (*brLimitCounts, bool) {
	brConceptLimitMu.Lock()
	defer brConceptLimitMu.Unlock()
	if brConceptLimitDate == date && (len(brConceptLimitUp) > 0 || len(brConceptLimitDown) > 0) {
		return &brLimitCounts{Up: brConceptLimitUp, Down: brConceptLimitDown}, true
	}
	return nil, false
}

// computeConceptLimitCounts 后台统计当日涨停/跌停个股所属概念的家数
func computeConceptLimitCounts(date string) {
	if !brConceptLimitBusy.CompareAndSwap(false, true) {
		return
	}
	defer brConceptLimitBusy.Store(false)

	upCodes, downCodes := fetchLimitStockCodes(date)
	up := map[string]int{}
	down := map[string]int{}
	calc := func(codes []string, target map[string]int) {
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, c := range codes {
			wg.Add(1)
			sem <- struct{}{}
			go func(c string) {
				defer wg.Done()
				defer func() { <-sem }()
				names := getStockConcepts(c)
				if len(names) == 0 {
					return
				}
				mu.Lock()
				for _, n := range names {
					target[n]++
				}
				mu.Unlock()
			}(c)
		}
		wg.Wait()
	}
	calc(upCodes, up)
	calc(downCodes, down)

	brConceptLimitMu.Lock()
	brConceptLimitDate = date
	brConceptLimitAt = time.Now()
	brConceptLimitUp = up
	brConceptLimitDown = down
	brConceptLimitMu.Unlock()
	log.Printf("[BoardRank] 概念涨停家数已更新 %s：涨停股 %d 只 / 跌停股 %d 只，覆盖概念 %d 个",
		date, len(upCodes), len(downCodes), len(up)+len(down))
}

// ==================== 组装板块列表 ====================

func buildBoardUniverse() []brBoard {
	entries := getBoardLists(false)
	l1ByCode := map[string]brL1Def{}
	for _, l1 := range swL1Boards {
		l1ByCode[l1.Name] = l1
	}
	var out []brBoard
	for _, e := range entries {
		if e.Category == "industry" {
			l1Name := thsIndustryToL1[e.Name]
			l1, ok := l1ByCode[l1Name]
			if !ok {
				l1 = brL1Def{Name: "其他行业"}
			}
			out = append(out, brBoard{
				Code:       e.Code,
				Name:       e.Name,
				Category:   "industry",
				Level:      2,
				ParentCode: l1.Code,
				ParentName: l1.Name,
			})
		} else {
			out = append(out, brBoard{
				Code:     e.Code,
				Name:     e.Name,
				Category: "concept",
				Level:    0,
			})
		}
	}
	for _, l1 := range swL1Boards {
		out = append(out, brBoard{
			Code:     l1.Code,
			Name:     l1.Name,
			Category: "industry",
			Level:    1,
		})
	}
	return out
}

// aggregateL1 由二级行业汇总一级行业（等权平均涨跌幅，净额/涨跌停家数求和）
func aggregateL1(boards []brBoard) []brBoard {
	groups := map[string][]brBoard{}
	for _, b := range boards {
		if b.Category == "industry" && b.Level == 2 {
			groups[b.ParentName] = append(groups[b.ParentName], b)
		}
	}
	index := map[string]int{}
	for i, b := range boards {
		if b.Category == "industry" && b.Level == 1 {
			index[b.Name] = i
		}
	}
	for l1Name, children := range groups {
		idx, ok := index[l1Name]
		if !ok || len(children) == 0 {
			continue
		}
		pct, net := 0.0, 0.0
		up, down, companies := 0, 0, 0
		hasNet, hasLimit := false, false
		for _, c := range children {
			pct += c.PctChg
			companies += c.Companies
			if c.NetAmount != nil {
				net += *c.NetAmount
				hasNet = true
			}
			if c.LimitUp != nil && c.LimitDown != nil {
				up += *c.LimitUp
				down += *c.LimitDown
				hasLimit = true
			}
		}
		b := &boards[idx]
		b.PctChg = round2(pct / float64(len(children)))
		b.Companies = companies
		if hasNet {
			v := round2(net)
			b.NetAmount = &v
		}
		if hasLimit {
			u, d := up, down
			b.LimitUp = &u
			b.LimitDown = &d
		}
	}
	return boards
}

// ==================== 实时排行 ====================

func buildLiveBoardRank(force bool) (*brPayload, error) {
	ff, err := getBoardFF(force)
	if err != nil {
		return nil, err
	}
	boards := buildBoardUniverse()
	today := time.Now().Format("20060102")

	ffByName := map[string]brFFRow{}
	for _, r := range ff.Industry {
		ffByName["industry|"+r.Name] = r
	}
	for _, r := range ff.Concept {
		ffByName["concept|"+r.Name] = r
	}

	limits := getLimitCounts(today)
	conceptLimits, hasConceptLimits := cachedConceptLimits(today)
	thsSet := map[string]bool{}
	for _, b := range boards {
		if b.Category == "industry" && b.Level == 2 {
			thsSet[b.Name] = true
		}
	}

	for i := range boards {
		b := &boards[i]
		if b.Level == 1 {
			continue
		}
		r, ok := ffByName[b.Category+"|"+b.Name]
		if ok {
			b.PctChg = r.Pct
			b.IndexValue = r.IndexValue
			b.Companies = r.Companies
			b.LeadStock = r.LeadStock
			b.LeadPct = r.LeadPct
			v := r.NetAmount
			b.NetAmount = &v
		} else {
			b.NoData = true
		}
		if b.Category == "industry" {
			u, d := 0, 0
			if matched := matchIndustry(b.Name, thsSet); matched != "" {
				u = limits.Up[matched]
				d = limits.Down[matched]
			}
			b.LimitUp = &u
			b.LimitDown = &d
		} else if hasConceptLimits {
			u := conceptLimits.Up[b.Name]
			d := conceptLimits.Down[b.Name]
			b.LimitUp = &u
			b.LimitDown = &d
		} else {
			// 概念涨停家数尚未统计完成 → -1 表示暂无数据
			na := -1
			b.LimitUp = &na
			b.LimitDown = &na
		}
	}
	boards = aggregateL1(boards)
	attachPeriodReturns(boards, today, true)
	return &brPayload{Date: today, Mode: "realtime", AsOf: ff.AsOf, Boards: boards}, nil
}

// ==================== 数据库排行 ====================

func dbBoardRank(date string) (*brPayload, error) {
	var rows []model.BoardRankDaily
	if err := repository.DB.Where("trade_date = ?", date).Find(&rows).Error; err != nil {
		return nil, err
	}
	boards := make([]brBoard, 0, len(rows))
	for _, r := range rows {
		b := brBoard{
			Code:       r.BoardCode,
			Name:       r.BoardName,
			Category:   r.Category,
			Level:      r.Level,
			ParentCode: r.ParentCode,
			ParentName: r.ParentName,
			PctChg:     r.PctChg,
			NetAmount:  r.NetAmount,
		}
		u, d := r.LimitUp, r.LimitDown
		b.LimitUp = &u
		b.LimitDown = &d
		boards = append(boards, b)
	}
	attachPeriodReturns(boards, date, false)
	return &brPayload{Date: date, Mode: "eod", Boards: boards}, nil
}

// attachPeriodReturns 用数据库里的日涨跌幅链式计算 3/5/20 日区间涨幅
func attachPeriodReturns(boards []brBoard, endDate string, live bool) {
	var dates []string
	repository.DB.Model(&model.BoardRankDaily{}).
		Where("trade_date <= ?", endDate).
		Distinct("trade_date").
		Order("trade_date DESC").
		Limit(25).
		Pluck("trade_date", &dates)

	finish := dates
	if live {
		if len(finish) == 0 || finish[0] != endDate {
			finish = append([]string{endDate}, finish...)
		}
	}
	if len(finish) > 21 {
		finish = finish[:21]
	}
	if len(finish) == 0 {
		return
	}
	series := map[string]map[string]float64{}
	if len(dates) > 0 {
		var rows []struct {
			TradeDate string
			BoardCode string
			PctChg    float64
		}
		repository.DB.Model(&model.BoardRankDaily{}).
			Select("trade_date, board_code, pct_chg").
			Where("trade_date IN ?", dates).
			Find(&rows)
		for _, r := range rows {
			if series[r.BoardCode] == nil {
				series[r.BoardCode] = map[string]float64{}
			}
			series[r.BoardCode][r.TradeDate] = r.PctChg
		}
	}
	for i := range boards {
		b := &boards[i]
		if live && b.NoData {
			// 实时源未覆盖该板块（少数概念）→ 各周期涨幅均视为暂无
			b.Pct1, b.Pct3, b.Pct5, b.Pct20 = nil, nil, nil, nil
			continue
		}
		if live {
			if series[b.Code] == nil {
				series[b.Code] = map[string]float64{}
			}
			series[b.Code][endDate] = b.PctChg
		}
		per := series[b.Code]
		if per == nil {
			continue
		}
		b.Pct1 = compoundPct(per, finish, 1)
		b.Pct3 = compoundPct(per, finish, 3)
		b.Pct5 = compoundPct(per, finish, 5)
		b.Pct20 = compoundPct(per, finish, 20)
	}
}

func compoundPct(per map[string]float64, dates []string, n int) *float64 {
	if n <= 0 || len(dates) < n {
		return nil
	}
	prod := 1.0
	for i := 0; i < n; i++ {
		p, ok := per[dates[i]]
		if !ok {
			return nil
		}
		prod *= 1 + p/100
	}
	v := round2((prod - 1) * 100)
	return &v
}

// ==================== 接口 ====================

// GetBoardRank 板块排行
// GET /market/board-rank?tab=all|industry|concept&rule=pct|net|limit&period=1|3|5|20&level=all|l1|l2&date=YYYY-MM-DD&limit=20&refresh=true
func (h *Handler) GetBoardRank(c *gin.Context) {
	tab := c.DefaultQuery("tab", "all")
	rule := c.DefaultQuery("rule", "pct")
	period, _ := strconv.Atoi(c.DefaultQuery("period", "1"))
	if period != 1 && period != 3 && period != 5 && period != 20 {
		period = 1
	}
	level := c.DefaultQuery("level", "all")
	dir := c.DefaultQuery("dir", "desc")
	limitN, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limitN <= 0 || limitN > 200 {
		limitN = 20
	}
	date := normalizeDateParam(c.Query("date"))
	refresh := c.Query("refresh") == "true"

	payload, err := buildBoardRankPayload(date, refresh)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]brBoard, 0, len(payload.Boards))
	childrenByParent := map[string][]brBoard{}
	for _, b := range payload.Boards {
		if b.Level == 2 && b.ParentCode != "" {
			childrenByParent[b.ParentCode] = append(childrenByParent[b.ParentCode], b)
		}
	}
	for _, b := range payload.Boards {
		if tab == "industry" && b.Category != "industry" {
			continue
		}
		if tab == "concept" && b.Category != "concept" {
			continue
		}
		if level == "l1" && b.Level != 1 {
			continue
		}
		if level == "l2" && b.Level != 2 {
			continue
		}
		// 二级行业挂到一级行业下，不单独参与排名
		if level != "l2" && tab != "concept" && b.Level == 2 {
			continue
		}
		items = append(items, b)
	}

	// 一级行业附带下辖二级行业（子项按同一规则排序）
	if level != "l2" && tab != "concept" {
		for i := range items {
			if items[i].Level != 1 {
				continue
			}
			children := childrenByParent[items[i].Code]
			if len(children) == 0 {
				continue
			}
			sortBoardRank(children, rule, period, dir)
			items[i].Children = children
		}
	}

	sortBoardRank(items, rule, period, dir)
	total := len(items)
	if limitN < total {
		items = items[:limitN]
	}

	response.Success(c, gin.H{
		"trade_date": payload.Date,
		"data_mode":  payload.Mode,
		"as_of":      payload.AsOf,
		"items":      items,
		"total":      total,
		"rule":       rule,
		"period":     period,
	})
}

func buildBoardRankPayload(date string, refresh bool) (*brPayload, error) {
	now := time.Now()
	today := now.Format("20060102")
	if date == "" {
		date = today
	}
	minutes := now.Hour()*60 + now.Minute()
	isTradingDay := now.Weekday() != time.Saturday && now.Weekday() != time.Sunday
	if date == today && isTradingDay && minutes >= 9*60+15 {
		payload, err := buildLiveBoardRank(refresh)
		if err == nil {
			return payload, nil
		}
		log.Printf("[BoardRank] 实时数据获取失败，回退数据库: %v", err)
	}
	return dbBoardRank(date)
}

func normalizeDateParam(v string) string {
	v = strings.TrimSpace(v)
	v = strings.ReplaceAll(v, "-", "")
	if len(v) != 8 {
		return ""
	}
	if _, err := strconv.Atoi(v); err != nil {
		return ""
	}
	return v
}

func sortBoardRank(items []brBoard, rule string, period int, dir string) {
	asc := dir == "asc"
	val := func(b brBoard) (float64, bool) {
		switch rule {
		case "net":
			if b.NetAmount == nil {
				return 0, false
			}
			return *b.NetAmount, true
		case "limit":
			if b.LimitUp == nil || b.LimitDown == nil || *b.LimitUp < 0 {
				return 0, false
			}
			return float64(*b.LimitUp + *b.LimitDown), true
		default:
			var p *float64
			switch period {
			case 3:
				p = b.Pct3
			case 5:
				p = b.Pct5
			case 20:
				p = b.Pct20
			default:
				p = b.Pct1
			}
			if p == nil {
				return 0, false
			}
			return *p, true
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		vi, oki := val(items[i])
		vj, okj := val(items[j])
		if oki != okj {
			return oki
		}
		if !oki {
			return false
		}
		if vi == vj {
			return items[i].PctChg > items[j].PctChg
		}
		if asc {
			return vi < vj
		}
		return vi > vj
	})
}

// ==================== 落库 ====================

// AutoMigrateBoardRankModels 迁移板块排行快照表
func AutoMigrateBoardRankModels(db *gorm.DB) {
	db.AutoMigrate(&model.BoardRankDaily{})
	log.Println("[BoardRank] board_rank_daily 表已迁移")
}

func round2(v float64) float64 {
	if v >= 0 {
		return float64(int64(v*100+0.5)) / 100
	}
	return float64(int64(v*100-0.5)) / 100
}

func persistBoardRank(payload *brPayload) error {
	records := make([]model.BoardRankDaily, 0, len(payload.Boards))
	for _, b := range payload.Boards {
		rec := model.BoardRankDaily{
			TradeDate:  payload.Date,
			BoardCode:  b.Code,
			BoardName:  b.Name,
			Category:   b.Category,
			Level:      b.Level,
			ParentCode: b.ParentCode,
			ParentName: b.ParentName,
			PctChg:     round2(b.PctChg),
		}
		if b.NetAmount != nil {
			v := round2(*b.NetAmount)
			rec.NetAmount = &v
		}
		if b.LimitUp != nil {
			rec.LimitUp = *b.LimitUp
		}
		if b.LimitDown != nil {
			rec.LimitDown = *b.LimitDown
		}
		records = append(records, rec)
	}
	return repository.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("trade_date = ?", payload.Date).Delete(&model.BoardRankDaily{}).Error; err != nil {
			return err
		}
		if len(records) == 0 {
			return nil
		}
		return tx.CreateInBatches(records, 200).Error
	})
}

func upsertBoardRank(records []model.BoardRankDaily) error {
	if len(records) == 0 {
		return nil
	}
	return repository.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "trade_date"}, {Name: "board_code"}},
		DoUpdates: clause.AssignmentColumns([]string{"pct_chg", "net_amount", "limit_up", "limit_down", "updated_at"}),
	}).CreateInBatches(records, 200).Error
}

func boardRowsExist(date string) bool {
	var n int64
	repository.DB.Model(&model.BoardRankDaily{}).Where("trade_date = ?", date).Count(&n)
	return n > 0
}

// ==================== 后台任务 ====================

// StartBoardRankWorker 启动板块排行后台任务
//   - 盘中刷新概念涨停家数
//   - 收盘后落库当日快照
//   - 启动时补齐近 20 个交易日的板块历史
func StartBoardRankWorker() {
	go func() { time.Sleep(20 * time.Second); backfillBoardHistory() }()
	go func() {
		time.Sleep(45 * time.Second)
		computeConceptLimitCounts(time.Now().Format("20060102"))
	}()
	go boardRankSampler()
	go boardRankSnapshotTicker()
}

func boardRankSampler() {
	for {
		time.Sleep(60 * time.Second)
		now := time.Now()
		if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
			continue
		}
		minutes := now.Hour()*60 + now.Minute()
		if minutes < 9*60+30 || minutes > 15*60+10 {
			continue
		}
		// 概念涨停家数：盘中每 5 分钟刷新一次
		today := now.Format("20060102")
		brConceptLimitMu.Lock()
		stale := brConceptLimitDate != today || time.Since(brConceptLimitAt) > 5*time.Minute
		brConceptLimitMu.Unlock()
		if stale {
			go computeConceptLimitCounts(today)
		}
	}
}

func boardRankSnapshotTicker() {
	for {
		time.Sleep(2 * time.Minute)
		now := time.Now()
		if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
			continue
		}
		minutes := now.Hour()*60 + now.Minute()
		if minutes < 15*60+5 || minutes > 20*60 {
			continue
		}
		today := now.Format("20060102")
		if boardRowsExist(today) {
			continue
		}
		payload, err := buildLiveBoardRank(true)
		if err != nil {
			log.Printf("[BoardRank] 收盘快照失败: %v", err)
			continue
		}
		if err := persistBoardRank(payload); err != nil {
			log.Printf("[BoardRank] 收盘快照落库失败: %v", err)
			continue
		}
		log.Printf("[BoardRank] 收盘快照已保存 %s，共 %d 个板块", payload.Date, len(payload.Boards))
	}
}

// lastTradingDates 最近 n 个交易日（降序），来自 Tushare index_daily
func lastTradingDates(n int) []string {
	start := time.Now().AddDate(0, 0, -60).Format("20060102")
	resp, err := callTushareAPI("index_daily", map[string]string{
		"ts_code":    "000001.SH",
		"start_date": start,
	}, "trade_date")
	if err != nil {
		log.Printf("[BoardRank] 获取交易日失败: %v", err)
		return nil
	}
	var dates []string
	for _, row := range resp.Data.Items {
		if len(row) == 0 {
			continue
		}
		if s, ok := row[0].(string); ok && s != "" {
			dates = append(dates, strings.ReplaceAll(s, "-", ""))
		}
	}
	// Tushare 返回顺序不稳定，先升序再取最近 n 个
	sort.Strings(dates)
	if len(dates) > n {
		dates = dates[len(dates)-n:]
	}
	// 降序
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
	}
	return dates
}

// backfillBoardHistory 用同花顺板块指数历史补齐近 20 个交易日
func backfillBoardHistory() {
	dates := lastTradingDates(21)
	if len(dates) == 0 {
		return
	}
	startDate, endDate := dates[len(dates)-1], dates[0]
	needed := map[string]bool{}
	for _, d := range dates {
		needed[d] = true
	}

	// 已有覆盖度：每个板块在区间内已落库的天数
	existing := map[string]int{}
	var cntRows []struct {
		BoardCode string
		Cnt       int
	}
	repository.DB.Model(&model.BoardRankDaily{}).
		Select("board_code, count(*) as cnt").
		Where("trade_date >= ? AND trade_date <= ?", startDate, endDate).
		Group("board_code").Scan(&cntRows)
	for _, r := range cntRows {
		existing[r.BoardCode] = r.Cnt
	}

	// 历史涨跌停家数（按日期一次拉取，仅在有板块需要补齐时执行）
	limitsByDate := map[string]*brLimitCounts{}
	thsSet := map[string]bool{}
	boards := buildBoardUniverse()
	// akshare 可能尚未就绪 → 板块列表为空时重试
	for attempt := 0; attempt < 6 && len(boards) <= len(swL1Boards); attempt++ {
		log.Printf("[BoardRank] 板块列表为空，30 秒后重试(%d/6)", attempt+1)
		time.Sleep(30 * time.Second)
		getBoardLists(true)
		boards = buildBoardUniverse()
	}
	if len(boards) <= len(swL1Boards) {
		log.Printf("[BoardRank] 板块列表获取失败，跳过历史补齐")
		return
	}
	for _, b := range boards {
		if b.Category == "industry" && b.Level == 2 {
			thsSet[b.Name] = true
		}
	}

	type job struct{ board brBoard }
	jobs := make(chan brBoard, 8)
	var mu sync.Mutex
	var all []model.BoardRankDaily
	var wg sync.WaitGroup

	workers := 4
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range jobs {
				recs := backfillOneBoard(b, startDate, endDate, needed, limitsByDate, thsSet)
				if len(recs) == 0 {
					continue
				}
				mu.Lock()
				all = append(all, recs...)
				mu.Unlock()
			}
		}()
	}

	queued := 0
	for _, b := range boards {
		if b.Level == 1 || b.Code == "" {
			continue
		}
		if existing[b.Code] >= len(dates)-2 {
			continue
		}
		if queued == 0 {
			// 首个待补齐板块 → 先拉历史涨跌停家数
			for _, d := range dates {
				limitsByDate[d] = fetchLimitCountsRaw(d)
			}
		}
		jobs <- b
		queued++
	}
	close(jobs)
	wg.Wait()
	log.Printf("[BoardRank] 历史补齐：%d 个板块，%d 条记录", queued, len(all))

	if len(all) > 0 {
		if err := upsertBoardRank(all); err != nil {
			log.Printf("[BoardRank] 历史落库失败: %v", err)
			return
		}
	}
	backfillL1Rows(startDate, endDate)
}

// backfillOneBoard 拉取单个板块指数历史，换算成每日涨跌幅
func backfillOneBoard(b brBoard, startDate, endDate string, needed map[string]bool, limits map[string]*brLimitCounts, thsSet map[string]bool) []model.BoardRankDaily {
	histStart := shiftDate(startDate, -25)
	var data struct {
		Items []brHistRow `json:"items"`
	}
	if err := akFetchData("/board_index_hist", map[string]string{
		"code":     b.Code,
		"category": b.Category,
		"start":    histStart,
		"end":      endDate,
	}, &data); err != nil {
		log.Printf("[BoardRank] 历史获取失败 %s(%s): %v", b.Name, b.Code, err)
		return nil
	}
	if len(data.Items) < 2 {
		return nil
	}
	pctByDate := map[string]float64{}
	for i := 1; i < len(data.Items); i++ {
		prev := data.Items[i-1].Close
		if prev <= 0 {
			continue
		}
		d := strings.ReplaceAll(data.Items[i].Date, "-", "")
		pctByDate[d] = (data.Items[i].Close/prev - 1) * 100
	}
	out := make([]model.BoardRankDaily, 0, len(needed))
	for d := range needed {
		p, ok := pctByDate[d]
		if !ok {
			continue
		}
		rec := model.BoardRankDaily{
			TradeDate:  d,
			BoardCode:  b.Code,
			BoardName:  b.Name,
			Category:   b.Category,
			Level:      b.Level,
			ParentCode: b.ParentCode,
			ParentName: b.ParentName,
			PctChg:     round2(p),
		}
		if b.Category == "industry" {
			u, dn := 0, 0
			if lc := limits[d]; lc != nil {
				if matched := matchIndustry(b.Name, thsSet); matched != "" {
					u = lc.Up[matched]
					dn = lc.Down[matched]
				}
			}
			rec.LimitUp = u
			rec.LimitDown = dn
		} else {
			// 历史日期不回溯概念涨停家数 → -1 表示暂无
			rec.LimitUp = -1
			rec.LimitDown = -1
		}
		out = append(out, rec)
	}
	return out
}

// backfillL1Rows 按日汇总一级行业（下辖二级等权）
func backfillL1Rows(startDate, endDate string) {
	var rows []model.BoardRankDaily
	repository.DB.Where("trade_date >= ? AND trade_date <= ? AND category = ? AND level = ?",
		startDate, endDate, "industry", 2).Find(&rows)
	type agg struct {
		pct  float64
		n    int
		up   int
		down int
	}
	m := map[string]*agg{}
	for _, r := range rows {
		if r.ParentName == "" {
			continue
		}
		key := r.TradeDate + "|" + r.ParentName
		a := m[key]
		if a == nil {
			a = &agg{}
			m[key] = a
		}
		a.pct += r.PctChg
		a.n++
		a.up += r.LimitUp
		a.down += r.LimitDown
	}
	codeByName := map[string]string{}
	for _, l1 := range swL1Boards {
		codeByName[l1.Name] = l1.Code
	}
	var recs []model.BoardRankDaily
	for key, a := range m {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 || a.n == 0 {
			continue
		}
		code, ok := codeByName[parts[1]]
		if !ok {
			continue
		}
		recs = append(recs, model.BoardRankDaily{
			TradeDate: parts[0],
			BoardCode: code,
			BoardName: parts[1],
			Category:  "industry",
			Level:     1,
			PctChg:    round2(a.pct / float64(a.n)),
			LimitUp:   a.up,
			LimitDown: a.down,
		})
	}
	if len(recs) > 0 {
		if err := upsertBoardRank(recs); err != nil {
			log.Printf("[BoardRank] 一级行业落库失败: %v", err)
		}
	}
}

func shiftDate(date string, days int) string {
	t, err := time.Parse("20060102", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("20060102")
}
