// 逐事件投递的客户端回执。与普通快照通道分开，本地 demo 不启用。
// seen 应在同一会话的重连之间保留，避免重复播放。
export function createFulfillmentClient({ send, render, now = Date.now, seen = new Map() }) {
  let queue = Promise.resolve()

  const receipt = (id, stage, clientTime) =>
    send({ type: 'receipt', business_id: id, stage, client_time: clientTime })

  function handle(frame) {
    if (frame?.type !== 'event' || !frame.business_id) return queue
    const id = frame.business_id
    let item = seen.get(id)
    if (!item) {
      item = { receivedAt: now(), processedAt: 0, running: false }
      seen.set(id, item)
    }
    receipt(id, 'received', item.receivedAt)
    if (item.processedAt) {
      receipt(id, 'processed', item.processedAt)
      return queue
    }
    if (item.running) return queue
    item.running = true
    queue = queue.then(async () => {
      try {
        await render(frame)
        item.processedAt = now()
        receipt(id, 'processed', item.processedAt)
      } catch {
        // 渲染失败不发处理回执，等待服务端补发。
      } finally {
        item.running = false
      }
    })
    return queue
  }

  return { handle, seen }
}
