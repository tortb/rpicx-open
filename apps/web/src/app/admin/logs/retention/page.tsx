"use client";

import { useCallback, useEffect, useState } from "react";
import { PageHeader } from "@/components/page-header";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { EmptyState } from "@/components/admin/EmptyState";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";
import {
  fetchLogArchiveJobs,
  fetchLogRetention,
  updateLogRetention,
  type LogArchiveJob,
  type LogRetentionPolicy,
} from "@/lib/admin-api";

type Translate = ReturnType<typeof useI18n>["t"];

// log_table 与 status 都是后端下发的枚举值：未登记的键原样显示枚举本身，绝不把 i18n 键名丢给用户。
const tableLabels = (t: Translate): Record<string, string> => ({
  violation_logs: t("admin:logsRetention.tableViolations"),
  user_action_logs: t("admin:logsRetention.tableUserActions"),
  api_access_logs: t("admin:logsRetention.tableApiAccess"),
  admin_access_logs: t("admin:logsRetention.tableAdminAccess"),
  audit_logs: t("admin:logsRetention.tableAudit"),
});

const statusLabels = (t: Translate): Record<string, string> => ({
  pending: t("admin:logsRetention.statusPending"),
  uploaded: t("admin:logsRetention.statusUploaded"),
  verified: t("admin:logsRetention.statusVerified"),
  purged: t("admin:logsRetention.statusPurged"),
  pruned: t("admin:logsRetention.statusPruned"),
  failed: t("admin:logsRetention.statusFailed"),
});

export default function AdminLogRetentionPage() {
  const { t } = useI18n();
  const [policies, setPolicies] = useState<LogRetentionPolicy[]>([]);
  const [jobs, setJobs] = useState<LogArchiveJob[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [retention, archive] = await Promise.all([
        fetchLogRetention(),
        fetchLogArchiveJobs({ limit: 20 }),
      ]);
      setPolicies(retention.items ?? []);
      setJobs(archive.items ?? []);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // 首帧取数放到微任务里，避免在 effect 同步 setState 触发级联渲染（与本仓其它页面一致）
    queueMicrotask(() => void load());
  }, [load]);

  const save = async (policy: LogRetentionPolicy) => {
    setSaving(policy.log_table);
    setError(null);
    try {
      const updated = await updateLogRetention({
        log_table: policy.log_table,
        online_days: policy.online_days,
        backup_days: policy.backup_days,
        archive_enabled: policy.archive_enabled,
        note: policy.note,
      });
      setPolicies((prev) => prev.map((p) => (p.log_table === updated.log_table ? updated : p)));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(null);
    }
  };

  const patch = (table: string, changes: Partial<LogRetentionPolicy>) =>
    setPolicies((prev) => prev.map((p) => (p.log_table === table ? { ...p, ...changes } : p)));

  const TABLE_LABELS = tableLabels(t);
  const STATUS_LABELS = statusLabels(t);

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("admin:logsRetention.title")}
        description={t("admin:logsRetention.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:logsRetention.title") }]}
      />
      {error && <ErrorBar message={error} onRetry={load} />}

      <section className="flex flex-col gap-3">
        <h2 className="text-sm font-medium">{t("admin:logsRetention.policiesTitle")}</h2>
        {loading && <p className="text-xs text-muted">{t("common.loading")}</p>}
        {!loading && policies.length === 0 && (
          <EmptyState title={t("admin:logsRetention.emptyPoliciesTitle")} description={t("admin:logsRetention.emptyPoliciesDesc")} />
        )}
        {!loading && policies.length > 0 && (
          <div className="overflow-x-auto rounded border border-line">
            <table className="w-full text-xs">
              <thead className="bg-surface text-muted">
                <tr>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.colLogType")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.colOnlineDays")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.colBackupDays")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.colArchive")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.colNote")}</th>
                  <th className="px-3 py-2 text-right">{t("admin:logsRetention.colActions")}</th>
                </tr>
              </thead>
              <tbody>
                {policies.map((policy) => (
                  <tr key={policy.log_table} className="border-t border-line">
                    <td className="px-3 py-2">{TABLE_LABELS[policy.log_table] ?? policy.log_table}</td>
                    <td className="px-3 py-2">
                      <input
                        type="number"
                        min={180}
                        className="w-24 rounded border border-line bg-transparent px-2 py-1"
                        value={policy.online_days}
                        onChange={(e) => patch(policy.log_table, { online_days: Number(e.target.value) })}
                      />
                    </td>
                    <td className="px-3 py-2">
                      <input
                        type="number"
                        min={180}
                        className="w-24 rounded border border-line bg-transparent px-2 py-1"
                        value={policy.backup_days}
                        onChange={(e) => patch(policy.log_table, { backup_days: Number(e.target.value) })}
                      />
                    </td>
                    <td className="px-3 py-2">
                      <input
                        type="checkbox"
                        checked={policy.archive_enabled}
                        onChange={(e) => patch(policy.log_table, { archive_enabled: e.target.checked })}
                      />
                    </td>
                    <td className="px-3 py-2 text-muted">{policy.note}</td>
                    <td className="px-3 py-2 text-right">
                      <button
                        type="button"
                        className="rounded border border-line px-2 py-1 disabled:opacity-40"
                        disabled={saving === policy.log_table}
                        onClick={() => void save(policy)}
                      >
                        {saving === policy.log_table ? t("admin:logsRetention.saving") : t("common.save")}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="text-sm font-medium">{t("admin:logsRetention.jobsTitle")}</h2>
        <p className="text-xs text-muted">
          {t("admin:logsRetention.jobsHint")}
        </p>
        {jobs.length === 0 && !loading ? (
          <EmptyState title={t("admin:logsRetention.emptyJobsTitle")} description={t("admin:logsRetention.emptyJobsDesc")} />
        ) : (
          <div className="overflow-x-auto rounded border border-line">
            <table className="w-full text-xs">
              <thead className="bg-surface text-muted">
                <tr>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColTime")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColLog")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColWindow")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColRows")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColObject")}</th>
                  <th className="px-3 py-2 text-left">{t("admin:logsRetention.jobColStatus")}</th>
                </tr>
              </thead>
              <tbody>
                {jobs.map((job) => (
                  <tr key={job.id} className="border-t border-line">
                    <td className="whitespace-nowrap px-3 py-2 text-muted">{new Date(job.created_at).toLocaleString()}</td>
                    <td className="px-3 py-2">{TABLE_LABELS[job.log_table] ?? job.log_table}</td>
                    <td className="whitespace-nowrap px-3 py-2 text-muted">
                      {new Date(job.period_start).toLocaleDateString()} ~ {new Date(job.period_end).toLocaleDateString()}
                    </td>
                    <td className="px-3 py-2">{job.row_count}</td>
                    <td className="px-3 py-2">
                      <span className="block max-w-[18rem] truncate font-mono" title={job.object_key}>
                        {job.object_key || "-"}
                      </span>
                    </td>
                    <td className="px-3 py-2">
                      <span className={job.status === "failed" ? "text-danger" : ""} title={job.error}>
                        {STATUS_LABELS[job.status] ?? job.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
