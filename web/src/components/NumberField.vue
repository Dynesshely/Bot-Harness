<script setup lang="ts">
import { useId } from 'vue'
import HelpTip from './HelpTip.vue'

withDefaults(
  defineProps<{
    modelValue: number | null
    label: string
    hint?: string
    placeholder?: string
    step?: number | string
    min?: number
    max?: number
    disabled?: boolean
  }>(),
  { hint: '', placeholder: '未设置', step: 1, min: undefined, max: undefined, disabled: false },
)

const emit = defineEmits<{ 'update:modelValue': [value: number | null] }>()

const uid = useId()
// useId 只在同一个应用实例内唯一，单测里各挂一个 app 会撞 id；补一段随机后缀。
const inputId = `field-${uid}-${Math.random().toString(36).slice(2, 8)}`

function onInput(event: Event) {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') {
    emit('update:modelValue', null)
    return
  }
  const parsed = Number(raw)
  emit('update:modelValue', Number.isNaN(parsed) ? null : parsed)
}
</script>

<template>
  <div class="field">
    <div class="field-label">
      <label class="label" :for="inputId">{{ label }}</label>
      <HelpTip :text="hint" :label="`${label} 说明`" />
    </div>
    <input
      :id="inputId"
      class="input tabular-nums"
      :class="disabled ? 'cursor-not-allowed opacity-60' : ''"
      type="number"
      :value="modelValue ?? ''"
      :placeholder="placeholder"
      :step="step"
      :min="min"
      :max="max"
      :disabled="disabled"
      @input="onInput"
    />
  </div>
</template>
