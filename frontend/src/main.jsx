import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './styles/index.css'

// PWA：注册 service worker（仅生产构建）。
// - updateViaCache: 'none' 让浏览器始终回源校验 sw.js，不再被 HTTP 缓存挡住
// - sw.js 内部 install 阶段直接 skipWaiting + claim，升级后用户下次打开就是新版本
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { scope: '/', updateViaCache: 'none' }).catch(() => {})
  })
}

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
)
