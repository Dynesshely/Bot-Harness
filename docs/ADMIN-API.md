# Admin API 契约（冻结版 v1.9）

> 本文件是前后端唯一契约。字段只增不改；新增字段前端必须容错。
> 所有路径以 `/api` 为前缀。除标注 **公开** 外，全部需要认证。
>
> 本文件已按实际 handler（`internal/admin/*.go`）逐条核对，修订记录见 §0.1
> （v1.8 → v1.9：自主加入 `join_gate`；新增 12 个配置键、3 个只读端点与 6 个计数器；
> v2 增补 `action` 三分类、话题生命周期（`status` / `resumable` + 年龄兜底）、
> `GET /api/groups/names`、`join_gate_wait_retry_seconds` / `join_gate_topic_dormant_minutes` /
> `join_gate_topic_closed_minutes` 与 `join_gate_waits`，属同一次未发布修订，
> 不再另开 v1.10），
> 更早的修订为 §0.1.1（情绪状态 `affect`）、§0.1.2（承诺可从后台取消）、
> §0.1.3（承诺追问与人类状态）、§0.1.4（QQ 指令面板）、§0.1.5（Bot 命令与 `/help`）、
> §0.1.6（两阶段生成）。
> 三处历史漂移（SSE 事件集合、分页 `page_size` 回显、写接口的三秘密脱敏）已修复，
> 本文件据此定稿；以后改动 handler 响应的提交必须同步本文件（契约测试在 `internal/admin/*_test.go`）。

## 0. 通用约定

- 请求/响应均为 `application/json; charset=utf-8`；请求体上限 1 MiB。
- 时间字段统一为 **RFC3339 带时区** 字符串（如 `2026-07-21T10:00:00+08:00`），或 `null`。
  本项目的 `*_at` 字段一律是字符串，空值用 `""`（不是 `null`）。
- 时长字段统一为**秒**（整数，`*_seconds`），耗时毫秒用 `*_ms`。
- 所有响应都包一层信封：

```json
{ "ok": true, "data": { } }
```

```json
{ "ok": false, "error": { "code": "invalid_request", "message": "human readable" } }
```

- HTTP 状态码同时反映结果：`200` 成功、`400` 参数错、`401` 未认证、`403` 禁止、
  `404` 不存在、`409` 冲突、`429` 限流、`500` 内部错误、`502` 上游（QQ 平台 / 模型网关）失败、
  `503` 依赖未就绪。
- **未知字段一律 `400`**：请求体解码用 `DisallowUnknownFields`。
  `PUT /api/config` 与 `PUT /api/policies` 走 `decodePatch`：空体与空对象也是 `400`
  （`invalid_request`，消息分别为「请求体为空」「没有任何要修改的字段」）；
  其它写接口的空体按各自语义处理（如登录空口令 → `401`，手动发送空内容 → `400 empty_content`）。
- **未知 API 路径返回 `404` JSON**（`error.code = "not_found"`，消息 `unknown API endpoint`），
  不会回落到 SPA 的 `index.html`。
- 认证失败的响应体同样是标准错误信封（`401` + `error.code = "unauthorized"`），不是裸文本。
- 敏感字段永远只返回掩码形式（长度 > 4 时保留前 4 位 + `****`，否则全部 `*`），
  由 `settings.MaskSecret` 实现。`qq_app_secret` / `openai_api_key` / `admin_token`
  三个秘密**只进不出**（见 §3 的三秘密说明）。

### 0.1 修订速览（v1.8 → v1.9）：自主加入（join_gate，含 v2）

新增「未 @ 群消息由模型判断是否加入」及其后台与只读 API。**默认关闭**，关闭时回复管线、
触发模式与现有接口响应**零变化**；没有新增消息状态。

- **12 个配置键**（§3）：`join_gate_enabled`（默认 false）、`join_gate_mode`（默认 `llm`）、
  `join_gate_model`（默认空串 = 主模型）、`join_gate_window`（默认 20，[5,50]）、
  `join_gate_confidence`（默认 0.7，[0,1]）、`join_gate_eval_cooldown_seconds`
  （默认 60，[10,3600]）、`join_gate_min_interval_minutes`（默认 5，[1,240]）、
  `join_gate_max_per_hour`（默认 3，[1,30]）、`join_gate_max_per_day`（默认 12，[1,100]）、
  `join_gate_wait_retry_seconds`（默认 30，[10,300]，v2：上次判定 `wait` 时满这个
  间隔可绕过评估冷却提前重评估）、`join_gate_topic_dormant_minutes`（默认 20，[5,240]）、
  `join_gate_topic_closed_minutes`（默认 180，[30,1440]，必须大于 dormant 阈值）。
  按群覆盖新增 `group_overrides[].join_gate`（`bool | null`）。
- **3 个只读端点**：`GET /api/join/decisions`、`GET /api/join/topics`（§6.8）与
  `GET /api/groups/names`（§5，v2 新增，批量把群 openid 解析成群名，≤100 个）。
  全部 protected；没有写端点，启用与参数仍走 `PUT /api/config`。
- **6 个计数器**（§2）：`join_gate_evals`、`join_gate_joins`、`join_gate_skips`、
  `join_gate_waits`（v2 新增）、`join_gate_errors`、`join_gate_topics`，
  `counters` 由 **24 项变成 30 项**。
- **`action` 三分类**（v2）：`join_decisions` 新增 `action` 列（`join` / `wait` / `skip`），
  `GET /api/join/decisions` 的每条 decision 增加 `action` 字段；`joined` 保留并由
  `action=="join"` 派生，**既有字段含义不变**，老前端可继续只读 `joined`。
- **话题生命周期**（v2）：`join_topics` 的话题 JSON 增加 `status`（`active` / `dormant` /
  `closed`）与 `resumable`；模型给出初值，代码按话题最新消息年龄**单向降级**
  （`join_gate_topic_dormant_minutes` / `_closed_minutes`），`closed` 强制不可接回。
  `GET /api/join/topics` 与 decision 的 `topics` 原样返回这些字段，**没有新表 / 新列**。
- **1 个后台页**：新路由 `/join`（nav「自主加入」），保存走既有 `PUT /api/config`；
  v2 起决策列表显示「插话 / 等一等 / 不插话」，群选择显示群名（`/api/groups/names`），
  最新话题面板显示 `status` / `resumable`（进行中 / 暂歇可接回 / 已结束）。
- **迁移**：SQLite `0014_join_gate`（v2 对已建表的老库补 `ALTER TABLE join_decisions
  ADD COLUMN action`，并补 `idx_messages_quote_index`）；PostgreSQL 在 `pgSchema` 增加
  `join_decisions` / `join_topics` 两表、`action` 列与索引。新列有默认值，旧版本会忽略它。
- **没有新增消息状态**：`records.status` 的枚举不变；判定结果不写 `messages`，
  decision 只存截断后的消息预览，不存消息全文。引用识别只读 `messages.quote_index`。

### 0.1.1 修订速览（v1.7 → v1.8）：情绪状态（affect）

