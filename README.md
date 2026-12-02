<p align="center">
  <img src="frontend/public/logo.svg" width="80" height="80" alt="QuantMind Logo" />
</p>

<h1 align="center">QuantMind</h1>

<p align="center">
  <strong>A股 AI 量化交易平台</strong><br/>
  <sub>基于 Hermes Agent 架构 · 全市场实时快照 · 9 套量化策略 · 全栈一键部署</sub>
</p>

<p align="center">
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go"></a>
  <a href="https://react.dev"><img src="https://img.shields.io/badge/React-18-61DAFB?style=for-the-badge&logo=react&logoColor=black" alt="React"></a>
  <a href="https://www.mysql.com"><img src="https://img.shields.io/badge/MySQL-8.0-4479A1?style=for-the-badge&logo=mysql&logoColor=white" alt="MySQL"></a>
  <a href="https://www.rabbitmq.com"><img src="https://img.shields.io/badge/RabbitMQ-3.13-FF6600?style=for-the-badge&logo=rabbitmq&logoColor=white" alt="RabbitMQ"></a>
  <a href="https://www.docker.com"><img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker"></a>
</p>

<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="#功能架构">功能架构</a> ·
  <a href="#页面预览">页面预览</a> ·
  <a href="#api-接口文档">API 文档</a> ·
  <a href="#部署运维">部署运维</a> ·
  <a href="LICENSE">MIT License</a>
</p>

---

## 项目简介

**QuantMind** 是一套面向中国 A 股市场的全栈 AI 量化交易平台，专为个人量化交易者和小团队设计。平台集成了 **6 大行情数据源**、**全市场盘中实时快照引擎**、**9 套量化策略**、**4 个 AI 智能体**，以及 **20+ 现代化前端页面** —— 全部通过一条 `docker-compose up` 命令即可完成部署。

### 核心亮点

| 特性 | 说明 |
|------|------|
| **多源行情引擎** | Tushare / 东方财富 / 新浪 / 腾讯 / AkShare / BaoStock，自动回退保障数据可用性 |
| **盘中实时快照** | 腾讯 `qt.gtimg.cn` 主源 + 新浪批量备源，5500+ 只全市场 5 秒内取完，涨跌家数 / 分布 / 涨停 / 炸板实时计算 |
| **统一实时口径** | 看板大屏、实时行情、买卖决策共用实时源，接口返回 `data_mode` / `as_of`，页面显示「实时 + 行情时间」角标 |
| **AI 智能体** | 4 个基于 Hermes Agent 协议的专业智能体，支持 16 项技能和工具调用 |
| **量化策略** | 9 套循证策略，含完整评分体系和阈值规则，附数据来源文档 |
| **隔夜套利** | 8 步自动化筛选流程，72% 目标胜率，每日实时数据驱动 |
| **全屏看板** | 12 组件数据大屏，支持 7 日历史导航；盘中显示实时涨跌家数 / 成交额 / 涨停 / 炸板，盘后自动回落到日终口径 |
| **零代码配置** | 所有参数（策略阈值、AI 模型、Tushare Token）均通过 UI 配置 |
| **一键部署** | Docker Compose 编排 5 个服务，单命令生产级部署 |

### 设计原则

```
1. UI 驱动配置 —— 无需手动修改后端代码
2. 数据真实性 —— 每一个指标、标签、阈值均来源于外部真实数据
3. 循证策略 —— 策略阈值基于已论证的技术分析标准
4. AI 可溯源 —— 智能体回答必须引用具体数据来源和分析体系
5. 多源冗余 —— Tushare → 东方财富 → 缓存 → 历史，确保任何情况下不返回空数据
```

---

## 功能架构

### 功能架构总览

> 六大功能模块覆盖行情数据、AI 智能体、量化策略、交易工具和平台管理全链路。

<p align="center">
  <img src="docs/architecture-diagram.png" width="100%" alt="QuantMind 功能架构图" />
</p>

### 技术架构流程图

> 请求从浏览器出发，经 Nginx 网关 → Go 服务层 → 数据持久化 → 外部数据源，五层清晰架构。

<p align="center">
  <img src="docs/tech-flow-diagram.png" width="100%" alt="QuantMind 技术架构流程图" />
</p>

### 数据流向优先级

```
盘中（09:30–15:00）—— 实时口径 data_mode=realtime
┌─────────────────────────────────────────────────────────────────────────┐
│  腾讯 qt.gtimg.cn（指数 / 个股实时报价，主源）                            │
│      ↓ 失败回退                                                         │
│  新浪 hq.sinajs.cn（全市场批量快照，700 只/批）                           │
│      ↓ 失败回退                                                         │
│  20 秒内存快照缓存（后台预热线程，过期不阻塞请求）                          │
└─────────────────────────────────────────────────────────────────────────┘

日终 / 历史日期 —— 日终口径 data_mode=eod
┌─────────────────────────────────────────────────────────────────────────┐
│  Tushare daily (全量快照)                                                │
│      ↓ 失败回退                                                         │
│  东方财富 push2 API（本机不可达时自动跳过）                                │
│      ↓ 失败回退                                                         │
│  数据库缓存 (历史持久化)                                                  │
│      ↓ 失败回退                                                         │
│  BaoStock / AkShare (补充数据)                                          │
│      ↓ 最终兜底                                                         │
│  默认值 (确保不返回零值)                                                  │
└─────────────────────────────────────────────────────────────────────────┘
```

> **口径判定**：接口按交易日自动选择链路 —— 当天且处于交易时段走实时链路，历史日期或当日盘后无实时数据时走 Tushare 日终链路。返回值始终带 `data_mode`（`realtime` / `eod`）与 `as_of`（行情时间 HH:MM:SS），前端据此渲染「实时 / 收盘」角标，避免把浏览器本地时间当成行情时间。

---

## 功能模块详解

### 1. 行情看板大屏

全屏数据看板，支持 **7 日历史** 记录和逐日导航；当天盘中优先展示实时数据（`data_mode=realtime`），历史日期自动回落到日终口径（`data_mode=eod`）：

| 组件 | 说明 | 数据源 |
|------|------|--------|
| 板块热力图 | 板块涨跌幅色块，颜色越深涨跌越大 | 东方财富 / Tushare |
| 涨停板 | 封板强度分级（S/A/B/C）、涨停原因标注 | 实时快照 / 东方财富 ZTPool |
| 连板天梯 | 多日连续涨停可视化梯度 | 涨停复盘（10 分钟缓存） |
| 炸板监控 | 封板失败个股追踪 | 实时快照 / 东方财富 ZBPool |
| 龙虎榜 | 机构/游资买卖净额数据 | 东方财富 datacenter |
| 情绪温度计 | 0–100 市场情绪实时评分 | 多维计算 |
| 资金流向 | 板块净流入柱状图 | Tushare moneyflow |
| 成交额趋势 | 近 5 日全市场成交额走势 | Tushare index_daily（10 分钟缓存） |
| 涨跌分布 | 9 档涨跌分布图（已并入「大盘速览」，不再单独成卡） | 腾讯 / 新浪实时快照 |
| 大盘指数 | 上证/深证/创业板实时行情 | 腾讯 `qt.gtimg.cn` |
| 成交分析 | 每小时累计成交额（今日 / 前日 / 趋势 × 截止 10:30 / 11:30 / 14:00 / 15:00）+ 分时量能图 + AI 量价关系解读 | 腾讯 5 日分时 + Tushare `daily` + DeepSeek |

