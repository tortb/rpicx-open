/**
 * Spec 13 管理端 API 客户端（对应后端 /api/v1/admin/site-info/*）。
 * 复用 apiFetch（自动带令牌、CSRF、单飞刷新）；上传走 multipart。
 */
import { apiFetch } from "./auth";
import type { ShowOn } from "./site-info";

/** 后台视角的渠道：比公开载荷多 enabled / sort_order / qr_file_id。 */
export interface AdminChannel {
  id: string;
  platform: string;
  value: string;
  canonical_url: string;
  qr_file_id: string | null;
  enabled: boolean;
  sort_order: number;
  show_on: ShowOn[] | null;
  locales: string[] | null;
  title_i18n: Record<string, string> | null;
  description_i18n: Record<string, string> | null;
}

export interface AdminProfile {
  id: number;
  icp_enabled: boolean;
  icp_number: string;
  police_enabled: boolean;
  police_number: string;
  police_code: string;
  police_link_template: string;
  hosts: string[] | null;
  company_name: string;
  start_year: number | null;
  copyright_i18n: Record<string, string>;
}

export interface PlatformPreset {
  id: string;
  title_i18n: Record<string, string>;
  description_i18n: Record<string, string>;
  suggested_locales: string[] | null;
  has_link: boolean;
  supports_value: boolean;
}

export interface Detection {
  platform: string;
  value: string;
  canonical_url: string;
  ambiguous: boolean;
  alternatives: string[] | null;
}

export interface AdminLegalDocument {
  id: string;
  slug: string;
  doc_type: string;
  enabled: boolean;
  show_in_footer: boolean;
  show_at_register: boolean;
  sort_order: number;
  current_version: string;
  effective_at: string | null;
  title_i18n: Record<string, string> | null;
  body_i18n: Record<string, string> | null;
  change_summary: string;
  draft_title_i18n: Record<string, string> | null;
  draft_body_i18n: Record<string, string> | null;
  draft_change_summary: string;
  updated_at: string;
}

export interface AdminQualification {
  id: string;
  qual_type: string;
  name_i18n: Record<string, string> | null;
  file_id: string | null;
  preview_url: string;
  enabled: boolean;
  sort_order: number;
  watermarked_at: string | null;
}

export interface ChannelInput {
  platform: string;
  value: string;
  canonical_url?: string;
  qr_file_id?: string | null;
  enabled: boolean;
  show_on: string[];
  locales: string[];
  title_i18n: Record<string, string>;
  description_i18n: Record<string, string>;
}

export function fetchAdminProfile() {
  return apiFetch<{ profile: AdminProfile; police_code: string; default_police_link_template: string }>(
    "/admin/site-info/profile"
  );
}

