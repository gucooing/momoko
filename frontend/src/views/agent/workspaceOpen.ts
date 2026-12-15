// 在工作区页面里打开（设置弹窗里的「查看文件」、会话名）：不离开这个页面。由工作区页面提供；
// 单独的设置页不在工作区页面里（没有提供），用链接跳到工作区页面。工作区和设置都用，放在两边共用的地方。
import { inject, provide, type InjectionKey } from 'vue'

export interface WorkspaceOpen {
  /** 在 IDE 里看一个工作区的文件 */
  viewFiles: (projectId: string) => void
  /** 打开一个会话 */
  openThread: (threadId: string) => void
}

const KEY: InjectionKey<WorkspaceOpen> = Symbol('agentWorkspaceOpen')

export const provideWorkspaceOpen = (open: WorkspaceOpen) => provide(KEY, open)

/** 不在工作区页面里时为 null */
export const useWorkspaceOpen = () => inject(KEY, null)
