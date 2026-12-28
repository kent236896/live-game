<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, appPath, message, time, type AdminApp, type Listing, type Review } from '../api'

const props = defineProps<{ app: AdminApp }>()
const items = ref<Review[]>([])
const connected = ref(true)
const loading = ref(false)

const categories: Record<string, string> = {
  timeout: '上报超时',
  transient: '临时故障',
  auth: '凭据异常',
  permanent: '参数错误',
  upstream_rejected: '上游拒绝',
  unknown: '未知错误',
  delivery_timeout: '投递超时',
  business_rejected: '入账失败',
  session_ended: '会话已结束',
}
const retryable = (c: string) => c !== 'business_rejected' && c !== 'session_ended'

async function load() {
  loading.value = true
  try {
    const res = await api<Listing<Review>>(appPath(props.app.alias, '/reviews'))
    connected.value = !!res.connected
    items.value = res.items
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    loading.value = false
  }
}

async function resolve(r: Review, action: 'retry' | 'close') {
  let note: string
  try {
    note = (await ElMessageBox.prompt('填写处理说明', action === 'retry' ? '重试' : '关闭异常')).value ?? ''
  } catch {
    return
  }
  try {
    await api(appPath(props.app.alias, `/reviews/${encodeURIComponent(r.id)}/resolve`), 'POST', { action, note })
    ElMessage.success('已处理')
  } catch (e) {
    ElMessage.error(message(e))
  }
  await load()
}

onMounted(load)
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>{{ app.alias }} 的待核对异常</h2>
      <el-button @click="load">刷新</el-button>
    </div>
    <el-empty v-if="!connected" :description="app.official_app_id ? '履约数据未接入' : '未绑定官方应用标识，履约数据未接入'" />
    <el-table v-else v-loading="loading" :data="items" empty-text="暂无履约异常">
      <el-table-column label="类型" width="110"><template #default="{ row }">{{ categories[row.category] ?? row.category }}</template></el-table-column>
      <el-table-column prop="detail" label="说明" min-width="180" />
      <el-table-column label="事件" min-width="160" show-overflow-tooltip>
        <template #default="{ row }"><span class="mono">{{ row.event_id }}</span></template>
      </el-table-column>
      <el-table-column label="发生时间" width="160"><template #default="{ row }">{{ time(row.created_at) }}</template></el-table-column>
      <el-table-column v-if="app.can_edit" label="操作" width="110">
        <template #default="{ row }">
          <el-button v-if="retryable(row.category)" link type="primary" @click="resolve(row, 'retry')">重试</el-button>
          <el-button link type="primary" @click="resolve(row, 'close')">关闭</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>
