/**
 * 管理后台 API — 所有管理端数据请求的真实接口。
 * 对应后端 internal/handler/admin_*.go
 */
import { apiFetch } from "./auth";
import { seg } from "./api";

// ---- 用户管理 ----
export type AdminUser = {
  id: string; email: string; nickname: string; role: string;
  storage_used_bytes: number; storage_quota_bytes: number;
  banned_at: string | null; ban_reason: string;
  created_at: string; updated_at: string;
  register_ip: string; last_login_ip: string;
  deactivate_status: string; custom_storage_quota: number | null;
};
export function fetchUsers(cursor?: string, limit = 20) {
  const q = new URLSearchParams();
  if (cursor) q.set("cursor", cursor);
  if (limit) q.set("limit", String(limit));
  return apiFetch<{ items: AdminUser[]; next_cursor: string }>(`/admin/users?${q}`);
}
export function adminUserAction(id: string, action: string, body?: { reason?: string; role?: string; plan_id?: string; email?: string; quota_bytes?: number }) {
  return apiFetch<void>(`/admin/users/${seg(id)}/${seg(action)}`, { method: "POST", body: JSON.stringify(body ?? {}) });
}

// ---- 存储配置 ----
export type StorageConfig = {
  id: string; name: string; driver: string; endpoint: string; bucket: string;
  region: string; base_path: string; cdn_domain: string; is_default: boolean; enabled: boolean;
  credentials: Record<string, string>;
};
export function fetchStorageConfigs() { return apiFetch<{ items: StorageConfig[] }>("/admin/storage-configs"); }
export function saveStorageConfig(config: Partial<StorageConfig> & { credentials?: Record<string, string> }) {
  return apiFetch<StorageConfig>("/admin/storage-configs", { method: "POST", body: JSON.stringify(config) });
}
export function testStorageConfig(id: string) { return apiFetch<{ status: string }>(`/admin/storage-configs/${seg(id)}/test`, { method: "POST" }); }
export function deleteStorageConfig(id: string) { return apiFetch<void>(`/admin/storage-configs/${seg(id)}`, { method: "DELETE" }); }

// ---- OAuth 配置 ----
export type OAuthConfigItem = { id: string; provider: string; client_id: string; redirect_url: string; enabled: boolean; created_at: string; secret_configured?: boolean; secret_tail?: string };
export function fetchOAuthConfigs() { return apiFetch<{ items: OAuthConfigItem[] }>("/admin/oauth-configs"); }
export function saveOAuthConfig(input: { id?: string; provider: string; client_id: string; client_secret?: string; redirect_url?: string; enabled?: boolean }) {
  return apiFetch<OAuthConfigItem>("/admin/oauth-configs", { method: "POST", body: JSON.stringify(input) });
}
export function deleteOAuthConfig(id: string) { return apiFetch<void>(`/admin/oauth-configs/${seg(id)}`, { method: "DELETE" }); }

// ---- 合规功能配置 ----
export type FeatureConfigItem = { feature_key: string; enabled: boolean; config: Record<string, unknown>; updated_at: string };
export function fetchFeatureConfigs() { return apiFetch<{ items: FeatureConfigItem[] }>("/admin/feature-configs"); }
export function saveFeatureConfig(input: { feature_key: string; enabled: boolean; config: Record<string, unknown>; secrets?: Record<string, string> }) {
  return apiFetch<{ feature_key: string; enabled: boolean }>("/admin/feature-configs", { method: "POST", body: JSON.stringify(input) });
}
export function deleteFeatureConfig(key: string) { return apiFetch<void>(`/admin/feature-configs/${encodeURIComponent(key)}`, { method: "DELETE" }); }

// ---- 系统配置 ----
export type SystemConfigItem = { key: string; value: string };
export function fetchSystemConfigs() { return apiFetch<{ items: SystemConfigItem[] }>("/admin/system-configs"); }
export function setSystemConfig(key: string, value: string) {
  return apiFetch<{ key: string; value: string }>("/admin/system-configs", { method: "POST", body: JSON.stringify({ key, value }) });
}
export function deleteSystemConfig(key: string) { return apiFetch<void>(`/admin/system-configs/${encodeURIComponent(key)}`, { method: "DELETE" }); }

