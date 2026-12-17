<template>
  <div>
    <div class="page-head">
      <div><h1>{{ delivery ? '发送记录' : '操作审计' }}</h1>
        <p>{{ delivery ? '按渠道查看每次通知尝试的结果，包括测试消息和重试。' : '查看当前租户的管理操作、证书下载和权限拒绝记录。' }}</p>
      </div>
      <el-button :icon="Refresh" @click="load()">刷新</el-button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <el-input v-model.trim="keyword" :placeholder="delivery ? '渠道、事件或目标' : '用户、操作、编号或 IP'" clearable style="width:230px" @keyup.enter="load(1)" @clear="load(1)" />
        <el-select v-model="result" placeholder="全部结果" clearable style="width:140px" @change="load(1)">
          <el-option label="成功" value="ok" /><el-option label="失败" value="failed" />
        </el-select>
        <el-button type="primary" plain @click="load(1)">查询</el-button>
      </div>
      <el-alert v-if="failed" type="error" title="日志加载失败，请刷新重试" :closable="false" />
      <RecordTable :loading="loading" :rows="rows" :columns="columns" empty-text="暂无符合条件的记录">
        <template #createdAt="{ row }">{{ fmt(row.createdAt) }}</template>
        <template #success="{ row }"><el-tag :type="row.success ? 'success' : 'danger'">{{ row.success ? '成功' : '失败' }}</el-tag></template>
      </RecordTable>
      <div class="pager"><el-pagination background layout="total, prev, pager, next" :total="total" :page-size="size" :current-page="page" @current-change="load" /></div>
    </section>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import { fmt } from '../utils'
import RecordTable from '../components/RecordTable.vue'
import { usePagedList } from '../usePagedList'

const { delivery } = defineProps({ delivery: Boolean })
const columns = [
  { key: 'createdAt', label: '时间' },
  { key: 'actor', label: delivery ? '通知渠道' : '操作人' },
  { key: 'action', label: delivery ? '事件' : '操作' },
  { key: 'target', label: delivery ? '目标' : '对象编号' },
  { key: 'success', label: '结果' },
  delivery ? { key: 'detail', label: '发送详情' } : { key: 'ip', label: '来源 IP' }
]
const keyword = ref('')
const result = ref('')
const { page, size, total, rows, loading, failed, load } = usePagedList(delivery ? '/delivery/list' : '/audit/list', () => ({
  keyword: keyword.value, success: result.value ? result.value === 'ok' : undefined
}))
</script>
