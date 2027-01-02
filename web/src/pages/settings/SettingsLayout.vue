<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  MODEL_PARAM_KEYS,
  READONLY_LABELS,
  assign,
  buildPatch,
  emptyDraft,
  provideConfig,
  validateDraft,
  type ConfigContext,
  type EditableDraft,
} from '@/composables/configContext'
import { useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import { actionsApi, configApi, modelsApi, toMessage } from '@/api'
import type { ConfigData, TestAiResult } from '@/api/types'
import { logout } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import { useUnsavedGuard } from '@/composables/useUnsavedGuard'

const router = useRouter()

/* ------------------------------------------------------------------ *
 * 配置
 * ------------------------------------------------------------------ */





const config = ref<ConfigData | null>(null)
const draft = reactive<EditableDraft>(emptyDraft())
const loaded = ref<EditableDraft>(emptyDraft())
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const restartRequired = ref<string[]>([])


async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await configApi.get()
    config.value = data
    const editable = data.editable ?? {}
    assign(draft, editable)
    assign(loaded.value, editable)
    draft.openai_api_key = ''
    restartRequired.value = []
  } catch (err) {
    error.value = toMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
  void loadModels(false)
})

/* ------------------------------------------------------------------ *
 * 模型列表（GET /api/models）
 * ------------------------------------------------------------------ */

const modelIds = ref<string[]>([])
const modelsBaseUrl = ref('')
const modelsFetchedAt = ref('')
const modelsLoading = ref(false)
const modelsError = ref('')
/** 上游没返回列表或需要填非标准模型名时，退化为自由输入。 */
const customModel = ref(false)

const modelMissingFromList = computed(
  () => modelIds.value.length > 0 && !!draft.model && !modelIds.value.includes(draft.model),
)

async function loadModels(refresh: boolean) {
  modelsLoading.value = true
  modelsError.value = ''
  try {
    const data = await modelsApi.list(refresh)
    modelIds.value = data.ids ?? data.models?.map((m) => m.id) ?? []
    modelsBaseUrl.value = data.base_url ?? ''
    modelsFetchedAt.value = (data.fetched_at ?? '').replace('T', ' ').replace(/(\+|Z).*$/, '')
    // 列表里没有当前模型时自动切到手动输入，避免下拉框显示成空。
    if (modelIds.value.length && draft.model && !modelIds.value.includes(draft.model)) {
      customModel.value = true
    }
  } catch (err) {
    modelsError.value = `获取模型列表失败：${toMessage(err)}`
  } finally {
    modelsLoading.value = false
  }
}

/**
 * 只提交被修改的字段；数字字段留空视为「不修改」。
 * 具体语义（null / 布尔 false / 秘密字段）在 configContext.buildPatch 里，有单测钉住。
 */
const patch = computed(() => buildPatch(draft, loaded.value))

const dirty = computed(() => Object.keys(patch.value).length > 0)
useUnsavedGuard(dirty)

/** 重新加载会丢弃草稿，dirty 时必须先确认。 */
function reloadWithGuard() {
  if (dirty.value && !window.confirm('有未保存的修改，重新加载会丢弃它们。继续吗？')) return
  void load()
}

/**
 * 保存前的本地校验：后端 validateRanges 会拒的情况，先在界面上拦住。
 *
 * 目前只有一条：开了「提前安抚」却没有文案 —— 后端报的是
 * `early_reply_enabled requires a non-empty early_reply_text`，
 * 与其保存时弹错，不如直接把保存按钮禁用掉。
 */
const validationError = computed(() => validateDraft(draft))

/** 系统提示词的大屏编辑弹窗。 */
const promptOpen = ref(false)

/** 「模型参数」分组默认折叠。 */
const modelParamsOpen = ref(false)

/**
 * 折叠进「模型参数」里的字段（顺序即界面顺序）。
 * 列表同时用来算「有几项改了还没保存」——折叠着也能看出里面有未保存的改动。
 */
