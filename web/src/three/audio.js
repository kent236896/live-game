import { live } from './resources.js'
import { FIRE } from './timeline.js'

// 三维切片独立音效，全部由 WebAudio 合成，不使用定时器。
export class SliceAudio {
  constructor() {
    this.ctx = null
    this.on = false
    this.voices = new Set()
  }
  async enable(on) {
    this.on = on
    if (!on) {
      this.stopAll()
      return
    }
    if (!this.ctx) {
      this.ctx = new AudioContext()
      live.audio++
      this.out = this.ctx.createGain()
      this.out.gain.value = 0.5
      this.out.connect(this.ctx.destination)
      const len = this.ctx.sampleRate
      this.noise = this.ctx.createBuffer(1, len, len)
      const data = this.noise.getChannelData(0)
      let seed = 7
      for (let i = 0; i < len; i++) {
        seed = (seed * 16807) % 2147483647
        data[i] = (seed / 2147483647) * 2 - 1
      }
    }
    await this.ctx.resume()
  }
  voice(src, node, peak, dur) {
    const t = this.ctx.currentTime
    const gain = this.ctx.createGain()
    gain.gain.setValueAtTime(0.0001, t)
    gain.gain.exponentialRampToValueAtTime(peak, t + 0.008)
    gain.gain.exponentialRampToValueAtTime(0.0001, t + dur)
    src.connect(node).connect(gain).connect(this.out)
    this.voices.add(src)
    src.onended = () => {
      this.voices.delete(src)
      src.disconnect()
      node.disconnect()
      gain.disconnect()
    }
    src.start(t)
    src.stop(t + dur + 0.02)
  }
  tone(type, from, to, peak, dur) {
    const o = this.ctx.createOscillator()
    const t = this.ctx.currentTime
    o.type = type
    o.frequency.setValueAtTime(from, t)
    o.frequency.exponentialRampToValueAtTime(to, t + dur)
    this.voice(o, this.ctx.createGain(), peak, dur)
  }
  hiss(type, freq, peak, dur) {
    const s = this.ctx.createBufferSource()
    s.buffer = this.noise
    const f = this.ctx.createBiquadFilter()
    f.type = type
    f.frequency.value = freq
    this.voice(s, f, peak, dur)
  }
  hit(e, j) {
    if (!this.on || !this.ctx) return
    const last = j === 6
    if (e === FIRE) {
      this.hiss('lowpass', 900 + j * 120, last ? 0.9 : 0.5, last ? 0.9 : 0.22)
      this.tone('sine', 140 + j * 8, 45, last ? 0.9 : 0.55, last ? 0.7 : 0.18)
    } else {
      this.tone('triangle', 320 + j * 30, 160, last ? 0.7 : 0.45, last ? 0.5 : 0.12)
      this.hiss('bandpass', 2400, last ? 0.6 : 0.3, last ? 0.6 : 0.15)
      if (last) this.tone('sine', 110, 40, 0.8, 0.6)
    }
  }
  stopAll() {
    for (const v of this.voices) {
      try {
        v.stop()
      } catch {}
    }
    this.voices.clear()
  }
  dispose() {
    this.on = false
    this.stopAll()
    if (this.ctx) {
      this.ctx.close().catch(() => {})
      this.ctx = null
      this.noise = null
      live.audio--
    }
  }
}
