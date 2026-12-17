<template>
  <div v-loading="loading" class="records">
    <table>
      <thead><tr><th v-for="column in columns" :key="column.key" scope="col">{{ column.label }}</th></tr></thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id">
          <td v-for="column in columns" :key="column.key" :class="column.key">
            <span class="mobile-label" aria-hidden="true">{{ column.label }}</span>
            <div><slot :name="column.key" :row="row">{{ row[column.key] || '—' }}</slot></div>
          </td>
        </tr>
      </tbody>
    </table>
    <el-empty v-if="!loading && !rows.length" :image-size="85" :description="emptyText" />
  </div>
</template>

<script setup>
defineProps({
  columns: { type: Array, required: true },
  rows: { type: Array, required: true },
  loading: Boolean,
  emptyText: String
})
</script>

<style scoped>
.records { container-type:inline-size; min-height:145px }
table { width:100%; border-spacing:0; font-size:14px; color:var(--el-text-color-regular); text-align:left; line-height:1.55 }
th { color:#41516c; background:#f4f7fc; white-space:nowrap }
th,td { padding:14px 10px; border-bottom:1px solid var(--line) }
td { overflow-wrap:anywhere }
tbody tr:hover { background:#f8faff }
.actions,.createdAt,.checkedAt,.notAfter,.strategy,.success { white-space:nowrap }
.mobile-label { display:none }
@container (max-width:940px) {
  table,tbody,tr { display:block }
  thead { position:absolute; clip-path:inset(100%); width:1px; overflow:hidden }
  tr { padding:12px 0; border-top:1px solid var(--line) }
  td { display:grid; grid-template-columns:88px minmax(0,1fr); gap:8px; padding:5px 0; border:0; white-space:normal }
  .mobile-label { display:block; color:var(--muted); font-size:13px }
  .actions { display:block }
  .actions .mobile-label { display:none }
  .actions div { display:flex; justify-content:space-between; flex-wrap:wrap }
  .actions :deep(button) { min-height:34px }
}
</style>
