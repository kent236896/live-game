import test from 'node:test'
import assert from 'node:assert/strict'
import { publish, senderName } from '../client-prod/electron/spout.cjs'

test('发送端名称仅使用官方 AppID', () => {
  assert.equal(senderName('ttA109'), 'mate_spout_ttA109')
  assert.throws(() => senderName('arena'))
  assert.throws(() => senderName('ttA109_1234'))
})
test('共享纹理仅在调用期间借用，拒绝错误尺寸和浮点输入', () => {
  const h = Buffer.alloc(8, 1)
  let released = 0, sent = 0
  const info = { widgetType: 'frame', pixelFormat: 'bgra', codedSize: { width: 1080, height: 1920 }, handle: { ntHandle: h } }
  const frame = { textureInfo: info, release() { released++ } }
  const native = { send(handle, name) {
    assert.equal(handle, h)
    assert.equal(name, 'mate_spout_tt1')
    assert.equal(released, 0)
    sent++
    return true
  } }
  assert.equal(publish(frame, native, senderName('tt1')), true)
  assert.equal(released, 1)
  for (const change of [{ codedSize: { width: 720, height: 1280 } }, { pixelFormat: 'rgbaf16' }, { widgetType: 'popup' }, { handle: {} }]) {
    assert.equal(publish({ ...frame, textureInfo: { ...info, ...change } }, native, 'invalid'), false)
  }
  assert.equal(sent, 1)
  assert.throws(() => publish(frame, { send() { throw Error('device lost') } }, 'test'))
  assert.equal(released, 6)
})
