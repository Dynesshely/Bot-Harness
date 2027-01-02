<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import CopyButton from '@/components/CopyButton.vue'
import HelpTip from '@/components/HelpTip.vue'
import SelectMenu from '@/components/SelectMenu.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import ToggleField from '@/components/ToggleField.vue'
import { groupsApi, policiesApi, toMessage } from '@/api'
import type {
  ContextMode,
  ContextScope,
  GroupOverride,
  Policies,
  QuoteReplyMode,
  TriggerMode,
} from '@/api/types'
import { toast } from '@/composables/useToast'
import {
  toGroupOverridePayload,
  type OverrideBoolKey,
  type OverrideLevelKey,
} from '@/utils/policy'
import { contextModeBadge, triggerModeBadge } from '@/utils/badges'
import type { BadgeInfo } from '@/utils/badges'

const TRIGGER_OPTIONS: { value: TriggerMode; title: string; desc: string }[] = [
  {
    value: 'at_only',
    title: '仅 @机器人 才回复',
    desc: '对应 E1：只有 @机器人 的消息触发回复，平台默认权限下可用。',
  },
  {
    value: 'all_messages',
    title: '群内任意消息都回复',
    desc: '对应 E2：群内任意消息触发回复，需平台授予群全量消息权限。',
  },
]

const CONTEXT_OPTIONS: { value: ContextMode; title: string; desc: string }[] = [
  {
    value: 'per_member',
    title: '每个成员独立上下文',
    desc: '对应 C1：以 group_openid + member_openid 隔离，成员之间互不可见。',
  },
  {
    value: 'shared',
    title: '整群共享上下文',
    desc: '对应 C2：全群共用一份记忆，需要群全量消息权限。',
  },
]

/** 上下文范围：模型能看到多少群内容。 */
const SCOPE_OPTIONS: { value: ContextScope; title: string; desc: string }[] = [
  {
    value: 'addressed_only',
    title: '只含 @机器人的对话',
    desc: '模型只看到和它有关的那些轮次，最省 token，也最不容易被群聊带偏。',
  },
  {
    value: 'include_unaddressed',
    title: '包含群内未 @ 的消息',
    desc: '机器人即使不接话，也能"听到"群里在聊什么；其它机器人的发言同样计入。它仍然只按触发模式决定要不要回复。',
  },
]

const original = ref<Policies | null>(null)
const loading = ref(false)
const saving = ref(false)
const error = ref('')

const draft = reactive({
  trigger_mode: 'at_only' as TriggerMode,
  context_mode: 'per_member' as ContextMode,
  context_scope: 'addressed_only' as ContextScope,
  group_allowlist: '',
  member_allowlist: '',
  admin_openids: '',
  blocked_keywords: '',
  reply_to_bots: true,
  quote_reply_mode: 'occasionally' as QuoteReplyMode,
  group_overrides: [] as GroupOverride[],
})

/* ------------------------------------------------------------------ *
 * 群名与搜索
 * ------------------------------------------------------------------ */

/** openid → 群名；查不到的键就是没有名字，渲染时回退 openid。 */
const groupNames = ref<Record<string, string>>({})
const namesLoading = ref(false)
const search = ref('')
let namesTimer: number | null = null
let namesController: AbortController | null = null

/** 群卡片 + 群白名单里出现的 openid（去重、排序）。 */
const knownGroupOpenids = computed(() => {
  const ids = new Set<string>()
  for (const row of draft.group_overrides) {
    const id = row.group_openid.trim()
    if (id) ids.add(id)
  }
  for (const id of parseList(draft.group_allowlist)) {
    if (id) ids.add(id)
  }
  // openid 是 ASCII，用普通比较即可（localeCompare 会撞上隐私扫描的 *.local 规则）。
  return Array.from(ids).sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))
})

/** 上一次请求过的 openid 集合：值没变就不重复拉（保存/编辑群号不会刷接口）。 */
let lastRequestedKey = ''

/**
 * 批量拉群名。后端单次最多 100 个 openid，失败只是没有名字 —— 页面照样可用。
 * 后端接口还没上时（404 / 501）同样静默回退，不弹错。
 * force = true 用于「重新加载」，忽略去重。
 */
async function loadGroupNames(force = false) {
  const openids = knownGroupOpenids.value
  if (openids.length === 0) {
    groupNames.value = {}
    lastRequestedKey = ''
    return
  }
  const key = openids.join(',')
  if (!force && key === lastRequestedKey) return
  lastRequestedKey = key
  namesController?.abort()
  const current = new AbortController()
  namesController = current
  namesLoading.value = true
  try {
    // 后端单次最多 100 个 openid：分批取，覆盖上千个群也不会只剩前 100 个有名字。
    const merged: Record<string, string> = {}
    for (let start = 0; start < openids.length; start += 100) {
      const batch = openids.slice(start, start + 100)
      const names = await groupsApi.names(batch, current.signal)
      Object.assign(merged, names)
      if (current.signal.aborted) return
    }
    groupNames.value = { ...groupNames.value, ...merged }
  } catch {
    // 静默：群名只是展示优化，失败就继续显示 openid。
  } finally {
    if (namesController === current) {
      namesController = null
      namesLoading.value = false
    }
  }
}

