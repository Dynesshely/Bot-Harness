<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import AppIcon from './AppIcon.vue'
import CommandPalette from './CommandPalette.vue'
import StatusBadge from './StatusBadge.vue'
import type { CommandItem } from './commandPalette'
import { can, logout, useAuthState } from '@/stores/auth'
import { fetchStatus, startStatusPolling, stopStatusPolling, useStatusState } from '@/stores/status'
import { toMessage } from '@/api'
import { toast } from '@/composables/useToast'
import { triggerModeBadge, wsStateBadge } from '@/utils/badges'
import { formatRelative } from '@/utils/format'

interface NavItem {
  name: string
  label: string
  icon: string
  permission?: string
  /** 侧边栏分组（只影响视觉层级，顺序与路由无关）。 */
  group: NavGroupKey
}

type NavGroupKey = 'overview' | 'conversations' | 'behavior' | 'runtime' | 'security' | 'system'

const GROUP_LABELS: Record<NavGroupKey, string> = {
  overview: '总览',
  conversations: '会话',
  behavior: '策略与行为',
  runtime: '运行',
  security: '安全',
  system: '系统',
}

/** 侧边栏条目：顺序即分组顺序（同一 group 的条目必须相邻）。 */
const NAV: NavItem[] = [
  { name: 'dashboard', label: '概览', icon: 'dashboard', group: 'overview' },
  { name: 'conversations', label: '会话管理', icon: 'chat', group: 'conversations' },
  { name: 'messages', label: '消息记录', icon: 'mail', group: 'conversations' },
  { name: 'policies', label: '策略配置', icon: 'shield', group: 'behavior' },
  { name: 'affect', label: '情绪状态', icon: 'sparkles', group: 'behavior' },
  { name: 'join', label: '自主加入', icon: 'users', group: 'behavior' },
  { name: 'expressions', label: '表达方式', icon: 'chatAlt', group: 'behavior' },
  { name: 'tasks', label: '定时任务', icon: 'clock', group: 'runtime' },
  { name: 'memories', label: '长期记忆', icon: 'database', group: 'runtime' },
  { name: 'tools', label: '工具调用', icon: 'bolt', group: 'runtime' },
  { name: 'logs', label: '日志', icon: 'list', group: 'runtime' },
  { name: 'admins', label: '访问控制', icon: 'shield', permission: 'admins.manage', group: 'security' },
  { name: 'audit', label: '审计日志', icon: 'list', permission: 'audit.read', group: 'security' },
  { name: 'compliance', label: '数据合规', icon: 'shield', permission: 'data.export', group: 'security' },
  { name: 'settings', label: '系统设置', icon: 'cog', group: 'system' },
]

/** 侧栏折叠 / 信息密度的持久化键（只存偏好，不存任何业务数据）。 */
const SIDEBAR_KEY = 'bh.sidebar.collapsed'
const DENSITY_KEY = 'bh.density'

type Density = 'comfortable' | 'compact'

const route = useRoute()
const router = useRouter()
const auth = useAuthState()
const status = useStatusState()

const sidebarOpen = ref(false)
const refreshing = ref(false)
const loggingOut = ref(false)
const collapsed = ref(false)
const density = ref<Density>('comfortable')
const paletteOpen = ref(false)

const pageTitle = computed(() => route.meta.title ?? '管理后台')
const wsBadge = computed(() => wsStateBadge(status.data?.ws?.state, status.data?.ws?.connected))
const triggerBadge = computed(() => triggerModeBadge(status.data?.trigger_mode))
const updatedLabel = computed(() =>
  status.updatedAt ? `更新于 ${formatRelative(new Date(status.updatedAt).toISOString())}` : '尚未获取状态',
)
const userInitial = computed(() => (auth.username || 'admin').slice(0, 1).toUpperCase())
const userMeta = computed(() =>
  auth.role ? `角色：${auth.role}` : auth.authMode ? `认证方式：${auth.authMode}` : 'Token 认证',
)

/** 顶栏面包屑的第一级：当前页面属于哪个分组。 */
const groupLabel = computed(() => {
  const current = NAV.find((item) => isActive(item.name))
  return current ? GROUP_LABELS[current.group] : ''
})

/** 顶部状态条：一眼看出机器人是否在线。 */
const stripClass = computed(() => {
  switch (wsBadge.value.tone) {
    case 'emerald':
      return 'bg-gradient-to-r from-emerald-400/90 via-sky-400/50 to-transparent'
    case 'amber':
      return 'bg-gradient-to-r from-amber-400/90 via-amber-400/30 to-transparent'
    case 'rose':
      return 'bg-gradient-to-r from-rose-500/90 via-rose-500/30 to-transparent'
    default:
      return 'bg-slate-800'
  }
})

