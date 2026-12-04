<template>
  <el-container class="layout-container">
    <el-aside :width="isCollapsed ? '72px' : '248px'" class="sidebar">
      <div class="logo" :class="{ collapsed: isCollapsed }">
        <div class="mark">AI</div>
        <div v-if="!isCollapsed" class="brand">
          <strong>AI Panel</strong>
          <span>{{ isAdmin ? 'Admin Console' : 'Employee Console' }}</span>
        </div>
      </div>

      <nav class="nav">
        <template v-for="section in visibleSections" :key="section.label">
          <div v-if="!isCollapsed" class="section-label">{{ section.label }}</div>
          <button
            v-for="item in section.items"
            :key="item.path"
            class="nav-item"
            :class="{ active: isActive(item.path) }"
            @click="router.push(item.path)"
            :title="item.title"
          >
            <el-icon><component :is="item.icon" /></el-icon>
            <span v-if="!isCollapsed">{{ item.title }}</span>
          </button>
        </template>
      </nav>
    </el-aside>

    <el-container>
      <el-header class="header">
        <div class="header-left">
          <el-icon class="collapse-btn" @click="isCollapsed = !isCollapsed">
            <Expand v-if="isCollapsed" />
            <Fold v-else />
          </el-icon>
          <div class="crumb">
            <span class="muted">Console</span>
            <span class="sep">/</span>
            <span>{{ currentTitle }}</span>
          </div>
        </div>
        <div class="header-right">
          <el-tag effect="plain" class="mode-chip">
            {{ isAdmin ? 'Admin' : 'Employee' }} · ${{ balanceLabel }}
          </el-tag>
          <el-dropdown trigger="click">
            <div class="user-info">
              <el-avatar :size="32">{{ userInitial }}</el-avatar>
              <span class="username">{{ userStore.userInfo?.username }}</span>
              <el-icon><ArrowDown /></el-icon>
            </div>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="router.push('/settings')">
                  <el-icon><Setting /></el-icon>Settings
                </el-dropdown-item>
                <el-dropdown-item divided @click="handleLogout">
                  <el-icon><SwitchButton /></el-icon>Logout
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <el-main class="main-content">
        <router-view v-slot="{ Component }">
          <transition name="fade" mode="out-in">
            <component :is="Component" />
          </transition>
        </router-view>
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/stores/modules/user'
import { billingApi } from '@/api/billing'
import { ElMessageBox } from 'element-plus'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const isCollapsed = ref(false)
const balance = ref<number | null>(null)

const isAdmin = computed(() => userStore.isAdmin)

const sections = computed(() => {
  const base = [
    {
      label: 'Apps / Connect',
      items: [
        { path: '/dashboard', title: 'Dashboard', icon: 'Odometer' },
        { path: '/providers', title: 'Providers', icon: 'Connection', admin: true },
      ],
    },
    {
      label: 'Global',
      items: [
        { path: '/mcp', title: 'MCP', icon: 'SetUp' },
        { path: '/skills', title: 'Skills', icon: 'MagicStick' },
        { path: '/prompts', title: 'Prompts', icon: 'Document' },
        { path: '/sessions', title: 'Sessions', icon: 'ChatLineSquare' },
        { path: '/usage', title: 'My Quota', icon: 'DataLine' },
        { path: '/recharge', title: '代充', icon: 'Wallet' },
        { path: '/api-keys', title: 'API Keys', icon: 'Key' },
        { path: '/settings', title: 'Account', icon: 'User' },
      ],
    },
    {
      label: 'Admin',
      admin: true,
      items: [
        { path: '/admin/users', title: 'Users & Quota', icon: 'UserFilled' },
        { path: '/admin/pool', title: 'Model Pool', icon: 'Coin' },
        { path: '/admin/alerts', title: 'Alerts', icon: 'Bell' },
        { path: '/models', title: 'Models', icon: 'Cpu' },
        { path: '/subscription-requests', title: 'Subscription', icon: 'Tickets' },
        { path: '/delivery/orders', title: 'Delivery', icon: 'List' },
        { path: '/delivery/skus', title: 'Product SKUs', icon: 'Goods' },
        { path: '/settings', title: 'Settings', icon: 'Setting' },
      ],
    },
  ]
  return base
})

const visibleSections = computed(() =>
  sections.value
    .filter((s) => !s.admin || isAdmin.value)
    .map((s) => ({
      ...s,
      items: s.items.filter((i: any) => !i.admin || isAdmin.value),
    }))
    .filter((s) => s.items.length > 0),
)

