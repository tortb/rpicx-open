/**
 * Project API — 项目、成员、API Key、上传文件与操作日志的前端接口。
 * 对应后端 /api/v1/projects/*。
 */
import { apiFetch } from "./auth";
import { seg } from "./api";

// ---- 项目 ----
export type Project = {
  id: string; name: string; slug: string; description: string;
  created_by: string; status: string; created_at: string; updated_at: string;
};
export type ProjectDetail = { project: Project; role: string };

export function fetchProjects() { return apiFetch<{ items: Project[] }>("/projects"); }
export function createProject(input: { name: string; slug?: string; description?: string }) {
  return apiFetch<Project>("/projects", { method: "POST", body: JSON.stringify(input) });
}
export function fetchProject(id: string) { return apiFetch<ProjectDetail>(`/projects/${seg(id)}`); }
export function updateProject(id: string, input: { name?: string; slug?: string; description?: string }) {
  return apiFetch<{ status: string }>(`/projects/${seg(id)}`, { method: "PATCH", body: JSON.stringify(input) });
}
export function deleteProject(id: string) { return apiFetch<void>(`/projects/${seg(id)}`, { method: "DELETE" }); }

// ---- 成员 ----
export type ProjectMember = { project_id: string; user_id: string; role: string; created_at: string };
export function fetchMembers(projectId: string) { return apiFetch<{ items: ProjectMember[] }>(`/projects/${seg(projectId)}/members`); }
export function addMember(projectId: string, input: { user_id: string; role: string }) {
  return apiFetch<{ status: string }>(`/projects/${seg(projectId)}/members`, { method: "POST", body: JSON.stringify(input) });
}
export function removeMember(projectId: string, userId: string) {
  return apiFetch<void>(`/projects/${seg(projectId)}/members/${seg(userId)}`, { method: "DELETE" });
}

// ---- API Key ----
export type ProjectAPIKey = {
  id: string; project_id: string; name: string; key_prefix: string; scopes: string[];
  last_used_at: string | null; revoked_at: string | null; created_at: string;
};
export type CreatedAPIKey = ProjectAPIKey & { api_key: string };
export function fetchAPIKeys(projectId: string) { return apiFetch<{ items: ProjectAPIKey[] }>(`/projects/${seg(projectId)}/api-keys`); }
export function createAPIKey(projectId: string, input: { name: string; scopes: string[] }) {
  return apiFetch<CreatedAPIKey>(`/projects/${seg(projectId)}/api-keys`, { method: "POST", body: JSON.stringify(input) });
}
export function revokeAPIKey(projectId: string, id: string) {
  return apiFetch<void>(`/projects/${seg(projectId)}/api-keys/${seg(id)}`, { method: "DELETE" });
}

// ---- 上传 / 文件 ----
export type PresignedUpload = {
  upload_id: string; object_key: string; upload_url: string; method: string;
  headers?: Record<string, string>; expires_at: string; filename: string; content_type: string; size_bytes: number;
};
/** 文件列表项：对象元数据。 */
export type ObjectInfo = {
  key: string; size: number; content_type: string; last_modified: string;
};

export function createUpload(projectId: string, input: { filename: string; content_type: string; size: number }) {
  return apiFetch<PresignedUpload>(`/projects/${seg(projectId)}/uploads`, { method: "POST", body: JSON.stringify(input) });
}
export function confirmUpload(projectId: string, uploadId: string) {
  return apiFetch<{ status: string }>(`/projects/${seg(projectId)}/uploads/${seg(uploadId)}/confirm`, { method: "POST" });
}
export function fetchFiles(projectId: string, prefix = "") {
  const params = new URLSearchParams();
  if (prefix) params.set("prefix", prefix);
  const q = params.toString();
  return apiFetch<{ items: ObjectInfo[] }>(`/projects/${seg(projectId)}/files${q ? `?${q}` : ""}`);
}
export function presignDownload(projectId: string, key: string) {
  return apiFetch<{ url: string; method: string; expires_at: string }>(`/projects/${seg(projectId)}/files/presign`, {
    method: "POST", body: JSON.stringify({ key }),
  });
}
// ---- 日志 ----
export type ProjectLog = {
  id: string; project_id: string; user_id: string | null; action: string; resource: string;
  resource_id: string | null; ip_address: string; user_agent: string; result: string; error: string; created_at: string;
};
export function fetchLogs(projectId: string, params?: { limit?: number; offset?: number }) {
  const sp = new URLSearchParams();
  if (params?.limit) sp.set("limit", String(params.limit));
  if (params?.offset) sp.set("offset", String(params.offset));
  const qs = sp.toString();
  return apiFetch<{ items: ProjectLog[]; total: number }>(`/projects/${seg(projectId)}/logs${qs ? `?${qs}` : ""}`);
}