新增「按会话持久化的情绪状态」及其后台、API 与命令。**默认关闭**，关闭时回复管线、
润色、proactive 与现有接口响应**零变化**；没有修改任何既有字段或消息状态。

- **6 个配置键**（§3）：`affect_enabled`（默认 false）、`affect_pack`（默认 `daily`）、
  `affect_inject_mode`（默认 `line`）、`affect_event_classifier`（默认 `rules`）、
  `affect_tick_seconds`（默认 300，[60,1800]）、`affect_inject_max_tokens`
  （默认 120，[40,300]）。按群覆盖新增 `group_overrides[].affect`（`bool | null`）与
  `group_overrides[].affect_inject_mode`（`string | null`）。
- **7 组端点 / 9 个方法**（§6.7）：5 个 GET（packs / conversations / state / history / events）
  + 4 个控制 POST（pause / resume / preset / reset）。全部 protected；
  错误沿用标准信封与 §8 错误码。
- **5 个计数器**（§2）：`affect_ticks`、`affect_events`、`affect_injections`、
  `affect_inject_chars`、`affect_errors`，`counters` 由 **19 项变成 24 项**。
- **1 个管理员命令**：`/mood`（别名 `mood`），用法
  `/mood [status|pause 分钟|resume|preset 名称|reset]`；入站 `command`、出站 `replied`，
  不调模型、不写会话上下文。
- **1 个后台页**：新路由 `/affect`（nav「情绪状态」），保存走既有 `PUT /api/config`。
- **迁移**：SQLite `0013_affect`；PostgreSQL 在 `pgSchema` 增加 `affect_states` /
  `affect_events` / `affect_history` 三表与索引。三表都是新增表，旧版本会忽略它们。
- **没有新增消息状态**：`records.status` 的枚举不变；affect 不写 `messages`，
  事件日志只存事件 id / tone / source / 时间，不存消息原文。

### 0.1.2 修订速览（v1.6 → v1.7）：承诺可从后台取消

只新增**一个写端点**，`Commitment` 的字段与状态枚举**没有任何变化**：

- **新端点** `DELETE /api/commitments/{id}`（§6，protected）→ `{ "canceled": true }`。
  **只有 `waiting` / `leased` 可取消**；`done` / `cancelled` 是终态，返回
  **`409 conflict`**（不覆盖用户收口时写下的 `ack_note` / `ack_at`）；
  `id` 非法 → `400 invalid_request`；不存在 → `404 not_found`。
  取消写入 `status=cancelled`、`ack_note="后台取消"`、`ack_at=now`。
- **语义**：后台取消是运营兜底，不替代聊天里的 `ack_commitment` / `cancel_commitment`。
  取消后该行仍出现在 `GET /api/commitments` 里（它返回完整历史），只是状态变为 `cancelled`。
- **前端已对齐**：`CommitmentItem` 字段改为后端实际字段（`nudge_count` / `next_check_at` 等），
  状态中文标签为「等待追问 / 追问中 / 已完成 / 已取消」；取消按钮不再有 404/405 只读退化。
- **没有新增记录状态、没有新增配置键、没有 schema 改动**：取消只是既有行的一次 UPDATE。

### 0.1.3 上一轮修订速览（v1.5 → v1.6）：承诺追问与人类状态

新增两组后台可观测能力：**承诺（open loop）追问**与**人类状态感知**。

- **新端点** `GET /api/commitments`（§6，protected）：支持 `conversation_id` / `creator` /
  `limit`（默认 50，夹在 1–200），返回 `{items:[Commitment…], count:N}`，字段见 §7。
- **新计数器**（`GET /api/status` 的 `counters` 由 13 项变成 **19** 项）：
  `commitment_nudges`（成功发出的追问数）、`commitment_acked`（被用户以 done 收口的次数）、
  `commitment_postponed`（显式延后次数）、`human_status_runs`（状态推测尝试次数）、
  `human_status_failures`（其中模型/解析失败次数）、`human_status_image_calls`
  （图片分析工具被调用的次数，成功/失败都计）。
- **新配置键**：`commitment_enabled`（默认 true）、`commitment_max_open_per_member`
  （默认 10，[1,50]）、`human_status_enabled`（默认 true）、
  `human_status_trigger_messages`（默认 20，[5,200]）、`human_status_ttl_minutes`
  （默认 120，[10,1440]）、`human_status_timeline_messages`（默认 120，[20,400]）、
  `human_status_vision_enabled`（默认 true）、`human_status_vision_model`
  （默认空串 = 主模型）。
- **没有新增消息状态**：承诺追问是主动消息（写 `messages`，kind=manual），不做润色；
  `/human-status` 与其它命令一样入站 `command`、出站 `replied`、不写上下文，但会
  **同步调用一次模型**做状态推测（45s 超时，计入 `human_status_runs` /
  `human_status_failures`）。命令用法是 `/human-status [人数]`（缺省 10，1–200）：
  名单取自 `store.RecentSpeakers`（该会话 `created_at >= now-24h` 的 `speaker_openid`），
  所以**只分析过去 24 小时发过言的人**；名单为空时回提示、不调用模型，非法参数回用法文本。
- 承诺追问的**频率由模型判断**，代码只做 `>=60s` / `<=180d` 的技术防呆；
  **勿扰只认记忆**（不设代码静默时段），追问**原路返回**（群→群、私聊→私聊）。

### 0.1.4 历史修订速览（v1.4 → v1.5）：QQ 指令面板

把命令注册表投影成平台侧的「指令面板」，让用户点开就能看到命令。契约新增
**一个运维端点 + 一个配置键**；`records.status` 的枚举**没有任何变化**：

- **新端点** `POST /api/actions/sync-commands`（§8）：手动把注册表同步到 `group` / `c2c` 两个
  scope，返回 `{results:[{scope,panel_id,action,version}]}`；失败 `502 upstream_error`
  （`error.message` 是平台原文），调度器未初始化 `400 not_configured`，请求超时 25 秒。
- **新配置键** `command_panel_enabled`（bool，默认 **true**）：只控制**启动时的自动同步**
  （启动后 8s 起、30s/1m/2m/5m/10m 退避共 6 次，失败只记 WARN），手动动作始终可用。
  键在「接入与运维」页（§3 键表已归入该分组）。
- **没有新增消息状态**：面板同步不产生消息、**不写 `records`**；`/help` 与其它命令一样
  入站 `command`、出站 `replied`。§6 的状态表与 v1.4 逐字一致。
- 面板项的来源是注册表：`type=command`、`name` = `usage` 首词**去前导 `/`**（平台会剥掉 `/`：
  写 `/help` 读回 `help`，投影与回读必须同形，否则每次同步都判 `updated`）、`desc` = 注册表描述
  （≤30 rune）、`adminOnly` → `only_admin`；平台限制与排查见 README「QQ 指令面板」。
- 自动同步与手动动作走**同一条** `Dispatcher.SyncCommandPanel`（`panelMu` 串行化），
  所以两者不会各自读到旧版本再各写一次。

### 0.1.5 历史修订速览（v1.3 → v1.4）：Bot 命令（`/tokenstats`）与 `/help`

