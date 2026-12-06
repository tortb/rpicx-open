"use client";

import { useEffect, useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import {
  fetchWebhookConfigs,
  saveWebhookConfig,
  deleteWebhookConfig,
  type WebhookConfigItem,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

const inputCls =
  "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";

export default function AdminWebhooksPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<WebhookConfigItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({ name: "", url: "", secret: "" });
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setConfigs((await fetchWebhookConfigs()).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  async function reload() {
    setLoading(true);
    setError(null);
    try {
      setConfigs((await fetchWebhookConfigs()).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const save = async () => {
    if (!form.name || !form.url) return;
    setBusy(true);
    try {
      await saveWebhookConfig(form);
      setForm({ name: "", url: "", secret: "" });
      success(t("admin:hooks.saved"));
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteWebhookConfig(pendingDelete);
      success(t("admin:hooks.deleted"));
      setPendingDelete(null);
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pendingName = configs.find((c) => c.id === pendingDelete)?.name;

  return (
    <div>
      <PageHeader
        title="Webhook"
        description={t("admin:hooks.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.webhooks") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={reload} />
        </div>
      )}

      <div className="grid gap-3 rounded-2xl border border-line bg-surface-raised p-5 sm:grid-cols-3">
        <input
          value={form.name}
          onChange={(e) => setForm({ ...form, name: e.target.value })}
          placeholder={t("admin:hooks.namePlaceholder")}
          className={inputCls}
        />
        <input
          value={form.url}
          onChange={(e) => setForm({ ...form, url: e.target.value })}
          placeholder="https://..."
          className={inputCls}
        />
        <input
          value={form.secret}
          onChange={(e) => setForm({ ...form, secret: e.target.value })}
          type="password"
          placeholder={t("admin:hooks.secretPlaceholder")}
          className={inputCls}
        />
        <button
          onClick={save}
          disabled={busy}
          className="col-span-3 inline-flex w-fit items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
        >
          <Plus size={16} /> {t("admin:hooks.save")}
        </button>
      </div>

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-16 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:hooks.emptyTitle")} description={t("admin:hooks.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div
              key={c.id}
              className="flex items-center justify-between rounded-2xl border border-line bg-surface-raised p-4"
            >
              <div className="min-w-0">
                <span className="font-semibold text-sm">{c.name}</span>
                <span className="ml-2 truncate text-xs text-muted">
                  {c.url} {c.enabled ? t("admin:hooks.enabled") : t("admin:hooks.disabled")}
                </span>
              </div>
              <button
                onClick={() => setPendingDelete(c.id)}
                className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
                title={t("common.delete")}
              >
                <Trash2 size={15} />
              </button>
            </div>
          ))
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        title={t("admin:hooks.deleteTitle")}
        description={pendingName ? t("admin:hooks.deleteDesc", { name: pendingName }) : null}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
