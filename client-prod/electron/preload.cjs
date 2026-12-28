const { contextBridge, ipcRenderer } = require('electron')
contextBridge.exposeInMainWorld('livegame', {
  open: () => ipcRenderer.invoke('open'),
  api: (name, arg) => ipcRenderer.invoke('api', name, arg),
})
