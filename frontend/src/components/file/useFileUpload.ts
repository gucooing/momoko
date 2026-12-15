import { ref, reactive, computed, watch } from 'vue'
import { translate as t } from '@/locales'
import request from '@/utils/request'
import { resolveStaticResourceUrl } from '@/utils/assets'
import { cancelFileUpload, completeFileUpload, getFileUploadStatus, presignDirectUploadParts } from '@/api/file'
import { waitFileTask } from '@/utils/fileTask'
import { useFeedback } from '@/utils/feedback'
import type { FileClient } from './types'

// 分片并发上传队列：scope 无关。开始上传走 client（系统/实例各自路由）：
// - 本机、FTP、WebDAV：上传会话（记在库里），各片 PUT 到 momoko 的上传地址，校验后收尾；
// - 对象存储：标准 S3 预签名直传，Momoko 只签名、不记这次上传。不超过一片的文件整个 PUT 到桶，成功即完成；
//   更大的浏览器自己 POST 建分片上传、各片 PUT（记下 ETag）、POST 合并，取消时 DELETE 中止。
// 加入队列即开始上传：同时传 FILE_CONCURRENCY 个文件、文件内分片按 threads 并发；可暂停（中止在途分片）后断点续传。
// 一次可以加入整个文件夹（几万个文件）：取下一个文件用游标、状态计数和字节进度增量维护，不每次扫整个队列。

export type UploadStatus =
  | 'waiting'
  | 'hashing'
  | 'uploading'
  | 'verifying'
  | 'finishing'
  | 'paused'
  | 'done'
  | 'failed'
  | 'canceled'

// 分片状态：0=未传 1=传输中 2=已完成
export type PartState = 0 | 1 | 2

// 一次上传要 PUT 的各片：上传会话（本机、FTP、WebDAV）或对象存储直传（整文件一片，或分片）
interface PartPlan {
  partSize: number
  totalParts: number
  partUrls: { [key: number]: string }
  // 整文件直传要带上的请求头（已签进签名）
  headers?: { [key: string]: string }
  uploaded: Set<number>
}

export interface UploadItem {
  id: string
  file: File
  name: string
  size: number
  // 上传文件夹时相对所选 / 拖入位置的子目录（如 "ui/icons"），普通文件为空
  dir: string
  // 加入队列时冻结的目标目录 / 来源，排队期间切换目录或来源不影响它
  targetPath: string
  sourceId: string
  status: UploadStatus
  statusText: string
  progress: number
  // 上传会话 id（本机、FTP、WebDAV）
  uploadId?: string
  // 对象存储分片上传（浏览器自己建的）：UploadId、已传各片的 ETag、中止地址；暂停、重试时接着传，取消时中止
  direct?: { uploadId: string; etags: Record<number, string>; abortUrl: string }
  error?: string
  partSize: number
  totalParts: number
  parts: PartState[]
  uploadedBytes: number
  // 当前速度（字节/秒）与预计剩余（秒），仅上传中有意义
  speed: number
  eta: number
}

/** 加入队列的一项：文件和它相对当前目录的子目录（上传文件夹时） */
export interface UploadEntry {
  file: File
  dir?: string
}

/** 一批上传（从队列空闲开始、到再次空闲）的结果 */
export interface UploadSummary {
  done: number
  failed: number
  canceled: number
}

export interface UploadOptions {
  // 系统级来源 id（加入队列时读取）
  getSourceId?: () => string
  // 单个文件上传完成（含秒传）
  onUploaded?: (item: UploadItem) => void
  // 一批文件全部结束、队列空闲时调用一次（汇总提示用：上传整个文件夹时只提示一次，不按文件刷屏）
  onIdle?: (summary: UploadSummary) => void
}

const FAST_HASH_SAMPLE = 2 * 1024 * 1024 // 头尾各采样 2MB 做快速指纹
// 同时上传的文件数（小文件多时提速；大文件内部另有分片并发）
const FILE_CONCURRENCY = 4
const ACTIVE: UploadStatus[] = ['hashing', 'uploading', 'verifying', 'finishing']
const isActive = (status: UploadStatus) => ACTIVE.includes(status)

