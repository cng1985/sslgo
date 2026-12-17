import { Bell, Monitor, Tickets, Calendar, Coin, Connection, DocumentChecked, House, List, Lock, User } from '@element-plus/icons-vue'

export const pages = [
  { path: '/', label: '运行总览', icon: House, group: '工作台', perm: 'dashboard:summary', component: () => import('./views/Dashboard.vue') },
  { path: '/certificates', label: '证书列表', icon: DocumentChecked, group: '证书管理', perm: 'certificate:list', component: () => import('./views/Certificates.vue') },
  { path: '/monitors', label: 'HTTPS 监控', icon: Monitor, group: '证书管理', perm: 'monitor:list', component: () => import('./views/Monitors.vue') },
  { path: '/datasources', label: '数据源', icon: Coin, group: '证书管理', perm: 'datasource:list', component: () => import('./views/Datasources.vue') },
  { path: '/servers', label: '服务器管理', icon: Connection, group: '证书管理', perm: 'remote:manage', component: () => import('./views/Servers.vue') },
  { path: '/pipelines', label: '签发流水线', icon: Connection, group: '自动化', perm: 'etlJob:list', component: () => import('./views/Pipelines.vue') },
  { path: '/tasks', label: '任务记录', icon: List, group: '自动化', perm: 'task:list', component: () => import('./views/Tasks.vue') },
  { path: '/schedules', label: '定时调度', icon: Calendar, group: '自动化', perm: 'schedule:list', component: () => import('./views/Schedules.vue') },
  { path: '/users', label: '用户管理', icon: User, group: '系统管理', perm: 'user:list', component: () => import('./views/Users.vue') },
  { path: '/roles', label: '角色权限', icon: Lock, group: '系统管理', perm: 'role:list', component: () => import('./views/Roles.vue') },
  { path: '/notifications', label: '通知渠道', icon: Bell, group: '系统管理', perm: 'notification:manage', component: () => import('./views/Notifications.vue') },
  { path: '/delivery', label: '发送记录', icon: List, group: '系统管理', perm: 'delivery:list', component: () => import('./views/Delivery.vue') },
  { path: '/audit', label: '操作审计', icon: Tickets, group: '系统管理', perm: 'audit:list', component: () => import('./views/Activity.vue') },
  { path: '/login-logs', label: '登录日志', icon: Tickets, group: '系统管理', perm: 'loginLog:list', component: () => import('./views/LoginLogs.vue') }
]
