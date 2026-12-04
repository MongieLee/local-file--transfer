<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import {
  UploadCloud,
  FileText,
  Image as ImageIcon,
  Video as VideoIcon,
  Music as MusicIcon,
  Archive as ArchiveIcon,
  FileCode as FileCodeIcon,
  File as GenericFile,
  Download,
  Trash2,
  QrCode,
  Copy,
  Check,
  RefreshCw,
  Smartphone,
  Search,
  Eye,
  X,
  Folder,
  Radio,
  ClipboardList,
  Clock3
} from '@lucide/vue'
import QrcodeVue from 'qrcode.vue'
import { useRoute, useRouter } from 'vue-router'
import { roomApi, copyText, formatTime, formatBytes, getFileCategory, type FileCategory } from './api'
import type { FileItem, ServerInfo, TransferTask, Room, RoomPresence, ClipboardItem } from './types'

const props = defineProps<{ room: Room }>()
const emit = defineEmits<{ leave: [] }>()
const controller = new AbortController()
const leaving = ref(false)
const leaveDialog = ref<HTMLDialogElement | null>(null)
const leaveCodeCopied = ref(false)
const leaveCopyError = ref('')
const leaveQrLoading = ref(false)
let exitConfirmed = false
let pendingNavigation: ((allow: boolean) => void) | null = null

async function showLeaveDialog() {
  leaveCodeCopied.value = false
  leaveCopyError.value = ''
  if (!leaveDialog.value?.open) leaveDialog.value?.showModal()
  if (!roomInviteUrl.value && isLocal) {
    leaveQrLoading.value = true
    await loadServerInfo()
    leaveQrLoading.value = false
  }
}

function cancelLeave() {
  if (leaving.value) return
  leaveDialog.value?.close()
  const resolve = pendingNavigation
  pendingNavigation = null
  resolve?.(false)
}

async function copyLeaveCode() {
  const copied = await copyText(props.room.code)
  leaveCodeCopied.value = copied
  leaveCopyError.value = copied ? '' : '复制失败，请长按或选中房间码手动复制。'
}

const api = roomApi(props.room.id, controller.signal, () => {
  if (leaving.value) return
  exitConfirmed = true
  controller.abort()
  emit('leave')
})

async function leaveRoom() {
  if (leaving.value) return
  leaving.value = true
  try {
    await api.leave()
    exitConfirmed = true
    controller.abort()
    const resolve = pendingNavigation
    pendingNavigation = null
    if (resolve) resolve(true)
    else emit('leave')
  } catch {
    showToast('退出失败，请重试')
  } finally {
    leaving.value = false
  }
}

// 当前导航菜单
type NavMenu = 'files' | 'clipboard' | 'devices'
const route = useRoute()
const router = useRouter()
const removeLeaveGuard = router.beforeEach((to, from) => {
  if (exitConfirmed || from.params.roomId !== props.room.id || to.params.roomId === props.room.id) return true
  pendingNavigation?.(false)
  return new Promise<boolean>((resolve) => {
    pendingNavigation = resolve
    showLeaveDialog()
  })
})
const currentMenu = computed(() => route.params.menu as NavMenu)
function navigate(menu: NavMenu) {
  void router.push({ name: 'workspace', params: { roomId: props.room.id, menu } })
}

// 数据状态
const files = ref<FileItem[]>([])
const loading = ref(false)
const serverInfo = ref<ServerInfo>({ port: 8999, ips: [], urls: [] })
const searchQuery = ref('')
const activeTransfers = ref<TransferTask[]>([])

// 剪贴板状态
const clipboardContent = ref('')
const clipboardItems = ref<ClipboardItem[]>([])
const clipboardLoading = ref(false)
const clipboardPage = ref(1)
const clipboardPages = computed(() => Math.max(1, Math.ceil(clipboardItems.value.length / 10)))
const pagedClipboard = computed(() => clipboardItems.value.slice((clipboardPage.value - 1) * 10, clipboardPage.value * 10))
let clipboardLoadSequence = 0
watch(clipboardPages, pages => { clipboardPage.value = Math.min(clipboardPage.value, pages) })
const clipboardSaving = ref(false)
const clipboardCharacterLimit = 10000
const clipboardCharacterCount = computed(() => Array.from(clipboardContent.value).length)
const clipboardTooLong = computed(() => clipboardCharacterCount.value > clipboardCharacterLimit)

// 拖拽与上传状态
const isDragging = ref(false)
const fileInputRef = ref<HTMLInputElement | null>(null)

// 弹窗状态
const qrModal = ref({
  visible: false,
  title: '',
  tip: '',
  url: '',
})

const previewModal = ref<{
  visible: boolean
  name: string
  url: string
  category: FileCategory
  mimeType: string
}>({
  visible: false,
  name: '',
  url: '',
  category: 'other',
  mimeType: '',
})

