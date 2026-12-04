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

**QuantMind** 是一套面向中国 A 股市场的全栈 AI 量化交易平台，专为个人量化交易者和小团队设计。平台集成了 **6 大行情数据源（多源逐级兜底）**、**全市场盘中实时快照引擎**、**9 套量化策略**、**4 个 AI 智能体**、**12 大赛道资讯聚合**，以及 **20+ 现代化前端页面**；全平台股票输入支持「代码 / 名称」搜索与严格校验，账户侧做了登录失败防枚举 —— 全部通过一条 `docker-compose up` 命令即可完成部署。

### 核心亮点

| 特性 | 说明 |
|------|------|
| **多源行情引擎** | AkShare(同花顺) → 腾讯 → 新浪 → Tushare → 东财（仅历史兼容）→ 本地库，逐级回退，单源故障不影响出数 |
| **盘中实时快照** | 腾讯 `qt.gtimg.cn` 主源 + 新浪批量备源，5500+ 只全市场 5 秒内取完，涨跌家数 / 分布 / 涨停 / 炸板实时计算 |
| **收盘后读库** | 交易日 17:00:05 把 12 个看板接口的收盘结果写入 `dashboard_snapshots`，17:00 后直接读库并停止 20 秒全市场轮询；已主动回补 2026-11-26 ~ 12-04，更早日期在用户首次查询时落库、之后读库；周末 / 节假日读最近交易日快照 |
| **统一实时口径** | 看板大屏、实时行情、买卖决策共用实时源，接口返回 `data_mode` / `as_of`，页面显示「实时 + 行情时间」角标 |
| **AI 智能体** | 4 个基于 Hermes Agent 协议的专业智能体，支持 16 项技能和工具调用 |
| **量化策略** | 9 套循证策略，含完整评分体系和阈值规则，附数据来源文档 |
| **隔夜套利** | 8 步自动化筛选流程，72% 目标胜率，每日实时数据驱动 |
| **全屏看板** | 13 块数据组件的大屏，支持 7 日历史导航；盘中显示实时涨跌家数 / 成交额 / 涨停 / 炸板，盘后自动回落到日终口径 |
| **代码/名称输入** | 全平台 8 个股票输入入口统一支持「代码 / 名称」联想与严格校验（仅在市股票；未命中给提示；未选中不允许提交） |
| **大雄精选拖拽** | 分类标签与个股卡片支持桌面端拖拽排序（鼠标事件实现，按在文字 / 图表 / 按钮上都能拖，松手空白处自动吸附最近卡片），顺序全站生效、仅管理员可改 |
| **账户安全** | 登录失败统一返回「用户名或密码不正确」（HTTP 401 / code -1），四类失败分支耗时对齐，杜绝用户名枚举；启动先校验 token 再渲染主界面 |
| **12 赛道资讯** | AI / 半导体 / 机器人 / 汽车 / 能源 / 医药 / 航天 / 网络安全 / 科技 / 消费 / 宏观 / 科学，每赛道每天保底内容 |
| **前端缓存策略** | `index.html` 不缓存 + 带 hash 的 `assets` 长缓存，前端更新即时生效，避免"改了没变化" |
| **收盘看板邮件** | 交易日 15:05 自动截取「大盘速览 / 成交分析 / 热力板块+概念」三张快照，Markdown 排版内嵌发送到多个邮箱；异步任务 + 状态轮询，截图前校验 data-ready，缺图不发 |
| **零代码配置** | 所有参数（策略阈值、AI 模型、Tushare Token、收件邮箱、SMTP）均通过 UI 配置 |
| **一键部署** | Docker Compose 编排 6 个服务，单命令生产级部署 |

### 设计原则

```
1. UI 驱动配置 —— 无需手动修改后端代码
2. 数据真实性 —— 每一个指标、标签、阈值均来源于外部真实数据
3. 循证策略 —— 策略阈值基于已论证的技术分析标准
4. AI 可溯源 —— 智能体回答必须引用具体数据来源和分析体系
5. 多源冗余 —— AkShare(同花顺) → 腾讯 → 新浪 → Tushare / 本地库 → 东财(仅历史兼容)，任何单一数据源故障都不返回空数据
6. 键盘友好 —— PC 端所有弹窗、确认框、弹层、下拉日历均支持 ESC 关闭（栈式，后打开的先关）
7. 输入通用 —— 所有股票输入框统一支持「代码 / 名称」搜索（严格校验：仅在市股票，歧义必须从下拉选中）
   覆盖：实时行情、买卖决策、大师研判、金策罗盘、自选个股、大雄精选（添加个股）、今日推荐（发布表单）
   文案：「未找到匹配的股票」内联红字；未选中就点查询/提交 → 提示「请先输入股票代码或名称，并从下拉列表中选择」
```

---

## 功能架构

### 功能架构总览

> 六大功能模块覆盖行情数据、多源数据引擎、AI 智能体、量化策略、交易工具和平台管理全链路；平台管理内含邮箱推送（收盘看板截图邮件）。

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
│  Tushare（daily / index_daily / moneyflow，日终权威口径）                 │
│      ↓ 失败回退                                                         │
│  腾讯 fqkline / day-query（K 线、五日分时；盘中与盘后主力兜底）           │
│      ↓ 失败回退                                                         │
│  新浪 getKLineData / hq.sinajs.cn（K 线、批量快照）                      │
│      ↓ 失败回退                                                         │
│  同花顺 via AkShare 微服务（板块资金流 / 涨停·跌停·炸板池 / 连板天梯）     │
│      ↓ 失败回退                                                         │
│  本地数据库（k_line_data / stock_quotes / ts_limit_lists / 日终快照）     │
│      ↓ 最终兜底                                                         │
│  东方财富 push2（本机长期不可达，仅保留历史兼容分支）                      │
└─────────────────────────────────────────────────────────────────────────┘

