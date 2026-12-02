import { useEffect, useRef } from 'react'

// 平台级「ESC 关闭」：栈式注册，后打开的先关闭（支持弹窗叠弹窗）。
// PC 浏览器键盘交互；移动端没有 ESC 键，自然不受影响。
//
// 用法：
//   useEscapeClose(() => setOpen(false), open)
// enabled=false 时不注册，弹窗关闭自动出栈。

const stack = []            // 当前打开的处理器 id，后进先出
const handlers = new Map()  // id -> 最新 handler（每次 render 更新，避免闭包过期）
let installed = false
let seq = 0

function onKeyDown(e) {
  if (e.key !== 'Escape' && e.keyCode !== 27) return
  const id = stack[stack.length - 1]
  if (id === undefined) return
  const fn = handlers.get(id)
  if (typeof fn !== 'function') return
  e.preventDefault()
  e.stopPropagation()
  fn()
}

export function useEscapeClose(handler, enabled = true) {
  const idRef = useRef(null)
  if (idRef.current === null) {
    seq += 1
    idRef.current = seq
  }
  handlers.set(idRef.current, handler)

  useEffect(() => {
    if (!enabled) return
    if (!installed) {
      window.addEventListener('keydown', onKeyDown, true)
      installed = true
    }
    const id = idRef.current
    stack.push(id)
    return () => {
      const i = stack.lastIndexOf(id)
      if (i >= 0) stack.splice(i, 1)
      handlers.delete(id)
    }
  }, [enabled])
}

export default useEscapeClose
