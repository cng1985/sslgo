<template>
  <div>
    <div class="page-head">
      <div>
        <h1>HTTPS 证书监控</h1>
        <p>检查公网域名在 443 端口提供的证书。可在「系统管理 → 通知渠道」配置告警和恢复通知。</p>
      </div>
      <el-button v-if="canManage" :disabled="busy" type="primary" :icon="Plus" @click="edit()">新增监控</el-button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <el-input v-model="keyword" clearable placeholder="搜索域名" aria-label="搜索域名" style="width:220px" @keyup.enter="search" @clear="search" />
        <el-select v-model="status" clearable placeholder="全部状态" aria-label="监控状态" style="width:145px" @change="search">
          <el-option v-for="(item, key) in states" :key="key" :label="item.label" :value="key" />
        </el-select>
        <el-button type="primary" plain @click="search">查询</el-button>
        <el-button :icon="Refresh" @click="load()">刷新</el-button>
      </div>
      <el-alert v-if="failed" type="error" title="监控列表刷新失败，请重试" :closable="false" />
      <RecordTable :loading="loading" :rows="rows" :columns="columns" empty-text="暂无符合条件的监控">
        <template #host="{ row }">
          <strong class="mono">{{ row.host }}</strong>
          <div v-if="row.issuer" class="detail">{{ row.issuer }}</div>
        </template>
        <template #status="{ row }">
          <el-tag :type="states[row.status]?.type">{{ states[row.status]?.label || row.status }}</el-tag>
          <div v-if="row.message" class="detail">{{ row.message }}</div>
        </template>
        <template #notAfter="{ row }">
          {{ fmt(row.notAfter) }}
          <div v-if="row.notAfter" class="detail">{{ remainText(null, row.notAfter) }}</div>
        </template>
        <template #strategy="{ row }">
          每 {{ row.intervalMinutes }} 分钟
          <div class="detail">提前 {{ row.warnDays }} 天提醒</div>
        </template>
        <template #checkedAt="{ row }">
          {{ fmt(row.checkedAt) }}
          <div v-if="row.enabled" class="detail">下次 {{ fmt(row.nextCheck) }}</div>
        </template>
        <template #actions="{ row }">
          <el-button v-if="auth.can('monitor:check')" type="primary" link :disabled="!row.enabled || busy" @click="check(row)">立即检查</el-button>
          <template v-if="canManage">
            <el-button link type="primary" :disabled="busy" @click="edit(row)">编辑</el-button>
            <el-button link :disabled="busy" @click="save({ ...settings(row), enabled: !row.enabled })">{{ row.enabled ? '暂停' : '启用' }}</el-button>
            <el-popconfirm :title="'删除 ' + row.host + ' 的监控？'" width="240" @confirm="remove(row)">
              <template #reference><el-button link type="danger" :disabled="busy">删除</el-button></template>
            </el-popconfirm>
          </template>
        </template>
      </RecordTable>
      <div class="pager"><el-pagination background layout="total, prev, pager, next" :total="total" :page-size="size" :current-page="page" @current-change="load" /></div>
    </section>
    <el-dialog v-model="open" width="460px" :title="form.id ? '编辑监控' : '新增监控'">
      <el-form label-position="top" @submit.prevent="save(form)">
        <el-form-item label="公网域名">
          <el-input v-model.trim="form.host" required placeholder="www.example.com" maxlength="253" />
        </el-form-item>
        <el-form-item label="检查间隔（分钟）">
          <el-input-number v-model="form.intervalMinutes" :precision="0" :min="5" :max="1440" />
        </el-form-item>
        <el-form-item label="提前提醒（天）">
          <el-input-number v-model="form.warnDays" :precision="0" :min="1" :max="365" />
        </el-form-item>
        <el-switch v-model="form.enabled" active-text="启用自动检查" />
        <div class="actions">
          <el-button @click="open = false">取消</el-button>
          <el-button type="primary" native-type="submit" :loading="busy">保存</el-button>
        </div>
      </el-form>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Plus, Refresh } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import http from '../api/http'
import { useAuthStore } from '../stores/auth'
import { fmt, remainText } from '../utils'
import RecordTable from '../components/RecordTable.vue'
import { usePagedList } from '../usePagedList'

const auth = useAuthStore()
const canManage = computed(() => auth.can('monitor:manage'))
const columns = computed(() => {
  const items = [
    { key: 'host', label: '域名 / 签发机构' },
    { key: 'status', label: '检查结果' },
    { key: 'notAfter', label: '到期时间' },
    { key: 'strategy', label: '检查策略' },
    { key: 'checkedAt', label: '上次检查' }
  ]
  if (canManage.value || auth.can('monitor:check')) items.push({ key: 'actions', label: '操作' })
  return items
})
const states = {
  pending: { label: '待检查', type: 'info' },
  healthy: { label: '正常', type: 'success' },
  warning: { label: '即将到期', type: 'warning' },
  expired: { label: '已过期', type: 'danger' },
  error: { label: '检查失败', type: 'danger' },
  disabled: { label: '已暂停', type: 'info' }
}
const keyword = ref('')
const status = ref('')
const filters = ref({})
const { page, size, total, rows, loading, failed, load } = usePagedList('/monitor/list', () => filters.value, 15000)
const open = ref(false)
const busy = ref(false)
const form = ref({})

function search() {
  filters.value = { keyword: keyword.value, status: status.value }
  load(1)
}
function settings({ id, host, warnDays, intervalMinutes, enabled }) {
  return { id, host, warnDays, intervalMinutes, enabled }
}
function edit(row) {
  form.value = row ? settings(row) : { host: '', warnDays: 30, intervalMinutes: 60, enabled: true }
  open.value = true
}
async function run(action, payload) {
  if (busy.value) return
  busy.value = true
  try {
    const { data } = await http.post('/monitor/' + action, payload)
    open.value = false
    if (action === 'check') {
      ElMessage({ type: data.status === 'healthy' ? 'success' : 'warning', message: data.message || states[data.status].label })
    } else {
      ElMessage.success(action === 'save' ? '监控已保存' : '监控已删除')
    }
    await load(action === 'save' && !payload.id ? 1 : page.value)
  } catch {
    // API errors are displayed by the shared interceptor.
  } finally {
    busy.value = false
  }
}
const save = payload => run('save', payload)
const check = row => run('check', { id: row.id })
const remove = row => run('delete', { id: row.id })
</script>

<style scoped>
.detail { font-size:12px; color:var(--muted); margin-top:4px; line-height:1.5 }
.actions { display:flex; justify-content:flex-end; margin-top:22px }
.el-button + .el-button { margin-left:6px }
</style>
