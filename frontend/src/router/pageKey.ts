/**
 * 一个地址属于哪个页面。
 *
 * 页内参数不算换页：?tab=（页内标签，见 config/pageGroups.ts）、?view=（标签里的子页，如 GM 运营「操作与日志」、
 * Agent 工作区的 IDE）、Agent 工作区的 ?session=（当前会话）和 ?workspace=（选中的工作区）。只改这些参数时页面不重新创建，
 * 标签栏也还是同一个标签；路径或其他参数变了就是另一个页面。
 */
const IN_PAGE_PARAMS = ['tab', 'view', 'session', 'workspace']

export const pageKeyOf = (fullPath: string) => {
  const [pathAndQuery = '', hash = ''] = fullPath.split('#')
  const [path = '', query = ''] = pathAndQuery.split('?')
  const params = new URLSearchParams(query)
  for (const key of IN_PAGE_PARAMS) params.delete(key)
  const rest = params.toString()
  return `${path}${rest ? `?${rest}` : ''}${hash ? `#${hash}` : ''}`
}
