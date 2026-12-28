<script setup>
import { ref, computed, onMounted, onUnmounted, inject, shallowRef } from 'vue'
import { stage } from './stage.js'
const warn = inject('warn')
const info = ref({ apps: {}, mode: '等待服务' }),
  app = ref('arena'),
  room = ref('studio'),
  draft = ref('studio')
const wsOk = ref(false),
  snapshot = shallowRef(null),
  canvas = ref(),
  layer = ref(),
  audio = ref(false),
  replay = ref(false),
  ready = ref(false),
  busy = ref(false)
const rounds = ref(6),
  boost = ref(10),
  user = ref(0),
  history = ref([]),
  clean = ref(false)
const rendererMode = ref('canvas'),
  rendererState = ref({ state: 'canvas', note: '' }),
  sliceOn = ref(false),
  measuring = ref(false),
  frames = ref(null)
const rendererText = computed(
  () =>
    ({
      canvas: '当前使用原画布',
      loading: '正在载入三维切片…',
      three: '三维切片运行中 · ' + rendererState.value.note,
      unsupported: '当前招式尚未迁移，已临时回退原画布',
      nowebgl: '设备不支持 WebGL2，已回退原画布',
      error: '三维渲染异常，已回退原画布',
    })[rendererState.value.state],
)
async function switchRenderer() {
  frames.value = null
  measuring.value = false
  render.meter(false)
  rendererMode.value = await render.renderer(rendererMode.value)
}
async function toggleSlice() {
  if (sliceOn.value) return render.stop()
  if (rendererMode.value !== 'three') {
    rendererMode.value = 'three'
    await switchRenderer()
  }
  replay.value = true
  sliceOn.value = true
  render.slice()
}
function toggleMeter() {
  if (measuring.value) {
    frames.value = render.meter(false)
    measuring.value = false
  } else {
    frames.value = null
    render.meter(true)
    measuring.value = true
  }
}
function shoot() {
  const a = document.createElement('a')
  a.href = render.snapshot()
  a.download = `arena-${rendererState.value.state}-${Date.now()}.png`
  a.click()
}
const gifts = ['仙女棒', '甜甜圈', '能量电池', '派对话筒', '神秘空投']
const names = ['逐风', '听雪', '云中鹤', '阿璃', '长安', '望舒', '青灯', '晚风']
const uid = computed(() => 'actor' + user.value)
const view = computed(
  () => snapshot.value?.state || { phase: 'ready', players: [] },
)
const poll = computed(() => info.value.apps[app.value] === 'poll')
const current = computed(() =>
  view.value.players?.find((p) => p.uid === uid.value),
)
const live = computed(() => view.value.phase === 'pick')
const canStart = computed(() => ['ready', 'over'].includes(view.value.phase))
const title = computed(
  () =>
    ({
      ready: '等待开场',
      pick: poll.value ? '投票中' : '出招中',
      fight: '攻防演出',
      rest: '回合点评',
      over: '已结束',
    })[view.value.phase],
)
let socket,
  retry,
  render,
  dead = false,
  root = '',
  session = 0
