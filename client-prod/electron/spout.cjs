const path = require('node:path')

function senderName(appId) {
  if (!/^tt[a-zA-Z0-9]{1,100}$/.test(appId)) throw new Error('缺少有效的游戏 AppID')
  return 'mate_spout_' + appId
}

// The NT handle belongs to Electron. Never serialize it to a renderer.
function publish(texture, native, name) {
  if (!texture) return false
  try {
    const { widgetType, pixelFormat, codedSize, handle } = texture.textureInfo
    if (widgetType !== 'frame' || !['rgba', 'bgra'].includes(pixelFormat) ||
        codedSize.width !== 1080 || codedSize.height !== 1920 ||
        !Buffer.isBuffer(handle.ntHandle) || handle.ntHandle.length !== 8) return false
    return native.send(handle.ntHandle, name)
  } finally {
    texture.release()
  }
}

function startSender(BrowserWindow, appId, follow, onStatus) {
  const name = senderName(appId)
  const native = require('./sender.node')
  const win = new BrowserWindow({
    show: false, width: 1080, height: 1920, useContentSize: true, frame: false,
    webPreferences: {
      preload: path.join(__dirname, 'output.cjs'), sandbox: true, contextIsolation: true,
      nodeIntegration: false, devTools: false, backgroundThrottling: false,
      offscreen: { useSharedTexture: true },
    },
  })
  const wc = win.webContents
  let state, notice, mode, ready = false, stopped = false, last = 0, healthy
  const status = ok => { if (healthy !== ok) { healthy = ok; onStatus(ok) } }
  const watch = setInterval(() => { if (Date.now() - last > 3000) status(false) }, 3000)
  const stop = () => {
    if (stopped) return
    stopped = true
    clearInterval(watch)
    if (!win.isDestroyed()) win.destroy()
    native.close()
  }
  win.once('closed', stop)
  wc.setWindowOpenHandler(() => ({ action: 'deny' }))
  wc.on('will-navigate', e => e.preventDefault())
  wc.setAudioMuted(true)
  wc.setFrameRate(30)
  wc.on('paint', ({ texture }) => {
    if (stopped || !ready) { texture?.release(); return }
    try {
      const ok = publish(texture, native, name)
      if (ok) last = Date.now()
      status(ok)
    } catch { status(false) }
  })
  wc.once('render-process-gone', () => { status(false); stop() })
  const update = (type, value) => {
    if (stopped) return
    if (type === 'state') {
      if (!value?.room || (state && value.room.version <= state.room.version)) return
      state = value
    } else if (type === 'follow') notice = value
    else if (type === 'mode') mode = value
    if (ready) wc.send('output', { type, value })
  }
  win.loadURL('livegame://app/#output').then(() => {
    if (stopped) return
    ready = true
    wc.send('output', { type: 'init', value: { follow, state, notice } })
    if (mode) wc.send('output', { type: 'mode', value: mode })
    wc.invalidate()
  }).catch(() => { status(false); stop() })
  return { stop, update }
}
module.exports = { startSender, publish, senderName }
