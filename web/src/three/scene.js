import * as T from 'three'
import { Resources } from './resources.js'
import { character } from './character.js'
import { ParticlePool, rand } from './particles.js'
import { SliceAudio } from './audio.js'
import { MODELS, assetNote } from './assets.js'
import { FIRE, WOOD, ATTACK_START, ATTACK_LENGTH, attackAt, poseTime, shake, crossedHits } from './timeline.js'

const W = 720
const H = 696
const HOME = 1.6
const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x))
const ease = (x) => 1 - (1 - clamp(x)) ** 3
const TEAM = [0xff3b2a, 0x1aa8ff]
const ELEM = [0xff6a1a, 0x74ed34]

function canvasTexture(res, w, h, paint) {
  const c = Object.assign(document.createElement('canvas'), { width: w, height: h })
  paint(c.getContext('2d'), w, h)
  const t = res.tex(new T.CanvasTexture(c))
  t.colorSpace = T.SRGBColorSpace
  return t
}

export function createScene({ impacts, sky, models = MODELS, onLost } = {}) {
  const canvas = document.createElement('canvas')
  const context = canvas.getContext('webgl2', { antialias: true, alpha: false, preserveDrawingBuffer: false })
  if (!context) return null
  const renderer = new T.WebGLRenderer({ canvas, context, antialias: true })
  renderer.setPixelRatio(1)
  renderer.setSize(W, H, false)
  renderer.toneMapping = T.ACESFilmicToneMapping
  renderer.toneMappingExposure = 1.25

  const res = new Resources()
  const audio = new SliceAudio()
  const scene = new T.Scene()
  scene.background = new T.Color(0x070a15)
  scene.fog = new T.Fog(0x0a0e20, 9, 22)

  const camera = new T.PerspectiveCamera(40, W / H, 0.1, 60)
  const visibleH = ((HOME * 2 * W) / 414) * (H / W)
  const dist = visibleH / 2 / Math.tan(T.MathUtils.degToRad(20))
  const camY = (582 / H - 0.5) * visibleH
  const base = new T.Vector3(0, camY, dist)

  scene.add(new T.HemisphereLight(0xbfd4ff, 0x1a1020, 1.4))
  const key = new T.DirectionalLight(0xfff0dc, 2.2)
  key.position.set(2, 6, 5)
  scene.add(key)
  const rims = [0, 1].map((n) => {
    const l = new T.PointLight(TEAM[n], 14, 9, 1.6)
    l.position.set(n ? 3.2 : -3.2, 2.2, -1.2)
    scene.add(l)
    return l
  })
  const flash = new T.PointLight(0xffffff, 0, 6, 1.5)
  scene.add(flash)

  const glowTex = canvasTexture(res, 64, 64, (c) => {
    const g = c.createRadialGradient(32, 32, 0, 32, 32, 32)
    g.addColorStop(0, '#ffffffff')
    g.addColorStop(0.3, '#ffffff88')
    g.addColorStop(1, '#ffffff00')
    c.fillStyle = g
    c.fillRect(0, 0, 64, 64)
  })
  const sprites = []
  const sprite = (color, opacity = 1) => {
    const m = res.mat(new T.SpriteMaterial({ map: glowTex, color, transparent: true, opacity, blending: T.AdditiveBlending, depthWrite: false, fog: false }))
    const s = new T.Sprite(m)
    scene.add(s)
    sprites.push(s)
    return s
  }

  // 背景与擂台
  if (sky) {
    const t = res.tex(new T.Texture(sky))
    t.colorSpace = T.SRGBColorSpace
    t.needsUpdate = true
    const back = new T.Mesh(res.geo(new T.PlaneGeometry(16, 16)), res.mat(new T.MeshBasicMaterial({ map: t, color: 0x8a90b0, fog: false })))
    back.position.set(0, 2.6, -10)
    scene.add(back)
  }
  const stone = res.mat(new T.MeshStandardMaterial({ color: 0x1b2034, roughness: 0.8, metalness: 0.2, flatShading: true }))
  const floor = new T.Mesh(res.geo(new T.CylinderGeometry(4.2, 4.5, 0.4, 32)), stone)
  floor.position.y = -0.32
  scene.add(floor)
  const pillarGeo = res.geo(new T.CylinderGeometry(0.18, 0.26, 2.4, 6))
  const lampGeo = res.geo(new T.OctahedronGeometry(0.16))
  const lampMats = TEAM.map((color) => res.mat(new T.MeshBasicMaterial({ color })))
  for (let i = 0; i < 8; i++) {
    const a = Math.PI * (1.08 + (i / 7) * 0.84)
    const p = new T.Mesh(pillarGeo, stone)
    p.position.set(Math.cos(a) * 3.9, 0.9, Math.sin(a) * 3.9)
    scene.add(p)
    const lamp = new T.Mesh(lampGeo, lampMats[i < 4 ? 0 : 1])
    lamp.position.set(p.position.x, 2.3, p.position.z)
    scene.add(lamp)
  }
  const daisGeo = res.geo(new T.CylinderGeometry(0.95, 1.05, 0.12, 24))
  const ringGeo = res.geo(new T.RingGeometry(0.86, 0.96, 48))
  const dais = [0, 1].map((n) => {
    const x = n ? HOME : -HOME
    const d = new T.Mesh(daisGeo, stone)
    d.position.set(x, -0.06, 0)
    scene.add(d)
    const ring = new T.Mesh(ringGeo, res.mat(new T.MeshBasicMaterial({ color: TEAM[n], side: T.DoubleSide })))
    ring.rotation.x = -Math.PI / 2
    ring.position.set(x, 0.01, 0)
    scene.add(ring)
    const halo = sprite(ELEM[n], 0.25)
    halo.position.set(x, 1.1, -0.6)
    halo.scale.set(2.6, 2.6, 1)
    return { ring, halo }
  })

  const actors = [0, 1].map((n) => {
    const a = character(res, n, impacts[n ? WOOD : FIRE], impacts[n ? FIRE : WOOD])
    a.root.rotation.y = n ? -1.15 : 1.15
    scene.add(a.root)
    return a
  })

  // 已授权 GLB 可选加载；失败时保留替代角色。
  let note = assetNote(models)
  const loaded = []
  let disposed = false
  for (const [n, k] of [[0, 'fire'], [1, 'wood']]) {
    const m = models[k]
    if (!m?.url || !m.license) continue
    import('three/examples/jsm/loaders/GLTFLoader.js')
      .then(({ GLTFLoader }) => new GLTFLoader().loadAsync(m.url))
      .then((gltf) => {
        if (disposed) {
          const tmp = new Resources()
          tmp.adopt(gltf.scene)
          tmp.dispose()
          return
        }
        const model = res.adopt(gltf.scene)
        const box = new T.Box3().setFromObject(model)
        const s = 2.1 / Math.max(0.01, box.max.y - box.min.y)
        model.scale.setScalar(s)
        model.position.y = -box.min.y * s
        const holder = new T.Group()
        holder.add(model)
        holder.rotation.y = actors[n].root.rotation.y
        scene.add(holder)
        actors[n].root.visible = false
        let mixer = null
        if (gltf.animations[0]) {
          mixer = res.mixer(new T.AnimationMixer(model), model)
          mixer.clipAction(gltf.animations[0]).play()
        }
        loaded[n] = { holder, mixer, dur: gltf.animations[0]?.duration || 1 }
      })
      .catch(() => {
        note = `替代资产：${k === 'fire' ? '红火' : '蓝木'} GLB 载入失败，使用原创程序化角色`
      })
  }

  const pool = new ParticlePool(res)
  scene.add(pool.mesh)
  const ambient = new ParticlePool(res, 64)
  scene.add(ambient.mesh)
  for (let i = 0; i < 64; i++) {
    const n = i % 2
    const a = rand(i + 7) * Math.PI * 2
    const r = 0.5 + rand(i) * 0.7
    ambient.spawn(0, 1, (n ? HOME : -HOME) + Math.cos(a) * r, 0, Math.sin(a) * r * 0.6, 0, 2.2 + rand(i + 5), 0, 0.018 + rand(i + 3) * 0.018, i % 4 ? ELEM[n] : 0xfff0c0)
  }

  // 弹道与受击特效，复用固定网格。
  const orbGeo = res.geo(new T.IcosahedronGeometry(0.14, 1))
  const orbMat = res.mat(new T.MeshBasicMaterial({ color: 0xffffff }))
  const orbs = Array.from({ length: 7 }, () => {
    const o = new T.Mesh(orbGeo, orbMat)
    o.visible = false
    scene.add(o)
    return { o, glow: sprite(0xffffff, 0), trail: Array.from({ length: 5 }, () => sprite(0xffffff, 0)) }
  })
  const waveGeo = res.geo(new T.RingGeometry(0.8, 1, 40))
  const waves = Array.from({ length: 7 }, () => {
    const w = new T.Mesh(waveGeo, res.mat(new T.MeshBasicMaterial({ transparent: true, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide })))
    w.visible = false
    scene.add(w)
    return w
  })
  const vineGeo = res.geo(new T.ConeGeometry(0.09, 1.6, 5))
  vineGeo.translate(0, 0.8, 0)
  const vineMat = res.mat(new T.MeshStandardMaterial({ color: 0x3f8f2a, emissive: 0x1d5a10, flatShading: true }))
  const vines = Array.from({ length: 9 }, () => {
    const v = new T.Mesh(vineGeo, vineMat)
    v.visible = false
    scene.add(v)
    return v
  })
  const burst = sprite(0xffffff, 0)

  let fightKey = null
  let lastT = null
  let lost = false
  const lostHandler = (e) => {
    e.preventDefault()
    lost = true
    onLost?.()
  }
  canvas.addEventListener('webglcontextlost', lostHandler)

  const hitPoint = (n, j, out) => out.set((n ? -1 : 1) * (HOME - 0.2), 1.05 + 0.2 * Math.sin(5 + j * 2.45), 0.25)
  const v1 = new T.Vector3()
  const v2 = new T.Vector3()

  function buildBursts(g) {
    pool.clear()
    if (g.phase !== 'fight') return
    for (let n = 0; n < 2; n++) {
      const r = g.rec[n]
      if (!r.damage) continue
      impacts[r.lead].forEach((h, j) => {
        const last = j === 6
        const count = last ? 110 : 34
        const at = g.since + ATTACK_START[n] + h
        hitPoint(n, j, v1)
        for (let i = 0; i < count; i++) {
          const s = n * 1000 + j * 131 + i
          const a = rand(s) * Math.PI * 2
          const sp = (last ? 5 : 3.4) * (0.35 + rand(s + 0.5))
          const color = i % 5 === 0 ? 0xffe9a8 : n ? (i % 2 ? 0x5fd02a : 0x3aa8ff) : i % 2 ? 0xff3a10 : 0xff9a20
          const r0 = 0.08 + rand(s + 0.3) * (last ? 0.35 : 0.18)
          pool.spawn(at, (last ? 0.8 : 0.45) * (0.6 + 0.4 * rand(s + 0.2)), v1.x + Math.cos(a) * r0, v1.y + Math.sin(a) * r0, v1.z, Math.cos(a) * sp, Math.sin(a) * sp + (n ? 0.4 : 1.2), (rand(s + 0.7) - 0.5) * sp, (last ? 0.055 : 0.045) * (0.6 + rand(s + 0.9)), color, n ? 3 : -1.5, n ? 2.4 : 1.6)
        }
      })
    }
  }

  function render(g) {
    const t = g.t
    const atk = attackAt(g, impacts)
    const ult = g.liveUlt()
    const keyNow = g.phase === 'fight' ? `${g.match || ''}:${g.round}:${g.since}` : null
    if (keyNow !== fightKey) {
      fightKey = keyNow
      buildBursts(g)
      lastT = t - 0.05
    }
    if (keyNow && lastT !== null && t - lastT < 0.5) for (const h of crossedHits(g, impacts, lastT, t)) audio.hit(h.e, h.j)
    lastT = t

    const pt = atk ? poseTime(atk) : 0
    for (let n = 0; n < 2; n++) {
      const a = actors[n]
      const dir = n ? -1 : 1
      let x = -dir * HOME
      let power = 0.15
      if (atk) {
        const env = clamp(atk.a * 3) * clamp((ATTACK_LENGTH - atk.a) * 3)
        if (atk.n === n) {
          a.sample('attack', pt)
          x += dir * 0.35 * env
          power = 0.6 + 0.4 * env
        } else {
          a.sample('hurt', pt)
          x -= dir * 0.12 * env
        }
      } else {
        a.sample('idle', t + n * 0.7)
        if (ult?.n === n) power = 1
      }
      a.root.position.set(x, 0, 0)
      a.setGlow(power)
      const m = loaded[n]
      if (m) {
        m.holder.position.set(x, 0, 0)
        m.mixer?.setTime(t % m.dur)
      }
      dais[n].halo.material.opacity = 0.15 + 0.35 * power
      dais[n].ring.scale.setScalar(1 + 0.03 * Math.sin(t * 3 + n))
      rims[n].intensity = 12 + 10 * power
    }

    // 弹道
    flash.intensity = 0
    burst.material.opacity = 0
    for (let i = 0; i < 7; i++) {
      const { o, glow, trail } = orbs[i]
      const w = waves[i]
      o.visible = false
      glow.material.opacity = 0
      for (const s of trail) s.material.opacity = 0
      w.visible = false
      if (!atk) continue
      const q = atk.a - atk.hits[i]
      const last = i === 6
      const col = ELEM[atk.n]
      hitPoint(atk.n, i, v1)
      if (q > -0.2 && q < 0.02) {
        const b = ease((q + 0.2) / 0.2)
        actors[atk.n].hand(v2)
        o.position.lerpVectors(v2, v1, b)
        o.position.y += Math.sin(b * Math.PI) * 0.35 * Math.sin(i * 2)
        o.scale.setScalar(last ? 2.4 : 1)
        orbMat.color.set(col)
        o.visible = true
        glow.position.copy(o.position)
        glow.material.color.set(col)
        glow.material.opacity = 0.9
        glow.scale.setScalar(last ? 1.8 : 0.8)
        trail.forEach((s, k) => {
          const bb = Math.max(0, b - (k + 1) * 0.08)
          s.position.lerpVectors(v2, v1, bb)
          s.position.y += Math.sin(bb * Math.PI) * 0.35 * Math.sin(i * 2)
          s.material.color.set(col)
          s.material.opacity = 0.7 - k * 0.12
          s.scale.setScalar((last ? 1.2 : 0.6) * (1 - k * 0.14))
        })
      }
      const life = last ? 0.75 : 0.35
      if (q >= 0 && q < life) {
        const u = q / life
        w.visible = true
        w.position.copy(v1)
        w.quaternion.copy(camera.quaternion)
        w.scale.setScalar((last ? 1.3 : 0.55) * ease(u * 1.4) + 0.05)
        w.material.color.set(col)
        w.material.opacity = (1 - u) * 0.7
      }
    }
    if (atk && atk.j >= 0) {
      const last = atk.j === 6
      const u = clamp(atk.k / (last ? 0.6 : 0.22))
      hitPoint(atk.n, atk.j, v1)
      burst.position.copy(v1)
      burst.material.color.set(ELEM[atk.n])
      burst.material.opacity = (1 - u) * 0.75
      burst.scale.setScalar(last ? 2.4 : 1.1)
      flash.position.copy(v1).setZ(1)
      flash.color.set(ELEM[atk.n])
      flash.intensity = (1 - u) * (last ? 40 : 16)
    }
    vines.forEach((v, i) => {
      v.visible = false
      if (!atk || atk.n !== 1 || atk.j < 0) return
      const from = atk.j === 6 ? atk.hits[6] : atk.hits[atk.j - (atk.j % 3)]
      const age = atk.a - from
      const big = atk.j === 6
      if (!big && i > 3) return
      const k = Math.sin(clamp(age / (big ? 0.75 : 0.5)) * Math.PI)
      if (k <= 0) return
      const a = (i / vines.length) * Math.PI * 2
      v.visible = true
      v.position.set(-HOME + Math.cos(a) * 0.7, 0, Math.sin(a) * 0.5)
      v.rotation.set(Math.sin(a) * -0.5, 0, Math.cos(a) * 0.5)
      v.scale.set(1, k * (big ? 1.3 : 0.7), 1)
    })

    pool.update(t)
    for (let i = 0; i < ambient.capacity; i++) {
      const s = ambient.slots[i]
      s.born = t - ((t * 0.12 + rand(i + 40)) % 1)
    }
    ambient.update(t)

    // 镜头
    let zoom = 0
    let focus = 0
    if (atk) {
      const env = clamp(atk.a * 2) * clamp((2.9 - atk.a) * 2)
      zoom = env * (0.2 + 0.25 * clamp((atk.a - 1.65) * 2.5))
      focus = (atk.n ? -1 : 1) * 0.08 * env
    } else if (ult) zoom = 0.35 * Math.sin((Math.PI * (t - ult.t)) / 3)
    let [sx, sy] = shake(atk, t)
    if (ult && t - ult.t > 1.13 && t - ult.t < 2.2) {
      sx = 0.04 * Math.sin(t * 90)
      sy = 0.04 * Math.cos(t * 120)
    }
    camera.position.set(base.x + focus + sx, base.y + sy, base.z - zoom)
    camera.rotation.set(0, 0, sx * 0.15)
    for (const s of sprites) s.visible = s.material.opacity > 0.001
    renderer.render(scene, camera)
  }

  return {
    canvas,
    audio,
    get note() {
      return note
    },
    get lost() {
      return lost
    },
    draw(c, g) {
      render(g)
      c.drawImage(canvas, 0, 0, W, H)
      const top = c.createLinearGradient(0, 0, 0, 210)
      top.addColorStop(0, '#050713f0')
      top.addColorStop(0.6, '#080b1c99')
      top.addColorStop(1, '#080c1c00')
      c.fillStyle = top
      c.fillRect(0, 0, W, 210)
    },
    stats() {
      return { ...renderer.info.memory, calls: renderer.info.render.calls, triangles: renderer.info.render.triangles }
    },
    dispose() {
      if (disposed) return
      disposed = true
      canvas.removeEventListener('webglcontextlost', lostHandler)
      audio.dispose()
      pool.dispose()
      ambient.dispose()
      scene.clear()
      res.dispose()
      renderer.renderLists.dispose()
      renderer.dispose()
      renderer.forceContextLoss()
      canvas.width = canvas.height = 0
    },
  }
}