// Toast 状态
interface Toast {
  id: number
  message: string
}
const toasts = ref<Toast[]>([])
let toastSeq = 0
function showToast(message: string) {
  const id = ++toastSeq
  toasts.value.push({ id, message })
  setTimeout(() => {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }, 2200)
}

// 局域网基准 URL
const isLocal = ['localhost', '127.0.0.1', '[::1]', '0.0.0.0'].includes(window.location.hostname)
function getBaseUrl(): string {
  const currentOrigin = window.location.origin
  if (isLocal && serverInfo.value.urls.length > 0) {
    return serverInfo.value.urls[0]
  }
  return currentOrigin
}

const roomInviteUrl = computed(() => {
  if (isLocal && !serverInfo.value.urls.length) return ''
  const link = new URL('/', getBaseUrl())
  link.hash = new URLSearchParams({ invite: props.room.code }).toString()
  return link.href
})

const manualInvite = ref('')
async function copyRoomInvite() {
  if (isLocal && !serverInfo.value.urls.length) {
    await loadServerInfo()
    if (!serverInfo.value.urls.length) {
      showToast('未获取到局域网地址，请检查网络后重试')
      return
    }
  }
  const invitation = [
    '我邀请您加入 PixelDrop 闪传房间，一起传文件、分享信息。',
    `房间码：${props.room.code}`,
    '连接同一局域网后，点击链接直接加入：',
    roomInviteUrl.value,
  ].join('\n')
  const copied = await copyText(invitation)
  manualInvite.value = copied ? '' : invitation
  showToast(copied ? '房间邀请已复制，可粘贴给对方' : '请手动复制下方邀请内容')
}

// 过滤后的历史文件
const displayFiles = computed(() => {
  let list = files.value
  if (searchQuery.value.trim()) {
    const q = searchQuery.value.toLowerCase()
    list = list.filter((f) => f.name.toLowerCase().includes(q))
  }
  return list
})

// 分页状态 (方案 A: 复古像素分页器)
const currentPage = ref(1)
const pageSize = ref(10)

watch(searchQuery, () => {
  currentPage.value = 1
})

const totalPages = computed(() => {
  const count = Math.ceil(displayFiles.value.length / pageSize.value)
  return Math.max(1, count)
})

watch(totalPages, (newTotal) => {
  if (currentPage.value > newTotal) {
    currentPage.value = newTotal
  }
})

// 当前页显示的文件列表
const pagedFiles = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return displayFiles.value.slice(start, start + pageSize.value)
})

function prevPage() {
  if (currentPage.value > 1) {
    currentPage.value--
  }
}

function nextPage() {
  if (currentPage.value < totalPages.value) {
    currentPage.value++
  }
}

// 加载文件
async function loadFiles() {
  loading.value = true
  try {
    files.value = await api.getFiles()
  } catch (err: any) {
    showToast('获取文件失败: ' + (err.message || '网络异常'))
  } finally {
    loading.value = false
  }
}

// 加载服务器信息
async function loadServerInfo() {
  try {
    serverInfo.value = await api.getServerInfo()
  } catch {
    // 忽略
  }
}

async function loadClipboard() {
  const sequence = ++clipboardLoadSequence
  clipboardLoading.value = true
  try {
    const items = await api.getClipboard()
    if (sequence === clipboardLoadSequence) clipboardItems.value = items
  } catch {
    if (!controller.signal.aborted) showToast('获取共享记录失败，请重试')
  } finally {
    if (sequence === clipboardLoadSequence) clipboardLoading.value = false
  }
}

async function saveClipboard() {
  const content = clipboardContent.value
  if (clipboardSaving.value || !content.trim() || clipboardTooLong.value) return
  clipboardSaving.value = true
  try {
    const item = await api.addClipboard(content)
    clipboardLoadSequence++
    clipboardLoading.value = false
    clipboardItems.value = [item, ...clipboardItems.value.filter(record => record.id !== item.id)].slice(0, 200)
    clipboardPage.value = 1
    if (clipboardContent.value === content) clipboardContent.value = ''
    showToast('已添加共享记录')
    await loadClipboard()
  } catch {
    if (!controller.signal.aborted) showToast('发送失败，请重试')
  } finally {
    clipboardSaving.value = false
  }
}

async function copyClipboardItem(item: ClipboardItem) {
  showToast(await copyText(item.content) ? '记录已复制' : '复制失败，请选中文字手动复制')
}

async function deleteClipboardItem(item: ClipboardItem) {
  if (!confirm('确定删除这条共享记录吗？')) return
  try {
    await api.deleteClipboard(item.id)
    clipboardLoadSequence++
    clipboardLoading.value = false
    clipboardItems.value = clipboardItems.value.filter(record => record.id !== item.id)
    showToast('记录已删除')
  } catch {
    if (!controller.signal.aborted) showToast('删除失败，请重试')
  }
}