当天 17:00 后 / 历史日期 —— 收盘快照，只读库
┌─────────────────────────────────────────────────────────────────────────┐
│  dashboard_snapshots（17:00:05 任务写当天；11-26~12-04 已主动回补）        │
│      ↓ 命中                                                             │
│  直接返回快照，不再请求新浪 / 腾讯 / Tushare                              │
│      ↓ 未命中（更早日期首次查询 / 翻页等未预生成参数）                     │
│  回源一次 → 立即入库存档 → 后续命中                                      │
└─────────────────────────────────────────────────────────────────────────┘
```

> **口径判定**：接口按交易日自动选择链路 —— 当天 17:00 前走实时链路；当天 17:00 后与历史日期直接读 `dashboard_snapshots`（历史日期首次查询会回源一次并落库）。返回值始终带 `data_mode`（`realtime` / `eod`）与 `as_of`（行情时间 HH:MM:SS），前端据此渲染「实时 / 收盘」角标，避免把浏览器本地时间当成行情时间。

---

## 功能模块详解

### 1. 行情看板大屏

全屏数据看板，支持 **7 日历史** 记录和逐日导航；当天盘中优先展示实时数据（`data_mode=realtime`），历史日期自动回落到日终口径（`data_mode=eod`）：

| 组件 | 说明 | 数据源 |
|------|------|--------|
| 板块热力图 | 板块涨跌幅色块，颜色越深涨跌越大 | 同花顺 via AkShare / Tushare |
| 涨停板 | 封板强度分级（S/A/B/C）、涨停原因标注 | 同花顺涨停池 via AkShare → Tushare `limit_list` |
| 连板天梯 | 多日连续涨停可视化梯度 | 同花顺涨停池 `limit_times` / 涨停复盘（10 分钟缓存） |
| 炸板监控 | 封板失败个股追踪 | 同花顺炸板池 via AkShare |
| 龙虎榜 | 机构/游资买卖净额数据 | 东方财富 datacenter |
| 情绪温度计 | 0–100 市场情绪实时评分 | 多维计算 |
| 资金流向 | 板块净流入柱状图 | Tushare moneyflow |
| 成交额趋势 | 近 5 日全市场成交额走势 | Tushare index_daily（10 分钟缓存） |
| 涨跌分布 | 9 档涨跌分布图（已并入「大盘速览」，不再单独成卡） | 腾讯 / 新浪实时快照 |
| 大盘指数 | 上证/深证/创业板实时行情（东财连续失败时自动切腾讯） | 腾讯 `qt.gtimg.cn` |
| 成交分析 | 「当日 / 近30日 / 近7日」三视图：当日每小时累计成交额 + 分时量能图 + AI 量价解读；近30日 / 近7日每日成交额柱 + 上证指数折线双轴图 + N日均额 + 当日涨跌分布/主力资金/A股成交额 | 腾讯 5 日分时 + Tushare `index_daily`/`moneyflow` + DeepSeek |
| 大盘异动 | 上证指数分时 + 90 个二级行业盘中异动标签 + 分时量能柱 + 异动详情（盘中快讯 / 涨停复盘 / 收盘播报）；跟随顶部交易日切换，历史日期用行业日线 + 快讯降级标签 | 腾讯指数分时（含近 5 日历史）+ 同花顺行业分时 / 财经直播 + 东财涨停池 |
| 板块排行 | 496 个板块（一级 / 二级 / 概念）按涨幅 / 主力净流入 / 涨跌停数排序，支持 1/3/5/20 日区间与层级折叠 | 同花顺 `board_lists` / `board_fund_flow` / `board_index_hist` + `board_rank_dailies` |

> 日期展示统一为 `YYYY-MM-DD`（如 2026-12-02）：顶部「交易日」、大盘速览 / 成交分析 / 大盘异动 / 情绪温度计 / 连板天梯 / 涨跌停个股 / 资金流向 / 板块排行 / 热力板块 / 热力概念等卡片标题后的日期均使用同一格式。

**收盘快照（v2.4）**：交易日 17:00:05 自动把看板各接口的收盘结果写入 `dashboard_snapshots`；17:00 后打开看板直接读库，不再请求新浪 / 腾讯 / Tushare。历史日期同样优先读库：已主动回补 `2026-11-26 ~ 2026-12-04`，更早日期在用户首次查询时回源一次并按日期落库，之后读库；周末与节假日读最近一个交易日的快照。

**实时快照引擎**（`backend/internal/handler/realtime_market.go`）：

- 数据源：腾讯 `qt.gtimg.cn` 主源 → 新浪 `hq.sinajs.cn` 批量备源，700 只/批 × 3 并发
- 覆盖 5500+ 只个股与三大指数，全市场快照实测 0.5–5 秒
- 缓存：行情快照 20 秒 TTL + 后台预热线程（仅交易日 09:00–17:00 运行，17:00 后停止轮询），股票池 1 小时 TTL，过期不阻塞请求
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

#### 成交分析（大盘异动下方）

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

#### 成交分析 · 近30日 / 近7日（视图切换）

卡片右上角提供「当日 / 近30日 / 近7日」三个视图按钮（仅这三个，不做「近60日」）：

- **当日**：原布局不变——今日 / 前日累计成交额分时折线 + 每分钟增减量能柱 + 每小时统计表 + AI 量价解读
- **近30日 / 近7日**：同一套双轴组合图，分别取最近 30 / 7 个交易日（`?days=30|7`，两份数据各自缓存）
  - 柱状图：每日 A 股总成交额（沪 + 深 + 北，万亿元），左轴从 0 起、0.5 万亿等距刻度
  - 折线：上证指数收盘点位，右轴 100 点等距刻度
  - 橙色虚线：该窗口的平均成交额（近30日 → 30 日平均，近7日 → 7 日平均，标题与图例随窗口切换）
  - 横轴日期：窗口 ≤10 个点（近7日）时逐日标注，否则每 5 个交易日标一次
  - 顶部三张汇总卡：昨日三市总成交 / 今日三市总成交 / N日平均成交额
  - 图下三组当日数据：涨跌分布（红涨绿跌家数，如 3802:1598）/ 主力资金（沪深主力净流入，亿元，红正绿负）/ A股成交额（万亿元，蓝色）
- 数据口径：
  - 每日成交额：Tushare `index_daily` 的上证综指 `000001.SH` + 深证综指 `399106.SZ` + 北证50 `899050.BJ` 成交额合计（千元 ÷ 1e9 = 万亿元），与看板「三市总成交额」同口径；2026-12-02 实测 1.835 万亿
  - **当日补点（仅收盘后）**：Tushare `index_daily` 当日日线一般 17:00 后才入库，15:00 收盘后到入库前用腾讯 5 日分时补齐当日点——沪 `sh000001` / 深 `sz399001` 的 15:00 累计成交额等于全市场成交额，与 `000001.SH` / `399106.SZ` 的 amount 完全一致（2026-12-03 实测 7287.20 / 8995.50 亿）；京市取腾讯 `bj899050` 实时成交额（北证50，与历史 `899050.BJ` 同口径），取不到再按最近一日京市占沪深比例折算。**盘中（15:00 前）不补点**，不会出现逐步长高的半根柱；日线入库后自动复用 Tushare 值，不会重复补点
  - 上证指数：`000001.SH` 收盘价（当日补点时取腾讯 `sh000001` 分时收盘价）
  - N日均额：上述 N 个交易日（30 / 7）成交额算术平均
  - 主力资金：Tushare `moneyflow` 沪深两市（大单 + 超大单买入）−（大单 + 超大单卖出），不含北交所；2026-12-02 实测 +132.49 亿
  - 涨跌分布 / A股成交额：复用看板 `dashboard-overview` 的当日实时口径（与「大盘速览」一致）
- 性能：近30日 / 近7日接口各自按需加载（切换 Tab 或日期时），Tushare 3 个指数日线 + 1 次资金流，实测 < 1.5 秒；5 分钟缓存（按 `trade_date|days` 分别缓存）

#### 大盘异动（大盘速览下方）

全宽卡片，紧跟「大盘速览」，跟随页面右上角交易日切换：

- **指数状态行**：上证指数名称 + 当日点位 + 当日涨跌幅（红涨绿跌），标题右侧显示「实时 · 行情时间」或「收盘」角标
- **分时主图**：9:30–15:00 上证指数分时折线（蓝色渐变面积），左轴为点位、右轴为涨跌幅；横轴固定标注 09:30 / 11:30 / 13:30 / 15:00
- **二级行业异动标签**：当日从 90 个同花顺二级行业分时序列中，每 5 分钟计算近 5 分钟涨速（百分点变化），取涨速最强 / 最弱且超过 0.6 个百分点的行业，标注在对应时间点的指数位置上；同一行业 45 分钟内不重复、标签最小间隔 15 分钟
- **分时量能柱**：与主图共用横轴，按上证指数每分钟成交量绘制，涨红跌绿
- **异动详情**：标题小一号字体，按时间倒序排列，包含三类内容——
  - 盘中快讯：同花顺全球财经直播，按板块 / 涨停 / 政策等关键词打分，最多 5 条且间隔 ≥ 20 分钟
  - 【涨停复盘】15:30：涨停家数、最高连板、龙头股及所属题材（涨停池按股票代码去重）
  - 【收盘播报】15:05：沪指涨跌幅、收盘点位、沪市成交额、领涨板块
  - 【尾盘播报】15:00：14:30–15:00 二级行业尾盘拉升 / 走弱（仅当日有行业分时时展示）

数据口径与性能：

- 交易日同步：组件接收看板顶部 `date`，请求 `?trade_date=YYYYMMDD`；切换日期后指数、量能、异动标签、异动详情全部重取，不会残留当日数据
- 指数分时 / 成交量：腾讯 `web.ifzq.gtimg.cn`。当日走 `minute/query`；历史日期走 `day/query`（最近 5 个交易日逐分钟），昨收取腾讯日线前一日收盘价（30 秒 / 历史 10 分钟缓存）
- 二级行业分时：同花顺 `d.10jqka.com.cn/v6/time/bk_{code}/last.js`，90 个行业 10 并发抓取（90 秒缓存）。该免费接口只提供最新交易日，历史日期不返回分钟序列
- 历史日期降级：读取 `board_rank_dailies` 中该日 90 个二级行业收盘涨跌幅，并从当日同花顺快讯标题匹配行业名，按快讯时间生成异动标签、按行业当日涨跌幅着色；同一条快讯/同一行业按 8–45 分钟去重，最多 12 个标签
- 盘中快讯：同花顺财经直播倒序翻页，直到越过目标日期；当日约 30 页，历史日期约 100–120 页（当日 600 秒、历史 1 小时缓存）
- 涨停池：东财涨停池（按 `trade_date` 取历史），涨停复盘按代码去重后再统计家数与龙头
- 接口缓存：当日 30 秒、历史日期 10 分钟；盘中（09:25–15:05）返回 `data_mode=realtime`，其余时间 `close`
- 性能：当日首次约 7–10 秒（90 个行业分时并行抓取），历史日期约 3–4 秒（不抓行业分时），缓存命中后 < 100ms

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
- 当日盘中走实时数据（`data_mode=realtime`），历史日期读库（`data_mode=eod`）；标题只显示统一格式的灰色日期 `(YYYY-MM-DD)`，不再单独显示「实时 · 行情时间」角标
- 收盘快照：交易日 15:05 后每 2 分钟检查一次，当日快照写入 `board_rank_dailies`；启动时自动补齐近 21 个交易日历史（板块指数历史换算日涨跌幅，概念历史涨停家数不回溯，显示 —）
- 已知限制：少数概念未进入同花顺当日资金流快照（约 25 个），这些板块当日涨幅与净流入显示 —；概念历史日期无涨停家数



### 2. 实时行情

个股盘中实时行情工作台，报价 / 分时 / 筹码 / 资金流四个标签：

| 模块 | 说明 | 数据源 / 兜底 |
|------|------|----------------|
| 股票输入 | 输入 6 位代码或中文名称，实时联想下拉，仅在市股票可选中 | `GET /api/market/stock-search` |
| 实时报价 | 现价、涨跌幅、昨收、成交量额，返回 `quote_time` | 腾讯 `qt.gtimg.cn`（数据库仅作退路） |
| 分时趋势 | 当日分时线 + 均价线，约 183 个分钟点 | 腾讯 `minute/query` 优先，东财 push2his 可达时再用 |
| 筹码分布 | 横向筹码峰：价格分档 × 占比，红色获利 / 绿色套牢，附平均成本、获利比例、90% 成本区间与集中度 | Tushare 近 120 日日线（东财日 K 可达时优先） |
| 资金流向 | 近 5 日主力 / 散户净流入 | Tushare `moneyflow`（东财 fflow 可达时优先） |

- 报价接口优先走腾讯实时，新增 `quote_time` 字段（不落库），页面右上显示红色「实时」角标
- 东财 push2 在本机长期不可达，分时 / 筹码 / 资金流已全部改为「腾讯 / Tushare 优先」，不会因单一数据源失败而整块空白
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

- 数据源顺序：AkShare 微服务 → **腾讯批量行情**（700 只/批，全市场 5581 只约 3 秒）→ 东财实时 → 东财历史
- 「近 20 日有涨停」用本地 `limit_up_boards`（已回补 20 个交易日，2186 条）；覆盖不足 10 个交易日时自动退回「量比 > 1.5」替代口径并在日志注明，避免把数据缺口误当成没涨停
- 调度：**只在交易日的 13:30 / 14:30 / 15:30 自动运行**（节假日按腾讯指数行情日期判断并跳过）；其余时间不会自动跑，只能点右上角「立即筛选」手动触发，手动触发不受 30 分钟节流限制，上一次仍在运行时会忽略重复点击

### 5. 买卖决策

多维度 AI 辅助买卖决策系统：

- 股票输入支持「代码 / 名称」，下拉选中后才发起分析（严格校验，未命中提示「未找到匹配的股票」）
- 盘中实时取价：Method 0 直接走腾讯 `qt.gtimg.cn`（Tushare `daily` 只有日终数据，盘中会拿到昨收）
- 页面头部显示红色 `实时 HH:MM:SS` 角标，数据源标注「腾讯财经（实时）」
- 大盘复盘三大指数（上证 / 深证 / 创业板）在东财连续失败时自动切腾讯 `qt.gtimg.cn`，不会再出现三条指数全空
- 大盘复盘「图表」页全部为真实数据（不再用随机数）：
  三大指数近 5 日走势（Tushare `index_daily`，按相对首日涨跌幅画）、涨跌统计（涨停/跌停/最高连板 取同花顺涨停池）、
  上涨/下跌/平盘与涨跌比（实时全市场快照）、近 5 日两市成交额（沪+深+北，亿元）、9 档涨跌分布（实时快照）
- K 线图（日 K / 周 K / 月 K）
- 筹码峰分布图（Canvas 绘制）
- 资金流向分析
- 股吧舆情监控
- AI 综合建议

### 6. 自选个股

个性化股票关注列表（**按账号隔离**，每个账号各看各的，互不影响）：

- 添加股票支持「代码 / 名称」搜索与严格校验；添加 / 删除只能操作自己列表里的
- K 线 + 筹码峰 + 资金流 + 股吧讨论一体化面板
- 支持批量管理和确认删除
- 列表的现价 / 涨跌幅 / 主力净额 / 散户净额 / 近5日收盘由 `/api/watchlist/quotes` 一次返回：
  报价走腾讯批量（`qt.gtimg.cn`，一次请求拿全部代码），主散净额走 Tushare `moneyflow`（东财不可达时的兜底），
  多只股票与单只表现一致，不会出现「只有 1 只能显示、2 只以上全空」

### 7. 大雄精选

自定义分类看板，多周期 K 线一次性展示分类内全部自选股：

| 项 | 说明 |
|----|------|
| 分类与轮播 | 自定义分类，支持按分钟自动轮播、全屏展示（拖动排序期间自动暂停轮播） |
| 多周期 | 分时 / 日K / 周K / 月K，可单只切换或一键切换全部分类 |
| K 线数据源 | 腾讯 fqkline（`ifzq.gtimg.cn` / `proxy.finance.qq.com` 多域名轮询）→ 新浪 `getKLineData` 兜底；周/月线由日线聚合 |
| 基础资料 | `/api/data/f10` 兜底读本地 `ts_stock_basics` |
| 添加个股 | 支持「代码 / 名称」搜索，仅在市股票可选，未命中提示「未找到匹配的股票」 |
| 权限 | 分类与个股由**管理员维护**，写入/排序/删除需要 admin 角色；其它账号只读但能看到同一份共享数据 |
| 拖拽排序 | 分类标签、个股卡片均支持拖拽排序（**仅桌面端**，鼠标事件 + `mousedown` preventDefault 实现；按在文字/图标/周期按钮/K 线画布上都能拖，松手在间隙或空白处会吸附到最近卡片），顺序写入 `sort_order` 后对全站生效，仅管理员可操作 |

**盘中 / 盘后取数策略（2026-12-02 起）**

| 时段 | 行为 |
|------|------|
| 交易日 09:15–15:05（盘中） | 一律走实时源（腾讯 → 新浪），不读库 |
| 收盘后 / 非交易日 | 先读数据库（`k_line_data` 日/周/月K、`1m` 分时、`stock_quotes` 收盘快照），库里没有才回源并落库 |
| 每日 15:05 | 后台任务把大雄精选全部股票的日/周/月K + 当日分时 + 收盘快照写入数据库 |

> 效果：盘后第一次打开页面走库（0.0x 秒），不再请求数据源 API；盘中依然是实时数据。
> 腾讯 `web.ifzq.gtimg.cn` 在请求量集中时会返回 501 反爬挑战页，所以 K 线取数做了多域名轮询 + 新浪兜底。

### 8. 投资资讯

12 大赛道资讯聚合（AI/大模型、半导体/芯片、机器人/自动化、汽车/新能源车、能源/新能源、
生物医药/健康、航天/太空、网络安全、科技/互联网、消费电子/数码、财经/宏观、科学/前沿）：

| 项 | 说明 |
|----|------|
| 来源 | 每个赛道 2~7 个 RSS 源（含中文媒体：量子位/机器之心/36氪/华尔街见闻/嘶吼），统一用浏览器 UA 抓取 |
| 中文标题与要点 | 每批标题由配置的大模型翻译成中文，并生成该赛道当日要点（highlights） |
| 12 赛道保底 | 每个赛道每天额外生成 3 条「AI 摘要」资讯（RSS 不足时补到 5 条），来源标注 `AI 摘要`、不伪造原文链接 |
| 实时更新 | 后端每 30 分钟抓取一次；页面每 3 分钟静默刷新当前赛道；也可点「刷新资讯」立即触发 |
| 当天/历史 | 按 `fetch_date` 记录，支持日期切换查看历史 |

### 9. AI 智能体（Hermes Agent 协议）

| 智能体 | 标识 | 数据来源 | 能力 |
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

### 10. 量化策略中心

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

### 11. 平台管理

| 功能 | 说明 |
|------|------|
| AI 模型管理 | 12 家供应商页面化配置（OpenAI / DeepSeek / 通义 / 智谱 / Kimi 等） |
| 用户管理 | 创建、编辑、删除用户，Admin / User 双角色 |
| 审计日志 | 全链路审计追踪：登录（成功 + 失败及真实原因）、智能体调用、数据访问、策略执行、管理操作 |
| 系统设置 | Tushare Token、通知配置（邮箱 SMTP，支持多个收件人 + 只读邮件内容预览）、主题设置；数据源实时探活（腾讯 / 东方财富 / Tushare / 数据库，绿点可用 / 红点不可用 + 延迟 + 失败原因） |

---

## 页面预览

### 登录页

> 紫色品牌主题，支持密码显隐切换，底部展示数据源标识。
>
> 鉴权说明：JWT 有效期 24 小时。启动时若本地存有 token，会先调 `/api/profile` 校验（期间显示"正在验证登录状态…"），
> 校验通过才渲染主界面；401 只处理"当前 token 失效"的情况（过期页面残留请求的 401 直接忽略），
> 因此不会出现"输一次密码闪一下退回登录页、要再输一次"的情况。

<p align="center">
  <img src="docs/screenshot-login.png" width="80%" alt="QuantMind 登录页" />
</p>

### 导航菜单

平台共包含 **20+ 页面**，按功能分组如下：

```
市场总览
├── 看板大屏        ← 13 块组件全屏看板：大盘速览 / 成交分析 / 大盘异动 / 板块排行（盘中实时，盘后日终）
├── 实时行情        ← 报价 + 分时 + 筹码 + 资金流（输入代码或名称）
├── 游资打板        ← 日历 + 排行 + 个股
├── 市场热榜        ← 热门排行追踪（按代码 / 名称筛选）
└── 投资资讯        ← 12 大赛道资讯聚合（RSS + AI 摘要保底）

