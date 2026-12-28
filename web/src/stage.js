/* global Game,renderer,CueReel,FX,IMPACTS,NAMES */
import { supports } from './three/timeline.js'
import { sliceReel } from './three/slice.js'
import { FrameMeter } from './three/meter.js'
import { assetNote } from './three/assets.js'

export async function stage(canvas, layer, finish, onMode = () => {}, onFrame) {
  const textures = {}
  await Promise.all(
    ['icons', 'brush', 'sky'].map(async (name) => {
      const img = new Image()
      img.src = '/arena/' + name + '.png'
      await img.decode()
      textures[name] = img
    }),
  )
  let field = null,
    closed = false
  import('./field.js')
    .then((m) => {
      if (!closed) field = m.field(layer)
    })
    .catch(() => {})
  const ctx = canvas.getContext('2d')
  ctx.scale(canvas.width / 720, canvas.height / 1280)
  const make = (width, height) =>
    Object.assign(document.createElement('canvas'), { width, height })
  const draw = renderer(ctx, textures, make)
  let ac,
    bank,
    sound = false,
    raf,
    prev = performance.now(),
    revision = 0
  const bg = new Audio('/arena/theme.mp3')
  bg.loop = true
  bg.volume = 0.32
  function sfx(name, volume = 1, rate = 1) {
    if (!sound || !bank) return
    const [at, len] = FX[name],
      src = ac.createBufferSource(),
      gain = ac.createGain()
    src.buffer = bank
    src.playbackRate.value = rate
    gain.gain.value = volume
    gain.gain.setValueAtTime(volume, ac.currentTime + len / rate - 0.03)
    gain.gain.linearRampToValueAtTime(0, ac.currentTime + len / rate)
    src.connect(gain).connect(ac.destination)
    src.start(0, at, len)
  }

  let scene = null,
    draw3d = null,
    mode = 'canvas',
    epoch = 0,
    shown = '',
    meter = null
  const uses3d = (view) => !!scene && !scene.lost && supports(view)
  // 三维切片接管攻防时，命中音由独立音效播放。
  const route = (get) => (...v) => {
    const view = get()
    if (view?.phase === 'fight' && uses3d(view)) return
    sfx(...v)
  }
  const reel = new CueReel(route(() => reel.game))
  const slice = sliceReel({ Game, NAMES, sound: route(() => slice.game) })
  const makeGame = () => {
    const game = new Game(route(() => game))
    return game
  }
  let g = makeGame(),
    base = performance.now(),
    limit = Infinity

  function report(state) {
    if (state === shown) return
    shown = state
    onMode({ mode, state, note: scene?.note || assetNote() })
  }
  function dropScene() {
    scene?.dispose()
    scene = null
    draw3d = null
  }
  function fallback(state) {
    epoch++
    dropScene()
    mode = 'canvas'
    report(state)
  }
  function paint(view, r) {
    if (uses3d(view)) {
      try {
        draw3d(view, r)
        report('three')
        return true
      } catch (e) {
        console.error(e)
        fallback('error')
      }
    } else if (scene) report('unsupported')
    draw(view, r)
    return false
  }
  function frame(now) {
    const dt = Math.min(0.2, Math.max(0, (now - prev) / 1000))
    prev = now
    const begin = meter ? performance.now() : 0
    if (reel.active) {
      reel.step(dt)
      if (!reel.active) finish()
    }
    if (slice.active && !slice.step(dt)) {
      slice.stop()
      finish()
    }
    let view = g,
      r = null
    // 仅播放画面与声音，网络模式从不在浏览器本地裁决结算。
    if (slice.active) view = slice.game
    else if (reel.active) {
      view = reel.game
      r = reel
    } else {
      const next = Math.min(limit, Math.max(g.t, (now - base) / 1000))
      if (
        g.phase === 'fight' ||
        (g.phase === 'pick' && g.end > g.t && next < g.end)
      )
        g.tick(Math.max(0, next - g.t))
      else g.t = next
    }
    const three = paint(view, r)
    layer.style.visibility = three ? 'hidden' : ''
    if (field && !three)
      field.draw(now / 1000, Boolean(view.liveUlt()) || view.phase === 'fight')
    onFrame?.(ctx, now)
    meter?.push(now, performance.now() - begin)
    raf = requestAnimationFrame(frame)
  }
  raf = requestAnimationFrame(frame)
  return {
    update(packet) {
      const { state: s, at, version } = packet.room
      if (!s) {
        g = makeGame()
        base = performance.now()
        revision = 0
        limit = Infinity
        return
      }
      const before = g
      g = Object.assign(makeGame(), JSON.parse(JSON.stringify(s)))
      g.follows = new Set(s.follows)
      g.badges = new Set(s.badges)
      const t = s.t + Math.max(0, packet.now - at) / 1000
      base = performance.now() - t * 1000
      limit =
        g.phase === 'fight'
          ? g.since + 7.999
          : g.phase === 'pick'
            ? Math.max(g.t, g.end - 0.0001, ...g.ult.map((u) => u.t + 2.999))
            : Infinity
      if (g.cues) g.cues = g.cues.filter(([sec]) => sec >= t - g.since - 0.05)
      if (!reel.active && !slice.active && version > revision) {
        const e = g.events.at(-1)
        if (g.match !== before.match) sfx('clang', 0.55)
        else if (e && e.t >= s.t - 0.01)
          sfx(
            {
              gift: ['bell', 'bell', 'rise', 'clang', 'boom'][e.i],
              vote: 'swipe',
              heart: 'bell',
            }[e.type] || 'bell',
            0.42,
          )
      }
      revision = version
    },
    async renderer(next) {
      const mine = ++epoch
      dropScene()
      mode = 'canvas'
      if (next !== 'three') {
        report('canvas')
        return mode
      }
      mode = 'three'
      report('loading')
      try {
        const { createScene } = await import('./three/scene.js')
        if (closed || mine !== epoch) return mode
        const s = createScene({
          impacts: IMPACTS,
          sky: textures.sky,
          onLost: () => fallback('error'),
        })
        if (!s) {
          fallback('nowebgl')
          return mode
        }
        scene = s
        draw3d = renderer(ctx, textures, make, (c, view) => s.draw(c, view))
        if (sound) s.audio.enable(true).catch(() => {})
        report('three')
      } catch (e) {
        console.error(e)
        if (mine === epoch) fallback('error')
      }
      return mode
    },
    replay() {
      slice.stop()
      reel.start()
    },
    slice(id) {
      reel.active = false
      slice.start(id)
    },
    stop() {
      reel.active = false
      slice.stop()
      finish()
    },
    meter(on) {
      if (on) {
        meter = new FrameMeter()
        return null
      }
      const out = meter?.report() || null
      meter = null
      return out
    },
    snapshot() {
      return canvas.toDataURL('image/png')
    },
    async audio(on) {
      sound = on
      if (scene) await scene.audio.enable(on)
      if (!on) {
        bg.pause()
        return
      }
      ac ??= new AudioContext()
      await ac.resume()
      await bg.play()
      if (!bank)
        bank = await ac.decodeAudioData(
          await (await fetch('/arena/sfx.mp3')).arrayBuffer(),
        )
    },
    dispose() {
      closed = true
      epoch++
      cancelAnimationFrame(raf)
      slice.stop()
      dropScene()
      meter = null
      bg.pause()
      bg.removeAttribute('src')
      bg.load()
      ac?.close()
      field?.dispose()
    },
  }
}