> 日期展示统一为 `YYYY-MM-DD`（如 2026-12-02）：顶部「交易日」、大盘速览 / 成交分析 / 情绪温度计 / 连板天梯 / 涨跌停个股 / 资金流向 / 板块排行 / 热力板块 / 热力概念等卡片标题后的日期均使用同一格式。

**实时快照引擎**（`backend/internal/handler/realtime_market.go`）：

- 数据源：腾讯 `qt.gtimg.cn` 主源 → 新浪 `hq.sinajs.cn` 批量备源，700 只/批 × 3 并发
- 覆盖 5500+ 只个股与三大指数，全市场快照实测 0.5–5 秒
- 缓存：行情快照 20 秒 TTL + 后台预热线程，股票池 1 小时 TTL，过期不阻塞请求
- 涨跌停阈值按板块区分：北交所 30%、科创板 / 创业板 20%、主板 ST 5%、主板 10%，新股首日剔除
- 输出：涨跌家数、9 档涨跌分布、全市场成交额（万亿）、涨停 / 跌停 / 炸板数量与个股列表（含行业、状态）
- 性能：概览接口首次约 0.9s、30 秒缓存命中约 0.06s（优化前 5.5s）；连板天梯 / 概念热度 / 前日成交额三个日终抓取改为并行 + 10 分钟缓存
- 前端角标：`[实时] 数据来源：腾讯 / 新浪实时 · 行情时间 HH:MM:SS`；历史日期显示灰色 `[收盘]` + Tushare 文案
- 已知限制：实时源没有换手率与流通股本，表格「换手%」列暂显示 `---`
- 历史日期 / 周末：请求日自动回退到最近交易日（如 2026-11-29 → 11-27），日终口径按该交易日取；三大指数用腾讯 5 日分时收盘价计算涨跌幅；历史结果缓存 5 分钟；情绪快照只在真实交易日且有 Tushare 日终数据时落库

#### 大盘速览（新版布局）

整块从上到下共 4 层，替代原先「左侧指数 + 右侧六宫格」的两栏结构：

1. **三大指数**：上证指数 / 深证成指 / 创业板指卡片（桌面三列，手机纵向堆叠）
2. **涨跌分布**：9 档横向条形图（涨停 → 涨停~5% → 5%~1% → 1%~0% → 平盘 → 0%~-1% → -1%~-5% → -5%~跌停 → 跌停），红涨绿跌、平盘灰，右侧标注家数
3. **涨 / 跌**：上涨家数（红）与下跌家数（绿）占比进度条
4. **情绪指标**：涨停 / 跌停 / 炸板率 / 最高板 / 封板比 / 情绪分 六宫格（桌面一行六列，手机三列两行）

> 原「涨跌分布」独立卡片已移除，其遗留的「涨停 | 跌停 | 炸板率」小计不再展示（这三项统一由第 4 层指标卡承载）；下方一行改为「情绪温度计」+「连板天梯」各占一半宽度。

#### 成交分析（大盘速览下方）

东方财富式布局，从上到下：

1. **头部指标卡**：沪深京三市总成交额 / 较前一日增减（缩量绿、放量红，含变动百分比）
2. **分时量能图**：9:30–15:00 双折线（今日蓝色带渐变面积、前日橙黄），按腾讯 5 日分时逐分钟累计成交额绘制；盘中未走到的分钟留空（更新多少补多少）；横轴 09:30 / 10:30 / 11:30·13:00（午休合并）/ 14:00 / 15:00
3. **增减柱**：每分钟「今日 − 前日」累计成交额差，缩量绿 / 放量红，与折线共用横轴
4. **每小时统计表**：今日 / 前日 / 趋势（今日 − 前日）× 截止 10:30 / 11:30 / 14:00 / 15:00
5. **【量价关系解读】**：AI 生成（见下）

数据口径：

- 沪市 `sh000001`、深市 `sz399001`、创业板 `sz399006` 的分时累计成交额
- 京市：腾讯分时无成交额字段，按当日 Tushare `daily` 的 `.BJ` 个股 amount 占比对沪深累计额等比折算；15:00 一列用 Tushare 全市场精确值
- 盘中当日日终数据未出时，京市占比用前一交易日代理

AI 量价解读（`backend/internal/handler/amount_analysis.go`）：

- 模型：复用系统 `ai_decision_*` 配置（默认 DeepSeek `deepseek-chat`），OpenAI 兼容接口
- 输入：今日 / 前一日三市成交额及变动、四个时点分时累计、三大指数涨跌幅、涨跌家数（当天实时快照）、前两日量能环比
- 模板：量增价涨 / 量增价跌 / 量缩价涨 / 量缩价跌四类组合；可用放量、缩量、地量、天量、量价齐升、量价背离、缩量回调、放量突破、无量反弹、高位放量滞涨、低位放量止跌等术语（要求按实际匹配，不堆砌）
- 输出：120–220 字纯文本一段，客观中立，不给买卖建议、不预测点位
- 缓存与兜底：AI 文本缓存 8 分钟、接口整体 60 秒；AI 超时或失败自动回退模板文案，页面不空

#### 板块排行（资金流向下方）

全宽卡片，结构对齐东方财富「板块排行」：

- **一级 Tab**：全部 / 行业 / 概念（切换板块池，共 496 个：31 个申万一级 + 90 个同花顺行业二级 + 375 个概念）
- **层级折叠**：二级行业挂在一级行业下，列表默认只排一级行业（「全部」「行业」Tab 的「全部 / 一级行业」筛选）；点击板块名称（或左侧箭头）展开该一级行业下辖的二级行业，子项缩进显示、按同一规则排序；选「二级行业」时仍为平铺列表
- **规则**：涨幅 / 主力净流入 / 涨跌停数（点击选中项切换升/降序）
- **时间**：当日 / 3日 / 5日 / 20日（涨幅规则下比较的区间，均以日涨跌幅链式连乘计算）
- **所属行业**：全部 / 一级行业 / 二级行业（对行业板块生效；一级行业 = 下辖二级行业等权汇总）
- **表格列**：板块（含代码，一级行业带「一级」标签）/ 当日 / 3日 / 5日 / 20日 / 主力净流入 / 涨停/跌停；表头可点击排序；只展示前 20 名

数据口径与性能：

