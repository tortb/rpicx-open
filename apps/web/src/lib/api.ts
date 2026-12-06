/**
 * 后端 API 类型定义与请求函数。
 *
 * 所有数据请求以此文件为准，对应 docs/openapi.yaml 及后端实际返回结构。
 */

import { API_BASE, apiFetch, apiRequest } from "./auth";
import type { StorageSource } from "@/lib/storage-source";

// ---- 通用响应 ----
export type Asset = {
  id: string;
  user_id: string;
  storage_config_id: string;
  /** 文件实际所在的存储节点（列表接口附带，用于「存在哪」标识与筛选） */
  storage?: StorageSource;
  object_key: string;
  original_name: string;
  media_type: "image" | "video" | "live_photo";
  mime_type: string;
  size_bytes: number;
  md5: string;
  sha256: string;
  status: "pending" | "active" | "blocked";
  moderation_status: "approved" | "pending-review" | "blocked";
  shot_at: string | null;
  created_at: string;
};

export type TimelineGroup = {
  date: string; // "2006-01-02"
  assets: Asset[];
};

export type Paginated<T> = {
  items: T[];
  next_cursor: string;
};

export type GeoFeature = {
  type: "Feature";
  geometry: { type: "Point"; coordinates: [number, number] };
  properties: { asset_id: string };
};

export type GeoJSON = {
  type: "FeatureCollection";
  features: GeoFeature[];
};

// ---- 时间线 ----
export function fetchTimeline(cursor?: string, storageId?: string) {
  const params = new URLSearchParams();
  if (cursor) params.set("cursor", cursor);
  if (storageId) params.set("storage_id", storageId);
  const query = params.toString();
  return apiFetch<Paginated<TimelineGroup>>(`/timeline${query ? `?${query}` : ""}`);
}

/** 文件搜索：按文件名模糊匹配 + 媒体类型/存储来源过滤（列表视图与搜索框使用）。 */
export function searchAssets(q: string, mediaType?: string, limit = 50, storageId?: string) {
  const params = new URLSearchParams();
  if (q) params.set("q", q);
  if (mediaType) params.set("media_type", mediaType);
  if (storageId) params.set("storage_id", storageId);
  params.set("limit", String(limit));
  return apiFetch<{ items: Asset[] }>(`/assets/search?${params.toString()}`);
}

// ---- 地图足迹 ----
export function fetchGeoAssets() {
  return apiFetch<GeoJSON>("/geo/assets");
}

// ---- 相册 ----
export type Album = {
  id: string;
  user_id: string;
  name: string;
  description: string;
  cover_asset: string | null;
  is_public: boolean;
  created_at: string;
};

export function fetchAlbums(cursor?: string) {
  const params = cursor ? `?cursor=${encodeURIComponent(cursor)}` : "";
  return apiFetch<Paginated<Album>>(`/albums${params}`);
}

export function fetchAlbumAssets(albumId: string) {
  return apiFetch<Asset[]>(`/albums/${seg(albumId)}/assets`);
}

/** 将一批照片加入相册（后端 POST /albums/{id}/assets, action=add） */
export function addAssetsToAlbum(albumId: string, assetIds: string[]) {
  return apiFetch<{ ok: boolean }>(`/albums/${seg(albumId)}/assets`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ asset_ids: assetIds, action: "add" }),
  });
}

/**
 * 路径段编码（安全审查 S-48②）：id/键值进入 URL 路径前必须转义。
 * 原实现直接拼接用户可控参数（如 image-editor 的 ?assetId=），
 * `..%2F` 之类会让浏览器把请求改道到同源其他接口（在受害者会话里发起）。
 */
export function seg(value: string): string {
  return encodeURIComponent(value);
}

// ---- 资产详情 ----
export type AssetDetail = {
  asset: Asset;
  metadata: Record<string, unknown>;
  url: string;
  hls_url?: string;
  live_photo_motion_url?: string;
  prev_asset_id?: string;
  next_asset_id?: string;
};
export function fetchAssetDetail(id: string) {
  return apiFetch<AssetDetail>(`/assets/${seg(id)}`);
}

// ---- 资产删除（软删除进回收站） ----
export function deleteAsset(id: string) {
  return apiFetch<{ deleted: boolean }>(`/assets/${seg(id)}`, { method: "DELETE" });
}

