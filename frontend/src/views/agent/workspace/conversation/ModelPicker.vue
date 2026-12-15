<!-- 输入框里的模型按钮，照 Codex 桌面版：显示在用的模型和推理强度，用着更快的档位时前面有实心闪电。点开是一块小面板：
     上面一行左边是速度（官方账号是模型自己报的服务档位，第三方接口是 Agent 能交的全部档位、上游接不接受由它自己定；
     只有一档时是开关，几档时点开选），中间是推理强度和模型（点模型换账号和模型），右边恢复默认；
     下面是推理强度的滑块（能拖、能点、能用方向键），「持续」这一档在滑块右边单独一个按钮。档位越高颜色越亮：Max 带星点，
     Ultra 由蓝转紫，持续是满格的深紫；切到 Ultra、持续，打开 Ultracode 时副标题先提示一下额度消耗更快。
     最下面是 Ultracode 开关（Claude Code 的，和推理强度互不影响），在用的模型能开才显示；开着时按钮上也写着。
     没选的都按 Agent 自己设置里的显示。换账号时模型、推理强度、速度、Ultracode 一起回到这个账号的默认，和账号一起交出去。 -->
<template>
  <div ref="root" class="mp">
    <button type="button" class="mp__btn" :aria-expanded="open" :aria-label="t('agentWorkspace.composer.model')" @click="toggle">
      <UIcon v-if="activeTier" name="i-heroicons-bolt-solid" class="mp__zap" :title="activeTier.name" />
      <span v-if="activeTier && activeTier !== tiers[0]" class="mp__tier">{{ activeTier.name }}</span>
      <span class="ag-ellipsis">{{ modelLabel }}</span>
      <span v-if="effort" class="mp__level" :class="`is-${toneOf(effort)}`">{{ effortName(effort) }}</span>
      <span v-if="ultracodeOn" class="mp__level is-ultra">Ultracode</span>
    </button>

    <div v-if="open" class="mp__panel" :class="`is-${tone}`" role="dialog" :aria-label="t('agentWorkspace.composer.model')">
      <template v-if="view === 'main'">
        <div class="mp__head">
          <button
            v-if="tiers.length"
            type="button"
            class="mp__side"
            :class="{ 'is-on': activeTier }"
            :aria-pressed="tiers.length === 1 ? !!activeTier : undefined"
            :aria-expanded="tiers.length > 1 ? speedOpen : undefined"
            :aria-label="t('agentWorkspace.composer.fast')"
            :title="tierTitle(activeTier ?? tiers[0]!)"
            @click="onSpeed"
          >
            <UIcon :name="activeTier ? 'i-heroicons-bolt-solid' : 'i-heroicons-bolt'" />
          </button>
          <span v-else class="mp__side" />
          <div class="mp__title">
            <strong v-if="shown">{{ effortName(shown) }}</strong>
            <span v-if="flash" class="mp__flash">{{ t('agentWorkspace.composer.fasterUsage') }}</span>
            <button v-else type="button" class="mp__model" @click="view = 'models'">
              <span class="ag-ellipsis">{{ modelLabel }}</span><UIcon name="i-lucide-chevron-right" />
            </button>
          </div>
          <button
            v-if="customized"
            type="button"
            class="mp__side"
            :aria-label="t('agentWorkspace.composer.reset')"
            :title="t('agentWorkspace.composer.reset')"
            @click="reset"
          >
            <UIcon name="i-lucide-rotate-ccw" />
          </button>
          <span v-else class="mp__side" />
        </div>

        <div v-if="speedOpen" class="mp__speeds" role="menu" :aria-label="t('agentWorkspace.composer.fast')">
          <button type="button" role="menuitemradio" :aria-checked="!activeTier" class="mp__opt" @click="pickTier(STANDARD_TIER)">
            <span class="ag-grow">{{ t('agentWorkspace.composer.standardSpeed') }}</span><UIcon v-if="!activeTier" name="i-lucide-check" />
          </button>
          <button v-for="tr in tiers" :key="tr.id" type="button" role="menuitemradio" :aria-checked="activeTier === tr" class="mp__opt" :title="tierTitle(tr)" @click="pickTier(tr.id)">
            <span class="ag-grow ag-ellipsis">{{ tr.name }}<span v-if="tr.description" class="ag-muted"> · {{ tr.description }}</span></span>
            <UIcon v-if="activeTier === tr" name="i-lucide-check" />
          </button>
        </div>

        <div v-if="levels.length || hasPersistent" class="mp__levels">
          <div
            v-if="levels.length"
            ref="track"
            class="mp__track"
            role="slider"
            tabindex="0"
            :aria-label="t('agentWorkspace.composer.effort')"
            :aria-valuemin="0"
            :aria-valuemax="levels.length - 1"
            :aria-valuenow="Math.max(at, 0)"
            :aria-valuetext="shown ? effortName(shown) : undefined"
            @pointerdown="onDown"
            @pointermove="onMove"
            @pointerup="onUp"
            @pointercancel="dragAt = null"
            @keydown="onKey"
          >
            <div v-if="fill" class="mp__fill" :style="{ width: fill }">
              <span v-for="s in stars" :key="s.left" class="mp__star" :style="s.style" />
            </div>
            <span v-for="(e, i) in levels" :key="e" class="mp__dot" :class="{ 'is-passed': persistentOn || i < pos }" :style="{ left: spot(i) }" />
            <span v-if="!persistentOn && pos >= 0" class="mp__knob" :class="{ 'is-drag': dragAt !== null }" :style="{ left: spot(pos) }" />
          </div>
          <button
            v-if="hasPersistent"
            type="button"
            class="mp__forever"
            :class="{ 'is-on': persistentOn }"
            :aria-pressed="persistentOn"
            :aria-label="effortName(PERSISTENT)"
            :title="effortName(PERSISTENT)"
            @click="pickEffort(PERSISTENT)"
          >
            <UIcon name="i-lucide-infinity" />
          </button>
        </div>

        <button v-if="canUltracode" type="button" role="switch" class="mp__ultracode" :aria-checked="ultracodeOn" @click="toggleUltracode">
          <span class="mp__ultratext">
            <span>Ultracode</span>
            <span class="mp__ultradesc">{{ t('agentWorkspace.composer.ultracodeDesc') }}</span>
          </span>
          <span class="mp__switch" />
        </button>
      </template>

      <template v-else>
        <div class="mp__bar">
          <button type="button" class="mp__side" :aria-label="t('agentWorkspace.composer.back')" :title="t('agentWorkspace.composer.back')" @click="view = 'main'">
            <UIcon name="i-lucide-chevron-left" />
          </button>
          <span>{{ t('agentWorkspace.composer.pickModel') }}</span>
        </div>
        <div class="mp__list" role="menu">
          <template v-if="localOk || accountsFor.length">
            <div class="mp__group">{{ t('agentWorkspace.composer.account') }}</div>
            <button v-if="localOk" type="button" role="menuitemradio" :aria-checked="!account" class="mp__opt" @click="setAccount('')">
              <span class="ag-grow">{{ t('agentWorkspace.composer.local') }}</span><UIcon v-if="!account" name="i-lucide-check" />
            </button>
            <button v-for="a in accountsFor" :key="a.id" type="button" role="menuitemradio" :aria-checked="account === a.id" class="mp__opt" @click="setAccount(a.id)">
              <span class="ag-grow ag-ellipsis">{{ a.name }}</span><UIcon v-if="account === a.id" name="i-lucide-check" />
            </button>
          </template>
          <div class="mp__group">{{ t('agentWorkspace.composer.model') }}</div>
          <button type="button" role="menuitemradio" :aria-checked="!options.model" class="mp__opt" @click="pickModel('')">
            <span class="ag-grow ag-ellipsis">{{ defaultLabel }}</span><UIcon v-if="!options.model" name="i-lucide-check" />
          </button>
          <button v-for="m in models" :key="m.id" type="button" role="menuitemradio" :aria-checked="options.model === m.id" class="mp__opt" @click="pickModel(m.id)">
            <span class="ag-grow ag-ellipsis">{{ m.name || m.id }}</span><UIcon v-if="options.model === m.id" name="i-lucide-check" />
          </button>
          <button type="button" class="mp__opt mp__link" @click="openSettings('providers')">{{ t('agentWorkspace.composer.manageProviders') }}</button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import {
  AgentLoginState,
  type AgentAccountChoice,
  type AgentChoice,
  type AgentModel,
  type AgentOptions,
  type AgentServiceTier,
} from '@/types/v1/agent_setting'
import { useOpenSettings } from '../useWorkspace'

