import { useCallback, useEffect, useRef, useState } from 'react'

// 桌面端拖拽排序（v4，仅鼠标）
//
// 历史坑：
//  v1 HTML5 draggable —— 挂在含 <button>/<canvas> 的容器上，Chrome 不触发 dragstart。
//  v2/v3 pointerdown + setPointerCapture —— 只有按在"卡片/标签的空白处"能拖；
//     按在文字、按钮、K 线画布上时，Chrome 会先启动原生文字选择/原生拖拽，
//     触发 pointercancel 把指针事件链掐断 → 拖拽静默失效。
//                                （机主实测：只有选项卡头部空白区域能拖）
//  v4 改回 mouse 事件，并在 mousedown 里 e.preventDefault()：
//     · Chrome 里 preventDefault(mousedown) 不会吃掉 click（已验证），
//       所以卡片内按钮点击、选项卡切换都正常；
//     · 但能阻止文字选择/原生拖拽，事件链不再被打断，按在文字/画布/按钮上都能拖。
//  落点解析三级：精确命中 → 拖拽中最后命中 → 同容器内几何最近（松手在空隙也不丢）。
//
// 用法（桌面端）：
//   const { dragId, overId, begin } = useDragSort({ ids, onReorder })
//   <div data-sort-id={id} draggable={false} onMouseDown={begin(id)}>…</div>

export function useDragSort({ ids, onReorder, threshold = 5 }) {
  const [dragId, setDragId] = useState(null)
  const [overId, setOverId] = useState(null)
  const idsRef = useRef(ids)
  const cbRef = useRef(onReorder)
  idsRef.current = ids
  cbRef.current = onReorder
  const cleanupRef = useRef(null)

  useEffect(() => () => { cleanupRef.current && cleanupRef.current() }, [])

  const hitTest = (x, y) => {
    const el = document.elementFromPoint(x, y)
    if (!el || !el.closest) return ''
    const holder = el.closest('[data-sort-id]')
    return holder ? String(holder.getAttribute('data-sort-id')) : ''
  }

  const nearestIn = (scopeEl, x, y) => {
    if (!scopeEl || !scopeEl.querySelectorAll) return ''
    let best = ''
    let bestD = Infinity
    scopeEl.querySelectorAll('[data-sort-id]').forEach(node => {
      const r = node.getBoundingClientRect()
      if (r.width === 0 && r.height === 0) return
      const dx = Math.max(r.left - x, 0, x - r.right)
      const dy = Math.max(r.top - y, 0, y - r.bottom)
      const d = dx * dx + dy * dy
      if (d < bestD) { bestD = d; best = String(node.getAttribute('data-sort-id')) }
    })
    return best
  }

  const begin = useCallback((id, opts = {}) => (e) => {
    if (e.button !== 0) return
    // 阻止原生文字选择 / 原生拖拽（Chrome 下不会影响 click）
    e.preventDefault()
    if (opts.ignoreSelector && e.target.closest && e.target.closest(opts.ignoreSelector)) return
    const el = e.currentTarget
    const scopeEl = el.parentElement
    const startX = e.clientX
    const startY = e.clientY
    let moved = false
    let lastHit = ''

    const onMove = (ev) => {
      if (!moved) {
        if (Math.abs(ev.clientX - startX) + Math.abs(ev.clientY - startY) <= threshold) return
        moved = true
        setDragId(id)
        document.body.style.userSelect = 'none'
        document.body.style.cursor = 'grabbing'
      }
      const hit = hitTest(ev.clientX, ev.clientY)
      if (hit) lastHit = hit
      setOverId(hit || nearestIn(scopeEl, ev.clientX, ev.clientY))
    }

    const finish = (ev) => {
      document.removeEventListener('mousemove', onMove)
      document.removeEventListener('mouseup', finish)
      window.removeEventListener('blur', onBlur)
      document.body.style.userSelect = ''
      document.body.style.cursor = ''
      cleanupRef.current = null
      if (!moved) return
      const targetRaw = hitTest(ev.clientX, ev.clientY) || lastHit || nearestIn(scopeEl, ev.clientX, ev.clientY)
      setDragId(null)
      setOverId(null)
      if (!targetRaw) return
      const list = idsRef.current || []
      const from = list.findIndex(x => String(x) === String(id))
      const to = list.findIndex(x => String(x) === String(targetRaw))
      if (from < 0 || to < 0 || from === to) return
      const next = list.slice()
      const [m] = next.splice(from, 1)
      next.splice(to, 0, m)
      cbRef.current && cbRef.current(next)
    }

    const onBlur = () => finish({ clientX: startX, clientY: startY })

    document.addEventListener('mousemove', onMove)
    document.addEventListener('mouseup', finish)
    window.addEventListener('blur', onBlur)
    cleanupRef.current = () => {
      document.removeEventListener('mousemove', onMove)
      document.removeEventListener('mouseup', finish)
      window.removeEventListener('blur', onBlur)
      document.body.style.userSelect = ''
      document.body.style.cursor = ''
    }
  }, [threshold])

  return { dragId, overId, dragging: dragId !== null, begin }
}

export default useDragSort
