<template>
  <div>
    <div class="page-head">
      <div>
        <h1>通知渠道</h1>
        <p>证书申请、续期或部署失败，以及 HTTPS 监控异常或恢复时，通知本租户所有已启用的渠道。</p>
      </div>
      <el-button type="primary" :icon="Plus" :disabled="busy" @click="edit()">新增渠道</el-button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <el-select v-model="filter" placeholder="全部类型" clearable style="width:180px" aria-label="筛选渠道类型">
          <el-option v-for="(label, key) in kinds" :key="key" :label="label" :value="key" />
        </el-select>
        <el-button :icon="Refresh" :disabled="busy" @click="load">刷新</el-button>
      </div>
      <el-alert v-if="failed" title="加载通知渠道失败，请刷新重试" type="error" :closable="false" />
      <RecordTable :rows="visible" :columns="columns" :loading="loading" empty-text="暂无通知渠道">
        <template #name="{ row }">
          <strong>{{ row.name }}</strong>
          <div class="detail">{{ kinds[row.kind] }}{{ row.signed ? ' · 已加签' : '' }}</div>
        </template>
        <template #enabled="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '已启用' : '已停用' }}</el-tag></template>
        <template #lastResult="{ row }">
          {{ row.lastResult || '尚未发送' }}
          <div v-if="row.lastAt" class="detail">{{ fmt(row.lastAt) }}</div>
        </template>
        <template #actions="{ row }">
          <el-button link type="primary" :disabled="busy" @click="edit(row)">编辑</el-button>
          <el-popconfirm title="向该渠道发送一条测试消息？" width="240" @confirm="submit('test', { id: row.id })">
            <template #reference><el-button link type="primary" :disabled="busy">测试</el-button></template>
          </el-popconfirm>
          <el-button link :disabled="busy" @click="submit('save', { ...fields(row), enabled: !row.enabled })">{{ row.enabled ? '停用' : '启用' }}</el-button>
          <el-popconfirm title="删除该渠道及待发送的通知？" width="240" @confirm="submit('delete', { id: row.id })">
            <template #reference><el-button link type="danger" :disabled="busy">删除</el-button></template>
          </el-popconfirm>
        </template>
      </RecordTable>
    </section>

    <el-dialog v-model="open" :title="form.id ? '编辑渠道' : '新增渠道'" width="535px" destroy-on-close @closed="form = {}">
      <el-form label-position="top" @submit.prevent="submit('save', form)">
        <el-form-item label="渠道类型">
          <el-select v-model="form.kind" :disabled="!!form.id" @change="switchKind">
            <el-option v-for="(label, key) in kinds" :key="key" :label="label" :value="key" />
          </el-select>
        </el-form-item>
        <el-form-item label="渠道名称">
          <el-input v-model.trim="form.name" required maxlength="64" placeholder="例如：运维值班组" />
        </el-form-item>
        <template v-if="form.kind === 'email'">
          <div class="smtp">
            <el-form-item label="SMTP 服务器">
              <el-input v-model.trim="form.smtpHost" required placeholder="smtp.example.com" />
            </el-form-item>
            <el-form-item label="端口">
              <el-select v-model="form.port">
                <el-option label="465 · TLS" :value="465" />
                <el-option label="587 · STARTTLS" :value="587" />
              </el-select>
            </el-form-item>
          </div>
          <el-form-item label="SMTP 账号"><el-input v-model.trim="form.username" required autocomplete="off" /></el-form-item>
          <el-form-item label="密码或授权码">
            <el-input v-model="form.password" type="password" show-password autocomplete="new-password" :required="!form.id" :placeholder="form.id ? '留空保留原值，更改服务器、端口或账号时请重新填写' : '请输入 SMTP 密码或授权码'" />
          </el-form-item>
          <el-form-item label="发件邮箱"><el-input v-model.trim="form.from" type="email" required /></el-form-item>
          <el-form-item label="收件邮箱"><el-input v-model.trim="form.to" required placeholder="多个邮箱用英文逗号分隔，最多 20 个" /></el-form-item>
        </template>
        <template v-else>
          <el-form-item label="Webhook URL">
            <el-input v-model.trim="form.url" type="password" show-password autocomplete="new-password" :required="!form.id" :placeholder="form.id ? '留空保留原地址' : 'https://…'" />
          </el-form-item>
          <p class="hint">{{ help[form.kind] }}</p>
          <template v-if="form.kind === 'dingtalk'">
            <el-form-item label="加签密钥（可选）">
              <el-input v-model.trim="form.secret" type="password" show-password autocomplete="new-password" :disabled="form.clearSecret" :placeholder="form.signed ? '留空保留原密钥' : '启用加签时填写 SEC 开头的密钥'" />
            </el-form-item>
            <el-checkbox v-if="form.signed" v-model="form.clearSecret">移除原加签密钥</el-checkbox>
          </template>
        </template>
        <div class="footer">
          <el-switch v-model="form.enabled" active-text="启用通知" />
          <div>
            <el-button @click="open = false">取消</el-button>
            <el-button type="primary" native-type="submit" :loading="busy">保存</el-button>
          </div>
        </div>
      </el-form>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { Plus, Refresh } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import RecordTable from '../components/RecordTable.vue'
import http from '../api/http'
import { fmt } from '../utils'

const kinds = { wecom: '企业微信', dingtalk: '钉钉', custom: '自定义 Webhook', email: '邮件' }
const help = {
  wecom: '粘贴企业微信群机器人的完整地址，包含 key 参数。',
  dingtalk: '粘贴包含 access_token 的机器人地址。使用关键词校验时，请添加“证枢”。',
  custom: '向公网 HTTPS 地址的 443 端口发送 JSON POST 请求，包含 host、status、message、notAfter 和 checkedAt。'
}
const columns = [
  { key: 'name', label: '渠道名称' },
  { key: 'target', label: '目标域名 / 收件邮箱' },
  { key: 'enabled', label: '状态' },
  { key: 'lastResult', label: '最近投递' },
  { key: 'actions', label: '操作' }
]
const rows = ref([])
const filter = ref('')
const visible = computed(() => rows.value.filter(row => !filter.value || row.kind === filter.value))
const form = ref({})
const open = ref(false)
const loading = ref(false)
const failed = ref(false)
const busy = ref(false)

function fields({ id, kind, name, enabled, smtpHost, port, username, from, to, signed }) {
  return { id, kind, name, enabled, smtpHost, port, username, from, to, signed }
}
function edit(row) {
  form.value = row ? fields(row) : { kind: filter.value || 'wecom', enabled: true, port: 465 }
  open.value = true
}
function switchKind(kind) {
  form.value = { name: form.value.name, enabled: form.value.enabled, kind, port: 465 }
}
async function load() {
  loading.value = true
  try {
    rows.value = (await http.post('/notification/list', {})).data || []
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
async function submit(action, payload) {
  if (busy.value) return
  busy.value = true
  try {
    await http.post('/notification/' + action, payload)
    open.value = false
    if (action === 'save' && !payload.id) filter.value = ''
    ElMessage.success({ save: '渠道已保存', delete: '渠道已删除', test: '测试消息已发送' }[action])
  } catch {
    // 请求错误由统一拦截器展示。
  } finally {
    await load()
    busy.value = false
  }
}
onMounted(load)
</script>

<style scoped>
.detail { color:var(--muted); font-size:12px; margin-top:4px }
.smtp { display:grid; grid-template-columns:minmax(0,1fr) 175px; gap:12px }
.footer { display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:12px; margin-top:22px }
@media (max-width:520px) { .smtp { display:block } }
</style>