研判智策
├── 买卖决策        ← 实时报价 + 大盘复盘（真实图表）+ K线 + 筹码 + 资金 + AI建议
├── 大师研判        ← 多视角综合研判
├── 隔夜套利        ← 8 步 AI 筛选（交易日 13:30 / 14:30 / 15:30 自动跑，可手动触发）
└── 金策罗盘        ← 策略推演与进化（腾讯 K 线兜底）

大雄推荐
├── 自选个股        ← 按账号隔离的自选列表（代码/名称添加）
└── 大雄精选        ← 自定义分类 · 多周期K线 · 桌面端拖拽排序（管理员维护、全站共享）

系统管理
├── 今日推荐        ← 精选个股推送 (管理员，发布表单支持代码/名称)
├── 用户管理        ← RBAC 权限管理 (管理员)
├── 审计日志        ← 全链路操作追踪，含登录失败真实原因 (管理员)
└── 系统设置        ← 数据源探活 + Token + 邮箱推送（收盘邮件） (管理员)
```

> 所有股票输入框（共 7 处：实时行情、买卖决策、大师研判、金策罗盘、自选个股、大雄精选添加、
> 今日推荐发布）都支持「代码 / 名称」：6 位代码精确校验、中文名实时联想、
> 完全同名回车直选；仅在市股票可选，未命中显示「未找到匹配的股票」，未选中不允许提交。

**移动端导航**：底部固定 6 个 tab —— 看板 / 行情 / 自选 / 决策 / 热榜 / 菜单。
前 5 个是高频页；其余页面（游资打板、投资资讯、大师研判、隔夜套利、金策罗盘、大雄精选、系统管理…）
点「菜单」打开抽屉选择，抽屉与桌面左侧栏内容一致。当前页不属于前 5 个 tab 时，「菜单」tab 会高亮，
用户始终知道完整菜单的入口位置。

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
| **Docker Compose** | 6 服务编排（MySQL / RabbitMQ / Backend / AkShare / Frontend / Screenshot） |
| **Nginx** | 反向代理 + SPA 路由回退 |
| **Caddy** | 生产环境 HTTPS 入口（自动证书 + 反向代理） |
| **AkShare Service** | Python 微服务（涨停复盘数据） |
| **Screenshot Service** | 无头 Chromium + Selenium，看板模块元素截图（收盘邮件用） |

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
| Screenshot | **9090** | HTTP | 截图微服务（Chromium + Selenium，仅容器网络，不映射宿主） |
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
│   │   │   ├── amount_trend.go          # 成交分析-近30日（成交额柱 + 上证指数折线 + 30日均额）
│   │   │   ├── dashboard_snapshot.go    # 收盘/历史快照：17:00 后只读库 + 11-26~12-04 回补 + 旧日期按需落库
│   │   │   ├── email_daily.go           # 收盘看板邮件（15:05 三模块截图 + 异步发送 + 任务状态）
│   │   │   ├── board_rank.go            # 板块排行（一级/二级折叠 + 3/5/20日 + 收盘快照）
│   │   │   ├── intraday_anomaly.go      # 大盘异动（指数分时 + 二级行业异动 + 异动详情）
│   │   │   ├── realtime_market.go       # 全市场实时快照（交易日 09:00–17:00 轮询）+ 数据源探活 + 腾讯分时兜底
│   │   │   ├── aistockpick.go           # 隔夜套利 8 步筛选
│   │   │   ├── stock_decision.go        # 买卖决策（腾讯实时取价 + 大盘复盘真实图表）
│   │   │   ├── stock_search.go          # 股票「代码/名称」搜索（严格校验，仅在市股票）
│   │   │   ├── tencent_fallback.go      # 腾讯/新浪兜底核心（K线 / 分时 / 批量快照 / 报价）
│   │   │   ├── kline_cache.go           # 大雄精选 K 线盘中实时 / 盘后读库 + 15:05 落库
│   │   │   ├── data_proxy.go            # /api/data/* 聚合代理（quote/kline/minute/f10/news/guba）
│   │   │   ├── xiaofan_select.go        # 大雄精选分类与个股（admin 校验 + 拖拽排序）
│   │   │   ├── jince_compass.go         # 金策罗盘（K线腾讯兜底 + 策略推演）
│   │   │   ├── investment_news.go       # 投资资讯 12 赛道（RSS + AI 摘要保底）
│   │   │   ├── eastmoney.go             # 东方财富 API + 腾讯 / Tushare 兜底
│   │   │   ├── tushare.go               # Tushare 基础接口
│   │   │   ├── tushare_dashboard.go     # Tushare 看板数据
│   │   │   ├── tushare_hotmoney.go      # 游资打板数据
│   │   │   ├── stock_basic.go           # 股票基础信息（stock_basic 同步）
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
│   ├── screenshot_service/              # 看板截图微服务（无头 Chromium + Selenium）
│   │   ├── shot.py                     # GET /shot?section=overview|amount|heat
│   │   └── Dockerfile                  # chromium + 中文字体
│   ├── Dockerfile                       # Go 多阶段构建（含 GOPROXY）
│   ├── go.mod / go.sum                  # Go 依赖管理
│   └── quantmind.db                     # SQLite 开发数据库
│
├── frontend/                             # React 前端应用
│   ├── public/
│   │   ├── logo.svg                     # 品牌 Logo
│   │   ├── favicon.svg                  # 浏览器图标
│   │   ├── manifest.webmanifest         # PWA 应用清单（standalone / 图标 / 主题色）
│   │   ├── sw.js                        # Service Worker（离线壳 + 静态缓存 + Web Push）
│   │   ├── icons/                       # PWA 图标（192/512/1024 + maskable + apple-touch-icon）
│   │   └── splash/                      # iOS 启动图（9 种机型尺寸）
│   ├── src/
│   │   ├── components/
│   │   │   ├── MainLayout.jsx           # 应用外壳（侧边栏 + 内容区）
│   │   │   ├── Sidebar.jsx              # 导航侧边栏（分组折叠）
│   │   │   ├── ErrorBoundary.jsx        # 全局错误边界
│   │   │   ├── StockCodeInput.jsx       # 通用「代码 / 名称」输入框（联想 + 严格校验）
│   │   │   ├── MobileBottomNav.jsx      # 移动端底部导航
│   │   │   ├── IntradayAnomaly.jsx      # 大盘异动（指数分时 + 行业异动标签 + 量能 + 异动详情）
│   │   │   └── TodayPicksPopup.jsx      # 今日推荐弹窗
│   │   ├── pages/                       # 20+ 页面组件
│   │   │   ├── LoginPage.jsx            # 登录页
│   │   │   ├── DashboardPage.jsx        # 看板大屏（13 块组件 · 大盘速览/成交分析/大盘异动/板块排行）
│   │   │   ├── HotMoneyBoardPage.jsx    # 游资打板
│   │   │   ├── StockDecisionPage.jsx    # 买卖决策
│   │   │   ├── WatchlistPage.jsx        # 自选个股
│   │   │   ├── AIStockPickPage.jsx      # 隔夜套利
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
│   │   ├── hooks/
│   │   │   ├── useEscapeClose.js        # ESC 栈式关闭弹层（后开的先关）
│   │   │   └── useDragSort.js           # 桌面端拖拽排序（mouse 事件 + 最近卡片吸附）
│   │   ├── services/api.js              # Axios API 客户端（统一 401 处理）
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
├── docker-compose.yml                    # 6 服务编排定义
├── .env.example                          # 环境变量模板
├── LICENSE                               # MIT 许可证
└── README.md                             # 本文档
```

