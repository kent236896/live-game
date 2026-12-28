<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, message, setExpiredHandler, setSession, type AdminApp, type GameSpec, type Listing, type Me } from './api'
import AppsPage from './pages/AppsPage.vue'
import RoomsPage from './pages/RoomsPage.vue'
import GiftsPage from './pages/GiftsPage.vue'
import ReviewsPage from './pages/ReviewsPage.vue'

const pages = [
  { key: 'apps', label: '应用列表' },
  { key: 'rooms', label: '房间与对局' },
  { key: 'gifts', label: '礼物映射' },
  { key: 'reviews', label: '履约异常' },
] as const
type PageKey = (typeof pages)[number]['key']

const me = ref<Me | null>(null)
const ready = ref(false)
const page = ref<PageKey>('apps')
const apps = ref<AdminApp[]>([])
const games = ref<GameSpec[]>([])
const selected = ref('')
const login = ref({ name: '', password: '' })
const busy = ref(false)
const loginError = ref('')

const current = computed(() => apps.value.find((a) => a.alias === selected.value))
const title = computed(() => pages.find((p) => p.key === page.value)?.label)

function clear() {
  me.value = null
  apps.value = []
  selected.value = ''
  page.value = 'apps'
  setSession('')
}
setExpiredHandler(clear)

async function loadApps() {
  try {
    apps.value = (await api<Listing<AdminApp>>('/apps')).items
    if (!apps.value.some((a) => a.alias === selected.value)) selected.value = apps.value[0]?.alias ?? ''
  } catch (e) {
    ElMessage.error(message(e))
  }
}

async function enter(user: Me) {
  setSession(user.csrf)
  me.value = user
  games.value = (await api<Listing<GameSpec>>('/games')).items
  await loadApps()
}

onMounted(async () => {
  try {
    await enter(await api<Me>('/me'))
  } catch {
    clear()
  } finally {
    ready.value = true
  }
})

async function submit() {
  busy.value = true
  loginError.value = ''
  try {
    const user = await api<Me>('/login', 'POST', login.value)
    login.value.password = ''
    await enter(user)
  } catch (e) {
    loginError.value = message(e)
  } finally {
    busy.value = false
  }
}

async function logout() {
  await api('/logout', 'POST').catch(() => {})
  clear()
}
</script>

<template>
  <div v-if="!ready" />
  <div v-else-if="!me" class="login">
    <el-form class="card" label-position="top" size="default" @submit.prevent="submit">
      <h2 style="margin: 0 0 16px; font-size: 18px">直播玩法运营后台</h2>
      <el-form-item label="账号">
        <el-input v-model="login.name" autocomplete="username" />
      </el-form-item>
      <el-form-item label="密码">
        <el-input v-model="login.password" type="password" autocomplete="current-password" show-password />
      </el-form-item>
      <el-alert v-if="loginError" :title="loginError" type="error" :closable="false" style="margin-bottom: 12px" />
      <el-button type="primary" native-type="submit" :loading="busy" style="width: 100%">登录</el-button>
    </el-form>
  </div>
  <div v-else class="layout">
    <aside class="sidebar">
      <div class="brand">直播玩法运营后台</div>
      <el-menu :default-active="page" @select="(k: string) => (page = k as PageKey)">
        <el-menu-item v-for="p in pages" :key="p.key" :index="p.key">{{ p.label }}</el-menu-item>
      </el-menu>
    </aside>
    <main class="main">
      <header class="topbar">
        <h1>{{ title }}</h1>
        <div class="row">
          <el-select v-if="page !== 'apps'" v-model="selected" placeholder="选择应用" style="width: 180px" aria-label="当前应用">
            <el-option v-for="a in apps" :key="a.alias" :label="a.alias" :value="a.alias" />
          </el-select>
          <span class="muted">{{ me.name }}</span>
          <el-button @click="logout">退出</el-button>
        </div>
      </header>
      <div class="content">
        <AppsPage v-if="page === 'apps'" :apps="apps" :games="games" :owner="me.owner" @changed="loadApps" />
        <div v-else-if="!current" class="card"><el-empty description="暂无可用应用" /></div>
        <RoomsPage v-else-if="page === 'rooms'" :key="current.alias" :app="current" />
        <GiftsPage v-else-if="page === 'gifts'" :key="current.alias" :app="current" @changed="loadApps" />
        <ReviewsPage v-else :key="current.alias" :app="current" />
      </div>
    </main>
  </div>
</template>
