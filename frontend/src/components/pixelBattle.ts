type Palette = Record<string, string>
type Fighter = 'knight' | 'monster'
export type BattleActionKind = 'combo' | 'counter' | 'target' | 'jump' | 'shield' | 'dash' | 'barrage' | 'clash'

const automaticActions: BattleActionKind[] = ['combo', 'counter', 'jump', 'shield', 'dash', 'barrage', 'clash']

export function randomBattleAction(previous?: BattleActionKind, random = Math.random): BattleActionKind {
  const choices = automaticActions.filter(kind => kind !== previous)
  return choices[Math.floor(random() * choices.length)]!
}

export interface BattleAction {
  kind: BattleActionKind
  age: number
  knight: number
  monster: number
  x: number
  y: number
}

export interface BattleFrame {
  knight: { x: number; y: number; width: number; height: number }
  monster: { x: number; y: number; width: number; height: number }
}


// Original pixel art. Empty cells stay transparent and each palette is shared
// by all animation poses so the silhouettes remain readable while moving.
const knight = [
  '.......cc...............',
  '......cCCc..............',
  '.....cCCc...............',
  '......ooooooo...........',
  '.....oSSSSSSSo..........',
  '....oSssssSSSSo.........',
  '....oSSooooSSSo.........',
  '....oSoVVVVVVSo.........',
  '....oSSooooSSSo.........',
  '.....oSSSSSSSo..........',
  '...rrroooooooo..........',
  '..rRRrrraaaoSSoo........',
  '.rRRrrroSSSSSSSSo.......',
  'rRRrr.oSssSccSssSo......',
  '.rRr..oSSSSCCSSSSo......',
  '..rr..oSssSccSssSo......',
  '.rr...ooSSSSSSSSoo......',
  '......oSSooooSSSo.......',
  '......oSSSaaSSSSo.......',
  '.......ooooooooo........',
  '.......oSSooSSSo........',
  '.......oSSooSSSo........',
]
const monster = [
  '........................................',
  '........................................',
  '.........................o..............',
  '......................oooooosoo.........',
  '.................o....oossssssoo........',
  '.............o...o....ooossssssoooooo...',
  '.............ooooo....ooommmmeemmmmmmo..',
  '..............ooDo..oooommmmmmmmmmmmooo.',
  '..............ooDD.ooooommmmmmmmmmmmmmo.',
  '..............oDDD.ooooooooomoowoowosoo.',
  '............oooDDDoommmmmossssssssssooo.',
  '........o...o.ooDDoommmmmmoossssssss....',
  '.........oooo..oDoommmmmooooosooo.......',
  '.........ooDo...ooommmmsmoomm...........',
  '..........oDD...oommmmmsmoommowo........',
  '........oooDD..ooommmmmsooooooooo.......',
  '.........ooDDDooommmmmssooooooooo.......',
  '..........ooDDooomssmmssHsoossssw.......',
  '........o.ooDooommssmmssHHmoosoooo......',
  'o.....oooo.ooooommmmmmsHHHsmoo..........',
  'oo....oooo...ooommmmmssHHHHmmoo.........',
  '.oo....oDoo..ooomttmmsssHHssmoo.........',
  '.ooo.oooDDoooooomttmoooooosmmoo.........',
  '..omooooDDDDooooommoommmmoomoo..........',
  '..ooooooooDoooooooooommmmoomoo..........',
  '...odoooooooooooooooommmmmoooo..........',
  '....oddoossssoooooooommmmoooo...........',
  '....oodoosssoommmooooommoooooo..........',
  '.......ooooooommmwoooommmmwmowo.........',
  '............ooooooooo.oooooooooo........',
]
const knightLegs = [
  ['......oSSo..oSSo........', '.....oSSo....oSSo.......', '....ooooo....ooooo......'],
  ['.......oSSo.oSSo........', '........oSSoooo........', '.........ooooSSo.......'],
  ['......oSSo..oSSo........', '.....oSSo....oSSo.......', '.....ooooo...ooooo......'],
  ['.......oSSooSSo.........', '......oSSoooo...........', '.....ooooSSo............'],
]
const knightColors: Palette = {
  o: '#253b49', S: '#b9ccd3', s: '#5c8797', c: '#368caa', C: '#7de6df',
  V: '#9cfff0', r: '#8c4f3f', R: '#cc7955', a: '#c1a76b',
}
const monsterColors: Palette = {
  o: '#26312d', m: '#45534b', s: '#627266', H: '#83907c',
  D: '#a2b3a3', d: '#718978', e: '#e7c276', w: '#e1dfc7', t: '#344039',
}