- 板块列表、实时涨跌幅、主力净流入：同花顺（`akshare_service` 的 `/board_lists`、`/board_fund_flow`，60 秒缓存）
- 3/5/20 日涨幅：同花顺板块指数历史（`/board_index_hist`），收盘后落库，历史日期直接读 MySQL（`board_rank_dailies`）
- 涨停/跌停家数：行业板块用东财涨停池/跌停池按「所属行业」归集（自动去掉 Ⅱ/Ⅲ 后缀并模糊对齐）；概念板块用涨停/跌停个股反查同花顺 F10 概念题材（`/stock_concepts`）后统计，盘中每 5 分钟刷新
- 当日盘中走实时数据（`data_mode=realtime`，卡片右上角显示「实时 · 行情时间」）；历史日期读库（`data_mode=eod`，显示「收盘」）
- 收盘快照：交易日 15:05 后每 2 分钟检查一次，当日快照写入 `board_rank_dailies`；启动时自动补齐近 21 个交易日历史（板块指数历史换算日涨跌幅，概念历史涨停家数不回溯，显示 —）
- 已知限制：少数概念未进入同花顺当日资金流快照（约 25 个），这些板块当日涨幅与净流入显示 —；概念历史日期无涨停家数



### 2. 实时行情

个股盘中实时行情工作台，报价 / 分时 / 筹码 / 资金流四个标签：

| 模块 | 说明 | 数据源 / 兜底 |
|------|------|----------------|
| 实时报价 | 现价、涨跌幅、昨收、成交量额，返回 `quote_time` | 腾讯 `qt.gtimg.cn`（数据库仅作退路） |
| 分时趋势 | 当日分时线 + 均价线，约 183 个分钟点 | 东方财富 push2his → 腾讯 `web.ifzq.gtimg.cn` 分时兜底 |
| 筹码分布 | 横向筹码峰：价格分档 × 占比，红色获利 / 绿色套牢，附平均成本、获利比例、90% 成本区间与集中度 | 东方财富日 K → Tushare 近 120 日日线 |
| 资金流向 | 近 5 日主力 / 散户净流入 | 东方财富 fflow → Tushare `moneyflow` |

- 报价接口优先走腾讯实时，新增 `quote_time` 字段（不落库），页面右上显示红色「实时」角标
- 东方财富从本机时通时断，分时 / 筹码 / 资金流均具备自动兜底，不会因单一数据源失败而整块空白
- 筹码计算不再使用「模拟 K 线」：两个真实源都不可用时返回空数据集 + 提示，绝不生成假数据

### 3. 游资打板

专业游资跟踪分析页面，日历视图 + 排行 + 个股详情：

| 模块 | 说明 |
|------|------|
| 月历网格 | 交易日高亮，支持前后翻页追溯历史 |
| 游资排行 | 左侧 50% 展示游资实力排行及买卖详情 |
| 个股信息 | 右侧 50% 展示选中个股的详细信息面板 |
| 买卖比例条 | 可视化展示游资买入/卖出金额占比 |
| 默认选中 | 数据加载后自动选中排名第一的游资及其首只个股 |

### 4. 隔夜套利（AI 选股）

自动化 8 步筛选流程，支持实时数据驱动：

| 步骤 | 筛选条件 | 说明 |
|------|----------|------|
| 1 | 主板股票 | 仅保留 60xxxx / 00xxxx 代码 |
| 2 | 排除 ST | 移除 ST / *ST 股票 |
| 3 | 涨幅 3%–5% | 非涨停，但有明确上涨动能 |
| 4 | 量比 > 1 | 成交量大于近期平均 |
| 5 | 换手率 5%–10% | 活跃但不过度投机 |
| 6 | 总市值 50–200 亿 | 中盘弹性股 |
| 7 | 近 20 日有涨停 | 证明有资金关注 |
| 8 | 综合评分 | 加权打分排序 |

> 目标胜率 **72%**，每页展示 **5 只**，评分 ≥ 80 以红色高亮。

### 5. 买卖决策

多维度 AI 辅助买卖决策系统：

- 盘中实时取价：Method 0 直接走腾讯 `qt.gtimg.cn`（Tushare `daily` 只有日终数据，盘中会拿到昨收）
- 页面头部显示红色 `实时 HH:MM:SS` 角标，数据源标注「腾讯财经（实时）」
- K 线图（日 K / 周 K / 月 K）
- 筹码峰分布图（Canvas 绘制）
- 资金流向分析
- 股吧舆情监控
- AI 综合建议

### 6. 自选个股

个性化股票关注列表：

- 添加 / 删除自选股
- K 线 + 筹码峰 + 资金流 + 股吧讨论一体化面板
- 支持批量管理和确认删除

### 7. AI 智能体（Hermes Agent 协议）

| 智能体 | 标识 | 数据来源 | 能力 |
|--------|------|----------|------|
| 智能问股 | `smart_ask` | BaoStock / 东方财富 / 新浪 | 股票查询、技术指标、资金流向 |
| 智能诊股 | `smart_diagnose` | 多维数据 | 投资价值评估、买卖时机判断 |
| 主力分析 | `main_flow` | 妙想 API | 机构持仓、筹码分布 |
| 量化专家 | `quant_expert` | BaoStock / 东方财富 | 市场机会、风险预警、板块轮动 |

**Hermes Agent 核心协议：**

| 能力 | 说明 |
|------|------|
| 自我进化 | 每次交互后自动总结经验，持续优化 |
| 持久记忆 | 跨会话上下文保持，记住用户偏好 |
| 工具调用 | 通过 `<tool_call>` 标签调用外部工具 |
| 技能系统 | 每个智能体最多绑定 **16 个技能** |

**16 项预注册技能：** 行情数据查询、K 线分析、板块热力分析、涨停板分析、龙虎榜解读、情绪评分、资金流向追踪、个股诊断、策略信号生成、风险评估、机会扫描、趋势分析、概念追踪、集合竞价分析、组合优化、报告生成

### 8. 量化策略中心

九套策略，每套均有完整评分体系和循证阈值：

| # | 策略 | 评分体系 | 核心阈值 |
|---|------|----------|----------|
| 1 | **龙头打板** | 11 因子 / 满分 130 | ≥ 90 强买；封单强度 S 级 |
| 2 | **强势回封** | 11 因子 / 满分 180 | 龙虎榜净买 > 5000 万加分 |
| 3 | **趋势核心** | 趋势池 + 买点判定 | MA20/MA60 双升，持有 3 天+ |
| 4 | **事件爆发** | 7 步循环 + 4 级供应链 | 政策发布 → 验证 → 入场 |
| 5 | **概念龙头** | 5 阶段生命周期 | 发酵期买入 + 板块共振 |
| 6 | **竞价精选** | 黄金公式 | 开盘涨 3–5%、竞价量 8–12%、挂买比 > 60% |
| 7 | **抱团接力** | 5 步漏斗 + 8 因子 | 缩量至板日 50% → 反转 |
| 8 | **盘前筛选** | 9 策略复合 | 综合评分 > 80 进入候选池 |
| 9 | **微隔夜** | 2 级过滤 + 情绪门控 | 情绪 > 50 开仓 / < 30 平仓，目标胜率 72% |

### 9. 平台管理

| 功能 | 说明 |
|------|------|
| AI 模型管理 | 12 家供应商页面化配置（OpenAI / DeepSeek / 通义 / 智谱 / Kimi 等） |
| 用户管理 | 创建、编辑、删除用户，Admin / User 双角色 |
| 审计日志 | 全链路审计追踪：登录、智能体调用、数据访问、策略执行、管理操作 |
| 系统设置 | Tushare Token、通知配置、主题设置；数据源实时探活（腾讯 / 东方财富 / Tushare / 数据库，绿点可用 / 红点不可用 + 延迟 + 失败原因） |

