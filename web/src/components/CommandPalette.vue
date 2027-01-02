<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import type { CommandItem } from './commandPalette'

/**
 * 命令面板（⌘K / Ctrl+K）：搜页面、搜设置分区、跑动作。
 *
 * 交互：输入即过滤；↑ / ↓ 移动高亮；Enter 执行；Esc 关闭；点击条目执行。
 * 焦点始终留在输入框上，用 aria-activedescendant 指向高亮项（标准 combobox 模式）。
 */
const props = withDefaults(
  defineProps<{
    open: boolean
    items: CommandItem[]
    placeholder?: string
  }>(),
  { placeholder: '搜索页面、设置分区或操作…' },
)

const emit = defineEmits<{ close: []; select: [item: CommandItem] }>()

const query = ref('')
const activeId = ref('')
const input = ref<HTMLInputElement | null>(null)
const list = ref<HTMLElement | null>(null)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.items
  return props.items.filter((item) =>
    `${item.label} ${item.group} ${item.keywords ?? ''}`.toLowerCase().includes(q),
  )
})

/** 过滤后按分组重新聚拢（保持原顺序）。 */
const groups = computed(() => {
  const map = new Map<string, CommandItem[]>()
  for (const item of filtered.value) {
    const bucket = map.get(item.group)
    if (bucket) bucket.push(item)
    else map.set(item.group, [item])
  }
  return [...map.entries()].map(([label, items]) => ({ label, items }))
})

function itemId(item: CommandItem): string {
  return `cmd-${item.id.replace(/[^a-zA-Z0-9_-]/g, '-')}`
}

function setActive(item: CommandItem) {
  activeId.value = itemId(item)
}

function scrollActiveIntoView() {
  const node = list.value?.querySelector<HTMLElement>('[aria-selected="true"]')
  node?.scrollIntoView?.({ block: 'nearest' })
}

function move(delta: number) {
  const items = filtered.value
  if (items.length === 0) return
  const index = items.findIndex((item) => itemId(item) === activeId.value)
  const next = index < 0 ? (delta > 0 ? 0 : items.length - 1) : (index + delta + items.length) % items.length
  setActive(items[next] as CommandItem)
  void nextTick(scrollActiveIntoView)
}

function choose(item: CommandItem | undefined) {
  if (!item) return
  emit('select', item)
  emit('close')
}

function onKeydown(event: KeyboardEvent) {
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      move(1)
      break
    case 'ArrowUp':
      event.preventDefault()
      move(-1)
      break
    case 'Enter':
      event.preventDefault()
      choose(filtered.value.find((item) => itemId(item) === activeId.value) ?? filtered.value[0])
      break
    case 'Escape':
      event.preventDefault()
      emit('close')
      break
    default:
      break
  }
}

/** 每次打开都回到「空关键字 + 第一项高亮」，并把焦点交给输入框。 */
function reset() {
  query.value = ''
  activeId.value = props.items[0] ? itemId(props.items[0]) : ''
  void nextTick(() => input.value?.focus())
}

watch(
  () => props.open,
  (open) => {
    if (open) reset()
  },
  { immediate: true },
)

onMounted(() => {
  if (props.open) input.value?.focus()
})

watch(query, () => {
  activeId.value = filtered.value[0] ? itemId(filtered.value[0] as CommandItem) : ''
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed inset-0 z-[110] flex items-start justify-center px-4 pt-[10vh]"
      @keydown="onKeydown"
    >
      <div class="fixed inset-0 bg-slate-950/70 backdrop-blur-sm" @click="emit('close')" />

      <div
        class="relative z-10 w-full max-w-xl overflow-hidden rounded-2xl border border-slate-700/80 bg-slate-900 shadow-2xl"
        role="dialog"
        aria-modal="true"
        aria-label="命令面板"
      >
        <div class="flex items-center gap-2.5 border-b border-slate-800 px-4 py-3">
          <AppIcon name="search" :size="16" class="text-slate-500" />
          <input
            ref="input"
            v-model="query"
            class="w-full bg-transparent text-sm text-slate-100 placeholder-slate-500 focus:outline-none"
            type="text"
            :placeholder="placeholder"
            role="combobox"
            aria-expanded="true"
            aria-controls="command-list"
            :aria-activedescendant="activeId || undefined"
            aria-label="搜索命令"
            autocomplete="off"
            spellcheck="false"
          />
          <kbd class="kbd">Esc</kbd>
        </div>

        <ul
          id="command-list"
          ref="list"
          role="listbox"
          aria-label="命令列表"
          class="scrollbar-thin max-h-[min(26rem,60vh)] overflow-y-auto p-2"
        >
          <template v-for="group in groups" :key="group.label">
            <li
              class="px-2.5 pt-2 pb-1 text-[11px] font-semibold tracking-wider text-slate-500"
              role="presentation"
            >
              {{ group.label }}
            </li>
            <li
              v-for="item in group.items"
              :id="itemId(item)"
              :key="item.id"
              role="option"
              :aria-selected="itemId(item) === activeId"
              class="cmd-item"
              :class="itemId(item) === activeId ? 'cmd-item-active' : ''"
              @click="choose(item)"
              @mousemove="setActive(item)"
            >
              <AppIcon :name="item.icon || 'dot'" :size="15" class="shrink-0 opacity-80" />
              <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
              <span v-if="item.hint" class="kbd">{{ item.hint }}</span>
            </li>
          </template>
          <li v-if="filtered.length === 0" class="px-3 py-8 text-center text-xs text-slate-500">
            没有匹配的命令
          </li>
        </ul>
      </div>
    </div>
  </Teleport>
</template>
