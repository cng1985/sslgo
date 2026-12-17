<template>
  <div>
    <div class="page-head">
      <div>
        <h1>登录日志</h1>
        <p>查看当前租户已知账号的登录成功和失败记录。时间按浏览器所在时区显示。</p>
      </div>
      <el-button :icon="Refresh" @click="load()">刷新</el-button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <el-input v-model.trim="username" placeholder="用户名" aria-label="用户名" clearable style="width:180px" @keyup.enter="search" @clear="search" />
        <el-select v-model="result" clearable placeholder="全部结果" aria-label="登录结果" style="width:135px" @change="search">
          <el-option label="成功" value="success" />
          <el-option label="失败" value="failure" />
        </el-select>
        <el-date-picker v-model="from" type="date" placeholder="开始日期" aria-label="开始日期" style="width:155px" />
        <el-date-picker v-model="until" type="date" placeholder="结束日期" aria-label="结束日期" style="width:155px" />
        <el-button type="primary" plain @click="search">查询</el-button>
        <el-button @click="reset">重置</el-button>
      </div>
      <el-alert v-if="failed" type="error" title="日志加载失败，请刷新重试" :closable="false" />
      <RecordTable :loading="loading" :rows="rows" :columns="columns" empty-text="暂无符合条件的登录记录">
        <template #createdAt="{ row }">{{ fmt(row.createdAt) }}:{{ String(new Date(row.createdAt).getSeconds()).padStart(2, '0') }}</template>
        <template #success="{ row }">
          <el-tag :type="row.success ? 'success' : 'danger'">{{ row.success ? '成功' : '失败' }}</el-tag>
        </template>
        <template #userAgent="{ row }">
          <el-tooltip :content="row.userAgent" placement="top" :disabled="!row.userAgent">
            <div class="agent" tabindex="0">{{ row.userAgent || '—' }}</div>
          </el-tooltip>
        </template>
      </RecordTable>
      <div class="pager"><el-pagination background layout="total, prev, pager, next" :total="total" :page-size="size" :current-page="page" @current-change="load" /></div>
    </section>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { fmt } from '../utils'
import RecordTable from '../components/RecordTable.vue'
import { usePagedList } from '../usePagedList'

const columns = [
  { key: 'createdAt', label: '登录时间' },
  { key: 'username', label: '用户名' },
  { key: 'success', label: '登录结果' },
  { key: 'reason', label: '失败原因' },
  { key: 'ip', label: '来源 IP' },
  { key: 'userAgent', label: '客户端' }
]
const username = ref('')
const result = ref('')
const from = ref(null)
const until = ref(null)
const filters = ref({})
const { page, size, total, rows, loading, failed, load } = usePagedList('/loginLog/list', () => filters.value)

function search() {
  if (from.value && until.value && from.value > until.value) return ElMessage.warning('开始日期不能晚于结束日期')
  const end = until.value && new Date(until.value)
  if (end) end.setDate(end.getDate() + 1)
  filters.value = {
    username: username.value,
    success: result.value ? result.value === 'success' : undefined,
    from: from.value,
    until: end
  }
  load(1)
}
function reset() {
  username.value = result.value = ''
  from.value = until.value = null
  search()
}
</script>

<style scoped>
.agent { max-width:280px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
</style>