---

## 页面预览

### 登录页

> 紫色品牌主题，支持密码显隐切换，底部展示数据源标识。

<p align="center">
  <img src="docs/screenshot-login.png" width="80%" alt="QuantMind 登录页" />
</p>

### 导航菜单

平台共包含 **20+ 页面**，按功能分组如下：

```
市场总览
├── 看板大屏        ← 12 组件全屏数据看板（盘中实时快照）
├── 实时行情        ← 报价 + 分时 + 筹码分布 + 资金流向
├── 股市播报        ← 盘中实时播报
├── 游资打板        ← 日历 + 排行 + 个股
├── 市场热榜        ← 热门排行追踪
└── 投资资讯        ← 财经资讯聚合

研判智策
├── 买卖决策        ← 实时报价 + K线 + 筹码 + 资金 + AI建议
├── 大师研判        ← 多视角综合研判
├── 隔夜套利        ← 8步AI筛选
└── 金策罗盘        ← 策略推演与进化

大雄推荐
├── 自选个股        ← 自选列表管理
└── 大雄精选        ← 自定义分类 · 多周期K线

系统管理
├── 今日推荐        ← 精选个股推送 (管理员)
├── 用户管理        ← RBAC 权限管理 (管理员)
├── 审计日志        ← 全链路操作追踪 (管理员)
└── 系统设置        ← 数据源探活 + Token + 通知配置 (管理员)
```

---

## 技术栈

### 后端

| 技术 | 版本 | 用途 |
|------|------|------|
| **Go** | 1.22 | 服务端语言 |
| **Gin** | 1.10 | 高性能 HTTP 框架 |
| **GORM** | 1.25 | ORM（MySQL + SQLite 双驱动） |
| **MySQL** | 8.0 | 生产环境主存储（17 张表） |
| **SQLite** | - | 开发环境零配置启动 |
| **RabbitMQ** | 3.13 | 消息队列（4 队列异步调度） |
| **golang-jwt** | 5.x | JWT 身份认证 |
| **bcrypt** | - | 密码安全加密 |
| **Logrus** | 1.9 | 结构化日志 |

### 前端

| 技术 | 版本 | 用途 |
|------|------|------|
| **React** | 18.3 | UI 框架 |
| **Vite** | 5.4 | 极速构建工具（HMR） |
| **Tailwind CSS** | 3.4 | 原子化 CSS |
| **Zustand** | 4.5 | 轻量状态管理 |
| **Recharts** | 2.12 | 图表（面积图、柱状图、饼图、折线图） |
| **React Router** | 6.26 | SPA 客户端路由 |
| **Axios** | 1.7 | HTTP 客户端（Bearer Token） |
| **Lucide React** | 0.436 | 图标库 |
| **react-hot-toast** | 2.4 | 通知提示 |
| **react-markdown** | - | AI 对话 Markdown 渲染 |

### 基础设施

| 技术 | 用途 |
|------|------|
| **Docker** | 多阶段构建容器化 |
| **Docker Compose** | 5 服务编排（MySQL / RabbitMQ / Backend / AkShare / Frontend） |
| **Nginx** | 反向代理 + SPA 路由回退 |
| **Caddy** | 生产环境 HTTPS 入口（自动证书 + 反向代理） |
| **AkShare Service** | Python 微服务（涨停复盘数据） |

---

## 快速开始

### 前置要求

- **Docker + Docker Compose v2**（推荐），或
- **Go 1.22+** 和 **Node.js 18+**（开发模式）

### 方式一：Docker Compose 一键部署（推荐）

```bash
# 1. 克隆仓库
git clone https://github.com/charseki/QuantMind.git
cd QuantMind/

# 2. 复制并编辑环境变量
cp .env.example .env
# 编辑 .env —— 至少设置 AI_API_KEY 和 TUSHARE_TOKEN

# 3. 启动所有服务（5 个容器）
docker-compose up -d

# 4. 查看服务状态
docker-compose ps

# 5. 浏览器访问
open http://localhost
```

> **国内加速**：后端 Dockerfile 已内置 `GOPROXY=https://goproxy.cn,direct`，前端使用 npm 镜像。

### 方式二：开发模式（无需 Docker）

```bash
# 终端 1 —— 后端（使用 SQLite，零配置启动）
cd backend
export DB_DRIVER=sqlite
go run ./cmd/server
# API 运行于 http://localhost:8080

# 终端 2 —— 前端（Vite 开发服务器，支持 HMR）
cd frontend
npm install
npm run dev
# UI 运行于 http://localhost:3000（自动代理 /api → :8080）
```

### 默认登录凭据

| 字段 | 值 |
|------|-----|
| 用户名 | `admin` |
| 密码 | 由 `.env` 中 `ADMIN_PASSWORD` 设置（不要写进仓库） |
| 角色 | 管理员（完整权限） |

> **安全提示**：数据库密码、JWT 密钥、管理员密码、Tushare Token、AI Key 均通过 `.env` 注入（`.env` 已在 `.gitignore` 中，不会进仓库）。`ADMIN_PASSWORD` 只在用户表为空时用于播种，改环境变量不会更新已有密码；生产环境请在首启前修改，或登录后在「用户管理」中重置。早期版本的种子数据还会额外创建 7 个内置演示账号（统一弱口令），线上实例已全部删除；从零启动新库后请立即检查并清理非 `admin` 账号。

### 服务端口一览

| 服务 | 端口 | 协议 | 说明 |
|------|------|------|------|
| Frontend | **80** | HTTP | Web 界面（Nginx 托管）；compose 映射 `127.0.0.1:8888 → 80` |
| Backend | **8080** | HTTP | RESTful API（Gin），绑定 `127.0.0.1` |
| AkShare | **9090** | HTTP | Python 微服务，宿主映射 `127.0.0.1:9091 → 9090` |
| MySQL | **3306** | TCP | 关系型数据库，绑定 `127.0.0.1` |
| RabbitMQ | **5672** | AMQP | 消息队列，绑定 `127.0.0.1` |
| RabbitMQ UI | **15672** | HTTP | 管理控制台（guest/guest），绑定 `127.0.0.1` |

> **生产部署**：所有宿主端口均只绑环回地址，唯一对外入口是 Caddy 的 443（如 `https://quant.charseki.cloud`）。RabbitMQ 管理台需通过 SSH 隧道访问：`ssh -L 15672:127.0.0.1:15672 ubuntu@<server>`。

---

## 项目结构

