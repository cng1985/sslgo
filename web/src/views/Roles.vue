<template>
  <div>
    <div class="page-head">
      <div><h1>角色权限</h1><p>按业务模块设置操作权限。用户同时拥有多个角色时，权限合并生效。</p></div>
      <el-button v-if="auth.can('role:create')" type="primary" :icon="Plus" @click="edit()">新建角色</el-button>
    </div>
    <div class="role-layout" v-loading="busy">
      <section class="panel sidebar">
        <el-input v-model.trim="search" clearable placeholder="搜索名称或编码" :prefix-icon="Search" />
        <div class="choices">
          <button v-for="row in visible" :key="row.id" class="choice" :aria-pressed="current?.id === row.id" @click="select(row)">
            <span>{{ row.name }}<small>{{ row.code }}</small></span>
            <el-tag v-if="row.builtIn" size="small" type="info">内置</el-tag>
            <b>{{ row.permissions.length }}</b>
          </button>
          <el-empty v-if="!visible.length" description="没有匹配的角色" :image-size="56" />
        </div>
      </section>
      <section v-if="current" class="panel matrix">
        <div class="line">
          <div><h2>{{ current.name }}</h2><small>{{ current.description || current.code }}</small></div>
          <div>
            <el-button v-if="manageable && auth.can('role:update')" link type="primary" @click="edit(current)">编辑</el-button>
            <el-button v-if="manageable && !current.builtIn && auth.can('role:delete')" link type="danger" @click="remove">删除</el-button>
          </div>
        </div>
        <div class="line controls">
          <el-input v-model.trim="filter" :prefix-icon="Search" clearable placeholder="查找模块、权限或操作码" />
          <span>已选 {{ checked.length }} 项权限</span>
          <el-button v-if="editable" type="primary" :disabled="!dirty" @click="grant">保存授权</el-button>
        </div>
        <p v-if="current.code === 'admin'" class="hint">管理员始终拥有本租户的全部权限。</p>
        <p v-else-if="editable" class="hint">勾选对应的查看权限以显示菜单。修改会影响已分配此角色的所有用户。</p>
        <p v-else class="hint">当前仅展示此角色的权限。</p>
        <article v-for="[resource, items] in groups" :key="resource">
          <div class="line">
            <strong>{{ labels[resource] || resource }}</strong>
            <el-button v-if="editable && items.some(allowed)" link type="primary" @click="toggle(items)">{{ complete(items) ? '取消全选' : '全选' }}</el-button>
          </div>
          <el-checkbox-group v-model="checked" :disabled="!editable">
            <el-checkbox v-for="item in items" :key="item.id" :value="item.id" :disabled="!allowed(item)" :title="keyOf(item)">{{ item.name }}</el-checkbox>
          </el-checkbox-group>
        </article>
        <el-empty v-if="!groups.length" description="暂无匹配权限" :image-size="68" />
      </section>
    </div>
    <el-dialog v-model="open" :title="form.id ? '编辑角色' : '新建角色'" width="min(460px,94vw)">
      <el-form label-position="top" @submit.prevent="save">
        <el-form-item label="角色名称" required><el-input v-model.trim="form.name" maxlength="64" placeholder="例如：证书审计员" /></el-form-item>
        <el-form-item label="角色编码" required><el-input v-model.trim="form.code" maxlength="32" :disabled="!!form.id" placeholder="字母开头，3 至 32 位，例如 cert_auditor" /></el-form-item>
        <el-form-item label="说明"><el-input v-model.trim="form.description" type="textarea" maxlength="255" :rows="3" /></el-form-item>
        <p v-if="!form.id" class="hint">新角色初始无权限，创建后请勾选权限并保存授权。</p>
      </el-form>
      <template #footer><el-button @click="open=false">取消</el-button><el-button type="primary" :loading="busy" :disabled="!form.name || !form.code" @click="save">{{ form.id ? '保存' : '创建' }}</el-button></template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Search } from '@element-plus/icons-vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import http from '../api/http'
import { useAuthStore } from '../stores/auth'
import { allRoles, canManage } from '../rbac'