const modelParamsDirtyCount = computed(
  () => MODEL_PARAM_KEYS.filter((key) => draft[key] !== loaded.value[key]).length,
)

/** 密钥来源（后端只告诉我们有没有、从哪来，永远不下发密钥本身）。 */
const apiKeySource = computed(() => config.value?.openai_api_key_source ?? 'none')

const readonlyEntries = computed(() =>
  Object.entries(config.value?.readonly ?? {}).map(([key, value]) => ({
    key,
    label: READONLY_LABELS[key] ?? key,
    value: formatReadonly(value),
  })),
)

function formatReadonly(value: unknown): string {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? '是' : '否'
  return String(value)
}

async function save() {
  if (!dirty.value || saving.value) return
  if (validationError.value) {
    toast.error(validationError.value)
    return
  }
  saving.value = true
  restartRequired.value = []
  try {
    const baseUrlChanged = patch.value.openai_base_url !== undefined
    const keyChanged = patch.value.openai_api_key !== undefined
    const outcome = await configApi.update(patch.value)
    // 先用响应里的权威值就地对齐，再整体重新拉一次：
    // 保存涉及默认值补全、按群覆盖、只读派生项，只有重新 GET 才能保证界面与后端一致。
    assign(draft, outcome.editable)
    assign(loaded.value, outcome.editable)
    await load()
    restartRequired.value = outcome.restartRequired
    if (outcome.warnings.length > 0) {
      toast.warn(`已保存，但：${outcome.warnings.join('；')}`)
    }
    if (baseUrlChanged || keyChanged) {
      // 旧列表是从旧端点/旧密钥拉的，改了必须重新拉一次（很可能上一次就是 401）。
      void loadModels(true)
    }
    if (outcome.restartRequired.length > 0) {
      toast.warn(`已保存，但以下字段需要重启服务后完全生效：${outcome.restartRequired.join('、')}`)
    } else if (outcome.warnings.length === 0) {
      toast.success('配置已保存')
    }
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    saving.value = false
  }
}

/**
 * 清掉保存的密钥（= 变成未配置）。
 *
 * 密钥字段是「只进不出」的：接口永远不下发它，所以也没法靠「清空输入框」来表达，
 * 必须走这个显式动作。
 */
async function clearStoredKey() {
  if (saving.value) return
  saving.value = true
  try {
    const outcome = await configApi.update({ openai_api_key: '' })
    const editable = outcome.editable
    assign(draft, editable)
    assign(loaded.value, editable)
    draft.openai_api_key = ''
    await load()
    toast.warn('已清除密钥：在重新填写之前，模型调用都会失败')
    void loadModels(true)
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    saving.value = false
  }
}

function discard() {
  assign(draft, loaded.value)
  toast.info('已撤销未保存的修改')
}

/* ------------------------------------------------------------------ *
 * 运维动作
 * ------------------------------------------------------------------ */

const actionLoading = ref<'' | 'reconnect' | 'token' | 'reset'>('')
const resetConfigOpen = ref(false)

async function runAction(kind: 'reconnect' | 'token' | 'reset') {
  actionLoading.value = kind
  try {
    if (kind === 'reconnect') {
      await actionsApi.reconnect()
      toast.success('已请求强制重建 WS 连接')
    } else if (kind === 'token') {
      await actionsApi.reloadToken()
      toast.success('已请求刷新 access_token')
    } else {
      const outcome = await actionsApi.resetConfig()
      // 端点/密钥没有内置默认值兜底，重置后可能直接变成未配置 —— 后端会把后果写进 warnings。
      const warns = outcome?.warnings ?? []
      if (warns.length) {
        toast.warn(warns[0])
      } else {
        toast.success('已清空数据库配置覆盖，回到内置默认值')
      }
      resetConfigOpen.value = false
      await load()
    }
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    actionLoading.value = ''
  }
}

