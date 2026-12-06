"use client";

import { useCallback, useEffect, useState } from "react";
import { AlertTriangle, LoaderCircle, RotateCcw, Server, ShieldAlert, Trash2 } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { PageHeader } from "@/components/page-header";
import { ThemeToggle } from "@/components/theme-toggle";
import { useI18n } from "@/lib/i18n/provider";
import Dialog from "@/components/dialog";
import { emptyTrash, fetchTrash, permanentDeleteAsset, restoreAsset, type TrashItem } from "@/lib/api";
import { useMediaUrl } from "@/lib/media";
import { storageSourceLabel } from "@/lib/storage-source";
import { ROUTES } from "@/lib/routes";

function TrashCard({ item, onRestored, onDeleted }: { item: TrashItem; onRestored: () => void; onDeleted: () => void }) {
  const [restoring, setRestoring] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const { t } = useI18n();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const asset = item.asset;
  const thumbUrl = useMediaUrl(asset.object_key, asset.storage_config_id, asset.moderation_status);

  async function handleRestore() {
    if (restoring) return;
    setRestoring(true);
    try {
      await restoreAsset(asset.id);
      onRestored();
    } catch {
      setErrorMsg(t("common:trash.errRestore"));
    } finally {
      setRestoring(false);
    }
  }

  async function handlePermanentDelete() {
    setDeleting(true);
    setConfirmOpen(false);
    try {
      await permanentDeleteAsset(asset.id);
      onDeleted();
    } catch {
      setErrorMsg(t("common:trash.errPurge"));
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div className="group overflow-hidden rounded-xl border border-line bg-surface-raised transition-colors">
      <div className="relative aspect-square overflow-hidden bg-surface">
        {asset.moderation_status === "blocked" ? (
          // 违规拦截：不发起媒体请求，直接显示拦截标识
          <div className="absolute inset-0 flex flex-col items-center justify-center gap-1.5 bg-black/50">
            <ShieldAlert size={22} className="text-error" />
            <span className="text-[11px] font-medium text-white">{t("common:trash.blocked")}</span>
          </div>
        ) : thumbUrl ? (
          <Image
            src={`${thumbUrl}?w=600`}
            alt={asset.original_name || ""}
            fill
            sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, 25vw"
            className="object-cover"
            unoptimized
          />
        ) : null}
        <span className="absolute left-2 top-2 rounded-full bg-black/60 px-2.5 py-1 text-[11px] font-medium text-white backdrop-blur-sm">
          {t("common:trash.daysLeft", { n: item.days_left })}
        </span>
      </div>
      <div className="flex items-center justify-between gap-2 p-3">
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[13px] font-medium text-foreground">{asset.original_name}</span>
          {asset.storage && (
            <span className="mt-0.5 inline-flex max-w-full items-center gap-1 text-[11px] text-muted" title={storageSourceLabel(asset.storage)}>
              <Server size={11} className="shrink-0" />
              <span className="truncate">{storageSourceLabel(asset.storage)}</span>
            </span>
          )}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <button
            onClick={handleRestore}
            disabled={restoring}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-accent px-3 py-1.5 text-xs font-medium text-white transition hover:brightness-110 disabled:opacity-50"
          >
            <RotateCcw size={13} /> {restoring ? t("common:trash.restoring") : t("common:trash.restore")}
          </button>
          <button
            onClick={() => setConfirmOpen(true)}
            disabled={deleting}
            className="inline-flex shrink-0 items-center rounded-full bg-error px-2.5 py-1.5 text-xs font-medium text-white transition hover:brightness-110 disabled:opacity-50"
          >
            <Trash2 size={13} />
          </button>
        </div>
      </div>
      {errorMsg && <p className="px-3 pb-2 text-[12px] text-error">{errorMsg}</p>}
      <Dialog
        open={confirmOpen}
        title={t("common:trash.purgeTitle")}
        message={t("common:trash.purgeMessage", { name: asset.original_name })}
        onConfirm={handlePermanentDelete}
        onCancel={() => setConfirmOpen(false)}
        variant="danger"
        confirmLabel={t("common:trash.purgeConfirm")}
      />
    </div>
  );
}

export default function TrashPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<TrashItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [emptying, setEmptying] = useState(false);
  const [emptyConfirmOpen, setEmptyConfirmOpen] = useState(false);

  const refresh = useCallback(() => {
    setLoading(true);
    setError("");
    fetchTrash()
      .then((res) => setItems(res.items))
      .catch((err: unknown) => setError(err instanceof Error ? err.message : t("common:trash.loadFailed")))
      .finally(() => setLoading(false));
  }, [t]);

  useEffect(() => { queueMicrotask(refresh); }, [refresh]);

  async function handleEmptyTrash() {
    if (emptying || items.length === 0) return;
    setEmptyConfirmOpen(false);
    setEmptying(true);
    setError("");
    try {
      const result = await emptyTrash();
      setItems([]);
      setError(t("common:trash.purgedCount", { n: result.deleted }));
    } catch {
      setError(t("common:trash.emptyFailed"));
    } finally {
      setEmptying(false);
    }
  }

  return (
    <main className="min-h-screen animate-page-enter bg-background px-6 py-6 text-foreground sm:px-10 lg:px-16">
      <PageHeader
        title={t("common:trash.title")}
        back={{ href: ROUTES.library, label: t("common:trash.backLabel") }}
        actions={<ThemeToggle />}
        className="mx-auto mb-0 max-w-[960px]"
      />
      <div className="mx-auto max-w-[960px] pt-10">
        {loading ? (
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4" aria-busy="true" aria-label={t("common:trash.loadingAria")}>
            {Array.from({ length: 8 }).map((_, i) => (
              <div key={i} className="overflow-hidden rounded-xl border border-line">
                <div className="skeleton-shimmer aspect-square" />
                <div className="space-y-2 p-3">
                  <div className="skeleton-shimmer h-3 w-3/4 rounded-md" />
                  <div className="skeleton-shimmer h-3 w-1/2 rounded-md" />
                </div>
              </div>
            ))}
          </div>
        ) : error ? (
          <div className="flex flex-col items-center gap-3 py-20 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-full bg-error/10 text-error">
              <AlertTriangle size={22} />
            </div>
            <p className="text-base font-medium text-foreground">{t("common:trash.loadErrorTitle")}</p>
            <p className="max-w-sm text-sm text-muted">{error}</p>
            <div className="mt-2 flex items-center gap-2">
              <button onClick={refresh} className="rounded-full bg-accent px-5 py-2.5 text-sm font-medium text-white transition hover:brightness-110">{t("common:trash.retry")}</button>
              <Link href={ROUTES.library} className="rounded-full border border-line px-5 py-2.5 text-sm font-medium text-foreground transition-colors hover:bg-surface">{t("common:trash.backToLibrary")}</Link>
            </div>
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center py-20 gap-3 text-muted">
            <Trash2 size={40} strokeWidth={1.3} />
            <p className="text-lg font-medium">{t("common:trash.emptyTitle")}</p>
            <p className="text-sm max-w-sm text-center">{t("common:trash.emptyDesc")}</p>
          </div>
        ) : (
          <>
            <div className="mb-6 flex items-center justify-between">
              <p className="text-sm text-muted">{t("common:trash.summary", { n: items.length })}</p>
              <button
                onClick={() => setEmptyConfirmOpen(true)}
                disabled={emptying}
                className="inline-flex items-center gap-1.5 rounded-full bg-error px-4 py-2 text-sm font-medium text-white transition hover:brightness-110 disabled:opacity-50"
              >
                {emptying ? <LoaderCircle size={15} className="animate-spin" /> : <Trash2 size={15} />}
                {t("common:trash.emptyTrash")}
              </button>
            </div>
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4">
              {items.map((item) => (
                <TrashCard key={item.asset.id} item={item} onRestored={refresh} onDeleted={refresh} />
              ))}
            </div>
          </>
        )}
      </div>
      <Dialog
        open={emptyConfirmOpen}
        title={t("common:trash.emptyTrash")}
        message={t("common:trash.emptyTrashMessage", { n: items.length })}
        onConfirm={handleEmptyTrash}
        onCancel={() => setEmptyConfirmOpen(false)}
        variant="danger"
        confirmLabel={t("common:trash.emptyTrashConfirm")}
      />
    </main>
  );
}
