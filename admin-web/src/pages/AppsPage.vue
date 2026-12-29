<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, appPath, message, time, type AdminApp, type Audit, type Listing } from '../api'

const props = defineProps<{ apps: AdminApp[]; owner: boolean }>()
const emit = defineEmits<{ changed: [] }>()

const open = ref(false)
const editing = ref<AdminApp | null>(null)
const saving = ref(false)
const form = reactive({ alias: '', official_app_id: '', enabled: true, app_secret: '', push_secret: '' })
const audits = ref<Audit[]>([])
const auditApp = ref('')

const secretLabel = { unset: '未配置', configured: '已配置', missing: '未配齐' } as const
const secretType = { unset: 'info', configured: 'success', missing: 'warning' } as const

function show(app?: AdminApp) {
  editing.value = app ?? null
  Object.assign(form, {
    alias: app?.alias ?? '',
    official_app_id: app?.official_app_id ?? '',
    enabled: app?.enabled ?? true,
    app_secret: '',
    push_secret: '',
  })
  open.value = true
}

async function save() {
  const alias = form.alias.trim()
  const official = form.official_app_id.trim()
  const appSecret = form.app_secret.trim()
  const pushSecret = form.push_secret.trim()
  if (props.owner && official && !editing.value && (!appSecret || !pushSecret)) {
    ElMessage.error('绑定官方 AppID 时需要同时填写 AppSecret 和推送签名密钥')
    return
  }
  if (props.owner && ((appSecret && !pushSecret && (!editing.value || editing.value.secret_status === 'unset')) || (!appSecret && pushSecret && (!editing.value || editing.value.secret_status === 'unset')))) {
    ElMessage.error('AppSecret 和推送签名密钥需要同时填写')
    return
  }
  saving.value = true
  const body: Record<string, unknown> = {
    alias,
    official_app_id: official,
    enabled: form.enabled,
  }
  if (props.owner && appSecret) body.app_secret = appSecret
  if (props.owner && pushSecret) body.push_secret = pushSecret
  try {
    if (editing.value) await api(appPath(editing.value.alias), 'PUT', { ...body, revision: editing.value.revision })
    else await api('/apps', 'POST', body)
    open.value = false
    ElMessage.success('已保存，重启 game 后生效')
    emit('changed')
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    saving.value = false
  }
}

async function showAudits(app: AdminApp) {
  try {
    audits.value = (await api<Listing<Audit>>(appPath(app.alias, '/audits'))).items
    auditApp.value = app.alias
  } catch (e) {
    ElMessage.error(message(e))
  }
}
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>应用</h2>
      <div class="row">
        <el-button @click="emit('changed')">刷新</el-button>
        <el-button v-if="owner" type="primary" @click="show()">新建应用</el-button>
      </div>
    </div>
    <el-table :data="apps" empty-text="暂无应用">
      <el-table-column prop="alias" label="应用别名" min-width="120" />
      <el-table-column label="官方 AppID" min-width="160">
        <template #default="{ row }">
          <span v-if="row.official_app_id" class="mono">{{ row.official_app_id }}</span>
          <span v-else class="muted">未绑定</span>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="80">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="密钥" width="100">
        <template #default="{ row }">
          <el-tag :type="secretType[row.secret_status as AdminApp['secret_status']]">
            {{ secretLabel[row.secret_status as AdminApp['secret_status']] }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="配置版本" width="90">
        <template #default="{ row }">{{ row.published ? 'v' + row.published : '未发布' }}</template>
      </el-table-column>
      <el-table-column label="更新时间" min-width="150">
        <template #default="{ row }">{{ time(row.updated_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <el-button v-if="row.can_edit" link type="primary" @click="show(row)">编辑</el-button>
          <el-button link type="primary" @click="showAudits(row)">审计</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>

  <el-dialog v-model="open" :title="editing ? '编辑应用' : '新建应用'" width="520px">
    <el-form label-width="130px">
      <el-form-item label="应用别名">
        <el-input v-model="form.alias" :disabled="!!editing" placeholder="小写字母、数字、_ 或 -" />
      </el-form-item>
      <el-form-item label="官方 AppID">
        <el-input v-model="form.official_app_id" :disabled="!owner" placeholder="填写抖音开放平台 AppID" />
      </el-form-item>
      <el-form-item label="启用">
        <el-switch v-model="form.enabled" />
      </el-form-item>
      <el-form-item v-if="owner" label="AppSecret">
        <el-input
          v-model="form.app_secret"
          type="password"
          show-password
          :placeholder="editing ? '留空则保持不变' : '填写开放平台 AppSecret'"
          autocomplete="new-password"
        />
      </el-form-item>
      <el-form-item v-if="owner" label="推送签名密钥">
        <el-input
          v-model="form.push_secret"
          type="password"
          show-password
          :placeholder="editing ? '留空则保持不变' : '填写回调推送签名密钥'"
          autocomplete="new-password"
        />
      </el-form-item>
      <el-form-item label="生效说明">
        <span>密钥只写入数据库，页面不会回显。保存后请重启 game。已启用并绑定官方 AppID 的应用必须配齐两份密钥。</span>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-dialog>

  <el-drawer :model-value="!!auditApp" :title="auditApp + ' 操作审计'" size="640px" @close="auditApp = ''">
    <el-table :data="audits" empty-text="暂无审计记录">
      <el-table-column label="时间" width="150"><template #default="{ row }">{{ time(row.at) }}</template></el-table-column>
      <el-table-column prop="actor" label="操作人" width="80" />
      <el-table-column prop="action" label="动作" min-width="120" />
      <el-table-column prop="outcome" label="结果" width="80" />
      <el-table-column prop="detail" label="说明" min-width="100" show-overflow-tooltip />
    </el-table>
  </el-drawer>
</template>
