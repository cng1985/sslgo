<template>
  <main class="login">
    <section class="entry">
      <Brand />
      <div class="credentials">
        <h1>登录控制台</h1>
        <p>管理 SSL 证书、自动续期与部署</p>
        <el-form label-position="top" @submit.prevent="submit">
          <el-form-item label="用户名">
            <el-input v-model="form.username" :prefix-icon="User" placeholder="请输入用户名" autocomplete="username" required />
          </el-form-item>
          <el-form-item label="密码">
            <el-input v-model="form.password" :prefix-icon="Lock" type="password" show-password placeholder="请输入密码" autocomplete="current-password" required />
          </el-form-item>
          <el-button type="primary" native-type="submit" :loading="loading">
            {{ loading ? '登录中' : '登录' }}
            <el-icon v-if="!loading"><Right /></el-icon>
          </el-button>
        </el-form>
      </div>
    </section>
    <div class="art" aria-hidden="true"></div>
  </main>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { Lock, Right, User } from '@element-plus/icons-vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import Brand from '../components/Brand.vue'

const router = useRouter()
const auth = useAuthStore()
const loading = ref(false)
const form = reactive({ username: '', password: '' })

async function submit() {
  if (loading.value) return
  loading.value = true
  try {
    await auth.login(form)
    await router.replace('/')
  } catch {
    // 请求错误由统一拦截器显示。
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login { min-height:100dvh; display:grid; grid-template-columns:44% 1fr; background:white; position:relative }
.entry { width:min(390px, 74%); margin:auto; padding:140px 0 90px; z-index:1 }
.brand { position:absolute; top:6vh; font-size:27px }
h1 { margin:0; font-size:34px; letter-spacing:.02em }
p { margin:10px 0 36px; color:var(--muted); font-size:15px }
.el-form-item { margin-bottom:23px }
:deep(.el-form-item__label) { color:var(--ink); font-weight:500; margin-bottom:9px }
:deep(.el-input__wrapper) { padding:0 16px; height:50px; font-size:15px; border-radius:9px }
:deep(.el-input__icon) { font-size:19px; color:#72839f }
.el-button { position:relative; width:100%; height:51px; margin-top:10px; font-size:17px; font-weight:600; border-radius:9px; box-shadow:0 5px 13px #2265ea25 }
.el-button > :deep(span .el-icon) { position:absolute; right:20px; font-size:21px }
.art { margin-left:-5vw; background:#bbd4ff url('../assets/shield.webp') center / cover; clip-path:polygon(14% 0,100% 0,100% 100%,0 100%) }
@media (min-aspect-ratio: 17/10) {
  .art { background-size:100% 110% }
}
@media (max-width:820px) {
  .login { display:flex; flex-direction:column-reverse; justify-content:flex-end }
  .art { margin:0; height:clamp(155px,30dvh,290px); clip-path:none; background-position:50% 25%; background-size:cover }
  .entry { margin:0 auto; width:min(390px,86%); padding:30px 0 48px }
  .brand { position:static; font-size:20px; margin-bottom:24px }
  h1 { font-size:27px }
  p { margin:6px 0 24px }
}
</style>