defineOptions({ name: 'ModelPicker' })

const props = defineProps<{
  agent: AgentChoice
  accounts: AgentAccountChoice[]
  account: string
  options: AgentOptions
}>()
/** 账号和选项一起交出去：换账号时选项里的模型、推理强度、速度、Ultracode 已经回到默认 */
const emit = defineEmits<{ choose: [account: string, options: AgentOptions] }>()

const { t } = useI18n()
const openSettings = useOpenSettings()

/** 「持续」：一直做到完成的那一档，不在滑块上，单独一个按钮 */
const PERSISTENT = 'persistent'
/** 速度开关关掉时交给 Agent 的档位：标准速度 */
const STANDARD_TIER = 'default'
/** 滑块上圆钮的直径；两头各留半个，各档的点和圆钮中心对齐 */
const KNOB = 26

const open = ref(false)
const view = ref<'main' | 'models'>('main')
const root = ref<HTMLElement>()
onClickOutside(root, () => (open.value = false))
const toggle = () => {
  open.value = !open.value
  view.value = 'main'
  speedOpen.value = false
}

// —— 账号和模型 ——
const localOk = computed(() => props.agent.loginState === AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN)
const accountsFor = computed(() =>
  props.accounts.filter((a) => props.agent.capabilities?.protocols.some((p) => a.protocols.includes(p))),
)
const accountChoice = computed(() => props.accounts.find((a) => a.id === props.account))
/** Agent 自己设置里的模型、推理强度、速度（用官方账号、又没选时就是它们） */
const configured = computed(() => (accountChoice.value ? undefined : props.agent.configured))
const models = computed<AgentModel[]>(() =>
  accountChoice.value
    ? accountChoice.value.models.map((m) => ({
        id: m.id,
        name: m.id,
        efforts: m.levels.map((lv) => lv.name),
        defaultEffort: '',
        serviceTiers: [],
        resolved: '',
        ultracode: canUltracodeOn(m.id),
      }))
    : props.agent.models,
)
/** 在用的模型：选了的，否则第三方接口的主模型，或者 Agent 自己设置里的 */
const currentModel = computed(() => props.options.model || accountChoice.value?.model || configured.value?.model || '')
/** Agent 报过这个模型（第三方接口的模型按完整名字找，Agent 列的可能是别名），并且能开 Ultracode */
const canUltracodeOn = (id: string) => props.agent.models.some((m) => m.ultracode && (m.id === id || m.resolved === id))
const modelInfo = computed(() => models.value.find((m) => m.id === currentModel.value))
// 显示名：第三方接口的模型目录里只有 id，Agent 给同一个模型报过显示名的用它的
const nameOf = (id: string) =>
  [...models.value, ...props.agent.models].find((m) => m.id === id && m.name && m.name !== id)?.name || id
