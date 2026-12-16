import { pages } from '../navigation'
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const routes = [
  { path: '/login', component: () => import('../views/Login.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('../layouts/AdminLayout.vue'),
    children: pages.map(({ path, component, perm }) => ({
      path: path.slice(1),
      component,
      meta: { perm }
    }))
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (to.meta.public) {
    if (auth.token && to.path === '/login') return '/'
    return true
  }
  if (!auth.token) return '/login'
  if (!auth.profile) {
    try {
      await auth.loadProfile()
    } catch {
      auth.logout()
      return '/login'
    }
  }
  if (to.meta.perm && !auth.can(to.meta.perm)) return '/'
  return true
})

export default router
