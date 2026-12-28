const { app, BrowserWindow, Menu, ipcMain, protocol, net } = require('electron')
const fs = require('node:fs')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const config = require('./config.json')

protocol.registerSchemesAsPrivileged([{ scheme: 'livegame', privileges: { standard: true, secure: true, supportFetchAPI: true } }])

const root = path.join(__dirname, 'web')
const launch = process.argv.find((a) => a.startsWith('-token='))?.slice(7) || ''
let session = ''
let sender
if (config.spout) app.commandLine.appendSwitch('force-device-scale-factor', '1')
let host
ipcMain.on('mode', (e, mode) => {
  if (e.sender === host && ['canvas', 'three'].includes(mode)) sender?.update('mode', mode)
})

async function call(method, route, body) {
  const headers = {}
  if (session) headers.Authorization = 'Bearer ' + session
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch(config.server + route, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    redirect: 'error',
    signal: AbortSignal.timeout(15000),
  })
  const text = await res.text()
  let parsed = null
  try {
    parsed = text ? JSON.parse(text) : null
  } catch {}
  return { status: res.status, body: parsed }
}

const routes = {
  follow: () => call('GET', '/v1/follow'),
  state: (a) => call('GET', '/v1/state?since=' + Number(a.since)),
  command: (a) => call('POST', '/v1/command', a),
  connect: () => call('POST', '/v1/events/connect'),
  events: (a) => call('GET', `/v1/events?generation=${Number(a.generation)}${a.replay ? '&replay=1&after=' + Number(a.after || 0) : ''}`),
  receipts: (a) => call('POST', '/v1/events/receipts', a),
}

ipcMain.handle('open', async (e) => {
  if (e.sender !== host) return { status: 403 }
  if (!launch) return { status: 0 }
  try {
    const r = await call('POST', '/v1/session', { app: config.app, token: launch })
    if (r.status !== 200) return { status: r.status }
    session = r.body.token
    const spout = Boolean(config.spout && r.body.game === 'wuxing')
    let spoutError = false
    if (spout && !sender) {
      try {
        sender = require('./spout.cjs').startSender(BrowserWindow, r.body.app_id, r.body.follow,
          ok => { if (!host.isDestroyed()) host.send('spout-status', ok) })
      } catch { spoutError = true }
    }
    return { status: 200, game: r.body.game, follow: r.body.follow, spoutError }
  } catch {
    return { status: 503 }
  }
})
ipcMain.handle('api', async (_e, name, arg) => {
  if (_e.sender !== host || !session || !Object.hasOwn(routes, name)) return { status: 400 }
  try {
    const result = await routes[name](arg || {})
    if (result.status === 200 && ['state', 'command', 'follow'].includes(name))
      sender?.update(name === 'follow' ? name : 'state', result.body)
    return result
  } catch {
    return { status: 503 }
  }
})

app.whenReady().then(async () => {
  Menu.setApplicationMenu(null)
  protocol.handle('livegame', async (req) => {
    const rel = decodeURIComponent(new URL(req.url).pathname)
    const file = path.normalize(path.join(root, rel === '/' ? 'index.html' : rel))
    if (!file.startsWith(root + path.sep)) return new Response('', { status: 403 })
    if (file.endsWith('.mp3')) {
      // 媒体元素需要支持分段读取。
      const data = await fs.promises.readFile(file)
      const headers = { 'Content-Type': 'audio/mpeg', 'Accept-Ranges': 'bytes' }
      const m = /^bytes=(\d+)-(\d*)$/.exec(req.headers.get('range') || '')
      if (!m) return new Response(data, { headers: { ...headers, 'Content-Length': String(data.length) } })
      const start = Number(m[1])
      const end = m[2] ? Math.min(Number(m[2]), data.length - 1) : data.length - 1
      if (start > end) return new Response('', { status: 416 })
      return new Response(data.subarray(start, end + 1), {
        status: 206,
        headers: { ...headers, 'Content-Range': `bytes ${start}-${end}/${data.length}`, 'Content-Length': String(end - start + 1) },
      })
    }
    return net.fetch(pathToFileURL(file).toString())
  })
  const win = new BrowserWindow({
    title: '五行擂台',
    width: 1180,
    height: 920,
    minWidth: 780,
    minHeight: 660,
    backgroundColor: '#0b101a',
    webPreferences: { preload: path.join(__dirname, 'preload.cjs'), sandbox: true, nodeIntegration: false, contextIsolation: true, devTools: false, backgroundThrottling: false },
  })
  host = win.webContents
  win.once('closed', () => sender?.stop())
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  win.webContents.on('will-navigate', (e) => e.preventDefault())
  await win.loadURL('livegame://app/')
})

app.once('will-quit', () => sender?.stop())
let closing = false
app.on('before-quit', (e) => {
  if (!session || closing) return
  closing = true
  e.preventDefault()
  Promise.race([call('DELETE', '/v1/session').catch(() => {}), new Promise((r) => setTimeout(r, 3000))]).finally(() => app.quit())
})
app.on('window-all-closed', () => app.quit())