---

## 行情数据源

QuantMind 集成 6 大渠道 A 股行情数据，多源冗余保障数据可用性。当前链路口径（2026-12-02 起）：盘中实时以腾讯为主源、新浪为批量备源；板块资金流与涨停 / 跌停 / 炸板池以 AkShare（同花顺系）为首选；日终以 Tushare 为准；东财 push2 因本机不可达只保留为最后兜底：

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

### 东方财富（最后兜底 · 本机长期不可达）

> **运维须知（2026-12-02 复测）**：`push2.eastmoney.com` / `push2his.eastmoney.com` 从本部署所在主机**长期不可达**（RemoteDisconnected / EOF，重试无效）。
> 代码里东财只保留为最后兜底，前面依次是 AkShare（同花顺系）→ 腾讯 → 新浪 → 本地库；
> 东财不可用不会导致页面空白，也不会明显增加延迟（兜底命中即返回）。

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
| 当日分时 | `web.ifzq.gtimg.cn/appstock/app/minute/query` | 东财分时失败时兜底（约 183 个分钟点）；「大盘异动」当日指数分时与量能 |
| 历史分时（近 5 个交易日） | `web.ifzq.gtimg.cn/appstock/app/day/query` | 「大盘异动」历史交易日指数分时与量能 |
| 5 日分时（逐分钟累计成交额） | `web.ifzq.gtimg.cn/appstock/app/day/query` | 「成交分析」分时折线与每分钟增减柱、各时点累计成交额；Tushare 当日日线未入库时补齐近30日图的当日点 |
| 历史 K 线 | `web.ifzq.gtimg.cn/appstock/app/fqkline/get` | 日 / 周 / 月 K（前复权）：实时行情、大雄精选、金策罗盘；周 / 月线由日线聚合 |
| 批量报价 | `qt.gtimg.cn`（700 只 / 批） | 自选、大雄精选、隔夜套利、全市场快照 |

