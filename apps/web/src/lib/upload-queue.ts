"use client";

import { create } from "zustand";
import { apiFetch } from "@/lib/auth";
import { describeStorageError, isRetryable } from "@/lib/upload-error";
import { getResumeInfo, shouldUseTus, tusUpload, type UploadedAsset } from "@/lib/tusUpload";

export type UploadStatus = "queued" | "uploading" | "moderating" | "success" | "blocked" | "error";
export type UploadItem = {
  id: string; file: File; preview: string; progress: number; status: UploadStatus; error?: string; clientBatchId?: string;
  /** 是否命中历史断点（页面/网络中断后重新选择同一文件自动续传） */
  resumed?: boolean;
  /** 实时上传速度（字节/秒）与预计剩余秒数，仅分片上传（TUS）时有值 */
  speed?: number; etaSeconds?: number;
  /** 上传成功后后端返回的资产 ID，用于轮询异步审核结果 */
  assetId?: string;
  /**
   * 后端报告本次上传走的是人工审核（部署里没配置任何机器审核提供方）。
   * 此时不轮询机器审核结论：那 90 秒等的是一个永远不会来的答复，
   * 面板只能显示「等待人工审核」并结束（Spec 17 实测）。
   */
  manualReview?: boolean;
  /** 整文件自动重试次数（网络抖动/5xx 时指数退避重传，用尽才提示用户） */
  attempt?: number;
  /** 本次上传的目标存储（Spec 08）：跟着文件走，重试与续传都不会换桶 */
  storageId?: string;
};

type UploadState = { items: UploadItem[]; onUploadSuccess?: () => void; addFiles: (files: File[], storageId?: string) => void; setOnUploadSuccess: (fn: () => void) => void; retry: (id: string) => void; retryAll: () => void; remove: (id: string) => void; cancel: (id: string) => void; upload: (item: UploadItem) => Promise<void> };

/** 每个在传文件的 AbortController：取消时真中止在途的分片传输（不是只从队列里抹掉）。 */
const uploadControllers = new Map<string, AbortController>();

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === "AbortError";
}

/** 同时上传的文件数上限（分片上传占带宽，控制并发避免打爆服务器与浏览器） */
const MAX_CONCURRENT = 3;
/** 单个文件的最大尝试次数（首次 + 2 次自动重试），按 1s/2s 指数退避 */
const MAX_ATTEMPTS = 3;
/** 审核状态轮询：超时后不再等待，由文件库的「审核中」标识继续呈现 */
const MODERATION_POLL_INTERVAL = 2500;
const MODERATION_POLL_TIMEOUT = 90_000;

let activeUploads = 0;
const pendingUploads: (() => void)[] = [];
async function withConcurrency(fn: () => Promise<void>): Promise<void> {
  if (activeUploads >= MAX_CONCURRENT) {
    await new Promise<void>((resolve) => pendingUploads.push(resolve));
  }
  activeUploads++;
  try {
    await fn();
  } finally {
    activeUploads--;
    pendingUploads.shift()?.();
  }
}

function sleep(ms: number) { return new Promise((resolve) => setTimeout(resolve, ms)); }

/**
 * 轮询资产审核状态：审核是异步任务，「上传完成」不等于「可见」。
 * 队列被清空（用户关闭面板）或超时即停止，返回最终 moderation_status。
 */
async function waitForModeration(assetId: string, isCancelled: () => boolean): Promise<string | "timeout"> {
  const deadline = Date.now() + MODERATION_POLL_TIMEOUT;
  while (Date.now() < deadline) {
    if (isCancelled()) return "timeout";
    await sleep(MODERATION_POLL_INTERVAL);
    try {
      const detail = await apiFetch<{ asset?: UploadedAsset }>(`/assets/${assetId}`);
      const status = detail?.asset?.moderation_status;
      if (status && status !== "pending-review") return status;
    } catch {
      // 详情接口临时不可用（401 刷新中/5xx）：继续下一轮，最终超时交给文件库标识
    }
  }
  return "timeout";
}

