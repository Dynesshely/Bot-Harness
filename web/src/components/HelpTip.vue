<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, useSlots } from 'vue'

/**
 * 圆圈问号说明（tooltip）。
 *
 * 后台不再把字段解释、区块说明写成常驻小字 —— 需要保留的说明统一收进这里：
 *   - 鼠标悬浮 / 键盘聚焦即显示，移开或失焦隐藏；
 *   - 触屏点按切换，点外部或按 Esc 关闭；
 *   - 气泡 Teleport 到 body 并用 fixed 定位，不会被卡片的 overflow 裁掉；
 *   - 触发按钮用 aria-describedby 关联气泡，读屏聚焦时能听到说明。
 *
 * 正文用 text（换行会保留），需要富文本时用默认插槽。
 */
const props = withDefaults(
  defineProps<{
    /** 说明正文；换行会按 pre-line 保留。 */
    text?: string
    /** 触发按钮的无障碍名称。 */
    label?: string
    /** 气泡最大宽度（px）。 */
    maxWidth?: number
  }>(),
  { text: '', label: '查看说明', maxWidth: 320 },
)

const slots = useSlots()
const uid = useId()
// useId 只在同一个应用实例内唯一；单测里每个用例各挂一个 app 会撞 id，补一段随机后缀。
const tipId = `help-tip-${uid}-${Math.random().toString(36).slice(2, 8)}`

const trigger = ref<HTMLButtonElement | null>(null)
const bubble = ref<HTMLElement | null>(null)
const open = ref(false)
const pos = ref<{ top: number; left: number } | null>(null)
/** 这次是怎么打开的：决定「再点一下」是收起还是保持。 */
let openedBy: 'hover' | 'focus' | 'click' | null = null

const hasContent = computed(() => props.text.trim() !== '' || !!slots.default)

const bubbleStyle = computed(() => ({
  top: `${pos.value?.top ?? -9999}px`,
  left: `${pos.value?.left ?? -9999}px`,
  width: 'max-content',
  maxWidth: `${props.maxWidth}px`,
  visibility: pos.value ? ('visible' as const) : ('hidden' as const),
}))

const GAP = 8
const EDGE = 8

/** 优先放在触发器上方；上方放不下就翻到下方；左右不越出视口。 */
function place() {
  const el = trigger.value
  const tip = bubble.value
  if (!el || !tip) return
  const rect = el.getBoundingClientRect()
  const width = tip.offsetWidth
  const height = tip.offsetHeight
  let top = rect.top - height - GAP
  if (top < EDGE) top = rect.bottom + GAP
  let left = rect.left + rect.width / 2 - width / 2
  left = Math.min(Math.max(left, EDGE), Math.max(EDGE, window.innerWidth - width - EDGE))
  pos.value = { top: Math.round(top), left: Math.round(left) }
}

function onScrollOrResize() {
  if (open.value) place()
}

function onDocumentPointerDown(event: Event) {
  if (!open.value) return
  const target = event.target as Node | null
  if (target && trigger.value?.contains(target)) return
  hide()
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && open.value) hide()
}

function show(source: 'hover' | 'focus' | 'click') {
  openedBy = source
  if (open.value) return
  open.value = true
  pos.value = null
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
  document.addEventListener('keydown', onDocumentKeydown)
  window.addEventListener('scroll', onScrollOrResize, true)
  window.addEventListener('resize', onScrollOrResize)
  void nextTick(place)
}

function hide() {
  if (!open.value) return
  open.value = false
  openedBy = null
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  document.removeEventListener('keydown', onDocumentKeydown)
  window.removeEventListener('scroll', onScrollOrResize, true)
  window.removeEventListener('resize', onScrollOrResize)
}

/**
 * 点击：触屏 / 键盘用来切换；鼠标悬浮已经打开时保持打开（避免「点一下反而关掉」）。
 */
function onClick(event: MouseEvent) {
  // 触发器常常嵌在 <label> 里：不拦下默认行为的话，点「?」会顺带切换开关 / 单选。
  event.preventDefault()
  if (open.value && openedBy === 'click') hide()
  else show('click')
}

onBeforeUnmount(hide)
</script>

<template>
  <span v-if="hasContent" class="help-tip" @mouseenter="show('hover')" @mouseleave="hide">
    <button
      ref="trigger"
      type="button"
      class="help-tip-trigger"
      :aria-label="label"
      :aria-describedby="open ? tipId : undefined"
      :aria-expanded="open"
      @focus="show('focus')"
      @blur="hide"
      @click="onClick"
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        aria-hidden="true"
      >
        <circle cx="10" cy="10" r="8" />
        <path
          d="M7.7 7.9a2.35 2.35 0 1 1 3.4 2.1c-.6.35-1.1.8-1.1 1.5"
          stroke-linecap="round"
        />
        <circle cx="10" cy="14.3" r="0.7" fill="currentColor" stroke="none" />
      </svg>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        :id="tipId"
        ref="bubble"
        role="tooltip"
        class="help-tip-bubble"
        :style="bubbleStyle"
      >
        <slot>{{ text }}</slot>
      </div>
    </Teleport>
  </span>
</template>
