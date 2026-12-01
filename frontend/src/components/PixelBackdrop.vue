<script setup lang="ts">
import { onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { drawBattle, randomBattleAction, type BattleAction, type BattleActionKind, type BattleFrame } from './pixelBattle'

const canvas = ref<HTMLCanvasElement | null>(null)
const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
const pointer = { x: -1000, y: -1000 }
const pixels = Array.from({ length: 32 }, () => ({
  x: Math.random(),
  y: Math.random(),
  speed: 5 + Math.random() * 9,
  phase: Math.random() * Math.PI * 2,
}))
let battleOffset = 0
let lastSkill = -1000
let nextAutomaticAction = 900
let previousAction: BattleActionKind | undefined
let action: (BattleAction & { started: number; tempo: number }) | undefined
const fighters = shallowRef<BattleFrame | null>(null)
const reducedMotion = ref(motion.matches)

function activate(kind: BattleActionKind, x = width / 2, y = 50, tempo = 1) {
  if (motion.matches || !fighters.value || elapsed - lastSkill < 180) return
  action = {
    kind, age: 0, started: elapsed, x, y, tempo,
    knight: (fighters.value.knight.x + fighters.value.knight.width / 2) / width,
    monster: (fighters.value.monster.x + fighters.value.monster.width / 2) / width,
  }
  lastSkill = elapsed
  previousAction = kind
}

const ripples: { x: number; y: number; started: number }[] = []
let context: CanvasRenderingContext2D | null = null
let width = 0
let height = 0
let frame = 0
let lastFrame = 0
let elapsed = 0

function resize() {
  if (!canvas.value) return
  action = undefined
  nextAutomaticAction = elapsed + 900
  width = window.innerWidth
  height = window.innerHeight
  const ratio = Math.min(window.devicePixelRatio || 1, 2)
  canvas.value.width = Math.round(width * ratio)
  canvas.value.height = Math.round(height * ratio)
  context = canvas.value.getContext('2d')
  context?.setTransform(ratio, 0, 0, ratio, 0, 0)
  if (motion.matches) draw(0)
}

function trackPointer(event: PointerEvent) {
  pointer.x = event.clientX
  pointer.y = event.clientY
}

function clearPointer() {
  pointer.x = -1000
  pointer.y = -1000
}

function pulse(event: PointerEvent) {
  if (motion.matches || !event.isPrimary || event.button !== 0) return
  const target = event.target
  if (!(target instanceof Element) || !target.closest('.landing') || target.closest('.landing-shell, .battle-character')) return
  ripples.push({ x: event.clientX, y: event.clientY, started: elapsed })
  if (ripples.length > 6) ripples.shift()
  activate('target', event.clientX, event.clientY)
}

function draw(delta: number) {
  if (!context) return
  const ctx = context
  ctx.clearRect(0, 0, width, height)
  for (const pixel of pixels) {
    pixel.y -= delta * pixel.speed / Math.max(height, 1)
    if (pixel.y < 0) pixel.y = 1
    let x = pixel.x * width + Math.sin(elapsed / 4000 + pixel.phase) * 14
    let y = pixel.y * height
    const dx = x - pointer.x
    const dy = y - pointer.y
    const distance = Math.hypot(dx, dy)
    if (!motion.matches && distance < 130) {
      const offset = (1 - distance / 130) * 28
      x += dx / Math.max(distance, 1) * offset
      y += dy / Math.max(distance, 1) * offset
    }
    x = Math.round(x / 4) * 4
    y = Math.round(y / 4) * 4
    const opacity = 0.12 + (Math.sin(elapsed / 1800 + pixel.phase) + 1) * 0.045
    ctx.fillStyle = `rgba(91, 117, 75, ${opacity})`
    ctx.fillRect(x, y, 4, 4)
    ctx.fillStyle = 'rgba(91, 117, 75, 0.055)'
    ctx.fillRect(x, y + 8, 4, 8)
  }
  if (action) {
    action.age = (elapsed - action.started) / 1000 * action.tempo
    battleOffset += delta * 1000
    if (action.age >= 2.4) {
      action = undefined
      nextAutomaticAction = elapsed + 450 + Math.random() * 850
    }
  }
  if (!action && !motion.matches && elapsed >= nextAutomaticAction) {
    activate(randomBattleAction(previousAction), width / 2, 50, 0.85 + Math.random() * 0.3)
  }
  fighters.value = drawBattle(ctx, width, elapsed - battleOffset, motion.matches, action)
  for (let index = ripples.length - 1; index >= 0; index--) {
    const ripple = ripples[index]!
    const progress = (elapsed - ripple.started) / 900
    if (progress >= 1) {
      ripples.splice(index, 1)
      continue
    }
    const radius = 12 + progress * 92
    ctx.fillStyle = `rgba(91, 117, 75, ${(1 - progress) * 0.42})`
    for (let dot = 0; dot < 16; dot++) {
      const angle = dot * Math.PI / 8
      const x = Math.round((ripple.x + Math.cos(angle) * radius) / 8) * 8
      const y = Math.round((ripple.y + Math.sin(angle) * radius) / 8) * 8
      ctx.fillRect(x, y, 4, 4)
    }
  }
}

function animate(time: number) {
  frame = requestAnimationFrame(animate)
  if (!lastFrame) lastFrame = time
  const delta = time - lastFrame
  if (delta < 1000 / 30) return
  lastFrame = time
  const seconds = Math.min(delta / 1000, 0.05)
  elapsed += seconds * 1000
  draw(seconds)
}

function updatePlayback() {
  cancelAnimationFrame(frame)
  lastFrame = 0
  ripples.length = 0
  reducedMotion.value = motion.matches
  if (motion.matches) action = undefined
  if (motion.matches) draw(0)
  else if (!document.hidden) frame = requestAnimationFrame(animate)
}

onMounted(() => {
  resize()
  updatePlayback()
  window.addEventListener('resize', resize)
  window.addEventListener('pointermove', trackPointer, { passive: true })
  window.addEventListener('pointerdown', pulse, { passive: true })
  window.addEventListener('blur', clearPointer)
  document.addEventListener('pointerleave', clearPointer)
  document.addEventListener('visibilitychange', updatePlayback)
  motion.addEventListener('change', updatePlayback)
})

onUnmounted(() => {
  cancelAnimationFrame(frame)
  window.removeEventListener('resize', resize)
  window.removeEventListener('pointermove', trackPointer)
  window.removeEventListener('pointerdown', pulse)
  window.removeEventListener('blur', clearPointer)
  document.removeEventListener('pointerleave', clearPointer)
  document.removeEventListener('visibilitychange', updatePlayback)
  motion.removeEventListener('change', updatePlayback)
})
</script>

<template>
  <canvas ref="canvas" class="pixel-backdrop" aria-hidden="true"></canvas>
  <template v-if="fighters && !reducedMotion">
    <button class="battle-character" aria-label="战士连击" title="点击战士，触发三连击"
      :style="{ left: fighters.knight.x + 'px', top: fighters.knight.y + 'px', width: fighters.knight.width + 'px', height: fighters.knight.height + 'px' }"
      @click="activate('combo')"></button>
    <button class="battle-character" aria-label="闪避怪物并反击" title="点击怪物，触发闪避反击"
      :style="{ left: fighters.monster.x + 'px', top: fighters.monster.y + 'px', width: fighters.monster.width + 'px', height: fighters.monster.height + 'px' }"
      @click="activate('counter')"></button>
  </template>
</template>

<style scoped>
.pixel-backdrop {
  position: fixed;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 0;
}
.battle-character {
  position: fixed;
  z-index: 0;
  padding: 0;
  background: transparent;
  border: 0;
  cursor: var(--pixel-hand-cursor);
}
.battle-character:hover {
  outline: 2px dashed rgba(91, 117, 75, 0.5);
  outline-offset: 3px;
}
.battle-character:focus-visible {
  outline: 3px solid #4f9f9c;
  outline-offset: 3px;
}
</style>