const modelLabel = computed(() => (currentModel.value ? nameOf(currentModel.value) : t('agentWorkspace.composer.defaultModel')))
/** 「默认」那一项：第三方接口是它的主模型，官方账号是 Agent 自己设置里的 */
const defaultLabel = computed(() => {
  const id = accountChoice.value?.model || configured.value?.model
  return id ? t('agentWorkspace.composer.defaultOf', { name: nameOf(id) }) : t('agentWorkspace.composer.defaultModel')
})

const choose = (patch: Partial<AgentOptions>) => emit('choose', props.account, { ...props.options, ...patch })
const setAccount = (id: string) => {
  open.value = false
  if (id !== props.account) emit('choose', id, { ...props.options, model: '', effort: '', serviceTier: '', ultracode: false })
}
const pickModel = (id: string) => {
  view.value = 'main'
  if (id !== props.options.model) choose({ model: id, effort: '', ultracode: false })
}

// —— 推理强度 ——
// 能选的：模型自己报的；不知道是哪个模型时（Agent 没报默认模型、第三方接口没设等级）用 Agent 报的全部
const efforts = computed(() => {
  if (modelInfo.value?.efforts.length) return modelInfo.value.efforts
  if (modelInfo.value && !accountChoice.value) return []
  return [...new Set(props.agent.models.flatMap((m) => m.efforts))]
})
const levels = computed(() => efforts.value.filter((e) => e !== PERSISTENT))
const hasPersistent = computed(() => efforts.value.includes(PERSISTENT))
/** 在用的推理强度：选了的，否则 Agent 自己设置里的，再否则这个模型的默认（第三方接口没选的由 Agent 自己定，不显示） */
const effort = computed(() => {
  if (props.options.effort) return props.options.effort
  if (accountChoice.value) return ''
  return configured.value?.effort || modelInfo.value?.defaultEffort || ''
})
const persistentOn = computed(() => effort.value === PERSISTENT)
const at = computed(() => levels.value.indexOf(effort.value))

