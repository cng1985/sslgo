<template>
  <div>
    <div class="page-head">
      <div class="heading">
        <h1>运行总览</h1>
        <span v-if="summary && !error">{{ summary.runningTasks }} 个任务运行中</span>
      </div>
      <el-button :icon="Refresh" :loading="loading" @click="load">刷新</el-button>
    </div>
    <el-alert v-if="error" title="总览加载失败，请刷新重试" type="error" :closable="false" />
    <div v-else v-loading="loading">
      <div class="stats">
        <div v-for="stat in stats" :key="stat.key" class="stat">
          <el-icon :style="{ background: stat.color }"><component :is="stat.icon" /></el-icon>
          <div>{{ stat.label }}<strong>{{ summary?.[stat.key] ?? '—' }}</strong></div>
        </div>
      </div>
      <div class="overview">
        <section class="panel">
          <header>
            <h3>证书到期提醒</h3>
            <router-link v-if="auth.can('certificate:list')" to="/certificates">全部证书 <el-icon><Right /></el-icon></router-link>
          </header>
          <p class="hint">显示 30 天内到期及已过期的证书，最多 8 条</p>
          <el-table v-if="summary?.expiring?.length" :data="summary.expiring">
            <el-table-column label="证书 / 域名" min-width="155">
              <template #default="{ row }">
                <b>{{ row.name }}</b>
                <div class="mono">{{ (row.domains || []).join(', ') }}</div>
              </template>
            </el-table-column>
            <el-table-column label="到期时间" min-width="165">
              <template #default="{ row }">
                {{ fmt(row.notAfter) }}
                <div class="expire" :class="row.daysRemaining < 0 ? 'bad' : 'warn'">{{ remainText(row.daysRemaining, row.notAfter) }}</div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="104">
              <template #default="{ row }"><el-tag :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag></template>
            </el-table-column>
          </el-table>
          <el-empty v-else-if="summary" :image-size="105" description="暂无需要提醒的证书" />
        </section>
        <section v-if="shortcuts.length" class="panel shortcuts">
          <h3>快捷入口</h3>
          <router-link v-for="item in shortcuts" :key="item.path" :to="item.path">
            <el-icon><component :is="item.icon" /></el-icon>
            {{ item.label }}
            <small v-if="item.path === '/datasources' && summary">{{ summary.datasourceTotal }} 个</small>
            <el-icon><ArrowRight /></el-icon>
          </router-link>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ArrowRight, CircleCheck, Clock, DocumentCopy, Refresh, Right, Warning } from '@element-plus/icons-vue'
import http from '../api/http'
import { useAuthStore } from '../stores/auth'
import { pages } from '../navigation'
import { fmt, remainText, statusText, statusType } from '../utils'

const auth = useAuthStore()
const stats = [
  { key: 'certificateTotal', label: '证书总数', icon: DocumentCopy, color: '#397bff' },
  { key: 'deployed', label: '已部署', icon: CircleCheck, color: '#28b988' },
  { key: 'expiringSoon', label: '30 天内到期', icon: Clock, color: '#ffa929' },
  { key: 'failed', label: '失败证书', icon: Warning, color: '#f85c70' }
]
const shortcuts = computed(() => pages.filter(page =>
  ['/certificates', '/monitors', '/datasources', '/pipelines', '/tasks', '/schedules'].includes(page.path) && auth.can(page.perm)
))
const summary = ref(null)
const loading = ref(false)
const error = ref(false)

async function load() {
  loading.value = true
  error.value = false
  try {
    summary.value = (await http.post('/dashboard/summary', {})).data
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
</script>

<style scoped>
.heading { display:flex; align-items:center; gap:14px }
.heading span { font-size:13px; color:var(--muted) }
.heading span::before { content:''; display:inline-block; height:6px; width:6px; background:#4782f8; border-radius:50%; margin:0 6px 2px 0 }
.stats { display:grid; grid-template-columns:repeat(4,1fr); gap:16px; margin-bottom:20px }
.stat { display:flex; align-items:center; gap:16px; font-size:14px; color:#465675; padding:24px 20px }
.stat .el-icon { width:48px; height:48px; font-size:27px; color:white; border-radius:12px }
strong { display:block; font-size:30px; margin-top:7px; color:var(--ink); font-variant-numeric:tabular-nums }
.overview { display:flex; gap:20px }
.overview section:first-child { flex:1 }
header,header a,.shortcuts a { display:flex; align-items:center; gap:6px }
header { justify-content:space-between; margin-bottom:8px }
header h3 { margin:0 }
header a { color:var(--el-color-primary); font-size:14px }
header a:hover { text-decoration:underline }
.mono { font-size:12px; color:var(--muted) }
.shortcuts { width:29%; min-width:254px }
.shortcuts a { font-size:14px; gap:10px; padding:11px 8px; border-top:1px solid var(--line) }
.shortcuts a:hover { background:#f6f9ff; color:var(--el-color-primary) }
.shortcuts a .el-icon:first-child { width:33px; height:33px; font-size:18px; border-radius:8px; color:#2364fa; background:#e6f1ff }
.shortcuts a:nth-of-type(2) .el-icon:first-child { color:#754ceb; background:#f1ecff }
.shortcuts a:nth-of-type(3) .el-icon:first-child { color:#079970; background:#def9ef }
.shortcuts a:nth-of-type(4) .el-icon:first-child { color:#e28214; background:#fff4dc }
.shortcuts a .el-icon:last-child { color:#8392a9; margin-left:auto }
small { color:var(--muted) }
@media (max-width:1140px) {
  .stat { gap:10px; padding:18px 12px }
  .stat .el-icon { width:36px; height:36px; font-size:22px }
}
@media (max-width:850px), (min-width:961px) and (max-width:1050px) {
  .stats { grid-template-columns:1fr 1fr; gap:10px }
  .overview { flex-direction:column }
  .shortcuts { width:100% }
}
@media (max-width:440px) {
  .stat { font-size:12px; gap:8px; padding:14px 9px }
  strong { font-size:24px }
}
</style>