// 处理上传
async function handleFilesUpload(fileList: FileList | File[] | null) {
  if (!fileList || fileList.length === 0) return

  const list = Array.from(fileList)
  for (const file of list) {
    if (controller.signal.aborted) return
    const taskId = `${Date.now()}_${Math.random().toString(36).substring(2, 6)}`
    const startTime = Date.now()

    const task = reactive<TransferTask>({
      id: taskId,
      name: file.name,
      size: file.size,
      progress: 0,
      speed: '0 KB/s',
      eta: '连接中...',
      status: 'uploading',
      startTime,
      loadedBytes: 0,
    })
    activeTransfers.value.unshift(task)

    try {
      await api.uploadSingleFile(file, (loaded, total, rate) => {
        task.loadedBytes = loaded
        const safeTotal = total || file.size || 1
        const percent = Math.min(99, Math.round((loaded * 100) / safeTotal))
        task.progress = percent

        if (rate && rate > 0) {
          task.speed = `${formatBytes(rate)}/s`
          const remainingBytes = Math.max(0, safeTotal - loaded)
          const remainingSec = Math.round(remainingBytes / rate)
          task.eta = remainingSec <= 0 ? '即将完成' : `剩余 ${remainingSec}秒`
        } else {
          const elapsedSeconds = (Date.now() - startTime) / 1000
          if (elapsedSeconds > 0.1 && loaded > 0) {
            const speedBytesPerSec = loaded / elapsedSeconds
            task.speed = `${formatBytes(speedBytesPerSec)}/s`
            const remainingBytes = Math.max(0, safeTotal - loaded)
            const remainingSec = Math.round(remainingBytes / speedBytesPerSec)
            task.eta = remainingSec <= 0 ? '即将完成' : `剩余 ${remainingSec}秒`
          }
        }
      })

      task.status = 'success'
      task.progress = 100
      task.speed = '完成'
      task.eta = '已就绪'
      showToast(`《${file.name}》传输完成`)
    } catch (err: any) {
      task.status = 'error'
      task.errorMsg = err.message || '上传异常'
      showToast(`《${file.name}》传输中断`)
    }
  }

  await loadFiles()
  setTimeout(() => {
    activeTransfers.value = activeTransfers.value.filter((t) => t.status === 'uploading')
  }, 4000)
}

function onDrop(e: DragEvent) {
  isDragging.value = false
  if (e.dataTransfer?.files) {
    handleFilesUpload(e.dataTransfer.files)
  }
}

function onFileSelect(e: Event) {
  const target = e.target as HTMLInputElement
  if (target.files) {
    handleFilesUpload(target.files)
  }
  target.value = ''
}

// 快捷粘贴
function handlePaste(e: ClipboardEvent) {
  if (currentMenu.value !== 'files') return
  if ((e.target as HTMLElement)?.tagName === 'TEXTAREA') return
  if (e.clipboardData?.files && e.clipboardData.files.length > 0) {
    e.preventDefault()
    handleFilesUpload(e.clipboardData.files)
    showToast('检测到剪贴板文件，开始上传')
  }
}

// 复制局域网下载链接
async function copyDownloadLink(file: FileItem) {
  const fullUrl = `${getBaseUrl()}${file.downloadUrl}`
  const ok = await copyText(fullUrl)
  if (ok) {
    showToast('下载直链已复制到剪贴板')
  } else {
    showToast('复制失败，请手动选择复制')
  }
}

