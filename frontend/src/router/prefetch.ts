import { loadRouteLocation, type RouteLocationRaw } from 'vue-router'
import router from '@/router'
import { ensureRouteLocales } from '@/locales'
import { loadPageTab } from '@/config/pageGroups'

/**
 * 预取页面代码：用户还没点下去，就把目标页面要用的代码取回来——路由组件、分组页 ?tab= 指的子视图、页面专用文案。
 *
 * 只下载代码（文件名带内容哈希，浏览器长期缓存），不创建页面、不请求接口：点下去时页面照常新建、照常读最新数据，
 * 省掉的只是下载代码的等待。开了省流量的设备不预取。
 */
const started = new Set<string>()

const saveData = () => !!(navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData

export const prefetchPage = (to: RouteLocationRaw) => {
  if (saveData()) return
  let target
  try {
    target = router.resolve(to)
  } catch {
    return
  }
  // 菜单路由还没加上（未登录、权限没读到）时地址会落到 404，不取
  if (!target.matched.length || target.name === '404') return
  const key = `${target.path}?tab=${String(target.query.tab ?? '')}`
  if (started.has(key)) return
  started.add(key)
  Promise.all([loadRouteLocation(target), ensureRouteLocales(target.path), loadPageTab(target.path, target.query.tab)]).catch(
    // 网络失败：下次悬停再取
    () => started.delete(key),
  )
}
