<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import HelpTip from '@/components/HelpTip.vue'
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
  <div class="flex min-h-dvh flex-col lg:grid lg:grid-cols-[1.05fr_1fr]">
    <!-- 品牌面板：只在宽屏出现，给登录页一个稳定的视觉锚点 -->
    <aside
      class="relative hidden flex-col justify-between overflow-hidden border-r border-slate-800/80 p-12 lg:flex"
      style="
        background-color: #0a0f1a;
        background-image:
          radial-gradient(640px 420px at 18% 12%, rgba(56, 189, 248, 0.22), transparent 70%),
          radial-gradient(560px 420px at 88% 92%, rgba(139, 92, 246, 0.2), transparent 70%);
      "
    >
      <div class="flex items-center gap-3">
        <span
          class="flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-sky-400 to-violet-500 text-slate-950 shadow-lg shadow-sky-500/25"
        >
          <AppIcon name="sparkles" :size="22" />
        </span>
        <span class="text-xs font-semibold tracking-[0.2em] text-slate-400">BOT HARNESS</span>
      </div>

      <div class="max-w-md">
        <h1 class="text-4xl font-semibold tracking-tight text-slate-50">Bot Harness</h1>
        <p class="mt-3 text-base text-slate-400">管理后台</p>
      </div>

      <div class="flex items-center gap-2" aria-hidden="true">
        <span class="h-1.5 w-16 rounded-full bg-sky-400/60" />
        <span class="h-1.5 w-6 rounded-full bg-violet-400/50" />
      </div>
    </aside>

    <!-- 表单面板 -->
    <main class="flex flex-1 items-center justify-center p-6">
      <div class="w-full max-w-sm">
        <div class="mb-8 flex flex-col items-center gap-3 text-center lg:hidden">
          <span
            class="flex h-12 w-12 items-center justify-center rounded-2xl bg-gradient-to-br from-sky-400 to-violet-500 text-slate-950 shadow-lg shadow-sky-500/25"
          >
            <AppIcon name="sparkles" :size="26" />
          </span>
          <h1 class="text-xl font-semibold text-slate-100">Bot Harness</h1>
        </div>

        <form class="card space-y-4 p-6" @submit.prevent="submit">
          <h2 class="text-lg font-semibold text-slate-100">登录</h2>

          <div class="segmented grid grid-cols-2" role="tablist" aria-label="登录方式">
            <button
              type="button"
              role="tab"
              :aria-selected="mode === 'password'"
              class="segmented-item py-1.5"
              :class="mode === 'password' ? 'segmented-item-active' : ''"
              @click="switchMode('password')"
            >
              账号密码
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="mode === 'token'"
              class="segmented-item py-1.5"
              :class="mode === 'token' ? 'segmented-item-active' : ''"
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
              <div class="field-label">
                <label class="label" for="admin-password">密码</label>
                <HelpTip text="使用管理员账号登录；首次使用请用 Admin Token 登录后创建管理员。" />
              </div>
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
            </div>
          </template>

          <template v-else>
            <div>
              <div class="field-label">
                <label class="label" for="admin-token">Admin Token</label>
                <HelpTip
                  text="在后台「系统设置 → 接入与运维」配置或重置；也支持 bh_ 前缀的 API Token。"
                />
              </div>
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
            </div>
          </template>

          <p v-if="error" class="alert alert-error">
            <AppIcon name="warning" :size="15" class="mt-0.5 shrink-0 text-rose-400" />
            <span>{{ error }}</span>
          </p>

          <button type="submit" class="btn btn-primary w-full py-2" :disabled="!canSubmit">
            <span
              v-if="submitting"
              class="h-3.5 w-3.5 animate-spin rounded-full border-2 border-slate-950/30 border-t-slate-950"
            />
            {{ submitting ? '登录中…' : '登录' }}
          </button>
        </form>
      </div>
    </main>
  </div>
</template>
