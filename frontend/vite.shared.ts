import { createReadStream, statSync } from 'node:fs'
import path from 'node:path'
import type { Plugin } from 'vite'

// 管理后台（vite.config.ts）与用户通行证（vite.passport.config.ts）共用的构建设置。

// Nuxt UI 把自己排除在依赖预构建之外（它要经 Vite 解析 #imports），它引用的库因此不会被自动预构建：
// 开发时 reka-ui 等会按几百个源文件逐个请求。这里显式预构建（nested 写法从 @nuxt/ui 的位置解析）。
export const NUXT_UI_PREBUNDLE = [
  '@nuxt/ui > reka-ui',
  '@nuxt/ui > defu',
  '@nuxt/ui > ufo',
  '@nuxt/ui > ohash',
  '@nuxt/ui > tailwind-variants',
  '@nuxt/ui > scule',
  '@nuxt/ui > hookable',
  '@nuxt/ui > @iconify/vue',
  '@nuxt/ui > @internationalized/date',
  '@nuxt/ui > @floating-ui/dom',
  '@nuxt/ui > @tanstack/vue-virtual',
  '@nuxt/ui > vaul-vue',
  '@nuxt/ui > motion-v',
  '@nuxt/ui > embla-carousel-vue',
  '@nuxt/ui > colortranslator',
  '@nuxt/ui > @unhead/vue',
  '@nuxt/ui > @unhead/vue/client',
]

const GAME_ASSET_TYPES: Record<string, string> = {
  '.webp': 'image/webp',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.svg': 'image/svg+xml',
  '.json': 'application/json',
}

// 开发时的游戏素材：<base>games/<游戏>/<分组>/<名称>.<哈希>.webp 按请求直接从 dir 读文件。
// 和线上的区别只是素材在本地还是在对象存储：不把它当 Vite 的 publicDir（那样 dev server 启动时会遍历登记里面几千个文件），
// 启动时什么都不扫，重新导出素材后不用重启。
export function devGameAssets(dir: string): Plugin {
  const root = path.resolve(dir)
  return {
    name: 'momoko-dev-game-assets',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use(path.posix.join(server.config.base, 'games'), (req, res, next) => {
        const file = path.join(root, decodeURIComponent((req.url || '').split('?')[0] || ''))
        if (!file.startsWith(root + path.sep)) return next()
        let size: number
        try {
          const st = statSync(file)
          if (!st.isFile()) return next()
          size = st.size
        } catch {
          return next()
        }
        res.setHeader('Content-Type', GAME_ASSET_TYPES[path.extname(file).toLowerCase()] || 'application/octet-stream')
        res.setHeader('Content-Length', String(size))
        // 文件名带内容哈希
        res.setHeader('Cache-Control', 'public, max-age=31536000, immutable')
        createReadStream(file).pipe(res)
      })
    },
  }
}
