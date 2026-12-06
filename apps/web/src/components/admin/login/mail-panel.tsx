"use client";

import { useEffect, useState } from "react";
import { Plus, Send, Trash2 } from "lucide-react";
import Dialog from "@/components/dialog";
import { PageHeader } from "@/components/page-header";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import {
  fetchMailConfigs,
  saveMailConfig,
  testMailConfig,
  deleteMailConfig,
  type MailConfigItem,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

const inputCls =
  "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";

export function MailConfigPanel() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<MailConfigItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({ provider: "", host: "", port: 587, username: "", password: "", from_address: "", enabled: true });
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [testTargetId, setTestTargetId] = useState<string | null>(null);
  const [testEmail, setTestEmail] = useState("");
  const [busy, setBusy] = useState(false);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      setConfigs((await fetchMailConfigs()).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setConfigs((await fetchMailConfigs()).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  const save = async () => {
    if (!form.host) return;
    setBusy(true);
    try {
      await saveMailConfig({ ...form, provider: form.provider || form.host });
      setForm({ provider: "", host: "", port: 587, username: "", password: "", from_address: "", enabled: true });
      success(t("admin:mailConfig.doneSaved"));
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const testSend = async (id: string, email: string) => {
    setTestTargetId(null);
    try {
      await testMailConfig(id, email);
      success(t("admin:mailConfig.doneTestSent"));
    } catch (e) {
      toastError((e as Error).message);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteMailConfig(pendingDelete);
      success(t("admin:mailConfig.doneDeleted"));
      setPendingDelete(null);
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pendingName = configs.find((c) => c.id === pendingDelete)?.provider;

  return (
    <div>
      <PageHeader
        title={t("admin:mailConfig.title")}
        description={t("admin:mailConfig.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:mailConfig.title") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={load} />
        </div>
      )}

      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-3 text-sm font-semibold">{t("admin:mailConfig.formCreateTitle")}</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <input value={form.provider} onChange={(e) => setForm({ ...form, provider: e.target.value })} placeholder={t("admin:mailConfig.namePlaceholder")} className={inputCls} />
          <input value={form.host} onChange={(e) => setForm({ ...form, host: e.target.value })} placeholder="SMTP Host" className={inputCls} />
          <input
            type="number"
            value={form.port}
            onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
            placeholder={t("admin:mailConfig.portPlaceholder")}
            className={inputCls}
          />
          <input value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} placeholder={t("admin:mailConfig.usernamePlaceholder")} className={inputCls} />
          <input
            type="password"
            value={form.password}
            onChange={(e) => setForm({ ...form, password: e.target.value })}
            placeholder={t("admin:mailConfig.passwordPlaceholder")}
            className={inputCls}
          />
          <input value={form.from_address} onChange={(e) => setForm({ ...form, from_address: e.target.value })} placeholder={t("admin:mailConfig.fromPlaceholder")} className={inputCls} />
        </div>
        <label className="mt-3 flex items-center gap-2.5 text-sm text-muted cursor-pointer select-none">
          <button
            type="button"
            role="switch"
            aria-checked={form.enabled}
            disabled={busy}
            onClick={() => setForm({ ...form, enabled: !form.enabled })}
            className={`relative inline-flex h-6 w-11 cursor-pointer items-center rounded-full transition-colors focus:outline-none disabled:opacity-40 ${form.enabled ? "bg-accent" : "bg-line"}`}
          >
            <span className={`inline-block h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${form.enabled ? "translate-x-6" : "translate-x-1"}`} />
          </button>
          <span>{t("admin:mailConfig.enabledLabel")}</span>
        </label>
        <button
          onClick={save}
          disabled={busy}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
        >
          <Plus size={16} /> {t("common.save")}
        </button>
      </div>

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-16 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:mailConfig.emptyTitle")} description={t("admin:mailConfig.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div key={c.id} className="flex items-center justify-between rounded-2xl border border-line bg-surface-raised p-4">
              <div className="min-w-0">
                <span className="font-semibold text-sm">{c.provider}</span>
                <span className="ml-2 truncate text-xs text-muted">
                  {c.host}:{c.port} ({c.from_address})
                </span>
              </div>
              <div className="flex shrink-0 gap-1.5">
                <button
                  onClick={() => { setTestTargetId(c.id); setTestEmail(""); }}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent-soft hover:text-accent"
                  title={t("admin:mailConfig.btnTest")}
                >
                  <Send size={15} />
                </button>
                <button
                  onClick={() => setPendingDelete(c.id)}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
                  title={t("common.delete")}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            </div>
          ))
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        title={t("admin:mailConfig.deleteTitle")}
        description={pendingName ? t("admin:mailConfig.deleteDesc", { name: pendingName }) : null}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />

      <Dialog
        open={testTargetId !== null}
        title={t("admin:mailConfig.testTitle")}
        message={t("admin:mailConfig.testMsg")}
        confirmLabel={t("admin:mailConfig.btnSend")}
        onConfirm={() => testTargetId && testEmail.trim() && testSend(testTargetId, testEmail.trim())}
        onCancel={() => setTestTargetId(null)}
      >
        <input
          type="email"
          value={testEmail}
          onChange={(e) => setTestEmail(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && testTargetId && testEmail.trim()) testSend(testTargetId, testEmail.trim()); }}
          placeholder="name@example.com"
          autoFocus
          className={`${inputCls} w-full`}
        />
      </Dialog>
    </div>
  );
}
