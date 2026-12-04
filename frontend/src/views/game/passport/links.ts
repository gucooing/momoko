// 用户通行证后台的地址（其他页面跳过来用）。

/** 一个通行证账号的详情页。 */
export const passportUserPath = (id: string) => `/game/passport/users/${encodeURIComponent(id)}`

/** 一个游戏（服务器）的成员：「游戏」标签选好这个游戏。 */
export const passportGamePath = (serverId: string) => ({ path: '/game/passport', query: { tab: 'games', server: serverId } })

/** 邀请页链接：用户端对外地址（系统设置 · 常规）加邀请码；地址没设置时为空。 */
export const passportInviteLink = (passportUrl: string | undefined, code: string) =>
  passportUrl ? `${passportUrl}/invite/${encodeURIComponent(code)}` : ''
