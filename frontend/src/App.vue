<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import axios from 'axios'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, DoorOpen, FolderPlus, LockKeyhole, Wifi } from '@lucide/vue'
import RoomWorkspace from './RoomWorkspace.vue'
import PixelBackdrop from './components/PixelBackdrop.vue'
import { enterRoom, restoreRoom } from './api'
import type { Room } from './types'

const route = useRoute()
const router = useRouter()
const room = ref<Room | null>(null)
const roomStorageKey = 'pixeldrop-room-id'
function rememberedRoom(): string | null {
  try { return localStorage.getItem(roomStorageKey) } catch { return null }
}
function rememberRoom(id: string | null) {
  try {
    if (id) localStorage.setItem(roomStorageKey, id)
    else localStorage.removeItem(roomStorageKey)
  } catch {
    // The room URL still restores the session when browser storage is unavailable.
  }
}
const restoring = ref(false)
const restoreError = ref('')
let restoreController: AbortController | null = null

async function resumeRoom() {
  restoreController?.abort()
  restoring.value = false
  restoreError.value = ''
  const routeRoomId = route.params.roomId
  const id = typeof routeRoomId === 'string' ? routeRoomId : rememberedRoom()
  if (typeof id !== 'string') {
    room.value = null
    return
  }
  if (room.value?.id === id) {
    if (typeof routeRoomId !== 'string') {
      await router.replace({ name: 'workspace', params: { roomId: id, menu: 'files' } })
    }
    return
  }
  room.value = null
  const controller = new AbortController()
  restoreController = controller
  restoring.value = true
  try {
    const restored = await restoreRoom(id, controller.signal)
    if (!controller.signal.aborted) {
      room.value = restored
      rememberRoom(restored.id)
      if (typeof routeRoomId !== 'string') {
        await router.replace({ name: 'workspace', params: { roomId: restored.id, menu: 'files' } })
      }
    }
  } catch (err) {
    if (controller.signal.aborted) return
    if (axios.isAxiosError(err) && err.response?.status === 401) {
      rememberRoom(null)
      room.value = null
      error.value = typeof routeRoomId === 'string' ? '房间会话已失效，请输入房间码重新加入' : ''
      await router.replace({ name: 'entry' })
    } else {
      restoreError.value = '连接房间失败，请检查网络后重试'
    }
  } finally {
    if (!controller.signal.aborted) restoring.value = false
  }
}

function leaveRoom() {
  restoreController?.abort()
  room.value = null
  rememberRoom(null)
  restoring.value = false
  restoreError.value = ''
  error.value = ''
  code.value = ''
  void router.replace({ name: 'entry' })
}

const code = ref('')
const error = ref('')
const busy = ref<'create' | 'join' | null>(null)
const canJoin = computed(() => !busy.value && code.value.trim().length === 6)
const downloadTarget = new URLSearchParams(location.hash.slice(1))
const file = ref(downloadTarget.get('file'))
watch(() => route.params.roomId, (id, previousId) => {
  if (new URLSearchParams(location.hash.slice(1)).has('invite')) return
  if (typeof id !== 'string' && typeof previousId === 'string') {
    restoreController?.abort()
    restoring.value = false
    restoreError.value = ''
    room.value = null
    rememberRoom(null)
    return
  }
  void resumeRoom()
}, { immediate: true })

function openInvitation() {
  const invite = new URLSearchParams(location.hash.slice(1)).get('invite')
  if (invite === null) return
  // A link opened in this tab starts a fresh workspace, including when an entry request is pending.
  if (room.value || busy.value) {
    location.reload()
    return
  }
  restoreController?.abort()
  restoring.value = false
  history.replaceState(history.state, '', location.pathname + location.search)
  downloadTarget.delete('room')
  file.value = null
  code.value = invite
  if (canJoin.value) {
    void enter('join')
  } else {
    error.value = '邀请链接中的房间码无效，请手动输入 6 位房间码'
  }
}

onMounted(() => {
  openInvitation()
  window.addEventListener('hashchange', openInvitation)
})
onUnmounted(() => {
  restoreController?.abort()
  window.removeEventListener('hashchange', openInvitation)
})

