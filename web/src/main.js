import { createApp } from 'vue'
import { ElMessage } from 'element-plus'
import 'element-plus/es/components/message/style/css'
import App from './App.vue'
import './style.css'
createApp(App)
  .provide('warn', (text) => ElMessage({ type: 'warning', message: text }))
  .mount('#app')
