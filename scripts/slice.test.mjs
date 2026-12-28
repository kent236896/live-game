import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { FIRE, WOOD, ATTACK_START, FIGHT_SECONDS, supports, attackAt, poseTime, shake, crossedHits } from '../web/src/three/timeline.js'
import { sliceReel, shots } from '../web/src/three/slice.js'
import { FrameMeter } from '../web/src/three/meter.js'
import { assetNote } from '../web/src/three/assets.js'

const src = fs.readFileSync(new URL('../web/public/arena/rules.js', import.meta.url), 'utf8')
const { Game, NAMES, IMPACTS, flashLevel } = new Function(src + '\nreturn {Game,NAMES,IMPACTS,flashLevel}')()
const reel = () => sliceReel({ Game, NAMES })

test('命中点取自 IMPACTS，攻防总长 8 秒', () => {
  const g = reel().seek('fight', 0)
  assert.equal(FIGHT_SECONDS, 8)
  assert.deepEqual(g.rec.map((r) => r.lead), [FIRE, WOOD])
  const hits = crossedHits(g, IMPACTS, g.since, g.since + 8)
  assert.equal(hits.length, 14)
  for (const h of hits) {
    assert.ok(Math.abs(h.at - g.since - ATTACK_START[h.n] - IMPACTS[h.e][h.j]) < 1e-9)
    const cues = g.cues.filter((c) => Math.abs(c[0] - (h.at - g.since)) < 1e-9)
    assert.ok(cues.length > 0)
  }
  g.tick(7.99)
  assert.equal(g.phase, 'fight')
  g.tick(0.01)
  assert.equal(g.phase, 'rest')
})

test('渲染时间轴不改动伤害', () => {
  const g = reel().seek('fight', 0)
  const before = JSON.stringify(g.rec)
  for (let t = 0; t < 8; t += 1 / 60) {
    g.t = g.since + t
    const a = attackAt(g, IMPACTS)
    poseTime(a)
    shake(a, g.t)
  }
  assert.equal(JSON.stringify(g.rec), before)
  assert.equal(g.rec[0].damage, 150)
  assert.equal(g.rec[1].damage, 70)
})

test('命中停顿在下一次命中前追回', () => {
  for (const e of [FIRE, WOOD]) {
    const hits = IMPACTS[e]
    hits.forEach((h, j) => {
      assert.equal(poseTime({ a: h + 0.01, j, k: 0.01, hits }), h)
      const next = hits[j + 1] ?? 2.98
      const a = next - 1e-6
      assert.ok(Math.abs(poseTime({ a, j, k: a - h, hits }) - a) < 1e-6)
    })
  }
})

test('其他招式回退原画布', () => {
  const g = new Game()
  g.enableBots = false
  g.start()
  g.vote(g.join('a', 0), 1)
  g.vote(g.join('b', 1), 4)
  assert.equal(supports(g), false)
  g.lock()
  assert.equal(supports(g), false)
})

test('切片镜头覆盖保留的演出', () => {
  const r = reel()
  const at = Object.fromEntries(shots(IMPACTS).map((s) => [s.name, s]))
  const view = (n) => r.seek(at[n].scene, at[n].at)
  const has = (g, type) => g.events.some((e) => e.type === type)
  assert.ok(has(view('orb'), 'join'))
  assert.ok(has(view('balance'), 'balance'))
  assert.equal(view('morale').displayEnergy(0), 300)
  assert.equal(view('ultimate').liveUlt().best.length, 3)
  for (const n of ['battery-1', 'battery-2']) {
    const g = view(n)
    const e = g.events.find((x) => x.type === 'battery')
    assert.ok(flashLevel(g.t - e.t) > 0.9)
  }
  assert.ok(has(view('drop'), 'drop'))
  assert.ok(has(view('follow'), 'follow'))
  ;['pulse-1', 'pulse-2', 'pulse-3'].forEach((n, i) => {
    const g = view(n)
    assert.equal(Math.ceil(g.end - g.t), 3 - i)
  })
  assert.ok(view('bonus').rec[0].bonus)
  for (const s of shots(IMPACTS)) assert.ok(supports(r.seek(s.scene, s.at)), s.name)
  r.start()
  while (r.active) r.step(1 / 30)
})

test('替代资产标注与帧耗时统计', () => {
  assert.match(assetNote(), /替代资产/)
  const m = new FrameMeter()
  assert.equal(m.report().measuredFps, null)
  for (let i = 0; i <= 10; i++) m.push(i * 20, 5)
  assert.equal(m.report().frames, 10)
  assert.equal(m.report().measuredFps, 50)
})
