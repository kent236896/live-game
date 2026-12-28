/* global Game,renderer,IMPACTS,NAMES */
import { createScene } from './scene.js'
import { sliceReel, shots } from './slice.js'
import { FrameMeter } from './meter.js'
import { live } from './resources.js'

const canvas = document.getElementById('c')
const ctx = canvas.getContext('2d')
const make = (width, height) => Object.assign(document.createElement('canvas'), { width, height })
const tex = {}
for (const name of ['icons', 'brush', 'sky']) {
  const img = new Image()
  img.src = '/arena/' + name + '.png'
  await img.decode()
  tex[name] = img
}
const reel = sliceReel({ Game, NAMES })
const classic = renderer(ctx, tex, make)
const open = () => {
  const scene = createScene({ impacts: IMPACTS, sky: tex.sky })
  if (!scene) throw new Error('WebGL2 不可用')
  return { scene, draw: renderer(ctx, tex, make, (c, g) => scene.draw(c, g)) }
}
let current = open()
const list = shots(IMPACTS)

function measure(draw, seconds) {
  return new Promise((resolve) => {
    const meter = new FrameMeter()
    reel.start('fight')
    let start = null
    let prev = null
    const tick = (now) => {
      start ??= now
      prev ??= now
      const g = reel.step((now - prev) / 1000) || reel.start('fight').game
      prev = now
      const t0 = performance.now()
      draw(g)
      meter.push(now, performance.now() - t0)
      if (now - start < seconds * 1000) requestAnimationFrame(tick)
      else resolve(meter.report())
    }
    requestAnimationFrame(tick)
  })
}

window.capture = {
  shots: list,
  note: () => current.scene.note,
  shot(i, kind) {
    const s = list[i]
    const g = reel.seek(s.scene, s.at)
    ;(kind === 'canvas' ? classic : current.draw)(g)
    return canvas.toDataURL('image/png')
  },
  async measure(seconds) {
    const three = await measure(current.draw, seconds)
    const stats = current.scene.stats()
    const canvasReport = await measure(classic, seconds)
    return { three: { ...three, stats }, canvas: canvasReport }
  },
  async leak(times) {
    current.scene.dispose()
    const before = { ...live }
    for (let i = 0; i < times; i++) {
      const x = open()
      await x.scene.audio.enable(true)
      x.scene.audio.hit(0, 0)
      x.draw(reel.seek('fight', 1.1))
      x.scene.dispose()
    }
    const after = { ...live }
    current = open()
    return { before, after }
  },
  close() {
    current.scene.dispose()
    return { ...live }
  },
}
document.body.dataset.ready = '1'
