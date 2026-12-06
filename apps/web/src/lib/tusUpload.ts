import { getAccessToken, refreshAccessToken } from "@/lib/auth";
import { seg } from "./api";
import { httpError, type HttpError } from "@/lib/upload-error";
import { localizeApiError } from "@/lib/i18n/api-error";

const RESUME_KEY = "rpicx-tus-resumes";
const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";
/** 单个分片上传失败时的最大重试次数（网络抖动/临时 5xx） */
const MAX_CHUNK_RETRIES = 3;

export type Resume = { uploadId: string; offset: number; size: number; name: string; updatedAt: number };

type InitResponse = { location?: string; upload_id?: string; upload_offset?: number };

/** 合并成功后后端返回的资产摘要：moderation_status 用于队列展示「正在审核中」。 */
export type UploadedAsset = { id: string; status?: string; moderation_status?: string };

export type TusUploadResult = InitResponse & {
  asset?: UploadedAsset;
  /** 上传后的审核路径：machine（有机器审核 provider）/ manual（没有任何 provider，只能等人工审核队列）。 */
  moderationMode?: string;
};

/**
 * 按文件大小选择分片大小：小文件用小分片降低失败粒度，大文件用大分片
 * 减少请求数（1-2GB 视频用 32MB 分片 ≈ 64 个请求）。需与服务端
 * nginx client_max_body_size 匹配（已提升到 100m）。
 */
export function chunkSizeFor(size: number): number {
  const MB = 1024 * 1024;
  if (size <= 100 * MB) return 8 * MB;
  if (size <= 500 * MB) return 16 * MB;
  if (size <= 2 * 1024 * MB) return 32 * MB;
  return 64 * MB;
}

function fileKey(file: File) { return `${file.name}:${file.size}:${file.lastModified}`; }
function readResumes(): Record<string, Resume> { try { return JSON.parse(localStorage.getItem(RESUME_KEY) ?? "{}"); } catch { return {}; } }
function saveResume(key: string, value: Resume) { const resumes = readResumes(); resumes[key] = value; localStorage.setItem(RESUME_KEY, JSON.stringify(resumes)); }
function removeResume(key: string) { const resumes = readResumes(); delete resumes[key]; localStorage.setItem(RESUME_KEY, JSON.stringify(resumes)); }

/** 返回该文件是否已存在未完成的断点（用于 UI 展示"续传中"） */
export function getResumeInfo(file: File): Resume | undefined {
  return readResumes()[fileKey(file)];
}

function authHeaders(extra: HeadersInit = {}) { const headers = new Headers(extra); const token = getAccessToken(); if (token) headers.set("Authorization", `Bearer ${token}`); headers.set("Tus-Resumable", "1.0.0"); return headers; }

function sleep(ms: number) { return new Promise((resolve) => setTimeout(resolve, ms)); }

/**
 * 带指数退避的 fetch：仅对网络层错误（断连/超时）重试，HTTP 状态码
 * 由调用方处理（409/404 是 TUS 的正常流程）。传入已中止的 signal 时
 * 立即抛出 AbortError 且**不重试**（用户主动取消不等价于网络抖动）。
 */
async function fetchWithRetry(url: string, init: RequestInit): Promise<Response> {
  const signal = init.signal ?? undefined;
  const abortError = () => new DOMException("上传已取消", "AbortError");
  let lastErr: unknown;
  let current: RequestInit = init;
  for (let attempt = 1; attempt <= MAX_CHUNK_RETRIES; attempt++) {
    if (signal?.aborted) throw abortError();
    try {
      const response = await fetch(url, current);
      // 长视频会跨过 access token 的有效期：401 时刷新一次并用新令牌重放该分片，
      // 否则上传会在中途无声失败（Spec 12 同步改造点）。
      if (response.status === 401) {
        const token = await refreshAccessToken();
        if (token) {
          current = { ...current, headers: authHeaders(current.headers ?? {}) };
          continue;
        }
      }
      return response;
    } catch (err) {
      if (signal?.aborted) throw abortError();
      lastErr = err;
      if (attempt < MAX_CHUNK_RETRIES) await sleep(attempt * 1500);
    }
  }
  throw lastErr;
}

/**
 * 错误响应体：统一信封用 message，上传接口用 error；存储拒绝原因必须原样回显给用户。
 *
 * 后端给了稳定 error_code 时才替换成当前语言文案（Spec 17-13）：闸门与上传服务以前
 * 只回纯文本 + 状态码，前端按状态兜底会把「空间已满」「权益到期」都说成
 * 「没有权限执行该操作」。没给码时保留后端原文，因为存储类拒绝带动态细节
 * （缺哪个权限、还剩几个文件），通用译文会把它抹平。
 */
async function uploadError(response: Response, fallback: string): Promise<HttpError> {
  const body = (await response.json().catch(() => null)) as
    | { message?: string; error?: string; error_code?: string }
    | null;
  const serverMessage = body?.message || body?.error;
  const message = body?.error_code
    ? localizeApiError(body.error_code, serverMessage, response.status)
    : serverMessage || fallback;
  const error = httpError(message, response.status);
  error.serverMessage = serverMessage;
  return error;
}

