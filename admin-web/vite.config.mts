import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const proxy = { '/admin/api': { target: 'http://127.0.0.1:8788' } }
export default defineConfig({
  plugins: [vue()],
  server: { proxy },
  preview: { proxy },
})