// 拖动：圆钮跟着指针走，松手时落到最近的一档；标题跟着显示经过的那一档
const track = ref<HTMLElement>()
const dragAt = ref<number | null>(null)
const fracOf = (e: PointerEvent) => {
  const r = track.value!.getBoundingClientRect()
  return Math.min(1, Math.max(0, (e.clientX - r.left - KNOB / 2) / (r.width - KNOB)))
}
const last = computed(() => Math.max(levels.value.length - 1, 1))
const nearest = (f: number) => Math.round(f * last.value)
/** 圆钮的位置（档位，拖动时可以是小数） */
const pos = computed(() => (dragAt.value !== null ? dragAt.value * last.value : at.value))
/** 标题上显示的那一档 */
const shown = computed(() => (dragAt.value !== null ? levels.value[nearest(dragAt.value)] : effort.value))
const spot = (i: number) => `calc(${KNOB / 2}px + (100% - ${KNOB}px) * ${levels.value.length > 1 ? i / last.value : 0})`
const fill = computed(() => {
  if (persistentOn.value && dragAt.value === null) return '100%'
  if (pos.value < 0) return ''
  return `calc(${KNOB}px + (100% - ${KNOB}px) * ${levels.value.length > 1 ? pos.value / last.value : 0})`
})
const onDown = (e: PointerEvent) => {
  if (e.button !== 0) return
  track.value?.setPointerCapture(e.pointerId)
  dragAt.value = fracOf(e)
}
const onMove = (e: PointerEvent) => {
  if (dragAt.value !== null) dragAt.value = fracOf(e)
}
const onUp = () => {
  if (dragAt.value === null) return
  const level = levels.value[nearest(dragAt.value)]
  dragAt.value = null
  if (level) pickEffort(level)
}
const onKey = (e: KeyboardEvent) => {
  const n = levels.value.length
  const i = Math.max(at.value, 0)
  const to = { ArrowLeft: i - 1, ArrowDown: i - 1, ArrowRight: i + 1, ArrowUp: i + 1, Home: 0, End: n - 1 }[e.key]
  if (to === undefined) return
  e.preventDefault()
  const level = levels.value[Math.min(n - 1, Math.max(0, to))]
  if (level) pickEffort(level)
}

