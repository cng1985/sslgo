<template>
  <div>
    <div class="page-head">
      <div><h1>服务器管理</h1><p>使用 SSH 专用密钥部署到远程 Nginx。接收端须预先配置站点和证书目录。</p></div>
      <el-button type="primary" @click="edit()">添加服务器</el-button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <el-input v-model.trim="keyword" placeholder="名称、站点或 IP" clearable style="width:230px" />
        <el-button @click="load">刷新</el-button>
      </div>
      <RecordTable :loading="busy" :rows="filtered" :columns="columns" empty-text="尚无匹配的服务器">
        <template #host="{ row }">{{ row.user }}@{{ row.host }} · {{ row.port }}</template>
        <template #lastResult="{ row }">{{ row.lastResult || '未验证' }}</template>
        <template #actions="{ row }">
          <el-button link type="primary" @click="run('test', row)">测试</el-button>
          <el-button link type="primary" @click="choose(row)">部署</el-button>
          <el-button link @click="edit(row)">编辑</el-button>
          <el-button link type="danger" @click="run('delete', row)">删除</el-button>
        </template>
      </RecordTable>
    </section>
    <el-dialog v-model="open" :title="form.id ? '编辑服务器' : '添加服务器'" width="min(520px,94vw)" @closed="form={}">
      <el-form label-position="top">
        <el-form-item label="服务器名称"><el-input v-model.trim="form.name" /></el-form-item>
        <el-form-item label="公网 IP"><el-input v-model.trim="form.host" /></el-form-item>
        <el-form-item label="SSH 端口"><el-input-number v-model="form.port" :min="1" :max="65535" /></el-form-item>
        <el-form-item label="SSH 用户"><el-input v-model.trim="form.user" /></el-form-item>
        <el-form-item label="站点域名"><el-input v-model.trim="form.site" placeholder="www.example.com" /></el-form-item>
        <el-form-item label="SSH 主机指纹"><el-input v-model.trim="form.fingerprint" placeholder="SHA256:… 请从目标机控制台核对" /></el-form-item>
        <el-form-item label="专用 SSH 私钥"><el-input type="textarea" :rows="3" v-model="form.privateKey" placeholder="仅用于部署。连接信息未变时可留空沿用原密钥" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="open=false">取消</el-button><el-button type="primary" :loading="busy" @click="save">保存</el-button></template>
    </el-dialog>
    <el-dialog v-model="deployOpen" title="部署到远程 Nginx" width="min(490px,94vw)">
      <p>将证书及私钥发送至 {{ target.host }}，重载后验证 {{ target.site }}。请核对目标主机。</p>
      <el-select v-model="certificateId" filterable placeholder="选择已签发或导入的证书">
        <el-option v-for="item in certs" :key="item.id" :label="item.name + ' · ' + item.domains.join(' ')" :value="item.id" />
      </el-select>
      <template #footer><el-button @click="deployOpen=false">取消</el-button><el-button type="primary" :disabled="!certificateId" :loading="busy" @click="run('deploy', target)">确认部署</el-button></template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import http from '../api/http'

import RecordTable from '../components/RecordTable.vue'

const columns = [
  { key: 'name', label: '服务器' }, { key: 'host', label: 'SSH 连接' }, { key: 'site', label: '站点' },
  { key: 'lastResult', label: '最近结果' }, { key: 'actions', label: '操作' }
]
const keyword = ref('')
const rows = ref([])
const form = ref({})
const open = ref(false)
const busy = ref(false)
const certs = ref([])
const target = ref({})
const certificateId = ref()
const deployOpen = ref(false)
const filtered = computed(() => rows.value.filter(row => [row.name, row.host, row.site].some(v => v.includes(keyword.value))))
async function load() {
  rows.value = (await http.post('/remote/list', {})).data || []
}
onMounted(load)
function edit(row = { port: 22 }) {
  const { id, name, host, user, site, fingerprint, port } = row
  form.value = { id, name, host, user, site, fingerprint, port }
  open.value = true
}
async function save() {
  busy.value = true
  try {
    await http.post('/remote/save', form.value)
    open.value = false
    await load()
  } finally { busy.value = false }
}
async function choose(row) {
  const items = []
  for (let page = 1; ; page++) {
    const body = await http.post('/certificate/list', { page, size: 100 })
    items.push(...body.data.filter(c => c.lastIssuedAt && Date.parse(c.notAfter) > Date.now()))
    if (page * 100 >= body.total || !body.data.length) break
  }
  target.value = row
  certs.value = items
  certificateId.value = undefined
  deployOpen.value = true
}
async function run(action, row) {
  if (action === 'delete' && !await ElMessageBox.confirm('删除该服务器及保存的 SSH 密钥？', '删除服务器').catch(() => false)) return
  busy.value = true
  try {
    const body = await http.post('/remote/' + action, { id: row.id, certificateId: action === 'deploy' ? certificateId.value : undefined }, { timeout: 60000 })
    ElMessage.success(body.data)
    deployOpen.value = false
  } finally {
    busy.value = false
    await load()
  }
}
</script>
