<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { MODEL_PARAM_KEYS, useConfig } from '@/composables/configContext'
import ModalDialog from '@/components/ModalDialog.vue'
import NumberField from '@/components/NumberField.vue'
import SelectMenu from '@/components/SelectMenu.vue'
import ToggleField from '@/components/ToggleField.vue'

const { draft, loaded, saving, apiKeySource, modelIds, modelsBaseUrl, modelsFetchedAt, modelsLoading, modelsError, customModel, modelMissingFromList, promptOpen, modelParamsOpen, modelParamsDirtyCount, openPrompt, closePrompt, toggleCustomModel, toggleModelParams, clearStoredKey, loadModels } = useConfig()

const providersText = ref(JSON.stringify(draft.model_providers ?? [], null, 2))
const routesText = ref(JSON.stringify(draft.model_routes ?? [], null, 2))
const providersError = ref('')
const routesError = ref('')

watch(
  () => draft.model_providers,
  (value) => {
    providersText.value = JSON.stringify(value ?? [], null, 2)
  },
  { deep: true },
)
watch(
  () => draft.model_routes,
  (value) => {
    routesText.value = JSON.stringify(value ?? [], null, 2)
  },
  { deep: true },
)

function applyProviders() {
  try {
    const parsed = JSON.parse(providersText.value)
    if (!Array.isArray(parsed)) throw new Error('必须是 JSON 数组')
    draft.model_providers = parsed
    providersError.value = ''
  } catch (err) {
    providersError.value = 'JSON 无效：' + (err instanceof Error ? err.message : String(err))
  }
}

function applyRoutes() {
  try {
    const parsed = JSON.parse(routesText.value)
    if (!Array.isArray(parsed)) throw new Error('必须是 JSON 数组')
    draft.model_routes = parsed
    routesError.value = ''
  } catch (err) {
    routesError.value = 'JSON 无效：' + (err instanceof Error ? err.message : String(err))
  }
}

/**
 * 模型下拉的选项。
 *
 * 原生 select 时代靠「额外的 option」兜住两种边界：还没拉列表、当前模型不在列表里。
 * 换成自定义下拉后同样要把它们做成选项，否则选中的值会显示成空白。
 */
const modelSelectOptions = computed(() => {
  const current = draft.model
  const ids = modelIds.value
  const options: { value: string; label: string; desc?: string }[] = []
  if (current && !ids.includes(current)) {
    options.push({ value: current, label: current, desc: '不在上游返回的列表里' })
  }
  if (ids.length === 0) {
    if (!options.some((option) => option.value === current)) {
      options.push({ value: current, label: current || '（先刷新模型列表）' })
    }
    return options
  }
  for (const id of ids) {
    options.push({ value: id, label: id, desc: id === current ? '当前使用' : undefined })
  }
  return options
})
</script>

