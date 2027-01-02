<script setup lang="ts">
import { onMounted, ref } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import SelectMenu from '@/components/SelectMenu.vue'
import type { SelectMenuOption } from '@/components/selectMenu'
import { auditApi, toMessage } from '@/api'
import type { AdminAuditEntry } from '@/api'
import { toast } from '@/composables/useToast'

const METHOD_OPTIONS: SelectMenuOption[] = [
  { value: '', label: '全部方法' },
  { value: 'POST', label: 'POST' },
  { value: 'PUT', label: 'PUT' },
  { value: 'PATCH', label: 'PATCH' },
  { value: 'DELETE', label: 'DELETE' },
]

const items = ref<AdminAuditEntry[]>([])
const total = ref(0)
const loading = ref(false)
const error = ref('')
const actor = ref('')
const action = ref('')
const method = ref('')
const status = ref('')

function formatTime(value: string): string {
  if (!value) return '—'
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString()
}

function statusClass(status: number): string {
  if (status >= 500) return 'text-rose-300'
  if (status >= 400) return 'text-amber-300'
  if (status >= 300) return 'text-sky-300'
  return 'text-emerald-300'
}

function prettyDetail(raw: string): string {
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

async function load(append = false) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const offset = append ? items.value.length : 0
    const data = await auditApi.list({
      actor_id: actor.value.trim() || undefined,
      action: action.value.trim() || undefined,
      method: method.value || undefined,
      status: status.value ? Number(status.value) : undefined,
      limit: 100,
      offset,
    })
    items.value = append ? [...items.value, ...data.items] : data.items
    total.value = data.total
  } catch (err) {
    error.value = toMessage(err)
    toast.error(error.value)
  } finally {
    loading.value = false
  }
}

function search() {
  void load(false)
}

onMounted(() => load(false))
</script>

<template>
  <div class="space-y-4">
    <form class="card flex flex-wrap items-end gap-3 p-4" @submit.prevent="search">
      <div class="min-w-36 flex-1">
        <label class="label" for="audit-actor">操作者 ID</label>
        <input id="audit-actor" v-model="actor" class="input" placeholder="精确匹配" />
      </div>
      <div class="min-w-44 flex-[2]">
        <label class="label" for="audit-action">路径 / 动作</label>
        <input id="audit-action" v-model="action" class="input" placeholder="例如 /api/config" />
      </div>
      <div>
        <label class="label" for="audit-method">方法</label>
        <SelectMenu id="audit-method" v-model="method" class="w-32" size="sm" aria-label="请求方法" :options="METHOD_OPTIONS" />
      </div>
      <div>
        <label class="label" for="audit-status">状态码</label>
        <input id="audit-status" v-model="status" class="input w-24" inputmode="numeric" placeholder="全部" />
      </div>
      <button type="submit" class="btn btn-primary" :disabled="loading">
        <AppIcon name="search" :size="14" />
        查询
      </button>
      <button type="button" class="btn" :disabled="loading" @click="load(false)">
        <AppIcon name="refresh" :size="14" :class="loading ? 'animate-spin' : ''" />
        刷新
      </button>
    </form>

    <div v-if="error" class="flex items-start gap-2 rounded-lg border border-rose-500/40 bg-rose-950/40 px-3 py-2 text-xs text-rose-200">
      <AppIcon name="warning" :size="15" class="mt-0.5 shrink-0 text-rose-400" />
      <span>{{ error }}</span>
    </div>

    <section class="card overflow-hidden">
      <div class="flex items-center justify-between border-b border-slate-800 px-4 py-3">
        <h2 class="text-sm font-semibold text-slate-100">管理操作审计</h2>
        <span class="text-xs text-slate-500">共 {{ total }} 条</span>
      </div>
      <div v-if="items.length === 0 && !loading" class="px-4 py-10 text-center text-xs text-slate-500">
        没有符合条件的审计记录。
      </div>
      <div v-else class="divide-y divide-slate-800">
        <div v-for="item in items" :key="item.id" class="px-4 py-3">
          <div class="flex flex-wrap items-center gap-2">
            <span class="mono text-xs text-slate-400">{{ item.method }}</span>
            <span class="mono min-w-0 flex-1 truncate text-xs text-slate-200">{{ item.path }}</span>
            <span class="mono text-xs" :class="statusClass(item.status)">{{ item.status }}</span>
          </div>
          <div class="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-slate-500">
            <span>操作者：{{ item.actor_name || item.actor_id || 'anonymous' }}（{{ item.actor_role || item.actor_kind || '—' }}）</span>
            <span>IP：{{ item.ip || '—' }}</span>
            <span>{{ formatTime(item.created_at) }}</span>
          </div>
          <details v-if="item.detail" class="mt-2">
            <summary class="cursor-pointer text-[11px] text-slate-500 hover:text-slate-300">请求详情（已脱敏）</summary>
            <pre class="mono mt-2 max-h-60 overflow-auto rounded-lg border border-slate-800 bg-slate-950 p-2 text-[11px] text-slate-400">{{ prettyDetail(item.detail) }}</pre>
          </details>
        </div>
      </div>
      <div v-if="items.length < total" class="border-t border-slate-800 p-3 text-center">
        <button type="button" class="btn btn-sm" :disabled="loading" @click="load(true)">
          {{ loading ? '加载中…' : '加载更多' }}
        </button>
      </div>
    </section>
  </div>
</template>