// 下载文件
function downloadFile(file: FileItem) {
  const link = document.createElement('a')
  link.href = file.downloadUrl
  link.setAttribute('download', file.name)
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

// 预览
function openPreview(file: FileItem) {
  const cat = getFileCategory(file.name, file.mimeType)
  const fullUrl = file.previewUrl
  if (['image', 'video', 'audio'].includes(cat)) {
    previewModal.value = {
      visible: true,
      name: file.name,
      url: fullUrl,
      category: cat,
      mimeType: file.mimeType,
    }
  } else {
    window.open(fullUrl, '_blank')
  }
}

// 二维码
function showQR(file: FileItem) {
  const fullUrl = `${getBaseUrl()}${file.downloadUrl}`
  qrModal.value = {
    visible: true,
    title: `手机扫码下载 《${file.name}》`,
    tip: '新设备扫码后，输入本房间的房间码即可下载',
    url: fullUrl,
  }
}

async function showDeviceConnectQR() {
  if (!roomInviteUrl.value) await loadServerInfo()
  if (!roomInviteUrl.value) {
    showToast('未获取到局域网地址，请检查网络后重试')
    return
  }
  qrModal.value = {
    visible: true,
    title: '扫码加入当前房间',
    tip: '连接同一局域网后扫码，即可自动加入当前房间',
    url: roomInviteUrl.value,
  }
}

// 删除
async function deleteFile(file: FileItem) {
  if (!confirm(`确定要删除文件 《${file.name}》 吗？`)) return
  try {
    await api.deleteFile(file.name)
    showToast('文件已删除')
    await loadFiles()
  } catch {
    showToast('删除失败')
  }
}

let timer: any = null
let eventSource: EventSource | null = null
const isSseConnected = ref(false)
const presence = ref<RoomPresence | null>(null)

function setupEventSource() {
  if (typeof EventSource === 'undefined') return
  try {
    eventSource = new EventSource(`/api/rooms/${props.room.id}/events`)

    eventSource.onopen = () => {
      isSseConnected.value = true
      void loadClipboard()
    }

    eventSource.addEventListener('devices', (event: MessageEvent<string>) => {
      presence.value = JSON.parse(event.data) as RoomPresence
    })

    // Record updates refresh the list while preserving the local draft.
    eventSource.addEventListener('clipboard', () => {
      void loadClipboard()
    })

    // 实时文件库变动推送 (上传/删除立即同步)
    eventSource.addEventListener('files', () => {
      loadFiles()
    })

    eventSource.onerror = () => {
      presence.value = null
      isSseConnected.value = false
    }
  } catch (err) {
    console.warn('SSE 连接异常:', err)
  }
}

const isMobile = ref(typeof window !== 'undefined' ? window.innerWidth <= 768 : false)
function handleResize() {
  isMobile.value = window.innerWidth <= 768
}

onMounted(() => {
  window.addEventListener('resize', handleResize)
  window.addEventListener('paste', handlePaste)
  void Promise.all([loadFiles(), loadServerInfo(), loadClipboard()])
  setupEventSource()
  timer = setInterval(() => { void loadFiles(); void loadClipboard() }, 30000)
})

onUnmounted(() => {
  removeLeaveGuard()
  pendingNavigation?.(false)
  pendingNavigation = null
  controller.abort()
  window.removeEventListener('resize', handleResize)
  window.removeEventListener('paste', handlePaste)
  if (timer) clearInterval(timer)
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
})
</script>

<template>
  <div class="pixel-layout">
    <!-- 移动端专属顶部栏 (Mobile Top Bar) -->
    <header class="pixel-mobile-header">
      <div class="pixel-mobile-brand">
        <div class="pixel-brand-icon" style="width: 28px; height: 28px; padding: 2px;">
          <img src="/favicon.svg?v=bidirectional-1" alt="PixelDrop" style="width: 20px; height: 20px; image-rendering: pixelated;" />
        </div>
        <div style="display: flex; align-items: baseline; gap: 4px;">
          <span class="pixel-mobile-brand-title">PixelDrop</span>
          <span style="font-size: 0.62rem; font-weight: 800; color: #868e96;">闪传</span>
        </div>
      </div>

    </header>

    <!-- 1. 桌面端左侧像素 Sidebar -->
    <aside class="pixel-sidebar">
      <div class="pixel-sidebar-header">
        <div class="pixel-brand">
          <div class="pixel-brand-icon">
            <img src="/favicon.svg?v=bidirectional-1" alt="PixelDrop" style="width: 24px; height: 24px; image-rendering: pixelated;" />
          </div>
          <div style="display: flex; flex-direction: column;">
            <span class="pixel-brand-title">PixelDrop</span>
          </div>
        </div>

      </div>

      <!-- 像素导航菜单 (极简核心三大板块) -->
      <nav class="pixel-nav">
        <button
          class="pixel-nav-item"
          :class="{ active: currentMenu === 'files' }"
          @click="navigate('files')"
        >
          <span v-if="currentMenu === 'files'">▶</span>
          <Folder v-else :size="16" />
          <span>文件互传</span>
        </button>

        <button
          class="pixel-nav-item"
          :class="{ active: currentMenu === 'clipboard' }"
          @click="navigate('clipboard')"
        >
          <span v-if="currentMenu === 'clipboard'">▶</span>
          <ClipboardList v-else :size="16" />
          <span>信息</span>
        </button>

        <button
          class="pixel-nav-item"
          :class="{ active: currentMenu === 'devices' }"
          @click="navigate('devices')"
        >
          <span v-if="currentMenu === 'devices'">▶</span>
          <Smartphone v-else :size="16" />
          <span>设备连接</span>
        </button>
      </nav>

      <!-- 底部扫码接入 -->
      <div style="padding-top: 14px; border-top: 3px dashed var(--pixel-gray);">
        <button class="pixel-btn" style="width: 100%; padding: 8px;" @click="showDeviceConnectQR">
          <QrCode :size="14" style="margin-right: 6px;" />
          <span>手机扫码接入</span>
        </button>
      </div>
    </aside>

    <!-- 2. 右侧像素 Main Dashboard (居中容器) -->
    <main class="pixel-main">
      <div class="pixel-main-content">
        <div class="room-toolbar">
          <div class="room-code">
            <span>房间码</span>
            <strong>{{ room.code }}</strong>
            <button class="pixel-btn room-invite" @click="copyRoomInvite">
              <Copy :size="13" />复制房间邀请
            </button>
          </div>
          <button class="pixel-btn room-leave" :disabled="leaving" @click="showLeaveDialog">退出房间</button>
        </div>
        <textarea v-if="manualInvite" class="room-invite-text" aria-label="手动复制房间邀请"
          readonly rows="4" :value="manualInvite" @focus="($event.target as HTMLTextAreaElement).select()" />
        <template v-if="currentMenu === 'files'">
          <p class="file-retention-notice"><Clock3 :size="16" aria-hidden="true" />文件仅保留 3 天（72 小时），到期自动删除，请及时下载。</p>
          <!-- 上半部分：复古像素拖拽上传区 -->
          <section
            class="pixel-dropzone"
            :class="{ 'active-drag': isDragging }"
            @dragover.prevent="isDragging = true"
            @dragleave.prevent="isDragging = false"
            @drop.prevent="onDrop"
            @click="fileInputRef?.click()"
          >
            <input
              type="file"
              ref="fileInputRef"
              style="display: none;"
              multiple
              @change="onFileSelect"
            />
            <div class="pixel-dropzone-icon">
              <UploadCloud :size="24" />
            </div>
            <div class="pixel-dropzone-title">拖拽文件到此处，或点击浏览</div>
            <div class="pixel-dropzone-desc">
              支持任意类型文件 · 支持 Cmd/Ctrl+V 粘贴上传
            </div>
          </section>

          <!-- 下半部分：双栏像素卡片并排（严格视觉对齐） -->
          <div class="pixel-grid-cols">
            <!-- 左栏：正在传输 (Active Transfers) -->
            <div class="pixel-card" :class="{ 'active-transfer-card-empty': activeTransfers.length === 0 }">
              <div class="pixel-card-header">
                <div class="pixel-card-title">
                  <span>正在传输</span>
                  <span class="pixel-badge">{{ activeTransfers.length }}</span>
                </div>
                <span style="font-size: 0.72rem; font-weight: bold; color: #6c757d;">
                  {{ activeTransfers.length > 0 ? '传输队列中' : '空闲就绪' }}
                </span>
              </div>

              <div class="pixel-card-body">
                <div v-if="activeTransfers.length === 0" class="pixel-empty">
                  <Radio :size="24" style="opacity: 0.4; margin-bottom: 8px;" />
                  <div style="font-size: 0.84rem; font-weight: bold; color: var(--pixel-dark);">当前暂无传输任务</div>
                  <div style="font-size: 0.72rem; color: #868e96; margin-top: 3px;">
                    拖入或选择文件后将在此显示进度
                  </div>
                </div>

                <!-- 传输任务 -->
                <div
                  v-for="task in activeTransfers"
                  :key="task.id"
                  class="pixel-transfer-item"
                >
                  <div class="pixel-transfer-header">
                    <span class="pixel-transfer-name" :title="task.name">{{ task.name }}</span>
                    <span class="pixel-transfer-stats">
                      <span>{{ task.speed }}</span>
                      <span>•</span>
                      <span>{{ task.progress }}%</span>
                    </span>
                  </div>

                  <!-- 像素血条 / 经验条风格实时进度槽 -->
                  <div class="pixel-progress-wrap">
                    <div
                      class="pixel-progress-bar-fill"
                      :style="{ width: `${task.progress}%` }"
                      :class="{ 'is-error': task.status === 'error' }"
                    ></div>
                    <div class="pixel-progress-text">{{ task.progress }}%</div>
                  </div>

                  <div style="display: flex; justify-content: space-between; font-size: 0.7rem; font-family: monospace; color: #6c757d;">
                    <span>大小: {{ formatBytes(task.size) }}</span>
                    <span>{{ task.eta }}</span>
                  </div>
                </div>
              </div>
            </div>

            <!-- 右栏：历史文件 (Recent Files) -->
            <div class="pixel-card">
              <div class="pixel-card-header">
                <div class="pixel-card-title">
                  <span>历史文件</span>
                  <span class="pixel-badge">{{ displayFiles.length }}</span>
                </div>

                <div style="display: flex; align-items: center; gap: 6px;">
                  <div style="position: relative; display: flex; align-items: center;">
                    <Search :size="12" style="position: absolute; left: 8px; color: #868e96; pointer-events: none;" />
                    <input
                      v-model="searchQuery"
                      type="text"
                      placeholder="搜索文件名..."
                      class="pixel-input"
                    />
                  </div>
                  <button
                    class="pixel-btn pixel-btn-icon"
                    title="刷新文件"
                    @click="loadFiles"
                  >
                    <RefreshCw :size="12" :class="{ 'spin-anim': loading }" />
                  </button>
                </div>
              </div>

              <div class="pixel-card-body">
                <div v-if="displayFiles.length === 0" class="pixel-empty">
                  <Folder :size="24" style="opacity: 0.4; margin-bottom: 8px;" />
                  <div style="font-size: 0.84rem; font-weight: bold; color: var(--pixel-dark);">暂无历史文件</div>
                  <div style="font-size: 0.72rem; color: #868e96; margin-top: 3px;">
                    通过上方区域上传文件
                  </div>
                </div>

                <!-- 历史文件行 -->
                <div
                  v-for="file in pagedFiles"
                  :key="file.name"
                  class="pixel-file-row"
                >
                  <div class="pixel-file-left">
                    <div class="pixel-file-icon">
                      <ImageIcon v-if="getFileCategory(file.name, file.mimeType) === 'image'" :size="16" />
                      <VideoIcon v-else-if="getFileCategory(file.name, file.mimeType) === 'video'" :size="16" />
                      <MusicIcon v-else-if="getFileCategory(file.name, file.mimeType) === 'audio'" :size="16" />
                      <ArchiveIcon v-else-if="getFileCategory(file.name, file.mimeType) === 'archive'" :size="16" />
                      <FileCodeIcon v-else-if="getFileCategory(file.name, file.mimeType) === 'code'" :size="16" />
                      <FileText v-else-if="['pdf', 'doc'].includes(getFileCategory(file.name, file.mimeType))" :size="16" />
                      <GenericFile v-else :size="16" />
                    </div>

                    <div class="pixel-file-details">
                      <div class="pixel-file-name" :title="file.name">{{ file.name }}</div>
                      <div class="pixel-file-meta">
                        <span>{{ file.humanSize }}</span>
                        <span>•</span>
                        <span>{{ formatTime(file.modTime) }}</span>
                      </div>
                    </div>
                  </div>

                  <div class="pixel-file-actions">
                    <!-- 预览 -->
                    <button
                      v-if="['image', 'video', 'audio'].includes(getFileCategory(file.name, file.mimeType))"
                      class="pixel-btn pixel-btn-icon"
                      title="在线预览"
                      @click="openPreview(file)"
                    >
                      <Eye :size="13" />
                    </button>

                    <!-- 复制下载链接 -->
                    <button
                      class="pixel-btn pixel-btn-icon"
                      title="复制下载链接"
                      @click="copyDownloadLink(file)"
                    >
                      <Copy :size="13" />
                    </button>

                    <!-- 二维码 (移动端隐藏以给操作腾出宽裕空间) -->
                    <button
                      class="pixel-btn pixel-btn-icon btn-hide-on-mobile"
                      title="手机扫码下载"
                      @click="showQR(file)"
                    >
                      <QrCode :size="13" />
                    </button>

                    <!-- 下载 -->
                    <button
                      class="pixel-btn pixel-btn-icon"
                      title="下载文件"
                      @click="downloadFile(file)"
                    >
                      <Download :size="13" />
                    </button>

                    <!-- 删除 -->
                    <button
                      class="pixel-btn pixel-btn-icon pixel-btn-danger"
                      title="删除文件"
                      @click="deleteFile(file)"
                    >
                      <Trash2 :size="13" />
                    </button>
                  </div>
                </div>
              </div>

              <!-- 历史文件专属像素分页器 (复古掌机风格) -->
              <div v-if="displayFiles.length > 0" class="pixel-card-footer pixel-pagination">
                <button
                  class="pixel-btn pixel-page-btn"
                  :disabled="currentPage <= 1"
                  @click="prevPage"
                  title="上一页"
                >
                  <span>◀ 上一页</span>
                </button>

                <div class="pixel-page-info">
                  <span class="pixel-page-current">第 {{ currentPage }} / {{ totalPages }} 页</span>
                  <span class="pixel-page-count">（共 {{ displayFiles.length }} 项）</span>
                </div>

                <button
                  class="pixel-btn pixel-page-btn"
                  :disabled="currentPage >= totalPages"
                  @click="nextPage"
                  title="下一页"
                >
                  <span>下一页 ▶</span>
                </button>
              </div>
            </div>
          </div>
        </template>

        <template v-else-if="currentMenu === 'clipboard'">
          <p class="file-retention-notice"><Clock3 :size="16" aria-hidden="true" />共享记录保留 3 天，最多 200 条；满额后新增会顶掉最早的记录。</p>
          <div class="clipboard-workspace">
            <form class="pixel-card pixel-card-standalone clipboard-compose" @submit.prevent="saveClipboard">
              <div class="pixel-card-header"><h2 class="pixel-card-title">分享文字</h2></div>
              <div class="clipboard-compose-body">
                <label for="clipboard-draft">每次发送会新增一条记录</label>
                <textarea id="clipboard-draft" v-model="clipboardContent" :aria-invalid="clipboardTooLong"
                  aria-describedby="clipboard-length"
                  placeholder="输入文字、网址或代码，分享给房间内的设备…"></textarea>
                <p id="clipboard-length" class="clipboard-length" :class="{ 'clipboard-length-exceeded': clipboardTooLong }">
                  {{ clipboardCharacterCount.toLocaleString() }} / {{ clipboardCharacterLimit.toLocaleString() }} 字符
                  <span v-if="clipboardTooLong">，请删减后发送</span>
                </p>
                <div class="clipboard-compose-actions">
                  <button type="button" class="pixel-btn" :disabled="!clipboardContent" @click="clipboardContent = ''">清空输入</button>
                  <button type="submit" class="pixel-btn pixel-btn-primary" :disabled="clipboardSaving || !clipboardContent.trim() || clipboardTooLong">
                    {{ clipboardSaving ? '正在发送…' : '发送到房间' }}
                  </button>
                </div>
              </div>
            </form>

            <section class="pixel-card pixel-card-standalone clipboard-history" aria-labelledby="clipboard-history-title">
              <div class="pixel-card-header">
                <h2 id="clipboard-history-title" class="pixel-card-title">共享记录<span class="pixel-badge">{{ clipboardItems.length }} / 200</span></h2>
                <button class="pixel-btn pixel-btn-icon" title="刷新共享记录" aria-label="刷新共享记录" @click="loadClipboard">
                  <RefreshCw :size="14" :class="{ 'spin-anim': clipboardLoading }" />
                </button>
              </div>
              <p class="clipboard-sync" role="status">{{ isSseConnected ? '● 实时同步已连接' : '○ 正在重新连接…' }}</p>
              <div v-if="!clipboardItems.length" class="pixel-empty">
                <ClipboardList :size="26" /><p>{{ clipboardLoading ? '正在加载记录…' : '还没有共享记录' }}</p>
              </div>
              <ol v-else class="clipboard-records">
                <li v-for="item in pagedClipboard" :key="item.id" class="clipboard-record">
                  <div class="clipboard-record-header">
                    <time :datetime="item.createdAt">{{ formatTime(item.createdAt) }}</time>
                    <div class="pixel-file-actions">
                      <button class="pixel-btn pixel-btn-icon" title="复制记录" aria-label="复制记录" @click="copyClipboardItem(item)"><Copy :size="14" /></button>
                      <button class="pixel-btn pixel-btn-icon pixel-btn-danger" title="删除记录" aria-label="删除记录" @click="deleteClipboardItem(item)"><Trash2 :size="14" /></button>
                    </div>
                  </div>
                  <pre>{{ item.content }}</pre>
                  <p class="clipboard-expiry">{{ formatTime(item.expiresAt) }} 到期</p>
                </li>
              </ol>
              <div v-if="clipboardPages > 1" class="pixel-card-footer pixel-pagination">
                <button class="pixel-btn pixel-page-btn" :disabled="clipboardPage === 1" @click="clipboardPage--">上一页</button>
                <span class="pixel-page-info">第 {{ clipboardPage }} / {{ clipboardPages }} 页</span>
                <button class="pixel-btn pixel-page-btn" :disabled="clipboardPage === clipboardPages" @click="clipboardPage++">下一页</button>
              </div>
            </section>
          </div>
        </template>

        <!-- 视图 C: 设备连接与服务信息 -->
        <template v-else-if="currentMenu === 'devices'">
          <div class="device-panels">
            <div class="pixel-card pixel-card-standalone pixel-device-card">
              <div>
                <h2 class="pixel-device-title">扫码加入当前房间</h2>
                <p class="pixel-device-subtitle">
                  连接同一局域网后扫码，即可自动加入当前房间。连续 3 天无人使用且内容已清空后，房间自动解散。
                </p>
              </div>

              <div class="pixel-device-body">
                <div class="pixel-qr-wrapper">
                  <qrcode-vue v-if="roomInviteUrl" :value="roomInviteUrl" :size="isMobile ? 150 : 190" level="M" />
                  <span v-else role="status">正在获取连接地址…</span>
                </div>

              </div>
            </div>
            <section class="pixel-card pixel-card-standalone room-presence" aria-labelledby="online-title">
              <header class="pixel-card-header">
                <h2 id="online-title" class="pixel-card-title">在线设备</h2>
                <span v-if="presence" class="pixel-badge">{{ presence.devices.length }} 台</span>
              </header>
              <ul v-if="presence" class="online-list">
                <li v-for="device in presence.devices" :key="device.id">
                  <span class="online-dot" aria-hidden="true"></span>
                  <div>
                    <strong>{{ device.name }}</strong>
                    <span class="online-address">{{ device.address }}</span>
                  </div>
                  <span v-if="device.id === presence.self" class="online-self">本机</span>
                </li>
              </ul>
              <p v-else class="presence-status" role="status">正在连接房间…</p>
            </section>
          </div>
        </template>
      </div>
    </main>

    <!-- 移动端专属吸底导航栏 (Mobile Bottom Bar) -->
    <nav class="pixel-mobile-bottom-nav">
      <button
        class="pixel-bottom-nav-item"
        :class="{ active: currentMenu === 'files' }"
        @click="navigate('files')"
      >
        <Folder :size="18" />
        <span>文件互传</span>
      </button>

      <button
        class="pixel-bottom-nav-item"
        :class="{ active: currentMenu === 'clipboard' }"
        @click="navigate('clipboard')"
      >
        <ClipboardList :size="18" />
        <span>信息</span>
      </button>

      <button
        class="pixel-bottom-nav-item"
        :class="{ active: currentMenu === 'devices' }"
        @click="navigate('devices')"
      >
        <Smartphone :size="18" />
        <span>设备连线</span>
      </button>
    </nav>

    <dialog ref="leaveDialog" class="pixel-modal-card room-leave-dialog"
      aria-labelledby="leave-title" aria-describedby="leave-description" @cancel.prevent="cancelLeave">
      <div class="pixel-modal-header">
        <h2 id="leave-title">退出前，请保存房间码</h2>
        <button type="button" class="pixel-btn pixel-btn-icon" aria-label="关闭退出提示"
          :disabled="leaving" @click="cancelLeave"><X :size="14" /></button>
      </div>
      <p id="leave-description">重新加入时需要房间码或二维码，请先保存。</p>
      <div class="room-leave-code">
        <code class="room-leave-code-value" aria-label="当前房间码">{{ room.code }}</code>
        <button type="button" class="pixel-btn" @click="copyLeaveCode">
          <Check v-if="leaveCodeCopied" :size="15" /><Copy v-else :size="15" />
          {{ leaveCodeCopied ? '已复制' : '复制房间码' }}
        </button>
      </div>
      <div v-if="roomInviteUrl" class="room-leave-qr">
        <qrcode-vue :value="roomInviteUrl" :size="164" :margin="4" level="M" />
        <p>截图保存这个二维码，之后扫码可自动重新加入房间。</p>
      </div>
      <p v-else class="room-leave-qr-pending" role="status">
        {{ leaveQrLoading ? '正在获取房间二维码…' : '暂未获取到房间二维码，请先复制保存房间码。' }}
      </p>
      <p v-if="leaveCopyError" class="room-leave-copy-error" role="status">{{ leaveCopyError }}</p>
      <p class="room-lifecycle-note">房间连续 3 天无人使用且内容已清空后，会自动解散，原房间码和二维码随之失效。</p>
      <div class="room-leave-actions">
        <button type="button" class="pixel-btn" autofocus :disabled="leaving" @click="cancelLeave">继续留在房间</button>
        <button type="button" class="pixel-btn pixel-btn-primary" :disabled="leaving" @click="leaveRoom">
          {{ leaving ? '正在退出…' : '已保存，确认退出' }}
        </button>
      </div>
    </dialog>

    <!-- 弹窗：二维码 (像素对话框) -->
    <div v-if="qrModal.visible" class="pixel-modal-mask" @click.self="qrModal.visible = false">
      <div class="pixel-modal-card">
        <div class="pixel-modal-header">
          <h3 style="font-size: 0.95rem; font-weight: 800;">{{ qrModal.title }}</h3>
          <button class="pixel-btn pixel-btn-icon" @click="qrModal.visible = false">
            <X :size="14" />
          </button>
        </div>

        <div style="display: flex; flex-direction: column; align-items: center; padding: 14px 0;">
          <div style="padding: 10px; border: 3px solid var(--pixel-dark); box-shadow: 4px 4px 0 var(--pixel-dark); background: #ffffff;">
            <qrcode-vue :value="qrModal.url" :size="190" level="M" />
          </div>
          <p style="margin-top: 14px; font-size: 0.82rem; font-weight: bold; color: var(--pixel-dark); text-align: center;">
            {{ qrModal.tip }}
          </p>
          <p style="font-size: 0.74rem; color: #6c757d; margin-top: 4px; word-break: break-all; max-width: 90%; text-align: center; font-family: monospace;">
            {{ qrModal.url }}
          </p>
        </div>
      </div>
    </div>

    <!-- 弹窗：在线预览 (像素大图视窗) -->
    <div v-if="previewModal.visible" class="pixel-modal-mask" @click.self="previewModal.visible = false">
      <div class="pixel-modal-card" style="max-width: 760px;">
        <div class="pixel-modal-header">
          <h3 style="font-size: 0.9rem; font-weight: 800; max-width: 85%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
            {{ previewModal.name }}
          </h3>
          <button class="pixel-btn pixel-btn-icon" @click="previewModal.visible = false">
            <X :size="14" />
          </button>
        </div>

        <div style="display: flex; align-items: center; justify-content: center; max-height: 65vh; overflow: auto; padding: 8px 0;">
          <img
            v-if="previewModal.category === 'image'"
            :src="previewModal.url"
            :alt="previewModal.name"
            style="max-width: 100%; max-height: 60vh; object-fit: contain; border: 2px solid var(--pixel-dark);"
          />
          <video
            v-else-if="previewModal.category === 'video'"
            controls
            autoplay
            :src="previewModal.url"
            style="width: 100%; max-height: 60vh; border: 2px solid var(--pixel-dark);"
          ></video>
          <audio
            v-else-if="previewModal.category === 'audio'"
            controls
            autoplay
            :src="previewModal.url"
            style="width: 100%;"
          ></audio>
        </div>
      </div>
    </div>

    <!-- 像素风格 Toast -->
    <div class="pixel-toast-shelf">
      <div v-for="t in toasts" :key="t.id" class="pixel-toast-box">
        <span>{{ t.message }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.spin-anim {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}
</style>
