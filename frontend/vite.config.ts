import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import AppLoading from 'vite-plugin-app-loading'
import ui from '@nuxt/ui/vite'
import { NUXT_UI_PREBUNDLE, devGameAssets } from './vite.shared'

// Normalize to forward slashes so Windows + pnpm paths match reliably.
const nm = (id: string) => id.replace(/\\/g, '/')

// Match a package root under node_modules (handles pnpm: .../node_modules/<pkg>/...).
const isPkg = (id: string, pkg: string) => {
  const p = nm(id)
  return p.includes(`/node_modules/${pkg}/`)
}

/**
 * manualChunks 注意事项：
 * - Vue 3 本体拆成 vue + @vue/* 多个包；只把 `vue` 放进 vendor-vue、@vue/*
 *   落进其它 chunk 会形成 vendor-vue ↔ vendor-misc 环，浏览器 TDZ：
 *   `Cannot access 'Kt' before initialization`。
 * - vendor-vue 只放「不会再依赖外部 vendor」的核心：vue / @vue/* / vue-router /
 *   pinia / vue-demi / vue-i18n / @intlify。
 * - 不要把 @vueuse 塞进 vendor-vue：@vueuse/motion 依赖 popmotion 等，
 *   会再次形成 vendor-vue → vendor-misc → vendor-vue 环。
 * - 重型、边界清晰的库单独拆；其余进 vendor-misc。
 */
const resolveManualChunks = (id: string) => {
  // Vite / Rollup 注入的运行时辅助（动态导入的预加载 __vitePreload、CommonJS 互操作）单独成块：
  // 否则 Rollup 会把它们并进第一个用到的 vendor 块（曾经是 4 MB 的 vendor-monaco），
  // 每个页面为了这几行辅助代码都得先下载整个 monaco。
  if (id.includes('vite/preload-helper') || id.includes('commonjsHelpers')) return 'vendor-runtime'

  if (!nm(id).includes('/node_modules/')) return undefined

  // —— Vue 运行时核心：必须同 chunk，且内部不得再依赖其它 vendor chunk ——
  if (
    isPkg(id, 'vue') ||
    isPkg(id, '@vue') || // @vue/runtime-core | reactivity | shared | ...
    isPkg(id, 'vue-router') ||
    isPkg(id, 'pinia') ||
    isPkg(id, 'vue-demi') ||
    isPkg(id, 'vue-i18n') ||
    isPkg(id, '@intlify')
  ) {
    return 'vendor-vue'
  }

  if (isPkg(id, '@heroicons/vue')) {
    const p = nm(id)
    if (p.includes('/24/solid/')) return 'vendor-hero-solid'
    return 'vendor-hero-outline'
  }

  if (isPkg(id, 'echarts') || isPkg(id, 'vue-echarts')) {
    return 'vendor-echarts'
  }

  if (isPkg(id, 'zrender')) {
    return 'vendor-zrender'
  }

  if (isPkg(id, 'xlsx')) {
    return 'vendor-xlsx'
  }

  if (isPkg(id, 'lottie-web')) {
    return 'vendor-lottie'
  }

  // Monaco / xterm 较大且与入口解耦，单独拆，避免撑爆 vendor-misc
  if (isPkg(id, 'monaco-editor') || isPkg(id, '@guolao/vue-monaco-editor') || isPkg(id, '@monaco-editor')) {
    return 'vendor-monaco'
  }

  if (isPkg(id, '@xterm') || isPkg(id, 'xterm')) {
    return 'vendor-xterm'
  }

  if (
    isPkg(id, 'axios') ||
    isPkg(id, 'dayjs') ||
    isPkg(id, '@bufbuild') ||
    isPkg(id, 'nprogress') ||
    isPkg(id, 'platform')
  ) {
    return 'vendor-utils'
  }

  return 'vendor-misc'
}

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')

  return {
    base: env.VITE_STATIC_URL || '/',
    // public/ 里只有游戏素材：开发时由 devGameAssets 按请求提供，打包时由 scripts/pack-games.mjs 单独打包到 dist-games/
    publicDir: false,
    // 依赖预构建缓存与用户通行证的 dev server 分开（共用一份时两边会互相判成过期、反复重新打包）
    cacheDir: fileURLToPath(new URL('./node_modules/.vite/admin', import.meta.url)),
    plugins: [
      devGameAssets(fileURLToPath(new URL('./public/games', import.meta.url))),
      vue(),
      tailwindcss(),
      // Nuxt UI v4（Reka UI + Tailwind v4）。colorMode:false —— 明暗仍由 themeStore 的 useDark() 独占 .dark。
      // Nuxt UI 只允许单个 unplugin-auto-import / unplugin-vue-components 实例，
      // 故把项目原有配置并入这里（defu 合并：数组与 Nuxt UI 默认项拼接，二者共存）。
      // ElementPlusResolver 已移除（EP 已卸载）。
      ui({
        colorMode: false,
        // 实际色值由 design-tokens.css 的 data-palette 覆盖 --ui-primary 等（六套可自选配色）；
        // 这里的 primary/neutral 仅作为 Nuxt UI 生成色阶的兜底。按钮/徽标统一全圆角药丸。
        ui: {
          colors: { primary: 'pink', neutral: 'slate' },
          // 按钮圆角跟随主题「按钮形状」（--app-radius-btn，默认全圆角）；app-ui-btn 供主题的组件尺寸（按钮缩放）识别
          button: { slots: { base: 'app-ui-btn rounded-(--app-radius-btn) font-medium' } },
          badge: { slots: { base: 'rounded-full font-medium' } },
        },
        autoImport: {
          imports: ['vue', 'vue-router', 'pinia', { '@/utils/feedback': ['feedback', 'useFeedback'] }],
          dirs: ['src/stores', 'src/stores/**'],
        },
        components: {
          dirs: ['src/components'], // src/components 下组件自动全局注册（PascalCase）
        },
      }),
      AppLoading(),
    ],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    // 依赖预构建只从管理后台自己的入口扫描：默认会扫描根目录下所有 .html，
    // 会把用户通行证的 passport/index.html（它的 @passport 别名只在 vite.passport.config.ts 里）也扫进来。
    optimizeDeps: {
      entries: ['index.html'],
      include: NUXT_UI_PREBUNDLE,
    },
    build: {
      rollupOptions: {
        output: {
          manualChunks: resolveManualChunks,
        },
      },
    },
    server: {
      host: '0.0.0.0',
      port: 3007,
      // 不监听构建产物与游戏素材（几千个文件）
      watch: { ignored: ['**/dist/**', '**/dist-passport/**', '**/dist-games/**', '**/public/games/**'] },
      open: true,
      // 设了 VITE_DEV_PROXY（后端地址，如 http://localhost:22633）时，/api 经这个 dev server 转给后端（含 WebSocket）：
      // 配合 VITE_API_BASE_URL="/api/v1"，别的机器只要能访问这个端口就能用，不用另外开放后端端口，也没有跨域。
      // 不改 Host（和页面同源），后端的同源校验照常通过。
      proxy: env.VITE_DEV_PROXY ? { '/api': { target: env.VITE_DEV_PROXY, ws: true } } : undefined,
    },
  }
})
