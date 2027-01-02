<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

/**
 * 指标卡：标题 + 大数值 + 一行补充数据，可选一条迷你趋势线。
 *
 * 趋势线用 viewBox + preserveAspectRatio="none" 铺满卡片宽度，
 * 描边用 vector-effect 保持线宽不被横向拉伸。
 */
const props = withDefaults(
  defineProps<{
    label: string
    value: string
    hint?: string
    icon?: string
    /** 数值配色：default | emerald | rose | amber | sky */
    tone?: 'default' | 'emerald' | 'rose' | 'amber' | 'sky'
    mono?: boolean
    /** 迷你趋势线（任意长度，< 2 个点不渲染）。 */
    sparkline?: number[]
  }>(),
  { hint: '', icon: '', tone: 'default', mono: false, sparkline: () => [] },
)

const TONE: Record<string, string> = {
  default: 'text-slate-100',
  emerald: 'text-emerald-300',
  rose: 'text-rose-300',
  amber: 'text-amber-300',
  sky: 'text-sky-300',
}

const SPARK_TONE: Record<string, string> = {
  default: 'text-sky-400',
  emerald: 'text-emerald-400',
  rose: 'text-rose-400',
  amber: 'text-amber-400',
  sky: 'text-sky-400',
}

const valueClass = computed(() => [
  TONE[props.tone] ?? TONE.default,
  props.mono ? 'font-mono text-base tracking-normal' : '',
])

const sparkClass = computed(() => SPARK_TONE[props.tone] ?? SPARK_TONE.default)

const W = 100
const H = 28
const PAD = 2

const sparkPath = computed(() => {
  const values = props.sparkline ?? []
  if (values.length < 2) return ''
  const max = Math.max(...values)
  const min = Math.min(...values)
  const span = max - min || 1
  return values
    .map((value, index) => {
      const x = (index / (values.length - 1)) * W
      const y = H - PAD - ((value - min) / span) * (H - PAD * 2)
      return `${index === 0 ? 'M' : 'L'} ${x.toFixed(2)} ${y.toFixed(2)}`
    })
    .join(' ')
})

const sparkArea = computed(() => (sparkPath.value ? `${sparkPath.value} L ${W} ${H} L 0 ${H} Z` : ''))
</script>

<template>
  <div class="card group flex flex-col px-4 py-3.5 transition-colors hover:border-slate-700">
    <div class="flex items-start justify-between gap-2">
      <span class="truncate text-xs font-medium text-slate-400">{{ label }}</span>
      <span
        v-if="icon"
        class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-slate-800/80 text-slate-400 transition-colors group-hover:text-sky-300"
      >
        <AppIcon :name="icon" :size="15" />
      </span>
    </div>
    <p
      class="mt-2 truncate text-xl font-semibold tracking-tight tabular-nums"
      :class="valueClass"
      :title="value"
    >
      {{ value }}
    </p>
    <p v-if="hint" class="mt-1 truncate text-xs text-slate-500" :title="hint">{{ hint }}</p>
    <svg
      v-if="sparkPath"
      class="mt-2 h-7 w-full"
      :class="sparkClass"
      :viewBox="`0 0 ${W} ${H}`"
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      <path :d="sparkArea" fill="currentColor" class="opacity-10" />
      <path
        :d="sparkPath"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linejoin="round"
        stroke-linecap="round"
        vector-effect="non-scaling-stroke"
      />
    </svg>
  </div>
</template>
