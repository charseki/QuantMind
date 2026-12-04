/* QuantMind service worker —— PWA 离线壳 + 静态资源缓存 + Web Push 接收
 *
 * 策略：
 *  - 导航请求（HTML）：network-first，断网/超时才回落到缓存的 index.html，保证升级后立即拿到新壳
 *  - /assets/ 带 hash 的构建产物：cache-first（内容不变，长缓存安全）
 *  - 图标/启动图/manifest：stale-while-revalidate
 *  - /api/ 一律不缓存（行情、登录态必须实时）
 *  - 新版本 install 即 skipWaiting + claim，用户升级网页后无需重新添加到主屏幕
 */
const VERSION = 'v1.0.0'
const SHELL_CACHE = `qm-shell-${VERSION}`
const STATIC_CACHE = `qm-static-${VERSION}`

const SHELL_ASSETS = [
  '/',
  '/index.html',
  '/manifest.webmanifest',
  '/favicon.svg',
  '/icons/icon-192.png',
  '/icons/icon-512.png',
  '/icons/apple-touch-icon.png'
]

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(SHELL_CACHE)
      .then((cache) => cache.addAll(SHELL_ASSETS))
      .catch(() => {})
      .then(() => self.skipWaiting())
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(
        keys.filter((k) => k !== SHELL_CACHE && k !== STATIC_CACHE).map((k) => caches.delete(k))
      ))
      .then(() => self.clients.claim())
  )
})

self.addEventListener('message', (event) => {
  if (event.data === 'SKIP_WAITING') self.skipWaiting()
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return

  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  if (url.pathname.startsWith('/api/')) return

  // HTML 导航：永远先回源，断网时用缓存壳
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          const copy = res.clone()
          caches.open(SHELL_CACHE).then((c) => c.put('/index.html', copy)).catch(() => {})
          return res
        })
        .catch(() => caches.match('/index.html').then((r) => r || caches.match('/')))
    )
    return
  }

  // 构建产物：cache-first
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith(
      caches.match(req).then((cached) => cached || fetch(req).then((res) => {
        if (res && res.ok) {
          const copy = res.clone()
          caches.open(STATIC_CACHE).then((c) => c.put(req, copy)).catch(() => {})
        }
        return res
      }))
    )
    return
  }

  // 图标 / 启动图 / manifest：stale-while-revalidate
  if (/^\/(icons|splash)\//.test(url.pathname) || url.pathname === '/manifest.webmanifest') {
    event.respondWith(
      caches.match(req).then((cached) => {
        const network = fetch(req).then((res) => {
          if (res && res.ok) {
            const copy = res.clone()
            caches.open(STATIC_CACHE).then((c) => c.put(req, copy)).catch(() => {})
          }
          return res
        }).catch(() => cached)
        return cached || network
      })
    )
  }
})

/* ---------------- Web Push（iOS 16.4+ 添加到主屏幕后可用） ---------------- */
self.addEventListener('push', (event) => {
  let payload = { title: 'QuantMind', body: '', url: '/' }
  try {
    if (event.data) payload = Object.assign(payload, event.data.json())
  } catch (e) {
    if (event.data) payload.body = event.data.text()
  }
  event.waitUntil(
    self.registration.showNotification(payload.title || 'QuantMind', {
      body: payload.body || '',
      icon: '/icons/icon-192.png',
      badge: '/icons/icon-192.png',
      data: { url: payload.url || '/' },
      tag: payload.tag || 'quantmind',
      renotify: false
    })
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = (event.notification.data && event.notification.data.url) || '/'
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((list) => {
      for (const client of list) {
        if ('focus' in client) return client.focus()
      }
      if (self.clients.openWindow) return self.clients.openWindow(target)
    })
  )
})
