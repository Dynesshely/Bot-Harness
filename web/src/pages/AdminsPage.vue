<script setup lang="ts">
import { onMounted, ref } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import SelectMenu from '@/components/SelectMenu.vue'
import type { SelectMenuOption } from '@/components/selectMenu'
import { adminApi, toMessage, tokensApi } from '@/api'
import type { AdminAPIToken, AdminRole, AdminUser } from '@/api'
import { toast } from '@/composables/useToast'

const ROLES: { value: AdminRole; label: string; hint: string }[] = [
  { value: 'owner', label: 'owner', hint: '全部权限，含管理员与 Token 管理' },
  { value: 'admin', label: 'admin', hint: '配置、删除、动作与审计，不含账号管理' },
  { value: 'operator', label: 'operator', hint: '日常运营与消息发送，不改配置' },
  { value: 'viewer', label: 'viewer', hint: '只读查看' },
]

const ROLE_OPTIONS: SelectMenuOption<AdminRole>[] = ROLES.map((r) => ({
  value: r.value,
  label: r.label,
  desc: r.hint,
}))

const SCOPES = [
  'status.read', 'config.read', 'config.write',
  'conversations.read', 'conversations.write', 'conversations.delete',
  'messages.read', 'messages.send', 'logs.read',
  'memories.read', 'memories.write', 'expressions.read', 'expressions.write',
  'affect.read', 'affect.write', 'join.read',
  'commitments.read', 'commitments.write', 'tasks.read', 'tasks.write',
  'groups.read', 'groups.write', 'media.read', 'actions.write',
  'audit.read', 'admins.manage', 'data.export', 'data.delete',
]

const admins = ref<AdminUser[]>([])
const tokens = ref<AdminAPIToken[]>([])
const loading = ref(false)
const error = ref('')

const username = ref('')
const password = ref('')
const displayName = ref('')
const role = ref<AdminRole>('viewer')
const creating = ref(false)

const tokenName = ref('')
const tokenRole = ref<AdminRole>('viewer')
const tokenScopes = ref<string[]>([])
const tokenExpires = ref('')
const creatingToken = ref(false)
const issuedToken = ref('')

function roleHint(value: AdminRole): string {
  return ROLES.find((r) => r.value === value)?.hint ?? ''
}

function formatTime(value: string): string {
  if (!value) return '—'
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString()
}

async function reload() {
  loading.value = true
  error.value = ''
  try {
    const [users, list] = await Promise.all([adminApi.list(), tokensApi.list()])
    admins.value = users
    tokens.value = list
  } catch (err) {
    error.value = toMessage(err)
    toast.error(error.value)
  } finally {
    loading.value = false
  }
}

async function createAdmin() {
  if (creating.value) return
  const name = username.value.trim()
  if (!name || password.value.length < 8) {
    toast.error('用户名必填，密码至少 8 位')
    return
  }
  creating.value = true
  try {
    await adminApi.create({
      username: name,
      password: password.value,
      display_name: displayName.value.trim() || undefined,
      role: role.value,
    })
    toast.success('管理员已创建')
    username.value = ''
    password.value = ''
    displayName.value = ''
    role.value = 'viewer'
    await reload()
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    creating.value = false
  }
}

async function updateAdmin(user: AdminUser, patch: { role?: AdminRole; disabled?: boolean }) {
  try {
    await adminApi.update(user.id, patch)
    toast.success('已更新')
    await reload()
  } catch (err) {
    toast.error(toMessage(err))
    await reload()
  }
}

async function removeAdmin(user: AdminUser) {
  if (!window.confirm(`确定删除管理员「${user.username}」？`)) return
  try {
    await adminApi.remove(user.id)
    toast.success('已删除')
    await reload()
  } catch (err) {
    toast.error(toMessage(err))
  }
}

function toggleScope(scope: string) {
  tokenScopes.value = tokenScopes.value.includes(scope)
    ? tokenScopes.value.filter((s) => s !== scope)
    : [...tokenScopes.value, scope]
}

