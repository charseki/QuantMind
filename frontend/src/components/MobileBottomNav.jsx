import useStore from '../store/useStore'
import { LayoutDashboard, TrendingUp, Star, Brain, Flame, Menu } from 'lucide-react'

// 底部导航只放最高频的 5 个页面；其余页面（游资打板 / 投资资讯 /
// 大师研判 / 隔夜套利 / 金策罗盘 / 大雄精选 / 系统管理…）统一收在「菜单」里，
// 点开与左侧侧边栏是同一个抽屉。移动端不再依赖顶栏的小汉堡按钮。
const navItems = [
  { key: 'dashboard', label: '看板', icon: LayoutDashboard },
  { key: 'realtime', label: '行情', icon: TrendingUp },
  { key: 'watchlist', label: '自选', icon: Star },
  { key: 'stock-decision', label: '决策', icon: Brain },
  { key: 'hot-list', label: '热榜', icon: Flame },
]

const navKeys = navItems.map(i => i.key)

export default function MobileBottomNav() {
  const { currentPage, setCurrentPage, toggleMobileMenu } = useStore()
  // 当前页不在底部 5 个 tab 里时，高亮「菜单」，让用户知道入口在哪
  const menuActive = !navKeys.includes(currentPage)

  return (
    <div className="md:hidden fixed bottom-0 left-0 right-0 z-40 bg-white/95 backdrop-blur-md border-t border-gray-200"
      style={{ paddingBottom: 'env(safe-area-inset-bottom, 0px)' }}>
      <div className="flex items-stretch px-1 py-1.5">
        {navItems.map(item => {
          const Icon = item.icon
          const active = currentPage === item.key
          return (
            <button
              key={item.key}
              onClick={() => setCurrentPage(item.key)}
              className={`relative flex-1 min-w-0 flex flex-col items-center justify-center py-1 rounded-lg transition-all
                ${active ? 'text-[#513CC8]' : 'text-gray-400 active:text-gray-600'}`}
            >
              <Icon size={20} strokeWidth={active ? 2.5 : 1.5} />
              <span className={`text-[10px] mt-0.5 leading-tight ${active ? 'font-semibold' : 'font-normal'}`}>
                {item.label}
              </span>
              {active && (
                <div className="absolute -bottom-0.5 w-5 h-0.5 rounded-full" style={{ background: '#513CC8' }} />
              )}
            </button>
          )
        })}

        <button
          onClick={toggleMobileMenu}
          className={`relative flex-1 min-w-0 flex flex-col items-center justify-center py-1 rounded-lg transition-all
            ${menuActive ? 'text-[#513CC8]' : 'text-gray-400 active:text-gray-600'}`}
        >
          <Menu size={20} strokeWidth={menuActive ? 2.5 : 1.5} />
          <span className={`text-[10px] mt-0.5 leading-tight ${menuActive ? 'font-semibold' : 'font-normal'}`}>
            菜单
          </span>
          {menuActive && (
            <div className="absolute -bottom-0.5 w-5 h-0.5 rounded-full" style={{ background: '#513CC8' }} />
          )}
        </button>
      </div>
    </div>
  )
}