const toHex = (buffer: ArrayBuffer): string => {
  const bytes = new Uint8Array(buffer)
  let hex = ''
  for (const byte of bytes) hex += byte.toString(16).padStart(2, '0')
  return hex
}

// 退化哈希（无 SubtleCrypto 时，如非 localhost 的纯 http）。
const fnv1a = (bytes: Uint8Array): string => {
  let hash = 0x811c9dc5
  for (const byte of bytes) {
    hash ^= byte
    hash = Math.imul(hash, 0x01000193)
  }
  return (hash >>> 0).toString(16)
}

// 确定性快速哈希：大文件采样头尾，附带大小，保证同文件同值（支持秒传/断点续传）。
const computeFastHash = async (file: File): Promise<string> => {
  const blob =
    file.size <= FAST_HASH_SAMPLE * 2
      ? file
      : new Blob([file.slice(0, FAST_HASH_SAMPLE), file.slice(file.size - FAST_HASH_SAMPLE)])
  const buffer = await blob.arrayBuffer()
  if (globalThis.crypto?.subtle) {
    const digest = await globalThis.crypto.subtle.digest('SHA-256', buffer)
    return `${file.size}-${toHex(digest)}`
  }
  return `${file.size}-${fnv1a(new Uint8Array(buffer))}`
}

// 并发池：以 concurrency 个 worker 消费任务队列。
const runPool = async <T>(
  tasks: T[],
  concurrency: number,
  worker: (task: T) => Promise<void>,
): Promise<void> => {
  const queue = [...tasks]
  const size = Math.max(1, Math.min(concurrency, queue.length || 1))
  const runners = Array.from({ length: size }, async () => {
    for (;;) {
      const task = queue.shift()
      if (task === undefined) return
      await worker(task)
    }
  })
  await Promise.all(runners)
}

const isAbort = (error: unknown): boolean =>
  error instanceof DOMException && error.name === 'AbortError'
const abortError = () => new DOMException('aborted', 'AbortError')

// 子目录只保留正常的路径段（去掉空段、. 和 ..），统一用 /
const cleanDir = (dir: string) =>
  dir
    .split(/[\\/]+/)
    .filter((seg) => seg && seg !== '.' && seg !== '..')
    .join('/')

// 选择文件夹时浏览器给的相对路径（含所选文件夹本身），取其中的目录部分
const relativeDirOf = (file: File) => {
  const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || ''
  const i = rel.lastIndexOf('/')
  return i > 0 ? rel.slice(0, i) : ''
}

// 目标目录 + 子目录；目标是根（"/"）时保留开头的斜杠，空（来源根的相对写法）时直接用子目录
const joinPath = (base: string, dir: string) => {
  if (!dir) return base
  const trimmed = base.replace(/[\\/]+$/, '')
  if (trimmed) return `${trimmed}/${dir}`
  return base ? `/${dir}` : dir
}

const dupKey = (targetPath: string, name: string, size: number) => `${targetPath}\u0000${name}\u0000${size}`

let idSeed = 0
const nextId = () => {
  idSeed += 1
  return `upload-${idSeed}`
}