// ---- Webhook 配置 ----
export type WebhookConfigItem = { id: string; name: string; url: string; events: string[]; enabled: boolean; created_at: string };
export function fetchWebhookConfigs() { return apiFetch<{ items: WebhookConfigItem[] }>("/admin/webhooks"); }
export function saveWebhookConfig(input: { name: string; url: string; secret?: string; events?: string[]; enabled?: boolean }) {
  return apiFetch<WebhookConfigItem>("/admin/webhooks", { method: "POST", body: JSON.stringify(input) });
}
export function deleteWebhookConfig(id: string) { return apiFetch<void>(`/admin/webhooks/${seg(id)}`, { method: "DELETE" }); }

// ---- 邮件配置 ----
export type MailConfigItem = { id: string; provider: string; host: string; port: number; username: string; from_address: string; from_name: string; use_tls: boolean; enabled: boolean; is_default: boolean; created_at: string };
export function fetchMailConfigs() { return apiFetch<{ items: MailConfigItem[] }>("/admin/mail-config"); }
export function saveMailConfig(input: { provider: string; host: string; port?: number; username?: string; from_address: string; from_name?: string; use_tls?: boolean; enabled?: boolean; password?: string }) {
  return apiFetch<MailConfigItem>("/admin/mail-config", { method: "POST", body: JSON.stringify(input) });
}
export function testMailConfig(id: string, email: string) { return apiFetch<{ status: string }>(`/admin/mail-config/${seg(id)}/test`, { method: "POST", body: JSON.stringify({ email }) }); }
export function deleteMailConfig(id: string) { return apiFetch<void>(`/admin/mail-config/${seg(id)}`, { method: "DELETE" }); }

// ---- 控制台统计 ----
export type AdminStats = {
  generated_at: string;
  users: { total: number; new_today: number };
  moderation: { pending: number };
  storage: { used_bytes: number; quota_bytes: number };
  security: { admin_total: number; mfa_enabled_admins: number; mfa_enrollment_required: number; anomalies_24h: number };
  system: { api: string; database: string; redis: string; version: string };
  recent_users: { id: string; email: string; nickname: string; role: string; created_at: string }[];
  recent_anomalies: { id: string; action: string; actor_id: string | null; created_at: string }[];
};
export function fetchAdminStats() {
  return apiFetch<AdminStats>("/admin/stats");
}

// ---- MFA / 两步验证 ----
export type MFAStatus = { enabled: boolean };
export type MFASetup = { secret: string; otpauth_uri: string; recovery_codes: string[] };
export function fetchMFAStatus() {
  return apiFetch<MFAStatus>("/auth/2fa/status");
}
export function setupMFA() {
  return apiFetch<MFASetup>("/auth/2fa/setup", { method: "POST" });
}
export function enableMFA(code: string) {
  return apiFetch<void>("/auth/2fa/enable", { method: "POST", body: JSON.stringify({ code }) });
}
export function disableMFA(code: string) {
  return apiFetch<void>("/auth/2fa/disable", { method: "POST", body: JSON.stringify({ code }) });
}
export function regenerateRecoveryCodes(code: string) {
  return apiFetch<{ recovery_codes: string[] }>("/auth/2fa/recovery-codes", { method: "POST", body: JSON.stringify({ code }) });
}

// ---- 审计日志 ----
export type AuditLogItem = {
  id: string;
  actor_id: string | null;
  actor_email?: string;
  action: string;
  resource: string;
  resource_id: string | null;
  ip_address: string;
  created_at: string;
};
export function fetchAuditLogs(params?: { limit?: number; offset?: number; action?: string; q?: string }) {
  const sp = new URLSearchParams();
  if (params?.limit) sp.set("limit", String(params.limit));
  if (params?.offset) sp.set("offset", String(params.offset));
  if (params?.action) sp.set("action", params.action);
  if (params?.q) sp.set("q", params.q);
  const qs = sp.toString();
  return apiFetch<{ items: AuditLogItem[]; total: number }>(`/admin/audit-logs${qs ? `?${qs}` : ""}`);
}

