import * as T from 'three'
import { ATTACK_LENGTH } from './timeline.js'

export const JOINTS = ['hips', 'spine', 'chest', 'head', 'armL', 'foreL', 'armR', 'foreR', 'legL', 'shinL', 'legR', 'shinR']

const PALETTES = [
  { body: 0x8e1c16, trim: 0xffb347, skin: 0xf0c29a, glow: 0xff5a1a, dark: 0x2a0d10 },
  { body: 0x16407e, trim: 0x7ee35a, skin: 0xe8c4a2, glow: 0x6dff4a, dark: 0x0b1a30 },
]

function quat(x = 0, y = 0, z = 0) {
  return new T.Quaternion().setFromEuler(new T.Euler(x, y, z)).toArray()
}

function clip(name, duration, frames) {
  const times = frames.map((f) => f[0])
  const tracks = JOINTS.map((j) => new T.QuaternionKeyframeTrack(j + '.quaternion', times, frames.flatMap((f) => quat(...(f[1][j] || [])))))
  tracks.push(new T.VectorKeyframeTrack('hips.position', times, frames.flatMap((f) => [0, 1.02 + (f[1].lift || 0), f[1].push || 0])))
  return new T.AnimationClip(name, duration, tracks)
}

const stance = {
  spine: [0.08, 0, 0],
  chest: [0, -0.25, 0],
  head: [0, 0.25, 0],
  armL: [-0.7, 0, 0.25],
  foreL: [-1.1, 0, 0],
  armR: [-0.5, 0, -0.3],
  foreR: [-1.2, 0, 0],
  legL: [-0.35, 0, 0.12],
  shinL: [0.45, 0, 0],
  legR: [0.25, 0, -0.12],
  shinR: [0.3, 0, 0],
  lift: -0.06,
}
const pose = (o) => ({ ...stance, ...o })

function idleClip() {
  const breathe = pose({ chest: [0.06, -0.2, 0], armL: [-0.78, 0, 0.3], armR: [-0.58, 0, -0.34], lift: -0.1 })
  return clip('idle', 1.6, [[0, stance], [0.8, breathe], [1.6, stance]])
}

// 每个接触帧都落在 IMPACTS 上，接触前蓄力。
function attackClip(hits, wood) {
  const frames = [[0, stance]]
  hits.forEach((h, i) => {
    const prev = i ? hits[i - 1] : 0
    const wind = prev + (h - prev) * 0.45
    const side = i % 2 ? -1 : 1
    const last = i === hits.length - 1
    frames.push([
      wind,
      last
        ? pose({ spine: [-0.25, 0, 0], chest: [-0.2, 0, 0], armL: [-2.9, 0, 0.35], foreL: [-0.3, 0, 0], armR: [-2.9, 0, -0.35], foreR: [-0.3, 0, 0], lift: 0.12, push: -0.1 })
        : pose({ chest: [0, -0.6 * side, 0], armL: [-0.3, 0, 0.4], armR: [-0.3, 0, -0.4], lift: -0.12, push: -0.08 }),
    ])
    const strike = last
      ? pose({ spine: [0.35, 0, 0], chest: [0.2, 0, 0], head: [-0.3, 0, 0], armL: [-1.5, 0, 0.1], foreL: [0, 0, 0], armR: [-1.5, 0, -0.1], foreR: [0, 0, 0], legL: [-0.7, 0, 0.1], shinL: [0.7, 0, 0], legR: [0.5, 0, -0.1], lift: -0.14, push: 0.25 })
      : wood && i === 3
        ? pose({ spine: [-0.2, 0, 0], legR: [-1.5, 0, -0.1], shinR: [0.1, 0, 0], armL: [-0.4, 0, 0.8], armR: [-0.4, 0, -0.8], push: 0.15 })
        : pose({
            spine: [0.2, 0.3 * side, 0],
            chest: [0.1, 0.5 * side, 0],
            head: [0, -0.6 * side, 0],
            ...(side > 0 ? { armR: [-1.6, 0, 0.15], foreR: [-0.05, 0, 0] } : { armL: [-1.6, 0, -0.15], foreL: [-0.05, 0, 0] }),
            lift: -0.1,
            push: 0.18,
          })
    frames.push([h, strike])
  })
  frames.push([Math.min(ATTACK_LENGTH - 0.2, hits.at(-1) + 0.4), pose({ spine: [0.2, 0, 0], armL: [-1.1, 0, 0.2], armR: [-1.1, 0, -0.2], lift: -0.1, push: 0.1 })])
  frames.push([ATTACK_LENGTH, stance])
  return clip('attack', ATTACK_LENGTH, frames)
}