新增了「聊天内命令」这条**不经过模型**的路径。**没有新增端点、没有新增配置键**，
契约只多了一个审计状态值：

- `GET /api/messages` 的 `status` 新增 **`command`**：该入站消息被当作聊天命令处理
  （执行了命令、回了话，但**没有**进入对话管线）。出站行仍是 `replied` / `failed`。
  `status` 的 `received` / `replied` / `early_reply` / `ignored` / `failed` / `manual` 全部语义不变。
- `GET /api/messages?status=command` 可以直接筛出所有命令；`status=ignored` 里
  `error` 含「非管理员」的那些就是「有人试了管理命令但没权限」（静默拒绝，见下）。
- **命令不写会话上下文**，所以 `GET /api/conversations/{id}` 的时间线里**看不到**命令与它的回复 ——
  这是设计，不是丢数据。命令的唯一痕迹是审计表（`records`）与进程日志。
- 命令操作的是**既有全局键** `reply_footer_enabled`（`/tokenstats [on|off|status]`），
  与 `PUT /api/config` 写同一个键、走同一条 `settings.Apply` 路径，因此两边看到的 `editable` 值一致。
- 命令自身的口径：不计 `ai_requests`、不做润色、不施加人味延迟、不写 `messages` 表；
  入站 `status=command`、出站 `status=replied`，一对审计行都绑定同一条 `msg_id`。

### 0.1.6 历史修订速览（v1.2 → v1.3）：两阶段生成（润色）

一次回复变成「主模型草稿 → 无上下文润色 → 发送润色稿」，只动了三处，没有新增端点：

- `GET /api/status` 的 `counters` 由 11 项变成 **13** 项：新增 `polish_requests`（发出去的 stage 2 请求）
  与 `polish_fallbacks`（其中失败回退到草稿的次数）。
- `GET /api/config` 的 `editable` 新增 6 个键：`polish_enabled` / `polish_model` / `polish_temperature` /
  `polish_max_tokens` / `polish_timeout_seconds` / `polish_min_chars`（分组见 §3 的键表与语义段）。
- `GET /api/policies` 的 `group_overrides[]` 新增 `polish`（`bool | null`，`null` = 跟随全局）。

**润色失败不影响这一轮**：500 / 超时 / 空结果都回退发送草稿，审计状态仍是 `replied`。

### 0.2 存储双后端（v1.1 → v1.2）

存储从「只有 SQLite」变成「PostgreSQL 为主、SQLite 为回退」，**只动了两个只读块**，其余端点不变：

- `GET /api/status` 的 `store` 新增 `driver` / `target`；`path` 在 PostgreSQL 下**恒为空串**
  （不再是引导配置 `DB_PATH`）；`size_bytes` 在 PostgreSQL 下取自 `pg_database_size`。
- `GET /api/config` 的 `readonly` 由 `{db_path, version}` 改为 `{driver, storage, version}`：
  `storage` 在 PG 下是**遮蔽口令**的 DSN，SQLite 下是文件路径；**`db_path` 已删除**。
- 两个块里的口令一律是 `redacted`，接口不提供任何读回真实的途径。
- 迁移命令（`bot-harness migrate`）不是 HTTP 端点，见 [PG-MIGRATION.md](PG-MIGRATION.md)。

### 0.3 历史修订速览（v1 → v1.1）

- 认证：`POST /api/auth/logout` 是**公开**端点；补 cookie 的 `MaxAge` / `Secure` 语义。
- `GET /api/status`：删 `full_group_mode`；新增 `full_group_detected`、`platform`；
  `ai` 补 `base_url_set` / `api_key_set`；`qq` 补 `bot_id` / `bot_username` / `identity_error` /
  `openid_override_configured`；`counters` 补齐 11 项。
- `GET /api/config`：`readonly` 收窄为 `db_path` + `version`；`source` 增加 `overridden_keys`；
  （`db_path` 在 v1.2 已由 `driver` / `storage` 取代，见 §0.2）
  4 个 `*_set` / `*_source` 挪到顶层；`editable` 是**完整** Settings（三个秘密恒为空串）。
- `PUT /api/config`：响应是 `{settings, warnings, restart_required}`；
  重置语义是回退**可调配置**到内置默认值（不再是 `.env`），**三个凭据保留**。
- `GET/PUT /api/policies`：删 `full_group_mode` 与 `full_group_mode_required`；
  补 `context_scope` / `requested` / `platform` / `warnings`；覆盖项全部 `omitempty`。
- 会话列表 `sort` 收敛为 4 个枚举值（未知值按默认）。
- 会话详情：新增 `platform` 块与 `quote_reply` / `quote_reply_override` / `quote_reply_global`。
- 手动发送：错误表补 `404` / `502` / `503`；`message_row_id` / `record_id` 带 `omitempty`。
- 群状态：响应不再含 `group_openid`；`error` 省略；平台读取失败是 `502`。
- 媒体：ID 非 64 位十六进制 → `400`；成功时返回**裸二进制**，没有 JSON 信封。
- 消息记录：item 补 `conversation_id` / `delivery`；`status` 补 `manual`。
- 定时任务：item 字段表补齐（`creator_openid` / `attempts` / `lease_until` / `sent_at`…），
  `status` 补 `leased`。
- 长期记忆：列表 `{items, count}`、新建 `{id}`、删除 `{deleted: n}`；
  `kind` 固定 `fact`、`source` 固定 `admin`。
- 统计：`range` 只认 `1h | 6h | 24h | 7d`（其余按 24h），`bucket` ∈ `5m | 30m | 1h | 6h`，
  **只返回有数据的点，不补零**；`totals` 复用 `SeriesPoint`（`ts` 为空串）。
- 运维动作：`reconnect` / `test-ai` / `test-send` 的实际响应字段。
- 通用错误码表补 `502`。
- 分页：handler 先夹取再回显**实际生效值**（会话默认 20、消息默认 50，上限 200；`page < 1` 按 1）。
- SSE：契约事件为 `status` / `message` / `log` / `tool` / `ws` / `ping`。
  现在只是删掉了 `internal/admin/sse.go` 里与通用分支等价的 `ws` 特判 —— **`ws` 事件照旧发送**
  （`cmd/bot-harness/main.go` 中 `eventBus.Publish("ws", status)`，payload 为 `qq.WSStatus` 全字段）。
- 写接口脱敏：`PUT /api/config` 与 `reset-config` 的响应同样经 `maskSecrets`，三个秘密恒为空串。
- 主动额度：只统计 `addressed=0` 的旁观人类消息（迁移 `0010` 的 `messages.addressed`），
  `at_only` 且平台只推 @ 事件的群恒 0 额度。

## 1. 认证

会话采用**短效 access cookie + 长效 refresh cookie**：
- `botharness_admin`：access cookie，由当前 `admin_token` 签名的 `session_id.到期Unix. HMAC`，默认 15 分钟；
- `botharness_admin_refresh`：随机生成的 refresh token，只在服务端 `admin_sessions` 表存 SHA-256 哈希；默认 30 天，每次刷新轮换；
- 服务端还记录 `admin_token_hash`，所以后台**改口令会让所有旧 access/refresh 会话立刻失效**；
- 口令为空时不签发也不接受任何会话，空口令、纯空白口令与空 `Bearer` 一律 `401`。

