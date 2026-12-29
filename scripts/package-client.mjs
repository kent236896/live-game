// 生成独立的 Windows 生产客户端。用法：npm run package:client -- --server https://games.kaiwu.host --app arena
import { build } from 'vite'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const arg = (k) => {
  const i = process.argv.indexOf('--' + k)
  return i > 0 ? process.argv[i + 1] : ''
}
const server = process.argv.includes('--server') ? arg('server') : 'https://games.kaiwu.host'
const app = arg('app') || 'arena'
let url
try {
  url = new URL(server)
} catch {
  throw new Error('需要 --server https://域名')
}
if (url.protocol !== 'https:' || url.username || url.password || url.pathname !== '/' || url.search) {
  throw new Error('--server 必须是不含路径和凭据的 https 地址')
}
if (!/^[a-z0-9_-]{1,48}$/.test(app)) throw new Error('--app 无效')

const native = arg('spout-addon')
const spout = process.argv.includes('--spout-addon')
if (spout && (!native.endsWith('.node') || !fs.statSync(native).isFile())) throw new Error('需要 Windows x64 sender.node')
const client = path.join(root, 'client-prod')
await build({ configFile: path.join(client, 'vite.config.mjs'), logLevel: 'warn' })

const out = path.join(root, 'release', 'livegame-win-x64')
fs.rmSync(out, { recursive: true, force: true })
fs.mkdirSync(path.dirname(out), { recursive: true })
fs.cpSync(path.join(root, 'node_modules', 'electron', 'dist'), out, { recursive: true })
fs.rmSync(path.join(out, 'resources', 'default_app.asar'), { force: true })
fs.renameSync(path.join(out, 'electron.exe'), path.join(out, 'livegame.exe'))

const appDir = path.join(out, 'resources', 'app')
fs.mkdirSync(appDir, { recursive: true })
for (const f of ['main.cjs', 'preload.cjs']) fs.copyFileSync(path.join(client, 'electron', f), path.join(appDir, f))
if (spout) {
  fs.copyFileSync(path.join(client, 'electron', 'spout.cjs'), path.join(appDir, 'spout.cjs'))
  fs.copyFileSync(path.join(client, 'electron', 'output.cjs'), path.join(appDir, 'output.cjs'))
  fs.copyFileSync(native, path.join(appDir, 'sender.node'))
}
fs.writeFileSync(path.join(appDir, 'config.json'), JSON.stringify({ server: url.origin, app, spout }, null, 2))
fs.writeFileSync(path.join(appDir, 'package.json'), JSON.stringify({ name: 'livegame', productName: '五行擂台', version: '0.1.0', main: 'main.cjs' }, null, 2))
fs.cpSync(path.join(client, 'dist'), path.join(appDir, 'web'), { recursive: true })
const arena = path.join(appDir, 'web', 'arena')
fs.mkdirSync(arena)
for (const f of ['rules.js', 'replay.js', 'arena.js', 'icons.png', 'brush.png', 'sky.png', 'sfx.mp3', 'theme.mp3']) {
  fs.copyFileSync(path.join(root, 'web', 'public', 'arena', f), path.join(arena, f))
}

// 打包内容检查
const banned = /(^|[\\/])(\.env[^\\/]*|[^\\/]*\.(go|sql|pem|key|map)|[^\\/]*test[^\\/]*|admin[^\\/]*)$/i
const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]))
for (const f of walk(appDir)) {
  const rel = path.relative(appDir, f)
  if (banned.test(rel)) throw new Error('打包内容不允许：' + rel)
  if (/\.(js|cjs|html|json)$/.test(f)) {
    const s = fs.readFileSync(f, 'utf8')
    for (const bad of ['/api/rooms', '127.0.0.1:8787', 'MYSQL_PASSWORD', 'DOUYIN_APP_SECRET', '模拟观众']) {
      if (s.includes(bad)) throw new Error(`${rel} 包含 ${bad}`)
    }
  }
}
console.log('已生成 ' + out)
