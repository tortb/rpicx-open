"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import type { TFunction } from "i18next";
import { Check, ChevronDown, Clock, CloudUpload, LoaderCircle, RotateCcw, ShieldAlert, X, XCircle } from "lucide-react";
import { useUploadQueue } from "@/lib/upload-queue";
import { useI18n } from "@/lib/i18n/provider";
import { ProgressBar } from "@/components/ui/primitives";

function formatSpeed(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) return "";
  if (bytesPerSec >= 1024 * 1024) return `${(bytesPerSec / 1024 / 1024).toFixed(1)} MB/s`;
  return `${Math.round(bytesPerSec / 1024)} KB/s`;
}

function formatEta(t: TFunction, seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "";
  if (seconds < 60) return t("common:upload.queue.etaSeconds", { n: Math.ceil(seconds) });
  if (seconds < 3600) return t("common:upload.queue.etaMinutesSeconds", { m: Math.floor(seconds / 60), s: Math.ceil(seconds % 60) });
  return t("common:upload.queue.etaHours", { h: (seconds / 3600).toFixed(1) });
}

/**
 * 上传队列浮动面板。固定在右下角 FAB 上方（bottom-24），与上传按钮不重叠。
 * 可折叠为小圆形按钮，方便在不干扰浏览的情况下查看上传进度并重试。
 */
