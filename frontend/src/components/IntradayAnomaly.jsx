import { useState, useEffect, useRef, useMemo } from 'react'
import { Activity, RefreshCw } from 'lucide-react'
import { Area, Bar, BarChart, CartesianGrid, Cell, ComposedChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { getIntradayAnomaly } from '../services/api'

const C_UP = '#EF4444'
const C_DOWN = '#22C55E'
const C_BLUE = '#2563EB'

const CHART_H = 250
const VOL_H = 64
const M_TOP = 8
const AXIS_L = 46
const AXIS_R = 36
const PLOT_H = CHART_H - M_TOP - 20

function fmtDate(v) {
  if (!v) return ''
  const s = String(v).replace(/-/g, '')
  return /^\d{8}$/.test(s) ? `${s.slice(0, 4)}-${s.slice(4, 6)}-${s.slice(6)}` : String(v)
}

function fmtHM(t) {
  if (!t || t.length < 4) return t || ''
  return `${t.slice(0, 2)}:${t.slice(2, 4)}`
}

function fmtVol(v) {
  const n = Number(v) || 0
  if (n >= 1e8) return `${(n / 1e8).toFixed(2)}亿`
  if (n >= 1e4) return `${(n / 1e4).toFixed(0)}万`
  return `${Math.round(n)}`
}

function layoutLabels(events, chartData, yMin, yMax, width) {
  if (!width || !chartData.length) return []
  const idxMap = new Map(chartData.map((d, i) => [d.t, i]))
  const placed = []
  const out = []
  events.forEach((ev) => {
    let idx = Number.isInteger(ev.idx) && ev.idx >= 0 && ev.idx < chartData.length ? ev.idx : idxMap.get(ev.t)
    if (idx == null) return
    const x = width * (idx / Math.max(1, chartData.length - 1))
    const price = ev.price || chartData[idx].price
    const y = PLOT_H * ((yMax - price) / Math.max(1e-9, yMax - yMin))
    const w = Math.max(46, String(ev.name || '').length * 12 + 12)
    const h = 18
    const candidates = [y - 26, y - 48, y - 70, y - 92, y + 10, y + 30, y + 50]
    const px = Math.min(Math.max(x - w / 2, 2), Math.max(2, width - w - 2))
    let top = null
    for (const cy of candidates) {
      const ty = cy - h / 2
      if (ty < 0 || ty + h > PLOT_H) continue
      const ok = placed.every((p) => px > p.x + p.w + 4 || px + w + 4 < p.x || ty > p.y + p.h + 3 || ty + h + 3 < p.y)
      if (ok) { top = ty; break }
    }
    if (top == null) return
    const color = (ev.pct ?? 0) >= 0 ? C_UP : C_DOWN
    placed.push({ x: px, y: top, w, h })
    out.push({ ...ev, left: px, top, w, h, ax: x, ay: y, color })
  })
  return out
}

function RefreshButton({ loading, onClick }) {
  return (
    <button onClick={onClick} title="刷新数据"
      className="p-1 rounded text-gray-400 hover:text-[#513CC8] hover:bg-[#F0EDFA] transition">
      <RefreshCw size={12} className={loading ? 'animate-spin' : ''} />
    </button>
  )
}

export default function IntradayAnomaly({ tradeDate = '' }) {
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(true)
  const [nonce, setNonce] = useState(0)
  const plotRef = useRef(null)
  const loadedDateRef = useRef(null)
  const [plotW, setPlotW] = useState(800)

  useEffect(() => {
    let cancelled = false
    const dateKey = String(tradeDate || '').replace(/-/g, '')
    if (loadedDateRef.current !== dateKey) {
      loadedDateRef.current = dateKey
      setData(null)
    }
    setLoading(true)
    const params = nonce > 0 ? { refresh: 'true' } : {}
    if (dateKey) params.trade_date = dateKey
    getIntradayAnomaly(params)
      .then((r) => { if (!cancelled && r?.code === 0) setData(r.data) })
      .catch((e) => { if (!cancelled) console.error(e) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [tradeDate, nonce])

  useEffect(() => {
    if (data?.data_mode !== 'realtime') return
    const id = setInterval(() => setNonce((n) => n + 1), 60000)
    return () => clearInterval(id)
  }, [data?.data_mode])

  useEffect(() => {
    const el = plotRef.current
    if (!el) return
    const update = () => setPlotW(el.clientWidth || 800)
    update()
    const ro = new ResizeObserver(update)
    ro.observe(el)
    return () => ro.disconnect()
  }, [data])

  const chartData = useMemo(() => {
    const pts = data?.points || []
    return pts.map((p, i) => ({
      idx: i, t: p.t, price: p.price, pct: p.pct, vol: p.vol,
      vColor: i > 0 ? (p.price >= pts[i - 1].price ? C_UP : C_DOWN) : ((p.pct ?? 0) >= 0 ? C_UP : C_DOWN),
    }))
  }, [data])

  const ticks = useMemo(() => {
    if (!chartData.length) return []
    return ['0930', '1130', '1330', '1500']
      .map((t) => chartData.findIndex((d) => d.t === t))
      .filter((i) => i >= 0)
  }, [chartData])

  const { yMin, yMax, pctMin, pctMax } = useMemo(() => {
    const pre = data?.index?.pre_close || 0
    const prices = (data?.points || []).map((p) => p.price).filter((v) => Number.isFinite(v))
    if (!prices.length || !pre) return { yMin: 0, yMax: 1, pctMin: -1, pctMax: 1 }
    const rawMin = Math.min(pre, ...prices)
    const rawMax = Math.max(pre, ...prices)
    const pad = (rawMax - rawMin) * 0.15 || Math.max(1, pre * 0.001)
    const lo = rawMin - pad
    const hi = rawMax + pad
    return {
      yMin: lo, yMax: hi,
      pctMin: (lo / pre - 1) * 100, pctMax: (hi / pre - 1) * 100,
    }
  }, [data])

  const labels = useMemo(
    () => layoutLabels(data?.events || [], chartData, yMin, yMax, plotW),
    [data, chartData, yMin, yMax, plotW],
  )

  const idx = data?.index || {}
  const up = (idx.pct ?? 0) >= 0
  const priceCls = up ? 'stock-up' : 'stock-down'
  const news = data?.news || []
  const isRealtime = data?.data_mode === 'realtime'
  const displayDate = data?.trade_date || String(tradeDate || '').replace(/-/g, '')

  return (
    <div className="glass-card p-3 md:p-4">
      <div className="flex items-center justify-between mb-2">
        <h3 className="text-sm font-semibold flex items-center gap-2 text-gray-800">
          <Activity size={16} style={{ color: '#513CC8' }} /> 大盘异动
          {data && (
            <span className={`text-[10px] px-1.5 py-0.5 rounded font-normal ${isRealtime ? 'bg-red-50 text-red-500' : 'bg-gray-100 text-gray-500'}`}>
              {isRealtime ? '实时' : '收盘'}{data.as_of ? ` · ${data.as_of}` : ''}
            </span>
          )}
          {displayDate && <span className="text-[10px] text-gray-400 font-normal">({fmtDate(displayDate)})</span>}
        </h3>
        <RefreshButton loading={loading} onClick={() => setNonce((n) => n + 1)} />
      </div>

      {!data ? (
        <div className="h-[330px] flex items-center justify-center text-xs text-gray-400">
          {loading ? '加载中…' : '暂无分时数据'}
        </div>
      ) : (
        <>
          {/* 上证指数实时状态 */}
          <div className="flex items-baseline gap-2 px-1 mb-1">
            <span className="text-[13px] font-medium text-gray-700">{idx.name || '上证指数'}</span>
            <span className={`text-[22px] font-bold tabular-nums leading-none ${priceCls}`}>
              {Number(idx.price || 0).toFixed(2)}
            </span>
            <span className={`text-sm font-semibold tabular-nums ${priceCls}`}>
              {(idx.pct ?? 0) > 0 ? '+' : ''}{Number(idx.pct || 0).toFixed(2)}%
            </span>
          </div>

          {/* 分时走势 + 板块异动标签 + 量能柱 */}
          <div className="rounded-xl border border-gray-100 bg-[#FAFBFC] px-1 pt-1">
            <div className="relative" style={{ height: CHART_H }}>
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={chartData} margin={{ top: M_TOP, right: 0, left: 0, bottom: 0 }}>
                  <defs>
                    <linearGradient id="iaPriceFill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor={C_BLUE} stopOpacity={0.16} />
                      <stop offset="100%" stopColor={C_BLUE} stopOpacity={0.01} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid vertical={false} stroke="#EDF1F6" />
                  <XAxis dataKey="idx" type="number" domain={[0, Math.max(0, chartData.length - 1)]}
                    ticks={ticks} interval={0} tickFormatter={(i) => fmtHM(chartData[i]?.t)}
                    tick={{ fontSize: 10, fill: '#94A3B8' }} tickLine={false}
                    axisLine={{ stroke: '#E2E8F0' }} height={20} />
                  <YAxis yAxisId="price" orientation="left" width={AXIS_L} domain={[yMin, yMax]}
                    ticks={[yMin, (yMin + yMax) / 2, yMax]}
                    tickFormatter={(v) => Number(v).toFixed(2)}
                    tick={{ fontSize: 9, fill: '#94A3B8' }} tickLine={false} axisLine={false} />
                  <YAxis yAxisId="pct" orientation="right" width={AXIS_R} domain={[pctMin, pctMax]}
                    ticks={[pctMin, 0, pctMax]}
                    tickFormatter={(v) => `${v > 0 ? '+' : ''}${Number(v).toFixed(2)}%`}
                    tick={{ fontSize: 9, fill: '#94A3B8' }} tickLine={false} axisLine={false} />
                  <Tooltip
                    formatter={(v, n) => (n === 'price' ? [Number(v).toFixed(2), '上证指数'] : [fmtVol(v), '成交量'])}
                    labelFormatter={(i) => fmtHM(chartData[i]?.t)}
                    contentStyle={{ fontSize: 11, borderRadius: 8, border: '1px solid #E5E7EB' }}
                  />
                  <ReferenceLine yAxisId="price" y={idx.pre_close} stroke="#CBD5E1" strokeDasharray="3 3" />
                  <Area yAxisId="price" type="monotone" dataKey="price" stroke={C_BLUE} strokeWidth={1.5}
                    fill="url(#iaPriceFill)" dot={false} activeDot={{ r: 2.5 }} />
                </ComposedChart>
              </ResponsiveContainer>

              {/* 板块异动标签（绝对定位，避免与折线/刻度重叠） */}
              <div ref={plotRef} className="absolute pointer-events-none"
                style={{ left: AXIS_L, right: AXIS_R, top: M_TOP, height: PLOT_H }}>
                <svg className="absolute inset-0 overflow-visible" width="100%" height="100%">
                  {labels.map((l) => (
                    <g key={`${l.t}-${l.name}`}>
                      <line x1={l.ax} y1={l.ay} x2={l.left + l.w / 2} y2={l.top + l.h}
                        stroke={l.color} strokeWidth={0.7} strokeDasharray="2 2" opacity={0.45} />
                      <circle cx={l.ax} cy={l.ay} r={2.4} fill={l.color} stroke="#FFFFFF" strokeWidth={1} />
                    </g>
                  ))}
                </svg>
                {labels.map((l) => (
                  <span key={`${l.t}-${l.name}`}
                    className="absolute text-[10px] leading-none px-1.5 py-1 rounded-[3px] bg-white whitespace-nowrap shadow-sm"
                    style={{
                      left: l.left, top: l.top, color: l.color,
                      border: `1px solid ${l.color}`, borderColor: `${l.color}66`,
                    }}>
                    {l.name}
                  </span>
                ))}
              </div>
            </div>

            {/* 分时量能柱 */}
            <div style={{ height: VOL_H }}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={chartData} margin={{ top: 0, right: AXIS_R, left: 0, bottom: 0 }} barCategoryGap={0}>
                  <XAxis dataKey="idx" type="number" domain={[0, Math.max(0, chartData.length - 1)]} tick={false} height={2} axisLine={false} />
                  <YAxis width={AXIS_L} tick={false} axisLine={false} tickLine={false} />
                  <Bar dataKey="vol" barSize={3} isAnimationActive={false}>
                    {chartData.map((d) => <Cell key={d.idx} fill={d.vColor === C_UP ? 'rgba(239,68,68,0.75)' : 'rgba(34,197,94,0.75)'} />)}
                  </Bar>
                </BarChart>
              </ResponsiveContainer>
            </div>
          </div>

          {/* 异动详情 */}
          <div className="mt-3">
            <div className="flex items-center justify-between mb-2">
              <h4 className="text-[13px] font-semibold text-gray-800">异动详情</h4>
              <span className="text-[10px] text-gray-400">{fmtDate(displayDate)}</span>
            </div>
            <div className="relative max-h-[300px] overflow-y-auto pr-1">
              <div className="absolute left-[43px] top-0 bottom-0 w-px bg-gray-100" />
              {news.map((item, i) => {
                const color = item.tag === '利好' ? C_UP : item.tag === '利空' ? C_DOWN : '#513CC8'
                return (
                  <div key={`${item.time}-${i}`} className="relative flex gap-3">
                    <div className="w-[36px] shrink-0 text-right text-[10px] text-gray-400 leading-5 tabular-nums pt-0.5">{item.time}</div>
                    <div className="relative flex-1 min-w-0 pb-3">
                      <span className="absolute -left-[7px] top-[7px] w-1.5 h-1.5 rounded-full ring-2 ring-white" style={{ background: color }} />
                      <div className="flex items-start gap-2">
                        <p className="text-xs font-medium text-gray-800 flex-1 leading-5">{item.title}</p>
                        {item.url ? (
                          <a href={item.url} target="_blank" rel="noreferrer"
                            className="text-[10px] text-gray-400 hover:text-[#513CC8] shrink-0 leading-5">查看更多 &gt;</a>
                        ) : (
                          <span className="text-[10px] px-1 rounded shrink-0 leading-5" style={{ color, background: `${color}12` }}>{item.tag}</span>
                        )}
                      </div>
                      {item.summary && (
                        <div className="mt-1 rounded-md bg-[#F7F8FA] px-2.5 py-1.5 text-[11px] leading-relaxed text-gray-500">
                          <span className="text-gray-700">【{item.tag}】</span>{item.summary}
                        </div>
                      )}
                    </div>
                  </div>
                )
              })}
              {news.length === 0 && (
                <div className="pl-12 py-3 text-[11px] text-gray-400">暂无盘中异动</div>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  )
}
