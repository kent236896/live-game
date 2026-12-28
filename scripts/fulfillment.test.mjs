import assert from 'node:assert/strict'
import test from 'node:test'
import { createFulfillmentClient } from '../web/src/fulfillment.js'

const frame = { type: 'event', business_id: 'b1' }

test('接收后立即回执，渲染完成后才发处理回执', async () => {
  const sent = []
  let t = 100
  let finish
  const c = createFulfillmentClient({
    send: (m) => sent.push(m),
    render: () => new Promise((r) => (finish = r)),
    now: () => t,
  })
  const done = c.handle(frame)
  await Promise.resolve()
  assert.deepEqual(sent.map((m) => [m.stage, m.client_time]), [['received', 100]])
  t = 250
  finish()
  await done
  assert.deepEqual(sent.map((m) => [m.stage, m.client_time]), [['received', 100], ['processed', 250]])
})

test('重连补发不重复播放，并沿用原时间', async () => {
  const seen = new Map()
  let plays = 0
  let t = 10
  const sent = []
  const opts = { send: (m) => sent.push(m), render: async () => plays++, now: () => t++, seen }
  await createFulfillmentClient(opts).handle(frame)
  const first = sent.splice(0)
  await createFulfillmentClient(opts).handle(frame)
  assert.equal(plays, 1)
  assert.deepEqual(sent, first)
})

test('渲染失败不发处理回执', async () => {
  const sent = []
  const c = createFulfillmentClient({
    send: (m) => sent.push(m),
    render: async () => {
      throw new Error('x')
    },
  })
  await c.handle(frame)
  assert.deepEqual(sent.map((m) => m.stage), ['received'])
})
