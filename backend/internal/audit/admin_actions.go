package audit

// Spec 17-12：管理端统一审计动作名。
//
// 命名口径：`admin.<对象类型>.<动作>`，与既有 actions.go（Spec 07/09 的业务动作）
// 共用同一套审计表与同一套前缀语义，凡 `admin.` 开头的动作都会被 mirrorRows 归入
// admin_access_logs（仅管理员可见），不会泄漏到用户自己看到的操作历史里。
//
// 为什么单独开这个文件而不是往 actions.go 里加：actions.go 由并行任务在改，
// 常量表在这里新增、在那里保留，两边都能引用同一包内的符号，不产生重复动作名。
const (
	// 用户管理（/api/v1/admin/users）
	ActionAdminUserDeactivateApprove = "admin.user.deactivate_approve" // 批准注销申请
	ActionAdminUserDeactivateReject  = "admin.user.deactivate_reject"  // 驳回注销申请
	ActionAdminUserWriteFallback     = "admin.user.write"              // 挂载式注册下的未知用户管理写操作

	// 功能开关（/api/v1/admin/feature-configs）
	ActionAdminFeatureConfigSave   = "admin.feature_config.save"
	ActionAdminFeatureConfigDelete = "admin.feature_config.delete"

	// 存储 / OAuth / 邮件 / 系统配置
	ActionAdminStorageConfigSave   = "admin.storage_config.save"
	ActionAdminStorageConfigTest   = "admin.storage_config.test"
	ActionAdminStorageConfigDelete = "admin.storage_config.delete"
	ActionAdminStorageConfigWrite  = "admin.storage_config.write"
	ActionAdminOAuthConfigSave     = "admin.oauth_config.save"
	ActionAdminOAuthConfigDelete   = "admin.oauth_config.delete"
	ActionAdminOAuthConfigWrite    = "admin.oauth_config.write"
	ActionAdminMailConfigSave      = "admin.mail_config.save"
	ActionAdminMailConfigTest      = "admin.mail_config.test"
	ActionAdminMailConfigDelete    = "admin.mail_config.delete"
	ActionAdminMailConfigWrite     = "admin.mail_config.write"
	ActionAdminSystemConfigSet     = "admin.system_config.set"
	ActionAdminSystemConfigDelete  = "admin.system_config.delete"
	ActionAdminSystemConfigWrite   = "admin.system_config.write"

	// WAF 与 URL 封禁
	ActionAdminWafAllowlistAdd    = "admin.waf.allowlist_add"
	ActionAdminWafAllowlistDelete = "admin.waf.allowlist_delete"
	ActionAdminWafWrite           = "admin.waf.write"
	ActionAdminUrlBanProjectScope = "admin.url_ban.create_project" // 项目前缀级封禁
	ActionAdminUrlBanUserScope    = "admin.url_ban.create_user"    // 用户维度封禁
	ActionAdminUrlBanWrite        = "admin.url_ban.write"

	// 审核队列与审核配置
	ActionAdminModerationTransition   = "admin.moderation.transition" // 复核队列判定
	ActionAdminModerationPreview      = "admin.moderation.preview"    // 查看未过审原图（明文）
	ActionAdminModerationConfigSave   = "admin.moderation_config.save"
	ActionAdminModerationConfigDelete = "admin.moderation_config.delete"
	ActionAdminModerationConfigTest   = "admin.moderation_config.test"

	// 内容指纹白名单（phash）
	ActionAdminPhashCreate = "admin.phash.create"
	ActionAdminPhashDelete = "admin.phash.delete"
	ActionAdminPhashWrite  = "admin.phash.write" // 挂载式注册兜底

	// Webhook 配置
	ActionAdminWebhookSave   = "admin.webhook.save"
	ActionAdminWebhookDelete = "admin.webhook.delete"
	ActionAdminWebhookWrite  = "admin.webhook.write"

	// 站点信息公示（site-info：备案 / 联系渠道 / 协议 / 资质）
	ActionAdminSiteInfoProfileUpdate  = "admin.site_info.profile_update"
	ActionAdminSiteInfoDetect         = "admin.site_info.detect"
	ActionAdminSiteInfoQRUpload       = "admin.site_info.qr_upload"
	ActionAdminSiteInfoFileDelete     = "admin.site_info.file_delete"
	ActionAdminSiteInfoFileView       = "admin.site_info.file_view" // 查看未加水印原件（明文）
	ActionAdminSiteInfoChannelCreate  = "admin.site_info.channel_create"
	ActionAdminSiteInfoChannelUpdate  = "admin.site_info.channel_update"
	ActionAdminSiteInfoChannelDelete  = "admin.site_info.channel_delete"
	ActionAdminSiteInfoChannelReorder = "admin.site_info.channel_reorder"
	ActionAdminSiteInfoWrite          = "admin.site_info.write"

	// 日志：保留策略改动 + 取证数据批量读取（后台日志页可整屏复制导出，按敏感读留痕）
	ActionAdminLogRetentionUpdate = "admin.log.retention.update"
	ActionAdminLogQuery           = "admin.log.query"
	ActionAdminClientIPDiag       = "admin.client_ip.diag" // 回显转发头原文（可能含 Authorization/Cookie）

	// 只读列表/详情（Spec 17-12 矩阵登记用）：这些读默认不留痕（Sensitive=false），
	// 但矩阵要能回答「这条路由为什么不在审计里」，所以每条只读路由同样有动作名。
	ActionAdminModerationList       = "admin.moderation.list"
	ActionAdminModerationStats      = "admin.moderation.stats"
	ActionAdminModerationConfigList = "admin.moderation_config.list"
	ActionAdminFeatureConfigList    = "admin.feature_config.list"
	ActionAdminStatsRead            = "admin.stats.read"

	// 兜底：映射表未覆盖到的管理端写操作仍会留痕，动作名沿用历史口径 admin.config.<method>，
	// 并在 metadata 里标 mapped=false。绝不因为「忘了登记」而不记。
	ActionAdminConfigFallback = "admin.config."
)
