import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'
const at = (f) => fileURLToPath(new URL(f, import.meta.url))
export default defineConfig({
  root: at('.'),
  plugins: [vue()],
  publicDir: false,
  resolve: { alias: { '@web': at('../web/src') } },
  build: { outDir: at('dist'), emptyOutDir: true },
})
