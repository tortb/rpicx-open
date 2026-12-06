"use client";

import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { fetchLogs, type ProjectLog } from "@/lib/console-api";
import { useI18n } from "@/lib/i18n/provider";

export default function ProjectLogsPage({ params }: { params: Promise<{ id: string }> }) {
  const { t } = useI18n();
  const [id, setId] = useState<string | null>(null);
  const [logs, setLogs] = useState<ProjectLog[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [reloadKey, setReloadKey] = useState(0);
  const pageSize = 50;

  useEffect(() => { params.then((p) => setId(p.id)); }, [params]);

  useEffect(() => {
    if (!id) return;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const result = await fetchLogs(id, { limit: pageSize, offset: page * pageSize });
        setLogs(result.items);
        setTotal(result.total);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, [id, page, reloadKey]);

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div>
      <div className="mb-4 flex items-center justify-between">
        <p className="text-xs text-muted">{t("projects:logs.recordCount", { total })}</p>
        <button onClick={() => { setPage(0); setReloadKey((k) => k + 1); }} className="rounded-lg p-2 text-muted transition hover:bg-surface-raised" title={t("projects:shared.refresh")}>
          <RefreshCw size={15} />
        </button>
      </div>
      {error && <div className="mb-4"><ErrorBar message={error} onRetry={() => setReloadKey((k) => k + 1)} /></div>}

      {loading ? (
        <div className="space-y-3">{Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-12 w-full rounded-2xl" />)}</div>
      ) : logs.length === 0 ? (
        <EmptyState title={t("projects:logs.emptyTitle")} description={t("projects:logs.emptyDesc")} />
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-line bg-surface-raised">
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-line text-[11px] text-muted">
                <th className="px-4 py-3 font-medium">{t("projects:logs.colTime")}</th>
                <th className="px-4 py-3 font-medium">{t("projects:logs.colAction")}</th>
                <th className="px-4 py-3 font-medium">{t("projects:logs.colResource")}</th>
                <th className="px-4 py-3 font-medium">{t("projects:logs.colResult")}</th>
                <th className="px-4 py-3 font-medium">IP</th>
              </tr>
            </thead>
            <tbody>
              {logs.map((log) => (
                <tr key={log.id} className="border-b border-line/50">
                  <td className="px-4 py-3 text-muted text-xs whitespace-nowrap">{new Date(log.created_at).toLocaleString()}</td>
                  <td className="px-4 py-3 font-medium text-xs">{log.action}</td>
                  <td className="px-4 py-3 text-muted text-xs">{log.resource}{log.error ? ` · ${log.error}` : ""}</td>
                  <td className="px-4 py-3">
                    <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                      log.result === "success" ? "bg-green-500/10 text-green-600" : "bg-red-500/10 text-red-600"}`}>
                      {log.result}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-muted text-xs whitespace-nowrap">{log.ip_address}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {total > pageSize && (
        <div className="mt-4 flex items-center justify-center gap-3 text-sm">
          <button disabled={page === 0} onClick={() => setPage((p) => p - 1)}
            className="rounded-lg border border-line px-3 py-1.5 transition hover:bg-surface-raised disabled:opacity-40">{t("projects:logs.prevPage")}</button>
          <span className="text-muted text-xs">{page + 1} / {totalPages}</span>
          <button disabled={page + 1 >= totalPages} onClick={() => setPage((p) => p + 1)}
            className="rounded-lg border border-line px-3 py-1.5 transition hover:bg-surface-raised disabled:opacity-40">{t("projects:logs.nextPage")}</button>
        </div>
      )}
    </div>
  );
}