export const useFileUpload = (
  // 只用到开始上传：系统、实例的文件客户端，Agent 的附件上传都能用
  getClient: () => Pick<FileClient, 'startUpload'>,
  getTargetPath: () => string,
  options: UploadOptions = {},
) => {
  const fb = useFeedback()
  const items = ref<UploadItem[]>([])
  const threads = ref(3)
  const uploading = ref(false)
  const controllers = new Map<string, AbortController>()
  // 主动暂停 / 取消的会话：中止信号到达时据此区分最终状态
  const pausing = new Set<string>()

  // 各状态的条目数、字节进度：随状态变化增量维护（文件夹里几万个文件时不能每次扫整个队列）
  const counts = reactive<Record<UploadStatus, number>>({
    waiting: 0,
    hashing: 0,
    uploading: 0,
    verifying: 0,
    finishing: 0,
    paused: 0,
    done: 0,
    failed: 0,
    canceled: 0,
  })
  const bytes = reactive({ total: 0, done: 0 }) // total 不含已取消的；done 为已完成文件的大小之和
  // 正在传的条目（最多 FILE_CONCURRENCY 个）
  const activeItems = ref<UploadItem[]>([])

  const hasPending = computed(() => counts.waiting > 0)
  const hasFailed = computed(() => counts.failed > 0)
  const successCount = computed(() => counts.done)
  const failedCount = computed(() => counts.failed)
  // 当前展示的主条目：进行中 > 已暂停 > 排队中
  const current = computed<UploadItem | undefined>(
    () =>
      activeItems.value[0] ??
      (counts.paused ? items.value.find((item) => item.status === 'paused') : undefined) ??
      (counts.waiting ? items.value.find((item) => item.status === 'waiting') : undefined),
  )
  // 还没结束的条目（进行中 / 排队 / 暂停）
  const unfinishedCount = computed(
    () => counts.hashing + counts.uploading + counts.verifying + counts.finishing + counts.waiting + counts.paused,
  )
  // 整个队列的字节进度（0-100）：已完成文件 + 正在传的文件已传字节
  const overallProgress = computed(() => {
    if (!bytes.total) {
      const live = items.value.length - counts.canceled
      return live && counts.done === live ? 100 : 0
    }
    const active = activeItems.value.reduce((sum, item) => sum + item.uploadedBytes, 0)
    return Math.min(100, Math.round(((bytes.done + active) / bytes.total) * 100))
  })

  // 条目进入 / 离开队列时更新计数
  const track = (item: UploadItem, sign: 1 | -1) => {
    counts[item.status] += sign
    if (item.status === 'done') bytes.done += sign * item.size
    if (item.status !== 'canceled') bytes.total += sign * item.size
  }

  const setStatus = (item: UploadItem, status: UploadStatus, text: string) => {
    if (item.status !== status) {
      track(item, -1)
      item.status = status
      track(item, 1)
    }
    item.statusText = text
  }

  // 下一个排队的条目：从上次的位置往后找（新加入的在末尾），找不到再从头找一遍（重试 / 续传的在前面）
  let scanFrom = 0
  const takeNext = (): UploadItem | undefined => {
    if (!counts.waiting) return undefined
    const list = items.value
    for (let i = scanFrom; i < list.length; i += 1) {
      if (list[i]!.status === 'waiting') {
        scanFrom = i + 1
        return list[i]
      }
    }
    for (let i = 0; i < Math.min(scanFrom, list.length); i += 1) {
      if (list[i]!.status === 'waiting') {
        scanFrom = i + 1
        return list[i]
      }
    }
    return undefined
  }

  /** 加入队列：普通文件、选择文件夹得到的文件（带相对路径）、或拖入时展开好的 {file, dir} */
  const addFiles = (files: FileList | File[] | UploadEntry[]) => {
    const list: UploadEntry[] = Array.from(files as ArrayLike<File | UploadEntry>).map((f) =>
      f instanceof File ? { file: f, dir: relativeDirOf(f) } : f,
    )
    const base = getTargetPath()
    const sourceId = options.getSourceId?.() ?? ''
    const queued = new Set(
      items.value
        .filter((item) => item.status !== 'failed' && item.status !== 'canceled')
        .map((item) => dupKey(item.targetPath, item.name, item.size)),
    )
    let added = 0
    let duplicates = 0
    for (const { file, dir = '' } of list) {
      const sub = cleanDir(dir)
      const targetPath = joinPath(base, sub)
      const key = dupKey(targetPath, file.name, file.size)
      if (queued.has(key)) {
        duplicates += 1
        continue
      }
      queued.add(key)
      const item: UploadItem = {
        id: nextId(),
        file,
        name: file.name,
        size: file.size,
        dir: sub,
        targetPath,
        sourceId,
        status: 'waiting',
        statusText: t('fileManager.waitUpload'),
        progress: 0,
        partSize: 0,
        totalParts: 0,
        parts: [],
        uploadedBytes: 0,
        speed: 0,
        eta: 0,
      }
      items.value.push(item)
      track(item, 1)
      added += 1
    }
    if (duplicates) fb.warning(duplicates === 1 ? t('fileManager.duplicateFile') : t('fileManager.duplicateFiles', { n: duplicates }))
    if (added) void startAll()
  }

  const removeItem = (id: string) => {
    controllers.get(id)?.abort()
    controllers.delete(id)
    const item = items.value.find((i) => i.id === id)
    if (!item) return
    track(item, -1)
    items.value = items.value.filter((i) => i.id !== id)
    scanFrom = 0
  }

  const clearFinished = () => {
    const keep: UploadItem[] = []
    for (const item of items.value) {
      if (item.status === 'done' || item.status === 'canceled') track(item, -1)
      else keep.push(item)
    }
    items.value = keep
    scanFrom = 0
  }

  const partBytes = (item: UploadItem, chunk: number) => {
    const start = (chunk - 1) * item.partSize
    return Math.max(0, Math.min(item.partSize, item.size - start))
  }

  // 每片 PUT 到 partUrls[chunk]：对象存储为桶的预签名地址（绝对 URL，不带登录信息），回桶给的 ETag；
  // 本机、FTP、WebDAV 为 momoko 的上传地址（相对路径，带登录信息与当前节点，经 request 发出）。
  const putPart = async (plan: PartPlan, chunk: number, item: UploadItem, signal: AbortSignal) => {
    const start = (chunk - 1) * item.partSize
    const end = Math.min(start + item.partSize, item.size)
    const blob = item.file.slice(start, end)
    const raw = plan.partUrls?.[chunk]
    if (!raw) {
      throw new Error(t('fileManager.partUploadFailedHttp', { status: 0 }))
    }
    if (!/^https?:\/\//i.test(raw)) {
      // 后端给的是后端上的路径：按后端地址解析（开发时前端和后端不同源）
      await request.put(resolveStaticResourceUrl(raw), blob, {
        baseURL: '',
        signal,
        silent: true,
        headers: { 'Content-Type': 'application/octet-stream' },
      })
      return ''
    }
    const res = await fetch(raw, { method: 'PUT', body: blob, signal, headers: plan.headers })
    if (!res.ok) {
      throw new Error(t('fileManager.partUploadFailedHttp', { status: res.status }))
    }
    return res.headers.get('ETag') ?? ''
  }

  // 对象存储分片上传：向 Momoko 要各片、合并、中止的签名地址
  const signParts = async (item: UploadItem, uploadId: string) => {
    const { data } = await presignDirectUploadParts({
      sourceId: item.sourceId,
      path: item.targetPath,
      fileName: item.name,
      uploadId,
      totalParts: item.totalParts,
    })
    item.direct!.abortUrl = data.abortUrl
    return data
  }

  // 请求桶，读回响应体；桶回错误（包括 200 但响应体是 <Error> 的）时抛错
  const callBucket = async (url: string, init: RequestInit) => {
    const res = await fetch(url, init)
    const text = await res.text()
    if (!res.ok || text.includes('<Error>')) {
      throw new Error(t('fileManager.partUploadFailedHttp', { status: res.status }))
    }
    return text
  }

  const findMissingParts = async (uploadId: string, totalParts: number): Promise<number[]> => {
    const { data } = await getFileUploadStatus(uploadId)
    const uploaded = new Set<number>(Object.keys(data?.info?.uploadedParts || {}).map(Number))
    const missing: number[] = []
    for (let chunk = 1; chunk <= totalParts; chunk += 1) {
      if (!uploaded.has(chunk)) missing.push(chunk)
    }
    return missing
  }

  const uploadOne = async (item: UploadItem) => {
    const client = getClient()
    const controller = new AbortController()
    controllers.set(item.id, controller)
    const { signal } = controller
    activeItems.value.push(item)
    batchIds.add(item.id)

    try {
      item.error = undefined
      let plan: PartPlan
      // 0=上传会话 1=对象存储整文件 PUT 2=对象存储分片上传
      let kind: 0 | 1 | 2
      let completeUrl = ''
      if (item.direct) {
        // 对象存储分片上传暂停或失败过：重签各片，已传的片按条目上记的 ETag 跳过
        setStatus(item, 'uploading', t('fileManager.chunkUploading'))
        const parts = await signParts(item, item.direct.uploadId)
        completeUrl = parts.completeUrl
        plan = {
          partSize: item.partSize,
          totalParts: item.totalParts,
          partUrls: parts.partUrls,
          uploaded: new Set(Object.keys(item.direct.etags).map(Number)),
        }
        kind = 2
      } else {
        setStatus(item, 'hashing', t('fileManager.hashing'))
        const hash = await computeFastHash(item.file)
        if (signal.aborted) throw abortError()

        setStatus(item, 'uploading', t('fileManager.chunkUploading'))
        const info = await client.startUpload({
          path: item.targetPath,
          fileName: item.name,
          fileSize: item.size,
          hash,
          sourceId: item.sourceId,
        })
        item.uploadId = info.uploadId

        if (info.completed) {
          item.progress = 100
          item.uploadedBytes = item.size
          setStatus(item, 'done', t('fileManager.fileExistsDone'))
          options.onUploaded?.(item)
          return
        }
        const direct = info.direct
        if (direct?.putUrl) {
          plan = { partSize: item.size, totalParts: 1, partUrls: { 1: direct.putUrl }, headers: direct.headers, uploaded: new Set() }
          kind = 1
        } else if (direct) {
          // 浏览器自己在桶上建分片上传，拿到 UploadId 再要各片的签名地址
          item.partSize = Number(direct.partSize) || 0
          item.totalParts = Number(direct.totalParts) || 0
          const xml = await callBucket(direct.createUrl, { method: 'POST', headers: direct.headers, signal })
          const uploadId = new DOMParser().parseFromString(xml, 'application/xml').querySelector('UploadId')?.textContent
          if (!uploadId) throw new Error(t('fileManager.partUploadFailedHttp', { status: 0 }))
          item.direct = { uploadId, etags: {}, abortUrl: '' }
          const parts = await signParts(item, uploadId)
          completeUrl = parts.completeUrl
          plan = { partSize: item.partSize, totalParts: item.totalParts, partUrls: parts.partUrls, uploaded: new Set() }
          kind = 2
        } else {
          plan = {
            partSize: Number(info.partSize) || 0,
            totalParts: Number(info.totalParts) || 0,
            partUrls: info.partUrls,
            uploaded: new Set(Object.keys(info.uploadedParts || {}).map(Number)),
          }
          kind = 0
        }
      }

      item.partSize = plan.partSize
      item.totalParts = plan.totalParts
      const done = plan.uploaded
      item.parts = Array.from({ length: item.totalParts }, (_, i) => (done.has(i + 1) ? 2 : 0))
      let completed = done.size
      item.uploadedBytes = [...done].reduce((sum, chunk) => sum + partBytes(item, chunk), 0)
      // 速度以本轮（含续传）起点计：已续传的字节不计入速度
      const startedAt = performance.now()
      const startedBytes = item.uploadedBytes
      const refresh = () => {
        item.progress = item.totalParts ? Math.round((completed / item.totalParts) * 100) : 100
        const elapsed = (performance.now() - startedAt) / 1000
        const sent = item.uploadedBytes - startedBytes
        item.speed = elapsed > 0.3 ? sent / elapsed : 0
        item.eta = item.speed > 0 ? (item.size - item.uploadedBytes) / item.speed : 0
      }
      refresh()

      const sendPart = async (chunk: number) => {
        if (signal.aborted) throw abortError()
        item.parts[chunk - 1] = 1
        try {
          const etag = await putPart(plan, chunk, item, signal)
          if (kind === 2) {
            // 合并要用各片的 ETag：桶的跨域规则没暴露 ETag 响应头时读不到
            if (!etag) throw new Error(t('fileManager.etagMissing'))
            item.direct!.etags[chunk] = etag
          }
        } catch (error) {
          item.parts[chunk - 1] = 0
          throw error
        }
        item.parts[chunk - 1] = 2
        completed += 1
        item.uploadedBytes += partBytes(item, chunk)
        refresh()
      }

      const pending: number[] = []
      for (let chunk = 1; chunk <= item.totalParts; chunk += 1) {
        if (!done.has(chunk)) pending.push(chunk)
      }
      item.statusText =
        kind === 1 ? t('fileManager.uploading') : t('fileManager.chunkUploadingWithThreads', { count: threads.value })
      await runPool(pending, threads.value, sendPart)
      if (signal.aborted) throw abortError()

      if (kind === 2) {
        // 分片上传：把各片序号与 ETag 交给桶合并
        setStatus(item, 'finishing', t('fileManager.finishing'))
        const etags = item.direct!.etags
        const body = Array.from(
          { length: item.totalParts },
          (_, i) => `<Part><PartNumber>${i + 1}</PartNumber><ETag>${etags[i + 1]}</ETag></Part>`,
        ).join('')
        await callBucket(completeUrl, { method: 'POST', body: `<CompleteMultipartUpload>${body}</CompleteMultipartUpload>` })
        item.direct = undefined
      } else if (kind === 0) {
        // 上传会话：校验并补传缺失分片（一轮），再收尾
        setStatus(item, 'verifying', t('fileManager.verifying'))
        const missing = await findMissingParts(item.uploadId!, item.totalParts)
        if (missing.length) {
          completed -= missing.length
          for (const chunk of missing) {
            item.parts[chunk - 1] = 0
            item.uploadedBytes -= partBytes(item, chunk)
          }
          await runPool(missing, threads.value, sendPart)
          const stillMissing = await findMissingParts(item.uploadId!, item.totalParts)
          if (stillMissing.length) {
            throw new Error(t('fileManager.partVerifyFailed', { count: stillMissing.length }))
          }
        }

        setStatus(item, 'finishing', t('fileManager.finishing'))
        // 收尾：FTP/WebDAV 远端整流收尾会返回异步任务，轮询至终态；本地瞬时收尾无任务。
        const { data: completeData } = await completeFileUpload(item.uploadId!)
        if (completeData?.task?.taskId) {
          await waitFileTask(completeData.task.taskId, { initialTask: completeData.task })
        }
      }
      // 整文件 PUT（kind 1）：PUT 成功即上传完成

      item.progress = 100
      item.speed = 0
      item.eta = 0
      setStatus(item, 'done', t('fileManager.uploadDone'))
      options.onUploaded?.(item)
    } catch (error) {
      item.speed = 0
      item.eta = 0
      if (pausing.has(item.id)) {
        setStatus(item, 'paused', t('fileManager.uploadPaused'))
      } else if (isAbort(error) || signal.aborted) {
        setStatus(item, 'canceled', t('fileManager.uploadCanceled'))
      } else {
        item.error = (error as Error).message
        setStatus(item, 'failed', t('fileManager.uploadFailed'))
      }
      // 中止后在途分片回到未传
      item.parts = item.parts.map((p) => (p === 1 ? 0 : p))
    } finally {
      pausing.delete(item.id)
      controllers.delete(item.id)
      activeItems.value = activeItems.value.filter((i) => i.id !== item.id)
    }
  }

  // 同时最多 FILE_CONCURRENCY 个 worker 消费排队中的文件；队列里随时加入 / 续传的条目也会被接着处理。
  let workers = 0
  const idleWaiters: Array<(ok: boolean) => void> = []
  // 这一批处理过的条目（队列从空闲开始算起）：空闲时据此汇总
  const batchIds = new Set<string>()
  const summarizeBatch = (): UploadSummary => {
    const summary: UploadSummary = { done: 0, failed: 0, canceled: 0 }
    if (!batchIds.size) return summary
    for (const item of items.value) {
      if (!batchIds.has(item.id)) continue
      if (item.status === 'done') summary.done += 1
      else if (item.status === 'failed') summary.failed += 1
      else if (item.status === 'canceled') summary.canceled += 1
    }
    return summary
  }
  const runWorker = async () => {
    workers += 1
    try {
      for (;;) {
        const next = takeNext()
        if (!next) return
        await uploadOne(next)
      }
    } finally {
      workers -= 1
      if (!workers) {
        if (counts.waiting) {
          pump() // worker 退出的瞬间又有新条目加入
        } else {
          uploading.value = false
          const ok = successCount.value > 0
          if (batchIds.size) options.onIdle?.(summarizeBatch())
          batchIds.clear()
          idleWaiters.splice(0).forEach((resolve) => resolve(ok))
        }
      }
    }
  }
  // 每个 worker 启动时同步取走一个排队条目（状态立刻变成 hashing），所以按「还有排队的」补足 worker 即可
  const pump = () => {
    if (!uploading.value) batchIds.clear() // 从空闲开始：新的一批
    while (workers < FILE_CONCURRENCY && counts.waiting > 0) {
      uploading.value = true
      void runWorker()
    }
  }

  // 开始（或继续）上传排队中的文件，整个队列传完后 resolve（是否有成功的）。
  const startAll = (): Promise<boolean> => {
    scanFrom = 0
    pump()
    if (!workers) return Promise.resolve(successCount.value > 0)
    return new Promise<boolean>((resolve) => idleWaiters.push(resolve))
  }

  const retryFailed = async (): Promise<boolean> => {
    items.value.forEach((item) => {
      if (item.status === 'failed') {
        setStatus(item, 'waiting', t('fileManager.waitUpload'))
        item.progress = 0
      }
    })
    return startAll()
  }

  const retry = (item: UploadItem) => {
    if (item.status !== 'failed' && item.status !== 'canceled') return
    setStatus(item, 'waiting', t('fileManager.waitUpload'))
    void startAll()
  }

  // 暂停：中止在途分片，保留服务端会话（续传时按已传分片补齐）。排队中的条目直接挂起。
  const pause = (item: UploadItem) => {
    if (item.status === 'waiting') {
      setStatus(item, 'paused', t('fileManager.uploadPaused'))
      return
    }
    if (!isActive(item.status) || item.status === 'finishing') return
    pausing.add(item.id)
    controllers.get(item.id)?.abort()
  }

  const resume = (item: UploadItem) => {
    if (item.status !== 'paused') return
    setStatus(item, 'waiting', t('fileManager.waitUpload'))
    void startAll()
  }

  const cancel = async (item: UploadItem) => {
    controllers.get(item.id)?.abort()
    setStatus(item, 'canceled', t('fileManager.uploadCanceled'))
    try {
      if (item.direct) {
        // 对象存储分片上传：让桶丢掉已传的分片
        const { abortUrl } = item.direct
        item.direct = undefined
        if (abortUrl) await fetch(abortUrl, { method: 'DELETE' })
      } else if (item.uploadId) {
        await cancelFileUpload(item.uploadId)
      }
    } catch {
      // best-effort
    }
  }

  const cancelAll = () => {
    items.value.forEach((item) => {
      if (item.status !== 'done' && item.status !== 'canceled') cancel(item)
    })
  }

  return {
    items,
    threads,
    uploading,
    hasPending,
    hasFailed,
    successCount,
    failedCount,
    current,
    unfinishedCount,
    overallProgress,
    addFiles,
    removeItem,
    clearFinished,
    startAll,
    retryFailed,
    retry,
    pause,
    resume,
    cancel,
    cancelAll,
  }
}

export type FileUploadQueue = ReturnType<typeof useFileUpload>

/**
 * 传一个文件并等它传完（业务模块的暂存上传：Agent 附件与技能压缩包、客户端 Hook 包）：回 uploadId；
 * 失败、取消时抛错，message 是失败原因，没有时用 fallback。传完后从队列里去掉。
 */
export const uploadOne = (queue: FileUploadQueue, file: File, fallback: string) =>
  new Promise<string>((resolve, reject) => {
    queue.addFiles([file])
    const item = queue.items.value.find((i) => i.file === file)
    if (!item) {
      reject(new Error(fallback))
      return
    }
    const stop = watch(
      () => item.status,
      (status) => {
        if (status !== 'done' && status !== 'failed' && status !== 'canceled') return
        stop()
        queue.removeItem(item.id)
        if (status === 'done' && item.uploadId) resolve(item.uploadId)
        else reject(new Error(item.error || fallback))
      },
    )
  })