/** 折叠成图标轨时只留一个状态点（完整文案在 title 里）。 */
const wsDotClass = computed(() => {
  switch (wsBadge.value.tone) {
    case 'emerald':
      return 'bg-emerald-400 pulse-dot'
    case 'amber':
      return 'bg-amber-400'
    case 'rose':
      return 'bg-rose-500'
    default:
      return 'bg-slate-500'
  }
})

function isActive(name: string): boolean {
  if (name === 'dashboard') return route.name === 'dashboard'
  // 系统设置拆成了子页面（settings-provider 等），父入口要一直保持高亮。
  if (name === 'settings') {
    return typeof route.name === 'string' && route.name.startsWith('settings')
  }
  return route.name === name || route.path.startsWith(`/${name}`)
}

/**
 * 只渲染确实存在的路由。
 *
 * 之前这里直接 v-for 硬编码的名字：一旦某个路由改名，router.resolve 会在渲染期
 * 抛 MATCHER_NOT_FOUND，整个后台白屏。现在缺名字就跳过，最多少一个入口。
 */
const navGroups = computed(() => {
  const missing = NAV.filter((item) => !router.hasRoute(item.name)).map((item) => item.name)
  if (missing.length > 0) console.warn('[nav] 路由不存在，已跳过：', missing.join(', '))
  const visible = NAV.filter((item) => {
    if (!router.hasRoute(item.name)) return false
    if (item.permission && !can(item.permission)) return false
    return true
  })
  const groups: { label: string; items: NavItem[] }[] = []
  for (const item of visible) {
    const last = groups[groups.length - 1]
    if (last && last.label === GROUP_LABELS[item.group]) {
      last.items.push(item)
    } else {
      groups.push({ label: GROUP_LABELS[item.group], items: [item] })
    }
  }
  return groups
})

/** 命令面板条目：侧栏页面 + 设置二级页（直接读路由表）+ 常用动作。 */
const commandItems = computed<CommandItem[]>(() => {
  const pages: CommandItem[] = navGroups.value.flatMap((group) =>
    group.items.map((item) => ({
      id: `nav-${item.name}`,
      label: item.label,
      group: group.label,
      icon: item.icon,
      keywords: item.name,
      run: () => void router.push({ name: item.name }),
    })),
  )
  const settings: CommandItem[] = router
    .getRoutes()
    .filter((record) => typeof record.name === 'string' && record.name.startsWith('settings-'))
    .map((record) => ({
      id: `settings-${String(record.name)}`,
      label: String(record.meta.title ?? record.name),
      group: '设置分区',
      icon: 'cog',
      keywords: String(record.name),
      run: () => void router.push(record.path),
    }))
  const actions: CommandItem[] = [
    {
      id: 'action-refresh',
      label: '刷新运行状态',
      group: '动作',
      icon: 'refresh',
      run: () => void onRefresh(),
    },
    {
      id: 'action-sidebar',
      label: collapsed.value ? '展开侧边栏' : '收起侧边栏',
      group: '动作',
      icon: 'panelLeft',
      run: toggleCollapsed,
    },
    {
      id: 'action-density',
      label: density.value === 'compact' ? '切换到舒适密度' : '切换到紧凑密度',
      group: '动作',
      icon: 'density',
      run: toggleDensity,
    },
    {
      id: 'action-logout',
      label: '退出登录',
      group: '动作',
      icon: 'logout',
      run: () => void onLogout(),
    },
  ]
  return [...pages, ...settings, ...actions]
})

function persist(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* 隐私模式下 localStorage 不可用：偏好只在本次会话内生效 */
  }
}

function toggleCollapsed() {
  collapsed.value = !collapsed.value
  persist(SIDEBAR_KEY, collapsed.value ? '1' : '0')
}

function toggleDensity() {
  density.value = density.value === 'compact' ? 'comfortable' : 'compact'
  persist(DENSITY_KEY, density.value)
}

function onGlobalKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    paletteOpen.value = !paletteOpen.value
  }
}

function onCommand(item: CommandItem) {
  item.run()
}

watch(
  () => route.fullPath,
  () => {
    sidebarOpen.value = false
    paletteOpen.value = false
  },
)

onMounted(() => {
  startStatusPolling(5000)
  try {
    collapsed.value = localStorage.getItem(SIDEBAR_KEY) === '1'
    if (localStorage.getItem(DENSITY_KEY) === 'compact') density.value = 'compact'
  } catch {
    /* 读不到就用默认值 */
  }
  window.addEventListener('keydown', onGlobalKeydown)
})

onBeforeUnmount(() => {
  stopStatusPolling()
  window.removeEventListener('keydown', onGlobalKeydown)
})