```
astock/
├── backend/                              # Go 后端服务
│   ├── cmd/server/main.go               # 入口 · 路由注册 · 定时任务
│   ├── internal/
│   │   ├── config/config.go             # 环境变量配置加载
│   │   ├── handler/
│   │   │   ├── handlers.go              # 30+ API 处理器
│   │   │   ├── dashboard_overview.go    # 看板大屏多源聚合（并行 EOD 抓取 + 缓存）
│   │   │   ├── amount_analysis.go       # 成交分析（分时累计 + 增减柱 + AI 量价解读）
│   │   │   ├── board_rank.go            # 板块排行（一级/二级折叠 + 3/5/20日 + 收盘快照）
│   │   │   ├── realtime_market.go       # 全市场实时快照 + 数据源探活 + 腾讯分时兜底
│   │   │   ├── aistockpick.go           # 隔夜套利 8 步筛选
│   │   │   ├── stock_decision.go        # 买卖决策（腾讯实时取价）
│   │   │   ├── eastmoney.go             # 东方财富 API + 腾讯 / Tushare 兜底
│   │   │   ├── tushare.go               # Tushare 基础接口
│   │   │   ├── tushare_dashboard.go     # Tushare 看板数据
│   │   │   ├── tushare_hotmoney.go      # 游资打板数据
│   │   │   ├── tushare_broadcast.go     # 播报数据
│   │   │   └── marketfetch.go           # 行情抓取 + 数据播种
│   │   ├── agent/                       # Hermes Agent 核心
│   │   ├── service/                     # 业务逻辑层
│   │   ├── strategy/                    # 策略引擎
│   │   ├── market/                      # 行情数据抽象
│   │   ├── middleware/auth.go           # JWT / RBAC / 审计中间件
│   │   ├── model/models.go             # GORM 模型（17 张表）
│   │   ├── mq/rabbitmq.go              # RabbitMQ 客户端（4 队列）
│   │   └── repository/db.go            # 数据库初始化 + 种子数据
│   ├── pkg/
│   │   ├── logger/logger.go            # Logrus 结构化日志
│   │   └── response/response.go        # 统一 API 响应封装
│   ├── akshare_service/                 # AkShare Python 微服务
│   │   ├── main.py                     # Flask / FastAPI 服务
│   │   ├── requirements.txt            # Python 依赖
│   │   └── Dockerfile                  # Python 容器构建
│   ├── Dockerfile                       # Go 多阶段构建（含 GOPROXY）
│   ├── go.mod / go.sum                  # Go 依赖管理
│   └── quantmind.db                     # SQLite 开发数据库
│
├── frontend/                             # React 前端应用
│   ├── public/
│   │   ├── logo.svg                     # 品牌 Logo
│   │   └── favicon.svg                  # 浏览器图标
│   ├── src/
│   │   ├── components/
│   │   │   ├── MainLayout.jsx           # 应用外壳（侧边栏 + 内容区）
│   │   │   ├── Sidebar.jsx              # 导航侧边栏（分组折叠）
│   │   │   ├── ErrorBoundary.jsx        # 全局错误边界
│   │   │   └── TodayPicksPopup.jsx      # 今日推荐弹窗
│   │   ├── pages/                       # 20+ 页面组件
│   │   │   ├── LoginPage.jsx            # 登录页
│   │   │   ├── DashboardPage.jsx        # 看板大屏（80KB · 12 组件）
│   │   │   ├── HotMoneyBoardPage.jsx    # 游资打板
│   │   │   ├── StockDecisionPage.jsx    # 买卖决策
│   │   │   ├── WatchlistPage.jsx        # 自选个股
│   │   │   ├── AIStockPickPage.jsx      # 隔夜套利
│   │   │   ├── BroadcastPage.jsx        # 股市播报
│   │   │   ├── RealtimePage.jsx         # 实时行情
│   │   │   ├── HotListPage.jsx          # 市场热榜
│   │   │   ├── InvestmentNewsPage.jsx   # 投资资讯
│   │   │   ├── MasterJudgePage.jsx      # 大师研判
│   │   │   ├── JinCeCompassPage.jsx     # 金策罗盘
│   │   │   ├── XiaofanSelectPage.jsx    # 大雄精选
│   │   │   ├── ChatPage.jsx             # AI 对话（Markdown）
│   │   │   ├── StrategiesPage.jsx       # 策略中心
│   │   │   ├── SignalsPage.jsx          # 策略信号
│   │   │   ├── StockPickPage.jsx        # 今日推荐
│   │   │   ├── AgentsPage.jsx           # 智能体管理
│   │   │   ├── AIModelsPage.jsx         # AI 模型管理
│   │   │   ├── SettingsPage.jsx         # 系统设置
│   │   │   ├── UsersPage.jsx            # 用户管理
│   │   │   └── AuditLogPage.jsx         # 审计日志
│   │   ├── services/api.js              # Axios API 客户端
│   │   ├── store/useStore.js            # Zustand 全局状态
│   │   └── styles/index.css             # 全局样式 + CSS 变量
│   ├── Dockerfile                       # 多阶段构建（Node → Nginx）
│   ├── nginx.conf                       # 反向代理 + SPA 回退
│   ├── vite.config.js                   # 开发代理配置
│   ├── tailwind.config.js               # 品牌色板定义
│   └── package.json                     # 前端依赖
│
├── docs/                                 # 文档与架构图
│   ├── architecture-diagram.html        # 功能架构图（可渲染）
│   ├── architecture-diagram.png         # 功能架构图（PNG）
│   ├── tech-flow-diagram.html           # 技术架构流程图（可渲染）
│   ├── tech-flow-diagram.png            # 技术架构流程图（PNG）
│   └── screenshot-login.png             # 登录页截图
│
├── docker-compose.yml                    # 5 服务编排定义
├── .env.example                          # 环境变量模板
├── LICENSE                               # MIT 许可证
└── README.md                             # 本文档
```

---

## 行情数据源

QuantMind 集成 6 大渠道 A 股行情数据，多源冗余保障数据可用性。盘中实时链路以腾讯为主源、新浪为批量备源，日终数据仍以 Tushare 为主：

### Tushare Pro（主数据源 · 日终）

| 接口 | 数据内容 | 频率 | 状态 |
|------|----------|------|------|
| `daily` | 5,460 只股票日行情 | 每日 | 可用 |
| `daily_basic` | 总市值 / 流通市值 / 换手率 | 每日 | 可用 |
| `index_daily` | 沪深成交额（千元单位） | 每日 | 可用 |
| `stk_limit` | 7,574 只股票涨跌停价 | 每日 | 可用 |
| `moneyflow` | 5,151 只股票资金流向 | 每日 | 可用 |
| `moneyflow_ind_ths` | 90 个行业板块热力 | 每日 | 可用 |
| `moneyflow_hsgt` | 沪深港通资金（万元） | 每日 | 可用 |
| `concept` | 879 个概念板块 | 按需 | 可用 |
| `trade_cal` | 交易日历 | 按需 | 可用 |

### 东方财富（实时回退源，本机网络受限）

> **运维须知（2026-12-01 实测）**：`push2.eastmoney.com` / `push2his.eastmoney.com` 从本部署所在主机时通时断（curl 空响应、容器内 EOF），代码已对分时、筹码、资金流全部加了兜底；东财不可用时不影响页面出数，但延迟会略增。

