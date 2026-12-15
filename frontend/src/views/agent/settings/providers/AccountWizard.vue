<!-- 添加或修改第三方接口的向导：1 类型（建好后不能改）、2 配置（名称、地址、密钥、模型目录、主模型和快速模型）、
     3 代理（只有 Linux）、4 测试（用还没保存的设置发一条消息）。修改时按 id 读出来，从第 2 步开始，密钥留空表示不改。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="title"
    :width="780"
    :show-footer="false"
    @update:model-value="emit('close')"
  >
    <ol class="aw__steps" :aria-label="t('agentSettings.wizard.steps')">
      <li
        v-for="(s, i) in steps"
        :key="s"
        class="aw__step"
        :class="{ 'is-on': s === step, 'is-done': s < step }"
        :aria-current="s === step ? 'step' : undefined"
      >
        <span class="aw__num">{{ s < step ? '✓' : i + 1 }}</span
        >{{ t(`agentSettings.wizard.step${s}`) }}
        <span v-if="stepSub(s)" class="ag-muted">{{ stepSub(s) }}</span>
      </li>
    </ol>

    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>

    <!-- 1 类型 -->
    <div v-else-if="step === 1" role="radiogroup" :aria-label="t('agentSettings.wizard.step1')">
      <template v-for="g in vendorGroups" :key="g.key">
        <div v-if="g.vendors.length" class="aw__group">
          <span class="ag-field__label">{{ t(`agentSettings.wizard.groups.${g.key}`) }}</span>
          <div class="ag-options aw__types">
            <button
              v-for="v in g.vendors"
              :key="v.vendor"
              type="button"
              role="radio"
              class="ag-option"
              :aria-checked="draft.vendor === v.vendor"
              @click="pickVendor(v.vendor)"
            >
              <span class="ag-option__title aw__type"
                ><UIcon :name="vendorIcon(v.vendor)" class="aw__logo" />{{
                  t(`agentSettings.vendors.${v.vendor}`)
                }}</span
              >
            </button>
          </div>
        </div>
      </template>
    </div>

    <!-- 2 配置 -->
    <div v-else-if="step === 2" class="ag-form">
      <span class="ag-form__label">{{ t('agentSettings.wizard.type') }}</span>
      <span class="aw__static">
        <UIcon :name="vendorIcon(draft.vendor)" class="aw__logo" />{{
          t(`agentSettings.vendors.${draft.vendor}`)
        }}
        <span v-if="accountId" class="ag-muted">{{ t('agentSettings.wizard.typeFixed') }}</span>
      </span>

      <label class="ag-form__label" :for="`${uid}-name`">{{
        t('agentSettings.wizard.name')
      }}</label>
      <input
        :id="`${uid}-name`"
        v-model="draft.name"
        class="ag-input"
        :placeholder="t('agentSettings.wizard.namePlaceholder')"
        @input="error = ''"
        @keydown.enter="next"
      />

      <span class="ag-form__label">{{ t('agentSettings.wizard.url') }}</span>
      <div v-if="vendor?.baseUrl" class="aw__static ag-mono">
        {{ vendor.baseUrl }} <span class="ag-muted">{{ t('agentSettings.wizard.urlFixed') }}</span>
      </div>
      <div v-else>
        <input
          v-model="draft.baseUrl"
          class="ag-input ag-mono"
          :placeholder="t(`agentSettings.wizard.urlExample.${draft.vendor}`)"
          spellcheck="false"
          @input="onConnChanged"
        />
      </div>

      <label class="ag-form__label" :for="`${uid}-key`">API Key</label>
      <div>
        <div class="aw__inline">
          <input
            :id="`${uid}-key`"
            v-model="draft.apiKey"
            class="ag-input ag-mono"
            :type="showKey ? 'text' : 'password'"
            autocomplete="off"
            spellcheck="false"
            :placeholder="
              accountId ? t('agentSettings.wizard.keyKeep', { last4: keyLast4 }) : 'sk-…'
            "
            @input="onConnChanged"
          />
          <button
            type="button"
            class="ag-icon-btn"
            :aria-label="
              showKey ? t('agentSettings.wizard.hideKey') : t('agentSettings.wizard.showKey')
            "
            @click="showKey = !showKey"
          >
            <UIcon :name="showKey ? 'i-lucide-eye-off' : 'i-lucide-eye'" />
          </button>
        </div>
      </div>

      <span class="ag-form__label">{{ t('agentSettings.wizard.models') }}</span>
      <div>
        <div v-if="draft.models.length" class="aw__models">
          <div v-for="m in draft.models" :key="m.id" class="aw__model">
            <div class="aw__mhead">
              <span class="ag-mono ag-ellipsis">{{ m.id }}</span>
              <span class="ag-muted aw__msum">{{ summaryOf(m) }}</span>
              <span class="ag-grow" />
              <button type="button" class="ag-link" :aria-expanded="editing === m.id" @click="editing = editing === m.id ? '' : m.id">
                {{ editing === m.id ? t('agentSettings.wizard.doneModel') : t('agentSettings.wizard.editModel') }}
              </button>
              <button type="button" class="aw__x" :aria-label="t('agentSettings.wizard.removeModel', { model: m.id })" @click="removeModel(m.id)">
                <UIcon name="i-lucide-x" />
              </button>
            </div>
            <div v-if="editing === m.id" class="aw__medit">
              <label class="aw__limit">
                <span>{{ t('agentSettings.wizard.contextWindow') }}</span>
                <input :value="tokensText(m.contextWindow)" class="ag-input ag-mono" placeholder="1m" @change="(e) => setTokens(m, 'contextWindow', e)" />
              </label>
              <label class="aw__limit">
                <span>{{ t('agentSettings.wizard.maxOutput') }}</span>
                <input :value="tokensText(m.maxOutput)" class="ag-input ag-mono" placeholder="128k" @change="(e) => setTokens(m, 'maxOutput', e)" />
              </label>
              <div class="aw__levels">
                <div class="aw__lvhead">
                  <span>{{ t('agentSettings.wizard.levelName') }}</span>
                  <span>{{ t('agentSettings.wizard.levelValue') }}</span>
                </div>
                <div v-for="(lv, n) in m.levels" :key="n" class="aw__lv">
                  <input v-model="lv.name" class="ag-input" :aria-label="t('agentSettings.wizard.levelName')" />
                  <input v-model="lv.value" class="ag-input ag-mono" :aria-label="t('agentSettings.wizard.levelValue')" />
                  <button type="button" class="aw__x" :aria-label="t('agentSettings.wizard.removeLevel', { name: lv.name })" @click="m.levels.splice(n, 1)">
                    <UIcon name="i-lucide-x" />
                  </button>
                </div>
                <button type="button" class="ag-link aw__addlv" @click="m.levels.push({ name: '', value: '' })">
                  <UIcon name="i-lucide-plus" />{{ t('agentSettings.wizard.addLevel') }}
                </button>
              </div>
            </div>
          </div>
        </div>
        <span v-else class="ag-hint">{{ t('agentSettings.wizard.noModels') }}</span>
        <div class="aw__inline aw__addm">
          <input
            v-model="newModel"
            class="ag-input ag-mono"
            :placeholder="t('agentSettings.wizard.addModel')"
            @keydown.enter.prevent="addModel"
          />
          <button
            type="button"
            class="ag-btn ag-btn--sm"
            :disabled="wizard.fetching.value"
            @click="fetchModels"
          >
            <UIcon name="i-lucide-download" :class="{ 'ag-busy': wizard.fetching.value }" />
            {{
              wizard.fetching.value
                ? t('agentSettings.wizard.fetching')
                : t('agentSettings.wizard.fetch')
            }}
          </button>
        </div>
      </div>

      <template v-if="draft.models.length">
        <span class="ag-form__label">{{ t('agentSettings.wizard.mainModel') }}</span>
        <div>
          <div
            class="ag-seg ag-mono"
            role="group"
            :aria-label="t('agentSettings.wizard.mainModel')"
          >
            <button
              v-for="m in draft.models"
              :key="m.id"
              type="button"
              :aria-pressed="m.id === draft.model"
              @click="draft.model = m.id"
            >
              {{ m.id }}
            </button>
          </div>
        </div>
        <template v-if="servesAnthropic">
          <span class="ag-form__label">{{ t('agentSettings.wizard.fastModel') }}</span>
          <div>
            <div
              class="ag-seg ag-mono"
              role="group"
              :aria-label="t('agentSettings.wizard.fastModel')"
            >
              <button
                v-for="m in draft.models"
                :key="m.id"
                type="button"
                :aria-pressed="m.id === draft.fastModel"
                @click="draft.fastModel = m.id"
              >
                {{ m.id }}
              </button>
            </div>
          </div>
        </template>
      </template>
    </div>

    <!-- 3 代理 -->
    <ProxyEditor
      v-else-if="step === 3"
      v-model="draft.proxy"
      :testing="proxyTest.testing.value"
      :result="proxyTest.result.value"
      :sandbox-missing="sandbox.missing.value"
      @changed="onProxyChanged"
      @test="testProxy"
    />

    <!-- 4 测试 -->
    <div v-else-if="step === 4">
      <div class="aw__inline aw__send">
        <input
          v-model="message"
          class="ag-input"
          :aria-label="t('agentSettings.wizard.testMessage')"
          @keydown.enter="sendTest"
        />
        <button
          type="button"
          class="ag-btn ag-btn--primary"
          :disabled="wizard.sending.value"
          @click="sendTest"
        >
          {{
            wizard.sending.value
              ? t('agentSettings.wizard.sending')
              : t('agentSettings.wizard.send')
          }}
        </button>
      </div>
      <div v-for="r in wizard.replies.value" :key="r.protocol" class="ag-card aw__reply">
        <div class="ag-row">
          <div class="ag-row__line">
            <span class="ag-row__name">{{ t(`agentSettings.protocols.${r.protocol}`) }}</span>
            <span class="ag-tag" :class="r.error ? 'ag-tag--bad' : 'ag-tag--ok'">{{
              r.error ? t('agentSettings.wizard.failed') : t('agentSettings.wizard.ok')
            }}</span>
            <span v-if="!r.error" class="ag-muted ag-mono">{{
              t('agentSettings.wizard.replyMeta', {
                model: draft.model,
                in: r.inputTokens,
                out: r.outputTokens,
                ms: r.latencyMs,
              })
            }}</span>
          </div>
          <p class="ag-pre" :class="{ 'ag-error': r.error }">{{ r.error || r.reply }}</p>
        </div>
      </div>
    </div>

    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>

    <div class="aw__foot">
      <button type="button" class="ag-btn" @click="emit('close')">
        {{ t('agentSettings.common.cancel') }}
      </button>
      <span class="ag-grow" />
      <button v-if="step > firstStep" type="button" class="ag-btn" @click="back">
        {{ t('agentSettings.wizard.back') }}
      </button>
      <button v-if="step < 4" type="button" class="ag-btn ag-btn--primary" @click="next">
        {{ nextLabel }}
      </button>
      <button
        v-else
        type="button"
        :class="['ag-btn', testPassed ? 'ag-btn--primary' : '']"
        :disabled="saving"
        @click="save"
      >
        {{
          testPassed
            ? t('agentSettings.common.save')
            : tested
              ? t('agentSettings.wizard.saveAnyway')
              : t('agentSettings.wizard.saveUntested')
        }}
      </button>
    </div>

    <FormDialog
      v-if="picking"
      :model-value="true"
      :title="t('agentSettings.wizard.pickTitle')"
      :width="520"
      @update:model-value="picking = null"
      @confirm="applyPicked"
    >
      <input v-model="pickFilter" class="ag-input ag-mono aw__pfilter" :placeholder="t('agentSettings.wizard.pickFilter')" />
      <div class="aw__plist">
        <label v-for="m in shownPicks" :key="m" class="aw__pick">
          <input type="checkbox" :checked="picking.checked.has(m)" @change="togglePick(m)" />
          <span class="ag-mono ag-ellipsis">{{ m }}</span>
        </label>
        <p v-if="!shownPicks.length" class="ag-hint">{{ t('agentSettings.wizard.pickNone') }}</p>
      </div>
    </FormDialog>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import {
  AgentApiProtocol,
  AgentVendor,
  type Agent,
  type AgentAccount,
  type AgentAccountDraft,
  type AgentAccountModel,
} from '@/types/v1/agent_setting'
import ProxyEditor from '../common/ProxyEditor.vue'
import { compactTokens, parseTokens, tokensText } from '../common/tokens'
import { cleanProxy, emptyProxy, proxyValid, useProxyTest, useSandbox } from '../common/useSandbox'
import { vendorIcon } from '../../format'
import { useAccountWizard } from './useProviders'

