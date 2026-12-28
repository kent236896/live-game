import { createServer } from 'vite'
import { spawn, execFileSync } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { once } from 'node:events'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createRequire } from 'node:module'
import net from 'node:net'

const dir = mkdtempSync(join(tmpdir(), 'livegame-'))
const binary = join(
  dir,
  process.platform === 'win32' ? 'livegame.exe' : 'livegame',
)
let go,
  web,
  desktop,
  closing = false
async function close(code = 0) {
  if (closing) return
  closing = true
  await Promise.allSettled(
    [desktop, go]
      .filter((c) => c && c.pid && c.exitCode === null && !c.signalCode)
      .map(async (child) => {
        const exit = once(child, 'exit')
        child.kill()
        await Promise.race([exit, delay(1200)])
      }),
  )
  if (web) await web.close()
  rmSync(dir, { recursive: true, force: true, maxRetries: 3 })
  process.exit(code)
}
process.on('SIGINT', () => close())
process.on('SIGTERM', () => close())
try {
  const probe = net.createServer()
  probe.listen(8787, '127.0.0.1')
  await once(probe, 'listening')
  await new Promise((resolve) => probe.close(resolve))
  console.log('正在编译 Go 服务…')
  execFileSync('go', ['build', '-buildvcs=false', '-o', binary, './cmd/api'], {
    cwd: 'server',
    stdio: 'inherit',
  })
  go = spawn(binary, process.argv.includes('--memory') ? ['-memory'] : ['-auto-migrate'], {
    cwd: 'server',
    stdio: 'inherit',
  })
  go.once('exit', () => {
    if (!closing) {
      console.error('Go 服务已退出，请检查上面的日志。')
      close(1)
    }
  })
  let ok = false
  for (let i = 0; i < 80 && !closing; i++) {
    await delay(200)
    try {
      const r = await fetch('http://127.0.0.1:8787/api/info', {
        signal: AbortSignal.timeout(1500),
      })
      if ((await r.json()).simulator) {
        ok = true
        break
      }
    } catch {}
  }
  if (!closing) {
    if (!ok) throw Error('等待 Go 服务超时')
    web = await createServer({
      root: 'web',
      server: { host: '127.0.0.1', port: 5173, strictPort: true },
    })
    await web.listen()
    web.printUrls()
    if (!process.argv.includes('--browser')) {
      const exe = createRequire(import.meta.url)('electron')
      desktop = spawn(exe, ['.'], { stdio: 'inherit' })
      desktop.once('error', (err) => {
        console.error(err.message)
        close(1)
      })
      desktop.once('exit', (code) => close(code || 0))
    }
  }
} catch (e) {
  console.error(e.message)
  await close(1)
}
