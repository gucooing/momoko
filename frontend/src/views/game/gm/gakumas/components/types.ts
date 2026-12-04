// 学マス GM 组件的类型。

/** 一项奖励（与 MGP gift.send / mail.broadcast 的 rewards 相同；货币的 resourceId 为空串）。 */
export interface GmReward {
  resourceType: number
  resourceId: string
  quantity: number
}