// ---- 内容审核配置 ----
export type ModerationConfigItem = {
  id: string;
  provider: string;
  region: string;
  endpoint_type: string;
  endpoint: string;
  image_service: string;
  video_service: string;
  review_image: boolean;
  review_video: boolean;
  max_frames: number;
  frame_interval: number;
  offline_mode: boolean;
  poll_interval: number;
  poll_timeout: number;
  callback_url: string;
  enabled: boolean;
  created_at: string;
};
export function fetchModerationConfigs() { return apiFetch<{ items: ModerationConfigItem[] }>("/admin/moderation-configs"); }
export function saveModerationConfig(input: {
  id?: string;
  provider: string;
  region?: string;
  endpoint_type?: string;
  endpoint?: string;
  image_service?: string;
  video_service?: string;
  review_image?: boolean;
  review_video?: boolean;
  max_frames?: number;
  frame_interval?: number;
  offline_mode?: boolean;
  poll_interval?: number;
  poll_timeout?: number;
  callback_url?: string;
  seed?: string;
  aliyun_uid?: string;
  enabled?: boolean;
  credentials?: Record<string, string>;
}) {
  return apiFetch<ModerationConfigItem>("/admin/moderation-configs", { method: "POST", body: JSON.stringify(input) });
}
export function testModerationConfig(id: string) {
  return apiFetch<{ status: string }>(`/admin/moderation-configs/${seg(id)}/test`, { method: "POST" });
}
export function deleteModerationConfig(id: string) { return apiFetch<void>(`/admin/moderation-configs/${seg(id)}`, { method: "DELETE" }); }

// ---- Spec 07 统一审计日志（四类日志 + 保留策略 + 归档台账）----
export type ViolationLogItem = {
  id: string; asset_id: string | null; user_id: string | null;
  violation_type: string; detail: Record<string, unknown>; created_at: string;
};
export type UserActionLogItem = {
  id: string; user_id: string; action: string; ip_address: string | null;
  user_agent: string; detail: Record<string, unknown>; created_at: string;
};
export type ApiAccessLogItem = {
  id: string; api_key_id: string | null; project_id: string | null; user_id: string | null;
  endpoint: string; method: string; status_code: number; latency_ms: number;
  ip_address: string | null;
  // Spec 04：定位恶意调用所需的来源上下文；query_string 入库前已按统一口径打码
  user_agent?: string; referer?: string; query_string?: string;
  created_at: string;
};
export type AdminAccessLogItem = {
  id: string; admin_id: string; action: string; target_type: string; target_id: string | null;
  ip_address: string | null; detail: Record<string, unknown>; created_at: string;
};
export type LogRetentionPolicy = {
  log_table: string; online_days: number; backup_days: number;
  archive_enabled: boolean; note: string; updated_at: string;
};
export type LogArchiveJob = {
  id: string; log_table: string; period_start: string; period_end: string; row_count: number;
  object_key: string; size_bytes: number; sha256: string; status: string; error: string; created_at: string;
};
export type LogListParams = {
  start?: string; end?: string; limit?: number; offset?: number; order?: "asc" | "desc";
} & Record<string, string | number | undefined>;

function logQS(params?: LogListParams) {
  const sp = new URLSearchParams();
  for (const [key, value] of Object.entries(params ?? {})) {
    if (value !== undefined && value !== null && String(value) !== "") sp.set(key, String(value));
  }
  const qs = sp.toString();
  return qs ? `?${qs}` : "";
}