function update(data) {
  if (data.room.version <= (snapshot.value?.version ?? -1)) return
  snapshot.value = data.room
  if (!poll.value) render?.update(data)
}
function connect() {
  const epoch = ++session
  clearTimeout(retry)
  socket?.close()
  wsOk.value = false
  root = '/api/rooms/' + app.value + '/' + room.value
  socket = new WebSocket('ws://' + location.host + root + '/ws')
  let first = true
  socket.onmessage = (e) => {
    if (epoch === session) {
      if (first) {
        snapshot.value = null
        first = false
      }
      update(JSON.parse(e.data))
      wsOk.value = true
    }
  }
  socket.onclose = () => {
    if (!dead && epoch === session) {
      wsOk.value = false
      retry = setTimeout(connect, 1600)
    }
  }
}
async function boot() {
  try {
    const res = await fetch('/api/info')
    if (!res.ok) throw Error()
    info.value = await res.json()
    if (!info.value.apps[app.value]) app.value = Object.keys(info.value.apps)[0]
    if (!dead) connect()
  } catch {
    if (!dead) retry = setTimeout(boot, 1800)
  }
}
function enter() {
  if (!/^[a-z0-9_-]{1,48}$/.test(draft.value)) {
    draft.value = room.value
    warn('房间名使用小写英文、数字、短横线或下划线')
    return
  }
  room.value = draft.value
  history.value = []
  snapshot.value = null
  render?.stop()
  render?.update({ room: {} })
  connect()
}
async function send(kind, text = '', count = 0, who = user.value) {
  const endpoint = root,
    epoch = session
  const c = {
    kind,
    id: crypto.randomUUID(),
    name: names[who],
    uid: 'actor' + who,
    text,
    count,
    match: view.value.match || '',
    round: view.value.round || 0,
    rounds: rounds.value,
    boost: boost.value,
  }
  const res = await fetch(endpoint + '/events', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(c),
    signal: AbortSignal.timeout(7000),
  })
  const data = await res.json()
  if (epoch !== session) throw Error('连接已变化，请核对房间状态')
  if (!res.ok) throw Error(data.error)
  update(data)
  history.value.unshift({
    id: c.id,
    user: ['start', 'lock', 'next', 'extend'].includes(kind) ? '主播' : c.name,
    action:
      text ||
      {
        start: '开启本局',
        lock: '锁定并结算',
        next: '下一回合',
        extend: '加时 5 秒',
        follow: '关注',
        fan: '切换灯牌',
        like: '点赞 +' + count,
      }[kind],
  })
  history.value.length = Math.min(history.value.length, 6)
}
async function run(fn) {
  if (busy.value) return
  busy.value = true
  try {
    await fn()
  } catch (e) {
    warn(e.message)
  } finally {
    busy.value = false
  }
}
function act(...args) {
  return run(() => send(...args))
}
function teamDemo() {
  return run(async () => {
    for (let i = 0; i < 6; i++) {
      await send('comment', i % 2 ? '蓝' : '红', 0, i)
      const n = view.value.players.find((p) => p.uid === 'actor' + i).n
      await send('comment', n ? '木' : '火', 0, i)
    }
  })
}
function toggleReel() {
  if (replay.value) render.stop()
  else {
    replay.value = true
    render.replay()
  }
}
async function toggleSound() {
  try {
    await render.audio(!audio.value)
    audio.value = !audio.value
  } catch {
    warn('声音载入失败')
  }
}
function escape(e) {
  if (e.key === 'Escape') clean.value = false
}
onMounted(async () => {
  window.addEventListener('keydown', escape)
  try {
    render = await stage(
      canvas.value,
      layer.value,
      () => {
        replay.value = false
        sliceOn.value = false
      },
      (s) => {
        rendererState.value = s
        rendererMode.value = s.mode
      },
    )
    if (dead) return render.dispose()
    ready.value = true
    boot()
  } catch (e) {
    warn('画面载入失败，请检查静态资源')
    console.error(e)
  }
})
onUnmounted(() => {
  dead = true
  clearTimeout(retry)
  socket?.close()
  render?.dispose()
  window.removeEventListener('keydown', escape)
})
</script>

