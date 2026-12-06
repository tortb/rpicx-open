"use client";

import { useCallback, useEffect, useState } from "react";
import { LoaderCircle, Plus, ShieldAlert, ShieldOff, Trash2, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { DataTable, type Column } from "@/components/admin/DataTable";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { LogBrowser, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import {
  createWafAllowlist,
  deleteWafAllowlist,
  fetchWafAllowlist,
  type WafAllowlistItem,
  type WafEventItem,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

type WafTab = "events" | "allowlist";

const tabs = (t: Translate): { key: WafTab; label: string }[] => [
  { key: "events", label: t("admin:waf.tabEvents") },
  { key: "allowlist", label: t("admin:waf.tabAllowlist") },
];

const fields = (t: Translate): LogFilterField[] => [
  { kind: "text", key: "source_ip", label: t("admin:waf.colSourceIp"), placeholder: t("admin:waf.phSourceIp") },
  { kind: "text", key: "rule_id", label: t("admin:waf.colRuleId"), placeholder: t("admin:waf.phRuleId") },
];

const actionLabels = (t: Translate): Record<string, string> => ({
  block: t("admin:waf.actionBlock"),
  deny: t("admin:waf.actionDeny"),
  allow: t("admin:waf.actionAllow"),
  log: t("admin:waf.actionLog"),
  redirect: t("admin:waf.actionRedirect"),
});

const inputCls = "w-full rounded-md border border-line bg-surface-raised px-3 py-2 text-[13px] outline-none focus:border-accent";
const labelCls = "mb-1 block text-[12px] text-muted";

/** 白名单表单：ip_cidr 允许直接填裸 IP，提交时补 /32；默认只豁免命中的那条规则 */
type AllowForm = { ip_cidr: string; reason: string; rule_id: string; whole: boolean; expiresAt: string };
const EMPTY_FORM: AllowForm = { ip_cidr: "", reason: "", rule_id: "", whole: false, expiresAt: "" };

function normalizeCidr(raw: string): string {
  const v = raw.trim();
  if (!v) return "";
  if (v.includes("/")) return v;
  // 裸 IPv6 含冒号，裸 IPv4 含点：都按单主机补 /32 与 /128
  return v.includes(":") ? `${v}/128` : `${v}/32`;
}

/** datetime-local（无时区）→ RFC3339，与 LogBrowser 的处理口径一致 */
function toRFC3339(local: string): string | undefined {
  if (!local.trim()) return undefined;
  const d = new Date(local);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

function expiryText(t: Translate, iso: string | null): { text: string; className: string } {
  if (!iso) return { text: t("admin:waf.expiryPermanent"), className: "text-muted" };
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return { text: "-", className: "text-muted" };
  if (d.getTime() < Date.now()) return { text: t("admin:waf.expiryExpired", { date: d.toLocaleString() }), className: "text-error" };
  return { text: d.toLocaleString(), className: "text-foreground" };
}

export default function AdminWafPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [tab, setTab] = useState<WafTab>("events");

  // 白名单
  const [items, setItems] = useState<WafAllowlistItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // 新增白名单（可从拦截日志某一行的「加白名单」带出预填值）
  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<AllowForm>(EMPTY_FORM);
  const [createError, setCreateError] = useState<string | null>(null);

  const [pendingDelete, setPendingDelete] = useState<WafAllowlistItem | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const r = await fetchWafAllowlist();
      setItems(r.items ?? []);
    } catch (e) {
      setError((e as Error).message);
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (tab !== "allowlist") return;
    queueMicrotask(() => void load());
  }, [tab, load]);

  const openCreate = (prefill?: Partial<AllowForm>) => {
    setForm({ ...EMPTY_FORM, ...prefill });
    setCreateError(null);
    setCreateOpen(true);
  };

  // 从拦截日志某一行加白：source_ip 补成 /32，并默认只豁免这一条命中的规则
  const whitelistFromEvent = (row: WafEventItem) => {
    if (!row.source_ip) {
      toastError(t("admin:waf.errNoSourceIp"));
      return;
    }
    const rule = row.rule_id
      ? (row.rule_group ? t("admin:waf.hitRuleWithGroup", { rule: row.rule_id, group: row.rule_group }) : t("admin:waf.hitRule", { rule: row.rule_id }))
      : t("admin:waf.hitRuleUnknown");
    openCreate({
      ip_cidr: normalizeCidr(row.source_ip),
      reason: `${t("admin:waf.whitelistReason", { rule })}${row.message ? ` · ${row.message}` : ""}`,
      rule_id: row.rule_id ?? "",
      whole: !row.rule_id,
    });
  };

  const submitCreate = async () => {
    const ip_cidr = normalizeCidr(form.ip_cidr);
    if (!ip_cidr) {
      setCreateError(t("admin:waf.errIpRequired"));
      return;
    }
    if (!form.reason.trim()) {
      setCreateError(t("admin:waf.errReasonRequired"));
      return;
    }
    setCreating(true);
    setCreateError(null);
    try {
      const expires_at = toRFC3339(form.expiresAt);
      const rule_id = form.whole ? "" : form.rule_id.trim();
      if (!form.whole && !rule_id) {
        setCreateError(t("admin:waf.errRuleOrWhole"));
        setCreating(false);
        return;
      }
      await createWafAllowlist({
        ip_cidr,
        reason: form.reason.trim(),
        ...(rule_id ? { rule_id } : {}),
        ...(expires_at ? { expires_at } : {}),
      });
      success(t("admin:waf.addedToast", { cidr: ip_cidr }) + (rule_id ? t("admin:waf.addedOnlyRule", { rule: rule_id }) : t("admin:waf.addedWhole")));
      setCreateOpen(false);
      setForm(EMPTY_FORM);
      setTab("allowlist");
      await load();
    } catch (e) {
      setCreateError((e as Error).message);
    } finally {
      setCreating(false);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setDeleteBusy(true);
    try {
      await deleteWafAllowlist(pendingDelete.id);
      success(t("admin:waf.removedToast", { cidr: pendingDelete.ip_cidr }));
      setPendingDelete(null);
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setDeleteBusy(false);
    }
  };

  const eventColumns: Column<WafEventItem>[] = [
    { key: "created_at", header: t("admin:waf.colTime"), render: (r) => <TimeCell value={r.created_at} /> },
    {
      key: "source_ip",
      header: t("admin:waf.colSourceIp"),
      render: (r) => (
        <div className="min-w-0">
          <span className="block max-w-[150px] truncate font-mono text-[12px]" title={r.source_ip ?? undefined}>
            {r.source_ip ?? "-"}
          </span>
          <button
            type="button"
            disabled={!r.source_ip}
            onClick={() => whitelistFromEvent(r)}
            title={r.source_ip ? t("admin:waf.btnWhitelistTitle", { ip: r.source_ip }) : t("admin:waf.noSourceIpTitle")}
            className="mt-1 inline-flex items-center gap-1 rounded-lg border border-line bg-surface-raised px-2 py-0.5 text-[11px] text-muted transition hover:text-accent disabled:opacity-40"
          >
            <ShieldOff size={11} /> {t("admin:waf.btnWhitelist")}
          </button>
        </div>
      ),
    },
    {
      key: "path",
      header: t("admin:waf.colRequest"),
      render: (r) => (
        <div className="min-w-0 max-w-[22rem]">
          <span className="flex items-center gap-1.5">
            <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[10px] text-accent">{r.method}</span>
            <span className="truncate font-mono text-[12px]" title={r.path}>
              {r.path}
            </span>
          </span>
          {r.query && (
            <span className="mt-0.5 block truncate font-mono text-[11px] text-muted" title={r.query}>
              ?{r.query}
            </span>
          )}
        </div>
      ),
    },
    {
      key: "rule_id",
      header: t("admin:waf.colHitRule"),
      render: (r) => (
        <div className="min-w-0">
          <span className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-[12px]">{r.rule_id || "-"}</span>
            {r.rule_group && <span className="rounded bg-surface-raised px-1.5 py-0.5 text-[10px] text-muted">{r.rule_group}</span>}
          </span>
          <span className="mt-0.5 block max-w-[20rem] truncate text-[11px] text-muted" title={r.message}>
            {r.message}
          </span>
        </div>
      ),
    },
    {
      key: "action",
      header: t("admin:waf.colAction"),
      render: (r) => (
        <span className={`text-[12px] ${r.action === "block" || r.action === "deny" ? "text-error" : "text-warning"}`}>
          {actionLabels(t)[r.action] ?? r.action}
          <span className="ml-1 text-muted">({r.status_code})</span>
        </span>
      ),
    },
    {
      key: "user_agent",
      header: "User-Agent",
      render: (r) => (
        <span className="block max-w-[14rem] truncate text-[11px] text-muted" title={r.user_agent}>
          {r.user_agent || "-"}
        </span>
      ),
    },
  ];

  const allowColumns: Column<WafAllowlistItem>[] = [
    { key: "ip_cidr", header: t("admin:waf.colIpCidr"), render: (r) => <span className="font-mono text-[12px]">{r.ip_cidr}</span> },
    {
      key: "rule_id",
      header: t("admin:waf.colScope"),
      render: (r) =>
        r.rule_id ? (
          <span className="font-mono text-[12px]">{t("admin:waf.onlyRule", { rule: r.rule_id })}</span>
        ) : (
          <span className="text-[12px] text-warning" title={t("admin:waf.wholeScopeTitle")}>
            {t("admin:waf.wholeRule")}
          </span>
        ),
    },
    { key: "reason", header: t("admin:waf.colReason"), render: (r) => <span className="block max-w-[22rem] text-[12px]" title={r.reason}>{r.reason}</span> },
    {
      key: "expires_at",
      header: t("admin:waf.colExpires"),
      render: (r) => {
        const e = expiryText(t, r.expires_at);
        return <span className={`whitespace-nowrap text-[12px] ${e.className}`}>{e.text}</span>;
      },
    },
    {
      key: "created_by",
      header: t("admin:waf.colCreator"),
      render: (r) => <span className="font-mono text-[11px] text-muted">{r.created_by ? r.created_by.slice(0, 8) : "-"}</span>,
    },
    { key: "created_at", header: t("admin:waf.colCreatedAt"), render: (r) => <TimeCell value={r.created_at} /> },
    {
      key: "actions",
      header: t("admin:waf.colActions"),
      render: (r) => (
        <button
          type="button"
          onClick={() => setPendingDelete(r)}
          title={t("admin:waf.btnRemoveTitle")}
          className="rounded-lg p-1.5 text-muted transition hover:bg-error/10 hover:text-error"
        >
          <Trash2 size={15} />
        </button>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:nav.sections.waf")}
        description={t("admin:waf.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.sections.waf") }]}
        actions={
          <button
            onClick={() => openCreate()}
            className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-3 py-1.5 text-[13px] font-medium text-white transition hover:opacity-90"
          >
            <Plus size={15} /> {t("admin:waf.btnCreate")}
          </button>
        }
      />

      {/* Tab 切换（pill 按钮组） */}
      <div className="mb-5 flex gap-2">
        {tabs(t).map((tb) => (
          <button
            key={tb.key}
            onClick={() => setTab(tb.key)}
            className={`rounded-full px-4 py-2 text-sm font-medium transition ${
              tab === tb.key ? "bg-accent text-white" : "bg-surface-raised text-muted hover:text-foreground"
            }`}
          >
            {tb.label}
            {tb.key === "allowlist" && items.length > 0 && (
              <span className="ml-1.5 text-[11px] opacity-80">{items.length}</span>
            )}
          </button>
        ))}
      </div>

      {tab === "events" && (
        <>
          <p className="mb-3 flex items-start gap-2 rounded-2xl border border-line bg-surface px-4 py-3 text-[12px] leading-relaxed text-muted">
            <ShieldAlert size={15} className="mt-0.5 shrink-0 text-warning" />
            <span>
              {t("admin:waf.eventsHint1")}
              <span className="text-foreground">{t("admin:waf.eventsHintLink")}</span>{t("admin:waf.eventsHint2")}
            </span>
          </p>
          <LogBrowser<WafEventItem>
            endpoint="/admin/waf/events"
            fields={fields(t)}
            columns={eventColumns}
            emptyTitle={t("admin:waf.emptyEventsTitle")}
            emptyDescription={t("admin:waf.emptyEventsDesc")}
          />
        </>
      )}

      {tab === "allowlist" && (
        <>
          {error && (
            <div className="mb-4">
              <ErrorBar message={error} onRetry={() => void load()} />
            </div>
          )}
          <DataTable
            columns={allowColumns}
            rows={items}
            rowKey={(r) => r.id}
            loading={loading}
            empty={{
              title: t("admin:waf.emptyAllowTitle"),
              description: t("admin:waf.emptyAllowDesc"),
            }}
            toolbar={<span className="text-xs text-muted">{t("admin:shared.totalRows", { n: items.length })}{t("admin:waf.allowCountSuffix")}</span>}
          />
        </>
      )}

      {/* 新增白名单弹窗 */}
      {createOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/40" onClick={() => setCreateOpen(false)} />
          <div className="relative w-full max-w-md rounded-xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-[15px] font-semibold">{t("admin:waf.createTitle")}</h3>
              <button onClick={() => setCreateOpen(false)} className="rounded-lg p-1 text-muted transition hover:text-foreground">
                <X size={16} />
              </button>
            </div>
            <div className="space-y-3">
              <div>
                <label className={labelCls}>{t("admin:waf.labelIpCidr")}</label>
                <input
                  value={form.ip_cidr}
                  onChange={(e) => setForm({ ...form, ip_cidr: e.target.value })}
                  placeholder={t("admin:waf.phIpCidr")}
                  className={`${inputCls} font-mono`}
                />
              </div>
              <div>
                <label className={labelCls}>{t("admin:waf.colScope")}</label>
                <input
                  value={form.rule_id}
                  onChange={(e) => setForm({ ...form, rule_id: e.target.value })}
                  disabled={form.whole}
                  placeholder={t("admin:waf.phRuleIdWithHint")}
                  className={`${inputCls} font-mono disabled:opacity-50`}
                />
                <label className="mt-2 flex items-center gap-2 text-[12px] text-muted">
                  <input
                    type="checkbox"
                    checked={form.whole}
                    onChange={(e) => setForm({ ...form, whole: e.target.checked })}
                    className="h-3.5 w-3.5"
                  />
                  {t("admin:waf.wholeLabel")}
                </label>
                {form.whole && (
                  <p className="mt-1 text-[11px] leading-relaxed text-warning">
                    {t("admin:waf.wholeHint")}
                  </p>
                )}
              </div>
              <div>
                <label className={labelCls}>{t("admin:waf.reasonLabel")}</label>
                <textarea
                  value={form.reason}
                  onChange={(e) => setForm({ ...form, reason: e.target.value })}
                  rows={3}
                  placeholder={t("admin:waf.reasonPlaceholder")}
                  className={inputCls}
                />
              </div>
              <div>
                <label className={labelCls}>{t("admin:waf.expiresLabel")}</label>
                <input
                  type="datetime-local"
                  value={form.expiresAt}
                  onChange={(e) => setForm({ ...form, expiresAt: e.target.value })}
                  className={inputCls}
                />
              </div>
              {createError && <ErrorBar message={createError} />}
              <p className="text-[11px] leading-relaxed text-muted">
                {t("admin:waf.dialogHint")}
              </p>
              <div className="flex justify-end gap-2 pt-1">
                <button onClick={() => setCreateOpen(false)} className="rounded-lg px-3 py-1.5 text-[13px] text-muted transition hover:bg-surface">
                  {t("common.cancel")}
                </button>
                <button
                  onClick={() => void submitCreate()}
                  disabled={creating}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-3 py-1.5 text-[13px] font-medium text-white transition hover:opacity-90 disabled:opacity-50"
                >
                  {creating ? <LoaderCircle size={14} className="animate-spin" /> : null} {t("admin:waf.btnConfirm")}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={pendingDelete !== null}
        title={t("admin:waf.removeTitle")}
        danger
        busy={deleteBusy}
        description={pendingDelete ? t("admin:waf.removeDesc", { cidr: pendingDelete.ip_cidr }) : null}
        confirmText={t("admin:waf.btnRemove")}
        onConfirm={() => void confirmDelete()}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
