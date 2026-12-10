import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { setExpiredHandler, tokenStore } from '@passport/api/request'
import { useSessionStore } from '@passport/stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    /** 不需要登录 */
    public?: boolean
    /** 外壳导航里高亮哪一项 */
    nav?: string
    /** 手机上页面自带头部与导航（外壳不显示） */
    ownMobileChrome?: boolean
  }
}

// 通行证的页面：首页、账号与安全、消息、游戏与游戏空间、钱包、赞助；登录、注册与找回密码；邀请页（不用登录也能看，
// 登录或注册后接受）；客户端（启动器、APK）的浏览器授权页（要登录，没登录时先登录再回来，?code= 保留）。
export const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'login', component: () => import('@passport/views/auth/LoginView.vue'), meta: { public: true } },
  {
    path: '/register',
    name: 'register',
    component: () => import('@passport/views/auth/RegisterView.vue'),
    meta: { public: true },
  },
  { path: '/forgot', name: 'forgot', component: () => import('@passport/views/auth/ForgotView.vue'), meta: { public: true } },
  { path: '/authorize', name: 'authorize', component: () => import('@passport/views/auth/AuthorizeView.vue') },
  // 邀请链接；/invite（不带码，启动器会打开）回首页并弹出输入邀请码
  { path: '/invite', redirect: { path: '/', query: { invite: '1' } } },
  { path: '/invite/:code', name: 'invite', component: () => import('@passport/views/InviteView.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('@passport/layouts/PassportShell.vue'),
    children: [
      { path: '', name: 'home', component: () => import('@passport/views/HomeView.vue'), meta: { nav: 'home' } },
      {
        path: 'account',
        name: 'account',
        component: () => import('@passport/views/account/AccountView.vue'),
        meta: { nav: 'account' },
      },
      { path: 'messages', name: 'messages', component: () => import('@passport/views/MessagesView.vue'), meta: { nav: 'messages' } },
      { path: 'games', name: 'games', component: () => import('@passport/views/GamesView.vue'), meta: { nav: 'games' } },
      { path: 'wallet', name: 'wallet', component: () => import('@passport/views/wallet/WalletView.vue'), meta: { nav: 'wallet' } },
      { path: 'pay/:orderNo', name: 'pay', component: () => import('@passport/views/PayView.vue'), meta: { nav: 'wallet' } },
      { path: 'sponsor', name: 'sponsor', component: () => import('@passport/views/SponsorView.vue'), meta: { nav: 'sponsor' } },
      {
        path: 'games/:serverId',
        name: 'game',
        component: () => import('@passport/views/game/GameSpace.vue'),
        meta: { nav: 'games', ownMobileChrome: true },
      },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.VITE_STATIC_URL || '/'),
  routes,
  scrollBehavior: (to, from, saved) => {
    if (saved) return saved
    if (to.path === from.path) return false
    return { top: 0 }
  },
})

// 导航进行中时由守卫自己处理登录失效（带上目标地址跳登录页），不让失效回调改写跳转目标
let navigating = false

router.beforeEach(async (to) => {
  navigating = true
  const session = useSessionStore()
  const authed = !!tokenStore.access()
  if (to.meta.public) {
    if (authed && (to.name === 'login' || to.name === 'register')) return String(to.query.redirect || '/')
    return true
  }
  if (!authed) return { name: 'login', query: { redirect: to.fullPath } }
  if (!session.me) {
    try {
      await session.loadMe()
    } catch {
      if (!tokenStore.access()) return { name: 'login', query: { redirect: to.fullPath } }
    }
  }
  return true
})

router.afterEach(() => {
  navigating = false
})
router.onError(() => {
  navigating = false
})

setExpiredHandler(() => {
  const session = useSessionStore()
  session.clear()
  if (navigating) return
  const current = router.currentRoute.value
  if (!current.meta.public) void router.replace({ name: 'login', query: { redirect: current.fullPath } })
})

export default router
