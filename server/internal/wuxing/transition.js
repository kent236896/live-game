// 存储时只保留数据，恢复时重新挂接 Game 的方法、集合与时钟。
function transition(old, c, dt) {
  const g = new Game(),
    fail = (error) => ({ error })
  if (old) {
    Object.assign(g, old)
    g.follows = new Set(old.follows)
    g.badges = new Set(old.badges)
    g.tick(Math.max(dt, 0) / 1000)
  }
  g.enableBots = false
  if (c.kind === 'start') {
    if (!['ready', 'over'].includes(g.phase)) return fail('当前对局未结束')
    if (![6, 8].includes(c.rounds) || ![10, 15, 20].includes(c.boost))
      return fail('只支持 6 或 8 回合和 10/15/20 三档增强')
    g.rounds = c.rounds
    g.boost = c.boost / 100
    g.start()
    g.match = c.id
  } else if (c.kind !== 'tick') {
    if (!old || g.match !== c.match || g.round !== c.round)
      return fail('对局已切换，请刷新')
    if (c.kind === 'next') {
      if (g.phase !== 'rest') return fail('请等攻防结束')
      g.next()
    } else {
      if (g.phase !== 'pick' || g.t >= g.end) return fail('当前未开放出招')
      if (c.kind === 'lock') {
        g.lock()
      } else if (c.kind === 'extend') {
        if (!g.extra) return fail('本局加时次数已用完')
        g.extend()
      } else {
        if (!c.uid || !c.name) return fail('需要观众标识和昵称')
        const p = g.players.find((x) => x.uid === c.uid)
        if (c.kind === 'comment' && ['红', '蓝'].includes(c.text)) {
          if (!g.join(c.name, Number(c.text === '蓝'), false, c.uid))
            return fail('本局已满')
        } else {
          if (!p) return fail('请先发送红或蓝入伍')
          switch (c.kind) {
            case 'comment': {
              const i = ELEMENTS.indexOf(c.text)
              if (c.text.length !== 1 || i < 0 || i >> 2 !== p.n)
                return fail('请选择本队招式')
              g.vote(p, i)
              break
            }
            case 'like':
              if (c.count < 1 || c.count > 400)
                return fail('点赞数量须为 1 至 400')
              g.like(p, c.count)
              break
            case 'gift': {
              const i = GIFT.indexOf(c.text)
              if (i < 0) return fail('未知礼物')
              g.give(p, i)
              break
            }
            // 仅供服务端平台事件入账，按数量逐个生效。
            case 'gift_batch': {
              const i = GIFT.indexOf(c.text)
              if (i < 0) return fail('未知礼物')
              if (!Number.isInteger(c.count) || c.count < 1 || c.count > 1000)
                return fail('礼物数量超出范围')
              for (let k = 0; k < c.count; k++) g.give(p, i)
              break
            }
            case 'like_batch':
              if (!Number.isInteger(c.count) || c.count < 1 || c.count > 100000)
                return fail('点赞数量超出范围')
              g.like(p, c.count)
              break
            case 'follow':
            case 'fan':
              g.promote(p, c.kind)
              break
            default:
              return fail('未知操作')
          }
        }
      }
    }
  }
  // 动画队列保留最近的演出，分数及礼物事件独立保存。
  g.events = g.events.slice(-48)
  let end =
    g.phase === 'pick'
      ? Math.max(g.end, ...g.ult.map((u) => u.t + 3))
      : g.phase === 'fight'
        ? g.since + 8
        : 0
  return {
    state: {
      ...g,
      follows: Array.from(g.follows),
      badges: Array.from(g.badges),
    },
    wait: end ? Math.max(1, Math.ceil((end - g.t) * 1000)) : 0,
  }
}
JSON.stringify(transition(JSON.parse(stateJSON), JSON.parse(cmdJSON), elapsed))