export function saveAdminProfile(input: Partial<AdminProfile> & { copyright_i18n: Record<string, string> }) {
  return apiFetch<{ profile: AdminProfile; police_code: string }>("/admin/site-info/profile", {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export function fetchPlatformPresets() {
  return apiFetch<{ items: PlatformPreset[] }>("/admin/site-info/presets");
}

export function detectChannel(input: string) {
  return apiFetch<{ detection: Detection; preset: PlatformPreset | null }>("/admin/site-info/detect", {
    method: "POST",
    body: JSON.stringify({ input }),
  });
}

export function fetchAdminChannels() {
  return apiFetch<{ items: AdminChannel[] }>("/admin/site-info/channels");
}

export function createChannel(input: ChannelInput) {
  return apiFetch<{ channel: AdminChannel }>("/admin/site-info/channels", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export function updateChannel(id: string, input: ChannelInput) {
  return apiFetch<{ channel: AdminChannel }>(`/admin/site-info/channels/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export function deleteChannel(id: string) {
  return apiFetch<void>(`/admin/site-info/channels/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export function reorderChannels(ids: string[]) {
  return apiFetch<{ ok: boolean }>("/admin/site-info/channels/reorder", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

export function uploadQRFile(file: Blob, filename = "qr.png") {
  const form = new FormData();
  form.append("file", file, filename);
  return apiFetch<{ file: { id: string; width: number; height: number; size_bytes: number }; url: string }>(
    "/admin/site-info/qr",
    { method: "POST", body: form }
  );
}

export function fetchAdminLegalDocuments() {
  return apiFetch<{ items: AdminLegalDocument[] }>("/admin/site-info/legal");
}

export interface LegalInput {
  slug: string;
  doc_type: string;
  enabled: boolean;
  show_in_footer: boolean;
  show_at_register: boolean;
  sort_order: number;
  draft_title_i18n: Record<string, string>;
  draft_body_i18n: Record<string, string>;
  draft_change_summary: string;
}

export function createLegalDocument(input: LegalInput) {
  return apiFetch<{ document: AdminLegalDocument }>("/admin/site-info/legal", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export function updateLegalDocument(id: string, input: LegalInput) {
  return apiFetch<{ document: AdminLegalDocument }>(`/admin/site-info/legal/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export function publishLegalDocument(id: string) {
  return apiFetch<{ document: AdminLegalDocument }>(`/admin/site-info/legal/${encodeURIComponent(id)}/publish`, {
    method: "POST",
    body: JSON.stringify({}),
  });
}

export function deleteLegalDocument(id: string) {
  return apiFetch<void>(`/admin/site-info/legal/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export interface LegalVersion {
  id: string;
  version: string;
  effective_at: string | null;
  change_summary: string;
  created_at: string;
}

export function fetchLegalVersions(id: string) {
  return apiFetch<{ items: LegalVersion[] }>(
    `/admin/site-info/legal/${encodeURIComponent(id)}/versions`
  );
}

export function fetchAdminQualifications() {
  return apiFetch<{ items: AdminQualification[] }>("/admin/site-info/qualifications");
}

export function uploadQualification(input: {
  file: Blob;
  filename?: string;
  qualType: string;
  names: Record<string, string>;
  watermarkText?: string;
  includeDate?: boolean;
  confirmed: boolean;
}) {
  const form = new FormData();
  form.append("file", input.file, input.filename ?? "qualification.png");
  form.append("confirmed", input.confirmed ? "true" : "false");
  form.append("qual_type", input.qualType);
  for (const [locale, value] of Object.entries(input.names)) {
    form.append("name_" + locale.replace(/-/g, "_"), value);
  }
  if (input.watermarkText) form.append("watermark_text", input.watermarkText);
  form.append("include_date", input.includeDate === false ? "0" : "1");
  return apiFetch<{ qualification: AdminQualification; preview_url: string }>(
    "/admin/site-info/qualifications/upload",
    { method: "POST", body: form }
  );
}

export function publishQualification(id: string) {
  return apiFetch<{ qualification: AdminQualification }>(
    `/admin/site-info/qualifications/${encodeURIComponent(id)}/publish`,
    { method: "POST", body: JSON.stringify({}) }
  );
}

export function updateQualification(id: string, input: { qual_type?: string; name_i18n?: Record<string, string>; enabled: boolean }) {
  return apiFetch<{ qualification: AdminQualification }>(
    `/admin/site-info/qualifications/${encodeURIComponent(id)}`,
    { method: "PUT", body: JSON.stringify(input) }
  );
}

export function deleteQualification(id: string) {
  return apiFetch<void>(`/admin/site-info/qualifications/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/**
 * 后端校验错误是稳定英文码（sentinel + snake_case 明细码），这里映射到四语文案；
 * 未知码原样显示，避免出现「未知错误」这种无信息量的提示。
 */
const SITE_ERROR_KEYS: Record<string, string> = {
  "police_template_requires_code": "policeTemplateRequiresCode",
  "police_template_must_be_https": "policeTemplateMustBeHTTPS",
  "start_year_invalid": "startYearInvalid",
  "qr_file_not_found": "qrFileNotFound",
  "qr_file_wrong_kind": "qrFileWrongKind",
  "slug_invalid": "slugInvalid",
  "slug_exists": "slugExists",
  "doc_type_invalid": "docTypeInvalid",
  "doc_content_required": "docContentRequired",
  "qual_type_invalid": "qualTypeInvalid",
  "qual_name_required": "qualNameRequired",
  "qual_file_missing": "qualFileMissing",
  "unknown platform": "unknownPlatform",
  "value is required": "valueRequired",
  "invalid value for platform": "invalidValue",
  "only https links are allowed": "onlyHTTPS",
  "link host does not match the platform": "hostMismatch",
  "unable to detect platform from input": "unableToDetect",
  "unsupported image type": "unsupportedImage",
  "image is too large": "imageTooLarge",
  "image dimensions out of range": "imageDimensions",
  "empty image": "emptyImage",
  "not found": "notFound",
  "confirmation is required before upload": "confirmationRequired",
};

export function describeSiteError(
  t: (key: string, options?: Record<string, unknown>) => string,
  error: unknown
): string {
  const message = error instanceof Error ? error.message : String(error);
  const detail = message.includes(": ") ? message.slice(message.indexOf(": ") + 2) : message;
  const key = SITE_ERROR_KEYS[detail] ?? SITE_ERROR_KEYS[message];
  if (!key) return message;
  return t(`admin:siteInfo.errors.${key}`, { defaultValue: message });
}
