// 已授权的 GLB 模型登记处。留空时使用原创程序化替代角色。
// 示例：fire: { url: '/models/fire.glb', license: '授权说明' }
export const MODELS = { fire: null, wood: null }

export function assetNote(models = MODELS) {
  const missing = [['fire', '红火'], ['wood', '蓝木']].filter(([k]) => !models[k]?.url || !models[k]?.license).map(([, n]) => n)
  return missing.length ? `替代资产：${missing.join('、')}未提供已授权 GLB，使用原创程序化角色` : '角色使用已授权 GLB'
}
