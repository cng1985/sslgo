<template>
  <div class="shell" @keydown.esc="expanded = false">
    <button v-if="expanded" class="backdrop" aria-label="关闭导航" @click="expanded = false"></button>
    <aside class="rail" :class="{ expanded }">
      <Brand />
      <nav aria-label="主导航">
        <section v-for="[group, links] of groups" :key="group">
          <h2>{{ group }}</h2>
          <router-link v-for="item in links" :key="item.path" :to="item.path" @click="expanded = false">
            <el-icon><component :is="item.icon" /></el-icon>{{ item.label }}
          </router-link>
        </section>
      </nav>
    </aside>
    <section class="main">
      <header class="top">
        <button class="menu" aria-label="打开导航" :aria-expanded="expanded" @click="expanded = true">
          <el-icon><Expand /></el-icon>
        </button>
        <span class="tenant"><el-icon><OfficeBuilding /></el-icon>{{ auth.profile?.tenant?.name }}</span>
        <el-button v-if="auth.profile?.user?.mustChangePassword" link type="warning" @click="openPassword">请修改初始密码</el-button>
        <el-dropdown trigger="click">
          <button class="account">
            <el-icon class="avatar"><UserFilled /></el-icon>
            <span>{{ auth.name }}</span><el-icon><ArrowDown /></el-icon>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item :icon="Lock" @click="openPassword">修改密码</el-dropdown-item>
              <el-dropdown-item :icon="SwitchButton" divided @click="logout">退出登录</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </header>
      <main :key="route.path" class="content">
        <router-view />
      </main>
    </section>
    <el-dialog v-model="passwordOpen" title="修改密码" width="420px">
      <el-form label-position="top">
        <el-form-item label="当前密码"><el-input v-model="password.oldPassword" type="password" show-password /></el-form-item>
        <el-form-item label="新密码"><el-input v-model="password.newPassword" type="password" show-password /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordOpen = false">取消</el-button>
        <el-button type="primary" @click="changePassword">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, Expand, Lock, OfficeBuilding, SwitchButton, UserFilled } from '@element-plus/icons-vue'
import Brand from '../components/Brand.vue'
import { pages } from '../navigation'
import { ElMessage } from 'element-plus'
import http from '../api/http'
import { useAuthStore } from '../stores/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const expanded = ref(false)
const groups = computed(() => {
  const result = new Map()
  for (const page of pages) {
    if (!auth.can(page.perm)) continue
    if (!result.has(page.group)) result.set(page.group, [])
    result.get(page.group).push(page)
  }
  return result
})
const passwordOpen = ref(false)
const password = reactive({ oldPassword: '', newPassword: '' })

function openPassword() {
  password.oldPassword = ''
  password.newPassword = ''
  passwordOpen.value = true
}

async function changePassword() {
  await http.post('/auth/changePassword', password)
  passwordOpen.value = false
  if (auth.profile?.user) auth.profile.user.mustChangePassword = false
  ElMessage.success('密码已更新')
}

function logout() {
  auth.logout()
  router.push('/login')
}
</script>

<style scoped>
.shell { height:100dvh; display:grid; grid-template-columns:224px minmax(0,1fr); overflow:hidden }
.rail { background:white; border-right:1px solid var(--line); overflow:auto }
.brand { height:72px; padding-left:26px; border-bottom:1px solid var(--line) }
nav { padding:0 15px 24px }
nav section { padding:21px 0 13px; border-bottom:1px solid var(--line) }
nav section:last-child { border:0 }
h2 { margin:0 14px 9px; color:#75839c; font-size:12px; font-weight:500; letter-spacing:.06em }
nav a { display:flex; align-items:center; gap:13px; border-radius:8px; height:44px; margin:3px 0; padding:0 15px; color:#35435e; font-size:15px }
nav a:not(.router-link-exact-active):hover { background:#f0f5ff }
nav .router-link-exact-active { background:var(--el-color-primary); color:white; box-shadow:0 3px 8px #2565ed20 }
.el-icon { font-size:19px }
.main { display:flex; min-height:0; flex-direction:column; min-width:0 }
.top { background:white; display:flex; justify-content:flex-end; align-items:center; gap:20px; padding:0 32px; min-height:72px; border-bottom:1px solid var(--line); font-size:14px }
button { background:none; color:inherit; cursor:pointer; font:inherit; border:0; padding:0 }
.tenant,.account { display:flex; gap:10px; align-items:center; color:#283852 }
.account { border-left:1px solid var(--line); padding-left:20px }
.account span { max-width:150px; overflow:hidden; white-space:nowrap; text-overflow:ellipsis }
.account .el-icon:last-child { font-size:13px }
.avatar { background:#e1ecff; color:#578df7; border-radius:50%; width:34px; height:34px }
.content { flex:1; overflow:auto; padding:30px 32px 48px }
.menu,.backdrop { display:none }
@media (max-width:960px) {
  .shell { grid-template-columns:minmax(0,1fr) }
  .rail { position:fixed; inset:0 auto 0 0; width:224px; z-index:1101; display:none }
  .rail.expanded { display:block }
  .backdrop { display:block; position:fixed; inset:0; background:#13234566; z-index:1100 }
  .menu { display:flex; margin-right:auto; padding:8px }
  .menu .el-icon { font-size:24px }
  .top { min-height:60px; padding:0 16px; gap:12px }
  .content { padding:22px 16px }
  .account { padding-left:12px }
}
@media (max-width:600px) {
  .tenant { display:none }
  .account span { max-width:74px }
}
</style>
