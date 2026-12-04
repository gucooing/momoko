// GM 页面的地址（菜单、表格与其他页面跳到 GM 用）。

/** 玩家详情页：各游戏的玩家详情在 /game/gm/:serverId/<游戏>/players/:pid。 */
export const gmPlayerPath = (game: string, serverId: string, pid: string) =>
  `/game/gm/${encodeURIComponent(serverId)}/${encodeURIComponent(game)}/players/${encodeURIComponent(pid)}`
