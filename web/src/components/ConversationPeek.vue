<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import CopyButton from './CopyButton.vue'
import EmptyState from './EmptyState.vue'
import StatusBadge from './StatusBadge.vue'
import type { Conversation, ConversationDetail } from '@/api/types'
import { enabledBadge, roleLabel, sceneBadge } from '@/utils/badges'
import { formatNumber, formatRelative } from '@/utils/format'

/**
 * 会话速览：列表页右侧（或弹窗里）的预览面板。
 *
 * 只做「看一眼」：最近几条上下文消息 + 三个常用动作。完整时间线仍在会话详情页。
 */
const props = defineProps<{
  conversation: Conversation
  detail: ConversationDetail | null
  loading: boolean
  error: string
}>()

const emit = defineEmits<{ close: []; toggle: []; clear: [] }>()

function titleOf(item: Conversation): string {
  if (item.scene === 'c2c') return item.member_name || '单聊'
  return item.group_name || (item.group_openid ? `群 ${item.group_openid.slice(0, 8)}…` : '未命名群')
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col">
    <div class="flex shrink-0 items-start gap-2 border-b border-slate-800/80 px-4 py-3">
      <div class="min-w-0 flex-1">
        <p class="truncate text-sm font-semibold text-slate-100">{{ titleOf(props.conversation) }}</p>
        <p class="mono mt-0.5 flex items-center gap-1 truncate text-slate-500">
          {{ props.conversation.id }}
          <CopyButton :value="props.conversation.id" label="会话 ID" :size="12" />
        </p>
      </div>
      <button
        type="button"
        class="cursor-pointer rounded-lg p-1 text-slate-400 transition hover:bg-slate-800 hover:text-slate-200"
        aria-label="关闭预览"
        @click="emit('close')"
      >
        <AppIcon name="close" :size="15" />
      </button>
    </div>

    <div class="flex shrink-0 flex-wrap items-center gap-2 border-b border-slate-800/60 px-4 py-2">
      <StatusBadge :info="sceneBadge(props.conversation.scene)" />
      <StatusBadge :info="enabledBadge(props.conversation.enabled)" dot />
      <span class="ml-auto text-xs text-slate-500 tabular-nums">
        {{ formatNumber(props.conversation.message_count) }} 条 ·
        {{ formatNumber(props.conversation.turn_count) }} 轮
      </span>
    </div>

    <div class="scroll-y scrollbar-thin px-4 py-3">
      <p v-if="props.loading" class="py-6 text-center text-xs text-slate-500">加载最近消息…</p>
      <p v-else-if="props.error" class="alert alert-error">{{ props.error }}</p>
      <EmptyState
        v-else-if="!props.detail?.messages?.length"
        title="上下文为空"
        hint="该会话尚未积累消息，或已被清空。"
      />
      <ul v-else class="space-y-2">
        <li
          v-for="message in props.detail.messages"
          :key="message.id"
          class="flex"
          :class="message.role === 'assistant' ? 'justify-end' : 'justify-start'"
        >
          <div
            class="max-w-[90%] rounded-xl border px-2.5 py-1.5 text-xs"
            :class="
              message.role === 'assistant'
                ? 'border-sky-500/30 bg-sky-500/10'
                : 'border-slate-700/80 bg-slate-800/40'
            "
          >
            <p class="mb-0.5 text-[10px] text-slate-500">
              {{ message.speaker || roleLabel(message.role) }} · {{ formatRelative(message.created_at) }}
            </p>
            <p class="leading-relaxed break-words whitespace-pre-wrap text-slate-200">{{ message.content }}</p>
          </div>
        </li>
      </ul>
    </div>

    <div class="flex shrink-0 flex-wrap items-center gap-2 border-t border-slate-800/80 px-4 py-3">
      <RouterLink
        class="btn btn-sm btn-primary"
        :to="{ name: 'conversation-detail', params: { id: props.conversation.id } }"
      >
        打开详情
      </RouterLink>
      <button type="button" class="btn btn-sm" @click="emit('toggle')">
        {{ props.conversation.enabled ? '暂停' : '恢复' }}
      </button>
      <button type="button" class="btn btn-sm btn-danger" @click="emit('clear')">清空</button>
    </div>
  </div>
</template>
