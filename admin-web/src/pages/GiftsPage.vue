<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, appPath, message, time, type AdminApp, type Config, type ConfigView, type Release } from '../api'

const props = defineProps<{ app: AdminApp }>()
const emit = defineEmits<{ changed: [] }>()

const view = ref<ConfigView | null>(null)
const form = ref<Config | null>(null)
const busy = ref(false)
const preview = ref<Release | null>(null)

const clone = (c: Config): Config => JSON.parse(JSON.stringify(c))
const dirty = computed(() => !!view.value && JSON.stringify(form.value) !== JSON.stringify(view.value.draft.config))
const live = computed(() => view.value?.history.find((h) => h.version === view.value?.published))
const pending = computed(() => !!view.value && JSON.stringify(view.value.draft.config) !== JSON.stringify(live.value?.config))
const hasRules = computed(() => {
  const s = view.value?.spec
  return !!s && (s.likes || s.rounds.length > 0 || s.boosts.length > 0 || s.effects.length > 0)
})

async function load() {
  try {
    view.value = await api<ConfigView>(appPath(props.app.alias, '/config'))
    form.value = clone(view.value.draft.config)
  } catch (e) {
    ElMessage.error(message(e))
  }
}

async function run(fn: () => Promise<unknown>, ok: string) {
  busy.value = true
  try {
    await fn()
    ElMessage.success(ok)
    await load()
    emit('changed')
  } catch (e) {
    ElMessage.error(message(e))
  } finally {
    busy.value = false
  }
}

function addGift() {
  form.value?.gifts.push({ official_id: '', effect: view.value?.spec.effects[0] ?? '' })
}

function saveDraft() {
  const v = view.value!
  const config = clone(form.value!)
  config.gifts = config.gifts.map((g) => ({ ...g, official_id: g.official_id.trim() }))
  return run(() => api(appPath(props.app.alias, '/config/draft'), 'PUT', { revision: v.draft.revision, config }), '草稿已保存')
}

async function ask(title: string) {
  try {
    return (await ElMessageBox.prompt('发布说明（可选）。新版本只影响之后开局的对局。', title)).value ?? ''
  } catch {
    return null
  }
}

async function publish() {
  const v = view.value!
  const note = await ask('发布草稿')
  if (note === null) return
  await run(
    () => api(appPath(props.app.alias, '/config/publish'), 'POST', { draft_revision: v.draft.revision, expected: v.published, note }),
    '已发布',
  )
}

async function rollback(r: Release) {
  const v = view.value!
  const note = await ask(`回滚到 v${r.version}`)
  if (note === null) return
  await run(() => api(appPath(props.app.alias, '/config/rollback'), 'POST', { version: r.version, expected: v.published, note }), '已回滚')
}

onMounted(load)
</script>

<template>
  <template v-if="view && form">
    <section class="card">
      <div class="card-head">
        <div class="row">
          <h2>配置草稿</h2>
          <el-tag v-if="dirty" type="warning">有未保存修改</el-tag>
          <el-tag v-else-if="pending" type="warning">待发布</el-tag>
          <el-tag v-else type="success">与线上一致</el-tag>
          <span class="muted">线上版本 {{ view.published ? 'v' + view.published : '未发布' }}</span>
        </div>
        <div class="row">
          <el-button @click="load">刷新</el-button>
          <template v-if="app.can_edit">
            <el-button :disabled="!dirty" :loading="busy" @click="saveDraft">保存草稿</el-button>
            <el-button type="primary" :disabled="dirty || !pending" :loading="busy" @click="publish">发布</el-button>
          </template>
        </div>
      </div>

      <el-empty v-if="!view.spec.effects.length" description="该玩法不支持礼物映射" :image-size="60" />
      <template v-else>
        <el-table :data="form.gifts" empty-text="暂无礼物映射">
          <el-table-column label="官方礼物标识" min-width="320">
            <template #default="{ row }">
              <el-input v-model="row.official_id" :disabled="!app.can_edit" placeholder="sec_gift_id" aria-label="官方礼物标识" />
            </template>
          </el-table-column>
          <el-table-column label="玩法效果" width="180">
            <template #default="{ row }">
              <el-select v-model="row.effect" :disabled="!app.can_edit">
                <el-option v-for="e in view.spec.effects" :key="e" :label="e" :value="e" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column v-if="app.can_edit" label="操作" width="80">
            <template #default="{ $index }">
              <el-button link type="danger" @click="form.gifts.splice($index, 1)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
        <el-button v-if="app.can_edit" style="margin-top: 8px" :disabled="form.gifts.length >= 8" @click="addGift">添加映射</el-button>
      </template>
    </section>

    <section class="card">
      <div class="card-head"><h2>规则配置</h2></div>
      <el-form v-if="hasRules" label-width="120px" :disabled="!app.can_edit">
        <el-form-item v-if="view.spec.likes" label="点赞计分">
          <el-switch v-model="form.rules.likes_enabled" />
        </el-form-item>
        <el-form-item v-if="view.spec.rounds.length" label="可选回合数">
          <el-checkbox-group v-model="form.rules.allowed_rounds">
            <el-checkbox v-for="r in view.spec.rounds" :key="r" :value="r">{{ r }} 回合</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item v-if="view.spec.boosts.length" label="可选增强档位">
          <el-checkbox-group v-model="form.rules.allowed_boosts">
            <el-checkbox v-for="b in view.spec.boosts" :key="b" :value="b">{{ b }}%</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item v-if="view.spec.effects.length" label="单条礼物上限">
          <el-input-number v-model="form.rules.max_gift_num" :min="1" :max="1000" />
        </el-form-item>
      </el-form>
      <el-empty v-else description="该玩法没有可配置规则" :image-size="60" />
    </section>

    <section class="card">
      <div class="card-head"><h2>发布历史</h2></div>
      <el-table :data="view.history" empty-text="尚未发布">
        <el-table-column label="版本" width="100">
          <template #default="{ row }">
            v{{ row.version }} <el-tag v-if="row.version === view.published" size="small">当前</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="来源" width="110">
          <template #default="{ row }">{{ row.source === 'rollback' ? '回滚自 v' + row.from_version : '发布' }}</template>
        </el-table-column>
        <el-table-column prop="note" label="说明" min-width="160" show-overflow-tooltip />
        <el-table-column prop="published_by" label="发布人" width="100" />
        <el-table-column label="发布时间" width="160"><template #default="{ row }">{{ time(row.published_at) }}</template></el-table-column>
        <el-table-column label="操作" width="110">
          <template #default="{ row }">
            <el-button link type="primary" @click="preview = row">查看</el-button>
            <el-button v-if="app.can_edit && row.version !== view.published" link type="primary" @click="rollback(row)">回滚</el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <el-dialog :model-value="!!preview" :title="'v' + preview?.version + ' 配置'" width="560px" @close="preview = null">
      <pre v-if="preview" class="json">{{ JSON.stringify(preview.config, null, 2) }}</pre>
    </el-dialog>
  </template>
</template>
