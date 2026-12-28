// 逐镜头截图与帧耗时采集。用法：npm run capture:slice -- [--out 目录] [--seconds 8]
import { createServer } from 'vite'
import { spawn } from 'node:child_process'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const arg = (k, d) => {
  const i = process.argv.indexOf('--' + k)
  return i > 0 ? process.argv[i + 1] : d
}
const out = path.resolve(arg('out', path.join(root, 'captures', 'slice')))
const seconds = Number(arg('seconds', 8))
const server = await createServer({
  root: path.join(root, 'web'),
  configFile: path.join(root, 'web', 'vite.config.mjs'),
  server: { host: '127.0.0.1', port: 5190, strictPort: false },
  logLevel: 'error',
})
await server.listen()
const port = server.httpServer.address().port
const electron = createRequire(import.meta.url)('electron')
const env = { ...process.env }
delete env.ELECTRON_RUN_AS_NODE
env.CAPTURE_URL = `http://127.0.0.1:${port}/capture.html`
env.CAPTURE_OUT = out
env.CAPTURE_SECONDS = String(seconds)
const child = spawn(electron, [path.join(root, 'scripts', 'capture-slice.cjs')], { stdio: 'inherit', env })
const code = await new Promise((r) => child.on('exit', r))
await server.close()
process.exit(code ?? 1)
