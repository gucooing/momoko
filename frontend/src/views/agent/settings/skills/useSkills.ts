// 「技能」分区里 Momoko 加的技能：读、新建或修改（修改时按 id 读出 SKILL.md 和文本文件）、删除、启用、
// 从 Git 地址、上传的压缩包或服务器上的目录导入。
import { onMounted, ref } from 'vue'
import {
  createAgentSkillUpload,
  deleteAgentSkill,
  getAgentSkill,
  importAgentSkills,
  listAgentSkills,
  saveAgentSkill,
  setAgentSkillEnabled,
} from '@/api/agentSetting'
import { uploadOne, useFileUpload } from '@/components/file/useFileUpload'
import { AgentSkillSource, type AgentSkill } from '@/types/v1/agent_setting'

export function useSkills() {
  const skills = ref<AgentSkill[]>([])
  const loaded = ref(false)
  const uploads = useFileUpload(
    () => ({ startUpload: (p) => createAgentSkillUpload(p.fileName, p.fileSize, p.hash) }),
    () => '',
  )

  const load = async () => {
    skills.value = await listAgentSkills()
    loaded.value = true
  }

  const detail = (id: string) => getAgentSkill(id)

  const save = async (s: AgentSkill) => {
    const saved = await saveAgentSkill(s)
    await load()
    return saved
  }

  const remove = async (id: string) => {
    await deleteAgentSkill(id)
    skills.value = skills.value.filter((s) => s.id !== id)
  }

  const setEnabled = async (s: AgentSkill, enabled: boolean) => {
    await setAgentSkillEnabled(s.id, enabled)
    s.enabled = enabled
  }

  /** 导入，返回导入的和同名跳过的 */
  const importFrom = async (source: AgentSkillSource, location: string) => {
    const r = await importAgentSkills(source, location)
    await load()
    return r
  }

  /** 先把压缩包传上去再导入 */
  const importZip = async (file: File, fallback: string) =>
    importFrom(AgentSkillSource.AGENT_SKILL_SOURCE_ZIP, await uploadOne(uploads, file, fallback))

  onMounted(load)

  return { skills, loaded, detail, save, remove, setEnabled, importFrom, importZip }
}