async function enter(action: 'create' | 'join') {
  if (busy.value || (action === 'join' && !canJoin.value)) return
  error.value = ''
  restoreController?.abort()
  busy.value = action
  try {
    const entered = action === 'create'
      ? await enterRoom()
      : await enterRoom(code.value, downloadTarget.get('room') ?? undefined)
    room.value = entered
    rememberRoom(entered.id)
    await router.push({ name: 'workspace', params: { roomId: entered.id, menu: 'files' } })
    if (action === 'join' && file.value && downloadTarget.get('room') === entered.id) {
      const link = document.createElement('a')
      link.href = `/api/rooms/${entered.id}/download/${encodeURIComponent(file.value)}`
      link.download = file.value
      document.body.append(link)
      link.click()
      link.remove()
    }
    code.value = ''
    if (downloadTarget.has('room')) {
      downloadTarget.delete('room')
      file.value = null
    }
  } catch (err) {
    error.value = axios.isAxiosError(err) && err.response?.data?.message ||
      '连接失败，请检查网络后重试'
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <main v-if="restoring || restoreError" class="room-entry">
    <section class="pixel-card room-entry-card">
      <div class="room-entry-body" role="status">
        <p>{{ restoring ? '正在恢复房间…' : restoreError }}</p>
        <button v-if="restoreError" class="pixel-btn room-action" @click="resumeRoom">重新连接</button>
      </div>
    </section>
  </main>
  <RoomWorkspace v-else-if="room" :key="room.id" :room="room" @leave="leaveRoom" />
  <main v-else class="landing">
    <PixelBackdrop />
    <div class="landing-shell">
      <header class="landing-header">
        <a class="landing-brand" href="/" aria-label="PixelDrop 闪传首页">
          <img src="/favicon.svg?v=bidirectional-1" alt="" width="32" height="32" />
          <span>PixelDrop<span class="landing-brand-cn">闪传</span></span>
        </a>
        <span class="landing-network"><span class="console-power" aria-hidden="true"></span><Wifi :size="15" />局域网互传</span>
      </header>

      <div class="console-display">
        <section class="landing-intro" aria-labelledby="landing-title">
          <h1 id="landing-title">文件与文字，<br class="landing-mobile-break" />在设备间自由传递。</h1>
          <p>电脑、手机、平板，加入同一房间即可互传。</p>
        </section>

        <div class="pixel-card landing-actions">
          <section class="landing-create" aria-labelledby="create-title">
            <span class="landing-icon landing-icon-create"><FolderPlus :size="27" :stroke-width="2" /></span>
            <h2 id="create-title">创建一个房间</h2>
            <p>开启一处共享空间，<br />邀请其他设备一起传文件、同步文字。</p>
            <button class="pixel-btn pixel-btn-primary landing-button" :disabled="!!busy" @click="enter('create')">
              <span>{{ busy === 'create' ? '正在创建…' : '创建房间' }}</span><ArrowRight :size="18" />
            </button>
            <span class="landing-action-note">创建后即可分享邀请链接或二维码</span>
          </section>

          <form class="landing-join" @submit.prevent="enter('join')" aria-labelledby="join-title">
            <span class="landing-icon landing-icon-join"><DoorOpen :size="26" :stroke-width="2" /></span>
            <h2 id="join-title">加入已有房间</h2>
            <p v-if="file" class="landing-download">输入房间码，加入后下载「{{ file }}」。</p>
            <p v-else>已收到邀请？<br />输入对方分享的 6 位房间码。</p>
            <label class="landing-input-label" for="room-code">房间码</label>
            <input id="room-code" class="pixel-input" v-model="code" placeholder="输入 6 位房间码" required maxlength="6"
              autocomplete="off" autocapitalize="characters" :spellcheck="false"
              :aria-invalid="!!error" :aria-describedby="error ? 'entry-error' : undefined" @input="error = ''" />
            <button type="submit" class="pixel-btn landing-button landing-button-secondary" :disabled="!canJoin">
              <span>{{ busy === 'join' ? '正在加入…' : '加入房间' }}</span><ArrowRight :size="18" />
            </button>
          </form>
          <p v-if="error" id="entry-error" role="alert" class="landing-error">{{ error }}</p>
        </div>

      </div>

      <div class="console-controls" aria-hidden="true">
        <div class="console-dpad"><span></span></div>
        <div class="console-speaker"><i></i><i></i><i></i><i></i><i></i></div>
        <div class="console-game-buttons"><span></span><span></span></div>
      </div>

      <footer class="landing-footer">
        <span><LockKeyhole :size="14" />文件与剪贴板仅在房间内共享</span>
        <span>请将设备连接到同一局域网</span>
      </footer>
    </div>
  </main>
</template>
