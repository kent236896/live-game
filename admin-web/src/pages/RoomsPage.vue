<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, appPath, message, time, type AdminApp, type Listing, type Room } from '../api'

const props = defineProps<{ app: AdminApp }>()
const rooms = ref<Room[]>([])
const connected = ref(true)
const loading = ref(false)
const detail = ref<Room | null>(null)

const phases: Record<string, string> = { ready: '准备', pick: '进行中', fight: '攻防', rest: '回合间歇', over: '已结束' }

async function load() {
  loading.value = true
  try {
    const res = await api<Listing<Room>>(appPath(props.app.alias, '/rooms'))
    connected.value = !!res.connected
    rooms.value = res.items
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    loading.value = false
  }
}

async function open(room: Room) {
  try {
    detail.value = await api<Room>(appPath(props.app.alias, '/rooms/' + encodeURIComponent(room.room)))
  } catch (e) {
    ElMessage.error(message(e))
  }
}

onMounted(load)
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>{{ app.alias }} 的房间</h2>
      <el-button @click="load">刷新</el-button>
    </div>
    <el-empty v-if="!connected" description="房间数据未接入" />
    <el-table v-else v-loading="loading" :data="rooms" empty-text="暂无房间">
      <el-table-column prop="room" label="房间" min-width="120" />
      <el-table-column prop="match" label="对局" min-width="160" show-overflow-tooltip />
      <el-table-column label="阶段" width="100"><template #default="{ row }">{{ phases[row.phase] ?? row.phase }}</template></el-table-column>
      <el-table-column prop="round" label="回合" width="70" />
      <el-table-column prop="players" label="参与人数" width="90" />
      <el-table-column label="冻结配置" width="100">
        <template #default="{ row }">{{ row.config_version ? 'v' + row.config_version : '默认规则' }}</template>
      </el-table-column>
      <el-table-column label="更新时间" min-width="150"><template #default="{ row }">{{ time(row.at) }}</template></el-table-column>
      <el-table-column label="操作" width="80">
        <template #default="{ row }"><el-button link type="primary" @click="open(row)">详情</el-button></template>
      </el-table-column>
    </el-table>
  </section>

  <el-drawer :model-value="!!detail" title="对局详情" size="560px" @close="detail = null">
    <template v-if="detail">
      <el-descriptions :column="2" border>
        <el-descriptions-item label="房间">{{ detail.room }}</el-descriptions-item>
        <el-descriptions-item label="对局">{{ detail.match || '—' }}</el-descriptions-item>
        <el-descriptions-item label="阶段">{{ phases[detail.phase] ?? detail.phase }}</el-descriptions-item>
        <el-descriptions-item label="回合">{{ detail.round }}</el-descriptions-item>
        <el-descriptions-item label="参与人数">{{ detail.players }}</el-descriptions-item>
        <el-descriptions-item label="快照版本">{{ detail.version }}</el-descriptions-item>
        <el-descriptions-item label="冻结配置" :span="2">
          {{ detail.config_version ? 'v' + detail.config_version : '默认规则' }}
        </el-descriptions-item>
      </el-descriptions>
      <template v-if="detail.config">
        <h4>本局配置</h4>
        <pre class="json">{{ JSON.stringify(detail.config, null, 2) }}</pre>
      </template>
      <h4>对局状态</h4>
      <pre class="json">{{ JSON.stringify(detail.state, null, 2) }}</pre>
    </template>
  </el-drawer>
</template>