export function fetchViolationLogs(params?: LogListParams) {
  return apiFetch<{ items: ViolationLogItem[]; total: number }>(`/admin/logs/violations${logQS(params)}`);
}
export function fetchUserActionLogs(params?: LogListParams) {
  return apiFetch<{ items: UserActionLogItem[]; total: number }>(`/admin/logs/user-actions${logQS(params)}`);
}
export function fetchApiAccessLogs(params?: LogListParams) {
  return apiFetch<{ items: ApiAccessLogItem[]; total: number }>(`/admin/logs/api-access${logQS(params)}`);
}
export function fetchAdminAccessLogs(params?: LogListParams) {
  return apiFetch<{ items: AdminAccessLogItem[]; total: number }>(`/admin/logs/admin-access${logQS(params)}`);
}
export function fetchLogRetention() {
  return apiFetch<{ items: LogRetentionPolicy[]; total: number }>("/admin/logs/retention");
}
export function updateLogRetention(policy: Pick<LogRetentionPolicy, "log_table" | "online_days" | "backup_days" | "archive_enabled" | "note">) {
  return apiFetch<LogRetentionPolicy>("/admin/logs/retention", { method: "PUT", body: JSON.stringify(policy) });
}
export function fetchLogArchiveJobs(params?: LogListParams) {
  return apiFetch<{ items: LogArchiveJob[]; total: number }>(`/admin/logs/archive-jobs${logQS(params)}`);
}

// ---- Spec 17-2 日志导出（TXT / XLSX，与列表接口同一套筛选参数）----
export type LogExportTable = "violations" | "user-actions" | "api-access" | "admin-access" | "audit-logs";
export type LogExportFormat = "txt" | "xlsx";

/**
 * 带鉴权导出日志文件并触发浏览器下载（token 在请求头里，不能走 window.open）。
 * 筛选参数与对应列表接口完全一致；后端超 5000 行或跨度超 31 天会返回 400，
 * 错误原文（提示缩小范围）必须原样抛给调用方展示，不能被通用文案抹掉。
 */
export async function exportLogs(table: LogExportTable, format: LogExportFormat, params?: LogListParams) {
  const { authorizedFetch } = await import("./auth");
  // table/format 放最后，防止同名筛选参数覆盖导出目标
  const response = await authorizedFetch(`/admin/logs/export${logQS({ ...params, table, format })}`);
  if (!response.ok) throw new Error(await exportErrorMessage(response));
  await saveBlobDownload(response, `${table}-${format}-${stamp()}.${format}`);
}

// ---- Spec 17-2 异步导出任务（超过同步上限时排队生成文件，完成后邮件通知）----
export type LogExportTaskStatus = "pending" | "running" | "done" | "failed" | "expired";

export type LogExportTask = {
  id: string;
  log_table: LogExportTable;
  format: LogExportFormat;
  status: LogExportTaskStatus;
  plain: boolean;
  row_count: number;
  file_name: string;
  error?: string;
  filters: string[];
  created_at: string;
  expires_at: string;
  finished_at?: string;
  downloadable: boolean;
};

/**
 * 受理一次异步导出：返回 202 与任务。与同步导出用同一套筛选参数，
 * 差别只在「超限不报错而是排队」。plain=true 仅超管可用，前端目前不提供该入口，
 * 由后端 403 兜底（管理端会话里没有角色信息，宁可少给入口也不做假权限 UI）。
 */
export function createLogExportTask(table: LogExportTable, format: LogExportFormat, params?: LogListParams) {
  return apiFetch<LogExportTask>(`/admin/logs/export-tasks${logQS({ ...params, table, format })}`, { method: "POST" });
}

export function fetchLogExportTasks() {
  return apiFetch<{ items: LogExportTask[]; total: number }>("/admin/logs/export-tasks?limit=20");
}

/** 下载异步导出产物。链接过期/任务未完成都会返回错误原文，必须原样展示。 */
export async function downloadLogExportTask(task: LogExportTask) {
  const { authorizedFetch } = await import("./auth");
  const response = await authorizedFetch(`/admin/logs/export-tasks/${seg(task.id)}/download`);
  if (!response.ok) throw new Error(await exportErrorMessage(response));
  await saveBlobDownload(response, task.file_name || `${task.log_table}-${task.format}-${stamp()}.${task.format}`);
}

/**
 * 带鉴权取回 Blob 并触发浏览器下载（token 在请求头里，不能走 window.open）。
 * 文件名优先取服务端 Content-Disposition；跨源部署依赖后端声明
 * Access-Control-Expose-Headers，拿不到时才用兜底名。
 */
async function saveBlobDownload(response: Response, fallbackName: string) {
  const blob = await response.blob();
  const disposition = response.headers.get("Content-Disposition");
  const match = disposition?.match(/filename="?([^"]+)"?/);
  const filename = match?.[1] ?? fallbackName;
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}

