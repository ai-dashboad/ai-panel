import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { useUserStore } from '@/stores/modules/user'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/auth/Login.vue'),
    meta: { requiresAuth: false },
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/auth/Register.vue'),
    meta: { requiresAuth: false },
  },
  {
    path: '/setup',
    name: 'Setup',
    component: () => import('@/views/setup/SetupWizard.vue'),
    meta: { requiresAuth: true, isSetup: true },
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('@/views/dashboard/Index.vue'),
        meta: { title: 'Dashboard', icon: 'Odometer' },
      },
      {
        path: 'providers',
        name: 'Providers',
        component: () => import('@/views/providers/Index.vue'),
        meta: { title: 'Providers', icon: 'Connection', requiresAdmin: true },
      },
      {
        path: 'mcp',
        name: 'MCP',
        component: () => import('@/views/mcp/Index.vue'),
        meta: { title: 'MCP', icon: 'SetUp' },
      },
      {
        path: 'skills',
        name: 'Skills',
        component: () => import('@/views/skills/Index.vue'),
        meta: { title: 'Skills', icon: 'MagicStick' },
      },
      {
        path: 'prompts',
        name: 'Prompts',
        component: () => import('@/views/prompts/Index.vue'),
        meta: { title: 'Prompts', icon: 'Document' },
      },
      {
        path: 'sessions',
        name: 'Sessions',
        component: () => import('@/views/sessions/Index.vue'),
        meta: { title: 'Sessions', icon: 'ChatLineSquare' },
      },
      {
        path: 'api-keys',
        name: 'ApiKeys',
        component: () => import('@/views/api-keys/Index.vue'),
        meta: { title: 'API Keys', icon: 'Key' },
      },
      {
        path: 'models',
        name: 'Models',
        component: () => import('@/views/models/Index.vue'),
        meta: { title: 'Models', icon: 'Cpu', requiresAdmin: true },
      },
      {
        path: 'usage',
        name: 'Usage',
        component: () => import('@/views/usage/Index.vue'),
        meta: { title: 'My Quota', icon: 'DataLine' },
      },
      {
        path: 'admin/users',
        name: 'AdminUsers',
        component: () => import('@/views/admin/Users.vue'),
        meta: { title: 'Users & Quota', icon: 'UserFilled', requiresAdmin: true },
      },
      {
        path: 'admin/pool',
        name: 'AdminPool',
        component: () => import('@/views/admin/Pool.vue'),
        meta: { title: 'Model Pool', icon: 'Coin', requiresAdmin: true },
      },
      {
        path: 'admin/alerts',
        name: 'AdminAlerts',
        component: () => import('@/views/admin/Alerts.vue'),
        meta: { title: 'Alerts', icon: 'Bell', requiresAdmin: true },
      },
      {
        path: 'recharge',
        name: 'Recharge',
        component: () => import('@/views/recharge/Index.vue'),
        meta: { title: '代充', icon: 'Wallet' },
      },
      {
        path: 'subscription-requests',
        name: 'SubscriptionRequests',
        component: () => import('@/views/subscription-requests/Index.vue'),
        meta: { title: 'Subscription Requests', icon: 'Tickets', requiresAdmin: true },
      },
      {
        path: 'settings',
        name: 'Settings',
        component: () => import('@/views/settings/Index.vue'),
        meta: { title: 'Settings', icon: 'Setting' },
      },
      {
        path: 'delivery/platforms',
        name: 'DeliveryPlatforms',
        component: () => import('@/views/delivery/Platforms.vue'),
        meta: { title: 'Platforms', icon: 'Shop', requiresAdmin: true },
      },
      {
        path: 'delivery/skus',
        name: 'DeliverySkus',
        component: () => import('@/views/delivery/Skus.vue'),
        meta: { title: 'Product SKUs', icon: 'Goods', requiresAdmin: true },
      },
      {
        path: 'delivery/orders',
        name: 'DeliveryOrders',
        component: () => import('@/views/delivery/Orders.vue'),
        meta: { title: 'Orders', icon: 'List', requiresAdmin: true },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/error/404.vue'),
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach((to, _from, next) => {
  const userStore = useUserStore()
  const requiresAuth = to.meta.requiresAuth !== false
  const isSetupPage = to.meta.isSetup === true
  const requiresAdmin = to.meta.requiresAdmin === true

  if (requiresAuth && !userStore.isLoggedIn) {
    next({ name: 'Login', query: { redirect: to.fullPath } })
  } else if ((to.name === 'Login' || to.name === 'Register') && userStore.isLoggedIn) {
    const setupComplete = localStorage.getItem('setupComplete')
    if (!setupComplete) {
      next({ name: 'Setup' })
    } else {
      next({ name: 'Dashboard' })
    }
  } else if (requiresAdmin && userStore.isLoggedIn && !userStore.isAdmin) {
    next({ name: 'Usage' })
  } else if (userStore.isLoggedIn && !isSetupPage && to.name !== 'Login' && to.name !== 'Register') {
    const setupComplete = localStorage.getItem('setupComplete')
    if (!setupComplete && to.name !== 'Setup') {
      next({ name: 'Setup' })
    } else {
      next()
    }
  } else {
    next()
  }
})

export default router