function interpolate(from: number, to: number, progress: number) {
  const clamped = Math.max(0, Math.min(1, progress))
  return from + (to - from) * clamped
}

function position(time: number) {
  const keyframes = [
    [0, 0.18], [1.1, 0.32], [3.6, 0.32], [4.5, 0.43],
    [5.8, 0.43], [6.5, 0.25], [10.6, 0.25], [12, 0.18],
  ]
  for (let index = 1; index < keyframes.length; index++) {
    const [endTime, end] = keyframes[index]!
    const [startTime, start] = keyframes[index - 1]!
    if (time <= endTime!) {
      return interpolate(start!, end!, (time - startTime!) / (endTime! - startTime!))
    }
  }
  return 0.18
}

function sprite(ctx: CanvasRenderingContext2D, rows: string[], colors: Palette) {
  for (const [y, row] of rows.entries()) {
    for (let x = 0; x < row.length; x++) {
      const color = colors[row[x]!]
      if (!color) continue
      ctx.fillStyle = color
      ctx.fillRect(x, y, 1, 1)
    }
  }
}

function impact(ctx: CanvasRenderingContext2D, x: number, y: number, progress: number, color: string, size: number) {
  if (progress < 0 || progress > 1) return
  ctx.save()
  ctx.globalAlpha = 1 - progress
  ctx.fillStyle = color
  for (let index = 0; index < 10; index++) {
    const angle = index * Math.PI / 5
    const radius = 4 + progress * size
    ctx.fillRect(Math.round(x + Math.cos(angle) * radius), Math.round(y + Math.sin(angle) * radius), 4, 4)
  }
  ctx.restore()
}

function fighter(
  ctx: CanvasRenderingContext2D, kind: Fighter, x: number, baseline: number,
  scale: number, time: number, moving: boolean, reduced: boolean,
) {
  const isKnight = kind === 'knight'
  const facing = isKnight ? 1 : -1
  const step = reduced ? 0 : Math.floor(time * 9) % 4
  const meleeTime = time - (isKnight ? 4.5 : 5.1)
  const slash = !reduced && meleeTime >= 0 && meleeTime < 0.48
  const recoilTime = time - (isKnight ? 3.05 : 2.35)
  const recoil = !reduced && recoilTime > 0 && recoilTime < 0.25
    ? Math.sin(recoilTime / 0.25 * Math.PI) * -facing * 8 : 0
  const hop = !reduced && time > 5.8 && time < 6.5
    ? Math.sin((time - 5.8) / 0.7 * Math.PI) * scale * 5 : 0
  const bob = moving ? step % 2 * scale : 0
  const attackColor = isKnight ? '#69c9c7' : '#70bfd1'

  ctx.fillStyle = 'rgba(52,72,44,0.15)'
  ctx.fillRect(Math.round(x - scale * 7), baseline + 3, scale * 14, 3)
  ctx.save()
  ctx.translate(Math.round(x + recoil), Math.round(baseline - hop - bob))
  ctx.scale(facing * scale, scale)
  ctx.translate(isKnight ? -12 : -20, isKnight ? -25 : -30)
  if (isKnight) {
    sprite(ctx, [...knight, ...knightLegs[moving ? step : 0]!], knightColors)
  } else {
    const charging = !reduced && time > 6.9 && time < 8
    const colors = charging
      ? { ...monsterColors, D: '#b4eff1', d: '#60b7cb', s: '#687f76' }
      : monsterColors
    sprite(ctx, monster, colors)
    if (moving) {
      // Alternate broad feet and tail-tip pixels for a heavy, reptilian stride.
      const stride = step % 2
      ctx.fillStyle = colors.o
      ctx.fillRect(12 - stride, 28, 7, 2)
      ctx.fillRect(24 + stride, 28, 7, 2)
      ctx.fillStyle = colors.w
      ctx.fillRect(29 + stride, 28, 1, 1)
      ctx.fillRect(16 - stride, 28, 1, 1)
    }
    if (charging) {
      ctx.fillStyle = '#26312d'
      ctx.fillRect(29, 9, 9, 2)
      ctx.fillStyle = '#a7edf2'
      ctx.fillRect(31, 10, 7, 1)
    }
  }
  if (isKnight) {
    // Arm cannon, angular visor and energy blade give the knight a distinct profile.
    ctx.fillStyle = '#253b49'
    ctx.fillRect(17, 13, 7, 5)
    ctx.fillStyle = '#5c8797'
    ctx.fillRect(18, 14, 5, 2)
    ctx.fillStyle = '#9cfff0'
    ctx.fillRect(23, 14, 1, 2)
    if (moving && step % 2) {
      ctx.fillStyle = '#cc7955'
      ctx.fillRect(0, 13, 3, 2)
    }
  }
  if (slash) {
    ctx.save()
    ctx.translate(isKnight ? 17 : 30, isKnight ? 13 : 15)
    ctx.rotate(meleeTime / 0.48 * 2.5 - 1.4)
    if (isKnight) {
      ctx.fillStyle = attackColor
      ctx.fillRect(1, -1, 15, 3)
      ctx.fillStyle = '#f1f9d9'
      ctx.fillRect(3, -1, 12, 1)
    } else {
      ctx.fillStyle = '#b9d8d3'
      for (let claw = 0; claw < 3; claw++) {
        ctx.fillRect(2 + claw, claw * 3 - 3, 10, 1)
        ctx.fillRect(10 + claw, claw * 3 - 5, 1, 3)
      }
    }
    ctx.restore()
  }
  ctx.restore()

  if (time > 6.9 && time < 8) {
    const charge = (time - 6.9) / 1.1
    const mouthX = x + facing * scale * (isKnight ? 10 : 17)
    const mouthY = baseline - scale * (isKnight ? 13 : 20)
    impact(ctx, mouthX, mouthY, 1 - charge, attackColor, 24)
    ctx.fillStyle = attackColor
    const orb = 3 + Math.floor(charge * 5)
    ctx.fillRect(Math.round(mouthX - orb / 2), mouthY - orb / 2, orb, orb)
  }
}

