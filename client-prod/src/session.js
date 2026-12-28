import { createFulfillmentClient } from '../../web/src/fulfillment.js'

// 生产客户端会话。所有请求经主进程转发，凭据不进入页面。
export function createSession({ api, onState, onStatus, wait = (ms) => new Promise((r) => setTimeout(r, ms)) }) {
  let alive = true
  let version = -1
  let generation = 0
  let pending = []
  let syncing = null

  const apply = (packet) => {
    if (!packet || packet.room.version <= version) return
    version = packet.room.version
    onState(packet)
  }
  const sync = () =>
    (syncing ??= api('state', { since: version })
      .then((r) => {
        if (r.status === 200) apply(r.body)
        return r.status
      })
      .finally(() => (syncing = null)))

  const client = createFulfillmentClient({
    send: ({ business_id, stage, client_time }) => pending.push({ business_id, stage, client_time }),
    render: async (frame) => {
      if (!frame.game_version || version >= frame.game_version) return
      await sync()
      if (version < frame.game_version) await sync()
      if (version < frame.game_version) throw new Error('state behind')
    },
  })

  async function flush() {
    while (pending.length) {
      const batch = pending.slice(0, 200)
      const r = await api('receipts', { generation, receipts: batch })
      if (r.status === 401 || r.status === 409) return r.status
      if (r.status !== 200) throw new Error('receipts')
      pending = pending.slice(batch.length)
    }
    return 200
  }

  const fatal = (status) => {
    if (status === 401) onStatus('expired')
    else if (status === 409) onStatus('replaced')
    else return false
    alive = false
    return true
  }

  async function loop() {
    let replay = 0
    while (alive) {
      try {
        if (!generation) {
          const c = await api('connect')
          if (fatal(c.status)) return
          if (c.status !== 200) throw new Error('connect')
          generation = c.body.generation
        }
        const e = await api('events', replay === null ? { generation } : { generation, replay: true, after: replay })
        if (fatal(e.status)) return
        if (e.status !== 200) throw new Error('events')
        replay = e.body.replay_after ?? null
        const s = await sync()
        if (fatal(s)) return
        if (s !== 200 && s !== 204) throw new Error('state')
        await Promise.all(e.body.events.map((f) => client.handle(f)))
        if (fatal(await flush())) return
        if (client.seen.size > 5000) {
          for (const [id, item] of client.seen) {
            if (client.seen.size <= 2500) break
            if (item.processedAt) client.seen.delete(id)
          }
        }
        onStatus('online')
        await wait(e.body.events.length >= 50 ? 100 : 300)
      } catch {
        onStatus('offline')
        await wait(1500)
      }
    }
  }
  const done = loop()
  return {
    done,
    async command(kind, extra = {}) {
      const body = { id: crypto.randomUUID(), kind, ...extra }
      let r = await api('command', body)
      // 结果未知时用同一幂等键重试。
      if (r.status === 503) r = await api('command', body)
      if (r.status !== 200) throw new Error(r.body?.error || '操作失败')
      apply(r.body)
    },
    stop() {
      alive = false
    },
  }
}