| 数据 | 接口 |
|------|------|
| 板块热力 | `push2.eastmoney.com` |
| 涨停池 | `push2ex.eastmoney.com/getTopicZTPool` |
| 跌停池 | `push2ex.eastmoney.com/getTopicDTPool` |
| 炸板池 | `push2ex.eastmoney.com/getTopicZBPool` |
| 龙虎榜 | `datacenter-web.eastmoney.com` |
| 全市场成交 | `push2.eastmoney.com (f6)` |
| 分时图 | `push2his.eastmoney.com/api/qt/stock/trends2` |
| 筹码 / 资金流 | `push2his` 日 K、`push2` fflow |

### 腾讯财经（盘中实时主源 / 全链路兜底）

| 数据 | 接口 | 用途 |
|------|------|------|
| 指数 / 个股报价 | `qt.gtimg.cn/q=sh000001,sz399001,...` | 看板指数、全市场快照主源、买卖决策取价、实时行情报价 |
| 当日分时 | `web.ifzq.gtimg.cn/appstock/app/minute/query` | 东财分时失败时兜底（约 183 个分钟点） |
| 5 日分时（逐分钟累计成交额） | `web.ifzq.gtimg.cn/appstock/app/day/query` | 「成交分析」分时折线与每分钟增减柱、各时点累计成交额 |
| 历史 K 线 | `web.ifzq.gtimg.cn/appstock/app/fqkline/get` | 分时 / K 线补充源 |

> 腾讯与新浪返回 GBK 编码，名称统一取数据库 `ts_stock_basics.name`，避免乱码。

### 其他数据源

| 来源 | 地址 | 数据 |
|------|------|------|
| 新浪财经 | `hq.sinajs.cn` | 全市场批量快照（腾讯失败时兜底，700 只/批）、历史 K 线 |
| AkShare | Python 微服务 | 涨停复盘、筛选数据 |
| BaoStock | `baostock.com` | 历史回测数据 |

### 数据源健康探活

系统设置「数据源」标签调用 `GET /api/data-source-status`（管理员）逐个探活，返回 `ok / latency_ms / detail`：

| 数据源 | 探活方式 | 标称 |
|--------|----------|------|
| 腾讯财经 | `qt.gtimg.cn` 取三大指数 | 实时数据 |
| 东方财富 | `push2` 指数接口 | 实时数据 |
| Tushare Pro | 只校验 Token（真实调用耗配额且为日终数据） | 主数据源 |
| 数据库缓存 | `SELECT 1` | 持久化 |

### 单位换算参考

> **v2.1 重要修复** —— Tushare 成交额单位为千元：

| 原始 | 目标 | 公式 |
|------|------|------|
| 千元 | 万亿 | ÷ 1e9 |
| 千元 | 亿 | ÷ 1e5 |
| 元 | 亿 | ÷ 1e8 |
| 万亿 | 亿 | × 10000 |

---

## API 接口文档

### 认证

所有需认证接口需携带 `Authorization: Bearer <token>` 请求头。

#### 公开接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/api/login` | 用户登录，返回 JWT Token |

#### 用户与看板

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/profile` | 当前用户信息 |
| `GET` | `/api/dashboard` | 看板全量数据（`?date=YYYYMMDD`） |
| `GET` | `/api/market/dashboard-overview` | 看板概览（`?trade_date=YYYYMMDD`，返回 `data_mode` / `as_of`） |
| `GET` | `/api/market/amount-analysis` | 成交分析（分时序列 + 每小时累计 + 趋势 + AI 量价解读，`?trade_date=YYYYMMDD`） |
| `GET` | `/api/market/board-rank` | 板块排行（`?tab=all\|industry\|concept&rule=pct\|net\|limit&period=1\|3\|5\|20&level=all\|l1\|l2&date=YYYYMMDD&dir=desc&limit=20`） |

#### 行情数据

| 方法 | 路径 | 参数 | 说明 |
|------|------|------|------|
| `GET` | `/api/market/sentiment` | `?days=7` | 市场情绪 |
| `GET` | `/api/market/sector-heat` | - | 板块热力图 |
| `GET` | `/api/market/limit-up` | `?type=zt` | 涨停板 |
| `GET` | `/api/market/dragon-tiger` | - | 龙虎榜 |
| `GET` | `/api/market/board-ladder` | - | 连板天梯 |
| `GET` | `/api/market/quote` | `?code=600519&source=tencent` | 实时报价（腾讯优先，返回 `quote_time`） |
| `GET` | `/api/market/trend` | `?code=600519` | 当日分时（东财 → 腾讯 `ifzq` 兜底） |
| `GET` | `/api/market/trend5day` | `?code=600519` | 5 日分时 |
| `GET` | `/api/market/chip` | `?code=600519` | 筹码分布（东财日 K → Tushare 120 日日线） |
| `GET` | `/api/market/fund-flow` | `?code=600519` | 个股资金流（东财 fflow → Tushare `moneyflow`） |
| `GET` | `/api/market/kline` | `?code=600519&period=daily` | K 线数据 |
| `GET` | `/api/market/kline-realtime` | `?code=600519` | 实时 K 线 |
| `GET` | `/api/market/sectors` | - | 板块列表 |
| `GET` | `/api/market/broadcast` | - | 股市播报 |
| `GET` | `/api/market/hotmoney-board` | - | 游资打板（滚动播报 + 游资列表） |
| `GET` | `/api/market/hot-list` | - | 市场热榜 |
| `POST` | `/api/market/fetch` | - | 触发行情数据拉取 |

#### AI 智能体

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/agents` | 列出所有智能体 |
| `POST` | `/api/agents` | 创建智能体 |
| `PUT` | `/api/agents/:id` | 更新智能体 |
| `DELETE` | `/api/agents/:id` | 删除智能体 |
| `GET` | `/api/skills` | 列出所有技能 |
| `POST` | `/api/agents/:id/skills` | 绑定技能 |
| `GET` | `/api/conversations` | 对话列表 |
| `POST` | `/api/conversations` | 创建对话 |
| `GET` | `/api/conversations/:id/messages` | 获取消息 |
| `POST` | `/api/conversations/:id/messages` | 发送消息 |
| `DELETE` | `/api/conversations/:id` | 删除对话 |

#### AI 供应商

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/ai-providers` | 列出 12 家供应商 |
| `POST` | `/api/ai-providers` | 添加供应商 |
| `PUT` | `/api/ai-providers/:id` | 更新配置 |
| `POST` | `/api/ai-providers/:id/test` | 测试连接 |

#### 策略

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/strategies` | 策略列表 |
| `GET` | `/api/strategy-signals` | 策略信号（`?strategy=&date=`） |

#### AI 选股

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/ai-stock-picks` | 筛选结果列表（分页） |
| `POST` | `/api/ai-stock-picks/run` | 触发 8 步筛选 |
| `GET` | `/api/ai-stock-picks/stats` | 统计概览 |

#### 管理

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/users` | 用户列表 |
| `POST` | `/api/users` | 创建用户 |
| `PUT` | `/api/users/:id` | 更新用户 |
| `DELETE` | `/api/users/:id` | 删除用户 |
| `GET` | `/api/audit-logs` | 审计日志（`?page=&module=&username=`） |
| `GET` | `/api/settings` | 系统设置 |
| `PUT` | `/api/settings` | 更新系统设置 |
| `GET` | `/api/data-source-status` | 数据源探活（腾讯 / 东财 / Tushare / 数据库） |

