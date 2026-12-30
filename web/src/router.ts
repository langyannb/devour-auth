import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { agentAuthed, authed, tryRestore, tryRestoreAgent } from './api'

// 同源部署：用 ?role= 选择入口（admin / agent / unbind / public），不再按子域区分。
// 站内跳转和刷新会丢 query，所以本标签页把角色记在 sessionStorage；新标签页需重新带 ?role=。
const ROLE_KEY = 'devour_role'
const host = location.hostname
const isLocalHost = host === 'localhost' || host === '127.0.0.1' || host === ''
const requested = new URLSearchParams(location.search).get('role')
const validRoles = ['admin', 'agent', 'unbind', 'public']
const role = validRoles.includes(requested ?? '')
  ? (requested as string)
  : sessionStorage.getItem(ROLE_KEY) ?? (isLocalHost ? 'admin' : 'public')
if (validRoles.includes(role)) sessionStorage.setItem(ROLE_KEY, role)
const isUnbind = role === 'unbind'
const isAgent = role === 'agent'
const isPublic = role === 'public'
const isAdmin = role === 'admin'

// adminRoutes / agentRoutes 顶层带 meta.dark，子路由合并继承 → 整端走 naive-ui 深色；
// publicRoutes / unbindRoutes 不加，官网/查卡/自解绑保持浅色。
const adminRoutes: RouteRecordRaw[] = [
  { path: '/login', meta: { title: '登录', dark: true }, component: () => import('./views/Login.vue') },
  {
    path: '/',
    meta: { dark: true },
    component: () => import('./views/Layout.vue'),
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', meta: { title: '概览' }, component: () => import('./views/Overview.vue') },
      { path: 'analytics', meta: { title: '数据' }, component: () => import('./views/Analytics.vue') },
      { path: 'cards', meta: { title: '卡密' }, component: () => import('./views/Cards.vue') },
      { path: 'cards/:id', component: () => import('./views/CardDetail.vue') },
      { path: 'users', meta: { title: '账号管理' }, component: () => import('./views/Users.vue') },
      { path: 'client-accounts', meta: { title: '客户档案' }, component: () => import('./views/ClientAccounts.vue') },
      { path: 'devices', meta: { title: '设备' }, component: () => import('./views/Devices.vue') },
      { path: 'sessions', meta: { title: '在线会话' }, component: () => import('./views/Sessions.vue') },
      { path: 'issue', meta: { title: '发卡' }, component: () => import('./views/Issue.vue') },
      { path: 'entitlements', meta: { title: '权限包' }, component: () => import('./views/Entitlements.vue') },
      { path: 'apps', meta: { title: '应用' }, component: () => import('./views/Apps.vue') },
      { path: 'accounts', meta: { title: '账号' }, component: () => import('./views/Accounts.vue') },
      { path: 'open', meta: { title: '开放接口' }, component: () => import('./views/OpenApi.vue') },
      { path: 'integration', meta: { title: '对接信息' }, component: () => import('./views/Integration.vue') },
      { path: 'webhooks', meta: { title: '回调' }, component: () => import('./views/Webhooks.vue') },
      { path: 'blacklist', meta: { title: '黑名单' }, component: () => import('./views/Blacklist.vue') },
      { path: 'events', meta: { title: '日志' }, component: () => import('./views/Events.vue') },
      { path: 'finance', meta: { title: '财务' }, component: () => import('./views/Finance.vue') },
      { path: 'agents', meta: { title: '代理' }, component: () => import('./views/Agents.vue') },
      { path: 'plans', meta: { title: '价格模板' }, component: () => import('./views/Plans.vue') },
      { path: 'agents/:id', component: () => import('./views/AgentDetail.vue') },
      { path: 'ops', meta: { title: '运营' }, component: () => import('./views/Ops.vue') },
      { path: 'updates', meta: { title: '热更新' }, component: () => import('./views/Updates.vue') },
      { path: 'audit', meta: { title: '审计' }, component: () => import('./views/Audit.vue') },
      { path: 'settings', meta: { title: '设置' }, component: () => import('./views/Settings.vue') },
      { path: 'security', meta: { title: '安全' }, component: () => import('./views/Security.vue') },
      { path: ':pathMatch(.*)*', redirect: '/dashboard' },
    ],
  },
]

const agentRoutes: RouteRecordRaw[] = [
  { path: '/login', meta: { title: '登录', dark: true }, component: () => import('./views/agent/Login.vue') },
  // 下级代理专属链接：/xj/<slug>?role=agent
  { path: '/xj/:code', name: 'agent-invite', meta: { dark: true }, component: () => import('./views/agent/Invite.vue') },
  { path: '/:code', redirect: (to) => `/xj/${to.params.code}`, meta: { dark: true } },
  {
    path: '/',
    meta: { dark: true },
    component: () => import('./views/agent/Layout.vue'),
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', meta: { title: '概览' }, component: () => import('./views/agent/Dashboard.vue') },
      { path: 'analytics', meta: { title: '数据' }, component: () => import('./views/agent/Analytics.vue') },
      { path: 'cards', meta: { title: '卡密' }, component: () => import('./views/agent/Cards.vue') },
      { path: 'issue', meta: { title: '发卡' }, component: () => import('./views/agent/Issue.vue') },
      { path: 'subagents', component: () => import('./views/agent/Subagents.vue') },
      { path: 'billing', component: () => import('./views/agent/Billing.vue') },
      { path: 'settings', meta: { title: '设置' }, component: () => import('./views/agent/Settings.vue') },
      { path: ':pathMatch(.*)*', redirect: '/dashboard' },
    ],
  },
]

const publicRoutes: RouteRecordRaw[] = [
  { path: '/', meta: { title: '自托管授权服务' }, component: () => import('./views/public/Landing.vue') },
  { path: '/query', meta: { title: '卡密查询' }, component: () => import('./views/public/Query.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

// 解绑页同源，只挂这一条路由（入口 /?role=unbind），任何其它路径回首页。
const unbindRoutes: RouteRecordRaw[] = [
  { path: '/', meta: { title: '设备解绑' }, component: () => import('./views/public/Unbind.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(),
  routes: isUnbind ? unbindRoutes : isPublic ? publicRoutes : isAgent ? agentRoutes : isAdmin ? adminRoutes : publicRoutes,
})

router.beforeEach(async (to) => {
  if (isUnbind) return true // 解绑页免登录
  if (isPublic) return true // 官网首页免登录
  if (!isAgent && !isAdmin) return true // 官网与查卡页免登录

  // 已登录还去 /login 就直接进后台，别再让人重填密码
  if (isAgent) {
    if (to.name === 'agent-invite') return true
    const ok = agentAuthed.value || (await tryRestoreAgent())
    if (!ok) return to.path === '/login' ? true : '/login'
    return to.path === '/login' ? '/cards' : true
  }

  const ok = authed.value || (await tryRestore())
  if (!ok) return to.path === '/login' ? true : '/login'
  return to.path === '/login' ? '/cards' : true
})

// 浏览器标题跟着页面走：管理端/代理端带端名，官网带品牌
router.afterEach((to) => {
  const title = to.meta.title as string | undefined
  const port = isAgent ? '代理端' : isAdmin && !isPublic && !isUnbind ? '管理端' : ''
  if (title && port) document.title = `${title} · Devour ${port}`
  else if (title) document.title = `${title} · Devour Auth`
  else document.title = 'Devour Auth'
})

export default router
