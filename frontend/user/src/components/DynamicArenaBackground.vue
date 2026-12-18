<template>
  <div class="arena-layer">
    <canvas
      v-if="enabled"
      ref="canvasRef"
      class="arena-canvas"
      aria-hidden="true"
    ></canvas>
    <button
      type="button"
      class="arena-toggle-btn"
      :class="{ 'is-off': !enabled }"
      :aria-pressed="enabled"
      :title="enabled ? '关闭背景动效与 AI 角斗场' : '开启背景动效与 AI 角斗场'"
      @click="toggleEnabled"
    >
      <span class="arena-toggle-dot" aria-hidden="true"></span>
      <span>动效 {{ enabled ? 'ON' : 'OFF' }}</span>
    </button>
  </div>
</template>

<script>
const STORAGE_KEY = 'storefront.antiblock.arena.enabled'

const PROVIDER_RGB = {
  openai: [13, 148, 136],
  claude: [200, 100, 66],
  grok: [24, 24, 27],
  gemini: [37, 99, 235],
}

const FIGHTER_SPECS = [
  { id: 'gpt', name: 'GPT', provider: 'openai', color: '#0d9488', light: '#99f6e4', style: 'ring' },
  { id: 'claude', name: 'Claude', provider: 'claude', color: '#c86442', light: '#fed7aa', style: 'wand' },
  { id: 'gemini', name: 'Gemini', provider: 'gemini', color: '#2563eb', light: '#bfdbfe', style: 'stars' },
  { id: 'grok', name: 'Grok', provider: 'grok', color: '#18181b', light: '#d4d4d8', style: 'cape' },
  { id: 'deepseek', name: 'DeepSeek', provider: 'deepseek', color: '#1d4ed8', light: '#93c5fd', style: 'whale' },
  { id: 'doubao', name: '豆包', provider: 'doubao', color: '#06b6d4', light: '#a5f3fc', style: 'bun' },
]

const ITEM_TYPES = [
  { type: 'giant', name: '变大药水', icon: '巨', color: '#f59e0b' },
  { type: 'clone', name: '分身药水', icon: '影', color: '#8b5cf6' },
  { type: 'berserk', name: '狂暴药水', icon: '狂', color: '#ef4444' },
  { type: 'shield', name: '护盾药水', icon: '盾', color: '#06b6d4' },
  { type: 'heal', name: '回血圣水', icon: '愈', color: '#10b981' },
  { type: 'lightning', name: '天雷卷轴', icon: '雷', color: '#eab308' },
]

const BATTLE_LINES = [
  '-1024 tokens',
  '429 限流!',
  'Thinking...',
  '上下文爆了',
  '我免费!',
  '幻觉暴击',
  '算力拉满',
  'Token 告急',
]

const readInitialEnabled = () => {
  if (typeof window === 'undefined') return true
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY)
    if (saved === '0') return false
    if (saved === '1') return true
  } catch {
    // Ignore storage errors
  }
  return !window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