/* 测试 AI */
const aiOpen = ref(false)
const aiPrompt = ref('你好，请用一句话自我介绍。')
const aiRunning = ref(false)
const aiResult = ref<TestAiResult | null>(null)
const aiError = ref('')

async function runTestAi() {
  const prompt = aiPrompt.value.trim()
  if (!prompt || aiRunning.value) return
  aiRunning.value = true
  aiError.value = ''
  aiResult.value = null
  try {
    aiResult.value = await actionsApi.testAi(prompt)
  } catch (err) {
    aiError.value = toMessage(err)
  } finally {
    aiRunning.value = false
  }
}

function openTestAi() {
  aiOpen.value = true
  aiError.value = ''
  aiResult.value = null
}

/** 子页只能通过动作改这些 ref：直接赋值会被编译器当成 `.value =`。 */
function openPrompt() {
  promptOpen.value = true
}
function closePrompt() {
  promptOpen.value = false
}
function toggleCustomModel() {
  customModel.value = !customModel.value
}
function toggleModelParams() {
  modelParamsOpen.value = !modelParamsOpen.value
}
function closeTestAi() {
  aiOpen.value = false
}
function openResetConfig() {
  resetConfigOpen.value = true
}
function cancelResetConfig() {
  resetConfigOpen.value = false
}

/* 测试发送消息 */
const sendGroup = ref('')
const sendContent = ref('这是一条来自管理后台的测试消息。')
const sending = ref(false)
const sendResult = ref('')
const sendError = ref('')

async function runTestSend() {
  const groupOpenid = sendGroup.value.trim()
  const content = sendContent.value.trim()
  if (!groupOpenid || !content) {
    toast.error('请填写群 OpenID 与消息内容')
    return
  }
  sending.value = true
  sendResult.value = ''
  sendError.value = ''
  try {
    const result = await actionsApi.testSend(groupOpenid, content)
    sendResult.value = result?.message_id ?? ''
    toast.success('主动消息已提交')
  } catch (err) {
    sendError.value = toMessage(err)
  } finally {
    sending.value = false
  }
}

/* 退出登录 */
const loggingOut = ref(false)
async function onLogout() {
  loggingOut.value = true
  try {
    await logout()
    toast.success('已退出登录')
    await router.replace({ name: 'login' })
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    loggingOut.value = false
  }
}

// 子页面共用这一份状态。
//
// **必须提供 ref 本身，不能套 reactive 再解构**：reactive 会把 ref 解包成普通值，
// 子页 `const { promptOpen } = useConfig()` 拿到的就是那一刻的 boolean 快照，
// 之后布局改 ref 子页不会重渲染（弹窗打不开），模板里再赋值还会被编译成
// `promptOpen.value = true` → `Cannot create property 'value' on boolean 'false'`。
// 模板读取 ref 会自动解包；子页脚本里需要 `.value` 的地方已就地处理。
provideConfig({
  draft, loaded, config, error, loading, saving,
  dirty, validationError, restartRequired, apiKeySource, readonlyEntries, modelIds, modelsBaseUrl, modelsFetchedAt,
  modelsLoading, modelsError, customModel, modelMissingFromList, promptOpen, modelParamsOpen,
  modelParamsDirtyCount, actionLoading, resetConfigOpen, aiOpen, aiPrompt, aiRunning, aiResult,
  aiError, sendGroup, sendContent, sending, sendResult, sendError, loggingOut,
  openPrompt, closePrompt, toggleCustomModel, toggleModelParams, closeTestAi,
  openResetConfig, cancelResetConfig,
  save, discard, reload: load, clearStoredKey, loadModels, runAction, openTestAi, runTestAi,
  runTestSend, onLogout,
} as unknown as ConfigContext)

