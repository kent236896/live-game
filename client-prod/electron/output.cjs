const { contextBridge, ipcRenderer } = require('electron')
contextBridge.exposeInMainWorld('outputOnly', {
  listen: cb => ipcRenderer.on('output', (_, data) => cb(data)),
})