function stamp() {
  return new Date().toISOString().slice(0, 16).replace(/[-:T]/g, "");
}

/** 错误体可能是 JSON（{"error": ...}）也可能是网关/反向代理返回的纯文本，两者都尝试取原文。 */
async function exportErrorMessage(response: Response): Promise<string> {
  const body = await response.text().catch(() => "");
  const text = body.trim();
  try {
    const parsed = JSON.parse(text) as { error?: string; message?: string };
    const message = parsed.error ?? parsed.message;
    if (message) return message;
  } catch {
    // 非 JSON：原文使用
  }
  return text || `export failed: ${response.status}`;
}

// ---- WAF 拦截日志与 IP 白名单（Spec 01）----
export type WafEventItem = {
  id: string;
  created_at: string;
  source_ip: string | null;
  method: string;
  path: string;
  query: string;
  rule_id: string;
  rule_group: string;
  message: string;
  action: string;
  status_code: number;
  user_agent: string;
  matched_arg: string;
};
export type WafAllowlistItem = {
  id: string;
  ip_cidr: string;
  reason: string;
  created_by: string;
  created_at: string;
  expires_at: string | null;
  // 只豁免某一条规则时填规则 ID；后端返回空串表示该来源全部规则都被放行
  rule_id?: string;
};

export function fetchWafEvents(params?: LogListParams) {
  return apiFetch<{ items: WafEventItem[]; total: number }>(`/admin/waf/events${logQS(params)}`);
}
export function fetchWafAllowlist() {
  return apiFetch<{ items: WafAllowlistItem[] | null; total: number }>("/admin/waf/allowlist");
}
export function createWafAllowlist(input: { ip_cidr: string; reason: string; rule_id?: string; expires_at?: string }) {
  return apiFetch<WafAllowlistItem>("/admin/waf/allowlist", { method: "POST", body: JSON.stringify(input) });
}
export function deleteWafAllowlist(id: string) {
  return apiFetch<void>(`/admin/waf/allowlist/${seg(id)}`, { method: "DELETE" });
}

// ---- URL 封禁（Spec 02）----
export type UrlBanPatternType = "exact_path" | "object_key" | "project_prefix";

/** 封禁来源（Spec 17-1）：审核自动封禁与人工封禁共用一张表，靠 source 区分事实来源。 */
export type UrlBanSource = "auto_moderation" | "manual_url" | "manual_content" | "user_report";

export type UrlBanItem = {
  id: string;
  pattern_type: UrlBanPatternType;
  /** 封禁来源：auto_moderation / manual_url / manual_content / user_report（Spec 17-1） */
  source: UrlBanSource;
  pattern: string;
  reason: string;
  /** 操作管理员 ID，自动审核触发时为 "system" */
  banned_by: string;
  banned_at: string;
  expires_at: string | null;
  lifted_at: string | null;
  lifted_by: string;
};

export function fetchUrlBans(params?: LogListParams) {
  return apiFetch<{ items: UrlBanItem[] | null; total: number }>(`/admin/url-bans${logQS(params)}`);
}
export function createUrlBan(input: { pattern_type: UrlBanPatternType; pattern: string; reason: string; expires_at?: string }) {
  return apiFetch<UrlBanItem>("/admin/url-bans", { method: "POST", body: JSON.stringify(input) });
}
/** 一键封禁某项目整个前缀（pattern_type = project_prefix） */
export function banUrlProjectPrefix(input: { project_id: string; reason: string }) {
  return apiFetch<UrlBanItem>("/admin/url-bans/project-prefix", { method: "POST", body: JSON.stringify(input) });
}
/** 一键封禁某用户名下全部项目（批量处理"该用户所有内容"） */
export function banUrlUser(input: { user_id: string; reason: string }) {
  return apiFetch<{ items: UrlBanItem[] | null; total: number }>("/admin/url-bans/user", { method: "POST", body: JSON.stringify(input) });
}
export function liftUrlBan(id: string) {
  return apiFetch<void>(`/admin/url-bans/${seg(id)}`, { method: "DELETE" });
}
