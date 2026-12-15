/**
 * name: route name should stay unique.
 * meta.tab: true puts the page in the tab bar (pages inside the shell; the setup page for a new game server stays out).
 * meta.title / meta.titleKey: page name (titleKey is an i18n key and wins); also shown in the theme editor.
 * meta.theme: false hides the page from the theme editor (error pages, the editor itself, setup wizard).
 * meta.siteTheme: true marks a visitor page that uses the site default theme (login).
 * Every other page (static or from menus) is listed in the theme editor automatically, see theme/pages.ts.
 */
import type { RouteComponent } from 'vue-router'

// 游戏页面的子路由（服务器详情、玩家详情…）：视图文件按需加载，文件不存在时落到 404 视图（同 menuToRoute）。
const gameViews = import.meta.glob('@/views/game/**/index.vue')
const gameView = (path: string) =>
  (gameViews[`/src/views/game/${path}/index.vue`] || (() => import('@/views/exception/404/index.vue'))) as RouteComponent
export const staticRoutes = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/login/index.vue'),
    meta: { titleKey: 'theme.routes.login', siteTheme: true },
  },
  {
    path: '/initialize',
    name: 'initialize',
    component: () => import('@/views/initialize/index.vue'),
    meta: { theme: false },
  },
  {
    path: '/public/share/:token',
    name: 'PublicShare',
    component: () => import('@/views/public/share/index.vue'),
    meta: { public: true, titleKey: 'theme.routes.publicShare' },
  },
  {
    path: '/public/iqcheck/:slug',
    name: 'PublicIQCheck',
    component: () => import('@/views/public/iqcheck/index.vue'),
    meta: { public: true, titleKey: 'theme.routes.publicIqcheck' },
  },
  {
    path: '/oidc/authorize',
    name: 'OIDCAuthorize',
    component: () => import('@/views/public/oidc/authorize/index.vue'),
    meta: { authOnly: true, titleKey: 'theme.routes.oidcAuthorize' },
  },
  {
    // Agent 工作区的独立整页（无外壳）：菜单里的工作区页（在外壳里）点「在新标签页打开」打开它，页面和那里是同一个
    path: '/agent/workspace/standalone',
    name: 'AgentWorkspaceStandalone',
    component: () => import('@/views/agent/workspace/index.vue'),
    meta: { titleKey: 'theme.routes.agentWorkspace', theme: false, standalone: true },
  },
  {
    // 在线主题编辑器：独立全屏页（无外壳），id 为「我的主题」id 或 new（从当前外观新建）
    path: '/profile/theme/editor/:id',
    name: 'ThemeEditor',
    component: () => import('@/views/theme-editor/index.vue'),
    meta: { title: '主题编辑器', theme: false },
  },
  {
    path: '/',
    name: 'layout',
    component: () => import('@/layouts/index.vue'),
    children: [
      {
        path: '/profile',
        name: 'ProfileView',
        component: () => import('@/views/profile/index.vue'),
        meta: { title: '个人中心', titleKey: 'theme.routes.profile', icon: 'HOutline:UserCircleIcon', tab: true },
      },
      {
        path: '/openssh/management',
        name: 'OpensshManagementView',
        component: () => import('@/views/openssh/management/index.vue'),
        meta: { title: 'SSH 管理', titleKey: 'theme.routes.sshManage', icon: 'HOutline:ServerIcon', tab: true },
      },
      {
        path: '/openssh/terminal',
        name: 'OpensshTerminalView',
        component: () => import('@/views/openssh/terminal/index.vue'),
        meta: { title: 'SSH 终端', titleKey: 'theme.routes.sshTerminal', icon: 'HOutline:CommandLineIcon', tab: true, fullBleed: true },
      },
      {
        // 接入游戏服务器（选择游戏与接入方式）
        path: '/game/servers/new',
        name: 'GameServerNewView',
        component: gameView('servers/new'),
        meta: { title: '接入游戏服务器', titleKey: 'theme.routes.gameServerNew', icon: 'HOutline:ServerStackIcon' },
      },
      {
        // 游戏服务器详情：概览 / 控制台 / 专用设置 / 更新 / 文件 / 日志 / 接入设置，?tab= 切换
        path: '/game/servers/:id',
        name: 'GameServerDetailView',
        component: gameView('servers/detail'),
        meta: { title: '游戏服务器', titleKey: 'theme.routes.gameServerDetail', icon: 'HOutline:ServerStackIcon', tab: true },
      },
      {
        // GM 运营（带服务器）：与菜单 /game/gm 是同一个页面
        path: '/game/gm/:serverId',
        name: 'GameGmServerView',
        component: gameView('gm'),
        meta: { title: 'GM 运营', titleKey: 'theme.routes.gameGm', icon: 'HOutline:SparklesIcon', tab: true },
      },
      {
        // 蓝色星原玩家详情：/game/gm/:serverId/azurpromilia/players/:pid?tab=…
        path: '/game/gm/:serverId/azurpromilia/players/:pid',
        name: 'GameGmAzurPlayerView',
        component: gameView('gm/azurpromilia/player'),
        meta: { title: '玩家详情', titleKey: 'theme.routes.gameGmPlayer', icon: 'HOutline:UserIcon', tab: true },
      },
      {
        // 开放空间玩家详情：/game/gm/:serverId/overfield/players/:pid?tab=…
        path: '/game/gm/:serverId/overfield/players/:pid',
        name: 'GameGmOverfieldPlayerView',
        component: gameView('gm/overfield/player'),
        meta: { title: '玩家详情', titleKey: 'theme.routes.gameGmPlayer', icon: 'HOutline:UserIcon', tab: true },
      },
      {
        // 通行证账号详情：账号信息与操作、能玩的服务器、登录设备、最近登录
        path: '/game/passport/users/:id',
        name: 'GamePassportUserView',
        component: gameView('passport/user'),
        meta: { title: '通行证账号', titleKey: 'theme.routes.gamePassportUser', icon: 'HOutline:IdentificationIcon', tab: true },
      },
      {
        // 学マス 玩家详情：/game/gm/:serverId/gakumas/players/:pid?tab=…
        path: '/game/gm/:serverId/gakumas/players/:pid',
        name: 'GameGmGakumasPlayerView',
        component: gameView('gm/gakumas/player'),
        meta: { title: '玩家详情', titleKey: 'theme.routes.gameGmPlayer', icon: 'HOutline:UserIcon', tab: true },
      },
      {
        // 应用详情：控制台 / 文件 / 配置 在同一页，?tab= 切换
        path: '/instance/app/:instanceId',
        name: 'InstanceAppView',
        component: () => import('@/views/instance/console/index.vue'),
        meta: { title: '应用详情', titleKey: 'theme.routes.appDetail', icon: 'HOutline:CommandLineIcon', tab: true, fullBleed: true },
      },
    ],
  },
  // 403 / 404 是无外壳的独立错误页（菜单指向的视图文件缺失时，menuToRoute 仍会把 404 视图放进外壳里兜底）
  {
    path: '/exception/403',
    name: '403',
    component: () => import('@/views/exception/403/index.vue'),
    meta: { title: '403', theme: false },
  },
  {
    path: '/:pathMatch(.*)*',
    name: '404',
    component: () => import('@/views/exception/404/index.vue'),
    meta: { title: '404', theme: false },
  },
]
