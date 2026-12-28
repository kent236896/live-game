// 透明 WebGL 层。用一组立体晶片沿 Z 轴穿过擂台，合击和命中时加速。
import * as T from 'three'
export function field(canvas) {
  const context = canvas.getContext('webgl2', { alpha: true, antialias: true })
  if (!context) return null
  const renderer = new T.WebGLRenderer({ canvas, context, alpha: true })
  renderer.setSize(canvas.width, canvas.height, false)
  const scene = new T.Scene(),
    camera = new T.PerspectiveCamera(43, 9 / 16, 0.1, 24)
  camera.position.z = 9
  const geometry = new T.OctahedronGeometry(0.026),
    material = new T.MeshBasicMaterial({
      transparent: true,
      opacity: 0.75,
      blending: T.AdditiveBlending,
    })
  const mesh = new T.InstancedMesh(geometry, material, 104),
    obj = new T.Object3D()
  mesh.frustumCulled = false
  scene.add(mesh)
  for (let i = 0; i < mesh.count; i++)
    mesh.setColorAt(i, new T.Color(i % 2 ? 0x6addff : 0xffb051))
  return {
    draw(t, burst) {
      const k = burst ? 1 : 0.26
      for (let i = 0; i < mesh.count; i++) {
        const a = i * 13.57 + t * 0.4,
          d = (i * 0.618 + t * 0.37) % 1,
          side = i % 2 ? 1 : -1
        obj.position.set(
          side * (1 + Math.cos(a) * d * k * 1.5),
          0.81 + Math.sin(a) * d * k * 1.48 + d * 0.4,
          d * 3.1 - 1.8,
        )
        obj.scale.setScalar((1 - d) * k)
        obj.scale.y *= 3
        obj.rotation.set(t * 2, a, a - 1.57)
        obj.updateMatrix()
        mesh.setMatrixAt(i, obj.matrix)
      }
      mesh.instanceMatrix.needsUpdate = true
      renderer.render(scene, camera)
    },
    dispose() {
      mesh.dispose()
      geometry.dispose()
      material.dispose()
      renderer.dispose()
    },
  }
}
