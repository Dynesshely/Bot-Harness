<script setup lang="ts">
import HelpTip from './HelpTip.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    label: string
    hint?: string
    disabled?: boolean
  }>(),
  { hint: '', disabled: false },
)

const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

function onChange(event: Event) {
  emit('update:modelValue', (event.target as HTMLInputElement).checked)
}
</script>

<template>
  <div class="field">
    <div class="field-label">
      <span class="label">{{ label }}</span>
      <HelpTip :text="props.hint" :label="`${props.label} 说明`" />
    </div>
    <label
      class="flex cursor-pointer items-center gap-3 rounded-lg border border-slate-700/80 bg-slate-950/60 px-3 py-2 transition-colors hover:border-slate-600"
      :class="disabled ? 'cursor-not-allowed opacity-60' : ''"
    >
      <input
        type="checkbox"
        class="peer sr-only"
        :checked="modelValue"
        :disabled="disabled"
        @change="onChange"
      />
      <span class="switch-track" aria-hidden="true"><span class="switch-thumb" /></span>
      <span class="text-sm text-slate-300">{{ modelValue ? '已开启' : '已关闭' }}</span>
    </label>
  </div>
</template>