// 切到 Ultra、持续，打开 Ultracode 时副标题先提示额度消耗更快，过一会儿换回模型
const flash = ref(false)
let flashTimer: ReturnType<typeof setTimeout> | undefined
onBeforeUnmount(() => clearTimeout(flashTimer))
const flashUsage = () => {
  flash.value = true
  clearTimeout(flashTimer)
  flashTimer = setTimeout(() => (flash.value = false), 1600)
}
const pickEffort = (e: string) => {
  if (e === effort.value) return
  choose({ effort: e })
  if (toneOf(e) === 'ultra' || e === PERSISTENT) flashUsage()
}

// —— Ultracode ——
/** 在用的模型能开；不知道在用哪个模型时（Agent 没报默认模型），有能开的就给开 */
const canUltracode = computed(() =>
  currentModel.value ? !!modelInfo.value?.ultracode : props.agent.models.some((m) => m.ultracode),
)
const ultracodeOn = computed(() => canUltracode.value && props.options.ultracode)
const toggleUltracode = () => {
  const on = !ultracodeOn.value
  choose({ ultracode: on })
  if (on) flashUsage()
}

// Agent 报的强度值：认识的用中文名，不认识的照原样
const EFFORT_NAMES = ['minimal', 'low', 'medium', 'high', 'xhigh', 'max', 'ultra', PERSISTENT]
const effortName = (e: string) => (EFFORT_NAMES.includes(e) ? t(`agentWorkspace.composer.efforts.${e}`) : e)

/** 档位的色调：Max 带星点，Ultra 由蓝转紫，持续是深紫 */
const toneOf = (e: string) => (e === 'max' ? 'max' : e === 'ultra' ? 'ultra' : e === PERSISTENT ? 'persistent' : 'base')
const tone = computed(() => (shown.value ? toneOf(shown.value) : 'base'))
// 星点：位置固定（看起来随机），Max 稀一些
const STAR_SPOTS = [
  [6, 30], [13, 68], [19, 42], [26, 20], [31, 74], [37, 52], [44, 28], [50, 62], [56, 38], [61, 78], [67, 24], [72, 56],
  [78, 34], [83, 70], [88, 46], [93, 26], [9, 52], [23, 58], [47, 76], [64, 46],
] as const
const stars = computed(() => {
  const n = tone.value === 'max' ? 8 : tone.value === 'base' ? 0 : STAR_SPOTS.length
  return STAR_SPOTS.slice(0, n).map(([left, top], i) => ({
    left,
    style: { left: `${left}%`, top: `${top}%`, animationDelay: `${(i * 0.37) % 2.4}s` },
  }))
})

// —— 速度 ——
/** 能选的更快档位：官方账号是这个模型报的服务档位；第三方接口是 Agent 能交的全部档位（上游接不接受由它自己定） */
const tiers = computed<AgentServiceTier[]>(() =>
  accountChoice.value
    ? (props.agent.capabilities?.serviceTiers ?? []).map((id) => ({ id, name: tierName(id), description: tierDescription(id) }))
    : (modelInfo.value?.serviceTiers ?? []),
)
/** 在用的档位：选了的，否则 Agent 自己设置里的（Codex 设置里写 fast 就是 priority）；标准速度为空 */
const activeTier = computed(() => {
  const id = props.options.serviceTier || props.agent.configured?.serviceTier || ''
  return tiers.value.find((tr) => tr.id === (id === 'fast' ? 'priority' : id))
})
// 第三方接口的档位只有 id，名字和说明按文案（认不出的照 id）
const KNOWN_TIERS = ['priority', 'flex']
const tierName = (id: string) => (KNOWN_TIERS.includes(id) ? t(`agentWorkspace.composer.tiers.${id}.name`) : id)
const tierDescription = (id: string) => (KNOWN_TIERS.includes(id) ? t(`agentWorkspace.composer.tiers.${id}.desc`) : '')
const tierTitle = (tr: { name: string; description: string }) => (tr.description ? `${tr.name} · ${tr.description}` : tr.name)
/** 几档时点闪电展开选；一档时直接开关 */
const speedOpen = ref(false)
const onSpeed = () => {
  if (tiers.value.length > 1) speedOpen.value = !speedOpen.value
  else pickTier(activeTier.value ? STANDARD_TIER : tiers.value[0]!.id)
}
const pickTier = (id: string) => {
  speedOpen.value = false
  choose({ serviceTier: id })
}

