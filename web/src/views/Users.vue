<template>
  <div>
    <div class="page-head">
      <div>
        <h1>用户管理</h1>
        <p>用户属于当前登录租户。角色决定能否签发证书和重启 Nginx。</p>
      </div>
      <el-button v-if="auth.can('user:create')" type="primary" @click="openCreate">新建用户</el-button>
    </div>
    <div class="panel">
      <RecordTable :rows="rows" :columns="columns" :loading="loading" empty-text="暂无用户">
        <template #roles="{ row }">{{ row.roles.map(item => item.name).join('、') || '—' }}</template>
        <template #status="{ row }"><el-tag :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag></template>
        <template #actions="{ row }">
          <el-button v-if="row.roles.every(item => assignable.some(r => r.id === item.id))" link type="primary" @click="editRoles(row)">分配角色</el-button>
          <span v-else>—</span>
        </template>
      </RecordTable>
      <div class="pager"><el-pagination background layout="total, prev, pager, next" :total="total" :page-size="size" :current-page="page" @current-change="load" /></div>
    </div>
    <el-dialog v-model="open" title="新建用户" width="min(460px,94vw)" @closed="form.password = ''">
      <el-form label-position="top">
        <el-form-item label="用户名"><el-input v-model="form.username" /></el-form-item>
        <el-form-item label="显示名"><el-input v-model="form.displayName" /></el-form-item>
        <el-form-item label="密码"><el-input v-model="form.password" type="password" show-password /></el-form-item>
        <el-form-item v-if="canAssign" label="角色">
          <el-select v-model="form.roleIds" multiple filterable style="width: 100%">
            <el-option v-for="role in assignable" :key="role.id" :label="role.name" :value="role.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="open = false">取消</el-button>
        <el-button type="primary" @click="create">创建</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="roleOpen" :title="'分配角色 · ' + currentName" width="min(520px,94vw)">
      <el-select v-model="roleIds" multiple filterable style="width: 100%">
        <el-option v-for="role in assignable" :key="role.id" :label="role.name" :value="role.id" />
      </el-select>
      <p v-if="!preview.length" class="hint">当前选择不提供任何业务权限。</p>
      <details v-else class="preview">
        <summary>合并后的有效权限（{{ preview.length }}）</summary>
        <el-tag v-for="item in preview" :key="item.id" size="small">{{ item.name }}</el-tag>
      </details>
      <template #footer>
        <el-button @click="roleOpen = false">取消</el-button>
        <el-button type="primary" @click="saveRoles">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../api/http'
import { useAuthStore } from '../stores/auth'
import { statusText, statusType } from '../utils'

import RecordTable from '../components/RecordTable.vue'
import { allRoles, canManage, effectivePermissions } from '../rbac'
import { usePagedList } from '../usePagedList'
import { useRouter } from 'vue-router'

const router = useRouter()
const auth = useAuthStore()
const { rows, page, total, size, loading, load } = usePagedList('/user/list', () => ({ filters: {} }))
const canAssign = computed(() => auth.can('user:assignRole') && auth.can('role:list'))
const columns = computed(() => [
  { key: 'username', label: '用户名' }, { key: 'displayName', label: '显示名' },
  { key: 'roles', label: '角色' }, { key: 'status', label: '状态' },
  ...(canAssign.value ? [{ key: 'actions', label: '操作' }] : [])
])
const roles = ref([])
const open = ref(false)
const roleOpen = ref(false)
const roleIds = ref([])
const currentUser = ref(0)
const currentName = ref('')
const form = reactive({ username: '', displayName: '', password: '', roleIds: [] })

const assignable = computed(() => roles.value.filter(role => canManage(auth.profile, role)))
const preview = computed(() => effectivePermissions(roles.value, roleIds.value))

function openCreate() {
  Object.assign(form, { username: '', displayName: '', password: '', roleIds: [] })
  open.value = true
}

async function create() {
  await http.post('/user/create', form)
  open.value = false
  ElMessage.success('用户已创建')
  load()
}

function editRoles(row) {
  currentUser.value = row.id
  currentName.value = row.username
  roleIds.value = row.roles.map((item) => item.id)
  roleOpen.value = true
}

async function saveRoles() {
  await http.post('/user/assignRole', { userId: currentUser.value, roleIds: roleIds.value })
  roleOpen.value = false
  ElMessage.success('角色分配已更新')
  if (auth.profile.user.id === currentUser.value) {
    await auth.loadProfile()
    if (!auth.can('user:list')) return router.replace('/')
  }
  if (canAssign.value) roles.value = await allRoles(http)
  await load()
}

onMounted(async () => { if (canAssign.value) roles.value = await allRoles(http) })
</script>
<style scoped>
.preview { margin-top:18px; max-height:36vh; overflow:auto }
summary { cursor:pointer; color:var(--el-color-primary); margin-bottom:10px }
.preview .el-tag { margin:0 6px 6px 0 }
</style>
