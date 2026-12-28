import { createApp } from 'vue'
import App from './App.vue'
import '@web/style.css'
import { output } from './spout.js'
if (window.outputOnly) void output()
else createApp(App).mount('#app')
