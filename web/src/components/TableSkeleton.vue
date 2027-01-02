<script setup lang="ts">
/**
 * 列表加载时的骨架屏：只占位、不读屏（aria-hidden），避免「加载中…」文字跳动。
 * 列宽故意错落，视觉上更像真实表格行。
 */
withDefaults(defineProps<{ rows?: number; columns?: number }>(), { rows: 6, columns: 5 })

const WIDTHS = ['w-20', 'w-28', 'w-40', 'w-24', 'w-16', 'w-32']
</script>

<template>
  <div class="divide-y divide-slate-800/60" aria-hidden="true">
    <div v-for="row in rows" :key="row" class="flex items-center gap-4 px-4 py-3.5">
      <span
        v-for="col in columns"
        :key="col"
        class="skeleton h-3"
        :class="WIDTHS[(col - 1) % WIDTHS.length]"
      />
      <span class="skeleton ml-auto h-3 w-14" />
    </div>
  </div>
</template>
