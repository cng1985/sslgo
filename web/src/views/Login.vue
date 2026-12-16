<template>
  <main class="login">
    <section class="art">
      <div class="pitch">
        <h2>让 SSL 证书<span>自动续期</span></h2>
        <p>集中申请和管理证书，续期后自动部署到 Nginx。</p>
      </div>
      <img src="../assets/shield.webp" alt="" />
    </section>
    <section class="entry">
      <Brand />
      <div class="credentials">
        <h1>登录控制台</h1>
        <p>使用你的账号登录证枢</p>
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
.login { min-height:100dvh; display:grid; grid-template-columns:1fr 44%; background:white; position:relative }
.entry { width:min(390px, 74%); margin:auto; padding:140px 0 90px; z-index:1 }
.brand { position:absolute; top:6vh; font-size:27px }
h1 { margin:0; font-size:34px; letter-spacing:.02em }
.credentials p { margin:10px 0 36px; color:var(--muted); font-size:15px }
.el-form-item { margin-bottom:23px }
:deep(.el-form-item__label) { color:var(--ink); font-weight:500; margin-bottom:9px }
:deep(.el-input__wrapper) { padding:0 16px; height:50px; font-size:15px; border-radius:9px }
:deep(.el-input__icon) { font-size:19px; color:#72839f }
.el-button { position:relative; width:100%; height:51px; margin-top:10px; font-size:17px; font-weight:600; border-radius:9px; box-shadow:0 5px 13px #2265ea25 }
.el-button > :deep(span .el-icon) { position:absolute; right:20px; font-size:21px }
.art {
  margin-right:-5vw;
  padding:5vh 5vw 0 0;
  display:flex;
  flex-direction:column;
  align-items:center;
  justify-content:center;
  text-align:center;
  background:linear-gradient(145deg,#edf8ff 0%,#d6e8ff 42%,#a9c4ff 78%,#91b0fb);
  clip-path:polygon(0 0,86% 0,100% 100%,0 100%);
}
.pitch h2 { margin:0; color:#102e67; font-size:clamp(30px,3.1vw,54px); letter-spacing:.02em }
.pitch span { color:#155dea }
.pitch p { margin:16px 0 0; color:#395784; font-size:clamp(15px,1.25vw,21px); line-height:1.7 }
.art img {
  width:min(40vw,53vh,560px);
  margin-top:2vh;
  mask-image:radial-gradient(ellipse closest-side, black 64%, transparent 100%);
}
@media (max-width:820px) {
  .login { display:flex; flex-direction:column }
  .art { margin:0; padding:16px 4% 16px 7%; clip-path:none; flex-direction:row; text-align:left; gap:8px }
  .art img { width:min(32vw,150px); margin:0; flex-shrink:0 }
  .pitch h2 { font-size:clamp(18px,4.9vw,28px); letter-spacing:0 }
  .pitch p { margin:8px 0 0; font-size:13px }
  .entry { margin:0 auto; width:min(390px,86%); padding:30px 0 48px }
  .brand { position:static; font-size:20px; margin-bottom:24px }
  h1 { font-size:27px }
  .credentials p { margin:6px 0 24px }
}
</style>
