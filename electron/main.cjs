const { app, BrowserWindow, Menu } = require('electron')
app
  .whenReady()
  .then(async () => {
    Menu.setApplicationMenu(null)
    const win = new BrowserWindow({
      title: '五行擂台',
      width: 1180,
      height: 920,
      minWidth: 780,
      minHeight: 660,
      backgroundColor: '#0b101a',
      webPreferences: {
        sandbox: true,
        nodeIntegration: false,
        contextIsolation: true,
      },
    })
    win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
    win.webContents.on('will-navigate', (e, url) => {
      if (new URL(url).origin !== 'http://127.0.0.1:5173') e.preventDefault()
    })
    await win.loadURL('http://127.0.0.1:5173/')
  })
  .catch(() => {
    console.error('请先启动 npm run dev')
    app.quit()
  })
app.on('window-all-closed', () => app.quit())