defineOptions({ name: 'AccountWizard' })

const props = defineProps<{
  /** 修改哪个接口；空为添加 */
  accountId: string
  /** 配置好的 Agent（显示「给谁用」） */
  agents: Agent[]
  /** 已有的接口名称（添加 DeepSeek 时起名不重复） */
  names: string[]
}>()
const emit = defineEmits<{ close: []; saved: [account: AgentAccount, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const wizard = useAccountWizard()
const sandbox = useSandbox()
const proxyTest = useProxyTest()

const loading = ref(true)
const saving = ref(false)
const error = ref('')
const step = ref(props.accountId ? 2 : 1)
const firstStep = props.accountId ? 2 : 1
const showKey = ref(false)
const newModel = ref('')
const message = ref('hello')
const keyLast4 = ref('')
const draft = reactive({
  vendor: AgentVendor.AGENT_VENDOR_UNSPECIFIED as AgentVendor,
  name: '',
  baseUrl: '',
  apiKey: '',
  models: [] as AgentAccountModel[],
  model: '',
  fastModel: '',
  proxy: emptyProxy(),
})

onMounted(async () => {
  await Promise.all([wizard.loadVendors(), sandbox.load()])
  if (props.accountId) {
    const a = await wizard.detail(props.accountId)
    Object.assign(draft, {
      vendor: a.vendor,
      name: a.name,
      baseUrl: a.baseUrl,
      models: a.models.map((m) => ({ ...m, levels: m.levels.map((lv) => ({ ...lv })) })),
      model: a.model,
      fastModel: a.fastModel,
      proxy: { ...emptyProxy(), ...a.proxy },
    })
    keyLast4.value = a.apiKeyLast4
  }
  loading.value = false
})

const vendor = computed(() => wizard.vendors.value.find((v) => v.vendor === draft.vendor))
const servesAnthropic = computed(
  () => !!vendor.value?.protocols.includes(AgentApiProtocol.AGENT_API_PROTOCOL_ANTHROPIC),
)
// 没有代理（不是 Linux）时跳过第 3 步
const steps = computed(() => (sandbox.supported.value ? [1, 2, 3, 4] : [1, 2, 4]))

const title = computed(() =>
  props.accountId
    ? t('agentSettings.wizard.editTitle', { name: draft.name })
    : t('agentSettings.wizard.addTitle'),
)

// 通用接口（兼容某种协议，地址自己填）和官方接口（地址固定）
const vendorGroups = computed(() => [
  { key: 'generic', vendors: wizard.vendors.value.filter((v) => !v.baseUrl) },
  { key: 'official', vendors: wizard.vendors.value.filter((v) => v.baseUrl) },
])

const stepSub = (s: number) => {
  if (s === 1 && vendor.value) return t(`agentSettings.vendors.${draft.vendor}`)
  if (s === 4 && testPassed.value) return t('agentSettings.wizard.passed')
  return ''
}

const pickVendor = (v: AgentVendor) => {
  draft.vendor = v
  error.value = ''
  if (!draft.name && v === AgentVendor.AGENT_VENDOR_DEEPSEEK) {
    const base = t(`agentSettings.vendors.${v}`)
    let name = base
    for (let i = 2; props.names.includes(name); i++) name = `${base} ${i}`
    draft.name = name
  }
}

const onConnChanged = () => {
  error.value = ''
  wizard.clearTest()
}

const onProxyChanged = () => {
  error.value = ''
  proxyTest.clear()
  wizard.clearTest()
}

const toDraft = (): AgentAccountDraft => ({
  id: props.accountId,
  vendor: draft.vendor,
  baseUrl: draft.baseUrl.trim().replace(/\/+$/, ''),
  apiKey: draft.apiKey.trim(),
  proxy: cleanProxy(draft.proxy),
})

/** 新加的模型：没有推理等级（用 Agent 自己的），长度不设 */
const newEntry = (id: string): AgentAccountModel => ({ id, levels: [], contextWindow: 0, maxOutput: 0 })
const ids = () => draft.models.map((m) => m.id)

// 展开编辑的那个模型
const editing = ref('')

/** 一行里的简介：最长上下文、最长输出、几个推理等级 */
const summaryOf = (m: AgentAccountModel) =>
  [
    m.contextWindow > 0 ? t('agentSettings.wizard.contextShort', { n: compactTokens(m.contextWindow) }) : '',
    m.maxOutput > 0 ? t('agentSettings.wizard.outputShort', { n: compactTokens(m.maxOutput) }) : '',
    m.levels.length ? t('agentSettings.wizard.levelsShort', { n: m.levels.length }) : '',
  ]
    .filter(Boolean)
    .join(' · ')
// 长度（token 数）能写 1m、128k、1.5m 或者直接写数字；空为不设
const setTokens = (m: AgentAccountModel, field: 'contextWindow' | 'maxOutput', e: Event) => {
  const el = e.target as HTMLInputElement
  const n = parseTokens(el.value)
  if (n === null) {
    error.value = t('agentSettings.wizard.tokensInvalid', { value: el.value })
  } else {
    m[field] = n
    error.value = ''
  }
  el.value = tokensText(m[field])
}

const addModel = () => {
  const m = newModel.value.trim()
  if (!m) return
  if (ids().includes(m)) {
    error.value = t('agentSettings.wizard.modelExists', { model: m })
    return
  }
  draft.models.push(newEntry(m))
  newModel.value = ''
  fillModels()
}

const removeModel = (id: string) => {
  draft.models = draft.models.filter((x) => x.id !== id)
  fillModels()
}

// 主模型默认第一个，快速模型默认第二个（没有就和主模型一样）；被删了的换掉
const fillModels = () => {
  const list = ids()
  if (!list.includes(draft.model)) draft.model = list[0] ?? ''
  if (!list.includes(draft.fastModel)) draft.fastModel = list[1] ?? draft.model
}

const fetchModels = async () => {
  const d = toDraft()
  if ((!vendor.value?.baseUrl && !d.baseUrl) || (!d.apiKey && !props.accountId)) {
    error.value = vendor.value?.baseUrl
      ? t('agentSettings.wizard.fetchNeedKey')
      : t('agentSettings.wizard.fetchNeedBoth')
    return
  }
  const models = await wizard.fetchModels(d)
  pickFilter.value = ''
  picking.value = { all: [...new Set([...ids(), ...models])], checked: new Set(ids()) }
}

// 获取到的模型在弹窗里勾选，已添加的默认勾上；确定后按勾选的换掉模型目录（原有的顺序不变，新的排在后面）
const picking = ref<{ all: string[]; checked: Set<string> } | null>(null)
const pickFilter = ref('')
const shownPicks = computed(() => {
  const q = pickFilter.value.trim().toLowerCase()
  return (picking.value?.all ?? []).filter((m) => !q || m.toLowerCase().includes(q))
})
const togglePick = (m: string) => {
  const c = picking.value?.checked
  if (!c) return
  if (c.has(m)) c.delete(m)
  else c.add(m)
}
const applyPicked = () => {
  const p = picking.value
  if (!p) return
  // 原有的模型保留它的设置，新勾的从空设置开始
  draft.models = p.all.filter((id) => p.checked.has(id)).map((id) => draft.models.find((m) => m.id === id) ?? newEntry(id))
  picking.value = null
  fillModels()
}

const validateConfig = () => {
  if (!draft.name.trim()) return t('agentSettings.wizard.nameEmpty')
  if (props.names.includes(draft.name.trim()))
    return t('agentSettings.wizard.nameTaken', { name: draft.name.trim() })
  if (!vendor.value?.baseUrl) {
    if (!draft.baseUrl.trim()) return t('agentSettings.wizard.urlEmpty')
    if (!/^https?:\/\//.test(draft.baseUrl.trim())) return t('agentSettings.wizard.urlScheme')
  }
  if (!props.accountId && !draft.apiKey.trim()) return t('agentSettings.wizard.keyEmpty')
  if (!draft.models.length) return t('agentSettings.wizard.modelsEmpty')
  return ''
}

const nextLabel = computed(() => {
  if (step.value === 1) return t('agentSettings.wizard.next')
  const after = steps.value[steps.value.indexOf(step.value) + 1]
  return after === 3 ? t('agentSettings.wizard.nextProxy') : t('agentSettings.wizard.nextTest')
})

const next = () => {
  error.value = ''
  if (step.value === 1 && draft.vendor === AgentVendor.AGENT_VENDOR_UNSPECIFIED) {
    error.value = t('agentSettings.wizard.pickType')
    return
  }
  if (step.value === 2) {
    error.value = validateConfig()
    if (error.value) return
  }
  if (step.value === 3 && !proxyValid(draft.proxy)) {
    error.value = t('agentSettings.proxy.invalid')
    return
  }
  step.value = steps.value[steps.value.indexOf(step.value) + 1] ?? 4
}

const back = () => {
  error.value = ''
  step.value = steps.value[steps.value.indexOf(step.value) - 1] ?? firstStep
}

const testProxy = () => {
  const target = { vendor: draft.vendor, baseUrl: draft.baseUrl.trim() }
  void proxyTest.test(cleanProxy(draft.proxy), target)
}

const tested = computed(() => wizard.replies.value.length > 0)
const testPassed = computed(() => tested.value && wizard.replies.value.every((r) => !r.error))

const sendTest = async () => {
  if (!message.value.trim()) {
    error.value = t('agentSettings.wizard.messageEmpty')
    return
  }
  error.value = ''
  await wizard.sendTest(toDraft(), draft.model, message.value.trim())
}

const save = async () => {
  saving.value = true
  error.value = ''
  try {
    const d = toDraft()
    const account: AgentAccount = {
      id: props.accountId,
      name: draft.name.trim(),
      vendor: draft.vendor,
      baseUrl: d.baseUrl,
      apiKey: d.apiKey,
      apiKeyLast4: '',
      models: draft.models,
      model: draft.model,
      fastModel: servesAnthropic.value ? draft.fastModel : '',
      proxy: d.proxy,
      proxySummary: undefined,
      protocols: [],
      testedAt: undefined,
      testError: '',
      latencyMs: 0,
      balance: '',
      sessionCount: 0,
    }
    emit('saved', await wizard.save(account), !props.accountId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.aw__steps {
  display: flex;
  gap: 8px;
  margin: 0 0 16px;
  padding: 0;
  list-style: none;
}

.aw__step {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 12px;
  border-radius: 999px;
  font-size: 12.5px;
  color: var(--m-ink2);
  background: var(--m-s2);

  &.is-on {
    color: var(--m-p);
    font-weight: 600;
    background: var(--m-pSoft);
  }

  &.is-done .aw__num {
    color: var(--m-ok);
  }
}

.aw__group + .aw__group {
  margin-top: 14px;
}

.aw__types {
  grid-template-columns: 1fr 1fr;
  margin-top: 6px;
}

.aw__type {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.aw__logo {
  flex: none;
  font-size: 18px;
}

.aw__static {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 7px;
}

.aw__inline {
  display: flex;
  gap: 6px;
  align-items: center;
}

.aw__models {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--m-line);
  border-radius: 10px;
}

.aw__model + .aw__model {
  border-top: 1px solid var(--m-line);
}

.aw__mhead {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 38px;
  padding: 0 10px 0 12px;
}

.aw__msum {
  font-size: 12px;
}

.aw__medit {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
  padding: 4px 12px 12px;
}

.aw__limit {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  color: var(--m-ink2);

  .ag-input {
    width: 180px;
  }
}

.aw__levels {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
}

.aw__lvhead,
.aw__lv {
  display: grid;
  grid-template-columns: 180px 1fr 24px;
  gap: 6px;
  align-items: center;
}

.aw__lvhead {
  font-size: 12px;
  color: var(--m-ink2);
}

.aw__addlv {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
}

.aw__addm {
  margin-top: 8px;
}

.aw__pfilter {
  width: 100%;
  margin-bottom: 8px;
}

.aw__plist {
  display: flex;
  flex-direction: column;
  height: min(50vh, 420px);
  overflow-y: auto;
}

.aw__pick {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 0 8px;
  border-radius: 8px;
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }
}


.aw__x {
  display: inline-flex;
  margin-left: 2px;
  border: 0;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;
}

.aw__send {
  margin-top: 10px;
}

.aw__reply {
  margin-top: 10px;
}

.aw__foot {
  display: flex;
  gap: 8px;
  margin-top: 20px;
}
</style>