### `POST /api/auth/login` （公开）

请求：`{ "token": "<admin_token>" }`

响应 `200`：`{ "ok": true, "data": { "authenticated": true } }`，并设置两个 cookie：

```text
Set-Cookie: botharness_admin=<session>; Path=/; HttpOnly; SameSite=Lax; MaxAge=900
Set-Cookie: botharness_admin_refresh=<opaque>; Path=/; HttpOnly; SameSite=Lax; MaxAge=2592000
```

`Secure` 在请求本身走 HTTPS，或反代声明 `X-Forwarded-Proto: https` 时设置。
**这信任反代头**，所以只在反代（会覆盖该头）之后部署；直连时浏览器只能凭请求本身的 TLS 判断。

失败：

- `401` + `error.code = "invalid_token"`（口令不对；空体等同于空口令，也是 401）
- `400` + `error.code = "invalid_request"`（JSON 不合法或**含未知字段**）
- `429` + `error.code = "too_many_attempts"`（同一来源 IP 在 5 分钟内失败 5 次；
  内存实现，进程重启即清空；带 `Retry-After`。反代之后所有请求共享反代 IP，
  需要更细的限速时应在反代侧另做）

### `POST /api/auth/refresh` （公开）

用 refresh cookie 轮换会话：成功后同时下发新的 access/refresh cookie；
旧 refresh 立即失效（重放返回 `401`），logout 或被改口令的会话同样拒绝。

### `POST /api/auth/logout` （公开）

撤销服务端会话并清除两个 cookie（`MaxAge=-1`），`200` + `{ "authenticated": false }`。无需已登录。

### `GET /api/auth/me` （公开）

前端用它判断是否需要登录。**始终 `200`**：

```json
{ "authenticated": false, "username": "admin", "auth_mode": "none" }
```

已登录时 `authenticated: true`、`auth_mode: "token"`；若 access 已过期但 refresh 仍有效，`/api/auth/me` 会静默轮换并下发新 cookie。

> 除 cookie 外，也支持 `Authorization: Bearer <admin_token>`（curl / 脚本用）。

## 2. 运行状态

### `GET /api/status`

```json
{
  "ok": true,
  "data": {
    "version": "0.3.0",
    "started_at": "2026-07-21T10:00:00+08:00",
    "uptime_seconds": 3600,
    "transport": "websocket",
    "trigger_mode": "at_only",
    "context_mode": "per_member",
    "full_group_detected": true,
    "platform": {
      "known_groups": 2,
      "full_access_groups": [
        { "group_openid": "B2C3...", "group_name": "测试群",
          "recv_msg_setting": "all", "allow_proactive_msg": true }
      ],
      "limited_groups": [
        { "group_openid": "D4E5...", "group_name": "另一个群",
          "recv_msg_setting": "only_mention", "allow_proactive_msg": false }
      ]
    },
    "ws": {
      "enabled": true, "connected": true, "state": "ready",
      "session_id": "082ee18c-...", "shard": [0, 1],
      "gateway_url": "wss://api.bot.qq.com/websocket",
      "heartbeat_interval_ms": 45000, "latency_ms": 62,
      "last_event_at": "2026-07-21T10:59:58+08:00",
      "reconnects": 3, "resumes": 2, "last_error": null
    },
    "webhook": {
      "enabled": false, "path": "/qq/webhook",
      "received_total": 0, "verify_failures": 0, "last_event_at": null
    },
    "qq": {
      "app_id_masked": "1020****", "sandbox": false,
      "token_valid": true, "token_expires_in_seconds": 5100, "token_refreshes": 12,
      "last_token_error": null,
      "bot_id": "1234567890", "bot_username": "我的机器人",
      "identity_error": null, "openid_override_configured": false
    },
    "ai": {
      "base_url": "https://one-api.internal.example/v1", "base_url_set": true, "api_key_set": true,
      "model": "deepseek-chat", "in_flight": 1, "max_concurrent": 4,
      "requests_total": 812, "errors_total": 5, "avg_latency_ms": 2310, "last_error": null
    },
    "store": {
      "driver": "postgres", "target": "postgres://bot:redacted@postgres:5432/bot?sslmode=disable",
      "path": "", "size_bytes": 66852531,
      "conversations": 42, "messages": 3301
    },
    "counters": {
      "events_received": 900, "events_deduped": 12, "events_ignored": 40,
      "replies_sent": 801, "replies_failed": 7, "early_replies_sent": 30,
      "messages_observed": 55, "early_replies_recalled": 28,
      "ai_requests": 812, "ai_errors": 5, "tokens_used": 210000,
      "polish_requests": 790, "polish_fallbacks": 12,
      "commitment_nudges": 34, "commitment_acked": 21, "commitment_postponed": 9,
      "human_status_runs": 18, "human_status_failures": 1,
      "human_status_image_calls": 6,
      "affect_ticks": 288, "affect_events": 47, "affect_injections": 132,
      "affect_inject_chars": 9860, "affect_errors": 1,
      "join_gate_evals": 64, "join_gate_joins": 9, "join_gate_skips": 55,
      "join_gate_waits": 21, "join_gate_errors": 2, "join_gate_topics": 60
    }
  }
}
```

说明：

- `transport` / `trigger_mode` / `context_mode` 是**生效值**（全局层；按群覆盖的生效结果见 §4）。
- `full_group_detected`：自启动以来是否至少收到过一次 `GROUP_MESSAGE_CREATE`
  （即平台已为该机器人打开「接收所有消息」）。这是平台事实，不是配置。
- `platform` 只统计**已经读到过平台状态**的群；`recv_msg_setting` ∈
  `all | only_mention | mention_and_context`（其它值原样透传）。
- `ws.shard` 在未连接时是默认值 `[0, 1]`；`ws.state` 是协议状态原样透传。
- `ai.base_url` 是**当前生效**的端点（数据库设置），不是 `.env` 的值：
  `base_url_set` / `api_key_set` 告诉前端「配没配」，空串 = 未配置。
- `webhook.path` 是设置的 `qq_webhook_path`。
- `counters` 就是进程内计数器的全部 **30** 项（没有 `tool_calls` / `proactive_sent` 计数器）。
  其中 `polish_requests` / `polish_fallbacks` 属于两阶段生成：前者是**真的发出去**的 stage 2 请求数
  （润色被跳过——开关关、草稿为空、低于 `polish_min_chars`——不计），后者是其中失败回退到草稿的次数，
  因此恒有 `polish_fallbacks <= polish_requests`。两者都是 0 且回复正常 = 润色没开或被全部跳过。
  按群关掉润色的群不计入分子/分母（它们根本不发 stage 2 请求）。
- 后 5 项属于情绪状态：`affect_ticks` 是 tick 次数；`affect_events` 是识别并记录的事件数；
  `affect_injections` 是**非空**注入次数（档位 `off`、暂停、空状态不计）；
  `affect_inject_chars` 是注入块总字符数（用于估算预算）；`affect_errors` 是读 / 写 / 渲染失败次数。
  不新增按群维度，全部是进程内累计值，重启归零。
