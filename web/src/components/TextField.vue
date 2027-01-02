<script setup lang="ts">
import { useId } from 'vue'
import HelpTip from './HelpTip.vue'

const props = withDefaults(
  defineProps<{
    /** null = 配置还没加载到（显示空输入框 + 占位提示）。 */
    modelValue: string | null
    label: string
    hint?: string
    placeholder?: string
    type?: string
    mono?: boolean
    disabled?: boolean
  }>(),
  { hint: '', placeholder: '', type: 'text', mono: false, disabled: false },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const uid = useId()
// useId 只在同一个应用实例内唯一，单测里各挂一个 app 会撞 id；补一段随机后缀。
const inputId = `field-${uid}-${Math.random().toString(36).slice(2, 8)}`

function onInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <div class="field">
    <div class="field-label">
      <label class="label" :for="inputId">{{ label }}</label>
      <HelpTip :text="hint" :label="`${props.label} 说明`" />
    </div>
    <input
      :id="inputId"
      class="input"
      :class="mono ? 'mono' : ''"
      :type="type"
      :value="modelValue ?? ''"
      :placeholder="placeholder"
      :disabled="disabled"
      spellcheck="false"
      @input="onInput"
    />
  </div>
</template>