---

## 配置说明

所有配置通过环境变量完成，复制 `.env.example` 为 `.env` 后编辑：

### 核心配置

| 变量 | 默认值 | 必需 | 说明 |
|------|--------|------|------|
| `SERVER_PORT` | `8080` | - | 后端 HTTP 端口 |
| `GIN_MODE` | `debug` | - | Gin 模式（`debug` / `release`） |
| `DB_DRIVER` | `mysql` | - | 数据库驱动（`mysql` / `sqlite`） |
| `DB_HOST` | `mysql` | Docker | MySQL 主机名 |
| `DB_PORT` | `3306` | Docker | MySQL 端口 |
| `DB_USER` | `quantmind` | Docker | MySQL 用户名 |
| `DB_PASSWORD` | 无（必填） | Docker | MySQL 密码 |
| `DB_NAME` | `quantmind` | Docker | 数据库名 |
| `JWT_SECRET` | 无（必填） | **是** | JWT 签名密钥（请使用长随机串） |
| `ADMIN_USER` | `admin` | - | 初始管理员用户名 |
| `ADMIN_PASSWORD` | 无（必填） | - | 初始管理员密码（仅空库播种时生效） |

### 消息队列

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `RABBITMQ_HOST` | `rabbitmq` | RabbitMQ 主机名 |
| `RABBITMQ_PORT` | `5672` | RabbitMQ 端口 |
| `RABBITMQ_USER` | `guest` | RabbitMQ 用户名 |
| `RABBITMQ_PASSWORD` | `guest` | RabbitMQ 密码 |

### AI 配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `AI_PROVIDER` | `deepseek` | 默认 AI 供应商 |
| `AI_API_KEY` | _(空)_ | 默认供应商 API Key |
| `AI_BASE_URL` | `https://api.deepseek.com/v1` | API Base URL |
| `AI_MODEL` | `deepseek-chat` | 模型名称 |

### 数据源配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `TUSHARE_TOKEN` | _(空)_ | Tushare Pro Token |
| `AKSHARE_SERVICE_URL` | `http://akshare:9090` | AkShare 微服务地址 |

> AI 供应商和 Tushare Token 均可在登录后通过 Web UI 进行配置，无需重启服务。

---

## 部署运维

### 更新代码（保留数据库）

```bash
# 拉取最新代码
git pull origin main

# 仅重建应用容器（MySQL 数据保留在 volume 中）
docker-compose up -d --build backend frontend akshare

# 验证服务状态
docker-compose ps
```

> **关键点**：`mysql_data` 和 `rabbitmq_data` 使用 Docker Volume 持久化，重建容器不会丢失数据。

### 生产部署（HTTPS 反向代理）

宿主端口全部绑定环回，公网只开 443，由 Caddy 自动签发 / 续期 Let's Encrypt 证书并反代到前端容器：

```caddyfile
quant.charseki.cloud {
    encode zstd gzip
    header Strict-Transport-Security "max-age=31536000"
    header -Server
    reverse_proxy 127.0.0.1:8888 {
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Forwarded-Proto {scheme}
        header_up X-Forwarded-Host {host}
    }
}
```

- 上线流程：`caddy validate` → `systemctl reload caddy`（reload 不影响同机其它站点）
- 访问地址：`https://quant.charseki.cloud`
- 隐藏上游 `Server` 头，只暴露 `via: 1.1 Caddy`
- MySQL / RabbitMQ / 后端 / AkShare 均不可从公网直连

### 数据库迁移

QuantMind 使用 GORM AutoMigrate，启动时自动执行 Schema 迁移：

```bash
# 查看 MySQL 数据
docker exec -it astock-mysql-1 mysql -uquantmind -p'<DB_PASSWORD>' quantmind -e "SHOW TABLES;"

# 备份数据库
docker exec astock-mysql-1 mysqldump -uquantmind -p'<DB_PASSWORD>' quantmind > backup_$(date +%Y%m%d).sql

# 恢复数据库
docker exec -i astock-mysql-1 mysql -uquantmind -p'<DB_PASSWORD>' quantmind < backup_20260430.sql
```

### 日志查看

```bash
# 查看所有服务日志
docker-compose logs -f --tail=100

# 查看特定服务
docker-compose logs -f backend
docker-compose logs -f akshare

# RabbitMQ 管理台
open http://localhost:15672   # guest / guest
```

### 完全重建（清除所有数据）

```bash
# 停止并删除所有容器和 volume
docker-compose down -v

# 重新启动
docker-compose up -d
```

---

## 品牌规范

| 元素 | 值 | 用途 |
|------|-----|------|
| 品牌名 | `QuantMind` | 页面标题 / 侧边栏 / 登录页 wordmark / 页脚 |
| 推荐模块 | `大雄推荐` / `大雄精选` | 侧边栏分组与页面标题 |
| 主色 | `#513CC8` | 品牌紫色 |
| 浅紫背景 | `#F0EDFA` | 选中状态 / 标签 |
| 页面背景 | `#F8F9FC` | 全局底色 |
| 卡片色 | `#FFFFFF` | 内容容器 |
| 边框色 | `#E5E7EB` | 分隔线 |
| 涨（红） | `#EF4444` | 股票上涨 / 高评分 |
| 跌（绿） | `#22C55E` | 股票下跌 |
| Logo | `#513CC8` 圆角 + 白色 Q 闪电 | 品牌标识 |

---

## 版本记录

### v2.3（2026-12-02）

**大盘速览改版：**

- 重构为 4 层结构：三大指数卡片 → 涨跌分布 9 档条形图 → 涨 / 跌家数占比条 → 六个情绪指标（涨停 / 跌停 / 炸板率 / 最高板 / 封板比 / 情绪分）
- 原「涨跌分布」独立卡片移除，其「涨停 / 跌停 / 炸板率」旧小计一并去掉（统一由大盘速览第 4 层指标卡承载）
- 下方一行改为「情绪温度计」+「连板天梯」两张卡片各占一半宽度

**新增板块排行（资金流向卡片下方）：**

- 496 个板块：31 个申万一级行业 + 90 个同花顺行业二级 + 375 个同花顺概念；一级行业由下辖二级行业等权汇总
- Tab：全部 / 行业 / 概念；规则：涨幅 / 主力净流入 / 涨跌停数（点击切换升 / 降序）；时间：当日 / 3日 / 5日 / 20日；所属行业：全部 / 一级行业 / 二级行业；只展示前 20 名
- 层级折叠：二级行业挂在一级行业下，点击板块名称（或左侧箭头）展开 / 收起，子项缩进并按同一规则排序；「二级行业」筛选保持平铺
- 3/5/20 日涨幅由同花顺板块指数历史换算、按日涨跌幅链式连乘；当日走实时资金流（60 秒缓存），收盘后 15:05 起每 2 分钟落库当日快照；历史日期直接读 `board_rank_dailies`；启动时自动补齐近 21 个交易日
- 涨跌停家数：行业板块按东财涨停池 / 跌停池的「所属行业」归集（自动去掉 Ⅱ/Ⅲ 后缀并模糊对齐）；概念板块用涨停 / 跌停个股反查同花顺 F10 概念题材后统计，盘中每 5 分钟刷新
- 新增接口 `GET /api/market/board-rank`；akshare 微服务新增 `/board_lists`、`/board_fund_flow`、`/board_index_hist`、`/stock_concepts`
- 卡片显示「实时 · 行情时间」或「收盘」角标，历史日期走日终口径