const labels = { certificate: '证书管理', datasource: '数据源', etlJob: '签发流水线', task: '任务记录', schedule: '定时调度', monitor: 'HTTPS 监控', notification: '通知渠道', delivery: '发送记录', loginLog: '登录日志', audit: '操作审计', user: '用户管理', role: '角色权限', dashboard: '运行总览', remote: '服务器管理', query: '通用查询', system: '系统' }
const auth = useAuthStore()
const router = useRouter()
const rows = ref([])
const permissions = ref([])
const current = ref(null)
const checked = ref([])
const busy = ref(false)
const open = ref(false)
const form = ref({})
const search = ref('')
const filter = ref('')
const visible = computed(() => rows.value.filter(r => (r.name + ' ' + r.code).toLowerCase().includes(search.value.toLowerCase())))
const manageable = computed(() => current.value && canManage(auth.profile, current.value))
const editable = computed(() => manageable.value && current.value.code !== 'admin' && auth.can('role:grant') && auth.can('role:permissionList'))
const dirty = computed(() => current.value && (checked.value.length !== current.value.permissions.length || current.value.permissions.some(p => !checked.value.includes(p.id))))
const keyOf = item => item.resource + ':' + item.action
const allowed = item => auth.can(keyOf(item))
const groups = computed(() => {
  const result = new Map()
  const items = auth.can('role:permissionList') ? permissions.value : current.value.permissions
  for (const p of items) {
    if (!(labels[p.resource] + p.name + keyOf(p)).toLowerCase().includes(filter.value.toLowerCase())) continue
    if (!result.has(p.resource)) result.set(p.resource, [])
    result.get(p.resource).push(p)
  }
  return [...result]
})
const complete = items => items.filter(allowed).every(p => checked.value.includes(p.id))
function toggle(items) {
  const ids = items.filter(allowed).map(p => p.id)
  checked.value = complete(items) ? checked.value.filter(id => !ids.includes(id)) : [...new Set([...checked.value, ...ids])]
}
async function discard() {
  return !dirty.value || !!await ElMessageBox.confirm('有尚未保存的授权，确认放弃？', '放弃更改').catch(() => false)
}
onBeforeRouteLeave(() => !auth.token || discard())

function activate(row) {
  current.value = row
  checked.value = (row?.permissions || []).map(p => p.id)
  filter.value = ''
}
async function select(row) {
  if (row.id !== current.value?.id && await discard()) activate(row)
}
async function load(id) {
  rows.value = await allRoles(http)
  if (auth.can('role:permissionList')) permissions.value = (await http.post('/role/permissionList', {})).data || []
  activate(rows.value.find(r => r.id === id) || rows.value[0])
}
async function edit(row) {
  if (!await discard()) return
  if (dirty.value) activate(current.value)
  form.value = row ? { id: row.id, code: row.code, name: row.name, description: row.description } : {}
  open.value = true
}
async function save() {
  const { id, name, code, description } = form.value
  if (!name || !code || busy.value) return
  busy.value = true
  try {
    const body = id ? await http.post('/role/update', { id, name, description }) : await http.post('/role/create', { code, name, description })
    open.value = false
    search.value = ''
    await load(body.data.id)
    ElMessage.success(id ? '角色已更新' : '角色已创建')
  } finally { busy.value = false }
}
async function remove() {
  if (!await ElMessageBox.confirm('确认删除角色「' + current.value.name + '」及其授权？', '删除角色', { type: 'warning' }).catch(() => false)) return
  await http.post('/role/delete', { id: current.value.id })
  await load()
  ElMessage.success('角色已删除')
}
async function grant() {
  busy.value = true
  try {
    const { data } = await http.post('/role/grant', { roleId: current.value.id, permissionIds: checked.value })
    activate(data)
    await auth.loadProfile()
    if (!auth.can('role:list')) await router.replace('/')
    else await load(data.id)
    ElMessage.success('授权已更新')
  } finally { busy.value = false }
}
onMounted(() => load())
</script>

<style scoped>
.role-layout { display:grid; grid-template-columns:minmax(230px,27%) minmax(0,1fr); gap:18px; align-items:start }
.sidebar,.matrix { min-width:0 }
.choices { margin-top:12px; max-height:62vh; overflow:auto }
.choice { border:1px solid transparent; display:flex; align-items:center; gap:10px; width:100%; padding:12px; text-align:left; background:transparent; border-radius:9px; color:#263958; cursor:pointer; font:inherit }
.choice span:first-child { flex:1; overflow-wrap:anywhere }
.choice:hover { background:#f6f8fc }
.choice[aria-pressed=true] { background:#eff5ff; color:#215ad5; border-color:#d4e4ff }
.line { display:flex; gap:12px; justify-content:space-between; align-items:center; flex-wrap:wrap; overflow-wrap:anywhere }
h2 { margin:0; font-size:19px }
small { display:block; color:var(--muted); margin-top:5px }
.controls { margin:18px 0 10px; font-size:13px; color:var(--muted) }
.controls .el-input { max-width:260px }
article { border-top:1px solid var(--line); padding:13px 0; font-size:14px }
.el-checkbox-group { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(205px,100%),1fr)); margin-top:5px }
.el-checkbox { margin:0; min-height:32px; height:auto; white-space:normal }
@media(max-width:850px){ .role-layout { grid-template-columns:minmax(0,1fr) } .choices { max-height:290px } }
</style>