- 后 6 项属于自主加入：`join_gate_evals` 是**实际调用模型**的评估次数（闸门超限不计）；
  `join_gate_joins` 是 `action=join` 并进入回复管线的次数；`join_gate_skips` 是没有进入回复管线
  （预检超限、判定 `wait` / `skip`、评估失败）的次数；`join_gate_waits` 是其中模型判定
  为 `wait` 的次数，用来单独观察「等一等」的比例；`join_gate_errors` 是读库 / 模型 / 解析 /
  超时失败次数；`join_gate_topics` 是成功保存话题切分的次数。
  口径上 `join_gate_joins + join_gate_skips` 覆盖所有写下的 decision（`joined` 两个取值）；
  `join_gate_waits` 是 `skips` 的细分，因此 `waits <= skips`。
  同样不新增按群维度，重启归零。
- `store` 是**引擎无关**的一块，六项固定返回、含义随驱动变化：

  | 字段 | PostgreSQL | SQLite |
  |---|---|---|
  | `driver` | `"postgres"` | `"sqlite"` |
  | `target` | DSN，**口令已遮蔽为 `redacted`** | 数据库文件路径 |
  | `path` | **恒为空串** | 数据库文件路径（与 `target` 相同） |
  | `size_bytes` | `pg_database_size(current_database())`（当前库逻辑大小，不含 WAL 与其它库） | 主库文件 `os.Stat` 大小（不含 `-wal` / `-shm`） |
  | `conversations` / `messages` | 行数 | 行数 |

- `store.path` **不再来自引导配置 `DB_PATH`**：它的值来自实际打开的那个 handle，
  在 PostgreSQL 下没有"文件"这个概念，所以固定为 `""`（保留该键只为兼容老前端 ——
  DSN 复制一份到名为 `path` 的字段里会误导所有把它当路径显示的地方）。
  想知道程序到底连了什么，看 `store.driver` + `store.target`。
- `size_bytes` 探测失败（超时 3 秒、权限不足）**不会让接口失败**，只返回 `0`，前端渲染为「未知」。

### `GET /api/health` （公开，无信封，供 docker healthcheck）

`200` + `{"status":"ok"}`；未就绪时 `503` + `{"status":"degraded","reason":"missing credentials: …"}`。
未就绪的条件：凭证缺失（`qq_app_id` / `qq_app_secret` 为空）或尚未拿到有效的 access_token。

## 3. 配置

### `GET /api/config`

```json
{
  "ok": true,
  "data": {
    "source": {
      "file": ".env",
      "overrides_from_db": 3,
      "overridden_keys": ["model", "openai_base_url", "qq_app_id"]
    },
    "readonly": {
      "driver": "postgres",
      "storage": "postgres://bot:redacted@postgres:5432/bot?sslmode=disable",
      "version": "0.2.0"
    },
    "qq_app_secret_set": true,
    "admin_token_set": true,
    "openai_api_key_set": true,
    "openai_api_key_source": "db",
    "editable": { "…": "完整 Settings 文档，见下" }
  }
}
```

- `source.file`：本次启动加载的 dotenv 文件名（**当前实现固定返回 ".env"**）。
- `source.overrides_from_db`：数据库里**有记录**的键数量。
- `source.overridden_keys`：这些键的名单，**已按字母排序**。前端用它标注「已覆盖」。
- `readonly` 只剩**启动期决定、运行期改不了**的三项：

  | 字段 | 含义 |
  |---|---|
  | `driver` | 实际打开的存储引擎：`"postgres"` 或 `"sqlite"` |
  | `storage` | 存储位置。PostgreSQL 下是**口令已遮蔽**的 DSN（`postgres://bot:redacted@…`）；SQLite 下是数据库文件路径 |
  | `version` | 构建版本号（`-ldflags` 注入，Docker 下即 `VERSION`） |

  **`db_path` 已从本块删除**：它是 SQLite 的引导值，在 PostgreSQL 下毫无意义；
  原先的语义由 `driver` + `storage` 覆盖。QQ 接入与监听地址都已进数据库，也不再是只读。
- 三个秘密各自的 `*_set`（`qq_app_secret_set` / `admin_token_set` / `openai_api_key_set`）
  告诉前端「配没配」；`openai_api_key_source` 只有 `db` / `none` 两个值
  （密钥只来自数据库，`.env` 已不参与）。
- `editable` 是**完整的 Settings 文档**（80+ 键），仅 `openai_api_key` / `qq_app_secret` /
  `admin_token` 三个秘密恒为空串。它同时包含策略字段（`trigger_mode` 等）——
  前端日常只用 §4 的 `/api/policies`，但 `PUT /api/config` 实际可以改任意已知键。

`editable` 的键（按用途分组，键名即 JSON 字段名）：

| 分组 | 字段 |
|---|---|
| 提示词与模型 | `system_prompt`、`system_prompt_file`、`openai_base_url`、`openai_api_key`、`model`、`temperature`、`max_tokens`、`request_timeout_seconds`、`context_max_turns`、`context_max_tokens`、`history_ttl_hours` |
| 回复与人味 | `reply_max_chars`、`reply_max_segments`、`reply_footer_enabled`、`early_reply_enabled`、`early_reply_delay_seconds`、`early_reply_text`、`early_reply_recall`、`reply_to_bots`、`quote_reply`、`quote_reply_mode`、`reply_style_variants`、`reply_style_variant_probability`、`humanize_level`、`humanize_delay_scale`、`persona`、`markdown_enabled` |
| 看图与附件 | `vision_enabled`、`vision_max_images`、`media_max_bytes` |
| 能力开关 | `tools_enabled`、`tools_max_steps`、`tools_total_budget_seconds`、`tools_result_max_chars`、`memory_enabled`、`memory_inject_max`、`memory_max_per_scope`、`memory_extract_enabled`、`memory_extract_every`、`web_enabled`、`web_search_provider`、`web_search_base_url`、`exec_enabled`、`exec_timeout_seconds`、`exec_max_output_bytes`、`tasks_enabled`、`tasks_max_per_member`、`tasks_max_delay_hours` |
| 承诺追问 | `commitment_enabled`、`commitment_max_open_per_member` |
| 人类状态 | `human_status_enabled`、`human_status_trigger_messages`、`human_status_ttl_minutes`、`human_status_timeline_messages`、`human_status_vision_enabled`、`human_status_vision_model` |
| 情绪状态（affect） | `affect_enabled`、`affect_pack`、`affect_inject_mode`、`affect_event_classifier`、`affect_tick_seconds`、`affect_inject_max_tokens`（按群覆盖用 `group_overrides[].affect` / `affect_inject_mode`） |
| 自主加入（join_gate） | `join_gate_enabled`、`join_gate_mode`、`join_gate_model`、`join_gate_window`、`join_gate_confidence`、`join_gate_eval_cooldown_seconds`、`join_gate_wait_retry_seconds`、`join_gate_topic_dormant_minutes`、`join_gate_topic_closed_minutes`、`join_gate_min_interval_minutes`、`join_gate_max_per_hour`、`join_gate_max_per_day`（按群覆盖用 `group_overrides[].join_gate`） |
| 两阶段生成（润色） | `polish_enabled`、`polish_model`、`polish_temperature`、`polish_max_tokens`、`polish_timeout_seconds`、`polish_min_chars`（按群覆盖用 `group_overrides[].polish`） |
| 主动消息 | `proactive_level`、`proactive_ratio`、`proactive_max_credits`、`proactive_quiet_start`、`proactive_quiet_end`、`proactive_min_interval_minutes` |
| 接入与运维 | `qq_app_id`、`qq_app_secret`、`qq_sandbox`、`qq_transport`、`qq_intents`、`qq_shard_count`、`qq_webhook_path`、`qq_bot_openid`、`command_panel_enabled`、`admin_token`、`http_addr`、`tls_extra_ca_files`、`tls_insecure_verify`、`log_level`、`log_buffer_size` |
| 手动发送 | `manual_send_enabled`、`manual_send_per_minute`、`manual_send_per_conversation_qpm`、`manual_send_max_segments` |
| 策略 | `trigger_mode`、`context_mode`、`context_scope`、`group_allowlist`、`member_allowlist`、`admin_openids`、`group_overrides`、`blocked_keywords` |
| 并发与限流 | `rate_limit_user_qpm`、`rate_limit_group_qpm`、`group_cooldown_seconds`、`max_concurrent_llm` |