function projectile(
  ctx: CanvasRenderingContext2D, time: number, start: number, duration: number,
  from: number, to: number, y: number, color: string, powerful = false, targetY = y,
) {
  const progress = (time - start) / duration
  if (progress < 0 || progress > 1.3) return
  const direction = Math.sign(to - from)
  if (progress <= 1) {
    const x = Math.round(interpolate(from, to, progress))
    const shotY = Math.round(interpolate(y, targetY, progress))
    const size = powerful ? 10 : 6
    ctx.save()
    ctx.fillStyle = color
    ctx.globalAlpha = 0.18
    ctx.fillRect(x - direction * 42, shotY - size / 2, direction * 42, size)
    ctx.globalAlpha = 0.45
    ctx.fillRect(x - direction * 20, shotY - size / 2, direction * 20, size)
    ctx.globalAlpha = 1
    ctx.fillRect(x - size, shotY - size / 2, size * 2, size)
    ctx.fillRect(x - size / 2, shotY - size, size, size * 2)
    ctx.fillStyle = '#f1f9d9'
    ctx.fillRect(x - size / 2, shotY - 2, size, 4)
    ctx.restore()
  }
  impact(ctx, to, targetY, (progress - 1) / 0.3, color, powerful ? 38 : 22)
}

function atomicBreath(
  ctx: CanvasRenderingContext2D, time: number, start: number, duration: number,
  from: number, to: number, y: number, targetY: number,
) {
  const progress = (time - start) / duration
  if (progress < 0 || progress > 1.25) return
  const reach = Math.min(1, progress * 2)
  const fade = Math.min(1, (1.25 - progress) * 4)
  ctx.save()
  ctx.globalAlpha = fade
  const segments = Math.max(1, Math.ceil(Math.abs(to - from) * reach / 4))
  for (let index = 0; index <= segments; index++) {
    const fraction = index / segments * reach
    const x = Math.round(interpolate(from, to, fraction) / 2) * 2
    const beamY = Math.round(interpolate(y, targetY, fraction) / 2) * 2
    const thickness = 4 + (index + Math.floor(time * 18)) % 3 * 2
    ctx.fillStyle = '#6baebb'
    ctx.fillRect(x - 2, beamY - thickness / 2, 4, thickness)
    ctx.fillStyle = '#cbf3ef'
    ctx.fillRect(x - 2, beamY - 1, 4, 2)
  }
  ctx.restore()
  impact(ctx, to, targetY, (progress - 0.5) / 0.75, '#78b7c1', 32)
}

