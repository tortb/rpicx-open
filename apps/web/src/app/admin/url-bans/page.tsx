"use client";

import { useState } from "react";
import { Ban, LoaderCircle, Plus, ShieldOff, Trash2, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Select } from "@/components/ui/select";
import { type Column } from "@/components/admin/DataTable";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { LogBrowser, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import {
  banUrlProjectPrefix,
  banUrlUser,
  createUrlBan,
  liftUrlBan,
  type UrlBanItem,
  type UrlBanPatternType,
  type UrlBanSource,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

// 封禁来源标签（Spec 17-1）：审核自动封禁与人工封禁在同一张表里，靠 source 区分。
const sourceLabels = (t: ReturnType<typeof useI18n>["t"]): Record<UrlBanSource, string> => ({
  auto_moderation: t("admin:urlBans.sourceAutoModeration"),
  manual_url: t("admin:urlBans.sourceManualURL"),
  manual_content: t("admin:urlBans.sourceManualContent"),
  user_report: t("admin:urlBans.sourceUserReport"),
});

const typeLabels = (t: ReturnType<typeof useI18n>["t"]): Record<UrlBanPatternType, string> => ({
  exact_path: t("admin:urlBans.typeExactPath"),
  object_key: t("admin:urlBans.typeObjectKey"),
  project_prefix: t("admin:urlBans.typeProjectPrefix"),
});

const fields = (t: ReturnType<typeof useI18n>["t"]): LogFilterField[] => [
  {
    kind: "select",
    key: "pattern_type",
    label: t("admin:urlBans.filterGranularity"),
    options: [
      { value: "exact_path", label: t("admin:urlBans.typeExactPath") },
      { value: "object_key", label: t("admin:urlBans.typeObjectKey") },
      { value: "project_prefix", label: t("admin:urlBans.typeProjectPrefix") },
    ],
  },
  {
    kind: "select",
    key: "status",
    label: t("admin:urlBans.colStatus"),
    options: [
      { value: "active", label: t("admin:urlBans.statusActive") },
      { value: "lifted", label: t("admin:urlBans.statusLifted") },
      { value: "expired", label: t("admin:urlBans.statusExpired") },
    ],
  },
  {
    kind: "select",
    key: "source",
    label: t("admin:urlBans.filterSource"),
    options: [
      { value: "auto_moderation", label: t("admin:urlBans.sourceAutoModeration") },
      { value: "manual_url", label: t("admin:urlBans.sourceManualURL") },
      { value: "manual_content", label: t("admin:urlBans.sourceManualContent") },
      { value: "user_report", label: t("admin:urlBans.sourceUserReport") },
    ],
  },
  { kind: "text", key: "pattern", label: t("admin:urlBans.filterTarget"), placeholder: t("admin:urlBans.filterTargetPlaceholder") },
];

const inputCls = "w-full rounded-md border border-line bg-surface-raised px-3 py-2 text-[13px] outline-none focus:border-accent";
const labelCls = "mb-1 block text-[12px] text-muted";

type BanStatus = "active" | "lifted" | "expired";

function statusOf(row: UrlBanItem): BanStatus {
  if (row.lifted_at) return "lifted";
  if (row.expires_at && new Date(row.expires_at).getTime() < Date.now()) return "expired";
  return "active";
}

const statusMeta = (t: ReturnType<typeof useI18n>["t"]): Record<BanStatus, { label: string; cls: string }> => ({
  active: { label: t("admin:urlBans.statusActive"), cls: "text-error" },
  lifted: { label: t("admin:urlBans.statusLifted"), cls: "text-muted" },
  expired: { label: t("admin:urlBans.statusExpired"), cls: "text-warning" },
});

/** datetime-local（无时区）→ RFC3339；空值返回 undefined */
function toRFC3339(local: string): string | undefined {
  if (!local.trim()) return undefined;
  const d = new Date(local);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

type BanForm = { pattern_type: UrlBanPatternType; pattern: string; reason: string; expiresAt: string };
const EMPTY_FORM: BanForm = { pattern_type: "object_key", pattern: "", reason: "", expiresAt: "" };

export default function AdminUrlBansPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  // 变更后自增，用于重挂载 LogBrowser 触发重新取数
  const [reloadKey, setReloadKey] = useState(0);

  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<BanForm>(EMPTY_FORM);
  const [createError, setCreateError] = useState<string | null>(null);

  const [bulkOpen, setBulkOpen] = useState(false);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulk, setBulk] = useState({ user_id: "", project_id: "", reason: "", mode: "user" as "user" | "project" });
  const [bulkError, setBulkError] = useState<string | null>(null);

  const [pendingLift, setPendingLift] = useState<UrlBanItem | null>(null);
  const [liftBusy, setLiftBusy] = useState(false);

  const submitCreate = async () => {
    if (!form.pattern.trim()) {
      setCreateError(t("admin:urlBans.errTargetRequired"));
      return;
    }
    if (!form.reason.trim()) {
      setCreateError(t("admin:urlBans.errReasonAudit"));
      return;
    }
    setCreating(true);
    setCreateError(null);
    try {
      await createUrlBan({
        pattern_type: form.pattern_type,
        pattern: form.pattern.trim(),
        reason: form.reason.trim(),
        ...(toRFC3339(form.expiresAt) ? { expires_at: toRFC3339(form.expiresAt) } : {}),
      });
      success(t("admin:urlBans.bannedToast", { pattern: form.pattern.trim() }));
      setCreateOpen(false);
      setForm(EMPTY_FORM);
      setReloadKey((k) => k + 1);
    } catch (e) {
      setCreateError((e as Error).message);
    } finally {
      setCreating(false);
    }
  };

  const submitBulk = async () => {
    if (!bulk.reason.trim()) {
      setBulkError(t("admin:urlBans.errBulkReason"));
      return;
    }
    setBulkBusy(true);
    setBulkError(null);
    try {
      if (bulk.mode === "user") {
        if (!bulk.user_id.trim()) {
          setBulkError(t("admin:urlBans.errUserId"));
          setBulkBusy(false);
          return;
        }
        const r = await banUrlUser({ user_id: bulk.user_id.trim(), reason: bulk.reason.trim() });
        success(t("admin:urlBans.bulkUserToast", { n: r.total ?? 0 }));
      } else {
        if (!bulk.project_id.trim()) {
          setBulkError(t("admin:urlBans.errProjectId"));
          setBulkBusy(false);
          return;
        }
        const row = await banUrlProjectPrefix({ project_id: bulk.project_id.trim(), reason: bulk.reason.trim() });
        success(t("admin:urlBans.bulkPrefixToast", { pattern: row.pattern }));
      }
      setBulkOpen(false);
      setBulk({ user_id: "", project_id: "", reason: "", mode: "user" });
      setReloadKey((k) => k + 1);
    } catch (e) {
      setBulkError((e as Error).message);
    } finally {
      setBulkBusy(false);
    }
  };

  const confirmLift = async () => {
    if (!pendingLift) return;
    setLiftBusy(true);
    try {
      await liftUrlBan(pendingLift.id);
      success(t("admin:urlBans.liftedToast", { pattern: pendingLift.pattern }));
      setPendingLift(null);
      setReloadKey((k) => k + 1);
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setLiftBusy(false);
    }
  };

  const columns: Column<UrlBanItem>[] = [
    {
      key: "pattern_type",
      header: t("admin:urlBans.colGranularity"),
      render: (r) => (
        <span className="whitespace-nowrap rounded bg-surface-raised px-1.5 py-0.5 text-[11px] text-muted">
          {typeLabels(t)[r.pattern_type] ?? r.pattern_type}
        </span>
      ),
    },
    {
      key: "pattern",
      header: t("admin:urlBans.colTarget"),
      render: (r) => (
        <span className="block max-w-[24rem] truncate font-mono text-[12px] text-foreground" title={r.pattern}>
          {r.pattern}
        </span>
      ),
    },
    {
      key: "source",
      header: t("admin:urlBans.colSource"),
      render: (r) => (
        <span
          data-testid={`ban-source-${r.source || "manual_url"}`}
          className={`whitespace-nowrap rounded px-1.5 py-0.5 text-[11px] ${
            r.source === "auto_moderation" ? "bg-error/10 text-error" : "bg-surface-raised text-muted"
          }`}
        >
          {sourceLabels(t)[r.source] ?? t("admin:urlBans.sourceManualURL")}
        </span>
      ),
    },
    { key: "reason", header: t("admin:urlBans.colReason"), render: (r) => (
      <span className="block max-w-[20rem] text-[12px]" title={r.reason}>{r.reason || "-"}</span>
    ) },
    {
      key: "banned_by",
      header: t("admin:urlBans.colOperator"),
      render: (r) => (
        <span className="font-mono text-[11px] text-muted">{r.banned_by === "system" ? "system" : r.banned_by ? r.banned_by.slice(0, 8) : "-"}</span>
      ),
    },
    { key: "banned_at", header: t("admin:urlBans.colBannedAt"), render: (r) => <TimeCell value={r.banned_at} /> },
    {
      key: "status",
      header: t("admin:urlBans.colStatus"),
      render: (r) => {
        const meta = statusMeta(t)[statusOf(r)];
        return (
          <div className="whitespace-nowrap">
            <span className={`text-[12px] ${meta.cls}`}>{meta.label}</span>
            {r.expires_at && statusOf(r) === "active" && (
              <span className="ml-1 text-[11px] text-muted">{t("admin:urlBans.expiresUntil", { date: new Date(r.expires_at).toLocaleString() })}</span>
            )}
          </div>
        );
      },
    },
    {
      key: "actions",
      header: t("admin:urlBans.colActions"),
      render: (r) =>
        statusOf(r) === "active" ? (
          <button
            type="button"
            onClick={() => setPendingLift(r)}
            title={t("admin:urlBans.btnLift")}
            className="rounded-lg p-1.5 text-muted transition hover:bg-error/10 hover:text-error"
          >
            <Trash2 size={15} />
          </button>
        ) : (
          <span className="text-[11px] text-muted">-</span>
        ),
    },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:urlBans.title")}
        description={t("admin:urlBans.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:urlBans.title") }]}
        actions={
          <div className="flex items-center gap-2">
            <button
              onClick={() => { setBulkError(null); setBulkOpen(true); }}
              className="inline-flex items-center gap-1.5 rounded-lg border border-line px-3 py-1.5 text-[13px] text-muted transition hover:text-foreground"
            >
              <Ban size={15} /> {t("admin:urlBans.bulkTitle")}
            </button>
            <button
              onClick={() => { setForm(EMPTY_FORM); setCreateError(null); setCreateOpen(true); }}
              className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-3 py-1.5 text-[13px] font-medium text-white transition hover:opacity-90"
            >
              <Plus size={15} /> {t("admin:urlBans.createTitle")}
            </button>
          </div>
        }
      />

      <p className="mb-4 flex items-start gap-2 rounded-2xl border border-line bg-surface px-4 py-3 text-[12px] leading-relaxed text-muted">
        <ShieldOff size={15} className="mt-0.5 shrink-0 text-warning" />
        <span>
          {t("admin:urlBans.gateHint")}
        </span>
      </p>

      <LogBrowser<UrlBanItem>
        key={reloadKey}
        endpoint="/admin/url-bans"
        fields={fields(t)}
        columns={columns}
        defaultDays={3650}
        emptyTitle={t("admin:urlBans.emptyTitle")}
        emptyDescription={t("admin:urlBans.emptyDesc")}
      />

      {/* 新增封禁 */}
      {createOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/40" onClick={() => setCreateOpen(false)} />
          <div className="relative w-full max-w-md rounded-xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-[15px] font-semibold">{t("admin:urlBans.createTitle")}</h3>
              <button onClick={() => setCreateOpen(false)} className="rounded-lg p-1 text-muted transition hover:text-foreground">
                <X size={16} />
              </button>
            </div>
            <div className="space-y-3">
              <div>
                <label className={labelCls}>{t("admin:urlBans.filterGranularity")}</label>
                <Select
                  value={form.pattern_type}
                  onChange={(v) => setForm({ ...form, pattern_type: v as UrlBanPatternType })}
                  options={[
                    { value: "object_key", label: t("admin:urlBans.optObjectKeyFull") },
                    { value: "exact_path", label: t("admin:urlBans.optExactPathFull") },
                    { value: "project_prefix", label: t("admin:urlBans.optProjectPrefixFull") },
                  ]}
                />
              </div>
              <div>
                <label className={labelCls}>{t("admin:urlBans.colTarget")}</label>
                <input
                  value={form.pattern}
                  onChange={(e) => setForm({ ...form, pattern: e.target.value })}
                  placeholder={form.pattern_type === "project_prefix" ? t("admin:urlBans.targetPlaceholderPrefix") : t("admin:urlBans.targetPlaceholderDefault")}
                  className={`${inputCls} font-mono`}
                />
                {form.pattern_type === "project_prefix" && (
                  <p className="mt-1 text-[11px] text-muted">{t("admin:urlBans.hintSlugPrefix")}</p>
                )}
              </div>
              <div>
                <label className={labelCls}>{t("admin:urlBans.reasonLabelCreate")}</label>
                <textarea
                  value={form.reason}
                  onChange={(e) => setForm({ ...form, reason: e.target.value })}
                  rows={3}
                  placeholder={t("admin:urlBans.reasonPlaceholderCreate")}
                  className={inputCls}
                />
              </div>
              <div>
                <label className={labelCls}>{t("admin:urlBans.expiresLabel")}</label>
                <input
                  type="datetime-local"
                  value={form.expiresAt}
                  onChange={(e) => setForm({ ...form, expiresAt: e.target.value })}
                  className={inputCls}
                />
              </div>
              {createError && <ErrorBar message={createError} />}
              <div className="flex justify-end gap-2 pt-1">
                <button onClick={() => setCreateOpen(false)} className="rounded-lg px-3 py-1.5 text-[13px] text-muted transition hover:bg-surface">
                  {t("common.cancel")}
                </button>
                <button
                  onClick={() => void submitCreate()}
                  disabled={creating}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-3 py-1.5 text-[13px] font-medium text-white transition hover:opacity-90 disabled:opacity-50"
                >
                  {creating ? <LoaderCircle size={14} className="animate-spin" /> : null} {t("admin:urlBans.btnConfirmBan")}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* 批量封禁 */}
      {bulkOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/40" onClick={() => setBulkOpen(false)} />
          <div className="relative w-full max-w-md rounded-xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-[15px] font-semibold">{t("admin:urlBans.bulkTitle")}</h3>
              <button onClick={() => setBulkOpen(false)} className="rounded-lg p-1 text-muted transition hover:text-foreground">
                <X size={16} />
              </button>
            </div>
            <div className="mb-3 flex gap-2">
              {([["user", t("admin:urlBans.modeUser")], ["project", t("admin:urlBans.modeProject")]] as const).map(([mode, label]) => (
                <button
                  key={mode}
                  onClick={() => setBulk({ ...bulk, mode })}
                  className={`rounded-full px-3 py-1.5 text-[13px] transition ${bulk.mode === mode ? "bg-accent text-white" : "bg-surface text-muted hover:text-foreground"}`}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="space-y-3">
              {bulk.mode === "user" ? (
                <div>
                  <label className={labelCls}>{t("admin:urlBans.bulkUserLabel")}</label>
                  <input
                    value={bulk.user_id}
                    onChange={(e) => setBulk({ ...bulk, user_id: e.target.value })}
                    placeholder="uuid"
                    className={`${inputCls} font-mono`}
                  />
                </div>
              ) : (
                <div>
                  <label className={labelCls}>{t("admin:urlBans.bulkProjectLabel")}</label>
                  <input
                    value={bulk.project_id}
                    onChange={(e) => setBulk({ ...bulk, project_id: e.target.value })}
                    placeholder="uuid"
                    className={`${inputCls} font-mono`}
                  />
                </div>
              )}
              <div>
                <label className={labelCls}>{t("admin:urlBans.reasonLabelBulk")}</label>
                <textarea
                  value={bulk.reason}
                  onChange={(e) => setBulk({ ...bulk, reason: e.target.value })}
                  rows={3}
                  placeholder={t("admin:urlBans.reasonPlaceholderBulk")}
                  className={inputCls}
                />
              </div>
              {bulkError && <ErrorBar message={bulkError} />}
              <p className="text-[11px] leading-relaxed text-muted">
                {t("admin:urlBans.bulkHint")}
              </p>
              <div className="flex justify-end gap-2 pt-1">
                <button onClick={() => setBulkOpen(false)} className="rounded-lg px-3 py-1.5 text-[13px] text-muted transition hover:bg-surface">
                  {t("common.cancel")}
                </button>
                <button
                  onClick={() => void submitBulk()}
                  disabled={bulkBusy}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-3 py-1.5 text-[13px] font-medium text-white transition hover:opacity-90 disabled:opacity-50"
                >
                  {bulkBusy ? <LoaderCircle size={14} className="animate-spin" /> : null} {t("admin:urlBans.btnConfirmBan")}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={pendingLift !== null}
        title={t("admin:urlBans.btnLift")}
        busy={liftBusy}
        description={pendingLift ? t("admin:urlBans.liftDesc", { pattern: pendingLift.pattern }) : null}
        confirmText={t("admin:urlBans.btnLiftConfirm")}
        cancelText={t("common.cancel")}
        onConfirm={() => void confirmLift()}
        onCancel={() => setPendingLift(null)}
      />
    </div>
  );
}
