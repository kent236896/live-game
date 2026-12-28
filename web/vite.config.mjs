import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'
const proxy = { '/api': { target: 'http://127.0.0.1:8787', ws: true } }
const page = (f) => fileURLToPath(new URL(f, import.meta.url))
export default defineConfig({
  plugins: [vue()],
  build: { rollupOptions: { input: { main: page('./index.html'), capture: page('./capture.html') } } },
  server: { proxy },
  preview: { proxy },
})