async function onRefresh() {
  refreshing.value = true
  await fetchStatus()
  refreshing.value = false
  if (status.error) toast.error(status.error)
}

async function onLogout() {
  loggingOut.value = true
  try {
    await logout()
    toast.success('已退出登录')
    await router.replace({ name: 'login' })
  } catch (error) {
    toast.error(toMessage(error))
  } finally {
    loggingOut.value = false
  }
}
</script>

<template>
  <div class="flex h-dvh overflow-hidden" :data-density="density">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[130] focus:rounded-lg focus:bg-sky-400 focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-slate-950"
    >
      跳到主内容
    </a>

    <!-- 移动端遮罩 -->
    <div
      v-if="sidebarOpen"
      class="fixed inset-0 z-40 bg-slate-950/70 backdrop-blur-sm lg:hidden"
      @click="sidebarOpen = false"
    />

    <!-- 侧边栏：移动端为抽屉；桌面端可折叠成图标轨（偏好记在 localStorage） -->
    <aside
      class="fixed inset-y-0 left-0 z-50 flex w-64 shrink-0 flex-col border-r border-slate-800/80 transition-[transform,width] duration-200 lg:static lg:z-auto lg:h-dvh lg:translate-x-0"
      :class="[
        sidebarOpen ? 'translate-x-0' : '-translate-x-full',
        collapsed ? 'lg:w-[4.5rem]' : 'lg:w-64',
      ]"
      style="background-color: var(--surface-sidebar)"
    >
      <div
        class="flex h-16 shrink-0 items-center gap-3 border-b border-slate-800/80 px-4"
        :class="collapsed ? 'lg:justify-center lg:px-0' : ''"
      >
        <span
          class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-sky-400 to-violet-500 text-slate-950 shadow-lg shadow-sky-500/20"
        >
          <AppIcon name="sparkles" :size="20" />
        </span>
        <div class="min-w-0" :class="collapsed ? 'lg:hidden' : ''">
          <p class="truncate text-sm font-semibold tracking-tight text-slate-100">Bot Harness</p>
          <p class="truncate text-[11px] text-slate-500">管理后台</p>
        </div>
        <button
          type="button"
          class="ml-auto cursor-pointer rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-200 lg:hidden"
          aria-label="关闭导航"
          @click="sidebarOpen = false"
        >
          <AppIcon name="close" :size="16" />
        </button>
      </div>

      <nav
        class="flex-1 overflow-y-auto px-3 pb-3 scrollbar-thin"
        :class="collapsed ? 'lg:px-2' : ''"
        aria-label="主导航"
      >
        <template v-for="group in navGroups" :key="group.label">
          <p class="nav-group-label" :class="collapsed ? 'lg:hidden' : ''">{{ group.label }}</p>
          <RouterLink
            v-for="item in group.items"
            :key="item.name"
            :to="{ name: item.name }"
            class="nav-link"
            :class="[
              { 'nav-link-active': isActive(item.name) },
              collapsed ? 'lg:justify-center lg:px-0' : '',
            ]"
            :title="collapsed ? item.label : undefined"
          >
            <AppIcon :name="item.icon" :size="17" />
            <span :class="collapsed ? 'lg:sr-only' : ''">{{ item.label }}</span>
          </RouterLink>
        </template>
      </nav>

      <div class="shrink-0 space-y-2.5 border-t border-slate-800/80 p-3" :class="collapsed ? 'lg:p-2' : ''">
        <div v-if="!collapsed" class="tile space-y-2 px-3 py-2.5">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] text-slate-500">运行状态</span>
            <StatusBadge :info="wsBadge" dot />
          </div>
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] text-slate-500">触发策略</span>
            <StatusBadge :info="triggerBadge" />
          </div>
          <p class="text-[11px] text-slate-500">{{ updatedLabel }}</p>
        </div>
        <div v-else class="hidden justify-center lg:flex" :title="wsBadge.label">
          <span class="h-2.5 w-2.5 rounded-full" :class="wsDotClass" aria-hidden="true" />
          <span class="sr-only">{{ wsBadge.label }}</span>
        </div>

        <div class="flex items-center gap-2 px-1" :class="collapsed ? 'lg:flex-col lg:px-0' : ''">
          <span
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-slate-700 bg-slate-800 text-xs font-semibold text-sky-300"
            aria-hidden="true"
          >
            {{ userInitial }}
          </span>
          <div class="min-w-0 flex-1" :class="collapsed ? 'lg:hidden' : ''">
            <p class="truncate text-xs font-medium text-slate-200">
              {{ auth.username || 'admin' }}
            </p>
            <p class="truncate text-[11px] text-slate-500">{{ userMeta }}</p>
          </div>
          <button
            type="button"
            class="btn btn-sm btn-ghost"
            :class="collapsed ? 'lg:px-1.5' : ''"
            :disabled="loggingOut"
            title="退出登录"
            aria-label="退出登录"
            @click="onLogout"
          >
            <AppIcon name="logout" :size="14" />
            <span :class="collapsed ? 'lg:sr-only' : ''">退出</span>
          </button>
        </div>

        <button
          type="button"
          class="rail-toggle"
          :aria-label="collapsed ? '展开侧边栏' : '收起侧边栏'"
          :title="collapsed ? '展开侧边栏' : '收起侧边栏'"
          @click="toggleCollapsed"
        >
          <AppIcon :name="collapsed ? 'chevronRight' : 'chevronLeft'" :size="15" />
          <span v-if="!collapsed">收起</span>
        </button>
      </div>
    </aside>

    <!-- 主区域：顶部栏固定，只有内容区滚动 -->
    <div class="flex h-dvh min-w-0 flex-1 flex-col">
      <div class="h-0.5 shrink-0 transition-colors duration-500" :class="stripClass" aria-hidden="true" />

      <header
        class="z-30 flex h-14 shrink-0 items-center gap-3 border-b border-slate-800/80 bg-slate-950/75 px-4 backdrop-blur lg:h-16 lg:px-6"
      >
        <button
          type="button"
          class="cursor-pointer rounded-lg p-1.5 text-slate-300 hover:bg-slate-800 lg:hidden"
          aria-label="打开导航"
          @click="sidebarOpen = true"
        >
          <AppIcon name="menu" :size="18" />
        </button>

        <div class="flex min-w-0 items-baseline gap-2">
          <span class="hidden text-xs font-medium text-slate-500 sm:inline">{{ groupLabel }}</span>
          <span class="hidden text-slate-700 sm:inline" aria-hidden="true">/</span>
          <h1 class="min-w-0 truncate text-base font-semibold tracking-tight text-slate-100 lg:text-lg">
            {{ pageTitle }}
          </h1>
        </div>

        <button
          type="button"
          class="ml-auto hidden w-64 cursor-pointer items-center gap-2 rounded-lg border border-slate-800 bg-slate-900/60 px-3 py-1.5 text-xs text-slate-500 transition-colors hover:border-slate-700 hover:text-slate-300 md:flex xl:w-72"
          aria-label="打开命令面板"
          title="搜索页面、设置分区或操作（⌘K / Ctrl+K）"
          @click="paletteOpen = true"
        >
          <AppIcon name="search" :size="14" />
          <span class="truncate">搜索页面与操作</span>
          <kbd class="kbd ml-auto">⌘K</kbd>
        </button>

        <button
          type="button"
          class="btn btn-sm ml-auto px-2 md:hidden"
          aria-label="打开命令面板"
          title="搜索页面、设置分区或操作"
          @click="paletteOpen = true"
        >
          <AppIcon name="search" :size="14" />
        </button>

        <div class="flex shrink-0 items-center gap-2" :class="'md:ml-0 ml-auto'">
          <span
            v-if="status.data?.ai?.model"
            class="badge hidden border-slate-700/80 bg-slate-800/60 text-slate-300 sm:inline-flex"
            :title="status.data?.ai?.base_url || '模型端点未配置（系统设置 → 模型端点）'"
          >
            <AppIcon name="cpu" :size="13" />
            {{ status.data?.ai?.model }}
          </span>
          <span
            v-if="status.data?.version"
            class="badge hidden border-slate-700/80 bg-slate-800/60 text-slate-400 xl:inline-flex"
          >
            v{{ status.data?.version }}
          </span>
          <button
            type="button"
            class="btn btn-sm px-2"
            :title="density === 'compact' ? '切换到舒适密度' : '切换到紧凑密度'"
            :aria-label="density === 'compact' ? '切换到舒适密度' : '切换到紧凑密度'"
            :aria-pressed="density === 'compact'"
            @click="toggleDensity"
          >
            <AppIcon name="density" :size="14" />
          </button>
          <button
            type="button"
            class="btn btn-sm"
            :disabled="refreshing"
            title="立即刷新状态"
            @click="onRefresh"
          >
            <AppIcon name="refresh" :size="14" :class="refreshing ? 'animate-spin' : ''" />
            <span class="hidden sm:inline">刷新</span>
          </button>
        </div>
      </header>

      <main id="main-content" class="scroll-area page-enter min-h-0 flex-1 p-4 lg:p-6">
        <RouterView />
      </main>
    </div>

    <CommandPalette
      :open="paletteOpen"
      :items="commandItems"
      @close="paletteOpen = false"
      @select="onCommand"
    />
  </div>
</template>