/** openid 变化（新增覆盖、改白名单）后重新拉名字，去抖避免每敲一个字就发请求。 */
function scheduleLoadNames() {
  if (namesTimer !== null) window.clearTimeout(namesTimer)
  namesTimer = window.setTimeout(() => void loadGroupNames(), 320)
}

watch(knownGroupOpenids, () => scheduleLoadNames(), { immediate: true })

onBeforeUnmount(() => {
  if (namesTimer !== null) window.clearTimeout(namesTimer)
  namesController?.abort()
})

function groupName(openid: string): string {
  return groupNames.value[openid] ?? ''
}

function groupTitle(openid: string): string {
  const name = groupName(openid)
  const id = openid.trim()
  if (!id) return '未填写群 OpenID'
  if (!name) return id
  return `${name} (${id.slice(0, 8)}…)`
}

const searchTerm = computed(() => search.value.trim().toLowerCase())

/** 卡片列表：编号保持草稿里的下标（保存/删除都用原下标）。 */
const overrideCards = computed(() =>
  draft.group_overrides
    .map((row, index) => ({ row, index }))
    .filter(({ row }) => {
      const term = searchTerm.value
      if (!term) return true
      const id = row.group_openid.trim()
      const name = groupName(id)
      return id.toLowerCase().includes(term) || name.toLowerCase().includes(term)
    }),
)

/* ------------------------------------------------------------------ *
 * 覆盖字段的下拉选项
 * ------------------------------------------------------------------ */

const FOLLOW_GLOBAL = { value: '', label: '跟随全局' }

const ENABLED_OPTIONS = [
  { value: '', label: '跟随默认（启用）' },
  { value: 'true', label: '启用' },
  { value: 'false', label: '暂停' },
]

const TRIGGER_OVERRIDE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'at_only', label: '仅 @机器人' },
  { value: 'all_messages', label: '群内任意消息' },
]

const CONTEXT_OVERRIDE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'per_member', label: '每人独立' },
  { value: 'shared', label: '整群共享' },
]

const SCOPE_OVERRIDE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'addressed_only', label: '仅 @ 对话' },
  { value: 'include_unaddressed', label: '含未 @ 消息' },
]

const BOOL_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'true', label: '开启' },
  { value: 'false', label: '关闭' },
]

const PROACTIVE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'off', label: '关闭' },
  { value: 'auto', label: '自动' },
]

const HUMANIZE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'off', label: 'off' },
  { value: 'soft', label: 'soft' },
  { value: 'medium', label: 'medium' },
  { value: 'strong', label: 'strong' },
]

const INJECT_MODE_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'off', label: 'off' },
  { value: 'line', label: 'line' },
  { value: 'full', label: 'full' },
]

const REPLY_TO_BOTS_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'true', label: '回复其它 bot' },
  { value: 'false', label: '不回复 bot' },
]

/** 按群覆盖仍写旧的布尔：true = 偶尔引用，false = 不引用。 */
const QUOTE_REPLY_OPTIONS = [
  FOLLOW_GLOBAL,
  { value: 'true', label: '引用回复' },
  { value: 'false', label: '不引用' },
]

/** 全局引用频率分档（never / occasionally / often）。 */
const QUOTE_REPLY_MODE_OPTIONS = [
  { value: 'never', label: 'never · 不引用' },
  { value: 'occasionally', label: 'occasionally · 约 30%（默认）' },
  { value: 'often', label: 'often · 约 70%' },
]

/** 卡片头的启用徽章：null = 跟随默认（启用），false = 该群暂停。 */
function overrideEnabledBadge(row: GroupOverride): BadgeInfo {
  if (row.enabled === false) return { label: '已暂停', tone: 'amber' }
  if (row.enabled === true) return { label: '已启用', tone: 'emerald' }
  return { label: '跟随默认 · 启用', tone: 'sky' }
}

/** 三态布尔覆盖的当前值（null → ''，其余转成 'true' / 'false'）。 */
function boolValue(row: GroupOverride, key: OverrideBoolKey): string {
  const value = row[key]
  return value === null || value === undefined ? '' : String(value)
}

function parseList(text: string): string[] {
  return Array.from(
    new Set(
      text
        .split(/[\n,，;；]+/)
        .map((item) => item.trim())
        .filter(Boolean),
    ),
  )
}

function joinList(list?: string[] | null): string {
  return (list ?? []).join('\n')
}

function sameList(a?: string[] | null, b?: string[] | null): boolean {
  return JSON.stringify(a ?? []) === JSON.stringify(b ?? [])
}