const customized = computed(() => !!props.options.effort || !!props.options.serviceTier || ultracodeOn.value)
const reset = () => choose({ effort: '', serviceTier: '', ultracode: false })
</script>

<style scoped lang="scss">
// 档位的颜色都从主色来：紫是主色转一段色相，深紫再压暗。圆钮、星点用浅色：浅色主题是主色上的字色（白），
// 深色主题里那个是深色，换成正文色（浅）
.mp {
  --mp-blue: var(--m-p);
  --mp-violet: oklch(from var(--m-p) calc(l + 0.04) c calc(h + 48));
  --mp-deep: oklch(from var(--m-p) calc(l * 0.48) c calc(h + 42));
  --mp-light: var(--m-pOn);

  position: relative;
  flex: 0 1 auto;
  min-width: 0;
}

html.dark .mp {
  --mp-light: var(--m-ink);
}

.mp__btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: min(280px, 100%);
  height: 28px;
  padding: 0 10px;
  border: 0;
  border-radius: 14px;
  font-size: 12.5px;
  color: var(--m-ink);
  cursor: pointer;
  background: var(--m-s2);

  &:hover {
    background: var(--m-line);
  }
}

// 窄的时候模型名先省略，推理强度和闪电留着
.mp__btn > .ag-ellipsis {
  min-width: 0;
}

.mp__zap {
  flex: none;
  font-size: 13px;
}

.mp__tier {
  flex: none;
  font-size: 11.5px;
  color: var(--m-ink2);
}

.mp__speeds {
  display: flex;
  flex-direction: column;
  margin-top: 8px;
  padding: 4px;
  border-radius: 10px;
  background: var(--m-s2);

  .mp__opt:hover {
    background: var(--m-s);
  }
}

.mp__level {
  flex: none;
  color: var(--m-ink2);

  &.is-ultra,
  &.is-persistent {
    color: var(--mp-violet);
  }
}

.mp__panel {
  --mp-tone: var(--mp-blue);

  position: absolute;
  right: 0;
  bottom: calc(100% + 8px);
  z-index: 30;
  width: 258px;
  padding: 10px 12px 12px;
  border: 1px solid var(--m-line);
  border-radius: 16px;
  background: var(--m-s);
  box-shadow: 0 12px 32px rgb(0 0 0 / 18%);

  &.is-ultra,
  &.is-persistent {
    --mp-tone: var(--mp-violet);
  }
}

.mp__head {
  display: flex;
  align-items: flex-start;
  gap: 4px;
}

.mp__side {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 7px;
  font-size: 14px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
    background: var(--m-s2);
  }

  &.is-on {
    color: var(--mp-tone);
  }
}

span.mp__side {
  cursor: default;
}

.mp__title {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  align-items: center;
  gap: 1px;

  strong {
    font-size: 14px;
    font-weight: 600;
    line-height: 20px;
    color: var(--mp-tone);
  }
}

.mp__model {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  max-width: 100%;
  padding: 0 2px;
  border: 0;
  border-radius: 5px;
  font-size: 12px;
  line-height: 18px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
  }
}

.mp__flash {
  font-size: 12px;
  line-height: 18px;
  color: var(--mp-violet);
  animation: mp-flash 1.6s ease both;
}

.mp__levels {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}

// 滑块：圆角轨道，每一档一个小点；选中的那一档之前填上颜色，白色圆钮比轨道略大
.mp__track {
  position: relative;
  flex: 1;
  height: 22px;
  border-radius: 11px;
  cursor: pointer;
  touch-action: none;
  user-select: none;
  background: var(--m-s2);

  &:focus-visible {
    outline: 2px solid var(--m-p);
    outline-offset: 2px;
  }
}