// ---- 回收站 ----
export type TrashItem = {
  asset: Asset;
  deleted_at: string;
  days_left: number;
};
export function fetchTrash() {
  return apiFetch<{ items: TrashItem[] }>("/trash", { cache: "no-store" });
}
export function restoreAsset(id: string) {
  return apiFetch<{ restored: boolean }>(`/assets/${seg(id)}/restore`, { method: "POST" });
}
export async function exportAssets(assetIds: string[], baseUrl: string) {
  const { authorizedFetch } = await import("./auth");
  const response = await authorizedFetch("/assets/export", {
    method: "POST",
    body: JSON.stringify({ asset_ids: assetIds, base_url: baseUrl }),
  });
  if (!response.ok) throw new Error("导出失败");
  const blob = await response.blob();
  const disposition = response.headers.get("Content-Disposition");
  const match = disposition?.match(/filename="?([^"]+)"?/);
  const filename = match?.[1] ?? "assets-export.xlsx";
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}
export function emptyTrash() {
  return apiFetch<{ deleted: number }>("/trash", { method: "DELETE" });
}

export function permanentDeleteAsset(id: string) {
  return apiFetch<{ deleted: boolean }>(`/assets/${seg(id)}/permanent`, { method: "DELETE" });
}

// ---- 当前用户资料 ----
export type MeProfile = {
  id: string;
  email: string;
  nickname: string;
  avatar_url: string;
  role: string;
  /** 平台存储用量与容量配额：不含自有桶（那些字节由用户与云厂商结算） */
  storage_used_bytes: number;
  storage_quota_bytes: number;
  created_at: string;
  /** 个人文件库的默认上传存储；空表示跟随平台默认存储 */
  default_upload_storage_id?: string;
  owned_storage_count?: number;
  owned_storage_bytes?: number;
  /** 账号语言偏好（BCP-47，如 zh-CN/zh-TW/en/fr）；空表示未设置，按 cookie/浏览器判定 */
  preferred_language?: string | null;
};
export function fetchMe() {
  return apiFetch<MeProfile>("/me", { cache: "no-store" });
}
export function updateMe(input: { nickname?: string; avatar_url?: string; default_upload_storage_id?: string; preferred_language?: string }) {
  return apiFetch<MeProfile>("/me", { method: "PUT", body: JSON.stringify(input) });
}

// ---- 系统配置（公开） ----
export type SystemConfigItem = { key: string; value: string };
export function fetchSystemConfigs() {
  return apiFetch<SystemConfigItem[]>("/system-configs");
}

// ---- 分享（/s/:token 公开访问）----
export type PublicAsset = {
  id: string;
  media_type: Asset["media_type"];
  mime_type: string;
  original_name: string;
  size_bytes: number;
  status: string;
  shot_at: string | null;
  media_url?: string; // 相册/单资产分享 items 内每项附带签名媒体 URL
};

export type ShareInfo = {
  token: string;
  kind: "asset" | "album";
  requires_password: boolean;
  created_at: string;
  expires_at?: string;
  items?: PublicAsset[];
  asset?: PublicAsset;
  media_url?: string;
  share_url?: string;
};

type ShareEnvelope<T> = { code: number; message: string; data: T };

// 公开分享接口不能用 apiFetch（避免 401 触发登录跳转），这里直接解析 Envelope。
async function shareFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  const response = await fetch(`${API_BASE}${path}`, { ...init, headers });
  const payload = (await response.json().catch(() => null)) as
    | T
    | ShareEnvelope<T>
    | { error?: string }
    | null;
  if (!response.ok) {
    const error = payload as ShareEnvelope<unknown> & { error?: string } | null;
    throw new Error(error?.message ?? error?.error ?? "请求失败");
  }
  if (payload && typeof payload === "object" && "code" in payload && "data" in payload) {
    return (payload as ShareEnvelope<T>).data;
  }
  return payload as T;
}

export function fetchShare(token: string) {
  return shareFetch<ShareInfo>(`/shares/${encodeURIComponent(token)}`, { cache: "no-store" });
}
export function verifyShare(token: string, password: string) {
  return shareFetch<ShareInfo>(`/shares/${encodeURIComponent(token)}/verify`, {
    method: "POST",
    body: JSON.stringify({ password }),
  });
}

// ---- 分享管理（登录用户）----
export type ShareLink = {
  share: {
    id: string;
    token: string;
    asset_id: string | null;
    album_id: string | null;
    expires_at: string | null;
    created_at: string;
  };
  kind: "asset" | "album";
  asset: Asset | null;
  album_name?: string;
  item_count?: number;
  thumbnails?: PublicAsset[];
  requires_password: boolean;
  url: string;
  share_url?: string;
};

