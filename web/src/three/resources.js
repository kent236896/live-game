// 统一登记三维资源，退出时全部释放。
export const live = { scenes: 0, geometries: 0, materials: 0, textures: 0, mixers: 0, audio: 0 }

export class Resources {
  constructor() {
    this.items = { geometries: new Set(), materials: new Set(), textures: new Set() }
    this.mixers = []
    this.closed = false
    live.scenes++
  }
  add(kind, item) {
    if (!this.items[kind].has(item)) {
      this.items[kind].add(item)
      live[kind]++
    }
    return item
  }
  geo(g) {
    return this.add('geometries', g)
  }
  mat(m) {
    return this.add('materials', m)
  }
  tex(t) {
    return this.add('textures', t)
  }
  mixer(m, root) {
    this.mixers.push([m, root])
    live.mixers++
    return m
  }
  adopt(root) {
    root.traverse((o) => {
      if (o.geometry) this.geo(o.geometry)
      for (const m of [o.material].flat()) {
        if (!m) continue
        this.mat(m)
        for (const v of Object.values(m)) if (v?.isTexture) this.tex(v)
      }
    })
    return root
  }
  dispose() {
    if (this.closed) return
    this.closed = true
    for (const [m, root] of this.mixers) {
      m.stopAllAction()
      m.uncacheRoot(root)
      live.mixers--
    }
    this.mixers.length = 0
    for (const [kind, set] of Object.entries(this.items)) {
      for (const item of set) {
        item.dispose()
        live[kind]--
      }
      set.clear()
    }
    live.scenes--
  }
}
