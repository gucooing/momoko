// 用户通行证后台的地址（其他页面跳过来用）。

/** 一个通行证账号的详情页。 */
export const passportUserPath = (id: string) => `/game/passport/users/${encodeURIComponent(id)}`

/** 一个游戏（服务器）的成员：「游戏」标签选好这个游戏。 */
export const passportGamePath = (serverId: string) => ({ path: '/game/passport', query: { tab: 'games', server: serverId } })