> 腾讯与新浪返回 GBK 编码，名称统一取数据库 `ts_stock_basics.name`，避免乱码。
> `fqkline` 在并发集中时会返回 501 反爬挑战页，因此做了两域名轮询（`ifzq.gtimg.cn` / `proxy.finance.qq.com`）+ 新浪 `getKLineData` 兜底 + 10 分钟内存缓存。

### AkShare 微服务（同花顺系，板块与涨停池首选）

| 端点 | 数据 | 状态 |
|------|------|------|
| `/board_fund_flow` | 板块资金流（行业 90 / 概念 387） | 可用（板块资金流首选） |
| `/board_lists` / `/board_index_hist` | 板块列表与板块指数历史（3/5/20 日涨幅） | 可用 |
| `/limit_up` / `/limit_down` / `/broken_board` | 涨停 / 跌停 / 炸板池（含连板数、首末封时间、开板次数） | 可用（直接写 `ts_limit_lists`） |
| `/stock_concepts` | 个股概念反查（概念板块涨跌停家数） | 可用 |
| `/kline` / `/minute` / `/f10` / `/all_stocks` / `/quote?code=` | 个股行情 | **不可用**（mootdx 端点全空，已由腾讯兜底） |

### 其他数据源

| 来源 | 地址 | 数据 |
|------|------|------|
| 新浪财经 | `hq.sinajs.cn` / `money.finance.sina.com.cn` | 全市场批量快照（腾讯失败时兜底，700 只/批）、历史 K 线兜底（`getKLineData`） |
| 同花顺 | `d.10jqka.com.cn` / `news.10jqka.com.cn` | 90 个二级行业当日分时（大盘异动标签，仅最新交易日）、全球财经直播（异动详情盘中快讯，支持历史翻页） |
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

**登录失败防枚举**：`POST /api/login` 无论"用户不存在 / 密码错误 / 账户已禁用 / 账号或密码为空"，
一律返回 `HTTP 401` + `{"code":-1,"message":"用户名或密码不正确","data":null}`，响应结构与耗时一致
（用户不存在时也会空跑一次 bcrypt 对齐 ~80ms）。真实失败原因只写服务端应用日志与审计日志
（`module=login, action=login_failed, detail=登录失败（user_not_found / wrong_password / account_disabled / empty_credentials）`），
不下发客户端。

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
| `GET` | `/api/market/amount-trend` | 成交分析-近30日 / 近7日（每日成交额柱 + 上证指数收盘折线 + N日均额，`?trade_date=YYYYMMDD&days=30\|7`，当日日线未入库时收盘后用腾讯分时补点） |
| `GET` | `/api/market/board-rank` | 板块排行（`?tab=all\|industry\|concept&rule=pct\|net\|limit&period=1\|3\|5\|20&level=all\|l1\|l2&date=YYYYMMDD&dir=desc&limit=20`） |
| `GET` | `/api/market/intraday-anomaly` | 大盘异动（上证分时 + 二级行业异动标签 + 量能 + 异动详情；`?trade_date=YYYYMMDD` 指定交易日，返回 `data_mode` / `as_of`；`?refresh=true` 跳过缓存） |

> **17:00 收盘快照（v2.4）**：交易日 17:00 后，上述看板接口（`dashboard-overview`、`amount-analysis`、`amount-trend`、`board-rank`、`intraday-anomaly`，以及 `concept-heat`、`sector-heat`、`sector-fund-flow`、`ts-limit-stats`、`ts-limit-step`、`ts-moneyflow`、`ts-realtime-stats`）统一从 `dashboard_snapshots` 读库，`?refresh=true` 也不会回源；未预生成的参数组合（如翻页 / 切换规则）首次访问回源一次并自动入库存档。
>
> **历史日期（v2.4）**：早于最近交易日的请求同样优先读 `dashboard_snapshots`；没有快照时首次查询回源一次并落库，之后读库。已主动回补 `2026-11-26 ~ 2026-12-04` 的交易日；更早日期不主动回补，按用户查询触发落库。17:00 前当天的实时逻辑不变。

#### 行情数据

| 方法 | 路径 | 参数 | 说明 |
|------|------|------|------|
| `GET` | `/api/market/sentiment` | `?days=7` | 市场情绪 |
| `GET` | `/api/market/sector-heat` | - | 板块热力图 |
| `GET` | `/api/market/limit-up` | `?type=zt` | 涨停板 |
| `GET` | `/api/market/dragon-tiger` | - | 龙虎榜 |
| `GET` | `/api/market/board-ladder` | - | 连板天梯 |
| `GET` | `/api/market/quote` | `?code=600519&source=tencent` | 实时报价（腾讯优先，返回 `quote_time`） |
| `GET` | `/api/market/trend` | `?code=600519` | 当日分时（腾讯 `minute/query` 优先，东财可达时再用） |
| `GET` | `/api/market/trend5day` | `?code=600519` | 5 日分时 |
| `GET` | `/api/market/chip` | `?code=600519` | 筹码分布（Tushare 120 日日线，东财日 K 可达时优先） |
| `GET` | `/api/market/fund-flow` | `?code=600519` | 个股资金流（Tushare `moneyflow`，东财 fflow 可达时优先） |
| `GET` | `/api/market/kline` | `?code=600519&period=daily` | K 线数据 |
| `GET` | `/api/market/kline-realtime` | `?code=600519` | 实时 K 线 |
| `GET` | `/api/market/sectors` | - | 板块列表 |
| `GET` | `/api/market/hotmoney-board` | - | 游资打板（滚动播报 + 游资列表） |
| `GET` | `/api/market/hot-list` | - | 市场热榜 |
| `POST` | `/api/market/fetch` | - | 触发行情数据拉取 |
| `GET` | `/api/market/concept-heat` | - | 概念热度 |
| `GET` | `/api/market/realtime-stats` | - | 实时涨跌统计 |
| `GET` | `/api/market/sector-fund-flow` | `?category=sector\|concept` | 板块资金流（同花顺优先） |
| `GET` | `/api/market/ts-limit-stats` | `?trade_date=YYYYMMDD` | 涨停 / 跌停 / 炸板统计（AkShare 涨停池） |
| `GET` | `/api/market/ts-limit-step` | `?trade_date=YYYYMMDD` | 连板天梯 |
| `GET` | `/api/market/ts-moneyflow` | `?trade_date=&category=&page=&page_size=` | 资金流向 |

#### 股票搜索与个股数据

| 方法 | 路径 | 参数 | 说明 |
|------|------|------|------|
| `GET` | `/api/market/stock-search` | `?q=600519\|贵州茅台` | 代码 / 名称搜索：仅在市股票（`list_status='L'`），精确 → 前缀 → 包含，最多 10 条，返回 `items` / `exact` / `not_found` |
| `GET` | `/api/data/quote` | `?code=` | 实时报价（腾讯优先） |
| `GET` | `/api/data/kline` | `?code=&period=day\|week\|month\|1m&count=` | K 线（盘中实时、盘后读库，返回 `source=db\|tencent`） |
| `GET` | `/api/data/minute` | `?code=` | 当日分时 |
| `GET` | `/api/data/f10` | `?code=` | 基础资料（兜底读 `ts_stock_basics`） |
| `GET` | `/api/data/research` / `news` / `guba` / `announce` | `?code=` | 研报 / 新闻 / 股吧 / 公告 |
| `GET` | `/api/data/validate-stock` | `?code=` | 代码有效性校验 |

