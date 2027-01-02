<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import { toMessage } from '@/api'
import { login } from '@/stores/auth'
import { toast } from '@/composables/useToast'

const route = useRoute()
const router = useRouter()

type Mode = 'password' | 'token'
const mode = ref<Mode>('password')
const username = ref('')
const password = ref('')
const token = ref('')
const showSecret = ref(false)
const submitting = ref(false)
const error = ref('')

const canSubmit = computed(() => {
  if (submitting.value) return false
  if (mode.value === 'password') return Boolean(username.value.trim() && password.value)
  return Boolean(token.value.trim())
})

function redirectAfterLogin() {
  const target = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
  void router.replace(target)
}

function switchMode(next: Mode) {
  if (submitting.value) return
  mode.value = next
  error.value = ''
  showSecret.value = false
}

async function submit() {
  if (!canSubmit.value) return
  submitting.value = true
  error.value = ''
  try {
    if (mode.value === 'password') {
      await login({ username: username.value.trim(), password: password.value })
    } else {
      await login({ token: token.value.trim() })
    }
    toast.success('登录成功')
    redirectAfterLogin()
  } catch (err) {
    error.value = toMessage(err)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div
    class="flex min-h-screen items-center justify-center bg-slate-950 p-4"
    style="
      background-image:
        radial-gradient(ellipse 60% 50% at 50% -10%, rgba(14, 165, 233, 0.18), transparent),
        radial-gradient(ellipse 40% 40% at 90% 100%, rgba(139, 92, 246, 0.12), transparent);
    "
  >
    <div class="w-full max-w-sm">
      <div class="mb-6 flex flex-col items-center gap-2 text-center">
        <span class="rounded-2xl bg-sky-500/15 p-3 text-sky-400">
          <AppIcon name="sparkles" :size="28" />
        </span>
        <h1 class="text-xl font-semibold text-slate-100">Bot Harness</h1>
        <p class="text-sm text-slate-500">管理后台 · 登录</p>
      </div>

      <form class="card space-y-4 p-5" @submit.prevent="submit">
        <div class="grid grid-cols-2 gap-1 rounded-lg bg-slate-900/70 p-1" role="tablist" aria-label="登录方式">
          <button
            type="button"
            role="tab"
            :aria-selected="mode === 'password'"
            class="cursor-pointer rounded-md px-2 py-1.5 text-xs transition"
            :class="mode === 'password' ? 'bg-slate-800 text-slate-100 shadow-sm' : 'text-slate-400 hover:text-slate-200'"
            @click="switchMode('password')"
          >
            账号密码
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="mode === 'token'"
            class="cursor-pointer rounded-md px-2 py-1.5 text-xs transition"
            :class="mode === 'token' ? 'bg-slate-800 text-slate-100 shadow-sm' : 'text-slate-400 hover:text-slate-200'"
            @click="switchMode('token')"
          >
            Admin Token
          </button>
        </div>

        <template v-if="mode === 'password'">
          <div>
            <label class="label" for="admin-username">用户名</label>
            <input
              id="admin-username"
              v-model="username"
              class="input"
              type="text"
              placeholder="管理员用户名"
              autocomplete="username"
              spellcheck="false"
              autofocus
            />
          </div>
          <div>
            <label class="label" for="admin-password">密码</label>
            <div class="relative">
              <input
                id="admin-password"
                v-model="password"
                class="input pr-10"
                :type="showSecret ? 'text' : 'password'"
                placeholder="密码"
                autocomplete="current-password"
              />
              <button
                type="button"
                class="absolute inset-y-0 right-0 flex cursor-pointer items-center px-3 text-slate-500 transition hover:text-slate-300"
                :aria-label="showSecret ? '隐藏密码' : '显示密码'"
                @click="showSecret = !showSecret"
              >
                <AppIcon name="key" :size="16" />
              </button>
            </div>
            <p class="field-hint">使用管理员账号登录；首次使用请用 Admin Token 登录后创建管理员。</p>
          </div>
        </template>

        <template v-else>
          <div>
            <label class="label" for="admin-token">Admin Token</label>
            <div class="relative">
              <input
                id="admin-token"
                v-model="token"
                class="input pr-10"
                :type="showSecret ? 'text' : 'password'"
                placeholder="Admin Token 或 bh_ API Token"
                autocomplete="current-password"
                spellcheck="false"
                autofocus
              />
              <button
                type="button"
                class="absolute inset-y-0 right-0 flex cursor-pointer items-center px-3 text-slate-500 transition hover:text-slate-300"
                :aria-label="showSecret ? '隐藏 Token' : '显示 Token'"
                @click="showSecret = !showSecret"
              >
                <AppIcon name="key" :size="16" />
              </button>
            </div>
            <p class="field-hint">在后台「系统设置 → 接入与运维」配置或重置；也支持 bh_ 前缀的 API Token。</p>
          </div>
        </template>

        <p
          v-if="error"
          class="flex items-start gap-2 rounded-lg border border-rose-500/40 bg-rose-950/40 px-3 py-2 text-xs text-rose-200"
        >
          <AppIcon name="warning" :size="15" class="mt-0.5 shrink-0 text-rose-400" />
          <span>{{ error }}</span>
        </p>

        <button type="submit" class="btn btn-primary w-full" :disabled="!canSubmit">
          <span
            v-if="submitting"
            class="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white/40 border-t-white"
          />
          {{ submitting ? '登录中…' : '登录' }}
        </button>
      </form>

      <p class="mt-4 text-center text-xs text-slate-600">
        接口契约：docs/ADMIN-API.md · 所有请求走 <span class="mono">/api</span> 同源前缀
      </p>
    </div>
  </div>
</template>