function syncFrom(data: Policies) {
  draft.trigger_mode = data.trigger_mode ?? 'at_only'
  draft.context_mode = data.context_mode ?? 'per_member'
  draft.context_scope = data.context_scope ?? 'addressed_only'
  draft.group_allowlist = joinList(data.group_allowlist)
  draft.member_allowlist = joinList(data.member_allowlist)
  draft.admin_openids = joinList(data.admin_openids)
  draft.blocked_keywords = joinList(data.blocked_keywords)
  draft.reply_to_bots = data.reply_to_bots ?? true
  // 老后端只下发布尔：true = 偶尔引用，false = 不引用。
  draft.quote_reply_mode = data.quote_reply_mode ?? (data.quote_reply === false ? 'never' : 'occasionally')
  draft.group_overrides = (data.group_overrides ?? []).map((item) => ({ ...item }))
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await policiesApi.get()
    original.value = data
    syncFrom(data)
    // 群名与策略数据一起刷新（watch 会去抖，首次直接拉一次更快出名字）。
    void loadGroupNames(true)
  } catch (err) {
    error.value = toMessage(err)
  } finally {
    loading.value = false
  }
}



/** 变化的字段（只提交被修改的字段，减少误覆盖）。 */
const patch = computed<Partial<Policies>>(() => {
  const source = original.value
  if (!source) return {}
  const changed: Partial<Policies> = {}
  if (draft.trigger_mode !== source.trigger_mode) changed.trigger_mode = draft.trigger_mode
  if (draft.context_mode !== source.context_mode) changed.context_mode = draft.context_mode
  if (draft.context_scope !== source.context_scope) changed.context_scope = draft.context_scope

  const groupAllow = parseList(draft.group_allowlist)
  if (!sameList(groupAllow, source.group_allowlist)) changed.group_allowlist = groupAllow
  const memberAllow = parseList(draft.member_allowlist)
  if (!sameList(memberAllow, source.member_allowlist)) changed.member_allowlist = memberAllow
  const admins = parseList(draft.admin_openids)
  if (!sameList(admins, source.admin_openids)) changed.admin_openids = admins
  const keywords = parseList(draft.blocked_keywords)
  if (!sameList(keywords, source.blocked_keywords)) changed.blocked_keywords = keywords
  if (draft.reply_to_bots !== (source.reply_to_bots ?? true)) changed.reply_to_bots = draft.reply_to_bots
  // 只提交新键：旧布尔由后端在保存时自动镜像，两个键同时提交会因 map 迭代顺序
  // 产生不确定结果。
  const sourceQuoteMode =
    source.quote_reply_mode ?? (source.quote_reply === false ? 'never' : 'occasionally')
  if (draft.quote_reply_mode !== sourceQuoteMode) changed.quote_reply_mode = draft.quote_reply_mode

  if (JSON.stringify(draft.group_overrides) !== JSON.stringify(source.group_overrides ?? [])) {
    // 透传式重建：只 trim 群号 + 可空枚举补 null，其余字段（含 D-035 的七项能力覆盖）
    // 原样带上。之前按白名单重建，改任意一张卡片就会静默抹掉这些字段。
    changed.group_overrides = toGroupOverridePayload(draft.group_overrides)
  }
  return changed
})

const dirty = computed(() => Object.keys(patch.value).length > 0)

const emptyOverride = computed(
  () => draft.group_overrides.some((item) => !item.group_openid || !item.group_openid.trim()),
)

const warnings = computed(() => original.value?.warnings ?? [])

/** 页面分区（左侧锚点轨的条目；顺序与页面顺序一致）。 */
interface PolicySection {
  id: string
  label: string
  /** 只有平台返回了群权限事实时才显示这一项。 */
  needsPlatform?: boolean
}

const SECTIONS: PolicySection[] = [
  { id: 'policy-platform', label: '平台权限', needsPlatform: true },
  { id: 'policy-trigger', label: '触发模式' },
  { id: 'policy-context', label: '上下文模式' },
  { id: 'policy-scope', label: '上下文范围' },
  { id: 'policy-quote', label: '引用回复' },
  { id: 'policy-bots', label: '机器人共存' },
  { id: 'policy-lists', label: '名单与屏蔽词' },
  { id: 'policy-overrides', label: '按群覆盖' },
]

const showPlatform = computed(() => (original.value?.platform?.known_groups ?? 0) > 0)
const visibleSections = computed(() => SECTIONS.filter((item) => !item.needsPlatform || showPlatform.value))

const activeSection = ref<string>(SECTIONS[1].id)
let sectionObserver: IntersectionObserver | null = null

// 每次重新读取策略后，高亮回到最上面的分区（滚动位置也回到顶部）。
watch(original, () => {
  activeSection.value = visibleSections.value[0]?.id ?? activeSection.value
})

/**
 * 分区轨的高亮跟随滚动：观察每个分区在内容滚动容器里的可见性，取最靠上的那个。
 * jsdom / 老浏览器没有 IntersectionObserver 时直接跳过（高亮停在点击 / 默认值上）。
 */