export const useUploadQueue = create<UploadState>((set, get) => ({
  items: [],
  onUploadSuccess: undefined,
  setOnUploadSuccess: (fn) => set({ onUploadSuccess: fn }),
  addFiles: (files, storageId) => {
    // 识别 Live Photo 配对（同名 heic+mov），生成共享的 client_batch_id
    const batchIds = new Map<string, string>();
    const groups = new Map<string, File[]>();
    for (const file of files) {
      const ext = file.name.split(".").pop()?.toLowerCase() || "";
      if (ext === "heic" || ext === "heif" || ext === "mov") {
        const base = file.name.replace(/\.[^.]+$/, "").toLowerCase();
        const g = groups.get(base) || [];
        g.push(file); groups.set(base, g);
      }
    }
    for (const g of groups.values()) {
      const hasPhoto = g.some((f) => { const e = f.name.split(".").pop()?.toLowerCase(); return e === "heic" || e === "heif"; });
      const hasVideo = g.some((f) => f.name.split(".").pop()?.toLowerCase() === "mov");
      if (hasPhoto && hasVideo) { const id = crypto.randomUUID(); for (const f of g) batchIds.set(f.name, id); }
    }
    const items = files.map((file) => {
      const resume = shouldUseTus(file) ? getResumeInfo(file) : undefined;
      const resumed = !!resume && resume.offset > 0 && resume.size === file.size;
      return {
        id: crypto.randomUUID(), file, preview: URL.createObjectURL(file),
        progress: resumed ? Math.round((resume.offset / file.size) * 100) : 0,
        status: "queued" as const, clientBatchId: batchIds.get(file.name), resumed, storageId,
      };
    });
    set((state) => ({ items: [...state.items, ...items] }));
    items.forEach((item) => void withConcurrency(() => get().upload(item)));
  },
  retry: (id) => { const item = get().items.find((candidate) => candidate.id === id); if (item) void withConcurrency(() => get().upload({ ...item, attempt: 0 })); },
  retryAll: () => {
    const failed = get().items.filter((item) => item.status === "error");
    failed.forEach((item) => void withConcurrency(() => get().upload({ ...item, attempt: 0 })));
  },
  remove: (id) => set((state) => { const item = state.items.find((candidate) => candidate.id === id); if (item) URL.revokeObjectURL(item.preview); return { items: state.items.filter((candidate) => candidate.id !== id) }; }),
  cancel: (id) => {
    // 分片上传：中断在途请求（已确认的 offset 留在本地断点里，之后重新选同一文件可续传）；
    // 小文件 multipart 请求很短，这里等价于「从队列移除」。
    uploadControllers.get(id)?.abort();
    uploadControllers.delete(id);
    get().remove(id);
  },
  upload: async (item) => {
    const controller = new AbortController();
    uploadControllers.set(item.id, controller);
    const patch = (changes: Partial<UploadItem>) => set((state) => ({ items: state.items.map((candidate) => candidate.id === item.id ? { ...candidate, ...changes } : candidate) }));
    patch({ status: "uploading", speed: undefined, etaSeconds: undefined, error: undefined });
    let assetId: string | undefined;
    let moderationMode: string | undefined;
    try {
      for (let attempt = 1; ; attempt++) {
        try {
          if (shouldUseTus(item.file)) {
            // 分片上传：每片完成后回调，根据已传字节数与耗时计算实时速度与剩余时间
            const startedAt = Date.now();
            const resume = getResumeInfo(item.file);
            const baseOffset = resume && resume.size === item.file.size ? resume.offset : 0;
            const result = await tusUpload(item.file, (progress) => {
              const bytesDone = (progress / 100) * item.file.size;
              const elapsedSec = (Date.now() - startedAt) / 1000;
              const speed = elapsedSec > 0 ? bytesDone / elapsedSec : 0;
              const eta = speed > 0 ? (item.file.size - bytesDone) / speed : 0;
              patch({ progress, speed, etaSeconds: Math.ceil(eta), resumed: baseOffset > 0 });
            }, item.clientBatchId, item.storageId, controller.signal);
            assetId = result.asset?.id;
            moderationMode = result.moderationMode;
          } else {
            const form = new FormData(); form.append("files", item.file);
            const headers: Record<string, string> = {};
            // 实况照片配对：同批文件用同一批次 ID
            if (item.clientBatchId) headers["X-Client-Batch-ID"] = item.clientBatchId;
            // 目标存储：不带头 = 后端解析的默认落点；带非法 ID 后端 400，不会静默换桶
            if (item.storageId) headers["X-Storage-Id"] = item.storageId;
            const init: RequestInit = { method: "POST", body: form };
            if (Object.keys(headers).length) init.headers = headers;
            const response = await apiFetch<{ items?: { asset?: UploadedAsset; moderation_mode?: string }[] }>("/upload", init);
            assetId = response?.items?.[0]?.asset?.id;
            moderationMode = response?.items?.[0]?.moderation_mode;
          }
          break;
        } catch (error) {
          // 主动取消：不重试、不报错，直接交给下面的 catch 收尾
          if (isAbortError(error)) throw error;
          // 文件过大/类型不支持/命中黑名单等 4xx 重试无意义，直接提示用户
          if (attempt >= MAX_ATTEMPTS || !isRetryable(error)) throw error;
          patch({ attempt, error: "网络异常，正在自动重试" });
          await sleep(1000 * 2 ** (attempt - 1));
          // 分片上传保留 localStorage 断点，重试从服务端已确认的偏移继续
          patch({ status: "uploading" });
        }
      }
    } catch (error) {
      uploadControllers.delete(item.id);
      // 用户主动取消：文件已从队列移除，不再落任何错误文案
      if (isAbortError(error)) return;
      // 存储类拒绝（402/403/409/502）原样回显后端原因，绝不静默改用默认存储重传
      patch({ status: "error", error: describeStorageError(error, "上传失败") });
      return;
    }
    uploadControllers.delete(item.id);
    // 上传完成 ≠ 可见：内容审核与媒体处理是异步任务，先明确告知用户文件已收到。
    // manual 模式（部署里没有任何审核 provider）不等机器结论：不会有任务来改状态，
    // 转圈 90 秒只会让人以为「正在审核」，而文件其实一直不可见。
    const manual = moderationMode === "manual";
    patch({
      assetId,
      manualReview: manual,
      status: manual ? "success" : "moderating",
      progress: 100,
      resumed: false,
      attempt: 0,
    });
    get().onUploadSuccess?.();
    if (!assetId) { patch({ status: "success" }); return; }
    if (manual) return;
    const outcome = await waitForModeration(assetId, () => !get().items.some((candidate) => candidate.id === item.id));
    if (outcome === "blocked") patch({ status: "blocked", error: "内容未通过审核" });
    else patch({ status: "success" });
    // 审核结论落地后刷新时间线，缩略图从「审核中」占位换成真实预览
    get().onUploadSuccess?.();
  },
}));
