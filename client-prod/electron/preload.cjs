const { contextBridge, ipcRenderer } = require('electron')
contextBridge.exposeInMainWorld('livegame', {
  mode: mode => ipcRenderer.send('mode', mode),
  status: cb => ipcRenderer.on('spout-status', (_, ok) => cb(ok)),
  open: () => ipcRenderer.invoke('open'),
  api: (name, arg) => ipcRenderer.invoke('api', name, arg),
})