#### 自选个股（按账号隔离）

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/watchlist` | 当前账号的自选列表 |
| `POST` | `/api/watchlist` | 添加自选（唯一性按 `user_id + code`） |
| `DELETE` | `/api/watchlist/:code` | 删除自己的自选 |
| `GET` | `/api/watchlist/quotes` | 报价 + 主散净额 + 近 5 日收盘（腾讯批量 → Tushare `moneyflow`） |

#### 大雄精选（读：全员；写：管理员）

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| `GET` | `/api/xiaofan/categories` | 登录 | 分类 + 个股（按 `sort_order` 排序） |
| `POST` | `/api/xiaofan/categories` | admin | 新建分类 |
| `POST` | `/api/xiaofan/categories/reorder` | admin | 分类拖拽排序（`{ids:[...]}`） |
| `PUT` | `/api/xiaofan/categories/:id` | admin | 分类改名 |
| `DELETE` | `/api/xiaofan/categories/:id` | admin | 删除分类 |
| `GET` | `/api/xiaofan/categories/:id/stocks` | 登录 | 分类下个股 |
| `POST` | `/api/xiaofan/categories/:id/stocks` | admin | 添加个股 |
| `POST` | `/api/xiaofan/categories/:id/stocks/batch` | admin | 批量添加 |
| `POST` | `/api/xiaofan/stocks/reorder` | admin | 个股拖拽排序（`{category_id, ids:[...]}`） |
| `DELETE` | `/api/xiaofan/stocks/:stockId` | admin | 移除个股 |

> 非管理员调用写接口统一返回 `403 需要管理员权限`。

#### 买卖决策 / 大师研判

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/api/decision/analyze` | 个股 AI 综合分析 |
| `POST` | `/api/decision/master-judge` | 大师研判（多视角） |
| `GET` | `/api/decision/market-review` | 大盘复盘（含真实图表数据：指数走势 / 涨跌分布 / 成交额 / 涨停统计） |
| `POST` | `/api/decision/market-review` | 重跑当日大盘复盘（覆盖 0 值行） |
| `GET` | `/api/decision/history` | 历史决策记录 |
| `GET` | `/api/decision/news` | 个股新闻 |
| `GET` | `/api/decision/push-configs` | 推送配置（当前仅邮箱渠道） |
| `PUT` | `/api/decision/push-configs/email` | 保存邮箱推送配置（收件人，支持多个 / SMTP） |
| `POST` | `/api/decision/push-test/email` | 发送测试邮件（纯 SMTP 验证） |
| `POST` | `/api/decision/push-daily` | 手动触发「收盘看板」截图邮件（管理员，立即返回） |
| `GET` | `/api/decision/push-daily/status` | 查询收盘邮件任务状态（running / last_success / last_error） |

#### 金策罗盘

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/compass/strategies` | 策略列表 |
| `POST` | `/api/compass/analyze` | 策略推演（腾讯 K 线兜底） |
| `GET` | `/api/compass/kline` | 罗盘 K 线（腾讯 fqkline → 新浪） |
| `GET` | `/api/compass/history` | 推演历史 |
| `POST` | `/api/compass/evolve` | 策略进化 |

#### 投资资讯

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/news/investment` | 按赛道 + 日期取资讯（`?track=&date=`） |
| `GET` | `/api/news/investment/highlights` | 当日赛道要点 |
| `GET` | `/api/news/investment/dates` | 有数据的日期列表 |
| `POST` | `/api/news/investment/refresh` | 立即抓取（后端每 30 分钟自动跑） |

#### 今日推荐

| 方法 | 路径 | 权限 | 说明 |
|------|------|------|------|
| `GET` | `/api/stock-picks/today` | 登录 | 今日推荐（全站共享） |
| `GET` / `POST` / `PUT` / `DELETE` | `/api/stock-picks` | admin | 推荐记录维护 |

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

### PWA（iPhone 添加到主屏幕）

前端已按可安装 Web App（PWA）配置，**必须通过 HTTPS 域名访问**（`https://quant.charseki.cloud`），PWA 的 Service Worker 在 `localhost` 之外只能运行于 HTTPS。

**实现要点**

| 文件 | 作用 |
|------|------|
| `frontend/public/manifest.webmanifest` | `display: standalone`、`start_url/scope: /`、主题色 `#513CC8`、192/512 普通图标 + 192/512 maskable 图标 |
| `frontend/public/sw.js` | 离线壳：导航请求 network-first（断网回落到缓存的 `index.html`）；`/assets/` 带 hash 产物 cache-first；`/api/` 永不缓存；`install` 即 `skipWaiting` + `claim`，升级后无需重装；内置 `push` / `notificationclick` 处理 |
| `frontend/public/icons/` | `apple-touch-icon.png`(180×180)、`icon-192/512/1024.png`、`icon-maskable-192/512.png` |
| `frontend/public/splash/` | iOS 启动图 9 种机型（375×667 / 414×896 / 375×812 / 390×844 / 393×852 / 414×736 / 414×896 / 428×926 / 430×932 逻辑分辨率） |
| `frontend/index.html` | `manifest`、`apple-touch-icon`、`apple-touch-startup-image`、`apple-mobile-web-app-*` 元信息 |
| `frontend/src/main.jsx` | 生产构建下注册 `sw.js`（`updateViaCache: 'none'`） |
| `frontend/nginx.conf` | `manifest.webmanifest` → `application/manifest+json`；`/sw.js` 不缓存并放行根作用域 |

**iPhone 安装步骤**

1. Safari 打开 `https://quant.charseki.cloud`，用平台账号登录一次
2. 点底部「分享」→「添加到主屏幕」
3. 在主屏幕长按图标 →「显示为 Web App / 作为网页 App 打开」
4. 从主屏幕启动：无地址栏、独立应用切换卡片、独立图标与启动图；后续前端更新（重建 frontend 容器）重新打开即生效，无需重新添加

> 注意：iOS 的 Web 通知要求 iOS 16.4+ 且必须从主屏幕图标启动；推送订阅需后端下发 VAPID 公钥并保存 `PushSubscription`，当前 `sw.js` 已具备接收与点击跳转能力。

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

### v2.4（2026-12-04）

**新增：PWA（可安装 Web App）**

- 新增 `public/manifest.webmanifest`（`display: standalone`，`start_url`/`scope` = `/`，主题色 `#513CC8`，192/512 + maskable 图标）与 `public/sw.js`（离线壳、静态资源缓存、`/api/` 不缓存、新版本 `skipWaiting`+`claim`、`push`/`notificationclick`）
- 用 Chromium 生成的品牌图标：`icons/apple-touch-icon.png`(180)、`icon-192/512/1024`、`icon-maskable-192/512`；iOS 启动图 9 种机型（`public/splash/*.jpg`）
- `index.html` 补 `manifest`、`apple-touch-icon`、`apple-touch-startup-image`、`apple-mobile-web-app-*`；生产构建下由 `main.jsx` 注册 Service Worker
- `nginx.conf` 为 `/manifest.webmanifest` 指定 `application/manifest+json`，`/sw.js` 强制不缓存并设置 `Service-Worker-Allowed: /`
- 效果：`https://quant.charseki.cloud` 在 iPhone Safari「添加到主屏幕」后即为独立 App（无地址栏、独立切换卡片、启动图、可接收 Web Push），网页升级后重新打开即更新，无需重装

**新增：移动端完整菜单入口**

- 底部导航由 5 个 tab 扩为 6 个：看板 / 行情 / 自选 / 决策 / 热榜 / **菜单**
- 「菜单」打开与桌面左侧栏同一个抽屉，覆盖游资打板、投资资讯、大师研判、隔夜套利、金策罗盘、大雄精选、系统管理等全部页面
- 顶栏原有的小汉堡按钮保留（不改动原有入口），底部新增「菜单」tab 作为移动端更明显的完整菜单入口；当前页不在前 5 个 tab 时自动高亮「菜单」，提示当前位置
- 6 个 tab 改为 flex-1 均分，iPhone SE（375px）也不溢出

**兼容：iPhone 刘海 / 灵动岛安全区**

- 顶部移动端标题栏、侧栏抽屉、登录页统一加 `env(safe-area-inset-top / bottom)` 内边距：iPhone X 及以上的刘海/灵动岛不再遮挡页面顶部，无需先下滑才能看到内容
- 安全区内边距只作用于移动端抽屉容器，桌面侧栏保持 v2.3 的原样
- 根容器改用 `100dvh`（保留 `100vh` 兜底），页面滚动区底部留白改为 `calc(5rem + env(safe-area-inset-bottom))`，底部导航与 Home 指示条不压内容
- Toast 顶部偏移叠加安全区，避免弹出提示被灵动岛挡住

**修复：桌面端左侧栏滚动条**

- 侧栏菜单区隐藏滚动条（`scrollbar-width: none` + `::-webkit-scrollbar { display: none }`），窗口高度略小时不再出现竖向滚动条，仍可用滚轮/触摸滚动
- 桌面端菜单项、间距、布局与 v2.3 保持一致，未做其它改动

**优化：收盘后看板数据读库（17:00 截点）**