export function drawBattle(
  ctx: CanvasRenderingContext2D, width: number, elapsed: number, reduced: boolean,
  action?: BattleAction,
): BattleFrame {
  const mobile = width < 680
  const scale = mobile ? 2 : 3
  const span = Math.min(width - 32, 640)
  const left = (width - span) / 2
  const baseline = mobile ? 116 : 142
  const time = reduced ? 0 : (elapsed / 1000) % 12
  const progress = position(time)
  let knightX = left + progress * span
  let monsterX = left + (1 - progress) * span
  let knightY = baseline
  let monsterY = baseline
  let knightTime = time
  let monsterTime = time
  if (action && !reduced) {
    const age = action.age
    knightX = action.knight * width
    monsterX = action.monster * width
    knightTime = 0
    monsterTime = 0
    switch (action.kind) {
      case 'combo': {
        const advance = age < 0.3 ? age / 0.3 : 1 - Math.max(0, age - 1.6) / 0.8
        knightX = interpolate(knightX, monsterX - scale * 28, advance)
        if (age >= 0.3 && age < 1.6) {
          knightTime = 4.5 + (age - 0.3) % 0.4
          monsterX += Math.sin((age - 0.3) * Math.PI * 5) * 4
        }
        break
      }
      case 'counter': {
        const dodge = Math.sin(Math.min(1, age / 0.9) * Math.PI)
        knightX -= dodge * scale * 6
        knightY -= dodge * scale * 9
        monsterTime = age < 0.5 ? 5.1 + age : 0
        monsterY -= Math.sin(Math.min(1, age / 0.5) * Math.PI) * scale * 2
        break
      }
      case 'jump': {
        const leap = Math.sin(Math.min(1, age / 1.3) * Math.PI)
        knightX += leap * Math.max(0, monsterX - knightX - scale * 28)
        knightY -= leap * scale * 12
        if (age >= 0.55 && age < 1.03) knightTime = 4.5 + age - 0.55
        monsterY -= Math.sin(Math.max(0, Math.min(1, (age - 1.3) / 0.6)) * Math.PI) * scale * 4
        break
      }
      case 'shield':
        if (age >= 0.7 && age < 0.9) knightX -= Math.sin((age - 0.7) / 0.2 * Math.PI) * scale
        break
      case 'dash': {
        const dash = Math.sin(Math.min(1, age / 1.2) * Math.PI)
        knightX += dash * Math.max(0, monsterX - knightX - scale * 26)
        if (age >= 0.35 && age < 0.83) knightTime = 4.5 + age - 0.35
        if (age >= 0.8 && age < 1.28) monsterTime = 5.1 + age - 0.8
        break
      }
      case 'barrage': {
        const recoil = Math.sin(age * Math.PI * 12) * Math.max(0, 1 - age / 1.6) * scale
        knightX -= recoil
        monsterX += recoil
        break
      }
      case 'clash':
        if (age < 1) {
          knightTime = 7 + age * 0.8
          monsterTime = 7 + age * 0.8
        } else if (age > 1.55 && age < 2.1) {
          const recoil = Math.sin((age - 1.55) / 0.55 * Math.PI) * scale * 4
          knightX -= recoil
          monsterX += recoil
        }
        break
    }
  }

  const moving = !reduced && (time < 1.1 || (time > 3.6 && time < 4.5) || (time > 5.8 && time < 6.5) || time > 10.6)

  ctx.fillStyle = 'rgba(82,104,65,0.14)'
  for (let x = left + 10; x < left + span - 10; x += 16) {
    ctx.fillRect(Math.round(x), baseline + 8, 6, 2)
  }
  if (action?.kind === 'dash' && action.age < 1.2 && !reduced) {
    ctx.save()
    for (const trail of [2, 1]) {
      ctx.globalAlpha = 0.1 * (3 - trail)
      fighter(ctx, 'knight', knightX - scale * 8 * trail, knightY, scale, knightTime, true, false)
    }
    ctx.restore()
  }
  fighter(ctx, 'knight', knightX, knightY, scale, knightTime, action ? action.kind === 'combo' && action.age < 0.3 : moving, reduced)
  fighter(ctx, 'monster', monsterX, monsterY, scale, monsterTime, moving && !action, reduced)
  const frame = {
    knight: { x: knightX - scale * 12, y: knightY - scale * 25, width: scale * 24, height: scale * 25 },
    monster: { x: monsterX - scale * 20, y: monsterY - scale * 30, width: scale * 40, height: scale * 30 },
  }
  if (reduced) return frame
  if (action) {
    drawAction(ctx, width, scale, action, knightX, monsterX, knightY, monsterY)
    return frame
  }

  const chest = baseline - scale * 12
  projectile(ctx, time, 1.5, 0.85, knightX + scale * 10, monsterX - scale * 5, chest, '#4f9f9c')
  projectile(ctx, time, 2.2, 0.85, monsterX - scale * 17, knightX + scale * 5, baseline - scale * 20, '#70aebb', false, chest)
  impact(ctx, (knightX + monsterX) / 2, chest, (time - 4.72) / 0.35, '#b7a16a', 22)
  impact(ctx, (knightX + monsterX) / 2, chest, (time - 5.3) / 0.35, '#a9bc75', 22)
  const middle = left + span / 2
  projectile(ctx, time, 8, 1.1, knightX + scale * 10, middle - 3, chest, '#4f9f9c', true)
  atomicBreath(ctx, time, 8, 1.1, monsterX - scale * 17, middle + 3, baseline - scale * 20, chest)
  impact(ctx, middle, chest, (time - 9.1) / 0.75, '#758c61', 52)
  return frame
}