#### 配置语义（前端文案与后台行为的事实来源）

- **模型端点与密钥只来自数据库**：`openai_base_url` 是唯一来源，空串 = 未配置
  （模型调用直接返回 `ai: 模型端点未配置…`，不会偷偷用默认地址）。
  保存即生效（每次请求重新解析，末尾斜杠自动收敛），换端点后要重拉 `/api/models`。
  非法地址（非 http/https、缺 host）在 `PUT` 当场 `400`。
- **上下文预算与输出上限**（默认值与校验范围，`PUT /api/config` 越界即 `400`）：

  | 键 | 默认 | 范围 | 语义 |
  |---|---|---|---|
  | `context_max_tokens` | `256000` | `[256, 10000000]` | 喂给模型的历史 token 预算；10M 是预留上限，不是当前模型的真实窗口 |
  | `max_tokens` | `1024` | `[1, 10000000]` | 单次回复输出上限；默认刻意保持 1024，避免每次请求都向上游索要巨量输出而被拒绝 |

  历史裁剪预算 = `context_max_tokens - max_tokens`（从新到旧累加，超预算即停）。
- **两阶段生成（润色）**：`polish_enabled` 默认 **true**；主模型先产出草稿，再由一次
  **无上下文**的调用（只给「已解析的系统提示词 + 草稿」）改写成人设口吻，最后发送润色稿。
  `polish_model` 默认空串 = 复用 `model`；`polish_temperature` 默认 0.7（[0,2]）；
  `polish_max_tokens` 默认 0 = 自动（草稿估算 token ×1.5，下限 128，上限 `max_tokens`），
  显式上限取 **[1, 8192]**（越界或负数 `400`，与后台控件的 `min=0` / `max=8192` 一致）；
  `polish_timeout_seconds` 默认 20（[5,120]，实际还会被剩余请求预算截短）；
  `polish_min_chars` 默认 0（[0,2000]，草稿 rune 数低于它就跳过润色）。
  **失败一律回退草稿**：500 / 超时 / 空结果都不会让这一轮失败，审计状态仍是 `replied`。
  手动发送、主动消息、失败兜底文案与「让我想想」提前回复**不经过**润色。
  按群覆盖用 `group_overrides[].polish`（`bool | null`，`null` = 跟随全局；只覆盖开关，6 个参数是全局的）。
  落库的 assistant 消息、记忆抽取的 reply 与实际发送文本**都是润色稿**；页脚 token 是 stage1（含工具步）+ stage2 之和。
  观测：`counters.polish_requests` / `counters.polish_fallbacks`，以及每轮的 INFO 日志 `two-stage reply`。
- **`openai_api_key` 只进不出**：GET/PUT 的响应里恒为空串，用 `openai_api_key_set` /
  `openai_api_key_source` 判断；空值提交表示「保持现状」，清空需显式调用对应动作。
- **自发主动**：`proactive_level` ∈ `off` / `auto`（默认 `off`），按群覆盖用
  `group_overrides[].proactive`。`proactive_ratio` 默认 10（3–100，每 N 条人类消息换 1 点额度）；
  `proactive_max_credits` 默认 3（1–10）；`proactive_quiet_start` / `_end` 默认 23 / 8（可跨午夜）；
  `proactive_min_interval_minutes` 默认 10（1–240）。另有：最近 30 分钟必须有人说话、
  连续 2 次主动无人回应降级、每条都写审计（含模型给的「为什么现在说」）。
  **额度口径**是「上一次主动发言之后的**旁观人类消息**」：
  `role=user AND addressed=0 AND kind IN ('dialogue','observed')`。
  - 迁移 `0010` 给 `messages` 加了 `addressed` 列：存量行默认 `1`（视为已寻址，升级后不会拿旧的 @
    历史换额度），`kind=observed` 回填 `0`；全量模式下机器人也回过话的未 @ 对话同样是 `addressed=0`。
  - 因此 **`at_only` 且平台只推 @ 事件的群额度恒为 0**，自发主动自然关闭（D-034 的语义由代码保证）。
  - `silent_streak` 只是「主动发言后无人回应」的计数器；真正拦住「对着死群说话」的是**额度门**
    （没有新的人类消息就没有额度），两次连续无人回应只是额外防线。
- **定时提醒**：`tasks_enabled` 默认 true；`tasks_max_per_member` 默认 5（1–50）、
  `tasks_max_delay_hours` 默认 168（1–720）。按群覆盖用 `group_overrides[].tasks`。
  工具：`schedule_task`（text + `delay_seconds` 或 `at`）、`list_tasks`、`cancel_task`（只作用于当前会话/当前人）。
- **承诺追问（open loop）**：`commitment_enabled` 默认 **true**；`commitment_max_open_per_member`
  默认 **10**（1–50，**防误操作的每人未收口上限，不是追问频率限制**）。
  工具：`create_commitment`（text + `first_delay_seconds` 或 `at`，priority 0–3，可选 `deadline_at`）、
  `list_commitments`、`cancel_commitment`、`ack_commitment`（outcome = done / postpone / cancel；
  postpone 的 `remind_after_seconds` 缺省时按 **4 小时**兜底）。
  **频率由模型判断**（代码只强制两次追问相差 ≥60 秒、≤180 天）；
  **勿扰只认记忆**（不设代码静默时段），追问**原路返回**（群→群、私聊→私聊）。
  模型决策失败时用模板文案 + **3 小时**保守间隔继续，不会卡死。
  观测：`counters.commitment_nudges` / `commitment_acked` / `commitment_postponed`。