async function createToken() {
  if (creatingToken.value) return
  const name = tokenName.value.trim()
  if (!name) {
    toast.error('请填写 Token 名称')
    return
  }
  creatingToken.value = true
  issuedToken.value = ''
  try {
    const result = await tokensApi.create({
      name,
      role: tokenRole.value,
      scopes: tokenScopes.value.length > 0 ? tokenScopes.value : undefined,
      expires_at: tokenExpires.value ? new Date(tokenExpires.value).toISOString() : undefined,
    })
    issuedToken.value = result.token
    toast.success('API Token 已创建，请立即复制保存')
    tokenName.value = ''
    tokenScopes.value = []
    tokenExpires.value = ''
    await reload()
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    creatingToken.value = false
  }
}

async function revokeToken(token: AdminAPIToken) {
  if (!window.confirm(`确定吊销 Token「${token.name}」？吊销后立即失效。`)) return
  try {
    await tokensApi.revoke(token.id)
    toast.success('已吊销')
    await reload()
  } catch (err) {
    toast.error(toMessage(err))
  }
}

async function copyIssued() {
  try {
    await navigator.clipboard.writeText(issuedToken.value)
    toast.success('已复制')
  } catch {
    toast.error('复制失败，请手动选择复制')
  }
}

onMounted(reload)
</script>