**体验统一：**

- 看板大屏日期格式统一为 `YYYY-MM-DD`（顶部交易日与各卡片标题日期一致）
- 移除页面底部的数据口径说明文字，口径统一保留在文档中

### v2.2（2026-12-01）

**盘中实时化（看板 / 实时行情 / 买卖决策）：**

- 新增全市场实时快照引擎（`realtime_market.go`）：腾讯 `qt.gtimg.cn` 主源 + 新浪批量备源，实时计算涨跌家数、9 档涨跌分布、成交额、涨停 / 跌停 / 炸板
- 看板大屏支持当天实时口径（`data_mode=realtime` + `as_of`），历史日期自动回落到日终；新增「实时 / 收盘」角标
- 实时行情报价改为腾讯优先并返回 `quote_time`，页面显示红色「实时」角标
- 买卖决策改为 Method 0 腾讯实时取价，修复盘中显示昨收（如 002142 宁波银行）
- 分时图在东财失败时自动切腾讯 `ifzq` 分时；筹码分布改为东财日 K → Tushare 120 日日线，删除「模拟 K 线」；资金流向东财失败时用 Tushare `moneyflow` 兜底

**看板成交分析 & 成交额口径修复：**

- 新增大盘速览下方「成交分析」卡片：每小时累计成交额（今日 / 前日 / 趋势三行 × 截止 10:30 / 11:30 / 14:00 / 15:00，趋势 = 今日 − 前日）
- 成交分析改为东方财富式布局：顶部「总成交额 / 较前一日增减」大数字卡 → 9:30–15:00 分时图（今日蓝线带渐变面积、前日黄线，按腾讯 5 日分时逐分钟累积，未更新的时间点留空）→ 每分钟较前一日增减量能柱（缩量绿 / 放量红，与折线共用横轴，横轴 11:30/13:00 合并标注午休）→ 每小时统计表
- 【量价关系解读】改为 AI 生成（DeepSeek，输入当日/前一日三市成交额、分时累计、三大指数涨跌、涨跌家数、前两日量能环比；按量增价涨/量增价跌/量缩价涨/量缩价跌四类组合与常用术语解读；8 分钟缓存，AI 失败自动回退模板文案）；原【具体量价数据】段落按需求移除
- 大盘速览移除「成交 xx万亿 / 较前日缩量 xx亿」一行，左侧指数卡与涨跌进度条改为垂直居中
- 新接口 `GET /api/market/amount-analysis`：腾讯 5 日分时（沪市 `sh000001`、深市 `sz399001`、创业板 `sz399006`）取累计成交额，京市按 Tushare `daily` 的 `.BJ` 占比等比折算，15:00 一列用 Tushare 全市场精确值；60 秒缓存
- 修复「较前日」量能取错基准日：实时路径原先把上一交易日的「前一天」（大前日）当成前日，导致缩量 / 放量算错一天
- 修复前日成交额的指数口径偏差：改用 Tushare `daily` 全市场个股 amount 求和（指数口径只含成分股，约少 25%）；DB / 指数口径降级为兜底
- 收盘后行情时间角标固定为 15:00:00（新浪 / 腾讯分时时间会随刷新时刻继续后移，不再拿刷新时刻冒充行情时间）
- 「较前日」前端文案改为「缩量 4296亿」写法（原显示「缩量-4296亿」）

**性能：**

- 看板概览 5.5s → 首次约 0.9s / 缓存命中 0.06s
- 连板天梯 / 概念热度 / 前日成交额改为并行抓取 + 10 分钟缓存（修复缓存写入分支导致不生效）
- 实时快照 20 秒 TTL + 后台预热线程，过期不阻塞请求

**系统设置：**

- 新增 `GET /api/data-source-status` 数据源探活（腾讯 / 东方财富 / Tushare / 数据库），系统设置页展示可用性、延迟与失败原因
- 腾讯从「配置文案」升级为真实兜底源，覆盖全市场快照、指数、分时、个股报价

**品牌与安全：**

- 品牌统一为 QuantMind（页面标题、侧边栏、登录页、页脚、域名 `quant.charseki.cloud`）；推荐模块统一为「大雄推荐 / 大雄精选」
- 删除 7 个内置弱口令演示账号，仅保留 `admin`
- 所有宿主端口改为 `127.0.0.1` 绑定，Caddy 443 作为唯一公网入口并隐藏上游 `Server` 头

**修复：**

- 当日涨跌停个股表格字段错配（前端读 `close/pct_chg`，后端给 `price/change_pct`），补齐行业标签与状态
- 东财 `push2` 不可达导致指数为空

### v2.1（2026-05-03）

**README 专业化重写：**
- 新增功能架构图（6 模块 2×3 网格，类似 AIOPS 风格）
- 新增技术架构流程图（5 层分层架构）
- 新增页面预览截图（登录页）
- 完善 API 文档至 40+ 接口
- 新增部署运维章节（更新 / 备份 / 迁移 / 日志）

**隔夜套利优化：**
- 每页展示 5 只股票（原 20 只）
- 评分 ≥ 80 红色高亮（更直观）
- 完善分页翻页功能

**看板大屏修复：**
- 统一热力板块和热力概念卡片样式
- 卡片高度对齐，内容格式一致

**UI 主题统一：**
- 彻底替换所有 amber 色为 `#513CC8` 紫色系
- K 线图 MA5 保留金色 `#F59E0B`（金融图表标准配色）

### v2.0（2026-04-30）

- 新增游资打板完整页面（月历网格 + 排行 + 个股）
- 看板大屏现代化日历组件
- 情绪温度计 UI 优化
- 修复 Tushare 成交额单位换算错误
- 建立多源数据回退优先级

### v1.x

- 平台基础功能搭建
- 9 套量化策略 + 评分体系
- 4 个 Hermes Agent 智能体
- 实时行情 4 通道接入
- 审计日志全链路追踪

---

## 致谢

QuantMind 集成了以下优秀开源项目的思想和技术：

| 项目 | 说明 |
|------|------|
| [Qlib](https://github.com/microsoft/qlib) | 微软量化研究框架 |
| [VeighNa](https://github.com/vnpy/vnpy) | 国内最流行的开源量化平台 |
| [AKShare](https://github.com/akfamily/akshare) | A 股数据接口库 |
| [BaoStock](http://baostock.com) | 证券数据工具包 |
| [Tushare](https://tushare.pro) | 金融数据接口平台 |

---

## 许可证

[MIT License](LICENSE)

---

<p align="center">
  <img src="frontend/public/logo.svg" width="24" height="24" alt="Q" />
  <br/>
  <strong>QuantMind</strong> — 智能量化 · 数据驱动 · AI 赋能投资决策
  <br/>
  <sub>Built with Go + React + AI</sub>
</p>
