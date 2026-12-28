import test from 'node:test'
import assert from 'node:assert/strict'
import { createSession } from '../client-prod/src/session.js'

test('生产客户端同步状态并批量回执', async () => {
  const calls = []
  const states = []
  let polls = 0
  const api = async (name, arg) => {
    calls.push([name, arg])
    if (name === 'connect') return { status: 200, body: { generation: 3 } }
    if (name === 'state') return { status: 200, body: { room: { version: 5, state: {} }, now: 1 } }
    if (name === 'receipts') return { status: 200, body: { accepted: arg.receipts.length } }
    if (name === 'events') {
      polls++
      if (polls === 1) return { status: 200, body: { events: [{ type: 'event', business_id: 'b1', game_version: 5 }], replay_after: 9 } }
      return { status: 409, body: {} }
    }
  }
  let status
  const s = createSession({ api, onState: (p) => states.push(p.room.version), onStatus: (v) => (status = v), wait: async () => {} })
  await s.done
  assert.deepEqual(states, [5])
  assert.equal(status, 'replaced')
  const events = calls.filter(([n]) => n === 'events').map(([, a]) => a)
  assert.deepEqual(events, [{ generation: 3, replay: true, after: 0 }, { generation: 3, replay: true, after: 9 }])
  const receipts = calls.find(([n]) => n === 'receipts')[1]
  assert.deepEqual(receipts.receipts.map((r) => r.stage), ['received', 'processed'])
})

test('主播指令在结果未知时复用幂等键', async () => {
  const ids = []
  const api = async (name, arg) => {
    if (name === 'connect') return { status: 401 }
    ids.push(arg.id)
    return ids.length === 1 ? { status: 503 } : { status: 200, body: { room: { version: 1 } } }
  }
  const s = createSession({ api, onState: () => {}, onStatus: () => {}, wait: async () => {} })
  await s.command('start', { rounds: 6, boost: 10 })
  assert.equal(ids.length, 2)
  assert.equal(ids[0], ids[1])
})
