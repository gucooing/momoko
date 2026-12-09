// Agent 页面上传文件（消息附件、技能压缩包）：Momoko 标准的分片上传（和文件管理同一套队列、分片、校验、收尾），
// 先传进自己的暂存目录，用的时候只带 uploadId，内容不经 JSON。传一个并等它传完用 useFileUpload 的 uploadOne。
import { createAgentUpload } from '@/api/agent'
import { useFileUpload } from '@/components/file/useFileUpload'
import { translate as t } from '@/locales'

const agentUploadClient = {
  startUpload: (p: { fileName: string; fileSize: number; hash: string }) =>
    createAgentUpload({ fileName: p.fileName, fileSize: p.fileSize, hash: p.hash }).then(({ data }) => {
      if (!data) throw new Error(t('agent.code.composer.uploadFailed'))
      return data
    }),
}

/** 一个上传队列：加进去就开始传 */
export const useAgentUploads = () => useFileUpload(() => agentUploadClient, () => '')
