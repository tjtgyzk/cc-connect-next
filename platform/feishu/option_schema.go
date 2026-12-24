package feishu

import (
	"strconv"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	"github.com/timmyagentic/cc-connect-next/core"
)

func init() {
	core.RegisterPlatformConfigOptions("feishu", feishuConfigOptions(lark.FeishuBaseUrl))
	core.RegisterPlatformConfigOptions("lark", feishuConfigOptions(lark.LarkBaseUrl))
}

func feishuConfigOptions(defaultDomain string) []core.ConfigOption {
	options := core.DescribePlatformOptions([]string{
		"allow_chat", "allow_from", "app_id", "app_secret", "callback_path", "domain", "done_emoji",
		"enable_feishu_card", "encrypt_key", "group_only", "group_reply_all", "group_reply_all_chats",
		"image_batch_window_ms", "mention_map", "peer_bots", "port", "progress_style", "reaction_emoji",
		"lark_cli_oauth_callback_addr", "lark_cli_oauth_callback_path", "lark_cli_oauth_cache_dir",
		"lark_cli_oauth_redirect_uri", "lark_cli_oauth_scopes",
		"reply_to_trigger", "require_mention", "resolve_mentions", "respond_to_at_everyone_and_here",
		"share_session_in_channel", "thread_isolation",
		"turn_record_enabled", "turn_record_mode", "turn_record_wiki_token", "turn_record_app_token", "turn_record_table_id", "turn_record_fields",
		"turn_record_trace_seed_template", "turn_record_trace_url_prefix",
	})
	for i := range options {
		option := &options[i]
		switch option.Key {
		case "allow_chat":
			option.Default = "empty"
			option.Description = "Restrict access to a comma-separated list of Feishu/Lark chat IDs; empty or '*' allows every chat."
			option.DescriptionZH = "将访问限制为逗号分隔的飞书/Lark 会话 ID；留空或 '*' 表示允许所有会话。"
		case "app_id":
			option.Default = "none"
			option.DefaultSource = core.ConfigDefaultNone
			option.Requirement = core.ConfigRequirementRequired
			option.Description = "Identify the Feishu/Lark bot application; this option is required."
			option.DescriptionZH = "标识飞书/Lark 机器人应用；此配置必填。"
		case "app_secret":
			option.Default = "none"
			option.DefaultSource = core.ConfigDefaultNone
			option.Requirement = core.ConfigRequirementRequired
			option.Description = "Authenticate the Feishu/Lark bot application; this sensitive option is required."
			option.DescriptionZH = "认证飞书/Lark 机器人应用；此敏感配置必填。"
		case "callback_path":
			option.Default = defaultCallbackPath
			option.Description = "Set the inbound webhook callback path used when encrypt_key enables webhook mode."
			option.DescriptionZH = "设置 encrypt_key 启用 Webhook 模式后使用的入站回调路径。"
		case "domain":
			option.Default = defaultDomain
			option.Description = "Override the Feishu/Lark OpenAPI and WebSocket base URL; Feishu and Lark use different SDK defaults."
			option.DescriptionZH = "覆盖飞书/Lark OpenAPI 与 WebSocket 基础地址；飞书和 Lark 使用不同的 SDK 默认值。"
		case "done_emoji":
			option.Default = defaultDoneEmoji
			option.Description = "Choose the completion reaction. 'none' disables it; reaction_emoji = 'none' also disables the implicit completion reaction unless done_emoji is set explicitly."
			option.DescriptionZH = "选择完成时的表情回应。'none' 表示关闭；reaction_emoji = 'none' 也会关闭隐式完成回应，除非显式设置 done_emoji。"
			option.PresetValues = []core.ConfigPresetValue{{Preset: "starter/recommended-feishu", Value: defaultDoneEmoji, Description: "Pinned for completion notification.", DescriptionZH: "固定完成通知表情。"}}
		case "enable_feishu_card":
			option.Default = "true"
			option.Description = "Use Feishu/Lark interactive cards for replies; false falls back to non-card replies."
			option.DescriptionZH = "使用飞书/Lark 互动卡片回复；设为 false 时回退为非卡片回复。"
			option.PresetValues = []core.ConfigPresetValue{{Preset: "starter/recommended-feishu", Value: "true", Description: "Use interactive answer cards.", DescriptionZH: "使用互动回答卡片。"}}
		case "encrypt_key":
			option.Default = "unset"
			option.Description = "Leave unset to consume events over WebSocket; set the event encrypt key to select webhook mode and decrypt webhook events."
			option.DescriptionZH = "留空时通过 WebSocket 消费事件；设置事件 Encrypt Key 后切换为 Webhook 模式并解密 Webhook 事件。"
		case "group_only":
			option.Default = "false"
		case "group_reply_all":
			option.Default = "false"
			option.Description = "Reply to every group message without an explicit bot mention, unless a non-empty group_reply_all_chats allowlist takes precedence."
			option.DescriptionZH = "无需明确 @ 机器人即可回复所有群消息；但非空 group_reply_all_chats 白名单优先。"
			option.PresetValues = []core.ConfigPresetValue{{Preset: "starter/recommended-feishu", Value: "true", Description: "Answer group messages without an @mention; scope allow_from/allow_chat first.", DescriptionZH: "群聊无需 @ 即回复；应先配置 allow_from/allow_chat 范围。"}}
		case "group_reply_all_chats":
			option.Type = "string | string[]"
			option.Default = "empty"
			option.Description = "Allow mention-free replies only in selected chat IDs. Accepts a comma-separated string or string array; a non-empty list takes precedence over group_reply_all."
			option.DescriptionZH = "仅在指定会话 ID 中允许无需 @ 的回复。支持逗号分隔字符串或字符串数组；非空列表优先于 group_reply_all。"
			option.Example = `group_reply_all_chats = "oc_chat_a,oc_chat_b"`
		case "image_batch_window_ms":
			option.Type = "integer"
			option.Default = strconv.FormatInt(defaultImageBatchWindow.Milliseconds(), 10)
			option.Description = "Batch consecutive images from one session after this quiet window in milliseconds. Zero uses the 500 ms fallback; negative values are rejected."
			option.DescriptionZH = "同一会话的连续图片在该静默窗口（毫秒）后合并处理。0 仍使用 500 ms 回退值；负数会被拒绝。"
		case "lark_cli_oauth_redirect_uri":
			option.Type = "string"
			option.Default = "empty"
			option.Description = "OAuth redirect URI registered in the Feishu/Lark app for per-user lark-cli document authorization. The resulting user access token is injected as LARKSUITE_CLI_USER_ACCESS_TOKEN."
			option.DescriptionZH = "在飞书/Lark 应用中登记的用户级 lark-cli 文档授权回调地址。获取的 user access token 会注入为 LARKSUITE_CLI_USER_ACCESS_TOKEN。"
			option.Example = `lark_cli_oauth_redirect_uri = "https://example.com/feishu/oauth/callback"`
		case "lark_cli_oauth_scopes":
			option.Type = "string"
			option.Default = "all"
			option.Description = "Space-separated Feishu/Lark user scopes requested by the lark-cli document authorization link. 'all' (default) requests all document-related scopes enabled for the app, falling back to the built-in document scope set."
			option.DescriptionZH = "lark-cli 飞书文档授权链接请求的用户权限，多个 scope 用空格分隔。'all'（默认）表示请求应用已开通的全部文档相关权限；无法查询时使用内置文档权限集合。"
		case "lark_cli_oauth_cache_dir":
			option.Type = "string"
			option.Default = defaultLarkOAuthCacheDir
			option.Description = "Directory for per-open_id lark-cli user OAuth token cache files (0600 JSON)."
			option.DescriptionZH = "按 open_id 保存 lark-cli 用户 OAuth token 的缓存目录（0600 JSON 文件）。"
		case "lark_cli_oauth_callback_addr":
			option.Type = "string"
			option.Default = "empty"
			option.Description = "Optional local listen address for the Feishu/Lark OAuth callback HTTP server, for example :9821. Leave empty to use the callback-URL paste flow."
			option.DescriptionZH = "可选的飞书/Lark OAuth 回调 HTTP 监听地址，例如 :9821。留空时使用回调 URL 粘贴流程。"
		case "lark_cli_oauth_callback_path":
			option.Type = "string"
			option.Default = defaultLarkOAuthCallbackPath
			option.Description = "HTTP path served by the built-in lark-cli OAuth callback server."
			option.DescriptionZH = "内置 lark-cli OAuth 回调服务监听的 HTTP 路径。"
		case "mention_map":
			option.Type = "table"
			option.Default = "empty"
			option.Description = "Map a friendly bot name to its open_id for outbound native @ mentions; requires resolve_mentions = true."
			option.DescriptionZH = "将友好机器人名称映射到 open_id，以便出站消息使用原生 @；要求 resolve_mentions = true。"
			option.Requires = []string{"resolve_mentions = true"}
			option.Example = `mention_map = { Reviewer-Bot = "ou_bot_open_id" }`
		case "peer_bots":
			option.Type = "table"
			option.Default = "empty"
			option.Description = "Map each peer bot app_id to a friendly alias for quoted-reply attribution."
			option.DescriptionZH = "将每个对端机器人 app_id 映射为友好别名，用于引用回复归因。"
			option.Example = `peer_bots = { cli_peer_app_id = "Reviewer-Bot" }`
		case "port":
			option.Type = "string"
			option.Default = defaultWebhookPort
			option.Description = "Set the webhook-mode listening port as a quoted string."
			option.DescriptionZH = "以带引号的字符串设置 Webhook 模式监听端口。"
		case "progress_style":
			option.Default = defaultProgressStyle
			option.Values = []string{"legacy", "compact", "card"}
			option.Description = "Choose legacy, compact, or card progress rendering for Feishu/Lark replies."
			option.DescriptionZH = "选择飞书/Lark 回复的 legacy、compact 或 card 进度展示样式。"
		case "reaction_emoji":
			option.Default = defaultReactionEmoji
			option.Description = "Choose the processing reaction; 'none' disables it and also suppresses the implicit done reaction."
			option.DescriptionZH = "选择处理中表情回应；'none' 会关闭它，并同时抑制隐式完成回应。"
		case "reply_to_trigger":
			option.Default = "true"
			option.Description = "Reply using the triggering message as the target. When false, ordinary replies are created without quoting it; a real topic isolated by thread_isolation still targets that topic's thread_id to preserve topic locality."
			option.DescriptionZH = "以触发消息作为回复目标。设为 false 时普通回复不再引用该消息；由 thread_isolation 隔离的真实话题仍会指向该话题的 thread_id，以保持话题归属。"
			option.PresetValues = []core.ConfigPresetValue{{Preset: "starter/recommended-feishu", Value: "true", Description: "Quote the triggering message in ordinary chats.", DescriptionZH: "在普通会话中引用触发消息。"}}
		case "require_mention":
			option.Default = "true"
			option.Description = "Require an explicit bot mention in group chats. Setting false is a compatibility alias for group_reply_all = true; true does not override an explicit group_reply_all setting."
			option.DescriptionZH = "群聊中要求明确 @ 机器人。设为 false 是 group_reply_all = true 的兼容别名；true 不会覆盖显式 group_reply_all 配置。"
		case "resolve_mentions":
			option.Default = "false"
			option.Description = "Resolve inbound Feishu/Lark mentions to readable names and enable mention_map for outbound native bot mentions."
			option.DescriptionZH = "将入站飞书/Lark @ 解析为可读名称，并启用 mention_map 以发送原生机器人 @。"
		case "respond_to_at_everyone_and_here":
			option.Default = "false"
		case "share_session_in_channel":
			option.Default = "false"
			option.Description = "Share one Agent session among users in the same non-isolated channel; thread_isolation can still give real topics separate sessions."
			option.DescriptionZH = "让同一非隔离频道内的用户共享一个 Agent 会话；thread_isolation 仍可为真实话题建立独立会话。"
		case "thread_isolation":
			option.Type = "string | boolean (legacy)"
			option.Default = "off"
			option.Values = []string{"off", "topics_only", "topic_per_message"}
			option.Description = "Choose Feishu/Lark topic isolation scope. off keeps legacy per-user/channel sessions. topics_only isolates every real topic whose event carries thread_id, including P2P topics; ordinary group messages stay in the main chat and ordinary non-topic private messages keep their existing session. topic_per_message additionally gives every top-level group message its own topic/session. Real topics get an independent Agent session and workspace binding in both enabled modes. Omitting the key maps to off; legacy true maps to topic_per_message and false maps to off. New Starter and recommended profiles write topics_only."
			option.DescriptionZH = "选择飞书/Lark 话题隔离范围。off 沿用旧版按用户/频道会话；topics_only 隔离事件携带 thread_id 的所有真实话题（包括 P2P 私聊话题），普通群消息留在群主会话，普通无话题私聊保持原会话；topic_per_message 还会让每条群主会话消息拥有独立话题/session。两种启用模式都会给真实话题独立 Agent 会话和工作区绑定。省略该键映射 off；旧 true 映射 topic_per_message，旧 false 映射 off；新 Starter 和推荐 Profile 写入 topics_only。"
			option.Keywords = []string{"topic isolation", "multiple topics", "话题隔离", "话题独立", "多个话题"}
			option.PresetValues = []core.ConfigPresetValue{{Preset: "starter/recommended-feishu", Value: "topics_only", Description: "Isolate real topics without promoting ordinary group messages.", DescriptionZH: "隔离真实话题，不把普通群消息提升为话题。"}}
		case "turn_record_enabled":
			option.Type = "boolean"
			option.Default = "false"
			option.Requires = []string{"turn_record_app_token or turn_record_wiki_token, and turn_record_table_id"}
			option.Description = "Opt in to recording delivered turns in a Feishu Bitable. turn_record_mode defaults to one row per turn; topic mode maintains one main row per isolated topic/session. Recording is best-effort and never blocks or fails the user turn."
			option.DescriptionZH = "开启成功交付回合的多维表格归档。turn_record_mode 默认每轮一行，topic 模式按隔离话题/session 维护一条主记录。记录为尽力而为，绝不阻塞或影响用户回合。"
			option.Keywords = []string{"turn record", "bitable", "audit log", "回合记录", "多维表格", "审计"}
		case "turn_record_mode":
			option.Type = "string"
			option.Default = turnRecordModeTurn
			option.Values = []string{turnRecordModeTurn, turnRecordModeTopic}
			option.Requires = []string{"topic requires turn_record_fields.task_id, turn_count, conversation, trace_history, archive_state and record_kind"}
			option.Description = "Choose turn (one row per delivered answer) or topic (one main record per isolated topic and local session; /new starts another record). Ordinary non-topic messages remain independent. Topic mode retains the original question/requester, latest answer and time, complete ordered conversation and trace history, and accumulated duration/tool count. It validates native field types and versioned archive state before updating, deduplicates native session/turn IDs or message IDs across restarts, and refuses conflicting turns or duplicate task IDs. Deploy only one archive writer per table; do not mix old and new writer versions, and this is not cross-process compare-and-swap. Queueing remains best-effort. Text/state above 100000 bytes is rejected without truncation; existing rows are not automatically migrated."
			option.DescriptionZH = "选择 turn（每次交付答复一行）或 topic（每个隔离话题及本地 session 一条主记录，/new 新建）。普通无话题消息保持独立。topic 保留首次问题和提问人、最新答案与时间、完整有序多轮对话及 Trace 历史，累计耗时与工具次数；写前验证原生字段类型及带版本的归档状态，按原生 session/turn ID 或消息 ID 跨重启去重，冲突回合及重复任务 ID 拒绝覆盖。每张表只部署一个归档写入实例，禁止新旧版本写入实例混跑，不提供跨进程 CAS；队列仍是尽力而为，文本或状态超过 100000 字节时拒绝截断写入，已有记录不自动迁移。"
			option.Keywords = []string{"topic archive", "follow-up deduplication", "one topic one record", "话题归档", "追加问题", "一个话题一条", "多轮问答", "汇总耗时"}
		case "turn_record_wiki_token":
			option.Type = "string"
			option.Default = defaultTurnRecordWikiToken
			option.Description = "Wiki node token of the target Bitable. Resolved to the base app_token at runtime and cached. Ignored when turn_record_app_token is set."
			option.DescriptionZH = "目标多维表格的 wiki 节点 token，运行时解析为 base app_token 并缓存；设置 turn_record_app_token 时忽略。"
		case "turn_record_app_token":
			option.Type = "string"
			option.Default = "empty"
			option.Description = "Base app_token of the target Bitable when it is not wiki-hosted. When set, wiki resolution is skipped."
			option.DescriptionZH = "目标多维表格的 base app_token（非 wiki 托管时使用）；设置后跳过 wiki 解析。"
		case "turn_record_table_id":
			option.Type = "string"
			option.Default = defaultTurnRecordTableID
			option.Description = "Target data table id inside the Bitable."
			option.DescriptionZH = "多维表格内的目标数据表 id。"
		case "turn_record_trace_seed_template":
			option.Type = "string"
			option.Default = "empty"
			option.Requires = []string{"turn_record_trace_url_prefix and turn_record_fields.trace for generated links"}
			option.Description = "Opt-in exporter trace-ID template containing both {session_id} and {turn_id}; other or malformed placeholders are rejected. Replace with exact native terminal IDs, SHA-256 hash the literal seed bytes and use the first 32 lowercase hex characters. The template must match the actual exporter, including literal whitespace, parent-trace and seed behavior. No link is generated if either native ID or either trace option is missing. A generated link does not guarantee trace upload succeeded."
			option.DescriptionZH = "可选的 exporter trace ID 模板，必须包含 {session_id} 和 {turn_id}，拒绝其他或格式错误的占位符。替换为该轮准确的原生终态 ID，对种子原始字节计算 SHA-256，取前 32 位小写十六进制字符。模板必须与实际 exporter（包括字面空白、父 trace 和 seed 行为）一致；缺少任一原生 ID 或任一 trace 配置时不生成链接。生成链接不代表 trace 已成功上传。"
		case "turn_record_trace_url_prefix":
			option.Type = "string"
			option.Default = "empty"
			option.Requires = []string{"turn_record_trace_seed_template and turn_record_fields.trace for generated links"}
			option.Description = "HTTP(S) trace-page URL prefix without user information, query or fragment. A trailing slash and the configured exporter trace ID are appended. Empty disables generated links; an explicitly supplied TurnRecord trace URL takes precedence. The target project must match the exporter, and the URL does not guarantee successful ingestion."
			option.DescriptionZH = "trace 页面 HTTP(S) URL 前缀，禁止用户信息、查询参数和片段。末尾补一个斜杠并追加配置算法生成的 trace ID；留空不生成链接，TurnRecord 已提供的 trace URL 优先。目标项目须与 exporter 一致，URL 不保证已成功入库。"
		case "turn_record_fields":
			option.Type = "table"
			option.Default = "built-in seven Chinese column names; enrichment mappings empty"
			option.Description = "Map time, name, user_id, chat, model, question and answer to existing text columns. Optional requester (person/type 11, same-app open_id), trace (URL/type 15), duration (number/type 2, seconds including user waits but excluding queue time), tool_count (number/type 2) and summary (text/type 1) mappings default to empty and are omitted unless configured. Mapping values must be column-name strings; enrichment columns must be distinct. Create the correctly typed columns before enabling their mappings. Missing trace or summary data is omitted. The legacy user_id remains the tenant user_id; identity IDs are never displayed as nicknames."
			option.DescriptionZH = "将 time、name、user_id、chat、model、question、answer 映射到已有文本列。新增可选 requester（人员/type 11，同应用 open_id）、trace（超链接/type 15）、duration（数字/type 2，单位秒，含用户等待、不含排队）、tool_count（数字/type 2）、summary（文本/type 1）；默认空，仅配置后写入。映射值须为列名字符串，新增列不得与其他映射重名；启用前须建好对应类型的列。缺失的 trace、summary 不写入；原 user_id 仍为租户 user_id，身份 ID 不作为昵称展示。"
			option.Description += " Topic mode additionally requires task_id (text/type 1), turn_count (number/type 2), conversation, trace_history, archive_state and record_kind (text/type 1). archive_state holds the canonical versioned JSON journal; task_id and archive_state may be hidden in views but must remain writable. record_kind is set to 主记录."
			option.DescriptionZH += " topic 模式另需 task_id（文本/type 1）、turn_count（数字/type 2）、conversation、trace_history、archive_state、record_kind（文本/type 1）映射；archive_state 保存可重算的带版本 JSON 原始归档数据，task_id 与 archive_state 可在视图隐藏但须可写；record_kind 固定写入“主记录”。"
			option.Description += " Optional per-turn timing metrics are an all-or-none group of six distinct number/type 2 columns: active_duration (sum of measured processing seconds after subtracting user waits), user_wait_duration (sum of user-wait seconds), timed_turn_count (valid timed turns), slow_turn_count (net processing strictly over 300 seconds), mean_turn_duration (active_duration / timed_turn_count) and slow_turn_ratio (slow_turn_count / timed_turn_count, 0..1). Both modes support this group. Only positive-duration turns whose wait timing is measured or reconstructed contribute; legacy unknown timing is excluded, never assumed to be zero wait. With no valid samples, both counts are zero and the other four metrics are null. duration remains wall-clock seconds. For dashboard totals use SUM(active_duration) / SUM(timed_turn_count) and SUM(slow_turn_count) / SUM(timed_turn_count), never an average of topic averages or ratios."
			option.DescriptionZH += " 可选单轮计时指标须整组配置六个互不重名的数字/type 2 列：active_duration（扣除用户等待后的净处理秒数合计）、user_wait_duration（用户等待秒数合计）、timed_turn_count（有效计时轮数）、slow_turn_count（单轮净处理严格超过 300 秒的轮数）、mean_turn_duration（净处理合计/有效轮数）、slow_turn_ratio（慢回复数/有效轮数，0..1）。turn/topic 均支持此组；仅计入总时长大于零、等待计时来源为 measured 或 reconstructed 的轮次，历史未知计时排除，不按零等待处理。无有效样本时两个轮数为零，其余四项为空；duration 仍为累计自然耗时。仪表盘总均值须用 SUM(active_duration)/SUM(timed_turn_count)，慢回复比例用 SUM(slow_turn_count)/SUM(timed_turn_count)，不得平均各话题均值或比例。"
			option.Keywords = append(option.Keywords, "average turn duration", "slow reply ratio", "user wait", "平均单轮耗时", "慢回复比例", "扣除用户等待", "有效计时轮数")
		}
		if option.DefaultSource == core.ConfigDefaultAdapter && option.Default != "unset" {
			option.DefaultSource = core.ConfigDefaultBuiltin
		}
	}
	options = core.ConfigureOptionExample(options, "group_reply_all_chats", `group_reply_all_chats = "oc_chat_a,oc_chat_b"`)
	options = core.ConfigureOptionExample(options, "mention_map", `mention_map = { Reviewer-Bot = "ou_bot_open_id" }`)
	options = core.ConfigureOptionExample(options, "peer_bots", `peer_bots = { cli_peer_app_id = "Reviewer-Bot" }`)
	options = core.ConfigureOptionExample(options, "turn_record_enabled", "turn_record_enabled = true")
	options = core.ConfigureOptionExample(options, "turn_record_mode", `turn_record_mode = "turn"`)
	options = core.ConfigureOptionExample(options, "turn_record_wiki_token", `turn_record_wiki_token = "F9ETwBtfRilKbfkMc03cEnvJn2f"`)
	options = core.ConfigureOptionExample(options, "turn_record_table_id", `turn_record_table_id = "tblPMqd52KLMKqrh"`)
	options = core.ConfigureOptionExample(options, "turn_record_trace_seed_template", `turn_record_trace_seed_template = "{session_id}:{turn_id}:trace:1"`)
	options = core.ConfigureOptionExample(options, "turn_record_trace_url_prefix", `turn_record_trace_url_prefix = "https://langfuse.example.com/project/project-id/traces/"`)
	options = core.ConfigureOptionExample(options, "turn_record_fields", `turn_record_fields = { time = "时间", name = "昵称", user_id = "user_id", chat = "群名", model = "模型", question = "问题", answer = "答案", requester = "提问人", trace = "Trace", duration = "耗时（秒）", tool_count = "工具调用次数", summary = "摘要", task_id = "任务ID", turn_count = "交互轮数", conversation = "完整对话", trace_history = "历史Trace", archive_state = "归档数据", record_kind = "归档类型", active_duration = "累计净处理耗时（秒）", user_wait_duration = "等待补充耗时（秒）", timed_turn_count = "有效计时轮数", slow_turn_count = "慢回复数", mean_turn_duration = "平均单轮耗时（秒）", slow_turn_ratio = "慢回复比例" }`)
	return options
}