function observeSections() {
  if (typeof IntersectionObserver === 'undefined' || typeof document === 'undefined') return
  const root = document.querySelector('main.scroll-area')
  sectionObserver = new IntersectionObserver(
    (entries) => {
      const visible = entries
        .filter((entry) => entry.isIntersecting)
        .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
      const id = visible[0]?.target.id
      if (id) activeSection.value = id
    },
    { root, rootMargin: '-96px 0px -55% 0px', threshold: [0, 0.1] },
  )
  for (const item of SECTIONS) {
    const el = document.getElementById(item.id)
    if (el) sectionObserver.observe(el)
  }
}

onMounted(() => {
  void load()
  void nextTick(observeSections)
})

onBeforeUnmount(() => {
  sectionObserver?.disconnect()
  sectionObserver = null
})

const contextScopeBadge = computed<BadgeInfo>(() =>
  original.value?.context_scope === 'include_unaddressed'
    ? { label: '上下文含未 @ 消息', tone: 'violet' }
    : { label: '上下文仅 @ 对话', tone: 'slate' },
)

/** 平台侧权限：已开放全量的群数量。 */
const fullAccessGroups = computed(() => original.value?.platform?.full_access_groups ?? [])
const limitedGroups = computed(() => original.value?.platform?.limited_groups ?? [])
const platformBadge = computed<BadgeInfo>(() => {
  const total = original.value?.platform?.known_groups ?? 0
  if (total === 0) return { label: '平台权限未知', tone: 'slate' }
  if (limitedGroups.value.length === 0) {
    return { label: `${fullAccessGroups.value.length} 个群已开放全量`, tone: 'emerald' }
  }
  if (fullAccessGroups.value.length === 0) {
    return { label: `${limitedGroups.value.length} 个群仅 @机器人`, tone: 'amber' }
  }
  return {
    label: `${fullAccessGroups.value.length} 全量 / ${limitedGroups.value.length} 仅@`,
    tone: 'sky',
  }
})

async function save() {
  if (!dirty.value || saving.value) return
  if (emptyOverride.value) {
    toast.error('按群覆盖中存在未填写 group_openid 的群卡片')
    return
  }
  saving.value = true
  try {
    const updated = await policiesApi.update(patch.value)
    original.value = updated
    syncFrom(updated)
    toast.success('策略已保存')
    if (updated.warnings && updated.warnings.length > 0) {
      for (const warning of updated.warnings) toast.warn(warning)
    }
  } catch (err) {
    toast.error(toMessage(err))
  } finally {
    saving.value = false
  }
}

function reset() {
  if (original.value) syncFrom(original.value)
  toast.info('已撤销未保存的修改')
}

function addOverride() {
  draft.group_overrides.push({
    group_openid: '',
    enabled: true,
    trigger_mode: null,
    context_mode: null,
    polish: null,
    affect: null,
    affect_inject_mode: null,
    join_gate: null,
    rate_limit_group_qpm: null,
  })
  // 新卡片是空的 openid；清掉搜索，否则它可能被过滤掉、看起来像「点了没反应」。
  search.value = ''
}

function removeOverride(index: number) {
  draft.group_overrides.splice(index, 1)
}

function setOverrideTrigger(row: GroupOverride, value: string) {
  row.trigger_mode = value === '' ? null : (value as TriggerMode)
}

function setOverrideContext(row: GroupOverride, value: string) {
  row.context_mode = value === '' ? null : (value as ContextMode)
}

function setOverrideScope(row: GroupOverride, value: string) {
  row.context_scope = value === '' ? null : (value as ContextScope)
}

/** 三态布尔覆盖：'' = 跟随全局（null），'true' / 'false' = 显式开 / 关。 */
function setOverrideBool(row: GroupOverride, key: OverrideBoolKey, value: string) {
  row[key] = value === '' ? null : value === 'true'
}

/** 群启用三态：'' = 跟随默认（启用），true = 启用，false = 该群暂停。 */
function setOverrideEnabled(row: GroupOverride, value: string) {
  setOverrideBool(row, 'enabled', value)
}

/** 枚举档位覆盖：'' = 跟随全局（null）。 */
function setOverrideLevel(row: GroupOverride, key: OverrideLevelKey, value: string) {
  // affect_inject_mode 是受约束的枚举，其余档位是普通字符串：统一按可空字符串写入。
  ;(row as unknown as Record<string, string | null>)[key] = value === '' ? null : value
}

