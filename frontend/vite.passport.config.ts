import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import ui from '@nuxt/ui/vite'
import { NUXT_UI_PREBUNDLE, devGameAssets } from './vite.shared'
import { manualChunksFor } from './vite.chunks'

/**
 * 用户通行证（玩家端）前端：和管理后台同一个工程，源码在 passport/，产物单独输出到 dist-passport/，
 * 由通行证 server（默认 :22634）单独提供。与管理后台共用设计令牌、src/games（游戏素材与类型）与
 * src/components/game；不引用管理后台的路由、store、文案与页面（src/components/ui 里依赖这些的组件不能用）。
 *
 * 游戏图片 public/games/ 只在开发时由 devGameAssets 按请求提供，打包时不复制。
 */
const here = (p: string) => fileURLToPath(new URL(p, import.meta.url))

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, here('.'), '')
  return {
    root: here('./passport'),
    envDir: here('.'),
    base: env.VITE_STATIC_URL || '/',
    publicDir: false,
    // 依赖预构建缓存与管理后台的 dev server 分开（共用一份时两边会互相判成过期、反复重新打包）
    cacheDir: here('./node_modules/.vite/passport'),
    plugins: [
      devGameAssets(here('./public/games')),
      vue(),
      tailwindcss(),
      ui({
        colorMode: false,
        ui: {
          colors: { primary: 'pink', neutral: 'slate' },
          button: { slots: { base: 'app-ui-btn rounded-(--app-radius-btn) font-medium' } },
          badge: { slots: { base: 'rounded-full font-medium' } },
        },
        autoImport: {
          imports: ['vue', 'vue-router', 'pinia'],
          dirs: [here('./passport/src/stores')],
          dts: here('./passport/auto-imports.d.ts'),
        },
        components: {
          dirs: [here('./src/components/game'), here('./passport/src/components')],
          dts: here('./passport/components.d.ts'),
        },
      }),
    ],
    optimizeDeps: {
      include: NUXT_UI_PREBUNDLE,
    },
    resolve: {
      alias: {
        '@': here('./src'),
        '@passport': here('./passport/src'),
      },
    },
    build: {
      outDir: here('./dist-passport'),
      emptyOutDir: true,
      rollupOptions: {
        output: {
          // 在外壳以外单独显示的页面：登录 / 注册 / 找回密码 / 客户端授权，邀请页
          manualChunks: manualChunksFor(['auth', 'views-InviteView']),
        },
      },
    },
    server: {
      host: '0.0.0.0',
      port: 3008,
      // 不监听构建产物与游戏素材（几千个文件）
      watch: { ignored: ['**/dist/**', '**/dist-passport/**', '**/dist-games/**', '**/public/games/**'] },
      // 同管理后台的 VITE_DEV_PROXY：设了 VITE_PASSPORT_DEV_PROXY（如 http://localhost:22634）时 /api 经这里转给通行证 server
      proxy: env.VITE_PASSPORT_DEV_PROXY ? { '/api': { target: env.VITE_PASSPORT_DEV_PROXY, ws: true } } : undefined,
    },
  }
})