- **17:00 前逻辑不变**：交易日 09:00–17:00 全市场实时快照仍每 20 秒刷新一次（夜间/周末也不再空转）
- **17:00:05 收盘快照任务**：先把当天实时快照取最后一次作为收盘定格值，再依次预取 16 个看板默认请求，把接口返回的 `data` 原样写入新表 `dashboard_snapshots`（`trade_date + module + param_key` 唯一，payload 为 longtext JSON）
- **覆盖接口（12 个）**：`/market/dashboard-overview`、`/market/amount-analysis`、`/market/amount-trend`（days=30/7）、`/market/board-rank`（tab=all/industry/concept）、`/market/concept-heat`、`/market/sector-heat`、`/market/sector-fund-flow`（sector/concept）、`/market/ts-limit-stats`、`/market/ts-limit-step`、`/market/ts-moneyflow`、`/market/ts-realtime-stats`、`/market/intraday-anomaly`
- **17:00 后读库**：`DashboardEODSnapshot` 中间件拦截上述接口，直接返回库里的快照，不再请求新浪 / 腾讯 / Tushare；`refresh=true` 也不会穿透回源
- **按需补档**：未预生成的参数组合（如资金流第 2 页、板块排行切规则、成交趋势 days=7 首次点击）首次访问回源一次，响应自动入库存档，后续命中
- **定时与补跑**：服务在 17:00 后重启会自动补跑当天快照（`__eod_done__` 标记防重复）；周末 / 节假日读最近一个交易日的快照；历史日期同样优先读快照
- **保留策略**：快照不自动清理（每天约 17 行）；用户按需落库的早期日期长期保留
- **新增表**：`dashboard_snapshots`（`trade_date` / `module` / `param_key` / `payload` / `created_at` / `updated_at`）
- **涉及文件**：`backend/internal/handler/dashboard_snapshot.go`（新增，快照表 + 中间件 + 17:00 任务）、`realtime_market.go`（20 秒轮询时间窗）、`cmd/server/main.go`（AutoMigrate / 中间件 / 调度注册）
- **2026-12-04 实测**：17 行 / 202 KB；16 个看板接口读库 23–34ms，全部 code=0；日志无 `[Realtime] refreshed`、无 `DashboardOverview` 回源；前端看板正常渲染，无控制台报错

**新增：历史看板快照回补（2026-11-26 ~ 12-04）**

- 启动时检查区间内交易日，缺快照的日期自动回补；只回补带日期参数的看板接口（概念/板块热度、板块资金流等无日期模块不写入历史，避免把当前值冒充历史）
- 已回补 6 个交易日（11-28/29 周末跳过）：`20261126`、`20261127`、`20261130`、`20261201`、`20261202`、`20261203`，共 70 行历史快照；`20261204` 由当天 17:00 任务生成
- 11-26 / 11-27 的成交分析与大盘异动因腾讯「近 5 日分时」窗口已过、数据源本身不提供，快照记录为不可用；其余 11 个模块正常入库
- **更早日期不主动回补**：用户首次查询时正常回源一次，响应立即按该日期入库存档，之后同一日期/参数直接读库
- **历史日期在 17:00 前也优先读库**；只有当天（最近交易日）在 17:00 前保持实时逻辑
- 回补按日期间隔 2 秒控制 Tushare / 腾讯请求节奏；单日没抓到任何数据时不写完成标记，下次启动可重试
- 快照不自动清理（每天新增约 17 行，体量可控），用户按需落库的早期日期也会长期保留
- 实测：切换 `20261203` 接口 23–31ms 读库；区间外 `20261125` 首次 11.4s（回源+落库）→ 第二次 27–33ms

### v2.3 补丁（2026-12-04）

**修复：成交分析 · 近30日 收盘后缺当日柱子**

- 现象：12-04 收盘后（约 15:30–17:00）近30日图仍停在 12-03，横轴无 12-04，今日/30日均额也随之滞后
- 原因：近30日的数据源 Tushare `index_daily` 当日日线一般 17:00 后才入库，而图表只认这一路数据；行情（腾讯分时）当时已有完整当日成交额
- 修复：`amount_trend.go` 新增当日补点——Tushare 当日日线缺失时，用腾讯 5 日分时补齐：沪 `sh000001` + 深 `sz399001` 的 15:00 累计成交额（与 `000001.SH` / `399106.SZ` 的 amount 完全一致，2026-12-03 实测 7287.20 / 8995.50 亿），京市取腾讯 `bj899050` 实时成交额，取不到再按最近一日京市占沪深比例折算；上证收盘价取腾讯分时收盘价。日线入库后自动改用 Tushare 值，不会重复补点
- 补点时机：**仅在 15:00 收盘后补点**，盘中不画当日半根柱、不做实时长高
- 2026-12-04 实测：12-04 = 2.0403 万亿（沪 9341.6 + 深 10891.0 + 京 170.5 亿），上证收 3618.69，主力净流出 791.80 亿

**新增：成交分析 · 近7日视图**

- 卡片右上角在「近30日」右侧新增「近7日」（样式与现有按钮一致），按日查看最近 7 个交易日
- 接口 `GET /api/market/amount-trend` 支持 `days=7`（默认 30，上限 60），响应新增 `days` 字段；缓存键改为 `trade_date|days`，两个窗口互不覆盖
- 虚线参考线与汇总卡标签随窗口切换为「7日平均成交额」/「30日平均成交额」；近7日横轴逐日标注，近30日保持每 5 日标注

### v2.3（2026-12-02）

**看板大屏时间口径：**

- 全页只保留右上角一个日期入口；切换日期后，大盘速览 / 成交分析 / 大盘异动 / 情绪温度计 / 连板天梯 / 涨跌停个股 / 资金流向 / 板块排行 / 热力板块 / 热力概念均按该交易日取数
- 「大盘异动」的异动详情同样跟随所选日期：利好/利空新闻、【涨停复盘】、【收盘播报】都取该交易日数据；历史日期无行业分钟序列时，用 `board_rank_dailies` 行业日涨跌 + 当日快讯降级生成标签
- 板块排行标题时间与其他模块统一为灰色 `(YYYY-MM-DD)`，移除原本单独的红色「实时 · 行情时间」角标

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
- 卡片标题统一显示灰色日期 `(YYYY-MM-DD)`，移除板块排行原本单独的「实时 · 行情时间」红色角标；历史日期同样走日终口径

**成交分析新增「当日 / 近30日」视图：**

- 卡片右上角新增「当日 / 近30日」切换，只用这两个按钮（不实现「近60日」）
- 近30日视图：每日 A 股成交额柱状图 + 上证指数收盘折线双轴图 + 30日平均成交额虚线；顶部三张汇总卡（昨日 / 今日 / 30日均额）
- 图下新增三组当日数据：涨跌分布（如 3802:1598）、主力资金（沪深主力净流入，亿元）、A股成交额（万亿元）
- 新增接口 `GET /api/market/amount-trend?trade_date=YYYYMMDD&days=30`：Tushare `index_daily`（000001.SH + 399106.SZ + 899050.BJ）+ `moneyflow`；5 分钟缓存，实测 < 1.5 秒
- 当日视图保持原有分时折线 / 量能柱 / 每小时统计 / AI 量价解读不变

**新增大盘异动（大盘速览下方）：**

- 位置紧跟「大盘速览」，跟随页面右上角交易日切换；切换日期后指数、量能、异动标签与异动详情全部按所选日期重取，不再停留在当天
- 上证指数状态行：名称 + 当日点位 + 涨跌幅；右侧「实时 · 行情时间 / 收盘」角标
- 9:30–15:00 分时图：蓝色渐变面积折线，左轴点位、右轴涨跌幅，横轴 09:30 / 11:30 / 13:30 / 15:00；下方同横轴量能柱（涨红跌绿）
- 二级行业异动标签：当日用 90 个同花顺二级行业分时，每 5 分钟取近 5 分钟涨速最强 / 最弱且超过 0.6 个百分点的行业，标注在对应指数位置（同行业 45 分钟去重、标签最小间隔 15 分钟）；历史日期因同花顺免费分时无历史，降级为「行业当日涨跌幅 + 当日快讯时间」标签
- 异动详情：标题小一号字体，按时间倒序展示盘中快讯（同花顺财经直播，关键词打分去重）+【涨停复盘】15:30 +【收盘播报】15:05 +【尾盘播报】15:00；涨停复盘按股票代码去重
- 新增接口 `GET /api/market/intraday-anomaly?trade_date=YYYYMMDD`；akshare 微服务新增 `/index_minute`、`/board_minute_all`、`/news/intraday`，均支持日期参数
- 指数分时当日走 `minute/query`、历史走 `day/query`（近 5 个交易日）；快讯按目标日期倒序翻页；接口缓存当日 30 秒 / 历史 10 分钟；当日首次约 7–10 秒，历史约 3–4 秒，命中后 < 100ms

**体验统一：**

- 看板大屏日期格式统一为 `YYYY-MM-DD`（顶部交易日与各卡片标题日期一致）
- 移除页面底部的数据口径说明文字，口径统一保留在文档中

**数据源与兜底链（摆脱东财 push2 依赖）：**

