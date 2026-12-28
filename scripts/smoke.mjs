import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import WebSocket from 'ws'
import { once } from 'node:events'
import { setTimeout as sleep } from 'node:timers/promises'
const url = 'http://127.0.0.1:8787/api/rooms/'
const room = 'test-' + crypto.randomUUID()
const target = (app) => url + app + '/' + room
function cmd(kind, values = {}) {
  return { id: crypto.randomUUID(), kind, rounds: 6, boost: 10, ...values }
}
async function post(app, event, status = 200) {
  const response = await fetch(target(app) + '/events', {
    method: 'POST',
    body: JSON.stringify(event),
    headers: { 'content-type': 'application/json' },
  })
  const d = await response.json()
  assert.equal(response.status, status, JSON.stringify(d.error))
  return d
}
test('前后端共享同版本擂台规则', () => {
  assert.deepEqual(
    readFileSync('server/internal/wuxing/rules.js'),
    readFileSync('web/public/arena/rules.js'),
  )
})
test(
  '两个玩法同名房间、并发幂等、跨回合拒绝和 WS 同步',
  { timeout: 24000 },
  async (t) => {
    const info = await (await fetch('http://127.0.0.1:8787/api/info')).json()
    assert(
      info.simulator &&
        (info.mode === 'memory' || process.env.LG_ALLOW_TEST_WRITES === '1'),
      '请启动内存模式，或仅在隔离测试库显式设置 LG_ALLOW_TEST_WRITES=1',
    )
    const ws = new WebSocket(target('arena').replace('http:', 'ws:') + '/ws')
    t.after(() => ws.terminate())
    const versions = []
    ws.on('message', (buf) => versions.push(JSON.parse(buf).room.version))
    await once(ws, 'open')
    const start = cmd('start'),
      ctx = { match: start.id, round: 1, uid: 'red', name: '逐风' }
    await post('arena', start)
    await post('arena', cmd('comment', { ...ctx, text: '红' }))
    await post('arena', cmd('comment', { ...ctx, text: '火' }))
    await post('arena', cmd('comment', { ...ctx, text: '水' }), 409)
    const event = cmd('gift', { ...ctx, text: '能量电池' })
    const results = await Promise.all(
      Array.from({ length: 5 }, () => post('arena', event)),
    )
    assert.equal(results.filter((x) => x.duplicate).length, 4)
    await post('arena', { ...event, text: '神秘空投' }, 409)
    const updated = await post('arena', cmd('like', { ...ctx, count: 100 }))
    assert.equal(updated.room.state.energy[0], 200)
    const vote = cmd('start')
    await post('vote', vote)
    for (const text of ['A', 'B'])
      await post('vote', cmd('comment', { ...ctx, match: vote.id, text }))
    const final = await post('vote', cmd('lock', { ...ctx, match: vote.id }))
    assert.equal(final.room.state.a, 0)
    assert.equal(final.room.state.b, 1)
    const battle = await post('arena', cmd('lock', ctx))
    assert.equal(battle.room.state.phase, 'fight')
    await sleep(8600)
    const rest = await (await fetch(target('arena') + '/state')).json()
    assert.equal(rest.room.state.phase, 'rest')
    assert.equal(rest.room.state.hp[1], 500)
    assert(versions.includes(rest.room.version))
    const next = await post('arena', cmd('next', ctx))
    assert.equal(next.room.state.round, 2)
    await post('arena', cmd('gift', { ...ctx, text: '甜甜圈' }), 409)
  },
)
