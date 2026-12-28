const { app, BrowserWindow, Menu, ipcMain, protocol, net } = require('electron')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const config = require('./config.json')

protocol.registerSchemesAsPrivileged([{ scheme: 'livegame', privileges: { standard: true, secure: true, supportFetchAPI: true, stream: true } }])

const root = path.join(__dirname, 'web')
const launch = process.argv.find((a) => a.startsWith('-token='))?.slice(7) || ''
let session = ''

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
  state: (a) => call('GET', '/v1/state?since=' + Number(a.since)),
  command: (a) => call('POST', '/v1/command', a),
  connect: () => call('POST', '/v1/events/connect'),
  events: (a) => call('GET', `/v1/events?generation=${Number(a.generation)}${a.replay ? '&replay=1&after=' + Number(a.after || 0) : ''}`),
  receipts: (a) => call('POST', '/v1/events/receipts', a),
}

ipcMain.handle('open', async () => {
  if (!launch) return { status: 0 }
  try {
    const r = await call('POST', '/v1/session', { app: config.app, token: launch })
    if (r.status !== 200) return { status: r.status }
    session = r.body.token
    return { status: 200, game: r.body.game }
  } catch {
    return { status: 503 }
  }
})
ipcMain.handle('api', async (_e, name, arg) => {
  if (!session || !Object.hasOwn(routes, name)) return { status: 400 }
  try {
    return await routes[name](arg || {})
  } catch {
    return { status: 503 }
  }
})

app.whenReady().then(async () => {
  Menu.setApplicationMenu(null)
  protocol.handle('livegame', (req) => {
    const rel = decodeURIComponent(new URL(req.url).pathname)
    const file = path.normalize(path.join(root, rel === '/' ? 'index.html' : rel))
    if (!file.startsWith(root + path.sep)) return new Response('', { status: 403 })
    return net.fetch(pathToFileURL(file).toString())
  })
  const win = new BrowserWindow({
    title: '五行擂台',
    width: 1180,
    height: 920,
    minWidth: 780,
    minHeight: 660,
    backgroundColor: '#0b101a',
    webPreferences: { preload: path.join(__dirname, 'preload.cjs'), sandbox: true, nodeIntegration: false, contextIsolation: true, devTools: false },
  })
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  win.webContents.on('will-navigate', (e) => e.preventDefault())
  await win.loadURL('livegame://app/')
})

let closing = false
app.on('before-quit', (e) => {
  if (!session || closing) return
  closing = true
  e.preventDefault()
  Promise.race([call('DELETE', '/v1/session').catch(() => {}), new Promise((r) => setTimeout(r, 3000))]).finally(() => app.quit())
})
app.on('window-all-closed', () => app.quit())
