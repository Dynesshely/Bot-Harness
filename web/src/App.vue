<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import ToastHost from '@/components/ToastHost.vue'
import { keepSessionAlive } from '@/stores/auth'

const KEEPALIVE_MS = 10 * 60 * 1000
let timer: ReturnType<typeof setInterval> | undefined

function refreshIfVisible(): void {
  if (document.visibilityState === 'visible') void keepSessionAlive()
}

onMounted(() => {
  timer = setInterval(() => void keepSessionAlive(), KEEPALIVE_MS)
  document.addEventListener('visibilitychange', refreshIfVisible)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
  document.removeEventListener('visibilitychange', refreshIfVisible)
})
</script>

<template>
  <RouterView />
  <ToastHost />
</template>
