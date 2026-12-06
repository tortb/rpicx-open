package audit

import "strings"

// AdminRouteRule 是「管理端路由 → 审计动作」映射表的一条登记。
//
// 设计口径：
//   - Pattern 与 cmd/api/main.go 里 mux.Handle 的注册字符串原文一致（含 {id} 这类通配段，
//     也含以 "/" 结尾的子树挂载），守卫测试按原文做包含判定，避免规范化差异造成假失败。
//   - Method 为空串表示「挂载式注册（不区分方法）下的任意方法」，用于给这类路由兜底命名。
//   - Sensitive 为 true 才让 GET 留痕：只登记导出/查看明文这类取证相关读，
//     普通列表读不记，否则审计会被翻页淹没，真正需要取证的配置变更反而找不到。
//   - Fallback 为 true 表示该条是某个模块的兜底动作（子路由未逐条登记时用它）。
type AdminRouteRule struct {
	Method     string
	Pattern    string
	Action     string
	ObjectType string
	Sensitive  bool
	Fallback   bool
	Note       string
}

// ShouldAudit 判定某个请求方法在该规则下是否需要留痕。
func (r *AdminRouteRule) ShouldAudit(method string) bool {
	if r == nil {
		return false
	}
	if isWriteMethod(method) {
		return true
	}
	return r.Sensitive && method == "GET"
}

func isWriteMethod(method string) bool {
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}

// IsWriteMethod 暴露给中间件与测试：管理端「写操作」的判定口径。
func IsWriteMethod(method string) bool { return isWriteMethod(method) }

