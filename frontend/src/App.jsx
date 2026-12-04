import { useEffect, useState } from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { Toaster } from 'react-hot-toast'
import useStore from './store/useStore'
import { getProfile } from './services/api'
import LoginPage from './pages/LoginPage'
import MainLayout from './components/MainLayout'

// 启动时如果本地有 token，先校验一次再放行主界面。
// 不然过期 token 会让主界面挂载、并发十几条请求全部 401，再被强制跳回登录页，
// 用户看到的就是"打开先闪一下再回登录页"，并且容易和紧接着的登录动作抢 token。
function BootSplash() {
  return (
    <div className="h-screen w-screen flex items-center justify-center"
      style={{ background: 'linear-gradient(135deg, #F8F9FC 0%, #F0EDFA 40%, #E8E0FF 70%, #F8F9FC 100%)' }}>
      <div className="flex flex-col items-center gap-4">
        <div className="w-16 h-16 rounded-2xl flex items-center justify-center shadow-lg"
          style={{ background: '#513CC8', boxShadow: '0 8px 32px rgba(81,60,200,0.3)' }}>
          <svg width="34" height="34" viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg">
            <path d="M16 5C9.9 5 5 9.9 5 16s4.9 11 11 11c2.4 0 4.7-.8 6.5-2.1l2.6 2.6c.4.4 1.1.4 1.6 0 .4-.4.4-1.1 0-1.6l-2.6-2.6C25.2 21.5 27 18.9 27 16c0-6.1-4.9-11-11-11z" fill="none" stroke="white" strokeWidth="2.2"/>
            <path d="M18 10l-4 6.5h3l-1 5.5 4.5-7h-3l1-5z" fill="white"/>
          </svg>
        </div>
        <div className="text-sm" style={{ color: '#513CC8' }}>正在验证登录状态…</div>
      </div>
    </div>
  )
}

function App() {
  const { isAuthenticated } = useStore()
  const [checking, setChecking] = useState(() => !!localStorage.getItem('token'))

  useEffect(() => {
    if (!checking) return
    let alive = true
    // 校验失败时 401 拦截器会负责清理并跳转登录页，这里只需结束 loading
    getProfile().catch(() => {}).finally(() => { if (alive) setChecking(false) })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (checking) return <BootSplash />

  return (
    <BrowserRouter>
      <Toaster position="top-right" containerStyle={{ top: 'calc(env(safe-area-inset-top, 0px) + 16px)' }} toastOptions={{
        style: { background: '#FFFFFF', color: '#1A1A2E', border: '1px solid #E5E7EB', boxShadow: '0 10px 25px rgba(0,0,0,0.1)' }
      }} />
      <Routes>
        <Route path="/login" element={isAuthenticated ? <Navigate to="/" /> : <LoginPage />} />
        <Route path="/*" element={isAuthenticated ? <MainLayout /> : <Navigate to="/login" />} />
      </Routes>
    </BrowserRouter>
  )
}

export default App
