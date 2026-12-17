import { pages } from '../navigation'
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const routes = [
  { path: '/login', component: () => import('../views/Login.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('../layouts/AdminLayout.vue'),
    children: [{ path: "no-access", component: () => import("../views/NoAccess.vue") }, ...pages.map(({ path, component, perm }) => ({
      path: path.slice(1),
      component,
      meta: { perm }
    }))]
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to, from) => {
  const auth = useAuthStore()
  if (to.meta.public) {
    if (auth.token && to.path === '/login') return '/'
    return true
  }
  if (!auth.token) return '/login'
  if (!auth.profile || to.path !== from.path) {
    try {
      await auth.loadProfile()
    } catch {
      auth.logout()
      return '/login'
    }
  }
  if (to.path === '/no-access' || (to.meta.perm && !auth.can(to.meta.perm))) {
    const first = pages.find(page => auth.can(page.perm))?.path || '/no-access'
    if (first !== to.path) return first
  }
  return true
})

export default router