// AdminRouteRules 是全量映射表。新增管理端接口时必须在这里补一条，
// 否则 backend/internal/middleware/admin_audit_coverage_test.go 会失败。
var AdminRouteRules = []AdminRouteRule{
	// ---- 用户管理 ----
	{Method: "GET", Pattern: "/api/v1/admin/users", Action: ActionAdminUserList, ObjectType: "user",
		Note: "列表读：handler 已按 admin.user.list 留痕，中间件不重复落行（Sensitive=false）"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/ban", Action: ActionAdminUserBan, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/unban", Action: ActionAdminUserUnban, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/role", Action: ActionAdminUserRole, ObjectType: "user",
		Note: "提权动作：目标角色与授予动作必须留痕"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/logout", Action: ActionAdminUserLogout, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/email", Action: ActionAdminUserEmail, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/force-password-reset", Action: ActionAdminUserPasswordReset, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/storage-quota", Action: ActionAdminUserStorageQuota, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/deactivate/approve", Action: ActionAdminUserDeactivateApprove, ObjectType: "user"},
	{Method: "POST", Pattern: "/api/v1/admin/users/{id}/deactivate/reject", Action: ActionAdminUserDeactivateReject, ObjectType: "user"},
	{Method: "", Pattern: "/api/v1/admin/users/", Action: ActionAdminUserWriteFallback, ObjectType: "user", Fallback: true,
		Note: "挂载式注册兜底：用户管理下未逐条登记的新写路由"},

	// ---- 功能开关 ----
	{Method: "GET", Pattern: "/api/v1/admin/feature-configs", Action: ActionAdminFeatureConfigList, ObjectType: "feature_config",
		Note: "开关列表读：不记（Sensitive=false），切换开关本身才是取证点"},
	{Method: "POST", Pattern: "/api/v1/admin/feature-configs", Action: ActionAdminFeatureConfigSave, ObjectType: "feature_config"},
	{Method: "DELETE", Pattern: "/api/v1/admin/feature-configs/{key}", Action: ActionAdminFeatureConfigDelete, ObjectType: "feature_config",
		Note: "{key} 不是 UUID，对象主键以 metadata.object_key 落库"},

	// ---- 平台侧对象存储配置 ----
	{Method: "POST", Pattern: "/api/v1/admin/storage-configs", Action: ActionAdminStorageConfigSave, ObjectType: "storage_config",
		Note: "请求体含 AK/SK：access_key/secret_key 走脱敏"},
	{Method: "POST", Pattern: "/api/v1/admin/storage-configs/{id}/test", Action: ActionAdminStorageConfigTest, ObjectType: "storage_config"},
	{Method: "DELETE", Pattern: "/api/v1/admin/storage-configs/{id}", Action: ActionAdminStorageConfigDelete, ObjectType: "storage_config"},
	{Method: "", Pattern: "/api/v1/admin/storage-configs/", Action: ActionAdminStorageConfigWrite, ObjectType: "storage_config", Fallback: true},

	// ---- OAuth 登录配置 ----
	{Method: "POST", Pattern: "/api/v1/admin/oauth-configs", Action: ActionAdminOAuthConfigSave, ObjectType: "oauth_config",
		Note: "client_secret 走脱敏"},
	{Method: "DELETE", Pattern: "/api/v1/admin/oauth-configs/{id}", Action: ActionAdminOAuthConfigDelete, ObjectType: "oauth_config"},
	{Method: "", Pattern: "/api/v1/admin/oauth-configs/", Action: ActionAdminOAuthConfigWrite, ObjectType: "oauth_config", Fallback: true},

	// ---- 邮件/SMTP 登录配置 ----
	{Method: "POST", Pattern: "/api/v1/admin/mail-config", Action: ActionAdminMailConfigSave, ObjectType: "mail_config",
		Note: "SMTP 密码走脱敏"},
	{Method: "POST", Pattern: "/api/v1/admin/mail-config/{id}/test", Action: ActionAdminMailConfigTest, ObjectType: "mail_config"},
	{Method: "DELETE", Pattern: "/api/v1/admin/mail-config/{id}", Action: ActionAdminMailConfigDelete, ObjectType: "mail_config"},
	{Method: "", Pattern: "/api/v1/admin/mail-config/", Action: ActionAdminMailConfigWrite, ObjectType: "mail_config", Fallback: true},

	// ---- 系统配置 ----
	{Method: "POST", Pattern: "/api/v1/admin/system-configs", Action: ActionAdminSystemConfigSet, ObjectType: "system_config"},
	{Method: "DELETE", Pattern: "/api/v1/admin/system-configs/{key}", Action: ActionAdminSystemConfigDelete, ObjectType: "system_config",
		Note: "{key} 不是 UUID，对象主键以 metadata.object_key 落库"},
	{Method: "", Pattern: "/api/v1/admin/system-configs/", Action: ActionAdminSystemConfigWrite, ObjectType: "system_config", Fallback: true},

	// ---- WAF ----
	{Method: "POST", Pattern: "/api/v1/admin/waf/allowlist", Action: ActionAdminWafAllowlistAdd, ObjectType: "waf_allowlist",
		Note: "放行名单能削弱防线，无论成功或被拒都要留痕"},
	{Method: "DELETE", Pattern: "/api/v1/admin/waf/allowlist/{id}", Action: ActionAdminWafAllowlistDelete, ObjectType: "waf_allowlist"},
	{Method: "", Pattern: "/api/v1/admin/waf/", Action: ActionAdminWafWrite, ObjectType: "waf", Fallback: true},

	// ---- URL 封禁 ----
	{Method: "POST", Pattern: "/api/v1/admin/url-bans", Action: ActionAdminUrlBan, ObjectType: "url_ban"},
	{Method: "POST", Pattern: "/api/v1/admin/url-bans/project-prefix", Action: ActionAdminUrlBanProjectScope, ObjectType: "url_ban"},
	{Method: "POST", Pattern: "/api/v1/admin/url-bans/user", Action: ActionAdminUrlBanUserScope, ObjectType: "url_ban"},
	{Method: "DELETE", Pattern: "/api/v1/admin/url-bans/{id}", Action: ActionAdminUrlLift, ObjectType: "url_ban"},
	{Method: "", Pattern: "/api/v1/admin/url-bans/", Action: ActionAdminUrlBanWrite, ObjectType: "url_ban", Fallback: true},

	// ---- 审核队列与审核配置 ----
	{Method: "GET", Pattern: "/api/v1/admin/moderation", Action: ActionAdminModerationList, ObjectType: "asset",
		Note: "队列列表读：不记（Sensitive=false）；逐条查看未过审原图的 GET /moderation/{id} 已登记为敏感读"},
	{Method: "GET", Pattern: "/api/v1/admin/moderation/stats", Action: ActionAdminModerationStats, ObjectType: "asset",
		Note: "审核概览读：数字汇总不含原图或个人信息明细，不记（Sensitive=false）"},
	{Method: "POST", Pattern: "/api/v1/admin/moderation/{id}", Action: ActionAdminModerationTransition, ObjectType: "asset"},
	{Method: "GET", Pattern: "/api/v1/admin/moderation/{id}", Action: ActionAdminModerationPreview, ObjectType: "asset", Sensitive: true,
		Note: "敏感读：查看未过审原图明文"},
	{Method: "GET", Pattern: "/api/v1/admin/moderation-configs", Action: ActionAdminModerationConfigList, ObjectType: "moderation_config",
		Note: "配置列表读：不记（Sensitive=false），逐条修改才是取证点"},
	{Method: "POST", Pattern: "/api/v1/admin/moderation-configs", Action: ActionAdminModerationConfigSave, ObjectType: "moderation_config"},
	{Method: "DELETE", Pattern: "/api/v1/admin/moderation-configs/{id}", Action: ActionAdminModerationConfigDelete, ObjectType: "moderation_config"},
	{Method: "POST", Pattern: "/api/v1/admin/moderation-configs/{id}/test", Action: ActionAdminModerationConfigTest, ObjectType: "moderation_config"},

	// ---- 内容指纹（phash）----
	{Method: "POST", Pattern: "/api/v1/admin/phash", Action: ActionAdminPhashCreate, ObjectType: "phash"},
	{Method: "DELETE", Pattern: "/api/v1/admin/phash/{id}", Action: ActionAdminPhashDelete, ObjectType: "phash"},
	{Method: "", Pattern: "/api/v1/admin/phash/", Action: ActionAdminPhashWrite, ObjectType: "phash", Fallback: true},

	// ---- Webhook 配置 ----
	{Method: "POST", Pattern: "/api/v1/admin/webhooks", Action: ActionAdminWebhookSave, ObjectType: "webhook"},
	{Method: "DELETE", Pattern: "/api/v1/admin/webhooks/{id}", Action: ActionAdminWebhookDelete, ObjectType: "webhook"},
	{Method: "", Pattern: "/api/v1/admin/webhooks/", Action: ActionAdminWebhookWrite, ObjectType: "webhook", Fallback: true},

	// ---- 仿真登录（impersonate）----
	{Method: "POST", Pattern: "/api/v1/admin/impersonate", Action: ActionImpersonateStart, ObjectType: "user",
		Note: "以用户身份读写数据的前置动作，追责起点"},
	{Method: "POST", Pattern: "/api/v1/admin/impersonate/end", Action: ActionImpersonateEnd, ObjectType: "user"},

	// ---- 站点信息公示（备案 / 联系渠道 / 协议 / 资质）----
	{Method: "PUT", Pattern: "/api/v1/admin/site-info/profile", Action: ActionAdminSiteInfoProfileUpdate, ObjectType: "site_info"},
	{Method: "POST", Pattern: "/api/v1/admin/site-info/detect", Action: ActionAdminSiteInfoDetect, ObjectType: "site_info"},
	{Method: "POST", Pattern: "/api/v1/admin/site-info/qr", Action: ActionAdminSiteInfoQRUpload, ObjectType: "site_info_file"},
	{Method: "DELETE", Pattern: "/api/v1/admin/site-info/files/{id}", Action: ActionAdminSiteInfoFileDelete, ObjectType: "site_info_file"},
	{Method: "GET", Pattern: "/api/v1/admin/site-info/files/{id}", Action: ActionAdminSiteInfoFileView, ObjectType: "site_info_file",
		Note: "未加水印原件：后台资质列表把它当缩略图内嵌渲染，逐条留痕会被页面加载淹没，故 Sensitive=false；" +
			"该路径受 site_info:read 权限 + 管理员 2FA 保护，且原件的上传/发布/删除动作均已留痕"},
	{Method: "POST", Pattern: "/api/v1/admin/site-info/channels", Action: ActionAdminSiteInfoChannelCreate, ObjectType: "site_info_channel"},
	{Method: "POST", Pattern: "/api/v1/admin/site-info/channels/reorder", Action: ActionAdminSiteInfoChannelReorder, ObjectType: "site_info_channel"},
	{Method: "PUT", Pattern: "/api/v1/admin/site-info/channels/{id}", Action: ActionAdminSiteInfoChannelUpdate, ObjectType: "site_info_channel"},
	{Method: "DELETE", Pattern: "/api/v1/admin/site-info/channels/{id}", Action: ActionAdminSiteInfoChannelDelete, ObjectType: "site_info_channel"},
	{Method: "", Pattern: "/api/v1/admin/site-info/", Action: ActionAdminSiteInfoWrite, ObjectType: "site_info", Fallback: true},

	// ---- 日志：保留策略与取证数据读取 ----
	{Method: "PUT", Pattern: "/api/v1/admin/logs/retention", Action: ActionAdminLogRetentionUpdate, ObjectType: "log_retention_policy",
		Note: "缩短保留期等于销毁取证数据"},
	{Method: "GET", Pattern: "/api/v1/admin/logs/violations", Action: ActionAdminLogQuery, ObjectType: "log_violation", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/logs/user-actions", Action: ActionAdminLogQuery, ObjectType: "log_user_action", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/logs/api-access", Action: ActionAdminLogQuery, ObjectType: "log_api_access", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/logs/admin-access", Action: ActionAdminLogQuery, ObjectType: "log_admin_access", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/logs/archive-jobs", Action: ActionAdminLogQuery, ObjectType: "log_archive_job", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/audit-logs", Action: ActionAdminLogQuery, ObjectType: "audit_log", Sensitive: true},
	{Method: "GET", Pattern: "/api/v1/admin/logs/retention", Action: ActionAdminLogQuery, ObjectType: "log_retention_policy",
		Note: "保留策略本身不含个人信息，读不记（Sensitive=false）"},
	{Method: "GET", Pattern: "/api/v1/admin/logs/export", Action: ActionAdminLogExport, ObjectType: "log_export",
		Note: "导出由 handler 自己留痕（格式/行数/时间范围/筛选摘要），中间件不重复落行（Sensitive=false）"},
	// Spec 17-2 异步导出：受理与下载同样由 handler 自己留痕（要带任务 ID、行数、是否明文），
	// 中间件再落一行只会让同一次导出在审计里出现两条口径不同的记录。
	{Method: "POST", Pattern: "/api/v1/admin/logs/export-tasks", Action: ActionAdminLogExportCreate, ObjectType: "log_export_task",
		Note: "创建异步导出任务；handler 按 admin.log.export.create 留痕，含任务 ID/格式/预计行数/是否明文"},
	{Method: "GET", Pattern: "/api/v1/admin/logs/export-tasks/{id}/download", Action: ActionAdminLogExportDownload, ObjectType: "log_export_task",
		Note: "下载异步导出产物；handler 按 admin.log.export.download 留痕，每次下载都单独记"},
	{Method: "GET", Pattern: "/api/v1/admin/logs/export-tasks", Action: ActionAdminLogQuery, ObjectType: "log_export_task",
		Note: "导出任务台账读：不记（Sensitive=false），列的是自己发起的任务，产物内容才是敏感面且有单独审计"},

	// ---- 管理端概览统计 ----
	{Method: "GET", Pattern: "/api/v1/admin/stats", Action: ActionAdminStatsRead, ObjectType: "stats",
		Note: "概览汇总读：不记（Sensitive=false），数字汇总不含个人信息明细"},

	// ---- 客户端真实 IP 诊断 ----
	{Method: "GET", Pattern: "/api/v1/admin/client-ip-diag", Action: ActionAdminClientIPDiag, ObjectType: "client_ip", Sensitive: true,
		Note: "敏感读：回显转发头原文，可能含 Authorization/Cookie 值，落库前后均走脱敏"},
}

// SplitPathSegments 拆路径段（去掉首尾斜杠，忽略空段）。
func SplitPathSegments(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// isWildcardSegment 判断 {name} 形式的通配段。
func isWildcardSegment(seg string) bool {
	return len(seg) > 2 && seg[0] == '{' && seg[len(seg)-1] == '}'
}

// PatternIsSubtree 判断模式是否为子树挂载（以 "/" 结尾，与 mux 注册语义一致）。
func PatternIsSubtree(pattern string) bool {
	return strings.HasSuffix(pattern, "/") && len(pattern) > 1
}

// matchAdminPattern 按注册原文语义匹配路径，返回通配段捕获值。
//   - {name} 匹配任意单个路径段并捕获
//   - 以 "/" 结尾的模式按子树挂载匹配（也覆盖去掉尾斜杠后的同一路径）
func matchAdminPattern(pattern, path string) (map[string]string, bool) {
	patSegs := SplitPathSegments(pattern)
	pathSegs := SplitPathSegments(path)
	if len(patSegs) == 0 {
		return nil, false
	}
	subtree := PatternIsSubtree(pattern)
	if !subtree && len(patSegs) != len(pathSegs) {
		return nil, false
	}
	if subtree && len(pathSegs) < len(patSegs) {
		return nil, false
	}
	var params map[string]string
	for i, seg := range patSegs {
		if isWildcardSegment(seg) {
			if params == nil {
				params = map[string]string{}
			}
			params[strings.Trim(seg, "{}")] = pathSegs[i]
			continue
		}
		if seg != pathSegs[i] {
			return nil, false
		}
	}
	return params, true
}

// patternSpecificity 越具体越优先：段数 > 字面段 > 非子树 > 方法精确 > 声明顺序。
func patternSpecificity(rule AdminRouteRule, method string) int {
	segs := SplitPathSegments(rule.Pattern)
	literals := 0
	for _, s := range segs {
		if !isWildcardSegment(s) {
			literals++
		}
	}
	score := len(segs)*1000 + literals*10
	if !PatternIsSubtree(rule.Pattern) {
		score += 5
	}
	if rule.Method != "" && strings.EqualFold(rule.Method, method) {
		score += 3
	}
	if !rule.Fallback {
		score += 1
	}
	return score
}

// MatchAdminRoute 按请求方法与路径查映射表。
// 返回命中的规则与通配段捕获值；ok=false 表示映射表未覆盖（中间件会走兜底动作并标记 unmapped）。
func MatchAdminRoute(method, path string) (*AdminRouteRule, map[string]string, bool) {
	var best *AdminRouteRule
	var bestScore int
	var bestParams map[string]string
	for i := range AdminRouteRules {
		rule := &AdminRouteRules[i]
		if rule.Method != "" && !strings.EqualFold(rule.Method, method) {
			continue
		}
		params, ok := matchAdminPattern(rule.Pattern, path)
		if !ok {
			continue
		}
		score := patternSpecificity(*rule, method)
		if best == nil || score > bestScore {
			best, bestScore, bestParams = rule, score, params
		}
	}
	if best == nil {
		return nil, nil, false
	}
	return best, bestParams, true
}

// PatternStaticPrefix 返回模式里第一段不含通配的原文前缀（保留尾斜杠语义），
// 用于守卫测试判断「映射条目是否指向真实存在的路由」。
func PatternStaticPrefix(pattern string) string {
	segs := SplitPathSegments(pattern)
	var kept []string
	for _, s := range segs {
		if isWildcardSegment(s) {
			break
		}
		kept = append(kept, s)
	}
	if len(kept) == 0 {
		return "/"
	}
	prefix := "/" + strings.Join(kept, "/")
	if PatternIsSubtree(pattern) || (len(kept) < len(segs)) {
		prefix += "/"
	}
	return prefix
}

// PathContains 判断子路径 child 是否落在父模式 parent 之下（尾斜杠视为等价，
// 因为 mux 的 "/x/" 挂载同时覆盖 "/x" 与 "/x/..."）。
func PathContains(parent, child string) bool {
	p := strings.TrimSuffix(PatternStaticPrefix(parent), "/")
	c := strings.TrimSuffix(child, "/")
	if p == "" {
		return false
	}
	return c == p || strings.HasPrefix(c, p+"/")
}
