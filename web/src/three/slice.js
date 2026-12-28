import { FIRE, WOOD, ATTACK_START, FIGHT_SECONDS } from './timeline.js'

// 本地切片演示，不向服务端发送任何事件。
export function sliceReel({ Game, NAMES, sound = () => {} }) {
  let quiet = false
  const fresh = () => {
    const g = new Game((...v) => {
      if (!quiet) sound(...v)
    })
    g.enableBots = false
    quiet = true
    g.start()
    quiet = false
    return g
  }
  const roster = (g, count = 20) => {
    quiet = true
    const ps = Array.from({ length: count }, (_, i) => g.join(NAMES[i], i % 2, true))
    ps.forEach((p) => g.vote(p, p.n ? WOOD : FIRE, true))
    g.events = []
    g.last.fill(-12)
    g.t = 3
    quiet = false
    return ps
  }

  const scenes = [
    {
      id: 'join', title: '光球落位', dur: 4,
      setup() { const g = fresh(); g.t = 3; g.events = []; return g },
      acts: [[0.2, (g) => g.join('逐风', 0)], [1.8, (g) => g.join('听雪', 1)]],
    },
    {
      id: 'balance', title: '配平提示', dur: 3.6,
      setup() {
        const g = fresh()
        quiet = true
        for (let i = 0; i < 25; i++) g.join(NAMES[i], i === 1 || i === 3 ? 1 : 0, true)
        quiet = false
        g.events = []
        g.t = 3
        return g
      },
      acts: [[0.3, (g) => g.join('渔歌', 0)]],
    },
    {
      id: 'morale', title: '士气与合击', dur: 7,
      setup() { const g = fresh(); roster(g); return g },
      acts: [0, 1, 2, 3].map((i) => [0.3 + i * 1.1, (g) => g.like(g.players[i * 2], 100)]),
    },
    {
      id: 'battery', title: '电池扫屏', dur: 3.2,
      setup() { const g = fresh(); roster(g); quiet = true; g.like(g.players[1], 200); g.tick(1.8); g.events = []; quiet = false; return g },
      acts: [[0.3, (g) => g.give(g.players[1], 2)]],
    },
    {
      id: 'drop', title: '空投公告', dur: 3.5,
      setup() { const g = fresh(); roster(g); return g },
      acts: [[0.3, (g) => g.give(g.players[0], 4)]],
    },
    {
      id: 'follow', title: '关注队徽', dur: 3.4,
      setup() { const g = fresh(); roster(g); return g },
      acts: [[0.3, (g) => g.promote(g.players[0], 'follow')]],
    },
    {
      id: 'countdown', title: '三次脉冲', dur: 3.5,
      setup() { const g = fresh(); roster(g); g.t = g.end - 3.5; return g },
      acts: [],
    },
    {
      id: 'fight', title: '红火对蓝木', dur: FIGHT_SECONDS,
      setup() {
        const g = fresh()
        roster(g)
        quiet = true
        g.lock()
        quiet = false
        return g
      },
      acts: [],
    },
    {
      id: 'bonus', title: '空投增伤', dur: 3.6,
      setup() {
        const g = fresh()
        const ps = roster(g)
        quiet = true
        g.give(ps[0], 4)
        g.tick(3.1)
        g.lock()
        g.tick(8.01)
        g.next()
        ps.forEach((p) => g.vote(p, p.n ? WOOD : FIRE, true))
        g.events = []
        g.last.fill(-12)
        g.lock()
        quiet = false
        return g
      },
      acts: [],
    },
  ]
  scenes.unshift(scenes.splice(scenes.findIndex((s) => s.id === 'fight'), 1)[0])
  let offset = 0
  for (const s of scenes) {
    s.start = offset
    offset += s.dur
  }

  const reel = {
    scenes,
    duration: offset,
    active: false,
    elapsed: 0,
    game: null,
    scene: null,
    start(id) {
      const s = scenes.find((x) => x.id === id) || scenes[0]
      reel.active = true
      reel.elapsed = s.start
      reel.until = id ? s.start + s.dur : offset
      enter(s)
      return reel
    },
    step(dt) {
      if (!reel.active) return null
      const next = reel.elapsed + dt
      if (next >= reel.until - 1e-8) {
        reel.active = false
        return null
      }
      const s = scenes.findLast((x) => x.start <= next + 1e-8)
      if (s !== reel.scene) enter(s)
      advance(next - s.start)
      reel.elapsed = next
      return reel.game
    },
    seek(id, local) {
      const s = scenes.find((x) => x.id === id)
      reel.active = true
      reel.until = offset
      enter(s)
      quiet = true
      advance(local)
      quiet = false
      reel.elapsed = s.start + local
      return reel.game
    },
    stop() {
      reel.active = false
      reel.game = null
      reel.scene = null
    },
  }
  let local = 0
  let pending = []
  function enter(s) {
    reel.scene = s
    reel.game = s.setup()
    pending = s.acts.slice()
    local = 0
  }
  function advance(target) {
    while (pending.length && pending[0][0] <= target + 1e-8) {
      const [at, fn] = pending.shift()
      reel.game.tick(Math.max(0, at - local))
      local = at
      fn(reel.game)
    }
    reel.game.tick(Math.max(0, target - local))
    local = target
  }
  return reel
}

export function shots(impacts) {
  const f = impacts[FIRE]
  const w = impacts[WOOD]
  const [r, b] = ATTACK_START
  return [
    ['orb', 'join', 0.8],
    ['orb-land', 'join', 1.5],
    ['balance', 'balance', 1.2],
    ['morale', 'morale', 3.2],
    ['ultimate', 'morale', 0.3 + 3 * 1.1 + 1.6],
    ['battery-1', 'battery', 0.3 + 0.51],
    ['battery-2', 'battery', 0.3 + 1.35],
    ['drop', 'drop', 1.5],
    ['follow', 'follow', 1.4],
    ['pulse-1', 'countdown', 0.9],
    ['pulse-2', 'countdown', 1.9],
    ['pulse-3', 'countdown', 2.9],
    ['lock', 'fight', 0.3],
    ['fire-windup', 'fight', r + f[0] - 0.1],
    ['fire-hit1', 'fight', r + f[0] + 0.02],
    ['fire-hit4', 'fight', r + f[3] + 0.03],
    ['fire-final', 'fight', r + f[6] + 0.08],
    ['wood-windup', 'fight', b + w[0] - 0.1],
    ['wood-hit1', 'fight', b + w[0] + 0.02],
    ['wood-hit4', 'fight', b + w[3] + 0.03],
    ['wood-final', 'fight', b + w[6] + 0.08],
    ['summary', 'fight', 7.4],
    ['bonus', 'bonus', r + f[3] + 0.05],
  ].map(([name, scene, at]) => ({ name, scene, at }))
}
