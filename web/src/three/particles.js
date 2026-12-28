import * as T from 'three'

// 固定容量粒子池。槽位循环复用，运行中不分配新对象。
export class ParticlePool {
  constructor(res, capacity = 720) {
    this.capacity = capacity
    this.cursor = 0
    this.slots = Array.from({ length: capacity }, () => ({
      born: -1, life: 0, x: 0, y: 0, z: 0, vx: 0, vy: 0, vz: 0, g: 0, size: 0, spin: 0, stretch: 1,
    }))
    const geo = res.geo(new T.IcosahedronGeometry(1, 0))
    const mat = res.mat(
      new T.MeshBasicMaterial({ transparent: true, blending: T.AdditiveBlending, depthWrite: false }),
    )
    this.mesh = new T.InstancedMesh(geo, mat, capacity)
    this.mesh.frustumCulled = false
    this.mesh.instanceMatrix.setUsage(T.DynamicDrawUsage)
    this.dummy = new T.Object3D()
    this.color = new T.Color()
    this.dummy.scale.setScalar(0)
    this.dummy.updateMatrix()
    for (let i = 0; i < capacity; i++) {
      this.mesh.setMatrixAt(i, this.dummy.matrix)
      this.mesh.setColorAt(i, this.color.set(0))
    }
  }
  clear() {
    for (const s of this.slots) s.life = 0
    this.cursor = 0
  }
  spawn(born, life, x, y, z, vx, vy, vz, size, color, g = 0, stretch = 1) {
    const i = this.cursor
    this.cursor = (i + 1) % this.capacity
    const s = this.slots[i]
    s.born = born
    s.life = life
    s.x = x
    s.y = y
    s.z = z
    s.vx = vx
    s.vy = vy
    s.vz = vz
    s.g = g
    s.size = size
    s.spin = i * 0.37
    s.stretch = stretch
    this.mesh.setColorAt(i, this.color.set(color))
    this.mesh.instanceColor.needsUpdate = true
  }
  update(t) {
    const d = this.dummy
    let alive = 0
    for (let i = 0; i < this.capacity; i++) {
      const s = this.slots[i]
      const age = t - s.born
      if (s.life > 0 && age >= 0 && age < s.life) {
        alive++
        const u = age / s.life
        d.position.set(s.x + s.vx * age, s.y + s.vy * age - 0.5 * s.g * age * age, s.z + s.vz * age)
        const k = s.size * (1 - u * u)
        d.scale.set(k, k * s.stretch, k)
        d.rotation.set(s.spin + age * 6, s.spin * 2 + age * 4, 0)
      } else d.scale.setScalar(0)
      d.updateMatrix()
      this.mesh.setMatrixAt(i, d.matrix)
    }
    this.mesh.instanceMatrix.needsUpdate = true
    return alive
  }
  dispose() {
    this.mesh.dispose()
  }
}

export const rand = (i) => {
  const x = Math.sin(i * 127.1 + 311.7) * 43758.5453
  return x - Math.floor(x)
}