<template>
  <div class="space-y-4">
        <!-- 系统提示词：正文在页面里预览，大屏编辑走弹窗 -->
        <div>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <label class="label mb-0" for="cfg-prompt">系统提示词 system_prompt</label>
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              title="在弹窗里大屏编辑（Esc 关闭）"
              @click="openPrompt()"
            >
              <AppIcon name="editSquare" :size="14" />
              大屏编辑
            </button>
          </div>
          <textarea
            id="cfg-prompt"
            v-model="draft.system_prompt"
            class="input mt-1 h-40 resize-y leading-relaxed"
            placeholder="你是……"
          />
          <p class="field-hint">会作为 system 消息注入每次对话，注意上下文长度。</p>
        </div>

        <!-- 模型 Provider：端点 / 密钥 / 模型名，永远只来自数据库 -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/40 p-4">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-medium text-slate-200">模型 Provider</h3>
            <span class="text-xs text-slate-500">端点 · 密钥 · 模型</span>
          </div>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
            <div class="sm:col-span-2 xl:col-span-3">
              <label class="label" for="cfg-base-url">模型端点 openai_base_url</label>
              <input
                id="cfg-base-url"
                v-model="draft.openai_base_url"
                class="input mono"
                type="text"
                spellcheck="false"
                placeholder="https://your-endpoint.example/v1"
              />
              <p class="field-hint">
                任何 OpenAI 兼容服务的根地址（要带版本段，如 <span class="mono">/v1</span>）。
                改完保存立即生效，不用重启。<strong class="text-slate-300">这是端点的唯一来源</strong>：
                <span class="mono">.env</span> 里已经不再读取它，留空表示未配置（模型调用会直接报错）。
                换了端点记得用右边的「刷新列表」重新拉模型。
              </p>
            </div>

            <div class="sm:col-span-2 xl:col-span-3">
              <label class="label" for="cfg-api-key">模型 API Key openai_api_key</label>
              <div class="flex flex-wrap items-center gap-2">
                <input
                  id="cfg-api-key"
                  v-model="draft.openai_api_key"
                  class="input mono min-w-56 flex-1"
                  type="password"
                  autocomplete="new-password"
                  spellcheck="false"
                  :placeholder="
                    apiKeySource === 'db' ? '已配置（留空则保持不变）' : '尚未配置，请填写 API Key'
                  "
                />
                <button
                  v-if="apiKeySource === 'db'"
                  type="button"
                  class="btn btn-ghost btn-sm"
                  :disabled="saving"
                  title="删掉保存的密钥（删掉后将无法调用模型，直到重新填写）"
                  @click="clearStoredKey"
                >
                  清除后台密钥
                </button>
              </div>
              <p class="field-hint">
                密钥<strong class="text-slate-300">只进不出</strong>：保存后接口永远不会再把它发回浏览器，
                只告诉你「有没有配」。它和端点一样只存在数据库里，<span class="mono">.env</span> 已不再读取。
                换成别的服务商时通常要一起换掉这把 key；留空 = 保持现状。
              </p>
            </div>

            <div class="sm:col-span-2 xl:col-span-3">
              <label class="label" for="cfg-model">模型 model</label>
              <div class="flex flex-wrap items-center gap-2">
                <SelectMenu
                  v-if="!customModel"
                  id="cfg-model"
                  v-model="draft.model"
                  class="mono min-w-56 flex-1"
                  placeholder="（先刷新模型列表）"
                  aria-label="模型 model"
                  :options="modelSelectOptions"
                />
                <input
                  v-else
                  id="cfg-model"
                  v-model="draft.model"
                  class="input mono flex-1"
                  placeholder="手动输入模型名，例如 vendor/model-name"
                />
                <button
                  type="button"
                  class="btn btn-ghost btn-sm"
                  :disabled="modelsLoading"
                  @click="loadModels(true)"
                >
                  <AppIcon name="refresh" :size="14" :class="modelsLoading ? 'animate-spin' : ''" />
                  {{ modelsLoading ? '获取中…' : '刷新列表' }}
                </button>
                <button type="button" class="btn btn-ghost btn-sm" @click="toggleCustomModel()">
                  {{ customModel ? '从列表选择' : '手动输入' }}
                </button>
              </div>
              <p class="field-hint">
                <template v-if="modelsError">
                  <span class="text-rose-400">{{ modelsError }}</span>
                </template>
                <template v-else-if="modelIds.length">
                  共 {{ modelIds.length }} 个可用模型，来源
                  <span class="mono">{{ modelsBaseUrl || '（端点未配置）' }}</span>
                  <span v-if="modelsFetchedAt">（{{ modelsFetchedAt }} 获取）</span>
                </template>
                <template v-else>尚未获取模型列表，点击「刷新列表」从上游 /models 拉取。</template>
              </p>
              <p v-if="!customModel && modelMissingFromList" class="field-hint text-amber-400">
                当前模型「{{ draft.model }}」不在上游返回的列表中，保存后可能在调用时报错。
              </p>
            </div>
          </div>
        </div>

        <!-- 模型参数：默认折叠，标题上能看到有没有未保存的改动 -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/40">
          <button
            type="button"
            class="flex w-full cursor-pointer items-center justify-between gap-2 px-4 py-3 text-left"
            :aria-expanded="modelParamsOpen"
            :title="modelParamsOpen ? '折叠模型参数' : '展开模型参数'"
            @click="toggleModelParams()"
          >
            <span class="flex items-center gap-2 text-sm font-medium text-slate-200">
              <AppIcon name="cpu" :size="14" class="text-sky-400" />
              模型参数
            </span>
            <span class="flex items-center gap-2 text-xs text-slate-500">
              <span v-if="modelParamsDirtyCount" class="text-amber-400">
                {{ modelParamsDirtyCount }} 项未保存
              </span>
              <span v-else>{{ MODEL_PARAM_KEYS.length }} 项</span>
              <AppIcon
                name="chevronRight"
                :size="14"
                class="transition-transform"
                :class="modelParamsOpen ? 'rotate-90' : ''"
              />
            </span>
          </button>
          <div v-show="modelParamsOpen" class="px-4 pb-4">
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
              <NumberField
                v-model="draft.temperature"
                label="采样温度 temperature"
                :step="0.1"
                :min="0"
                :max="2"
                hint="0 ~ 2，越低越稳定"
              />
              <NumberField
                v-model="draft.max_tokens"
                label="单次回复上限 max_tokens"
                :min="1"
                :max="10000000"
                hint="默认 1024；范围 1 ~ 10000000（上限为预留）"
              />
              <NumberField
                v-model="draft.request_timeout_seconds"
                label="请求超时 request_timeout_seconds（秒）"
                :min="1"
              />
              <NumberField v-model="draft.context_max_turns" label="上下文最大轮次 context_max_turns" :min="1" />
              <NumberField
                v-model="draft.context_max_tokens"
                label="上下文最大 tokens context_max_tokens"
                :min="256"
                :max="10000000"
                hint="默认 256000；范围 256 ~ 10000000"
              />
              <NumberField
                v-model="draft.model_context_tokens"
                label="模型真实窗口 model_context_tokens"
                :min="4096"
                :max="10000000"
                hint="默认 128000；实际预算取它与 context_max_tokens 的较小值"
              />
              <NumberField v-model="draft.history_ttl_hours" label="历史保留 history_ttl_hours（小时）" :min="1" />
              <NumberField v-model="draft.reply_max_chars" label="回复最大字数 reply_max_chars" :min="1" />
              <NumberField v-model="draft.reply_max_segments" label="回复最大分段 reply_max_segments" :min="1" />
              <NumberField v-model="draft.rate_limit_user_qpm" label="每人 QPM 限流 rate_limit_user_qpm" :min="0" />
              <NumberField v-model="draft.rate_limit_group_qpm" label="每群 QPM 限流 rate_limit_group_qpm" :min="1" />
              <NumberField
                v-model="draft.group_cooldown_seconds"
                label="群冷却 group_cooldown_seconds（秒）"
                :min="0"
              />
              <NumberField
                v-model="draft.max_concurrent_llm"
                label="最大并发 max_concurrent_llm"
                :min="1"
                hint="修改后可能需要重启服务才会完全生效"
              />
              <ToggleField
                v-model="draft.reply_footer_enabled"
                label="回复末尾追加用时 / Token 估算 reply_footer_enabled"
                hint="每条 AI 回复末尾追加「—— 用时 3.2s · 约 128 tokens」"
              />
              <ToggleField
                v-model="draft.vision_enabled"
                label="让模型看图 vision_enabled"
                hint="本轮消息带图片时，把图片作为多模态输入发给模型（仅本轮，不回看历史图片）"
              />
              <NumberField
                v-model="draft.vision_max_images"
                label="单轮最多几张图内联给模型 vision_max_images"
                :min="1"
                :max="6"
                hint="只影响直接发给主模型的多模态图片数；缓存上限由 media_max_images 控制"
              />
              <NumberField
                v-model="draft.media_max_images"
                label="单条消息最多缓存几张图 media_max_images"
                :min="1"
                :max="20"
                hint="多出的图片仍缓存并可被 view_image 查看，只是不直接内联；图片按 media_max_bytes 上限下载"
              />
            </div>
          </div>
        </div>
        <!-- 多 Provider / 按用途路由 -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/40 p-4">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-medium text-slate-200">多 Provider 与按用途路由</h3>
            <span class="text-xs text-slate-500">model_providers · model_routes</span>
          </div>
          <p class="mb-3 text-xs text-slate-500">
            上面填写的单一端点/密钥是旧配置，留空 model_routes 时作为默认端点。下面的 providers 用于声明多个 OpenAI 兼容端点，
            routes 按 main / polish / translate / join_gate / human_status / human_status_vision / vision /
            memory_extract / expression_learn / expression_select / expression_embedding / commitment /
            proactive / compact 指定 provider + model 与可选 fallbacks；API Key 不会回显，留空会保留已保存值。
          </p>
          <div class="grid gap-4 lg:grid-cols-2">
            <div>
              <label class="label" for="cfg-model-providers">model_providers（JSON 数组）</label>
              <textarea
                id="cfg-model-providers"
                v-model="providersText"
                class="input mono h-48 resize-y text-xs leading-relaxed"
                spellcheck="false"
                placeholder='[{"id":"cheap","base_url":"https://api.example.com/v1","api_key":"","timeout_seconds":60}]'
                @change="applyProviders"
              />
              <p v-if="providersError" class="mt-1 text-xs text-rose-300">{{ providersError }}</p>
              <p v-else class="field-hint">字段：id / name / base_url / api_key / timeout_seconds / disabled。</p>
            </div>
            <div>
              <label class="label" for="cfg-model-routes">model_routes（JSON 数组）</label>
              <textarea
                id="cfg-model-routes"
                v-model="routesText"
                class="input mono h-48 resize-y text-xs leading-relaxed"
                spellcheck="false"
                placeholder='[{"purpose":"main","provider":"cheap","model":"cheap-model","fallbacks":[{"provider":"strong","model":"strong-model"}]}]'
                @change="applyRoutes"
              />
              <p v-if="routesError" class="mt-1 text-xs text-rose-300">{{ routesError }}</p>
              <p v-else class="field-hint">字段：purpose / provider / model / max_tokens / fallbacks[{provider,model}]。</p>
            </div>
          </div>
        </div>

    <!-- 系统提示词大屏编辑：直接改同一份 draft，关闭即生效（仍需点保存提交） -->
    <ModalDialog
      :open="promptOpen"
      title="编辑系统提示词"
      subtitle="会作为 system 消息注入每次对话；这里只是放大编辑，仍需点「保存修改」才会提交"
      width="max-w-5xl"
      @close="closePrompt()"
    >
      <textarea
        v-model="draft.system_prompt"
        class="input h-[60vh] resize-y font-mono text-sm leading-relaxed"
        placeholder="你是……"
        spellcheck="false"
      ></textarea>
      <div class="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span class="tabular-nums">{{ draft.system_prompt.length }} 字符</span>
        <span v-if="draft.system_prompt !== loaded.system_prompt" class="text-amber-400">
          已修改，关闭后记得点「保存修改」提交
        </span>
      </div>
      <template #footer>
        <button type="button" class="btn" @click="closePrompt()">完成</button>
      </template>
    </ModalDialog>
  </div>
</template>