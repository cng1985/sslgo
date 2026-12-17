<template>
  <el-dialog v-model="open" :title="form.id ? '导入新版本' : '导入证书'" width="min(540px,94vw)" destroy-on-close @closed="form = {}">
    <el-form label-position="top">
      <el-form-item v-if="!form.id" label="证书名称"><el-input v-model.trim="form.name" maxlength="120" /></el-form-item>
      <p v-else>仅允许替换域名一致的证书。导入成功后需单独部署。</p>
      <el-form-item label="文件格式">
        <el-radio-group v-model="form.format" @change="clearMaterial">
          <el-radio-button value="pem">PEM / CRT</el-radio-button>
          <el-radio-button value="pfx">PFX / P12</el-radio-button>
          <el-radio-button value="zip">ZIP</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <template v-if="form.format === 'pem'">
        <el-form-item label="证书及证书链"><input type="file" accept=".pem,.crt,.cer" @change="read($event,'certPem')" />
          <el-input v-model="form.certPem" type="textarea" :rows="3" placeholder="也可粘贴 PEM 证书" /></el-form-item>
        <el-form-item label="私钥"><input type="file" accept=".key,.pem" @change="read($event,'keyPem')" />
          <el-input v-model="form.keyPem" type="textarea" :rows="3" placeholder="也可粘贴未加密的 PEM 私钥" /></el-form-item>
      </template>
      <el-form-item v-else :key="form.format" label="证书包（最大 2 MiB）"><input type="file" :accept="form.format==='zip'?'.zip':'.pfx,.p12'" @change="read($event,'content')" /></el-form-item>
      <el-form-item v-if="form.format==='pfx'" label="证书包密码"><el-input v-model="form.password" type="password" autocomplete="new-password" /></el-form-item>
      <el-form-item v-if="!form.id" label="本机 Nginx（可选）">
        <el-select v-model="form.nginxDataSourceId" clearable placeholder="仅导入，不自动部署">
          <el-option v-for="item in sources" :key="item.id" :value="item.id" :label="item.name" />
        </el-select>
      </el-form-item>
    </el-form>
    <template #footer><el-button @click="open=false">取消</el-button><el-button type="primary" :loading="busy" @click="submit">确认导入</el-button></template>
  </el-dialog>
</template>
<script setup>
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../api/http'
defineProps({ sources: Array })
const emit = defineEmits(['saved'])
const open = ref(false)
const form = ref({})
const busy = ref(false)
function show(id = 0) {
  form.value = { id, format: 'pem' }
  open.value = true
}
defineExpose({ show })
function clearMaterial() {
  Object.assign(form.value, { certPem: '', keyPem: '', content: '', password: '' })
}
async function read(event, field) {
  const file = event.target.files[0]
  const target = form.value
  target[field] = ''
  if (!file) return
  if (file.size > 2097152) return ElMessage.warning('单个文件不能超过 2 MiB')
  if (field !== 'content') target[field] = await file.text()
  else {
    const reader = new FileReader()
    reader.onload = () => { target.content = reader.result.split(',')[1] }
    reader.readAsDataURL(file)
  }
}
async function submit() {
  busy.value = true
  try {
    await http.post('/certificate/import', form.value)
    open.value = false
    ElMessage.success('证书已导入')
    emit('saved')
  } finally { busy.value = false }
}
</script>