.mp__fill {
  position: absolute;
  inset: 0 auto 0 0;
  overflow: hidden;
  border-radius: 11px;
  background: var(--mp-blue);
  pointer-events: none;

  .is-ultra & {
    background: linear-gradient(90deg, var(--mp-blue), var(--mp-violet));
    box-shadow: 0 0 12px color-mix(in srgb, var(--mp-violet) 45%, transparent);
  }

  .is-persistent & {
    background: linear-gradient(90deg, var(--mp-deep), var(--mp-violet));
    box-shadow: 0 0 12px color-mix(in srgb, var(--mp-violet) 45%, transparent);
  }
}

.mp__star {
  position: absolute;
  width: 2px;
  height: 2px;
  border-radius: 50%;
  background: var(--mp-light);
  box-shadow: 0 0 3px var(--mp-light);
  animation: mp-twinkle 2.4s ease-in-out infinite;
}

.mp__dot {
  position: absolute;
  top: 50%;
  width: 3px;
  height: 3px;
  border-radius: 50%;
  background: var(--m-ink2);
  opacity: 0.55;
  pointer-events: none;
  transform: translate(-50%, -50%);

  &.is-passed {
    background: var(--mp-light);
    opacity: 0.5;
  }
}

.mp__knob {
  position: absolute;
  top: 50%;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background: var(--mp-light);
  box-shadow: 0 1px 5px rgb(0 0 0 / 34%);
  pointer-events: none;
  transform: translate(-50%, -50%);
  transition: left 0.08s ease-out;

  &.is-drag {
    transition: none;
  }
}

.mp__forever {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  font-size: 15px;
  color: var(--m-ink2);
  cursor: pointer;
  background: var(--m-s2);

  &:hover {
    color: var(--m-ink);
  }

  &.is-on {
    color: var(--mp-violet);
    background: var(--mp-light);
  }
}

.mp__ultracode {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  margin-top: 10px;
  padding: 8px 0 0;
  border: 0;
  border-top: 1px solid var(--m-line);
  text-align: left;
  font-size: 12.5px;
  color: var(--m-ink);
  cursor: pointer;
  background: none;
}

.mp__ultratext {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 1px;
}

.mp__ultradesc {
  font-size: 11.5px;
  line-height: 16px;
  color: var(--m-ink2);
}

.mp__switch {
  position: relative;
  flex: none;
  width: 30px;
  height: 18px;
  border-radius: 9px;
  background: var(--m-line);
  transition: background 0.15s ease;

  &::after {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    content: '';
    background: var(--mp-light);
    box-shadow: 0 1px 3px rgb(0 0 0 / 30%);
    transition: transform 0.15s ease;
  }

  [aria-checked='true'] > & {
    background: var(--mp-violet);

    &::after {
      transform: translateX(12px);
    }
  }
}

.mp__bar {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 2px;
  font-size: 12.5px;
  font-weight: 600;
}

.mp__list {
  display: flex;
  flex-direction: column;
  max-height: 300px;
  overflow-y: auto;
}

.mp__group {
  margin: 6px 6px 2px;
  font-size: 11px;
  color: var(--m-ink2);
}

.mp__opt {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  text-align: left;
  font-size: 12.5px;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }

  &[aria-checked='true'] {
    font-weight: 600;
    color: var(--m-p);
  }
}

.mp__link {
  color: var(--m-p);
}

@keyframes mp-twinkle {
  0%,
  100% {
    opacity: 0.25;
    transform: translateX(0);
  }

  50% {
    opacity: 1;
    transform: translateX(6px);
  }
}

@keyframes mp-flash {
  0% {
    opacity: 0;
    transform: translateY(2px);
  }

  15%,
  80% {
    opacity: 1;
    transform: none;
  }

  100% {
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .mp__star,
  .mp__flash {
    animation: none;
  }

  .mp__knob,
  .mp__switch,
  .mp__switch::after {
    transition: none;
  }
}
</style>