function setOverrideQpm(row: GroupOverride, value: string) {
  const parsed = Number(value)
  row.rate_limit_group_qpm = value === '' || Number.isNaN(parsed) ? null : parsed
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <StatusBadge :info="platformBadge" dot />
        <StatusBadge :info="triggerModeBadge(original?.trigger_mode)" />
        <StatusBadge :info="contextModeBadge(original?.context_mode)" />
        <StatusBadge :info="contextScopeBadge" />
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="btn" :disabled="loading" @click="load">
          <AppIcon name="refresh" :size="15" :class="loading ? 'animate-spin' : ''" />
          重新加载
        </button>
      </div>
    </div>

    <p
      v-if="error"
      class="alert alert-error"
    >
      <AppIcon name="warning" :size="15" class="text-rose-400" />
      {{ error }}
    </p>

    <div class="lg:grid lg:grid-cols-[10rem_minmax(0,1fr)] lg:items-start lg:gap-6">
      <!-- 分区轨：长页面里的锚点导航，宽屏固定在左侧 -->
      <aside class="hidden lg:sticky lg:top-6 lg:block">
        <nav aria-label="策略分区" class="space-y-0.5">
          <a
            v-for="item in visibleSections"
            :key="item.id"
            :href="`#${item.id}`"
            class="rail-link"
            :class="activeSection === item.id ? 'rail-link-active' : ''"
            @click="activeSection = item.id"
          >
            {{ item.label }}
          </a>
        </nav>
      </aside>

      <div class="min-w-0 space-y-4">

    <!-- 平台侧权限事实：不再用 .env 闸门，只做提示 -->
    <div
      v-if="original && original.platform && original.platform.known_groups > 0"
      id="policy-platform" class="card anchor-section px-4 py-3.5"
    >
      <div class="flex flex-wrap items-center gap-2">
        <AppIcon name="key" :size="16" class="text-sky-400" />
        <span class="text-sm font-medium text-slate-200">平台侧群权限</span>
        <StatusBadge :info="platformBadge" />
        <HelpTip
          text="触发模式与上下文模式存在数据库里，直接生效；这里只展示平台实际会推送什么。需要群管理员在 QQ 群设置里打开「接收所有消息」，机器人才会收到未 @ 它的消息。"
        />
      </div>
      <div class="mt-2 grid grid-cols-1 gap-2 md:grid-cols-2">
        <div v-if="fullAccessGroups.length" class="text-xs">
          <p class="mb-1 text-emerald-300">已开启「接收所有消息」</p>
          <ul class="space-y-0.5 text-slate-400">
            <li v-for="g in fullAccessGroups" :key="g.group_openid" class="flex items-center gap-1">
              <span class="truncate">{{ g.group_name || g.group_openid }}</span>
              <CopyButton :value="g.group_openid" label="群 OpenID" />
              <span
                class="badge ml-auto"
                :class="
                  g.allow_proactive_msg
                    ? 'border-emerald-500/40 text-emerald-300'
                    : 'border-rose-500/40 text-rose-300'
                "
                >{{ g.allow_proactive_msg ? '可主动推送' : '禁止主动推送' }}</span
              >
            </li>
          </ul>
        </div>
        <div v-if="limitedGroups.length" class="text-xs">
          <p class="mb-1 text-amber-300">仍为「仅 @机器人」</p>
          <ul class="space-y-0.5 text-slate-400">
            <li v-for="g in limitedGroups" :key="g.group_openid" class="flex items-center gap-1">
              <span class="truncate">{{ g.group_name || g.group_openid }}</span>
              <CopyButton :value="g.group_openid" label="群 OpenID" />
              <span class="ml-auto text-slate-500">{{ g.recv_msg_setting }}</span>
            </li>
          </ul>
        </div>
      </div>
      <div class="mt-2">
        <button type="button" class="btn btn-sm" @click="load">重新读取平台权限</button>
      </div>
    </div>

    <div
      v-for="warning in warnings"
      :key="warning"
      class="alert alert-warn"
    >
      <AppIcon name="warning" :size="15" class="text-amber-400" />
      {{ warning }}
    </div>

    <!-- 触发模式 -->
<section id="policy-trigger" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="bolt" :size="16" class="text-sky-400" />
          触发模式（E1 / E2）
          <HelpTip text="决定「要不要回复」：哪些群消息会触发机器人。" />
        </h2>
      </div>
      <div class="card-body grid grid-cols-1 gap-3 md:grid-cols-2">
        <label
          v-for="option in TRIGGER_OPTIONS"
          :key="option.value"
          class="cursor-pointer rounded-xl border px-4 py-3 transition"
          :class="
            draft.trigger_mode === option.value
              ? 'border-sky-500/60 bg-sky-500/10'
              : 'border-slate-800 bg-slate-950/40 hover:border-slate-700'
          "
        >
          <div class="flex items-center gap-2">
            <input
              v-model="draft.trigger_mode"
              type="radio"
              class="accent-sky-500"
              :value="option.value"
            />
            <span class="text-sm font-medium text-slate-100">{{ option.title }}</span>
            <HelpTip :text="option.desc" :label="`${option.title} 说明`" />
            <span class="mono ml-auto text-slate-500">{{ option.value }}</span>
          </div>
          <p
            v-if="option.value === 'all_messages' && limitedGroups.length > 0"
            class="mt-1.5 ml-6 flex items-start gap-1.5 text-xs text-amber-300"
          >
            <AppIcon name="warning" :size="13" class="mt-0.5" />
            有 {{ limitedGroups.length }} 个群在平台侧仍是「仅 @机器人」：选择后对这些群不会生效。
          </p>
        </label>
      </div>
    </section>

    <!-- 上下文模式 -->
<section id="policy-context" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="users" :size="16" class="text-sky-400" />
          上下文模式（C1 / C2）
          <HelpTip text="决定「回复时带多少历史」：每个成员各自一份，还是整群共享一份。" />
        </h2>
      </div>
      <div class="card-body grid grid-cols-1 gap-3 md:grid-cols-2">
        <label
          v-for="option in CONTEXT_OPTIONS"
          :key="option.value"
          class="cursor-pointer rounded-xl border px-4 py-3 transition"
          :class="
            draft.context_mode === option.value
              ? 'border-sky-500/60 bg-sky-500/10'
              : 'border-slate-800 bg-slate-950/40 hover:border-slate-700'
          "
        >
          <div class="flex items-center gap-2">
            <input
              v-model="draft.context_mode"
              type="radio"
              class="accent-sky-500"
              :value="option.value"
            />
            <span class="text-sm font-medium text-slate-100">{{ option.title }}</span>
            <HelpTip :text="option.desc" :label="`${option.title} 说明`" />
            <span class="mono ml-auto text-slate-500">{{ option.value }}</span>
          </div>
          <p
            v-if="option.value === 'shared' && limitedGroups.length > 0"
            class="mt-1.5 ml-6 flex items-start gap-1.5 text-xs text-amber-300"
          >
            <AppIcon name="warning" :size="13" class="mt-0.5" />
            「仅 @机器人」的群里，共享上下文只会包含被 @ 的消息。
          </p>
        </label>
      </div>
    </section>

    <!-- 白名单与屏蔽词 -->
        <!-- 上下文范围 -->
<section id="policy-scope" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="inbox" :size="16" class="text-violet-400" />
          上下文范围（模型能看到多少）
          <HelpTip
            text="与触发模式解耦：「要不要回复」由触发模式决定，「模型能看到什么」由这里决定。可以让机器人只在被 @ 时开口，但仍然听得懂群里在聊什么。注意上下文模式的影响：每人独立（C1）下每个成员只「听得到」自己的发言，想让它听懂整个群需要配合整群共享（C2）；纳入旁观内容会明显增加 token 消耗，必要时调大「上下文最大轮次」。"
          />
        </h2>
      </div>
      <div class="card-body space-y-3">
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label
            v-for="option in SCOPE_OPTIONS"
            :key="option.value"
            class="cursor-pointer rounded-xl border px-4 py-3 transition"
            :class="
              draft.context_scope === option.value
                ? 'border-violet-500/60 bg-violet-500/10'
                : 'border-slate-800 bg-slate-950/40 hover:border-slate-700'
            "
          >
            <div class="flex items-center gap-2">
              <input
                v-model="draft.context_scope"
                type="radio"
                class="accent-violet-500"
                :value="option.value"
              />
            <span class="text-sm font-medium text-slate-100">{{ option.title }}</span>
            <HelpTip :text="option.desc" :label="`${option.title} 说明`" />
            <span class="mono ml-auto text-slate-500">{{ option.value }}</span>
          </div>
        </label>
        </div>
      </div>
    </section>

    <!-- 引用回复 -->
<section id="policy-quote" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="chatAlt" :size="16" class="text-sky-400" />
          引用回复
          <HelpTip
            text="默认偶尔引用（约 30%）。这是全局默认档位，每个群可以在「会话详情」里单独开关，下面的群卡片里也能改；按群覆盖沿用旧的布尔语义：开 = 引用（按全局档位概率），关 = 不引用。旧的 quote_reply 布尔仍可读写（true = occasionally，false = never）。主动消息（含后台手动发送）同样支持引用；升级前写入的老消息没有平台引用索引，无法被引用。"
          />
        </h2>
      </div>
      <div class="card-body space-y-3">
        <SelectMenu
          id="cfg-quote-reply-mode"
          v-model="draft.quote_reply_mode"
          label="引用频率 quote_reply_mode"
          :options="QUOTE_REPLY_MODE_OPTIONS"
          hint="每条回复按概率决定是否以「引用」形式挂在触发消息下面：never 0%、occasionally 约 30%、often 约 70%。即时回复（占位语）始终不引用。"
        />
      </div>
    </section>

    <!-- 与其他机器人共存 -->
<section id="policy-bots" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="cpu" :size="16" class="text-violet-400" />
          与其他机器人共存
          <HelpTip
            text="默认允许。只有明确 @ 到我们的机器人消息才会触发回复；它平时的发言一律只记录、不接话。连续互回 5 次后会主动停下并等待真人插话，避免两个机器人无限对刷。我们自己发出的消息（平台回显）始终忽略，不会自问自答。"
          />
        </h2>
      </div>
      <div class="card-body space-y-3">
        <ToggleField
          v-model="draft.reply_to_bots"
          label="回复其他机器人的消息 reply_to_bots"
          hint="开启后，群里另一个机器人 @ 我们时会正常回复；关闭则只把它的发言记录进会话时间线，不回应。"
        />
      </div>
    </section>

<section id="policy-lists" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="shield" :size="16" class="text-sky-400" />
          名单与屏蔽词
          <HelpTip text="一行一个；留空 = 不限制（管理员名单除外：留空 = 没有管理员）。" />
        </h2>
      </div>
      <div class="card-body grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div>
          <div class="field-label">
            <label class="label" for="allow-groups">群白名单 group_allowlist</label>
            <span class="field-meta">{{ parseList(draft.group_allowlist).length }} 项</span>
          </div>
          <textarea
            id="allow-groups"
            v-model="draft.group_allowlist"
            class="input mono h-28 resize-y"
            placeholder="留空表示不限制；每行一个 group_openid"
            spellcheck="false"
          />
        </div>
        <div>
          <div class="field-label">
            <label class="label" for="allow-members">成员白名单 member_allowlist</label>
            <span class="field-meta">{{ parseList(draft.member_allowlist).length }} 项</span>
          </div>
          <textarea
            id="allow-members"
            v-model="draft.member_allowlist"
            class="input mono h-28 resize-y"
            placeholder="留空表示不限制；每行一个 member_openid"
            spellcheck="false"
          />
        </div>
        <div>
          <div class="field-label">
            <label class="label" for="admin-openids">管理员 OpenID admin_openids</label>
            <HelpTip
              text="列在这里的人可以使用管理员专属能力（目前是容器内执行 run_shell）。留空 = 没有管理员，不是「不限制」。填 member_openid 只在该群生效，建议用 user_openid。管理员还可以在对话里让 AI 读写本节以外的运行配置（工具 settings_read / settings_write）；密钥与这份名单本身只能在这里改。"
            />
            <span class="field-meta">{{ parseList(draft.admin_openids).length }} 项</span>
          </div>
          <textarea
            id="admin-openids"
            v-model="draft.admin_openids"
            class="input mono h-28 resize-y"
            placeholder="每行一个 OpenID，建议填 user_openid（跨群稳定）"
            spellcheck="false"
          />
        </div>
        <div>
          <div class="field-label">
            <label class="label" for="blocked">屏蔽词 blocked_keywords</label>
            <span class="field-meta">{{ parseList(draft.blocked_keywords).length }} 项</span>
          </div>
          <textarea
            id="blocked"
            v-model="draft.blocked_keywords"
            class="input mono h-28 resize-y"
            placeholder="每行一个关键词；命中后不回复"
            spellcheck="false"
          />
        </div>
      </div>
    </section>

    <!-- 按群覆盖：每群一张卡片，字段全部平铺在卡片内 -->
<section id="policy-overrides" class="card anchor-section">
      <div class="card-header">
        <h2 class="card-title">
          <AppIcon name="list" :size="16" class="text-sky-400" />
          按群覆盖 group_overrides
          <span class="text-xs font-normal text-slate-500">
            {{ draft.group_overrides.length }} 个群
          </span>
        </h2>
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative">
            <AppIcon
              name="search"
              :size="13"
              class="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 text-slate-500"
            />
            <input
              v-model="search"
              class="input w-56 py-1 pl-7 text-xs"
              type="search"
              placeholder="搜索群名 / 群 OpenID"
              aria-label="搜索按群覆盖"
            />
          </div>
          <button type="button" class="btn btn-sm" @click="addOverride">
            <AppIcon name="plus" :size="14" />
            新增覆盖
          </button>
        </div>
      </div>

      <div class="card-body space-y-3">
        <p
          v-if="draft.group_overrides.length === 0"
          class="rounded-lg border border-dashed border-slate-800 px-4 py-8 text-center text-sm text-slate-500"
        >
          暂无按群覆盖，所有群使用全局策略。
        </p>

        <template v-else>
          <p
            v-if="overrideCards.length === 0"
            class="rounded-lg border border-dashed border-slate-800 px-4 py-6 text-center text-sm text-slate-500"
          >
            没有匹配「{{ search }}」的群。
          </p>

          <article
            v-for="{ row, index } in overrideCards"
            :key="index"
            class="tile p-3 sm:p-4"
            :class="row.group_openid.trim() ? '' : 'border-rose-500/50'"
          >
            <header class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <StatusBadge :info="overrideEnabledBadge(row)" dot />
                  <span class="truncate text-sm font-medium text-slate-100">
                    {{ groupTitle(row.group_openid) }}
                  </span>
                  <CopyButton v-if="row.group_openid.trim()" :value="row.group_openid" label="群 OpenID" />
                  <span
                    v-if="namesLoading && !groupName(row.group_openid)"
                    class="text-[11px] text-slate-500"
                  >
                    群名加载中…
                  </span>
                </div>
                <p class="mono mt-0.5 break-all text-xs text-slate-500">
                  {{ row.group_openid.trim() || '（未填写群 OpenID）' }}
                </p>
              </div>
              <button
                type="button"
                class="btn btn-sm btn-danger"
                title="删除这个群的覆盖"
                @click="removeOverride(index)"
              >
                <AppIcon name="trash" :size="14" />
                删除
              </button>
            </header>

            <!-- 所有覆盖字段：窄屏单列，sm 两列，xl 三列；卡片内不再有横向滚动 -->
            <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
              <div class="sm:col-span-2 xl:col-span-3">
                <label class="label">群 OpenID group_openid</label>
                <input
                  v-model="row.group_openid"
                  class="input mono"
                  type="text"
                  placeholder="群 OpenID"
                  spellcheck="false"
                  :class="row.group_openid.trim() ? '' : 'border-rose-500/60'"
                />
              </div>

              <SelectMenu
                :model-value="String(row.enabled ?? '')"
                label="启用 enabled"
                size="sm"
                :options="ENABLED_OPTIONS"
                @update:model-value="setOverrideEnabled(row, $event)"
              />
              <SelectMenu
                :model-value="row.trigger_mode ?? ''"
                label="触发模式 trigger_mode"
                size="sm"
                :options="TRIGGER_OVERRIDE_OPTIONS"
                @update:model-value="setOverrideTrigger(row, $event)"
              />
              <SelectMenu
                :model-value="row.context_mode ?? ''"
                label="上下文模式 context_mode"
                size="sm"
                :options="CONTEXT_OVERRIDE_OPTIONS"
                @update:model-value="setOverrideContext(row, $event)"
              />
              <SelectMenu
                :model-value="row.context_scope ?? ''"
                label="上下文范围 context_scope"
                size="sm"
                :options="SCOPE_OVERRIDE_OPTIONS"
                @update:model-value="setOverrideScope(row, $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'reply_to_bots')"
                label="机器人共存 reply_to_bots"
                size="sm"
                :options="REPLY_TO_BOTS_OPTIONS"
                @update:model-value="setOverrideBool(row, 'reply_to_bots', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'quote_reply')"
                label="引用回复 quote_reply"
                size="sm"
                :options="QUOTE_REPLY_OPTIONS"
                hint="开启后按全局档位概率引用（见上方「引用频率」）"
                @update:model-value="setOverrideBool(row, 'quote_reply', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'tools')"
                label="工具 tools"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'tools', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'memory')"
                label="记忆 memory"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'memory', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'web')"
                label="联网 web"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'web', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'exec')"
                label="执行 exec"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'exec', $event)"
              />
              <SelectMenu
                :model-value="row.humanize ?? ''"
                label="人味 humanize"
                size="sm"
                :options="HUMANIZE_OPTIONS"
                @update:model-value="setOverrideLevel(row, 'humanize', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'polish')"
                label="润色 polish"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'polish', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'tasks')"
                label="定时 tasks"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'tasks', $event)"
              />
              <SelectMenu
                :model-value="row.proactive ?? ''"
                label="主动 proactive"
                size="sm"
                :options="PROACTIVE_OPTIONS"
                @update:model-value="setOverrideLevel(row, 'proactive', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'affect')"
                label="情绪 affect"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'affect', $event)"
              />
              <SelectMenu
                :model-value="row.affect_inject_mode ?? ''"
                label="注入档位 affect_inject_mode"
                size="sm"
                :options="INJECT_MODE_OPTIONS"
                @update:model-value="setOverrideLevel(row, 'affect_inject_mode', $event)"
              />
              <SelectMenu
                :model-value="boolValue(row, 'join_gate')"
                label="自主加入 join_gate"
                size="sm"
                :options="BOOL_OPTIONS"
                @update:model-value="setOverrideBool(row, 'join_gate', $event)"
              />
              <div>
                <label class="label">群 QPM 限流 rate_limit_group_qpm</label>
                <input
                  class="input tabular-nums"
                  type="number"
                  min="1"
                  placeholder="未设置"
                  :value="row.rate_limit_group_qpm ?? ''"
                  @input="setOverrideQpm(row, ($event.target as HTMLInputElement).value)"
                />
              </div>
            </div>
          </article>
        </template>
      </div>
    </section>

        <div
          class="sticky bottom-0 z-20 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-700/80 bg-slate-900/95 px-4 py-2.5 shadow-2xl backdrop-blur"
        >
          <span class="flex items-center gap-2 text-xs" :class="dirty ? 'text-amber-300' : 'text-slate-500'">
            <span
              class="h-2 w-2 rounded-full"
              :class="dirty ? 'bg-amber-400 pulse-dot' : 'bg-emerald-400/70'"
              aria-hidden="true"
            />
            {{ dirty ? '有未保存的修改' : '策略已保存' }}
          </span>
          <div class="flex items-center gap-2">
            <button type="button" class="btn btn-ghost btn-sm" :disabled="!dirty || saving" @click="reset">
              撤销修改
            </button>
            <button type="button" class="btn btn-primary btn-sm" :disabled="!dirty || saving" @click="save">
              {{ saving ? '保存中…' : '保存策略' }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
