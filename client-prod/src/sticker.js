// 720 × 1280 logical coordinates. Keep all five gift icons unobstructed.
export function sticker(ctx, now, notice) {
  const active = Boolean(notice?.notice)
  const text = active ? notice.notice : '关注主播 · 点亮星火'
  const glow = active ? 0.5 + 0.5 * Math.sin(now / 140) : 0.15
  ctx.save()
  ctx.translate(360, 1124)
  ctx.fillStyle = '#0c1222'
  ctx.fillRect(-160, -19, 320, 38)
  ctx.beginPath()
  ctx.roundRect(-148, -18, 296, 36, 18)
  ctx.fillStyle = active ? '#722840' : '#352339'
  ctx.fill()
  ctx.strokeStyle = '#ffc688'
  ctx.stroke()
  ctx.translate(-119, 0)
  ctx.save()
  ctx.rotate(now / 1100)
  ctx.fillStyle = '#ffe3a1'
  ctx.shadowColor = '#ff8757'
  ctx.shadowBlur = 6 + 16 * glow
  ctx.beginPath()
  for (let i = 0; i < 8; i++) {
    const a = Math.PI * i / 4, r = i % 2 ? 4 : 11 + glow * 3
    ctx.lineTo(Math.cos(a) * r, Math.sin(a) * r)
  }
  ctx.closePath()
  ctx.fill()
  ctx.restore()
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.font = 'bold 20px "Microsoft Yahei", sans-serif'
  ctx.fillStyle = '#ffe7bc'
  ctx.fillText(text, 130, 1, 237)
  ctx.restore()
}