function hurtClip(hits) {
  const frames = [[0, stance]]
  hits.forEach((h, i) => {
    const last = i === hits.length - 1
    const prev = frames.at(-1)[0]
    if (h - 0.02 > prev) frames.push([h - 0.02, stance])
    const next = hits[i + 1] ?? ATTACK_LENGTH
    frames.push([
      h + 0.03,
      pose({ spine: [last ? -0.5 : -0.28, 0, 0], chest: [-0.2, 0.3 * (i % 2 ? 1 : -1), 0], head: [-0.4, 0, 0], armL: [-0.2, 0, 0.7], armR: [-0.2, 0, -0.7], lift: last ? 0.08 : -0.04, push: last ? -0.35 : -0.15 }),
    ])
    frames.push([Math.min(next - 0.04, h + (last ? 0.5 : 0.12)), stance])
  })
  frames.push([ATTACK_LENGTH, stance])
  return clip('hurt', ATTACK_LENGTH, frames)
}

export function character(res, n, hits, incoming) {
  const p = PALETTES[n]
  const wood = n === 1
  const std = (color, extra = {}) => res.mat(new T.MeshStandardMaterial({ color, roughness: 0.55, metalness: 0.15, flatShading: true, ...extra }))
  const body = std(p.body)
  const trim = std(p.trim, { metalness: 0.5, roughness: 0.35 })
  const skin = std(p.skin)
  const dark = std(p.dark)
  const glow = res.mat(new T.MeshBasicMaterial({ color: p.glow }))
  const aura = res.mat(new T.MeshBasicMaterial({ color: p.glow, transparent: true, opacity: 0.55, blending: T.AdditiveBlending, depthWrite: false }))

  const g = {
    box: res.geo(new T.BoxGeometry(1, 1, 1)),
    ball: res.geo(new T.IcosahedronGeometry(0.5, 1)),
    limb: res.geo(new T.CylinderGeometry(0.5, 0.38, 1, 7)),
    cone: res.geo(new T.ConeGeometry(0.5, 1, 6)),
    skirt: res.geo(new T.CylinderGeometry(0.32, 0.5, 1, 8, 1, true)),
  }
  const skirtMat = std(p.body, { side: T.DoubleSide })
  const root = new T.Group()
  root.scale.setScalar(0.86)
  const joint = {}
  const add = (name, parent, x, y, z = 0) => {
    const o = new T.Object3D()
    o.name = name
    o.position.set(x, y, z)
    parent.add(o)
    joint[name] = o
    return o
  }
  const part = (parent, geo, mat, pos, scale, rot = [0, 0, 0]) => {
    const m = new T.Mesh(geo, mat)
    m.position.set(...pos)
    m.scale.set(...scale)
    m.rotation.set(...rot)
    parent.add(m)
    return m
  }

  const hips = add('hips', root, 0, 1.02)
  part(hips, g.box, dark, [0, 0, 0], [0.42, 0.2, 0.28])
  part(hips, g.box, trim, [0, 0.08, 0], [0.46, 0.07, 0.32])
  part(hips, g.skirt, skirtMat, [0, -0.18, 0], [0.62, 0.42, 0.46])
  const spine = add('spine', hips, 0, 0.1)
  part(spine, g.limb, body, [0, 0.12, 0], [0.38, 0.26, 0.26])
  const chest = add('chest', spine, 0, 0.22)
  part(chest, g.box, body, [0, 0.16, 0], [0.52, 0.36, 0.3])
  part(chest, g.ball, glow, [0, 0.18, 0.16], [0.12, 0.12, 0.06])
  const head = add('head', chest, 0, 0.38)
  part(head, g.limb, skin, [0, 0.03, 0], [0.12, 0.1, 0.12])
  part(head, g.ball, skin, [0, 0.2, 0.01], [0.3, 0.34, 0.3])
  part(head, g.ball, dark, [0, 0.27, -0.04], [0.33, 0.28, 0.32])
  part(head, g.box, glow, [0, 0.21, 0.15], [0.18, 0.025, 0.02])

  for (const [s, side] of [[1, 'L'], [-1, 'R']]) {
    const arm = add('arm' + side, chest, 0.33 * s, 0.28)
    part(arm, g.ball, trim, [0, 0, 0], [0.24, 0.2, 0.24])
    part(arm, g.limb, body, [0, -0.17, 0], [0.14, 0.34, 0.14])
    const fore = add('fore' + side, arm, 0, -0.34)
    part(fore, g.limb, dark, [0, -0.15, 0], [0.12, 0.3, 0.12])
    part(fore, g.ball, skin, [0, -0.34, 0], [0.13, 0.13, 0.13])
    part(fore, g.ball, aura, [0, -0.36, 0], [0.22, 0.22, 0.22])
    const leg = add('leg' + side, hips, 0.13 * s, -0.05)
    part(leg, g.limb, dark, [0, -0.24, 0], [0.19, 0.48, 0.19])
    const shin = add('shin' + side, leg, 0, -0.48)
    part(shin, g.limb, body, [0, -0.22, 0], [0.15, 0.44, 0.15])
    part(shin, g.box, dark, [0, -0.45, 0.05], [0.16, 0.09, 0.26])
  }

  const ornaments = new T.Group()
  if (wood) {
    head.add(ornaments)
    for (const s of [-1, 1]) {
      part(ornaments, g.cone, trim, [0.12 * s, 0.46, -0.02], [0.07, 0.3, 0.07], [0, 0, -0.5 * s])
      part(ornaments, g.cone, glow, [0.2 * s, 0.5, -0.02], [0.05, 0.16, 0.05], [0, 0, -1 * s])
    }
    part(joint.foreR, g.limb, std(0x6b4a2b), [0, -0.5, 0.12], [0.05, 0.9, 0.05], [-0.35, 0, 0])
    part(joint.foreR, g.ball, glow, [0, -0.93, 0.28], [0.16, 0.16, 0.16])
    for (let i = 0; i < 5; i++) part(chest, g.cone, trim, [(i - 2) * 0.12, 0.3, -0.2], [0.12, 0.4, 0.04], [-0.4, 0, (i - 2) * -0.3])
  } else {
    head.add(ornaments)
    for (let i = 0; i < 5; i++) part(ornaments, g.cone, i % 2 ? trim : glow, [(i - 2) * 0.06, 0.44 + (2 - Math.abs(i - 2)) * 0.04, -0.05], [0.1, 0.26, 0.1], [-0.3, 0, (i - 2) * -0.25])
    for (const side of ['L', 'R']) {
      part(joint['fore' + side], g.cone, glow, [0, -0.5, 0], [0.16, 0.3, 0.16], [Math.PI, 0, 0])
      part(joint['fore' + side], g.limb, trim, [0, -0.2, 0], [0.15, 0.12, 0.15])
    }
    part(chest, g.box, std(0xc2301c, { side: T.DoubleSide }), [0, -0.15, -0.2], [0.5, 0.9, 0.03], [0.15, 0, 0])
  }

  const mixer = res.mixer(new T.AnimationMixer(root), root)
  const actions = {
    idle: mixer.clipAction(idleClip()),
    attack: mixer.clipAction(attackClip(hits, wood)),
    hurt: mixer.clipAction(hurtClip(incoming)),
  }
  for (const [k, a] of Object.entries(actions)) {
    if (k !== 'idle') {
      a.setLoop(T.LoopOnce, 1)
      a.clampWhenFinished = true
    }
  }
  let current = null
  function sample(name, time) {
    const a = actions[name]
    if (current !== a) {
      current?.stop()
      a.reset().play()
      current = a
    }
    const d = a.getClip().duration
    a.paused = false
    a.enabled = true
    a.time = name === 'idle' ? ((time % d) + d) % d : Math.min(Math.max(time, 0), d - 1e-4)
    mixer.update(0)
  }
  const hand = new T.Vector3()
  return {
    root,
    sample,
    hand(out = hand) {
      root.updateMatrixWorld(true)
      return joint.foreR.localToWorld(out.set(0, -0.36, 0))
    },
    setGlow(v) {
      aura.opacity = 0.35 + 0.5 * v
      ornaments.scale.setScalar(1 + 0.25 * v)
    },
  }
}
