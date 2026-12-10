// 用户通行证（玩家端）入口：独立的路由、store 与文案，和管理后台共用设计令牌与游戏素材（src/games）。
import '@fontsource-variable/outfit'
import '@/styles/index.css'
import '@/styles/design-tokens.css'
import '@/styles/theme-runtime.css'
import '@/games/gakumas/theme.css'
import '@/games/azurpromilia/theme.css'
import '@/games/overfield/theme.css'
import './styles.css'
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import uiPlugin from '@nuxt/ui/vue-plugin'
import logoUrl from '@/assets/logo.svg?url'
import App from './App.vue'
import router from './router'
import { i18n } from './locales'
import { useUiStore } from './stores/ui'
import { initSiteTheme } from './theme'

// 标签页图标：和管理后台同一个 Momoko 图标
const icon = document.createElement('link')
icon.rel = 'icon'
icon.type = 'image/svg+xml'
icon.href = logoUrl
document.head.appendChild(icon)

const app = createApp(App)
app.use(createPinia())
app.use(i18n)
app.use(router)
app.use(uiPlugin)
useUiStore().initScheme()
initSiteTheme()
document.documentElement.lang = i18n.global.locale.value
app.mount('#app')
