// 打开着的弹窗（FormDialog / BaseDialog）按打开顺序排成一摞：Esc 只关最上面那个；
// 全部关掉才恢复页面滚动（弹窗里再开弹窗时，关掉里面那个不该放开外面的滚动锁）。
const stack: object[] = []

function sync() {
  document.documentElement.style.overflow = stack.length ? 'hidden' : ''
}

export function openDialog(token: object) {
  if (!stack.includes(token)) stack.push(token)
  sync()
}

export function closeDialog(token: object) {
  const i = stack.indexOf(token)
  if (i >= 0) stack.splice(i, 1)
  sync()
}

export function isTopDialog(token: object): boolean {
  return stack[stack.length - 1] === token
}