export async function tusUpload(file: File, onProgress?: (progress: number) => void, clientBatchId?: string, storageId?: string, signal?: AbortSignal): Promise<TusUploadResult> {
  if (signal?.aborted) throw new DOMException("上传已取消", "AbortError");
  const key = fileKey(file);
  const stored = readResumes()[key];
  let location = stored ? `${API_BASE}/upload/tus/${seg(stored.uploadId)}` : "";
  let offset = stored?.offset ?? 0;
  const init = async () => {
    const initHeaders: Record<string, string> = {
      "Upload-Length": String(file.size),
      "Content-Type": file.type || "application/octet-stream",
      "Upload-Metadata": `filename ${btoa(String.fromCharCode(...new TextEncoder().encode(file.name)))}`,
    };
    // 实况照片配对：TUS 携带批次 ID（与 multipart 的 X-Client-Batch-ID 一致）
    if (clientBatchId) initHeaders["X-Client-Batch-ID"] = clientBatchId;
    // 指定目标存储（Spec 08）：非法 ID 后端直接 400，不会静默落到默认存储
    if (storageId) initHeaders["X-Storage-Id"] = storageId;
    const response = await fetchWithRetry(`${API_BASE}/upload/tus`, {
      method: "POST",
      headers: authHeaders(initHeaders),
      signal,
    });
    if (!response.ok) throw await uploadError(response, "无法初始化分块上传");
    const loc = response.headers.get("Location") ?? "";
    if (!loc) throw new Error("服务器未返回上传地址");
    // 后端返回的 Location 是相对路径（如 /api/v1/upload/tus/{id}），按 API 基地址补全。
    // 分片 PATCH 会携带 Bearer：Location 若指向其他源，令牌就会被发给第三方（审查 L5），
    // 因此解析后必须与 API 源同源，跨源绝对地址一律中止。
    const apiOrigin = new URL(API_BASE, window.location.origin).origin;
    const target = new URL(loc, apiOrigin + "/");
    if (target.origin !== apiOrigin) throw new Error("服务器返回的上传地址不属于 API 源，已中止上传");
    location = target.toString();
    offset = 0;
  };
  if (!location) await init();

  const chunkSize = chunkSizeFor(file.size);
  // 断点续传：从上次已确认的 offset 起步，进度同样从该点计算
  if (offset > 0) onProgress?.(Math.round((offset / file.size) * 100));

  // 上传剩余分片（含断点续传的 404 → 重开会话自愈逻辑）
  const uploadRemaining = async (): Promise<void> => {
    while (offset < file.size) {
      if (signal?.aborted) throw new DOMException("上传已取消", "AbortError");
      const chunk = file.slice(offset, Math.min(offset + chunkSize, file.size));
      const response = await fetchWithRetry(location, {
        method: "PATCH",
        headers: authHeaders({ "Upload-Offset": String(offset), "Content-Type": "application/offset+octet-stream" }),
        body: chunk,
        signal,
      });
      if (response.status === 409) {
        const raw = response.headers.get("Upload-Offset");
        const serverOffset = raw === null || raw === "" ? NaN : Number(raw);
        if (Number.isFinite(serverOffset) && serverOffset >= offset) { offset = serverOffset; continue; }
        throw httpError("分片偏移冲突，请重试", response.status);
      }
      if (response.status === 404) {
        // 断点会话已过期/丢失（Redis TTL 24h）：清除断点并重新初始化
        removeResume(key);
        await init();
        continue;
      }
      if (!response.ok) throw httpError("分块上传失败", response.status);
      offset = Number(response.headers.get("Upload-Offset") ?? offset + chunk.size);
      saveResume(key, { uploadId: location.split("/").pop() ?? "", offset, size: file.size, name: file.name, updatedAt: Date.now() });
      onProgress?.(Math.round((offset / file.size) * 100));
    }
  };

  const merge = async () => fetchWithRetry(`${location}/merge`, { method: "POST", headers: authHeaders(), signal });

  await uploadRemaining();
  let merged = await merge();
  if (merged.status === 404 || merged.status === 409) {
    // 合并失败且会话失效/数据不完整（如上次合并因网络中断未完成、会话 24h 过期）：
    // 断点数据已不可信，清除后重开新会话整文件重传，避免永久"合并上传文件失败"。
    removeResume(key);
    offset = 0;
    await init();
    await uploadRemaining();
    merged = await merge();
  }
  // 合并要过权益/配额闸门（403/413），拒绝原因必须回显：写死一句「合并上传文件失败」
  // 会让人以为是大文件本身的问题，而不是「空间满了 / 权益到期」。
  if (!merged.ok) throw await uploadError(merged, "合并上传文件失败");
  removeResume(key);
  // 合并响应带 asset：队列据此轮询审核状态，把「上传完成」与「可见」区分开
  const body = (await merged.json().catch(() => null)) as {
    data?: { asset?: UploadedAsset; moderation_mode?: string };
    asset?: UploadedAsset;
    moderation_mode?: string;
  } | null;
  return {
    location,
    asset: body?.data?.asset ?? body?.asset,
    moderationMode: body?.data?.moderation_mode ?? body?.moderation_mode,
  };
}

export function shouldUseTus(file: File, threshold = 20 * 1024 * 1024) { return file.size > threshold; }
