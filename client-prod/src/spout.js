import { stage } from '@web/stage.js'
import { sticker } from './sticker.js'

// One read-only view of the host's state. Never log in or acknowledge events here.
export async function output() {
  let state, notice, follow, render, mode
  window.outputOnly.listen(({ type, value }) => {
    if (type === 'init') {
      follow = value.follow
      notice = value.notice
      state = value.state
    } else if (type === 'state') state = value
    else if (type === 'follow') notice = value
    else if (type === 'mode') mode = value
    if (render && state && ['init', 'state'].includes(type)) render.update(state)
    if (render && type === 'mode') void render.renderer(mode)
  })
  const root = document.getElementById('app')
  Object.assign(root.style, { position: 'fixed', inset: '0', overflow: 'hidden' })
  const make = () => {
    const el = document.createElement('canvas')
    el.width = 1080
    el.height = 1920
    root.append(el)
    return el
  }
  render = await stage(make(), make(), () => {}, undefined,
    (ctx, now) => { if (follow) sticker(ctx, now, notice) })
  if (state) render.update(state)
  if (mode) await render.renderer(mode)
  window.addEventListener('unload', () => render.dispose(), { once: true })
}