- **人类状态感知**：`human_status_enabled` 默认 **true**；`human_status_trigger_messages`
  默认 **20**（5–200，每累计 N 条新消息异步推测一次）；`human_status_ttl_minutes`
  默认 **120**（10–1440）；`human_status_timeline_messages` 默认 **120**（20–400，
  每次推测取多少条消息构建成员时间线）。图片工具：`human_status_vision_enabled`
  默认 **true**，视觉模型 `human_status_vision_model` 默认空串（= 主模型）。
  推测结果只作为回复语气与追问时机的参考，不写进用户可见消息；
  `/human-status [人数]`（管理员）会**立即同步分析一次**再展示结果，不受 `human_status_enabled`
  限制；人数缺省 10、允许 1–200，且只分析过去 24 小时在本会话发过言的人（名单为空
  直接回提示、不调用模型）。失败时回退到未过期缓存。推测输出预算下限 2000 tokens，解析容忍 markdown 围栏、
  数组前后解释文字与被截断的数组（保留已解析对象）；完全解析不出对象时**追加一条合约消息
  重试一次**（不新增 counter，重试的 token 用量见日志 `human status JSON retry`）。
  观测：`counters.human_status_runs` / `human_status_failures` /
  `human_status_image_calls`。
- **情绪状态（affect）**：`affect_enabled` 默认 **false**；关闭时回复、润色与主动消息零变化。
  `affect_pack` 默认 `"daily"`（当前唯一内置包；未知 id 运行期回退 `daily`）；
  `affect_inject_mode` ∈ `off` / `line` / `full`（默认 `line`）；
  `affect_event_classifier` ∈ `off` / `rules`（默认 `rules`）；
  `affect_tick_seconds` 默认 300（60–1800）；`affect_inject_max_tokens` 默认 120（40–300），
  只约束 `full` 档（`line` 固定 ≤25 tokens）。按群覆盖用 `group_overrides[].affect`
  （`bool | null`）与 `group_overrides[].affect_inject_mode`（`string | null`）；
  **全局 `affect_enabled` 是总开关**，群覆盖只能进一步关闭或调档，不能越过全局关；
  `false` 是可靠关闭。状态只影响表达，不影响事实、工具与安全策略；
  默认关是刻意的（见 D-047）。完整设计见
  [AFFECT.md](AFFECT.md)。
- **自主加入（join_gate）**：`join_gate_enabled` 默认 **false**；关闭时未 @ 群消息只记录、
  不评估、不写表。`join_gate_mode` ∈ `off` / `llm`（默认 `llm`；`off` 表示不进入 join gate，未 @ 消息仍走原 trigger gate）；
  `join_gate_model` 默认空串（= 主模型）；`join_gate_window` 默认 20（5–50）；
  `join_gate_confidence` 默认 0.7（0–1）；`join_gate_eval_cooldown_seconds` 默认 60（10–3600）；
  `join_gate_wait_retry_seconds` 默认 30（10–300，上次判定 `wait` 时满这个间隔可绕过评估冷却
  提前重评估；仍需该群有新消息）；`join_gate_min_interval_minutes` 默认 5（1–240）；
  `join_gate_max_per_hour` 默认 3（1–30）；`join_gate_max_per_day` 默认 12（1–100）；
  `join_gate_topic_dormant_minutes` 默认 20（5–240）、`join_gate_topic_closed_minutes`
  默认 180（30–1440，且必须大于 dormant 阈值），两者只做**单向年龄降级**：
  `active` 超时变 `dormant`，任何非 `closed` 话题超时变 `closed`；时间不会把结束的话题升回来。
  按群覆盖用 `group_overrides[].join_gate`（`bool | null`）；**全局 `join_gate_enabled` 是总开关**，
  群覆盖只能进一步关闭，不能越过全局关。判定（`action` = `join` / `wait` / `skip` +
  `addressed_to`）与话题切分（含 `status` / `resumable`）在同一次 LLM 调用里完成；
  解析失败 / 超时 / 非法 JSON / 非法 `action` / 非法 `status` 一律 fail-closed（按 `skip` 记录）。
  引用机器人（`ref_msg_idx` 命中本群 assistant 消息的 `quote_index`）视为 @，不进入闸门。
  完整设计见 [JOIN-GATE.md](JOIN-GATE.md)。
- **人味**：`humanize_level` ∈ `off` / `soft` / `medium` / `strong`（默认 `medium`，空或未知值按 `medium`）。
  `humanize_delay_scale` 默认 1（0.5–3），乘在所有停顿上；`persona` 是一句话人设，附加到系统提示词。
  按群覆盖用 `group_overrides[].humanize`。

  | 档 | 基础停顿 | 每 10 字 | 上限 | 分段间隔 | 未 @ 沉默概率 |
  |---|---|---|---|---|---|
  | off | 0 | 0 | 0 | 0 | 0 |
  | soft | 0.4s | 0.25s | 3s | 0.25s | 0 |
  | medium | 0.8s | 0.6s | 8s | 0.65s | 10% |
  | strong | 1.5s | 0.9s | 15s | 1.1s | 25% |

  停顿按**整轮耗时**计算（目标值 − 模型已花时间）；@机器人 的消息永远回复，
  沉默只作用于群里未被 @ 的普通消息（E2 全量模式下）。
- **口吻轮换（备用表达风格）**：`reply_style_variants` 是一组一句话风格
  （如「用 1–2 个字回复」「带一点翻译腔」），每条 ≤200 字、最多 8 条，提交时去空白去重；
  空数组 = 不启用。`reply_style_variant_probability` ∈ [0,1]（默认 0.25）是**每轮**应用其中
  一条的概率。命中时该条以「本轮说话方式：…」追加到 **stage 1 的系统提示词**（人味之后），
  同一轮的润色阶段复用同一份提示词，所以不会出现草稿一种口吻、润色稿另一种；未命中时
  提示词与关闭该功能逐字节一致。它只影响表达，不改润色阶段的硬约束（不许加事实等）。
- **引用回复的档位**：`quote_reply_mode` ∈ `never`（0%）/ `occasionally`（30%，默认）/
  `often`（70%），每轮按概率决定这一条正式答复是否引用触发消息。旧键 `quote_reply`
  （布尔）继续兼容：写 `true` = `occasionally`、`false` = `never`，两个字段在每次保存后
  同步（`mode != never` ⇔ 布尔为 true）；老库里只有布尔时按布尔映射。按群覆盖仍是布尔
  `group_overrides[].quote_reply`：`false` = 该群 never，`true` = 该群 occasionally
  （粒度不到 often），`null` = 跟随全局档位；**全局 `never` 时群 `true` 也打不开**。
  只有正式答复经过这个判定：提前回复、错误兜底、后台手动发送的显式引用都不抽签。