function drawAction(
  ctx: CanvasRenderingContext2D, width: number, scale: number, action: BattleAction,
  knightX: number, monsterX: number, knightY: number, monsterY: number,
) {
  const age = action.age
  const chest = knightY - scale * 12
  switch (action.kind) {
    case 'combo':
      for (const hit of [0.45, 0.85, 1.25]) {
        impact(ctx, monsterX - scale * 8, monsterY - scale * 13, (age - hit) / 0.3, '#72c6c0', 28)
      }
      break
    case 'counter':
      projectile(ctx, age, 0.05, 0.45, monsterX - scale * 17, action.knight * width, monsterY - scale * 20, '#70aebb')
      projectile(ctx, age, 0.75, 0.5, knightX + scale * 10, monsterX - scale * 5, chest, '#4f9f9c', true)
      break
    case 'target':
      projectile(ctx, age, 0.1, 0.7, knightX + scale * 10, action.x, chest, '#4f9f9c', true, action.y)
      projectile(ctx, age, 0.25, 0.7, monsterX - scale * 17, action.x, monsterY - scale * 20, '#70aebb', true, action.y)
      impact(ctx, action.x, action.y, age / 0.7, '#597a50', 40)
      break
    case 'jump':
      projectile(ctx, age, 1.25, 0.5, monsterX - scale * 17, knightX, monsterY - scale * 20, '#70aebb')
      impact(ctx, monsterX - scale * 9, monsterY - scale * 13, (age - 0.85) / 0.45, '#72c6c0', 32)
      impact(ctx, knightX, knightY + 2, (age - 1.3) / 0.4, '#899676', 26)
      break
    case 'shield': {
      const shieldX = knightX + scale * 12
      const shieldY = knightY - scale * 13
      if (age > 0.2 && age < 1.4) {
        ctx.save()
        ctx.globalAlpha = Math.min(1, (age - 0.2) * 4, (1.4 - age) * 4)
        ctx.fillStyle = 'rgba(99,178,175,0.2)'
        ctx.fillRect(shieldX - 4, shieldY - scale * 8, 10, scale * 16)
        ctx.fillStyle = '#6da9a3'
        ctx.fillRect(shieldX, shieldY - scale * 7, 3, scale * 14)
        ctx.fillRect(shieldX - 4, shieldY - scale * 9, 3, scale * 2)
        ctx.fillRect(shieldX - 4, shieldY + scale * 7, 3, scale * 2)
        ctx.restore()
      }
      projectile(ctx, age, 0.2, 0.5, monsterX - scale * 17, shieldX, shieldY, '#70aebb', true)
      projectile(ctx, age, 0.85, 0.65, shieldX, monsterX - scale * 5, shieldY, '#4f9f9c', true)
      break
    }
    case 'dash':
      impact(ctx, monsterX - scale * 8, chest, (age - 0.55) / 0.4, '#72c6c0', 30)
      impact(ctx, knightX + scale * 8, chest, (age - 1.05) / 0.35, '#a9bc75', 24)
      break
    case 'barrage':
      for (let shot = 0; shot < 4; shot++) {
        const offset = (shot % 2) * scale * 4
        projectile(ctx, age, 0.15 + shot * 0.28, 0.6, knightX + scale * 10, monsterX - scale * 4, chest - offset, '#4f9f9c')
        projectile(ctx, age, 0.3 + shot * 0.28, 0.6, monsterX - scale * 17, knightX + scale * 4, chest + offset, '#70aebb')
      }
      break
    case 'clash': {
      const middle = (knightX + monsterX) / 2
      projectile(ctx, age, 0.95, 0.6, knightX + scale * 10, middle - 3, chest, '#4f9f9c', true)
      atomicBreath(ctx, age, 0.95, 0.6, monsterX - scale * 17, middle + 3, monsterY - scale * 20, chest)
      impact(ctx, middle, chest, (age - 1.55) / 0.7, '#758c61', 55)
      impact(ctx, middle, chest, (age - 1.7) / 0.5, '#b3c38c', 34)
      break
    }
  }
}
