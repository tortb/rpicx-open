"use client";

import { useEffect, useRef, useState } from "react";
import { Download, FileUp, RefreshCw } from "lucide-react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { useToast } from "@/components/admin/Toast";
import { createUpload, confirmUpload, fetchFiles, presignDownload, type ObjectInfo } from "@/lib/console-api";
import { describeStorageError } from "@/lib/upload-error";
import { useI18n } from "@/lib/i18n/provider";

function fmtBytes(n: number) {
  if (n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0, v = n;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(i > 0 ? 1 : 0)} ${units[i]}`;
}

export default function ProjectFilesPage({ params }: { params: Promise<{ id: string }> }) {
  const { success, error: toastError } = useToast();
  const { t } = useI18n();
  const [id, setId] = useState<string | null>(null);
  const [files, setFiles] = useState<ObjectInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => { params.then((p) => setId(p.id)); }, [params]);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    fetchFiles(id)
      .then((res) => { if (!cancelled) { setFiles(res.items); setError(null); } })
      .catch((e) => { if (!cancelled) setError((e as Error).message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [id, refreshKey]);

  const upload = async (file: File) => {
    if (!id) return;
    setUploading(true);
    try {
      const presigned = await createUpload(id, {
        filename: file.name,
        content_type: file.type || "application/octet-stream",
        size: file.size,
      });
      const headers = new Headers();
      if (presigned.headers) {
        for (const [k, v] of Object.entries(presigned.headers)) headers.set(k, v);
      }
      if (!headers.has("Content-Type")) headers.set("Content-Type", presigned.content_type);
      const response = await fetch(presigned.upload_url, { method: presigned.method || "PUT", headers, body: file });
      if (!response.ok) throw new Error(t("projects:projectFiles.directUploadFailed", { status: response.status }));
      await confirmUpload(id, presigned.upload_id);
      success(t("projects:projectFiles.uploadSuccess", { storage: "" }));
      setRefreshKey((key) => key + 1);
    } catch (e) {
      toastError(describeStorageError(e, t("projects:projectFiles.uploadFailed")));
    } finally {
      setUploading(false);
    }
  };

  const download = async (key: string) => {
    if (!id) return;
    try {
      const result = await presignDownload(id, key);
      window.open(result.url, "_blank", "noopener,noreferrer");
    } catch (e) {
      toastError((e as Error).message);
    }
  };

  if (!id) return <Skeleton className="h-40 w-full rounded-2xl" />;

  return (
    <div className="space-y-5">
      {error && <ErrorBar message={error} onRetry={() => window.location.reload()} />}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">{t("projects:projectFiles.title")}</h2>
        <div className="flex items-center gap-2">
          <button onClick={() => setRefreshKey((k) => k + 1)} className="inline-flex h-9 items-center gap-1.5 rounded-full border border-line px-3 text-xs">
            <RefreshCw size={14} /> {t("common:refresh")}
          </button>
          <button
            onClick={() => fileRef.current?.click()}
            disabled={uploading}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-accent px-4 text-xs font-semibold text-white disabled:opacity-60"
          >
            <FileUp size={14} /> {t("projects:projectFiles.upload")}
          </button>
          <input
            ref={fileRef}
            type="file"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void upload(file);
              e.target.value = "";
            }}
          />
        </div>
      </div>

      {loading ? (
        <Skeleton className="h-16 w-full rounded-2xl" />
      ) : files.length === 0 ? (
        <EmptyState title={t("projects:projectFiles.emptyTitle")} description={t("projects:projectFiles.emptyDesc")} />
      ) : (
        <div className="divide-y divide-line rounded-2xl border border-line bg-surface-raised">
          {files.map((file) => (
            <div key={file.key} className="flex items-center justify-between gap-3 px-4 py-3">
              <div className="min-w-0">
                <p className="truncate text-sm">{file.key.split("/").pop()}</p>
                <p className="text-[11px] text-muted">{fmtBytes(file.size)} · {file.content_type}</p>
              </div>
              <button onClick={() => void download(file.key)} className="inline-flex h-8 items-center gap-1 rounded-full border border-line px-3 text-xs">
                <Download size={13} /> {t("projects:projectFiles.download")}
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
