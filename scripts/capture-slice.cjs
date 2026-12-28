const { app, BrowserWindow } = require('electron')
const fs = require('node:fs')
const path = require('node:path')

const { CAPTURE_URL: url, CAPTURE_OUT: out, CAPTURE_SECONDS: seconds } = process.env
app.commandLine.appendSwitch('autoplay-policy', 'no-user-gesture-required')
app.whenReady().then(async () => {
  try {
    fs.mkdirSync(out, { recursive: true })
    const win = new BrowserWindow({
      width: 450,
      height: 800,
      show: true,
      webPreferences: { backgroundThrottling: false, sandbox: true, contextIsolation: true },
    })
    const errors = []
    win.webContents.on('console-message', (e) => {
      if (e.level === 'error') errors.push(e.message)
    })
    await win.loadURL(url)
    const run = (js) => win.webContents.executeJavaScript(js)
    for (let i = 0; i < 200; i++) {
      if (await run('document.body.dataset.ready === "1"')) break
      await new Promise((r) => setTimeout(r, 100))
    }
    const shots = await run('window.capture.shots')
    for (const [i, s] of shots.entries()) {
      for (const kind of ['three', 'canvas']) {
        const data = await run(`window.capture.shot(${i}, '${kind}')`)
        const file = `${String(i + 1).padStart(2, '0')}-${s.name}-${kind}.png`
        fs.writeFileSync(path.join(out, file), Buffer.from(data.split(',')[1], 'base64'))
      }
    }
    const frames = await run(`window.capture.measure(${Number(seconds) || 8})`)
    const leak = await run('window.capture.leak(5)')
    const note = await run('window.capture.note()')
    const closed = await run('window.capture.close()')
    const report = { capturedAt: new Date().toISOString(), size: [720, 1280], note, shots, frames, leak, closed, errors, gpu: app.getGPUFeatureStatus() }
    fs.writeFileSync(path.join(out, 'report.json'), JSON.stringify(report, null, 2))
    console.log(JSON.stringify({ out, shots: shots.length, note, frames, leak, closed, errors }, null, 2))
    const leaked = Object.values(closed).some(Boolean) || JSON.stringify(leak.before) !== JSON.stringify(leak.after)
    app.exit(leaked || errors.length ? 1 : 0)
  } catch (e) {
    console.error(e)
    app.exit(1)
  }
})