export function UploadQueuePanel() {
  const { t } = useI18n();
  const items = useUploadQueue((state) => state.items);
  const retry = useUploadQueue((state) => state.retry);
  const retryAll = useUploadQueue((state) => state.retryAll);
  const remove = useUploadQueue((state) => state.remove);
  const cancel = useUploadQueue((state) => state.cancel);
  const [collapsed, setCollapsed] = useState(false);

  // 有未完成上传时，刷新/关闭页面前给出确认（Spec 10：离开确认）
  useEffect(() => {
    const pending = items.some(
      (item) => item.status === "uploading" || item.status === "queued" || item.status === "moderating"
    );
    if (!pending) return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [items]);

  if (!items.length) return null;

  const active = items.filter((item) => item.status === "uploading" || item.status === "queued").length;
  const reviewing = items.filter((item) => item.status === "moderating").length;
  // 人工审核：后端报告这台部署没有配任何机器审核 provider，文件已进人工审核队列，不再等机器结论
  const manualReview = items.filter((item) => item.status === "success" && item.manualReview).length;
  const failed = items.filter((item) => item.status === "error").length;
  const rejected = items.filter((item) => item.status === "blocked").length;

  // 整体进度（按字节加权）与合计速度：只在有在传文件时有意义
  const activeItems = items.filter((item) => item.status === "uploading" || item.status === "queued");
  const totalBytes = activeItems.reduce((sum, item) => sum + item.file.size, 0);
  const doneBytes = activeItems.reduce(
    (sum, item) => sum + item.file.size * (item.status === "queued" ? 0 : item.progress / 100),
    0
  );
  const overallProgress = totalBytes > 0 ? Math.round((doneBytes / totalBytes) * 100) : 0;
  const overallSpeed = activeItems.reduce((sum, item) => sum + (item.speed ?? 0), 0);

  // 折叠态：仅保留一个小圆形入口（显示进行中数量与失败数量）
  if (collapsed) {
    return (
      <button
        onClick={() => setCollapsed(false)}
        className="fixed bottom-24 right-5 z-40 flex h-14 w-14 items-center justify-center rounded-full bg-surface-raised text-accent shadow-lg ring-1 ring-line transition hover:scale-105 active:scale-95"
        aria-label={t("common:upload.queue.openAria")}
      >
        {active > 0 || reviewing > 0 ? (
          <LoaderCircle size={22} className="animate-spin" />
        ) : failed > 0 ? (
          <XCircle size={22} className="text-red-500" />
        ) : rejected > 0 ? (
          <ShieldAlert size={22} className="text-error" />
        ) : (
          <CloudUpload size={22} />
        )}
        {items.length > 0 && (
          <span className="absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-full bg-accent px-1 text-[10px] font-bold text-white">
            {failed > 0 ? failed : items.length}
          </span>
        )}
      </button>
    );
  }

  return (
    <aside
      className="fixed bottom-24 right-3 z-40 w-[min(360px,calc(100vw-24px))] rounded-2xl border border-line bg-surface-raised p-4 shadow-[var(--shadow)] sm:right-5"
      aria-live="polite"
    >
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="min-w-0">
          <p className="text-sm font-semibold text-foreground">{t("common:upload.queue.title")}</p>
          <p className="mt-1 truncate text-xs text-muted">
            {active
              ? t("common:upload.queue.uploadingCount", { n: active })
              : reviewing
                ? t("common:upload.queue.reviewingCount", { n: reviewing })
                : manualReview
                  ? t("common:upload.queue.manualReviewCount", { n: manualReview })
                  : failed
                    ? t("common:upload.queue.failedCount", { n: failed })
                    : rejected
                      ? t("common:upload.queue.rejectedCount", { n: rejected })
                      : t("common:upload.queue.allDone")}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {failed > 0 && (
            <button onClick={retryAll} className="flex h-8 items-center gap-1 rounded-full bg-accent px-2.5 text-xs font-medium text-white transition hover:brightness-110" aria-label={t("common:upload.queue.retryAllAria")}>
              <RotateCcw size={13} /> {t("common:common.retry")}
            </button>
          )}
          <button onClick={() => setCollapsed(true)} className="flex h-8 w-8 items-center justify-center rounded-full text-muted transition hover:bg-surface hover:text-foreground" aria-label={t("common:upload.queue.collapseAria")}>
            <ChevronDown size={16} />
          </button>
          <button onClick={() => items.forEach((item) => remove(item.id))} className="flex h-8 w-8 items-center justify-center rounded-full text-muted transition hover:bg-surface hover:text-foreground" aria-label={t("common:upload.queue.clearAria")}>
            <X size={16} />
          </button>
        </div>
      </div>

      {active > 0 && (
        <div className="mb-3 space-y-1.5" data-testid="upload-overall-progress">
          <ProgressBar value={overallProgress} />
          <div className="flex items-center justify-between text-[11px] text-muted">
            <span>{overallProgress}%</span>
            {overallSpeed > 0 && <span>{formatSpeed(overallSpeed)}</span>}
          </div>
        </div>
      )}

      <div className="max-h-64 space-y-2 overflow-auto">
        {items.map((item) => (
          <div key={item.id} className="flex items-center gap-3 rounded-xl bg-surface p-2.5">
            <Image src={item.preview} alt="" width={44} height={44} unoptimized className="h-11 w-11 rounded-xl object-cover" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-xs font-medium text-foreground">{item.file.name}</p>
              {item.status === "error" || item.status === "blocked" ? (
                <p className={`mt-1 flex items-center gap-1 text-xs ${item.status === "blocked" ? "text-error" : "text-red-500"}`}>
                  {item.status === "blocked" ? <ShieldAlert size={13} /> : <XCircle size={13} />} {item.error}
                </p>
              ) : (
                <>
                  <div className="mt-2 h-1 overflow-hidden rounded-full bg-line">
                    <div
                      className={`h-full rounded-full transition-all ${item.status === "moderating" ? "bg-muted/60" : "bg-accent"}`}
                      style={{ width: `${item.progress}%` }}
                    />
                  </div>
                  <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                    <span
                      data-testid={item.manualReview && item.status === "success" ? "upload-manual-review" : undefined}
                      className={item.status === "moderating" ? "flex items-center gap-1 text-accent" : undefined}
                    >
                      {item.status === "moderating" && <LoaderCircle size={11} className="animate-spin" />}
                      {item.status === "queued"
                        ? t("common:upload.queue.queued")
                        : item.status === "moderating"
                          ? t("common:viewer.pendingTitle")
                          : item.status === "success"
                            ? item.manualReview
                              ? t("common:upload.queue.manualReview")
                              : t("common:upload.queue.completed")
                            : `${item.progress}%`}
                    </span>
                    <span>{(item.file.size / 1024 / 1024).toFixed(item.file.size < 1024 * 1024 ? 2 : 1)} MB</span>
                    {item.resumed && item.status === "uploading" && <span className="text-accent">{t("common:upload.queue.resumed")}</span>}
                    {!!item.attempt && item.status === "uploading" && <span className="text-accent">{t("common:upload.queue.autoRetry", { n: item.attempt })}</span>}
                    {item.status === "uploading" && item.speed && item.speed > 0 && (
                      <span>
                        {formatSpeed(item.speed)}
                        {item.etaSeconds !== undefined && item.etaSeconds > 0 ? ` · ${t("common:upload.queue.remaining", { eta: formatEta(t, item.etaSeconds) })}` : ""}
                      </span>
                    )}
                  </p>
                </>
              )}
            </div>
            {item.status === "success" &&
              (item.manualReview ? (
                <span className="flex shrink-0 items-center gap-1 text-xs text-warning">
                  <Clock size={15} />
                  {t("common:upload.queue.manualReviewBadge")}
                </span>
              ) : (
                <span className="flex shrink-0 items-center gap-1 text-xs text-success">
                  <Check size={16} />
                  {t("common:upload.queue.completed")}
                </span>
              ))}
            {item.status === "moderating" && <span className="shrink-0 text-[11px] text-muted">{t("common:library.reviewing")}</span>}
            {item.status === "blocked" && <span className="shrink-0 text-[11px] text-error">{t("common:upload.queue.blockedBadge")}</span>}
            {item.status === "error" && (
              <button onClick={() => retry(item.id)} className="flex h-8 w-8 items-center justify-center rounded-full text-accent" aria-label={t("common:upload.queue.retryItemAria")}>
                <RotateCcw size={15} />
              </button>
            )}
            {(item.status === "uploading" || item.status === "queued") && (
              <button
                onClick={() => cancel(item.id)}
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-muted transition hover:bg-surface-raised hover:text-foreground"
                aria-label={t("common.cancel")}
              >
                <X size={15} />
              </button>
            )}
          </div>
        ))}
      </div>
    </aside>
  );
}
