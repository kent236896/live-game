<script setup>
import { ref, computed, onMounted, onUnmounted, shallowRef } from 'vue'
import { sticker } from './sticker.js'
import { stage } from '@web/stage.js'
import { createSession } from './session.js'

const canvas = ref(), layer = ref()
const status = ref('connecting'), error = ref(''), clean = ref(false), busy = ref(false), audio = ref(false)
const game = ref('wuxing'), rounds = ref(6), boost = ref(10), rendererMode = ref('canvas')
const room = shallowRef(null)
const view = computed(() => room.value?.state || { phase: 'ready' })
const poll = computed(() => game.value === 'poll')
const label = computed(
  () =>
    ({
      connecting: '连接中',
      online: '已连接',
      offline: '连接中断，正在重试',
      expired: '会话已失效，请从直播伴侣重新启动',
      replaced: '已在其他位置打开',
      missing: '请从直播伴侣启动玩法',
      failed: '无法连接服务，请稍后重新启动',
    })[status.value],
)
let render, session, follow, notice, timer, stopped = false
const spoutError = ref(false)

async function act(kind) {
  if (busy.value || !session) return
  busy.value = true
  error.value = ''
  try {
    const extra = { match: view.value.match || '', round: view.value.round || 0, rounds: rounds.value, boost: boost.value }
    await session.command(kind, extra)
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
async function toggleSound() {
  try {
    await render.audio(!audio.value)
    audio.value = !audio.value
  } catch {
    error.value = '声音载入失败'
  }
}
async function switchRenderer() {
  rendererMode.value = await render.renderer(rendererMode.value)
  window.livegame.mode(rendererMode.value)
}
const escape = (e) => e.key === 'Escape' && (clean.value = false)

onMounted(async () => {
  window.addEventListener('keydown', escape)
  try {
    render = await stage(canvas.value, layer.value, () => {}, (s) => (rendererMode.value = s.mode), (ctx, now) => { if (follow) sticker(ctx, now, notice) })
  } catch {
    error.value = '画面载入失败'
    return
  }
  const bridge = window.livegame
  const opened = bridge ? await bridge.open() : { status: 0 }
  if (opened.status !== 200) {
    status.value = opened.status === 0 ? 'missing' : opened.status === 401 ? 'expired' : 'failed'
    return
  }
  game.value = opened.game
  spoutError.value = opened.spoutError
  bridge.status(ok => { spoutError.value = !ok })
  follow = opened.follow
  if (follow) {
    const refresh = async () => {
      const result = await bridge.api('follow').catch(() => null)
      notice = result?.status === 200 ? result.body : null
      if (!stopped && ![401, 409].includes(result?.status)) timer = setTimeout(refresh, 1000)
    }
    void refresh()
  }
  session = createSession({
    api: bridge.api,
    onState: (p) => {
      room.value = p.room
      if (!poll.value) render.update(p)
    },
    onStatus: (s) => (status.value = s),
  })
})
onUnmounted(() => {
  stopped = true
  clearTimeout(timer)
  session?.stop()
  render?.dispose()
  window.removeEventListener('keydown', escape)
})
</script>

<template>
  <header v-if="!clean">
    <div class="brand">
      <b>擂</b>
      <div>{{ poll ? '阵营投票' : '五行擂台' }}</div>
    </div>
    <strong v-if="spoutError" role="alert">Spout 输出失败，请检查发送端和显卡</strong>
    <div class="status"><i :class="{ ok: status === 'online' }"></i>{{ label }}</div>
  </header>
  <main :class="{ clean }">
    <section v-show="!poll" @dblclick="clean = !clean" aria-label="五行擂台画面">
      <canvas ref="canvas" width="720" height="1280"></canvas><canvas ref="layer" width="720" height="1280"></canvas>
    </section>
    <section class="poll" v-if="poll" @dblclick="clean = !clean">
      <div>
        <h1>下一场选哪边？</h1>
        <div v-for="side in ['A', 'B']" :key="side" class="vote">
          {{ side }}　{{ side === 'A' ? '红队' : '蓝队' }}　<b>{{ view[side.toLowerCase()] || 0 }} 票</b>
          <progress :value="view[side.toLowerCase()] || 0" :max="(view.a || 0) + (view.b || 0) || 1"></progress>
        </div>
        <p>每人一票，截止前可以改选</p>
      </div>
    </section>
    <aside v-show="!clean">
      <div class="row"><h2>主播操作</h2><button class="link" @click="clean = true">纯净画面</button></div>
      <fieldset :disabled="busy || status !== 'online'">
        <div class="row" v-if="['ready', 'over'].includes(view.phase)">
          <template v-if="!poll">
            <select v-model.number="rounds" aria-label="回合数">
              <option :value="6">6 回合</option>
              <option :value="8">8 回合</option>
            </select>
            <select v-model.number="boost" aria-label="场地增强">
              <option v-for="v in [10, 15, 20]" :value="v" :key="v">增强 {{ v }}%</option>
            </select>
          </template>
          <button class="gold" @click="act('start')">{{ poll ? '开始投票' : '开擂' }}</button>
        </div>
        <div class="row" v-else-if="view.phase === 'pick'">
          <button v-if="!poll" :disabled="!view.extra" @click="act('extend')">加时 5 秒 × {{ view.extra }}</button>
          <button class="gold" @click="act('lock')">{{ poll ? '截止投票' : '提前结算' }}</button>
        </div>
        <button class="gold full" v-else :disabled="view.phase === 'fight'" @click="act('next')">
          {{ view.phase === 'fight' ? '双方攻防中…' : '下一回合' }}
        </button>
      </fieldset>
      <div class="row" v-if="!poll">
        <button @click="toggleSound">{{ audio ? '静音' : '开启声音' }}</button>
        <select aria-label="渲染器" v-model="rendererMode" @change="switchRenderer">
          <option value="canvas">原画布渲染</option>
          <option value="three">三维切片 · 红火对蓝木</option>
        </select>
      </div>
      <div class="meta" v-if="error">{{ error }}</div>
    </aside>
  </main>
</template>
