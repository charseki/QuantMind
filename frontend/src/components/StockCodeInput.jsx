import { useCallback, useEffect, useRef, useState } from 'react'
import { searchStock } from '../services/api'

// 通用「股票代码 / 名称」输入框：
//   - 输入 6 位代码 → 精确校验，必须是在市股票
//   - 输入中文名 → 实时联想；完全同名可直接回车选中
//   - 选中后才回填 code 给父组件，未选中时父组件拿到空字符串（阻止无效查询）
//
// 用法：<StockCodeInput value={code} onChange={setCode} placeholder="..." />
export default function StockCodeInput({
  value = '',
  onChange,
  placeholder = '输入股票代码或名称',
  className = '',
  style,
  autoFocus = false,
  disabled = false,
  onEnter,
  onPick,
}) {
  const [text, setText] = useState(value || '')
  const [items, setItems] = useState([])
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [pickedName, setPickedName] = useState('')
  const boxRef = useRef(null)
  const timerRef = useRef(null)
  const seqRef = useRef(0)

  // 外部 value 变化（例如“快速添加”按钮）时同步显示
  useEffect(() => {
    if (value && value !== text && /^\d{6}$/.test(value)) {
      setText(value)
      setError('')
    }
    if (!value) {
      setPickedName('')
    }
  }, [value])

  const query = useCallback(async (kw) => {
    const seq = ++seqRef.current
    setLoading(true)
    try {
      const res = await searchStock({ q: kw })
      if (seq !== seqRef.current) return
      const list = res?.data?.items || []
      setItems(list)
      setActive(0)
      setOpen(list.length > 0)
      if (list.length === 0) setError('未找到匹配的股票')
      else setError('')
    } catch (e) {
      if (seq === seqRef.current) setError('查询失败，请稍后重试')
    } finally {
      if (seq === seqRef.current) setLoading(false)
    }
  }, [])

  const handleInput = (v) => {
    setText(v)
    setPickedName('')
    setError('')
    if (timerRef.current) clearTimeout(timerRef.current)
    if (!v.trim()) {
      setItems([])
      setOpen(false)
      onChange && onChange('')
      return
    }
    // 6 位代码立即精确校验
    if (/^\d{6}$/.test(v.trim())) {
      query(v.trim())
      return
    }
    timerRef.current = setTimeout(() => query(v.trim()), 250)
  }

  const pick = (item) => {
    setText(item.code)
    setPickedName(item.name)
    setOpen(false)
    setItems([])
    setError('')
    onChange && onChange(item.code)
    onPick && onPick(item)
  }

  // 回车：优先选中高亮项；否则尝试精确解析（代码/全名）
  const commit = async () => {
    const kw = text.trim()
    if (!kw) return
    if (open && items[active]) {
      pick(items[active])
      return
    }
    try {
      const res = await searchStock({ q: kw })
      const list = res?.data?.items || []
      const exact = list.find(i => i.code === kw || i.name === kw)
      if (exact) {
        pick(exact)
        onEnter && onEnter(exact.code)
        return
      }
      if (list.length > 0) {
        setItems(list)
        setOpen(true)
        setActive(0)
        setError('请从下拉列表中选择准确股票')
        return
      }
      setError('未找到匹配的股票')
      onChange && onChange('')
    } catch (e) {
      setError('校验失败，请稍后重试')
    }
  }

  const handleKey = (e) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (open) setActive(i => Math.min(i + 1, items.length - 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (open) setActive(i => Math.max(i - 1, 0))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (pickedName) { onEnter && onEnter(value); return }
      commit()
    } else if (e.key === 'Escape') {
      if (open) { e.stopPropagation(); setOpen(false) }
    }
  }

  return (
    <div className="relative" ref={boxRef}>
      <input
        type="text"
        value={text}
        disabled={disabled}
        autoFocus={autoFocus}
        onChange={e => handleInput(e.target.value)}
        onKeyDown={handleKey}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
        placeholder={placeholder}
        className={className}
        style={style}
        autoComplete="off"
      />
      {loading && (
        <span className="absolute right-2 top-1/2 -translate-y-1/2 text-[10px] text-gray-400">查询中…</span>
      )}
      {open && items.length > 0 && (
        <div className="absolute left-0 right-0 top-full mt-1 z-50 bg-white border border-gray-200 rounded-lg shadow-xl max-h-60 overflow-y-auto">
          {items.map((it, idx) => (
            <button
              type="button"
              key={it.code}
              onMouseDown={e => { e.preventDefault(); pick(it) }}
              onMouseEnter={() => setActive(idx)}
              className={`w-full px-3 py-1.5 text-left text-xs flex items-center justify-between transition ${idx === active ? 'bg-[#F0EDFA] text-[#513CC8]' : 'text-gray-700 hover:bg-gray-50'}`}
            >
              <span className="font-medium">{it.name}</span>
              <span className="text-gray-400 font-mono">{it.code}</span>
            </button>
          ))}
        </div>
      )}
      {error && !open && (
        <p className="absolute left-0 top-full mt-0.5 text-[10px] text-red-500 whitespace-nowrap">{error}</p>
      )}
      {pickedName && !error && (
        <p className="absolute left-0 top-full mt-0.5 text-[10px] text-gray-400 whitespace-nowrap">{pickedName}</p>
      )}
    </div>
  )
}
