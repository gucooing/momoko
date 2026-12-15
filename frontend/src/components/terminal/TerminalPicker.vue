<!-- 新建终端时选开哪种：本机能开的终端（shell:use；服务器按现在的环境找出来的几种 shell，比如 Windows PowerShell、
     Command Prompt、Git Bash、WSL，默认的那种标出来）和 SSH 主机（ssh:manage）。打开时才读；悬浮终端和 Agent 工作区共用。
     在单独打开的整页里（Agent 工作区整页），「管理主机」在新标签页打开，不离开这个整页。 -->
<template>
  <div class="tpk" role="menu" :aria-label="t('terminalPicker.title')">
    <template v-if="canShell">
      <div class="tpk__label">{{ t('terminalPicker.local') }}</div>
      <button v-for="s in shells" :key="s.id" type="button" class="tpk__item" role="menuitem" :title="s.path" @click="emit('shell', s)">
        <UIcon name="i-lucide-square-terminal" />
        <span class="tpk__name">{{ s.name }}</span>
        <span v-if="s.isDefault" class="tpk__sub">{{ t('terminalPicker.default') }}</span>
      </button>
      <div v-if="loadingShells" class="tpk__note">{{ t('terminalPicker.loading') }}</div>
      <div v-else-if="!shells.length" class="tpk__note">{{ t('terminalPicker.noShells') }}</div>
    </template>
    <template v-if="canSsh">
      <div v-if="canShell" class="tpk__sep" />
      <div class="tpk__label">{{ t('terminalPicker.sshHosts') }}</div>
      <div class="tpk__list">
        <button
          v-for="h in hosts"
          :key="h.id"
          type="button"
          class="tpk__item"
          role="menuitem"
          :title="`${h.username}@${h.host}:${h.port}`"
          @click="emit('ssh', h)"
        >
          <UIcon name="i-lucide-server" />
          <span class="tpk__name">{{ h.name }}</span>
          <span class="tpk__sub tpk__mono">{{ h.username }}@{{ h.host }}</span>
        </button>
      </div>
      <div v-if="loadingHosts" class="tpk__note">{{ t('terminalPicker.loading') }}</div>
      <div v-else-if="!hosts.length" class="tpk__note">{{ t('terminalPicker.noHosts') }}</div>
      <RouterLink to="/openssh/management" class="tpk__item" role="menuitem" :target="standalone ? '_blank' : undefined" @click="emit('done')">
        <UIcon name="i-lucide-settings-2" />
        <span class="tpk__name">{{ t('terminalPicker.manageHosts') }}</span>
      </RouterLink>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { getSshHosts } from '@/api/openssh'
import { listTerminalShells } from '@/api/terminal'
import { PERM } from '@/config/permission'
import type { SSHHostInfo } from '@/types/v1/openssh'
import type { TerminalShell } from '@/types/v1/terminal'

defineOptions({ name: 'TerminalPicker' })

const emit = defineEmits<{ shell: [shell: TerminalShell]; ssh: [host: SSHHostInfo]; done: [] }>()

const HOSTS_PAGE = 50

const { t } = useI18n()
const menuStore = useMenuStore()
const standalone = useRoute().meta.standalone === true

const canShell = computed(() => menuStore.hasButtonPermission(PERM.SHELL_USE))
const canSsh = computed(() => menuStore.hasButtonPermission(PERM.SSH_MANAGE))

const shells = ref<TerminalShell[]>([])
const hosts = ref<SSHHostInfo[]>([])
const loadingShells = ref(false)
const loadingHosts = ref(false)

const load = async <T,>(enabled: boolean, busy: typeof loadingShells, read: () => Promise<T>, put: (v: T) => void) => {
  if (!enabled) return
  busy.value = true
  try {
    put(await read())
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  void load(canShell.value, loadingShells, listTerminalShells, (v) => (shells.value = v))
  void load(canSsh.value, loadingHosts, () => getSshHosts({ page: 1, pageSize: HOSTS_PAGE }), (v) => (hosts.value = v.infos))
})
</script>

<style scoped lang="scss">
.tpk {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.tpk__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 240px;
  overflow-y: auto;
}

.tpk__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 30px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  font-size: 12.5px;
  text-align: left;
  text-decoration: none;
  color: var(--m-ink);
  cursor: pointer;
  background: transparent;

  .iconify {
    flex: none;
    width: 15px;
    height: 15px;
    color: var(--m-ink2);
  }

  &:hover {
    background: var(--m-s2);
  }
}

.tpk__name {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.tpk__sub {
  flex: 1 1 0;
  min-width: 0;
  margin-left: auto;
  overflow: hidden;
  font-size: 11.5px;
  white-space: nowrap;
  text-align: right;
  text-overflow: ellipsis;
  color: var(--m-ink2);
}

.tpk__mono {
  font-family: var(--app-font-mono);
}

.tpk__sep {
  height: 1px;
  margin: 4px 6px;
  background: var(--m-line);
}

.tpk__label {
  padding: 6px 10px 2px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--m-ink2);
}

.tpk__note {
  padding: 4px 10px 6px;
  font-size: 12px;
  color: var(--m-ink2);
}
</style>