export default {
  name: 'DynamicArenaBackground',
  props: {
    provider: {
      type: String,
      default: 'openai',
    },
    celebrateTrigger: {
      type: Number,
      default: 0,
    },
  },
  data() {
    return {
      enabled: readInitialEnabled(),
    }
  },
  watch: {
    provider(next) {
      if (!this.enabled || !this._state) return
      const f = this._state.fighters.find((item) => !item.isClone && item.provider === next)
      if (f && !f.eliminated) {
        this.pushBubble(f, '主场作战！', 100)
        f.vy = -3.8
      }
    },
    celebrateTrigger(next, prev) {
      if (!this.enabled || !this._state || next <= prev) return
      const f =
        this._state.fighters.find((item) => !item.isClone && item.provider === this.provider && !item.eliminated) ||
        this._state.fighters.find((item) => !item.isClone && !item.eliminated)
      if (f) {
        this.pushBubble(f, '校验通过！', 105)
        f.vy = -4.6
        this.spawnConfetti(f.x, this.stageY() - 24, 20)
      }
    },
  },
  mounted() {
    if (this.enabled) {
      this.$nextTick(() => this.startEngine())
    }
    document.addEventListener('visibilitychange', this.handleVisibility)
  },
  beforeUnmount() {
    this.stopEngine()
    document.removeEventListener('visibilitychange', this.handleVisibility)
  },
  methods: {
    toggleEnabled() {
      this.enabled = !this.enabled
      try {
        window.localStorage.setItem(STORAGE_KEY, this.enabled ? '1' : '0')
      } catch {
        // Ignore storage errors
      }
      if (this.enabled) {
        this.$nextTick(() => this.startEngine())
      } else {
        this.stopEngine()
      }
    },
    handleVisibility() {
      if (!this.enabled) return
      if (document.hidden) {
        if (this._raf) {
          cancelAnimationFrame(this._raf)
          this._raf = null
        }
      } else if (!this._raf) {
        this._lastTs = performance.now()
        this._raf = requestAnimationFrame(this.loop)
      }
    },
    arenaTopY() {
      const height = this._state?.height || window.innerHeight
      let cardBottom = Math.round(height * 0.54)
      if (typeof document !== 'undefined') {
        const cardEl = document.querySelector('.guard-card, .redeem-shell-card, .workflow-section')
        if (cardEl) {
          cardBottom = Math.round(cardEl.getBoundingClientRect().bottom)
        }
      }
      const computedTop = Math.max(Math.round(height * 0.54), cardBottom + 14)
      return Math.min(computedTop, Math.max(140, height - 150))
    },
    danmakuLanes() {
      const topY = this._state?.topY || this.arenaTopY()
      if (typeof document !== 'undefined') {
        const pillEl = document.querySelector('.guard-pill')
        const pillBottom = pillEl ? Math.ceil(pillEl.getBoundingClientRect().bottom) : 42
        const skyTop = Math.max(46, pillBottom + 6)
        const cardEl = document.querySelector('.guard-card, .redeem-shell-card, .workflow-section')
        if (cardEl) {
          const cardTop = Math.floor(cardEl.getBoundingClientRect().top)
          if (cardTop - skyTop >= 56) {
            return [skyTop, skyTop + 28]
          }
          if (cardTop - skyTop >= 28) {
            return [skyTop]
          }
        }
      }
      return [topY + 8, topY + 36]
    },
    stageY() {
      return Math.max(240, (this._state?.height || window.innerHeight) - 38)
    },
    createFighters(width) {
      const minX = 40
      const maxX = Math.max(80, width - 40)
      const usableW = Math.max(40, maxX - minX)
      const slotW = usableW / FIGHTER_SPECS.length
      const slots = FIGHTER_SPECS.map((_, idx) => idx)
      for (let i = slots.length - 1; i > 0; i--) {
        const j = Math.floor(Math.random() * (i + 1))
        ;[slots[i], slots[j]] = [slots[j], slots[i]]
      }
      return FIGHTER_SPECS.map((spec, idx) => {
        const slot = slots[idx]
        const spawnX = minX + slot * slotW + Math.random() * slotW
        const dir = Math.random() > 0.5 ? 1 : -1
        return {
          ...spec,
          ownerId: spec.id,
          isClone: false,
          ttl: 0,
          x: Math.max(minX, Math.min(maxX, spawnX)),
          yOffset: 0,
          vx: dir * (0.45 + Math.random() * 0.35),
          vy: 0,
          dir,
        hp: 100,
        maxHp: 100,
        lives: 3,
        maxLives: 3,
        eliminated: false,
        kills: 0,
        shieldHp: 0,
        giantTimer: 0,
        berserkTimer: 0,
        spawnInvuln: 45,
        cooldown: 60 + Math.floor(Math.random() * 60),
        attackAnim: 0,
        hitFlash: 0,
        koTimer: 0,
        bubble: '',
        bubbleTimer: 0,
        phase: Math.random() * Math.PI * 2,
      }
      })
    },
    startEngine() {
      const canvas = this.$refs.canvasRef
      if (!canvas) return
      this.stopEngine()
      const ctx = canvas.getContext('2d')
      if (!ctx) return

      const width = window.innerWidth
      const height = window.innerHeight
      const isMobile = width < 768
      const particleCount = isMobile ? 22 : 42

      const particles = Array.from({ length: particleCount }, () => ({
        x: Math.random() * width,
        y: Math.random() * height,
        vx: (Math.random() - 0.5) * 0.4,
        vy: (Math.random() - 0.5) * 0.4,
        r: 1.5 + Math.random() * 1.7,
        alpha: 0.2 + Math.random() * 0.24,
      }))

      const initialRgb = PROVIDER_RGB[this.provider] || PROVIDER_RGB.openai
      this._state = {
        canvas,
        ctx,
        width,
        height,
        dpr: Math.min(window.devicePixelRatio || 1, 2),
        rgb: [...initialRgb],
        mouse: { x: -9999, y: -9999, active: false },
        particles,
        fighters: this.createFighters(width),
        projectiles: [],
        sparks: [],
        orbs: [],
        items: [],
        lightningFx: [],
        danmakus: [],
        lastDanmakuAt: 0,
        itemSpawnTimer: 180, // First item drops after ~3s
        championId: null,
        roundResetTimer: 0,
        confettiTimer: 0,
        topY: 0,
        time: 0,
      }
      this._state.topY = this.arenaTopY()

      this.resizeCanvas()
      window.addEventListener('resize', this.resizeCanvas)
      window.addEventListener('mousemove', this.handleMouseMove, { passive: true })
      window.addEventListener('mouseleave', this.handleMouseLeave)
      window.addEventListener('click', this.handleStageClick)

      if (typeof ResizeObserver !== 'undefined') {
        const cardEl = document.querySelector('.guard-card, .redeem-shell-card, .workflow-section')
        if (cardEl) {
          this._cardObserver = new ResizeObserver(() => this.resizeCanvas())
          this._cardObserver.observe(cardEl)
        }
      }

      this.$nextTick(() => {
        if (!this._state) return
        this.resizeCanvas()
        this.pushDanmaku('⚔️ AI 角斗场开战 · 每人 3 条命', '#111111', false, true)
      })

      this._lastTs = performance.now()
      this._raf = requestAnimationFrame(this.loop)
    },
    stopEngine() {
      if (this._raf) {
        cancelAnimationFrame(this._raf)
        this._raf = null
      }
      if (this._cardObserver) {
        this._cardObserver.disconnect()
        this._cardObserver = null
      }
      window.removeEventListener('resize', this.resizeCanvas)
      window.removeEventListener('mousemove', this.handleMouseMove)
      window.removeEventListener('mouseleave', this.handleMouseLeave)
      window.removeEventListener('click', this.handleStageClick)
      this._state = null
    },
    resizeCanvas() {
      const s = this._state
      if (!s) return
      s.width = window.innerWidth
      s.height = window.innerHeight
      s.dpr = Math.min(window.devicePixelRatio || 1, 2)
      s.canvas.width = Math.floor(s.width * s.dpr)
      s.canvas.height = Math.floor(s.height * s.dpr)
      s.canvas.style.width = `${s.width}px`
      s.canvas.style.height = `${s.height}px`
      s.topY = this.arenaTopY()
      const lanes = this.danmakuLanes()
      if (lanes.length > 0 && Array.isArray(s.danmakus)) {
        for (const d of s.danmakus) {
          const idx = typeof d.laneIndex === 'number' ? d.laneIndex : 0
          d.y = lanes[idx % lanes.length]
        }
      }
    },
    handleMouseMove(e) {
      if (!this._state) return
      this._state.mouse.x = e.clientX
      this._state.mouse.y = e.clientY
      this._state.mouse.active = true
    },
    handleMouseLeave() {
      if (!this._state) return
      this._state.mouse.active = false
      this._state.mouse.x = -9999
      this._state.mouse.y = -9999
    },
    handleStageClick(e) {
      if (!this._state) return
      const topY = this._state.topY || this.arenaTopY()
      if (e.clientY < topY) return
      const target = e.target
      if (
        target?.closest?.(
          '.guard-card, .guard-pill, .redeem-shell-card, .site-header, .video-modal, .platform-segmented, .arena-toggle-btn, .announcement-center, .announcement-broadcast, button, a, input, textarea'
        )
      ) {
        return
      }
      this._state.orbs.push({
        x: e.clientX,
        y: e.clientY,
        vy: 1.3,
        radius: 8,
        life: 240,
        pulse: 0,
      })
      this.spawnSparks(e.clientX, e.clientY, '#0d9488', 8)
    },
    pushBubble(fighter, text, duration = 85) {
      fighter.bubble = text
      fighter.bubbleTimer = duration
    },
    pushDanmaku(text, color = '#18181b', isGold = false, priority = false) {
      const s = this._state
      if (!s) return

      const now = performance.now()
      if (!priority && now - s.lastDanmakuAt < 3200) {
        return
      }
      if (!priority && s.danmakus.length >= 3) {
        return
      }
      if (s.danmakus.length >= 3) {
        s.danmakus.shift()
      }
      s.lastDanmakuAt = now

      const lanes = this.danmakuLanes()

      // Pick the lane whose rightmost pill is furthest left
      let bestLane = lanes[0]
      let bestEdge = Infinity
      for (const laneY of lanes) {
        let rightEdge = -1
        for (const d of s.danmakus) {
          if (Math.abs(d.y - laneY) < 6) {
            rightEdge = Math.max(rightEdge, d.x + d.width)
          }
        }
        if (rightEdge < bestEdge) {
          bestEdge = rightEdge
          bestLane = laneY
        }
      }

      s.ctx.save()
      s.ctx.font = `${isGold ? 600 : 500} 12px -apple-system, BlinkMacSystemFont, sans-serif`
      const textWidth = s.ctx.measureText(text).width
      s.ctx.restore()
      const pillWidth = Math.ceil(textWidth + 24)
      const startX = Math.max(s.width + 14, (bestEdge < 0 ? 0 : bestEdge) + 32)
      const laneIndex = Math.max(0, lanes.indexOf(bestLane))

      s.danmakus.push({
        text,
        color,
        isGold,
        x: startX,
        y: bestLane,
        laneIndex,
        width: pillWidth,
        speed: isGold ? 0.95 : 0.85 + Math.random() * 0.2,
      })
    },
    spawnSkyItem(s) {
      if (s.items.length >= 2 || s.championId) return
      const spec = ITEM_TYPES[Math.floor(Math.random() * ITEM_TYPES.length)]
      const x = 64 + Math.random() * Math.max(120, s.width - 128)
      const topY = s.topY || this.arenaTopY()
      s.items.push({
        ...spec,
        x,
        y: topY + 14,
        vy: 0.72,
        swayPhase: Math.random() * Math.PI * 2,
        landed: false,
        life: 660,
      })
    },
    spawnClone(s, owner, stageY) {
      const existing = s.fighters.filter((f) => f.isClone && f.ownerId === owner.id).length
      const toSpawn = Math.min(2, 3 - existing)
      for (let idx = 0; idx < toSpawn; idx++) {
        const dirOffset = idx === 0 ? 24 : -24
        s.fighters.push({
          id: `${owner.id}-clone-${Date.now()}-${idx}-${Math.random().toString(36).slice(2, 5)}`,
          name: `${owner.name}·影`,
          provider: owner.provider,
          color: owner.color,
          light: owner.light,
          style: owner.style,
          ownerId: owner.id,
          isClone: true,
          ttl: 840,
          x: Math.max(36, Math.min(s.width - 36, owner.x + dirOffset)),
          yOffset: -18,
          vx: (idx === 0 ? 1 : -1) * 1.3,
          vy: -2.4,
          dir: idx === 0 ? 1 : -1,
          hp: 65,
          maxHp: 65,
          lives: 1,
          maxLives: 1,
          eliminated: false,
          kills: 0,
          shieldHp: 0,
          giantTimer: 0,
          berserkTimer: 0,
          spawnInvuln: 20,
          cooldown: 40 + idx * 15,
          attackAnim: 0,
          hitFlash: 0,
          koTimer: 0,
          bubble: '分身参战!',
          bubbleTimer: 65,
          phase: Math.random() * Math.PI * 2,
        })
      }
      this.spawnSparks(owner.x, stageY - 14, '#8b5cf6', 14)
    },
    applyItemPickup(s, fighter, item, stageY) {
      this.spawnSparks(item.x, item.y, item.color, 14)
      fighter.vy = -3.8

      if (item.type === 'giant') {
        fighter.giantTimer = 780
        fighter.hp = Math.min(fighter.maxHp, fighter.hp + 20)
        this.pushBubble(fighter, '巨化暴走！', 95)
        this.pushDanmaku(`🧪 ${fighter.name} 喝下变大药水，体型暴涨！`, item.color)
      } else if (item.type === 'clone') {
        this.spawnClone(s, fighter, stageY)
        this.pushBubble(fighter, '双倍影分身！', 95)
        this.pushDanmaku(`👥 ${fighter.name} 喝下分身药水，召唤分身助战！`, item.color)
      } else if (item.type === 'berserk') {
        fighter.berserkTimer = 660
        this.pushBubble(fighter, '狂暴拉满！', 95)
        this.pushDanmaku(`🔥 ${fighter.name} 喝下狂暴药水，攻速飙升！`, item.color)
      } else if (item.type === 'shield') {
        fighter.shieldHp = 85
        this.pushBubble(fighter, '强力护盾！', 95)
        this.pushDanmaku(`🛡️ ${fighter.name} 喝下护盾药水，套上厚盾！`, item.color)
      } else if (item.type === 'heal') {
        fighter.hp = fighter.maxHp
        fighter.spawnInvuln = 120
        this.pushBubble(fighter, '满血+无敌！', 95)
        this.pushDanmaku(`💚 ${fighter.name} 喝下回血圣水，满血复活！`, item.color)
      } else if (item.type === 'lightning') {
        const foes = s.fighters.filter(
          (f) => !f.eliminated && f.koTimer <= 0 && f.ownerId !== fighter.ownerId
        )
        if (foes.length > 0) {
          const shuffled = [...foes].sort(() => Math.random() - 0.5)
          const targets = shuffled.slice(0, Math.min(2, shuffled.length))
          const topY = s.topY || this.arenaTopY()
          for (const victim of targets) {
            s.lightningFx.push({ x: victim.x, topY, y: stageY - 12, life: 24, maxLife: 24 })
            this.applyHit(fighter, victim, 45, stageY, 1.8)
          }
          const names = targets.map((t) => t.name).join('、')
          this.pushBubble(fighter, '天雷双响！', 95)
          this.pushDanmaku(`⚡ ${fighter.name} 触发天雷卷轴，重创 ${names}！`, item.color)
        } else {
          this.pushBubble(fighter, '天雷空放...', 70)
        }
      }
    },
    spawnSparks(x, y, color, count = 10) {
      if (!this._state) return
      for (let i = 0; i < count; i++) {
        const angle = (Math.PI * 2 * i) / count + Math.random() * 0.5
        const speed = 1.4 + Math.random() * 2.6
        this._state.sparks.push({
          x,
          y,
          vx: Math.cos(angle) * speed,
          vy: Math.sin(angle) * speed - 0.8,
          r: 1.8 + Math.random() * 2,
          color,
          life: 28 + Math.floor(Math.random() * 14),
          maxLife: 42,
        })
      }
    },
    spawnConfetti(x, y, count = 20) {
      if (!this._state) return
      const palette = ['#0d9488', '#c86442', '#2563eb', '#f59e0b', '#10b981', '#8b5cf6']
      for (let i = 0; i < count; i++) {
        const angle = -Math.PI / 2 + (Math.random() - 0.5) * 1.9
        const speed = 2.5 + Math.random() * 3.5
        this._state.sparks.push({
          x,
          y,
          vx: Math.cos(angle) * speed,
          vy: Math.sin(angle) * speed,
          r: 2.5 + Math.random() * 2,
          color: palette[i % palette.length],
          life: 46 + Math.floor(Math.random() * 20),
          maxLife: 66,
          gravity: 0.11,
        })
      }
    },
    loop(ts) {
      const s = this._state
      if (!s || !this.enabled || document.hidden) return
      const dt = Math.min((ts - (this._lastTs || ts)) / 16.67, 2.2)
      this._lastTs = ts
      s.time += 0.016 * dt
      s.topY = this.arenaTopY()

      this.updateState(s, dt)
      this.drawState(s)

      this._raf = requestAnimationFrame(this.loop)
    },
    updateState(s, dt) {
      const targetRgb = PROVIDER_RGB[this.provider] || PROVIDER_RGB.openai
      for (let i = 0; i < 3; i++) {
        s.rgb[i] += (targetRgb[i] - s.rgb[i]) * 0.05 * dt
      }

      // 1. Update mouse-attracted particles (full-screen calm ambient)
      for (const p of s.particles) {
        if (s.mouse.active) {
          const dx = p.x - s.mouse.x
          const dy = p.y - s.mouse.y
          const dist = Math.hypot(dx, dy)
          if (dist < 170 && dist > 18) {
            const force = ((170 - dist) / 170) * 0.42 * dt
            p.vx -= (dx / dist) * force
            p.vy -= (dy / dist) * force
          }
        }
        p.vx *= 0.96
        p.vy *= 0.96
        const speed = Math.hypot(p.vx, p.vy)
        if (speed > 2.6) {
          p.vx = (p.vx / speed) * 2.6
          p.vy = (p.vy / speed) * 2.6
        } else if (speed < 0.2) {
          p.vx += (Math.random() - 0.5) * 0.08
          p.vy += (Math.random() - 0.5) * 0.08
        }
        p.x += p.vx * dt
        p.y += p.vy * dt
        if (p.x < -10) p.x = s.width + 10
        if (p.x > s.width + 10) p.x = -10
        if (p.y < -10) p.y = s.height + 10
        if (p.y > s.height + 10) p.y = -10
      }

      const stageY = this.stageY()

      // 2. Round reset / champion celebration
      if (s.roundResetTimer > 0) {
        s.roundResetTimer -= dt
        s.confettiTimer -= dt
        const champ = s.fighters.find((f) => f.id === s.championId)
        if (champ && s.confettiTimer <= 0) {
          s.confettiTimer = 40
          this.spawnConfetti(champ.x, stageY - 28, 14)
          if (champ.yOffset === 0) champ.vy = -3.6
        }
        if (s.roundResetTimer <= 0) {
          s.championId = null
          s.items = []
          s.projectiles = []
          s.orbs = []
          s.fighters = this.createFighters(s.width)
          s.itemSpawnTimer = 180
          this.pushDanmaku('⚔️ 新一轮角斗场开战 · 每人 3 条命', '#111111', false, true)
        }
      } else {
        // Sky item spawn timer (~8–11s, first at ~3s)
        s.itemSpawnTimer -= dt
        if (s.itemSpawnTimer <= 0) {
          this.spawnSkyItem(s)
          s.itemSpawnTimer = 480 + Math.random() * 200
        }
      }

      // 3. Update sky items
      for (let i = s.items.length - 1; i >= 0; i--) {
        const item = s.items[i]
        item.swayPhase += 0.05 * dt
        if (!item.landed) {
          item.y += item.vy * dt
          item.x += Math.sin(item.swayPhase) * 0.38 * dt
          item.x = Math.max(36, Math.min(s.width - 36, item.x))
          if (item.y >= stageY - 14) {
            item.y = stageY - 14
            item.landed = true
            this.spawnSparks(item.x, item.y, item.color, 6)
          }
        } else {
          item.life -= dt
        }

        if (item.y >= stageY - 46) {
          let picked = false
          for (const f of s.fighters) {
            if (f.isClone || f.eliminated || f.koTimer > 0) continue
            if (Math.abs(f.x - item.x) < 24) {
              this.applyItemPickup(s, f, item, stageY)
              s.items.splice(i, 1)
              picked = true
              break
            }
          }
          if (picked) continue
        }

        if (item.life <= 0) {
          s.items.splice(i, 1)
        }
      }

      // 4. Update dropped Prompt Orbs
      for (let i = s.orbs.length - 1; i >= 0; i--) {
        const orb = s.orbs[i]
        orb.pulse += 0.1 * dt
        if (orb.y < stageY - 12) {
          orb.vy += 0.25 * dt
          orb.y = Math.min(stageY - 12, orb.y + orb.vy * dt)
        }
        orb.life -= dt
        for (const f of s.fighters) {
          if (f.eliminated || f.koTimer > 0) continue
          if (Math.abs(f.x - orb.x) < 22 && orb.y >= stageY - 30) {
            f.hp = Math.min(f.maxHp, f.hp + 25)
            f.vy = -4.5
            this.pushBubble(f, '抢到 Prompt!', 80)
            this.spawnSparks(orb.x, orb.y, f.color, 12)
            orb.life = 0
            break
          }
        }
        if (orb.life <= 0) {
          s.orbs.splice(i, 1)
        }
      }

      // 5. Update fighters & clones
      const margin = 36
      for (let i = s.fighters.length - 1; i >= 0; i--) {
        const f = s.fighters[i]
        if (f.eliminated) {
          if (f.bubbleTimer > 0) f.bubbleTimer -= dt
          continue
        }

        if (f.isClone) {
          f.ttl -= dt
          if (f.ttl <= 0) {
            this.spawnSparks(f.x, stageY + f.yOffset - 12, '#8b5cf6', 10)
            s.fighters.splice(i, 1)
            continue
          }
        }

        f.phase += 0.1 * dt
        if (f.bubbleTimer > 0) f.bubbleTimer -= dt
        if (f.hitFlash > 0) f.hitFlash -= dt
        if (f.attackAnim > 0) f.attackAnim -= dt
        if (f.spawnInvuln > 0) f.spawnInvuln -= dt
        if (f.giantTimer > 0) f.giantTimer -= dt
        if (f.berserkTimer > 0) {
          f.berserkTimer -= dt
          if (Math.random() < 0.25) {
            this.spawnSparks(f.x + (Math.random() - 0.5) * 14, stageY + f.yOffset - 10, '#ef4444', 1)
          }
        }

        if (f.koTimer > 0) {
          f.koTimer -= dt
          if (f.koTimer <= 0) {
            const minX = 40
            const maxX = Math.max(80, s.width - 40)
            f.x = minX + Math.random() * (maxX - minX)
            f.hp = f.maxHp
            f.yOffset = -28
            f.vy = 0
            f.spawnInvuln = 60
            this.pushBubble(f, `复活(剩${f.lives}命)`, 75)
            this.spawnSparks(f.x, stageY - 14, f.color, 10)
          }
          continue
        }

        const isHome = !f.isClone && f.provider === this.provider

        if (f.yOffset < 0 || f.vy < 0) {
          f.vy += 0.28 * dt
          f.yOffset += f.vy * dt
          if (f.yOffset >= 0) {
            f.yOffset = 0
            f.vy = 0
          }
        }

        if (s.mouse.active && s.mouse.y >= s.topY) {
          const mdx = f.x - s.mouse.x
          const mdy = stageY + f.yOffset - 12 - s.mouse.y
          if (Math.hypot(mdx, mdy) < 55) {
            f.vx += (mdx >= 0 ? 0.35 : -0.35) * dt
            if (f.yOffset === 0 && Math.random() < 0.08) {
              f.vy = -3.2
            }
          }
        }

        let nearestItem = null
        let itemDist = 9999
        if (!f.isClone) {
          for (const item of s.items) {
            if (item.y < stageY - 75) continue
            const d = Math.abs(item.x - f.x)
            if (d < itemDist) {
              itemDist = d
              nearestItem = item
            }
          }
        }

        let nearestOrb = null
        let orbDist = 9999
        for (const orb of s.orbs) {
          const d = Math.abs(orb.x - f.x)
          if (d < orbDist) {
            orbDist = d
            nearestOrb = orb
          }
        }

        let target = null
        let bestDist = 9999
        for (const other of s.fighters) {
          if (other.id === f.id || other.ownerId === f.ownerId || other.eliminated || other.koTimer > 0) continue
          const d = Math.abs(other.x - f.x)
          if (d < bestDist) {
            bestDist = d
            target = other
          }
        }

        if (nearestItem && itemDist < 320) {
          const dir = nearestItem.x > f.x ? 1 : -1
          f.vx += dir * 0.11 * dt
          f.dir = dir
        } else if (nearestOrb && orbDist < 260) {
          const dir = nearestOrb.x > f.x ? 1 : -1
          f.vx += dir * 0.09 * dt
          f.dir = dir
        } else if (target) {
          const dir = target.x > f.x ? 1 : -1
          if (bestDist > 56) {
            f.vx += dir * 0.042 * dt
          } else if (bestDist < 30) {
            f.vx -= dir * 0.055 * dt
          }
          f.dir = dir
        }

        const speedBoost = (isHome ? 1.16 : 1) * (f.berserkTimer > 0 ? 1.5 : 1)
        const maxSpeed = 1.25 * speedBoost
        f.vx = Math.max(-maxSpeed, Math.min(maxSpeed, f.vx * 0.985))
        f.x += f.vx * dt
        if (f.x < margin) {
          f.x = margin
          f.vx = Math.abs(f.vx) + 0.35
          f.dir = 1
        } else if (f.x > s.width - margin) {
          f.x = s.width - margin
          f.vx = -(Math.abs(f.vx) + 0.35)
          f.dir = -1
        }

        // Slower base attack cadence & lower base damage, amplified by potions
        const rateMult = (isHome ? 1.25 : 1) * (f.berserkTimer > 0 ? 2.4 : 1)
        if (f.cooldown > 0) {
          f.cooldown -= rateMult * dt
        } else if (target && bestDist < 180 && !s.championId) {
          f.cooldown = 105 + Math.random() * 60
          f.attackAnim = 14
          if (f.yOffset === 0 && Math.random() < 0.35) {
            f.vy = -3.0
          }
          const dmgMult =
            (isHome ? 1.15 : 1) *
            (f.giantTimer > 0 ? 2.4 : 1) *
            (f.berserkTimer > 0 ? 1.4 : 1) *
            (f.isClone ? 0.85 : 1)
          const knockMult = f.giantTimer > 0 ? 2.0 : 1
          const isRanged =
            f.id.startsWith('claude') || f.id.startsWith('gemini') || f.id.startsWith('doubao') || bestDist > 64
          if (isRanged) {
            s.projectiles.push({
              ownerId: f.ownerId,
              attackerName: f.name,
              targetId: target.id,
              x: f.x + f.dir * 12,
              y: stageY + f.yOffset - 14,
              vx: f.dir * 4.2,
              vy: -0.35,
              color: f.color,
              dmg: Math.max(1, Math.round(6 * dmgMult)),
              knockMult,
              life: 55,
            })
          } else {
            this.applyHit(f, target, Math.max(1, Math.round(7 * dmgMult)), stageY, knockMult)
          }
        }
      }

      // 6. Update projectiles
      for (let i = s.projectiles.length - 1; i >= 0; i--) {
        const pr = s.projectiles[i]
        pr.x += pr.vx * dt
        pr.y += pr.vy * dt
        pr.life -= dt
        const target = s.fighters.find((item) => item.id === pr.targetId)
        if (
          target &&
          !target.eliminated &&
          target.koTimer <= 0 &&
          Math.abs(target.x - pr.x) < 18 &&
          Math.abs(stageY + target.yOffset - 12 - pr.y) < 22
        ) {
          const owner = s.fighters.find((item) => item.id === pr.ownerId)
          this.applyHit(owner, target, pr.dmg, stageY, pr.knockMult || 1)
          s.projectiles.splice(i, 1)
          continue
        }
        if (pr.life <= 0 || pr.x < 0 || pr.x > s.width) {
          s.projectiles.splice(i, 1)
        }
      }

      // 7. Update sparks & lightning FX
      for (let i = s.sparks.length - 1; i >= 0; i--) {
        const sp = s.sparks[i]
        sp.x += sp.vx * dt
        sp.y += sp.vy * dt
        if (sp.gravity) sp.vy += sp.gravity * dt
        sp.life -= dt
        if (sp.life <= 0) s.sparks.splice(i, 1)
      }
      for (let i = s.lightningFx.length - 1; i >= 0; i--) {
        s.lightningFx[i].life -= dt
        if (s.lightningFx[i].life <= 0) s.lightningFx.splice(i, 1)
      }

      // 8. Update scrolling danmaku
      for (let i = s.danmakus.length - 1; i >= 0; i--) {
        const d = s.danmakus[i]
        d.x -= d.speed * dt
        if (d.x + d.width < -20) {
          s.danmakus.splice(i, 1)
        }
      }
    },
    applyHit(attacker, target, dmg, stageY, knockMult = 1) {
      const s = this._state
      if (!s || !target || target.eliminated || target.koTimer > 0 || target.spawnInvuln > 0) return

      let remainingDmg = dmg
      if (target.shieldHp > 0) {
        const absorbed = Math.min(target.shieldHp, remainingDmg)
        target.shieldHp -= absorbed
        remainingDmg -= absorbed
        this.spawnSparks(target.x, stageY + target.yOffset - 14, '#06b6d4', 5)
      }

      target.hp = Math.max(0, target.hp - remainingDmg)
      target.hitFlash = 10
      const pushDir = attacker && attacker.x < target.x ? 1 : -1
      target.vx = pushDir * 2.0 * knockMult
      if (target.yOffset === 0) target.vy = -2.0
      this.spawnSparks(target.x, stageY + target.yOffset - 14, attacker?.color || target.color, 6)

      if (remainingDmg > 0 && Math.random() < 0.28 && target.bubbleTimer <= 0) {
        const line = BATTLE_LINES[Math.floor(Math.random() * BATTLE_LINES.length)]
        this.pushBubble(target, line, 68)
      }

      if (target.hp <= 0) {
        if (target.isClone) {
          target.eliminated = true
          this.spawnSparks(target.x, stageY - 12, '#8b5cf6', 14)
          const idx = s.fighters.indexOf(target)
          if (idx !== -1) s.fighters.splice(idx, 1)
          return
        }

        target.lives = Math.max(0, target.lives - 1)
        const realAttacker = attacker ? s.fighters.find((f) => f.id === attacker.ownerId) || attacker : null
        const attackerName = realAttacker?.name || '神秘力量'
        if (realAttacker && !realAttacker.isClone && realAttacker.id !== target.id) {
          realAttacker.kills += 1
        }
        this.spawnSparks(target.x, stageY - 12, target.color, 18)

        if (target.lives > 0) {
          target.koTimer = 100
          this.pushBubble(target, `剩余 ${target.lives} 条命!`, 70)
          this.pushDanmaku(
            `💥 ${attackerName} 击败了 ${target.name}（剩 ${target.lives} 命）`,
            realAttacker?.color || target.color
          )
        } else {
          target.eliminated = true
          this.pushBubble(target, '被淘汰了!', 70)
          const alive = s.fighters.filter((f) => !f.isClone && !f.eliminated)
          this.pushDanmaku(
            `💀 ${target.name} 被 ${attackerName} 彻底消灭了！（剩余 ${alive.length} 人）`,
            '#dc2626',
            false,
            true
          )
          if (alive.length === 1 && !s.championId) {
            const winner = alive[0]
            s.championId = winner.id
            s.roundResetTimer = 420
            s.confettiTimer = 0
            this.pushBubble(winner, '总冠军！', 200)
            this.spawnConfetti(winner.x, stageY - 28, 36)
            this.pushDanmaku(
              `🏆 ${winner.name} 打败了所有人拿下了冠军！（击败 ${winner.kills} 次）`,
              '#b45309',
              true,
              true
            )
          }
        }
      }
    },
    drawState(s) {
      const { ctx, width, height, dpr, rgb } = s
      ctx.save()
      ctx.scale(dpr, dpr)
      ctx.clearRect(0, 0, width, height)

      // 1. Full-screen calm ambient ribbons
      const [r, g, b] = rgb.map((v) => Math.round(v))
      const ribbonConfigs = [
        { baseY: height * 0.24, amp: 24, freq: 0.0028, speed: 0.5, alpha: 0.05, thick: 46 },
        { baseY: height * 0.46, amp: 30, freq: 0.0021, speed: -0.35, alpha: 0.04, thick: 60 },
        { baseY: height * 0.72, amp: 18, freq: 0.0034, speed: 0.65, alpha: 0.045, thick: 34 },
      ]
      for (const rb of ribbonConfigs) {
        ctx.beginPath()
        for (let x = 0; x <= width; x += 24) {
          const y =
            rb.baseY +
            Math.sin(x * rb.freq + s.time * rb.speed) * rb.amp +
            Math.cos(x * rb.freq * 0.6 - s.time * rb.speed * 0.8) * (rb.amp * 0.4)
          if (x === 0) ctx.moveTo(x, y)
          else ctx.lineTo(x, y)
        }
        ctx.strokeStyle = `rgba(${r}, ${g}, ${b}, ${rb.alpha})`
        ctx.lineWidth = rb.thick
        ctx.lineCap = 'round'
        ctx.stroke()
      }

      // 2. Full-screen mouse-attracted particles & subtle links
      for (let i = 0; i < s.particles.length; i++) {
        const p = s.particles[i]
        ctx.beginPath()
        ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2)
        ctx.fillStyle = `rgba(${r}, ${g}, ${b}, ${p.alpha})`
        ctx.fill()

        if (s.mouse.active) {
          const mDist = Math.hypot(p.x - s.mouse.x, p.y - s.mouse.y)
          if (mDist < 120) {
            ctx.beginPath()
            ctx.moveTo(p.x, p.y)
            ctx.lineTo(s.mouse.x, s.mouse.y)
            ctx.strokeStyle = `rgba(${r}, ${g}, ${b}, ${(1 - mDist / 120) * 0.14})`
            ctx.lineWidth = 0.85
            ctx.stroke()
          }
        }

        for (let j = i + 1; j < s.particles.length; j++) {
          const q = s.particles[j]
          const dist = Math.hypot(p.x - q.x, p.y - q.y)
          if (dist < 110) {
            ctx.beginPath()
            ctx.moveTo(p.x, p.y)
            ctx.lineTo(q.x, q.y)
            ctx.strokeStyle = `rgba(${r}, ${g}, ${b}, ${(1 - dist / 110) * 0.1})`
            ctx.lineWidth = 0.8
            ctx.stroke()
          }
        }
      }

      // 3. Confined Lower Arena Zone (strictly below topY)
      const topY = s.topY || this.arenaTopY()
      const stageY = this.stageY()

      // Subtle dashed arena ceiling separator
      ctx.save()
      ctx.beginPath()
      ctx.setLineDash([4, 6])
      ctx.moveTo(24, topY)
      ctx.lineTo(width - 24, topY)
      ctx.strokeStyle = 'rgba(17, 17, 17, 0.06)'
      ctx.lineWidth = 1
      ctx.stroke()
      ctx.restore()

      // Clip all mini-game entities inside [0, topY, width, height - topY]
      ctx.save()
      ctx.beginPath()
      ctx.rect(0, topY, width, height - topY)
      ctx.clip()

      // Stage floor baseline
      ctx.beginPath()
      ctx.moveTo(24, stageY + 2)
      ctx.lineTo(width - 24, stageY + 2)
      ctx.strokeStyle = 'rgba(17, 17, 17, 0.08)'
      ctx.lineWidth = 1
      ctx.stroke()

      // 4. Sky lightning strikes (from topY down to victim)
      for (const fx of s.lightningFx) {
        ctx.save()
        ctx.globalAlpha = Math.max(0, fx.life / fx.maxLife)
        const startY = fx.topY ?? topY
        ctx.beginPath()
        ctx.moveTo(fx.x + 12, startY)
        let curY = startY
        let step = 0
        while (curY < fx.y) {
          curY = Math.min(fx.y, curY + 28)
          step++
          const offsetX = curY >= fx.y ? 0 : step % 2 === 0 ? 12 : -12
          ctx.lineTo(fx.x + offsetX, curY)
        }
        ctx.strokeStyle = '#facc15'
        ctx.lineWidth = 4
        ctx.stroke()
        ctx.strokeStyle = '#ffffff'
        ctx.lineWidth = 1.6
        ctx.stroke()
        ctx.restore()
      }

      // 5. Sky-dropped power-up items
      for (const item of s.items) {
        ctx.save()
        const ix = item.x
        const iy = item.y

        if (!item.landed) {
          ctx.beginPath()
          ctx.arc(ix, iy - 16, 11, Math.PI, 0)
          ctx.fillStyle = `${item.color}33`
          ctx.strokeStyle = item.color
          ctx.lineWidth = 1.2
          ctx.fill()
          ctx.stroke()
          ctx.beginPath()
          ctx.moveTo(ix - 10, iy - 16)
          ctx.lineTo(ix - 3, iy - 6)
          ctx.moveTo(ix + 10, iy - 16)
          ctx.lineTo(ix + 3, iy - 6)
          ctx.strokeStyle = 'rgba(17,17,17,0.28)'
          ctx.lineWidth = 0.9
          ctx.stroke()
        }

        const pulse = 13 + Math.sin(s.time * 5) * 2
        ctx.beginPath()
        ctx.arc(ix, iy, pulse, 0, Math.PI * 2)
        ctx.fillStyle = `${item.color}24`
        ctx.fill()

        ctx.beginPath()
        ctx.roundRect(ix - 9, iy - 9, 18, 18, 6)
        ctx.fillStyle = item.color
        ctx.fill()
        ctx.fillStyle = '#ffffff'
        ctx.font = '700 10px -apple-system, BlinkMacSystemFont, sans-serif'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(item.icon, ix, iy + 0.5)

        ctx.font = '600 9.5px -apple-system, BlinkMacSystemFont, sans-serif'
        ctx.fillStyle = item.color
        ctx.textBaseline = 'alphabetic'
        ctx.fillText(item.name, ix, iy + 20)
        ctx.restore()
      }

      // 6. Dropped Prompt Orbs
      for (const orb of s.orbs) {
        const glow = 8 + Math.sin(orb.pulse) * 3
        ctx.beginPath()
        ctx.arc(orb.x, orb.y, orb.radius + glow * 0.5, 0, Math.PI * 2)
        ctx.fillStyle = `rgba(${r}, ${g}, ${b}, 0.18)`
        ctx.fill()

        ctx.beginPath()
        ctx.arc(orb.x, orb.y, orb.radius, 0, Math.PI * 2)
        ctx.fillStyle = `rgb(${r}, ${g}, ${b})`
        ctx.fill()
      }

      // 7. Fighters
      for (const f of s.fighters) {
        if (f.eliminated) {
          if (f.bubbleTimer > 0 && f.bubble) {
            this.drawBubble(ctx, f.x, stageY - 18, f.bubble, f.bubbleTimer)
          }
          continue
        }
        if (f.koTimer > 0) {
          this.drawBubble(ctx, f.x, stageY - 18, f.bubble, f.bubbleTimer)
          continue
        }

        const isHome = !f.isClone && f.provider === this.provider
        const isChamp = s.championId === f.id
        const scale =
          (isHome ? 1.12 : 1) *
          (f.giantTimer > 0 ? 1.72 : 1) *
          (f.isClone ? 0.85 : 1) *
          (isChamp ? 1.2 : 1)
        const bob = f.yOffset === 0 ? Math.abs(Math.sin(f.phase)) * -2.0 : 0
        const fx = f.x
        const fy = stageY + f.yOffset + bob

        // Ground shadow
        ctx.beginPath()
        ctx.ellipse(fx, stageY + 2, 10 * scale, 2.5, 0, 0, Math.PI * 2)
        ctx.fillStyle = 'rgba(0, 0, 0, 0.1)'
        ctx.fill()

        ctx.save()
        if (f.isClone) ctx.globalAlpha = 0.72
        else if (f.spawnInvuln > 0 && Math.floor(f.spawnInvuln / 5) % 2 === 0) ctx.globalAlpha = 0.58

        ctx.translate(fx, fy - 12 * scale)
        ctx.scale(scale, scale)

        if (isHome) {
          ctx.beginPath()
          ctx.arc(0, 0, 17 + Math.sin(s.time * 4) * 1.5, 0, Math.PI * 2)
          ctx.strokeStyle = f.color
          ctx.globalAlpha = 0.28
          ctx.lineWidth = 1.5
          ctx.stroke()
          ctx.globalAlpha = f.isClone ? 0.72 : 1
        }

        if (f.shieldHp > 0) {
          ctx.beginPath()
          ctx.arc(0, 0, 16.5, 0, Math.PI * 2)
          ctx.fillStyle = 'rgba(6, 182, 212, 0.18)'
          ctx.strokeStyle = '#06b6d4'
          ctx.lineWidth = 2
          ctx.fill()
          ctx.stroke()
        }

        if (f.berserkTimer > 0) {
          ctx.beginPath()
          ctx.arc(0, 0, 14.5, 0, Math.PI * 2)
          ctx.strokeStyle = 'rgba(239, 68, 68, 0.65)'
          ctx.lineWidth = 1.8
          ctx.stroke()
        }

        const fill = f.hitFlash > 0 ? '#ef4444' : f.color
        if (f.style === 'cape') {
          ctx.beginPath()
          ctx.moveTo(-f.dir * 4, -5)
          ctx.lineTo(-f.dir * 14, 9)
          ctx.lineTo(-f.dir * 2, 10)
          ctx.closePath()
          ctx.fillStyle = '#3f3f46'
          ctx.fill()
        }

        ctx.beginPath()
        if (f.style === 'bun') {
          ctx.arc(0, 1, 10, 0, Math.PI * 2)
        } else {
          ctx.roundRect(-9, -9, 18, 20, 7)
        }
        ctx.fillStyle = fill
        ctx.fill()

        const eyeX = f.dir * 2.5
        ctx.fillStyle = '#ffffff'
        ctx.beginPath()
        ctx.arc(eyeX - 2.6, -2, 1.8, 0, Math.PI * 2)
        ctx.arc(eyeX + 2.6, -2, 1.8, 0, Math.PI * 2)
        ctx.fill()

        const lunge = f.attackAnim > 0 ? f.dir * 4 : 0
        if (f.style === 'ring') {
          ctx.beginPath()
          ctx.arc(f.dir * 12 + lunge, 0, 5, s.time * 4, s.time * 4 + Math.PI * 1.45)
          ctx.strokeStyle = f.color
          ctx.lineWidth = 2
          ctx.stroke()
        } else if (f.style === 'wand') {
          ctx.beginPath()
          ctx.moveTo(f.dir * 8, 3)
          ctx.lineTo(f.dir * 15 + lunge, -7)
          ctx.strokeStyle = f.color
          ctx.lineWidth = 2
          ctx.stroke()
          ctx.beginPath()
          ctx.arc(f.dir * 15 + lunge, -7, 2.5, 0, Math.PI * 2)
          ctx.fillStyle = '#f59e0b'
          ctx.fill()
        } else if (f.style === 'stars') {
          for (let k = 0; k < 2; k++) {
            const ang = s.time * 3 + k * Math.PI
            ctx.beginPath()
            ctx.arc(Math.cos(ang) * 14, Math.sin(ang) * 6 - 5, 2.1, 0, Math.PI * 2)
            ctx.fillStyle = '#60a5fa'
            ctx.fill()
          }
        } else if (f.style === 'whale') {
          ctx.beginPath()
          ctx.moveTo(-4, -9)
          ctx.quadraticCurveTo(0, -16, 5, -9)
          ctx.fillStyle = '#1e40af'
          ctx.fill()
        } else if (f.style === 'bun') {
          ctx.beginPath()
          ctx.arc(f.dir * 12 + lunge, -4, 3, 0, Math.PI * 2)
          ctx.strokeStyle = '#06b6d4'
          ctx.lineWidth = 1.6
          ctx.stroke()
        } else if (f.style === 'cape') {
          ctx.beginPath()
          ctx.moveTo(f.dir * 8 + lunge, -4)
          ctx.lineTo(f.dir * 15 + lunge, 4)
          ctx.strokeStyle = '#18181b'
          ctx.lineWidth = 2
          ctx.stroke()
        }

        if (isChamp) {
          ctx.beginPath()
          ctx.moveTo(-7, -11)
          ctx.lineTo(-8, -19)
          ctx.lineTo(-3, -15)
          ctx.lineTo(0, -21)
          ctx.lineTo(3, -15)
          ctx.lineTo(8, -19)
          ctx.lineTo(7, -11)
          ctx.closePath()
          ctx.fillStyle = '#facc15'
          ctx.strokeStyle = '#ca8a04'
          ctx.lineWidth = 1
          ctx.fill()
          ctx.stroke()
        }
        ctx.restore()

        // Mini HP bar, shield bar, 3-life hearts, & name label
        const topBarY = fy - 28 * scale
        const barW = 24
        ctx.fillStyle = 'rgba(0, 0, 0, 0.12)'
        ctx.fillRect(fx - barW / 2, topBarY, barW, 2.5)
        ctx.fillStyle = f.hp > 35 ? f.color : '#ef4444'
        ctx.fillRect(fx - barW / 2, topBarY, (barW * f.hp) / f.maxHp, 2.5)

        if (f.shieldHp > 0) {
          ctx.fillStyle = '#06b6d4'
          ctx.fillRect(fx - barW / 2, topBarY - 3, (barW * Math.min(85, f.shieldHp)) / 85, 2.2)
        }

        let nameOffsetY = topBarY - 4
        if (!f.isClone) {
          ctx.font = '700 8.5px -apple-system, BlinkMacSystemFont, sans-serif'
          ctx.textAlign = 'center'
          const spacing = 8.5
          for (let h = 0; h < f.maxLives; h++) {
            const hx = fx + (h - 1) * spacing
            ctx.fillStyle = h < f.lives ? '#ef4444' : 'rgba(161, 161, 170, 0.45)'
            ctx.fillText('♥', hx, topBarY - 5.5)
          }
          nameOffsetY = topBarY - 14.5
        }

        ctx.font = '600 10px -apple-system, BlinkMacSystemFont, sans-serif'
        ctx.textAlign = 'center'
        ctx.fillStyle = isChamp ? '#b45309' : isHome ? f.color : 'rgba(24, 24, 27, 0.7)'
        ctx.fillText(f.name, fx, nameOffsetY)

        if (f.bubbleTimer > 0 && f.bubble) {
          this.drawBubble(ctx, fx, nameOffsetY - 11, f.bubble, f.bubbleTimer)
        }
      }

      // 8. Projectiles
      for (const pr of s.projectiles) {
        ctx.beginPath()
        ctx.arc(pr.x, pr.y, 3.2, 0, Math.PI * 2)
        ctx.fillStyle = pr.color
        ctx.fill()
      }

      // 9. Sparks
      for (const sp of s.sparks) {
        ctx.globalAlpha = Math.max(0, sp.life / sp.maxLife)
        ctx.beginPath()
        ctx.arc(sp.x, sp.y, sp.r, 0, Math.PI * 2)
        ctx.fillStyle = sp.color
        ctx.fill()
      }
      ctx.globalAlpha = 1

      ctx.restore() // end arenaTopY clip

      // 10. Sparse, calm Danmaku Pills (unobstructed sky band / fallback lanes)
      for (const d of s.danmakus) {
        ctx.save()
        ctx.shadowColor = 'rgba(15, 23, 42, 0.08)'
        ctx.shadowBlur = 6
        ctx.shadowOffsetY = 2
        ctx.beginPath()
        ctx.roundRect(d.x, d.y, d.width, 24, 999)
        ctx.fillStyle = d.isGold ? 'rgba(254, 249, 195, 0.96)' : 'rgba(255, 255, 255, 0.94)'
        ctx.fill()

        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
        ctx.shadowOffsetY = 0
        ctx.strokeStyle = d.isGold ? '#eab308' : `${d.color}44`
        ctx.lineWidth = d.isGold ? 1.4 : 1
        ctx.stroke()

        ctx.font = `${d.isGold ? 600 : 500} 12px -apple-system, BlinkMacSystemFont, sans-serif`
        ctx.fillStyle = d.isGold ? '#854d0e' : '#18181b'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(d.text, d.x + 12, d.y + 12.5)
        ctx.restore()
      }

      ctx.restore() // end DPR scale
    },
    drawBubble(ctx, x, y, text, timer) {
      if (!text || timer <= 0) return
      ctx.save()
      ctx.globalAlpha = Math.min(1, timer / 16)
      ctx.font = '500 10px -apple-system, BlinkMacSystemFont, sans-serif'
      const padX = 6
      const w = ctx.measureText(text).width + padX * 2
      const h = 18
      const bx = Math.max(8, Math.min((this._state?.width || 800) - w - 8, x - w / 2))
      const by = y - h
      ctx.fillStyle = 'rgba(255, 255, 255, 0.94)'
      ctx.strokeStyle = 'rgba(17, 17, 17, 0.12)'
      ctx.lineWidth = 1
      ctx.beginPath()
      ctx.roundRect(bx, by, w, h, 5)
      ctx.fill()
      ctx.stroke()
      ctx.fillStyle = '#18181b'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(text, bx + w / 2, by + h / 2 + 0.5)
      ctx.restore()
    },
  },
}
</script>

<style scoped>
.arena-canvas {
  position: fixed;
  inset: 0;
  z-index: 0;
  pointer-events: none;
}

.arena-toggle-btn {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 30;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 11px;
  border: 1px solid #e4e4e7;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(8px);
  color: #3f3f46;
  font-family: inherit;
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
  transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}

.arena-toggle-btn:hover {
  background: #ffffff;
  color: #111111;
  border-color: #d4d4d8;
}

.arena-toggle-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #10b981;
}

.arena-toggle-btn.is-off .arena-toggle-dot {
  background: #a1a1aa;
}
</style>