export function createShare(input: { asset_id?: string; album_id?: string; password?: string; expires_in?: string }) {
  return apiFetch<ShareInfo & { asset?: Asset }>("/shares", { method: "POST", body: JSON.stringify(input) });
}
export function fetchShares() {
  return apiFetch<{ items: ShareLink[] }>("/shares", { cache: "no-store" });
}
export function revokeShare(id: string) {
  return apiFetch<{ revoked: boolean }>(`/shares/${seg(id)}`, { method: "DELETE" });
}

// ---- 安全设置（改密 / 2FA / 会话管理）----
// 该组接口返回裸 JSON（writeJSON 而非 Envelope），复用统一请求实现的 envelope=false 模式，
// 不再自建第二套 401 刷新逻辑（Spec 12：并发刷新必须只有一处单飞）。
function rawFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  return apiRequest<T>(path, init, false, { envelope: false });
}

export type TwoFactorSetup = {
  secret: string;
  otpauth_uri: string;
  recovery_codes: string[];
};

export function fetch2FAStatus() {
  return rawFetch<{ enabled: boolean }>("/auth/2fa/status", { cache: "no-store" });
}
export function setup2FA() {
  return rawFetch<TwoFactorSetup>("/auth/2fa/setup", { method: "POST" });
}
export function enable2FA(code: string) {
  return rawFetch<void>("/auth/2fa/enable", { method: "POST", body: JSON.stringify({ code }) });
}
export function disable2FA(code: string) {
  return rawFetch<void>("/auth/2fa/disable", { method: "POST", body: JSON.stringify({ code }) });
}
export function regenerateRecoveryCodes(code: string) {
  return rawFetch<{ recovery_codes: string[] }>("/auth/2fa/recovery-codes", { method: "POST", body: JSON.stringify({ code }) });
}
export function changePassword(currentPassword: string, newPassword: string) {
  return rawFetch<void>("/auth/password/change", {
    method: "POST",
    body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
  });
}

export type UserSession = {
  id: string;
  user_id: string;
  device_name: string;
  user_agent: string;
  ip_address: string;
  last_seen_at: string;
  expires_at: string;
  created_at: string;
};
export function fetchSessions() {
  return rawFetch<UserSession[]>("/sessions", { cache: "no-store" });
}
export function revokeSession(id: string) {
  return rawFetch<void>(`/sessions/${seg(id)}`, { method: "DELETE" });
}

/** 退出所有设备（含本机）：服务端吊销全部会话链并递增 token_version（Spec 12）。 */
export function revokeAllSessions() {
  return rawFetch<void>("/sessions/revoke-all", { method: "POST" });
}

// ---- OAuth 绑定身份管理 ----
export type LinkedIdentity = {
  provider: string;
  provider_id: string;
  email: string;
};

export function fetchLinkedIdentities() {
  return rawFetch<{ identities: LinkedIdentity[] }>("/auth/oauth/identities", { cache: "no-store" });
}

export function unlinkIdentity(provider: string, provider_id: string) {
  return rawFetch<{ status: string }>("/auth/oauth/identities/unlink", {
    method: "POST",
    body: JSON.stringify({ provider, provider_id }),
  });
}

/** 发起「绑定第三方登录」：返回 provider 授权 URL，前端跳转完成授权 */
export function linkOAuth(provider: string) {
  return rawFetch<{ url: string }>(`/auth/oauth/${encodeURIComponent(provider)}/link`, { cache: "no-store" });
}

// ---- Spec 07 账号安全记录（只返回当前登录用户自己的记录，无 user_id 参数）----
export type MyActionLog = {
  id: string; user_id: string; action: string; ip_address: string | null;
  user_agent: string; detail: Record<string, unknown>; created_at: string;
};
export type MyViolationLog = {
  id: string; asset_id: string | null; user_id: string | null;
  violation_type: string; detail: Record<string, unknown>; created_at: string;
};
export type MyApiCallLog = {
  id: string; api_key_id: string | null; project_id: string | null; endpoint: string;
  method: string; status_code: number; latency_ms: number; ip_address: string | null; created_at: string;
};
export function fetchMySecurityLogs(params?: { start?: string; end?: string; action?: string; limit?: number; offset?: number }) {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params ?? {})) if (v) sp.set(k, String(v));
  const qs = sp.toString();
  return apiFetch<{ items: MyActionLog[] | null; total: number }>(`/me/security-logs${qs ? `?${qs}` : ""}`);
}
export function fetchMyViolations(limit = 50, offset = 0) {
  return apiFetch<{ items: MyViolationLog[] | null; total: number }>(`/me/violations?limit=${limit}&offset=${offset}`);
}
export function fetchMyApiUsage(limit = 50, offset = 0) {
  return apiFetch<{ items: MyApiCallLog[] | null; total: number }>(`/me/api-usage?limit=${limit}&offset=${offset}`);
}