const flatItems = computed(() => visibleSections.value.flatMap((s) => s.items))

const currentTitle = computed(() => {
  const hit = flatItems.value.find((m) => route.path === m.path || route.path.startsWith(m.path + '/'))
  return hit?.title || (route.meta.title as string) || ''
})

const userInitial = computed(() => userStore.userInfo?.username?.charAt(0).toUpperCase() || 'U')
const balanceLabel = computed(() => (balance.value == null ? '—' : balance.value.toFixed(2)))

function isActive(path: string) {
  if (path === '/settings') return route.path === '/settings'
  return route.path === path || route.path.startsWith(path + '/')
}

async function handleLogout() {
  try {
    await ElMessageBox.confirm('Are you sure you want to logout?', 'Confirm', {
      confirmButtonText: 'Logout',
      cancelButtonText: 'Cancel',
      type: 'warning',
    })
    await userStore.logout()
    router.push('/login')
  } catch {
    // cancelled
  }
}

onMounted(async () => {
  try {
    await userStore.fetchUserInfo()
  } catch {
    // ignore
  }
  try {
    const res = await billingApi.balance()
    balance.value = res.data.balance
  } catch {
    balance.value = userStore.userInfo?.balance ?? 0
  }
})
</script>

<style scoped lang="scss">
.layout-container {
  height: 100vh;
  background: var(--ap-bg);
}

.sidebar {
  background:
    radial-gradient(120% 80% at 0% 0%, rgba(249, 115, 22, 0.18), transparent 55%),
    linear-gradient(180deg, #1a1512 0%, #12100e 100%);
  color: #fff;
  transition: width 0.25s ease;
  overflow: hidden;
  border-right: 1px solid rgba(255, 255, 255, 0.06);
  display: flex;
  flex-direction: column;
}

.logo {
  height: 72px;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 18px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);

  &.collapsed {
    justify-content: center;
    padding: 0;
  }

  .mark {
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: linear-gradient(135deg, #fb923c, #ea580c);
    display: grid;
    place-items: center;
    font-weight: 800;
    font-family: var(--ap-font-display);
    letter-spacing: -0.04em;
  }

  .brand {
    display: flex;
    flex-direction: column;
    line-height: 1.15;

    strong {
      font-family: var(--ap-font-display);
      font-size: 16px;
    }

    span {
      font-size: 11px;
      color: rgba(255, 255, 255, 0.55);
    }
  }
}

.nav {
  padding: 12px 10px 24px;
  overflow-y: auto;
  flex: 1;
}

.section-label {
  margin: 14px 10px 8px;
  font-size: 11px;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: rgba(255, 255, 255, 0.38);
}

.nav-item {
  width: 100%;
  border: 0;
  background: transparent;
  color: rgba(255, 255, 255, 0.72);
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 10px;
  cursor: pointer;
  font-size: 14px;
  margin-bottom: 2px;
  transition: background 0.15s, color 0.15s;

  &:hover {
    background: rgba(255, 255, 255, 0.06);
    color: #fff;
  }

  &.active {
    background: linear-gradient(135deg, rgba(249, 115, 22, 0.95), rgba(234, 88, 12, 0.9));
    color: #fff;
    box-shadow: 0 8px 20px rgba(234, 88, 12, 0.28);
  }
}

.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: color-mix(in srgb, var(--ap-surface) 88%, transparent);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid var(--ap-border);
  padding: 0 20px;
  height: 64px;

  .header-left,
  .header-right {
    display: flex;
    align-items: center;
    gap: 14px;
  }

  .collapse-btn {
    font-size: 20px;
    cursor: pointer;
    color: var(--ap-muted);

    &:hover {
      color: var(--ap-accent);
    }
  }

  .crumb {
    font-size: 14px;
    color: var(--ap-text);

    .muted {
      color: var(--ap-muted);
    }

    .sep {
      margin: 0 6px;
      color: var(--ap-border-strong);
    }
  }

  .mode-chip {
    border-color: color-mix(in srgb, var(--ap-accent) 35%, var(--ap-border));
    color: var(--ap-accent-ink);
  }

  .user-info {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    padding: 4px 8px;
    border-radius: 10px;

    &:hover {
      background: var(--ap-surface-2);
    }

    .username {
      font-weight: 500;
      color: var(--ap-text);
    }
  }
}

.main-content {
  background:
    radial-gradient(900px 420px at 100% -10%, rgba(249, 115, 22, 0.08), transparent 60%),
    var(--ap-bg);
  padding: 22px;
  overflow-y: auto;
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(4px);
}
</style>
