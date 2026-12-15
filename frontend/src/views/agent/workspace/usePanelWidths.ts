// 工作区页面里几栏的宽度（左边栏、侧边栏、活动面板），拖动调整；在页面里换会话时留着，离开页面就没了。由工作区页面提供。
import { inject, provide, reactive, type InjectionKey } from 'vue'

export interface PanelWidths {
  sidebar: number
  side: number
  activity: number
}

export const PANEL_LIMITS: Record<keyof PanelWidths, { min: number; max: number }> = {
  sidebar: { min: 200, max: 480 },
  side: { min: 280, max: 900 },
  activity: { min: 260, max: 600 },
}

const KEY: InjectionKey<PanelWidths> = Symbol('agentPanelWidths')

export const providePanelWidths = () => {
  const widths = reactive<PanelWidths>({ sidebar: 264, side: 360, activity: 320 })
  provide(KEY, widths)
  return widths
}

export const usePanelWidths = (): PanelWidths => {
  const widths = inject(KEY)
  if (!widths) throw new Error('usePanelWidths outside the Agent workspace')
  return widths
}