/** 设置页的子页面（嵌套路由）。 */
const SECTIONS = [
  { to: '/settings/provider', label: '模型与提示词', icon: 'cpu', group: '生成' },
  { to: '/settings/reply', label: '回复与人味', icon: 'chat', group: '生成' },
  { to: '/settings/capability', label: '能力', icon: 'bolt', group: '能力' },
  { to: '/settings/proactive', label: '主动消息', icon: 'clock', group: '能力' },
  { to: '/settings/connection', label: '接入与运维', icon: 'key', group: '运行' },
  { to: '/settings/system', label: '系统与诊断', icon: 'cog', group: '运行' },
] as const

type Section = (typeof SECTIONS)[number]

/** 左侧导航的分组：同一 group 的二级页必须相邻（顺序即展示顺序）。 */
const SECTION_GROUPS = SECTIONS.reduce<{ label: string; items: Section[] }[]>((groups, item) => {
  const last = groups[groups.length - 1]
  if (last && last.label === item.group) last.items.push(item)
  else groups.push({ label: item.group, items: [item] })
  return groups
}, [])

const dirtyCount = computed(() => Object.keys(patch.value).length)

</script>

<template>
  <div class="lg:grid lg:grid-cols-[13rem_minmax(0,1fr)] lg:items-start lg:gap-6">
    <!-- 左侧垂直导航：宽屏固定在内容区左侧，窄屏收成一条横向可滚动的目录 -->
    <aside class="mb-4 lg:sticky lg:top-6 lg:mb-0">
      <nav
        aria-label="设置分组"
        class="flex gap-1 overflow-x-auto rounded-2xl border border-slate-800/90 bg-slate-900/60 p-1.5 scrollbar-thin lg:flex-col lg:gap-0.5 lg:overflow-visible"
      >
        <template v-for="(group, index) in SECTION_GROUPS" :key="group.label">
          <p
            class="nav-group-label hidden lg:block"
            :class="index === 0 ? 'lg:pt-1' : ''"
          >
            {{ group.label }}
          </p>
          <RouterLink
            v-for="item in group.items"
            :key="item.to"
            :to="item.to"
            class="settings-nav-item"
            active-class="settings-nav-item-active"
          >
            <AppIcon :name="item.icon" :size="16" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </template>
      </nav>
    </aside>

    <div class="min-w-0 space-y-4">
      <p v-if="error" class="alert alert-error text-sm">
        {{ error }}
      </p>

      <div
        v-if="restartRequired.length > 0"
        class="alert alert-warn"
      >
        <AppIcon name="warning" :size="15" class="mt-0.5 text-amber-400" />
        <span>
          配置已保存，但以下字段需要重启服务后才会完全生效：
          <span class="mono">{{ restartRequired.join('、') }}</span>
        </span>
      </div>

      <p v-if="loading" class="py-10 text-center text-sm text-slate-500">加载中…</p>
      <RouterView v-else />

      <p
        v-if="validationError"
        class="alert alert-error"
      >
        <AppIcon name="warning" :size="15" class="mt-0.5 text-rose-400" />
        <span>{{ validationError }}（保存已禁用）</span>
      </p>

      <div
        class="sticky bottom-0 z-20 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-700/80 bg-slate-900/95 px-4 py-2.5 shadow-2xl backdrop-blur"
      >
        <span class="flex items-center gap-2 text-xs" :class="dirty ? 'text-amber-300' : 'text-slate-500'">
          <span
            class="h-2 w-2 rounded-full"
            :class="dirty ? 'bg-amber-400 pulse-dot' : 'bg-emerald-400/70'"
            aria-hidden="true"
          />
          {{ dirty ? `${dirtyCount} 项改动尚未保存` : '所有配置均已保存' }}
        </span>
        <div class="flex items-center gap-2">
          <button type="button" class="btn btn-ghost btn-sm" :disabled="!dirty || saving" @click="discard">
            放弃修改
          </button>
          <button type="button" class="btn btn-ghost btn-sm" :disabled="loading || saving" @click="reloadWithGuard">
            <AppIcon name="refresh" :size="14" />
            重新加载
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!dirty || saving || !!validationError"
            @click="save"
          >
            {{ saving ? '保存中…' : '保存修改' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