<template>
  <header v-if="!clean">
    <div class="brand">
      <b>擂</b>
      <div>直播工作台<small>本地联调环境</small></div>
    </div>
    <div class="status">
      <i :class="{ ok: wsOk }"></i>{{ wsOk ? '房间已连接' : '连接中' }}　/　{{
        info.mode
      }}
      <span v-if="info.healthy === false">请检查中间件</span>
    </div>
  </header>
  <main :class="{ clean }">
    <section
      v-show="!poll"
      @dblclick="clean = !clean"
      aria-label="五行擂台画面"
    >
      <canvas ref="canvas" width="720" height="1280"></canvas
      ><canvas ref="layer" width="720" height="1280"></canvas>
    </section>
    <section class="poll" v-if="poll">
      <div>
        <small>共享后端 · 独立玩法</small>
        <h1>下一场选哪边？</h1>
        <div v-for="side in ['A', 'B']" :key="side" class="vote">
          {{ side }}　{{ side === 'A' ? '红队' : '蓝队' }}　<b
            >{{ view[side.toLowerCase()] || 0 }} 票</b
          >
          <progress
            :value="view[side.toLowerCase()] || 0"
            :max="(view.a || 0) + (view.b || 0) || 1"
          ></progress>
        </div>
        <p>每人一票，截止前可以改选</p>
      </div>
    </section>
    <aside v-show="!clean">
      <div class="row">
        <h2>{{ poll ? '阵营投票' : '五行擂台' }}</h2>
        <label class="chip">{{ replay ? '独立回放' : title }}</label
        ><button v-if="!poll" class="link" @click="clean = true">
          纯净画面 ↗
        </button>
      </div>
      <fieldset :disabled="busy || replay">
        <div class="row">
          <select aria-label="切换应用" v-model="app" @change="enter">
            <option v-for="(game, k) in info.apps" :key="k" :value="k">
              {{ k }} · {{ game === 'poll' ? '投票' : '擂台' }}
            </option>
          </select>
          <input
            aria-label="房间名"
            v-model.trim="draft"
            maxlength="48"
            @keydown.enter="enter"
          /><button @click="enter">进入房间</button>
        </div>
      </fieldset>
      <div class="meta">
        {{ room }}　·　版本 {{ snapshot?.version || 0 }}
        <span v-if="!wsOk">请启动 Go 服务</span>
      </div>
      <div v-if="!poll" class="row extras">
        <button :disabled="!ready || sliceOn" @click="toggleReel">
          {{ replay && !sliceOn ? '退出回放' : '七项特效回放' }}</button
        ><button :disabled="!ready" @click="toggleSound">
          {{ audio ? '静音' : '开启声音' }}</button
        ><a href="/arena/index.html">单机试玩 ↗</a>
      </div>
      <div v-if="!poll" class="renderer">
        <div class="row">
          <select
            aria-label="渲染器"
            v-model="rendererMode"
            :disabled="!ready"
            @change="switchRenderer"
          >
            <option value="canvas">原画布渲染</option>
            <option value="three">三维切片 · 红火对蓝木</option>
          </select>
          <button :disabled="!ready || (replay && !sliceOn)" @click="toggleSlice">
            {{ sliceOn ? '退出切片演示' : '切片演示' }}
          </button>
        </div>
        <div class="meta" data-renderer>{{ rendererText }}</div>
        <div class="row extras">
          <button :disabled="!ready" @click="shoot">截取当前画面</button>
          <button :disabled="!ready" @click="toggleMeter">
            {{ measuring ? '结束帧耗时采集' : '采集帧耗时' }}
          </button>
        </div>
        <div class="meta" v-if="frames?.intervalMs" data-frames>
          实测 {{ frames.frames }} 帧 · 帧间隔均值 {{ frames.intervalMs.avg }} ms ·
          P95 {{ frames.intervalMs.p95 }} ms · 绘制均值 {{ frames.drawMs.avg }} ms
        </div>
      </div>
      <fieldset :disabled="!wsOk || busy || replay">
        <h3>主播操作</h3>
        <div class="row" v-if="canStart">
          <template v-if="!poll"
            ><select v-model.number="rounds" aria-label="回合数">
              <option :value="6">6 回合</option>
              <option :value="8">8 回合</option></select
            ><select v-model.number="boost" aria-label="场地增强">
              <option v-for="v in [10, 15, 20]" :value="v" :key="v">
                增强 {{ v }}%
              </option>
            </select></template
          >
          <button class="gold" @click="act('start')">
            {{ poll ? '开始投票' : '开擂' }}
          </button>
        </div>
        <div class="row" v-else-if="live">
          <button v-if="!poll" :disabled="!view.extra" @click="act('extend')">
            加时 5 秒 × {{ view.extra }}</button
          ><button class="gold" @click="act('lock')">
            {{ poll ? '截止投票' : '提前结算' }}
          </button>
        </div>
        <button
          class="gold full"
          v-else
          :disabled="view.phase === 'fight'"
          @click="act('next')"
        >
          {{ view.phase === 'fight' ? '双方攻防中…' : '下一回合' }}
        </button>
        <h3>
          模拟观众
          <span>{{
            current
              ? current.n
                ? '蓝队'
                : '红队'
              : poll
                ? '可改票'
                : '先入伍，再出招'
          }}</span>
        </h3>
        <div class="row">
          <select v-model.number="user" aria-label="观众昵称">
            <option v-for="(n, i) in names" :value="i" :key="i">{{ n }}</option>
          </select>
          <button v-if="!poll" :disabled="!live" @click="teamDemo">
            模拟 6 人入伍出招
          </button>
        </div>
        <fieldset :disabled="!live">
          <div class="row">
            <button
              v-for="(x, i) in poll ? ['A', 'B'] : ['红', '蓝']"
              :key="x"
              :class="i ? 'blue' : 'red'"
              @click="act('comment', x)"
            >
              {{ poll ? '投' : '发送' }}「{{ x }}」
            </button>
          </div>
          <fieldset v-if="!poll" :disabled="!current">
            <div class="row spells">
              <button
                v-for="x in current?.n ? '水土冰木' : '火雷金风'"
                :key="x"
                @click="act('comment', x)"
              >
                {{ x }}
              </button>
            </div>
            <div class="row">
              <button @click="act('like', '', 100)">赞 +100</button
              ><button @click="act('like', '', 400)">赞 +400</button
              ><button @click="act('follow')">关注</button
              ><button @click="act('fan')">灯牌</button>
            </div>
            <h3>模拟礼物 <span>仅本地事件，无消费</span></h3>
            <div class="gifts">
              <button v-for="x in gifts" :key="x" @click="act('gift', x)">
                {{ x }}
              </button>
            </div>
          </fieldset>
        </fieldset>
      </fieldset>
      <h3>
        本机操作 <span>{{ room }}</span>
      </h3>
      <div class="log">
        <p v-if="!history.length">开场后可切换观众身份，测试入伍和互动。</p>
        <div v-for="e in history" :key="e.id">
          <strong>{{ e.user }}</strong
          >{{ e.action }}
        </div>
      </div>
    </aside>
  </main>
</template>
