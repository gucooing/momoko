// 一个 SSH 标签要显示的主机信息（名称、地址、认证方式、快捷命令）；改了快捷命令等之后重新读，不影响连接。
import { ref } from 'vue'
import { getSshHostInfo } from '@/api/openssh'
import type { SSHHostInfo } from '@/types/v1/openssh'

export function useSshHostInfo(hostId: string) {
  const info = ref<SSHHostInfo | null>(null)

  const load = async () => {
    info.value = (await getSshHostInfo(hostId)).info ?? null
    return info.value
  }

  return { info, load }
}
