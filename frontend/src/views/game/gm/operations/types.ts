// GM 操作共用的类型。

/** 操作的对象：玩家 pid、显示名与头像（头像图片地址，没有为空）。 */
export interface GmTargetRef {
  pid: string
  name?: string
  avatar?: string
}
