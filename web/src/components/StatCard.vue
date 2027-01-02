<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = withDefaults(
  defineProps<{
    label: string
    value: string
    hint?: string
    icon?: string
    /** 数值配色：default | emerald | rose | amber | sky */
    tone?: 'default' | 'emerald' | 'rose' | 'amber' | 'sky'
    mono?: boolean
  }>(),
  { hint: '', icon: '', tone: 'default', mono: false },
)

const TONE: Record<string, string> = {
  default: 'text-slate-100',
  emerald: 'text-emerald-300',
  rose: 'text-rose-300',
  amber: 'text-amber-300',
  sky: 'text-sky-300',
}

const valueClass = computed(() => [
  TONE[props.tone] ?? TONE.default,
  props.mono ? 'font-mono text-base tracking-normal' : '',
])
</script>

<template>
  <div class="card group px-4 py-3.5 transition-colors hover:border-slate-700">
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
  </div>
</template>