<template>
  <div class="space-y-5">
    <div v-if="error" class="flex items-start gap-2 rounded-lg border border-rose-500/40 bg-rose-950/40 px-3 py-2 text-xs text-rose-200">
      <AppIcon name="warning" :size="15" class="mt-0.5 shrink-0 text-rose-400" />
      <span>{{ error }}</span>
    </div>

    <section class="card p-4">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">管理员账号</h2>
          <p class="mt-1 text-xs text-slate-500">按角色授予后台权限；Admin Token（bootstrap owner）始终可用。</p>
        </div>
        <button type="button" class="btn btn-sm" :disabled="loading" @click="reload">
          <AppIcon name="refresh" :size="14" :class="loading ? 'animate-spin' : ''" />
          刷新
        </button>
      </div>

      <div v-if="admins.length === 0" class="rounded-lg border border-dashed border-slate-800 px-4 py-6 text-center text-xs text-slate-500">
        还没有命名管理员账号，可在下方创建。
      </div>
      <div v-else class="space-y-2">
        <div v-for="user in admins" :key="user.id" class="flex flex-wrap items-center gap-3 rounded-lg border border-slate-800 bg-slate-950/40 px-3 py-2.5">
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm text-slate-200">
              {{ user.username }}
              <span v-if="user.display_name" class="text-slate-500">（{{ user.display_name }}）</span>
              <span v-if="user.disabled" class="ml-2 rounded bg-rose-500/15 px-1.5 py-0.5 text-[11px] text-rose-300">已禁用</span>
            </p>
            <p class="mt-0.5 text-[11px] text-slate-600">
              创建于 {{ formatTime(user.created_at) }} · 最近登录 {{ formatTime(user.last_login_at) }}
            </p>
          </div>
          <SelectMenu
            :model-value="user.role"
            size="sm"
            aria-label="角色"
            :options="ROLE_OPTIONS"
            @change="(value) => updateAdmin(user, { role: value })"
          />
          <button type="button" class="btn btn-sm" @click="updateAdmin(user, { disabled: !user.disabled })">
            {{ user.disabled ? '启用' : '禁用' }}
          </button>
          <button type="button" class="btn btn-sm text-rose-300" @click="removeAdmin(user)">删除</button>
        </div>
      </div>

      <form class="mt-4 grid gap-3 border-t border-slate-800 pt-4 sm:grid-cols-2" @submit.prevent="createAdmin">
        <div>
          <label class="label" for="new-admin-username">用户名</label>
          <input id="new-admin-username" v-model="username" class="input" autocomplete="off" placeholder="3-64 位字母/数字/_.-" />
        </div>
        <div>
          <label class="label" for="new-admin-display">显示名</label>
          <input id="new-admin-display" v-model="displayName" class="input" autocomplete="off" placeholder="可选" />
        </div>
        <div>
          <label class="label" for="new-admin-password">初始密码</label>
          <input id="new-admin-password" v-model="password" class="input" type="password" autocomplete="new-password" placeholder="至少 8 位" />
        </div>
        <div>
          <label class="label" for="new-admin-role">角色</label>
          <SelectMenu id="new-admin-role" v-model="role" :options="ROLE_OPTIONS" />
          <p class="field-hint">{{ roleHint(role) }}</p>
        </div>
        <div class="sm:col-span-2">
          <button type="submit" class="btn btn-primary" :disabled="creating">
            {{ creating ? '创建中…' : '创建管理员' }}
          </button>
        </div>
      </form>
    </section>

    <section class="card p-4">
      <h2 class="text-sm font-semibold text-slate-100">API Token</h2>
      <p class="mt-1 text-xs text-slate-500">用于脚本/集成调用后台 API；Token 只在创建时显示一次，服务端只保存哈希。</p>

      <div v-if="issuedToken" class="mt-3 rounded-lg border border-amber-500/40 bg-amber-950/30 p-3">
        <p class="text-xs text-amber-200">请立即保存此 Token，关闭后无法再次查看：</p>
        <div class="mt-2 flex items-center gap-2">
          <code class="mono flex-1 overflow-x-auto rounded bg-slate-950 px-2 py-1.5 text-xs text-amber-100">{{ issuedToken }}</code>
          <button type="button" class="btn btn-sm" @click="copyIssued">复制</button>
        </div>
      </div>

      <div v-if="tokens.length === 0" class="mt-3 rounded-lg border border-dashed border-slate-800 px-4 py-6 text-center text-xs text-slate-500">
        暂无 API Token。
      </div>
      <div v-else class="mt-3 space-y-2">
        <div v-for="token in tokens" :key="token.id" class="flex flex-wrap items-center gap-3 rounded-lg border border-slate-800 bg-slate-950/40 px-3 py-2.5">
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm text-slate-200">
              {{ token.name }}
              <span class="ml-2 rounded bg-slate-800 px-1.5 py-0.5 text-[11px] text-slate-400">{{ token.role }}</span>
              <span v-if="token.revoked" class="ml-1 rounded bg-rose-500/15 px-1.5 py-0.5 text-[11px] text-rose-300">已吊销</span>
            </p>
            <p class="mt-0.5 text-[11px] text-slate-600">
              scopes: {{ token.scopes || '按角色' }} · 过期: {{ token.expires_at || '永不' }} · 最近使用: {{ formatTime(token.last_used_at) }}
            </p>
          </div>
          <button v-if="!token.revoked" type="button" class="btn btn-sm text-rose-300" @click="revokeToken(token)">吊销</button>
        </div>
      </div>

      <form class="mt-4 grid gap-3 border-t border-slate-800 pt-4 sm:grid-cols-3" @submit.prevent="createToken">
        <div>
          <label class="label" for="new-token-name">名称</label>
          <input id="new-token-name" v-model="tokenName" class="input" autocomplete="off" placeholder="例如 监控脚本" />
        </div>
        <div>
          <label class="label" for="new-token-role">角色</label>
          <SelectMenu id="new-token-role" v-model="tokenRole" :options="ROLE_OPTIONS" />
        </div>
        <div>
          <label class="label" for="new-token-expires">过期时间（可选）</label>
          <input id="new-token-expires" v-model="tokenExpires" class="input" type="datetime-local" />
        </div>
        <div class="sm:col-span-3">
          <p class="label">Scopes（可选；不选则使用角色全部权限）</p>
          <div class="flex max-h-40 flex-wrap gap-2 overflow-y-auto rounded-lg border border-slate-800 bg-slate-950/40 p-2">
            <label v-for="scope in SCOPES" :key="scope" class="flex cursor-pointer items-center gap-1.5 rounded px-1.5 py-0.5 text-[11px] text-slate-400 hover:text-slate-200">
              <input type="checkbox" :checked="tokenScopes.includes(scope)" @change="toggleScope(scope)" />
              <span class="mono">{{ scope }}</span>
            </label>
          </div>
        </div>
        <div class="sm:col-span-3">
          <button type="submit" class="btn btn-primary" :disabled="creatingToken">
            {{ creatingToken ? '创建中…' : '创建 Token' }}
          </button>
        </div>
      </form>
    </section>
  </div>
</template>