- **联网**：`web_enabled` 默认 true。`web_search_provider` 取 `"searxng"` 或空（空 = 只有 `web_fetch`）；
  `web_search_base_url` 是 SearxNG 根地址（请求 `{base}/search?format=json`；默认指向内置
  sidecar `http://searxng:8080`）。`web_search` 工具接受 `limit`（1–10，默认 5）；后端 403（未启用
  json）、429（限流）、非 JSON 响应都有明确报错文案，`unresponsive_engines` 作为结果尾部 warning。
  按群覆盖用 `group_overrides[].web`。
  安全语义（搜索后端 origin 窄口）：只放行 `web_search_base_url` 解析出的**精确 `ip:port`**
  （scheme / host / port 全匹配）与公网地址；其它私网 / 回环、同 IP 其它端口一律拒绝；
  跨 origin 重定向必须过「只允许公网」校验（跳公网允许，跳私网才拒）；
  后端解析到 link-local 或云元数据别名（`169.254.169.254` / `100.100.100.200` / `fd00:ec2::254`）
  时在建 client 阶段即失败。搜索 client **不使用 `HTTP(S)_PROXY`**（sidecar 直连）。
  普通出站会放行 `HTTP(S)_PROXY` 解析出的精确 `ip:port`，目标仍由 pre-flight 与每跳重定向校验；
  **残余风险**：代理侧自行解析目标 DNS，DNS rebinding 对 pre-flight 不可见 —— 不要把代理指向不可信网络，
  内网端点放进 `NO_PROXY` 直连。
- **容器内执行**：`exec_enabled` 默认 false；`exec_timeout_seconds` 默认 15（3–60）、
  `exec_max_output_bytes` 默认 8192（512–65536）。按群覆盖用 `group_overrides[].exec`。
- **记忆**：`memory_enabled` 默认 true；`memory_inject_max` 默认 6（1–20）；
  `memory_extract_enabled` 默认 false（每 `memory_extract_every` 轮多一次模型调用，
  `memory_extract_every` 默认 10，1–50）；`memory_max_per_scope` 默认 300（20–5000，达上限淘汰权重最低的一条）。
  按群覆盖用 `group_overrides[].memory`。关闭后既不声明 `remember`/`recall`，也不再把事实注入提示词
  （已有记忆仍保留）。
- **工具**：`tools_enabled` 默认 true；`tools_max_steps` 默认 6（1–12）、
  `tools_total_budget_seconds` 默认 100（10–300）、`tools_result_max_chars` 默认 8000（500–20000）。
  按群覆盖用 `group_overrides[].tools`。关闭时不声明任何工具；
  首次带工具请求失败会自动降级为不带工具重试一次（只打 WARN）。
- **Markdown**：`markdown_enabled` 默认 true，回复以 `msg_type=2` 发送（`content` 留空）。
  平台需要单独申请模板权限（`304036` / `40034127`）；缺权限时自动降级纯文本并停放 24 小时。
- **看图**：`vision_enabled` 默认 true、`vision_max_images` 默认 2；当前消息图片只在**本轮**以
  `data:` URI 发给模型，历史 / 引用 / 合并图片不重发；模型可通过 `view_image`（`media_id`，
  可选 `question`）按需回看，复用 `human_status_vision_model`（空 = 主模型）。
  视觉未启用 / id 失效 / 视觉调用失败都只返回文本、不阻断回复；模型不支持图片时退回纯文本重试一次。
  来源、标注、失败降级与隐私边界见 [VISION.md](VISION.md)。
- **手动发送**：`manual_send_enabled` 默认 true、`manual_send_per_minute` 默认 20、
  `manual_send_per_conversation_qpm` 默认 6、`manual_send_max_segments` 默认 5。
  手动发送占用该群的 QPM 额度，并消耗平台主动消息配额。
- **指令面板**：`command_panel_enabled` 默认 **true**，位于「接入与运维」页（与「立即同步」按钮同一张卡），
  只控制**启动时的自动同步**（群聊 `group` + 私聊 `c2c`，启动后 8s 起、退避重试，失败只记 WARN、
  不影响启动）；关闭后 `POST /api/actions/sync-commands` 仍可手动触发。
  **命令本身与面板无关**：关掉开关照样能在聊天里用命令，面板坏了也不影响命令执行。
  平台限制（面板 ≤ 20 个/机器人、项 ≤ 20/面板、`name` ≤ 14 / `desc` ≤ 30 字符、写 10 QPM / 读 30 QPM）
  见 README「QQ 指令面板」；同步只碰 `remark=bot-harness:commands` 的面板，且**永不删除**。
- **管理员身份**：`admin_openids` 建议填 `user_openid`（应用级、跨群稳定）；填 `member_openid`
  只在该群生效。留空 = **没有任何管理员**，`run_shell` / `settings_read` / `settings_write`
  对所有人关闭（工具定义也不下发，工具内部再校验一次，审计记 `rejected`）；
  `run_shell` 对空名单额外返回 `ErrNoAdminsConfigured`（显式错误），且可用性还要同时满足
  全局 `exec_enabled`、该群未被 `.exec` 关闭、`tools_enabled` 打开。
  后两者的两个例外（`openai_api_key`、`admin_openids` 不可经对话修改）也是刻意的：
  密钥不通过聊天传递，提权入口不能由一条被注入的消息打开。
- **`run_shell` 在容器内执行**：工作目录每次重建并清空、环境变量只保留 `PATH/HOME/LANG/TZ`、
  `ulimit -t/-f/-u/-v` 限制、超时对整个进程组 SIGKILL、输出截断。
  `web_fetch` / `web_search` 走 SSRF 防线：只允许 http/https、拒绝用户名密码、
  解析后逐个校验 IP（回环 / RFC1918 / 链路本地 / 云元数据 / CGNAT），并在真正建连的 socket 上再校验一次
  （防 DNS rebinding）；重定向 ≤3 次且逐跳校验。
- **程序只读数据库位置**：`DATABASE_URL`（PostgreSQL DSN，**非空即优先**）、`DB_PATH`（SQLite 回退）、
  可选的 `ENV_FILE`。`.env` 另有运维键（代理、`ADMIN_BIND`、`VERSION`、`SEARXNG_SECRET`、
  `POSTGRES_PASSWORD`）只给 compose / 构建 / sidecar / PG 容器用，不再承载业务配置。升级时
  `SeedFromEnv` 会把旧 `.env` 的值一次性导入数据库（只导入数据库尚无记录的键），之后 `.env` 不再生效。
  注意 `DATABASE_URL` 与 `POSTGRES_PASSWORD` **不**是「配置项」：它们决定的是数据库在哪、用什么口令进去，
  只能来自环境；其中 `DATABASE_URL` 里的口令在 `readonly.storage` 与日志里恒为 `redacted`。

### `PUT /api/config`

请求体是上述 `editable` 的**部分字段**（一个 JSON 对象；省略即不改）。

响应 `200`：

```json
{
  "ok": true,
  "data": {
    "settings": { "…": "更新后的完整 Settings（三个秘密按只进不出的规则处理）" },
    "warnings": [],
    "restart_required": []
  }
}
```

- **`restart_required` 当前恒为 `[]`**：需要重启的字段（`http_addr`、`tls_*`、`log_buffer_size`）
  由前端自己提示，接口不再尝试推断。其余字段保存即生效。
- `warnings` 当前恒为 `[]`（平台权限相关的提示只出现在 `/api/policies`）。
- 校验失败、类型错误、未知键、空体一律 `400` + `error.code = "invalid_request"`：
  - 空体：「请求体为空」