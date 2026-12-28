// 三维切片的时间轴。只读取对局状态，不修改结算。
export const FIRE = 0
export const WOOD = 7
export const FIGHT_SECONDS = 8
export const ATTACK_START = [0.6, 3.64]
export const ATTACK_LENGTH = 2.98

const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x))

export function supports(g) {
  if (g.rec) {
    const [red, blue] = g.rec
    return !!red && !!blue && red.lead === FIRE && blue.lead === WOOD
  }
  if (g.phase === 'pick' && g.counts) {
    for (let n = 0; n < 2; n++) {
      const v = g.counts.slice(n * 4, n * 4 + 4)
      const top = Math.max(...v)
      if (top > 0 && v.indexOf(top) + n * 4 !== (n ? WOOD : FIRE)) return false
    }
  }
  return true
}

export function attackAt(g, impacts) {
  if (g.phase !== 'fight' || !g.rec) return null
  const w = g.t - g.since
  const n = w < ATTACK_START[1] ? 0 : 1
  const rec = g.rec[n]
  const a = w - ATTACK_START[n]
  if (!rec?.damage || a < 0 || a >= ATTACK_LENGTH) return null
  const hits = impacts[rec.lead]
  if (!hits) return null
  let j = -1
  while (j + 1 < hits.length && hits[j + 1] <= a) j++
  return { n, e: rec.lead, a, j, k: j < 0 ? 0 : a - hits[j], hits }
}

export function stopLength(j) {
  return j === 6 ? 0.12 : 0.05
}

// 命中停顿只冻结角色姿态，随后在下一次命中前追回，命中时刻本身不变。
export function poseTime(atk) {
  if (!atk) return 0
  const { a, j, k, hits } = atk
  if (j < 0) return a
  const hold = stopLength(j)
  const next = j + 1 < hits.length ? hits[j + 1] : ATTACK_LENGTH
  const span = next - hits[j]
  const frozen = Math.min(hold, span * 0.4)
  if (k <= frozen) return hits[j]
  const recover = Math.min(span - frozen, frozen * 2)
  if (k >= frozen + recover) return a
  return hits[j] + ((k - frozen) / recover) * (frozen + recover)
}

export function shake(atk, t) {
  if (!atk || atk.j < 0) return [0, 0]
  const amp = (atk.j === 6 ? 0.16 : 0.06) * (1 - clamp(atk.k / 0.25)) ** 2
  return [amp * Math.sin(t * 97), amp * Math.cos(t * 131)]
}

// 返回 (from, to] 区间内跨过的命中点。
export function crossedHits(g, impacts, from, to) {
  if (g.phase !== 'fight' || !g.rec || to <= from) return []
  const out = []
  for (let n = 0; n < 2; n++) {
    const rec = g.rec[n]
    const hits = impacts[rec?.lead]
    if (!rec?.damage || !hits) continue
    hits.forEach((h, j) => {
      const at = g.since + ATTACK_START[n] + h
      if (at > from && at <= to) out.push({ n, e: rec.lead, j, at })
    })
  }
  return out
}
