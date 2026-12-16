import { Calendar, Coin, Connection, DocumentChecked, House, List, Lock, User } from '@element-plus/icons-vue'

export const pages = [
  { path: '/', label: '运行总览', icon: House, group: '工作台', perm: 'dashboard:summary', component: () => import('./views/Dashboard.vue') },
  { path: '/certificates', label: '证书列表', icon: DocumentChecked, group: '证书管理', perm: 'certificate:list', component: () => import('./views/Certificates.vue') },
  { path: '/datasources', label: '数据源', icon: Coin, group: '证书管理', perm: 'datasource:list', component: () => import('./views/Datasources.vue') },
  { path: '/pipelines', label: '签发流水线', icon: Connection, group: '自动化', perm: 'etlJob:list', component: () => import('./views/Pipelines.vue') },
  { path: '/tasks', label: '任务记录', icon: List, group: '自动化', perm: 'task:list', component: () => import('./views/Tasks.vue') },
  { path: '/schedules', label: '定时调度', icon: Calendar, group: '自动化', perm: 'schedule:list', component: () => import('./views/Schedules.vue') },
  { path: '/users', label: '用户管理', icon: User, group: '系统管理', perm: 'user:list', component: () => import('./views/Users.vue') },
  { path: '/roles', label: '角色权限', icon: Lock, group: '系统管理', perm: 'role:list', component: () => import('./views/Roles.vue') }
]
