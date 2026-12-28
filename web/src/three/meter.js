// 只记录实际测得的帧间隔与绘制耗时。
export class FrameMeter {
  constructor(limit = 3600) {
    this.limit = limit
    this.reset()
  }
  reset() {
    this.interval = []
    this.cost = []
    this.last = null
  }
  push(now, cost) {
    if (this.last !== null && this.interval.length < this.limit) {
      this.interval.push(now - this.last)
      this.cost.push(cost)
    }
    this.last = now
  }
  report() {
    const stat = (xs) => {
      if (!xs.length) return null
      const s = xs.slice().sort((a, b) => a - b)
      const at = (p) => s[Math.min(s.length - 1, Math.floor(p * s.length))]
      const r = (x) => Math.round(x * 100) / 100
      return { avg: r(s.reduce((a, b) => a + b, 0) / s.length), p50: r(at(0.5)), p95: r(at(0.95)), p99: r(at(0.99)), max: r(s.at(-1)) }
    }
    const interval = stat(this.interval)
    return {
      frames: this.interval.length,
      intervalMs: interval,
      drawMs: stat(this.cost),
      measuredFps: interval && interval.avg > 0 ? Math.round((1000 / interval.avg) * 10) / 10 : null,
    }
  }
}