- 机房到 `push2.eastmoney.com` / `push2his.eastmoney.com` 不可达，全平台取数统一为：AkShare（同花顺系）→ 腾讯（`qt.gtimg.cn` / `web.ifzq.gtimg.cn` / `proxy.finance.qq.com`）→ 新浪 → 东财（仅历史兼容）
- 大盘复盘三大指数（上证 / 深证 / 创业板）恢复；`market_reviews` 中的 0 值行重跑覆盖，避免"落库中毒"不自愈
- 金策罗盘 K 线（`/compass/kline`、`/compass/analyze`）、五日分时（`/market/trend5day`）、隔夜套利选股、板块资金流、涨停 / 跌停 / 炸板统计全部改为多源兜底
- 板块资金流改走 AkShare `/board_fund_flow`（行业 90 条 / 概念 387 条），东财仅兜底
- 涨停池改用 AkShare `/limit_up`、`/limit_down`、`/broken_board` 直接写入 `ts_limit_lists`（含连板数、首末封时间、开板次数），回补 20 个交易日共 2186 行
- 腾讯 `fqkline` 遇 501 反爬：多域名轮询 + 新浪 `getKLineData` 兜底（周 / 月由日线聚合）+ 10 分钟内存缓存
- 大雄精选 K 线盘中实时、盘后读库：新增 `kline_cache.go`，交易日 15:05 落库日 / 周 / 月 K 与分时（`k_line_data`）、收盘快照（`stock_quotes`）；`/api/data/*` 命中库 6–24ms
- 自选批量报价修复：Tushare `daily` 只接受单个 `ts_code`，改为逐只查询 + 腾讯批量优先；资金流单位统一为万元

**权限模型（自选隔离 / 大雄精选共享）：**

- 自选个股按账号隔离（`watchlist_items.user_id`），每个账号只看、只改自己的
- 大雄精选的分类与个股由管理员维护、全站共享：新增 / 改名 / 加股 / 删股 / 拖拽排序全部要求 `role=admin`，非管理员 403，前端隐藏编辑入口并禁止拖拽
- 新增 `isAdminRequest()`，统一从 JWT claims 判断角色

**投资资讯 12 赛道：**

- 12 大赛道（AI / 半导体 / 机器人 / 汽车 / 能源 / 生物医药 / 航天 / 网络安全 / 科技 / 消费 / 宏观 / 科学）每天都有内容
- RSS 源重选：网络安全改为 Krebs、嘶吼、DarkReading、CyberScoop（BleepingComputer 永久 403 弃用）；抓取改用浏览器 UA + `Accept: application/rss+xml`
- 每赛道不足 5 条时用 DeepSeek 生成「AI 摘要」补位（`link` 留空，不伪造链接），当天已有 AI 条目则跳过
- 前端每 3 分钟静默刷新当前赛道（历史日期不刷），无链接条目以纯文本卡片渲染

**交互统一：**

- PC 端所有弹窗、确认框、弹层、下拉、日历支持 ESC 关闭（`useEscapeClose` 栈式，后打开的先关），已接入 13 处
- 股票输入统一支持「代码 / 名称」搜索（`components/StockCodeInput.jsx`）：6 位代码精确校验、中文名实时联想、完全同名回车直选；未命中显示内联红字「未找到匹配的股票」，未选中不允许提交
- 覆盖 7 个入口：实时行情、买卖决策、大师研判、金策罗盘、自选个股、大雄精选（添加个股）、今日推荐（发布表单）
- 新增 `GET /api/market/stock-search`：仅匹配在市股票（`list_status='L'`），精确名称 → 前缀 → 包含，最多 10 条，返回 `exact` / `not_found`

**大雄精选拖拽排序：**

- 分类标签与个股卡片支持鼠标拖拽排序，顺序写入 `sort_order` 并全站生效（仅管理员、仅桌面端）
- 实现要点：HTML5 `draggable` 挂在含 `<button>` / `<canvas>` 的容器上不触发 `dragstart` → 改 mouse 事件；`pointer*` 事件在按文字 / 画布时会被原生文字选择打断（`pointercancel`）→ 在 `mousedown` 里 `preventDefault()`（实测不影响 click）
- 落点三级解析：精确命中 → 拖拽过程中最后命中 → 同容器几何最近（松手在卡片间隙 / 网格空白也会吸附到最近卡片）
- 视觉反馈：hover 显示 ⠿ 手柄、拖动项半透明、目标虚线框、保存成功 toast「分类顺序已保存 / 个股顺序已保存」

**登录与会话：**

- 启动时若本地有 token，先调 `/api/profile` 校验（期间显示「正在验证登录状态…」），通过才挂载主界面
- 401 只处理"当前 token 失效"：过期页面残留请求的迟到 401 直接忽略，修复"第一次登录闪一下又回登录页、必须输两次密码"
- `POST /api/login` 自身的 401（密码错）不再触发登出 / 整页跳转，改为页面 toast
- 登录失败信息统一（反用户名枚举）：用户不存在 / 密码错误 / 账户已禁用 / 空账号密码一律返回 `HTTP 401` + `{"code":-1,"message":"用户名或密码不正确","data":null}`
- 时序对齐：用户不存在与空凭据分支同样空跑一次 bcrypt，实测四类失败均 78~84ms（修复前"用户不存在"约 6ms）
- 真实失败原因只写服务端应用日志与审计日志（`action=login_failed`，detail 为 user_not_found / wrong_password / account_disabled / empty_credentials），不下发客户端

**前端缓存策略：**

- `index.html` 改为 `no-cache, no-store, must-revalidate`，`/assets/*` 长缓存 `immutable`（修复"前端已更新但页面仍是旧 bundle、拖拽看起来没生效"）

**功能下线：股市播报（2026-12-03）：**

- 左侧一级菜单「股市播报」整页下线：删除 `BroadcastPage.jsx`，同步移除 Sidebar 菜单项、MainLayout 页面映射与页面标题、`api.js` 中 3 个播报请求方法
- 后端删除 `tushare_broadcast.go`（市场播报 / 财务播报全部 handler）及 3 条路由：`GET /api/market/broadcast`、`/api/market/broadcast-finance`、`/api/market/broadcast-search`
- 保留 `ts_stock_basics`：游资打板查股票名称仍依赖，模型与同步逻辑抽到 `handler/stock_basic.go`，启动迁移入口改为 `AutoMigrateStockBasic`
- 同步 DROP 11 张播报 / 财务表（代码已无读写）：`ts_fina_incomes`、`ts_fina_balances`、`ts_fina_cashflows`、`ts_fina_forecasts`、`ts_fina_expresses`、`ts_fina_audits`、`ts_fina_mainbzs`、`ts_fina_indicators`、`ts_stk_premarkets`、`ts_stock_hsgts`、`ts_stock_sts`

**功能上线：收盘看板邮件（2026-12-03）：**

- 推送渠道收敛为邮箱：页面删除「企业微信」「飞书」两张卡片及后端 `sendWeChatWorkMessage` / `sendFeishuMessage`，`push_configs` 表清理两条旧渠道行，并 DROP 掉本期临时加过的 `subject` / `template` 两列；`GET /push-configs` 只返回 email，其他渠道 PUT 返回 400
- 收件人支持多个邮箱（逗号 / 分号分隔，自动去重），一次发送给 2~3 位用户
- 页面交互：邮箱推送说明改为「通过邮件发送每个交易日复盘内容」；收件邮箱为固定单行输入框（不可拖拽调整大小）；「发送测试邮件」发纯 SMTP 测试信，「发送复盘邮件」发与收盘邮件一致的真实正文（含三张截图，表单有改动先保存再发；异步执行，完成后 toast 提示成功/失败），两个按钮统一使用 Send 纸飞机图标
- 「邮件内容预览」卡片为只读：邮件标题 `【QuantMind】YYYY-MM-DD 收盘看板`，正文固定为标题行 `【YYYY-MM-DD】收盘看板` + 「A股行情已于当日15:00收盘，以下为看板快照。」+ 图一 大盘速览 / 图二 成交分析 / 图三 热力板块/概念，不再提供模板编辑
- 发信为 `multipart/alternative`（纯文本 + goldmark 渲染 HTML）；带截图时升级为 `multipart/related`，用 `cid:` 内嵌三张 PNG，收件端直接显示
- 交易日 15:05（Asia/Shanghai，周末与节假日跳过，用腾讯指数行情日期判断）自动截取看板三个模块并发送：`dash-overview` 大盘速览、`dash-amount` 成交分析、`dash-heat` 热力板块 + 热力概念；开关关闭时静默跳过
- 截图防空白：三个模块带 `data-ready` 标记（数据已加载且行情日期=当天才置 1），截图服务最多等 90 秒；三张图未全部就绪时后端每 30 秒重试，最多 3 轮，仍不齐则本次不发信，避免把空数据/前一交易日数据发进邮件
- 新增 `screenshot_service` 容器（python:3.11-slim + Debian chromium/chromedriver + Noto CJK 字体 + Selenium）：`GET /shot?section=overview|amount|heat&token=JWT`，注入 localStorage 登录态后按元素截图，2x 缩放
- 新增 `POST /api/decision/push-daily`（管理员）手动触发当天收盘邮件，便于验证链路，不受「启用」开关限制；页面「发送复盘邮件」按钮即调用该接口，发送与收盘邮件完全一致的正文（含三张截图），有未保存改动时先保存再发
- 发送任务改为异步：接口立即返回「已开始发送」，前端轮询 `GET /api/decision/push-daily/status` 获取结果（running / last_success / last_error），避免 20~90 秒的截图发信长请求被浏览器或反向代理判成网络失败；同一时间只允许一个发送任务（重复触发返回 409）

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
