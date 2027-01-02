<script setup lang="ts">
import { computed, ref } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import { complianceApi, toMessage } from '@/api'
import type { ComplianceTarget } from '@/api'
import { can } from '@/stores/auth'
import { toast } from '@/composables/useToast'

type TargetMode = 'group' | 'member' | 'user' | 'conversation'

const MODES: { value: TargetMode; label: string; hint: string }[] = [
  { value: 'group', label: '按群', hint: 'group_openid：导出/删除该群全部会话与记录' },
  { value: 'member', label: '按成员', hint: 'member_openid：导出/删除该成员在当前数据中的记录' },
  { value: 'user', label: '按用户', hint: 'user_openid：私聊用户或成员 openid' },
  { value: 'conversation', label: '按会话', hint: 'conversation_id：单个会话（含会话摘要）' },
]

const mode = ref<TargetMode>('group')
const value = ref('')
const confirmText = ref('')
const exporting = ref(false)
const deleting = ref(false)
const error = ref('')
const exported = ref<Record<string, unknown> | null>(null)
const exportText = ref('')

const target = computed<ComplianceTarget>(() => {
  const v = value.value.trim()
  switch (mode.value) {
    case 'group': return { group_openid: v }
    case 'member': return { member_openid: v }
    case 'user': return { user_openid: v }
    case 'conversation': return { conversation_id: v }
  }
  return {}
})

const canExport = computed(() => can('data.export'))
const canDelete = computed(() => can('data.delete'))
const canSubmit = computed(() => canExport.value && value.value.trim() !== '')
const canConfirmDelete = computed(() =>
  canDelete.value && value.value.trim() !== '' && confirmText.value.trim() === value.value.trim())

function onModeChange() {
  confirmText.value = ''
  error.value = ''
}

async function doExport() {
  if (!canSubmit.value || exporting.value) return
  exporting.value = true
  error.value = ''
  exported.value = null
  exportText.value = ''
  try {
    const data = await complianceApi.export(target.value)
    exported.value = data
    exportText.value = JSON.stringify(data, null, 2)
    toast.success('导出完成')
  } catch (err) {
    error.value = toMessage(err)
    toast.error(error.value)
  } finally {
    exporting.value = false
  }
}

function downloadExport() {
  if (!exportText.value) return
  const blob = new Blob([exportText.value], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `bot-harness-compliance-${mode.value}-${Date.now()}.json`
  link.click()
  URL.revokeObjectURL(url)
}

async function doDelete() {
  if (!canConfirmDelete.value || deleting.value) return
  if (!window.confirm('确认永久删除该主体的全部相关数据？此操作不可恢复（审计日志会保留）。')) return
  deleting.value = true
  error.value = ''
  try {
    const result = await complianceApi.remove(target.value)
    toast.success('删除完成')
    exported.value = { deleted: result.deleted, target: result.target }
    exportText.value = JSON.stringify(result, null, 2)
    confirmText.value = ''
  } catch (err) {
    error.value = toMessage(err)
    toast.error(error.value)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <section class="card p-4">
      <h2 class="text-sm font-semibold text-slate-100">数据合规</h2>
      <p class="mt-1 text-xs text-slate-500">
        按主体导出或永久删除对话、记录、记忆、任务、身份等数据；导出不会包含媒体二进制，可凭 media_id 通过媒体接口获取。删除操作会写入管理审计日志。
      </p>
      <div class="mt-3 flex flex-wrap gap-2">
        <button
          v-for="m in MODES"
          :key="m.value"
          type="button"
          class="cursor-pointer rounded-md px-2.5 py-1.5 text-xs transition"
          :class="mode === m.value ? 'bg-slate-800 text-slate-100' : 'bg-slate-900/60 text-slate-400 hover:text-slate-200'"
          @click="mode = m.value; onModeChange()"
        >
          {{ m.label }}
        </button>
      </div>
      <div class="mt-3 grid gap-3 sm:grid-cols-[1fr_auto]">
        <div>
          <label class="label" for="compliance-value">{{ MODES.find((m) => m.value === mode)?.label }} 标识</label>
          <input
            id="compliance-value"
            v-model="value"
            class="input mono"
            placeholder="openid / conversation_id"
            spellcheck="false"
            autocomplete="off"
          />
          <p class="field-hint">{{ MODES.find((m) => m.value === mode)?.hint }}</p>
        </div>
        <div class="flex items-end">
          <button type="button" class="btn btn-primary" :disabled="!canSubmit || exporting" @click="doExport">
            {{ exporting ? '导出中…' : '导出数据' }}
          </button>
        </div>
      </div>
      <p v-if="!canExport" class="mt-2 text-xs text-amber-300">当前账号没有 data.export 权限。</p>
    </section>

    <div v-if="error" class="flex items-start gap-2 rounded-lg border border-rose-500/40 bg-rose-950/40 px-3 py-2 text-xs text-rose-200">
      <AppIcon name="warning" :size="15" class="mt-0.5 shrink-0 text-rose-400" />
      <span>{{ error }}</span>
    </div>

    <section v-if="exported" class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 px-4 py-3">
        <h3 class="text-sm font-semibold text-slate-100">导出结果</h3>
        <button type="button" class="btn btn-sm" @click="downloadExport">
          <AppIcon name="copy" :size="14" />
          下载 JSON
        </button>
      </div>
      <pre class="mono max-h-96 overflow-auto p-4 text-[11px] leading-relaxed text-slate-400">{{ exportText }}</pre>
    </section>

    <section class="card border-rose-500/30 p-4">
      <h2 class="text-sm font-semibold text-rose-200">删除主体数据</h2>
      <p class="mt-1 text-xs text-slate-500">
        此操作在当前事务内删除所有匹配行并立即清理未引用媒体，不可恢复。为防误操作，请输入上方标识原文确认。
      </p>
      <div v-if="!canDelete" class="mt-2 text-xs text-amber-300">当前账号没有 data.delete 权限。</div>
      <div v-else class="mt-3 flex flex-wrap items-end gap-3">
        <div class="min-w-60 flex-1">
          <label class="label" for="compliance-confirm">输入标识原文确认</label>
          <input
            id="compliance-confirm"
            v-model="confirmText"
            class="input mono"
            :placeholder="value.trim() || '先填写上方标识'"
            spellcheck="false"
            autocomplete="off"
          />
        </div>
        <button type="button" class="btn bg-rose-600 text-white hover:bg-rose-500" :disabled="!canConfirmDelete || deleting" @click="doDelete">
          {{ deleting ? '删除中…' : '永久删除' }}
        </button>
      </div>
    </section>
  </div>
</template>
