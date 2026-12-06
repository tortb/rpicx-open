"use client";

import { useEffect, useState } from "react";
import { Plus, Trash2, Wifi, Edit3, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import {
  fetchStorageConfigs,
  saveStorageConfig,
  testStorageConfig,
  deleteStorageConfig,
  type StorageConfig,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

const inputCls =
  "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";
const toggleCls =
  "relative inline-flex h-6 w-11 cursor-pointer items-center rounded-full transition-colors focus:outline-none disabled:opacity-40";

const emptyForm = {
  id: "",
  name: "",
  driver: "s3",
  endpoint: "",
  bucket: "",
  region: "",
  cdn_domain: "",
  access_key: "",
  secret_key: "",
  is_default: false,
  enabled: true,
};

export default function AdminStorageConfigsPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<StorageConfig[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setConfigs((await fetchStorageConfigs()).items);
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
      setConfigs((await fetchStorageConfigs()).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const startEdit = (c: StorageConfig) => {
    const creds = c.credentials || {};
    setForm({
      id: c.id,
      name: c.name,
      driver: c.driver,
      endpoint: c.endpoint,
      bucket: c.bucket,
      region: c.region,
      cdn_domain: c.cdn_domain || "",
      access_key: creds.access_key || "",
      secret_key: creds.secret_key || "",
      is_default: c.is_default,
      enabled: c.enabled,
    });
  };

  const resetForm = () => setForm(emptyForm);

  const save = async () => {
    if (!form.name) return;
    setBusy(true);
    try {
      await saveStorageConfig({
        id: form.id || undefined,
        name: form.name,
        driver: form.driver,
        endpoint: form.endpoint,
        bucket: form.bucket,
        region: form.region,
        cdn_domain: form.cdn_domain,
        is_default: form.is_default,
        enabled: form.enabled,
        credentials:
          form.driver === "cos"
            ? { secret_id: form.access_key, secret_key: form.secret_key }
            : { access_key: form.access_key, secret_key: form.secret_key },
      });
      success(t(form.id ? "admin:storageConfigs.updatedToast" : "admin:storageConfigs.createdToast"));
      resetForm();
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const testConn = async (id: string) => {
    try {
      await testStorageConfig(id);
      success(t("admin:storageConfigs.testOkToast"));
    } catch (e) {
      toastError((e as Error).message);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteStorageConfig(pendingDelete);
      success(t("admin:storageConfigs.deletedToast"));
      setPendingDelete(null);
      if (form.id === pendingDelete) resetForm();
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
        title={t("admin:nav.items.storageConfigs")}
        description={t("admin:storageConfigs.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.storageConfigs") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={reload} />
        </div>
      )}

      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-sm font-semibold">{t(form.id ? "admin:storageConfigs.editTitle" : "admin:storageConfigs.createTitle")}</h2>
          {form.id && (
            <button onClick={resetForm} className="rounded-lg p-1 text-muted hover:text-foreground" title={t("admin:storageConfigs.cancelEditTitle")} aria-label={t("admin:storageConfigs.cancelEditAria")}>
              <X size={16} />
            </button>
          )}
        </div>
        <div className="grid gap-3 sm:grid-cols-3">
          <input
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
            placeholder={t("admin:storageConfigs.namePlaceholder")}
            className={inputCls}
          />
          <Select
            value={form.driver}
            onChange={(v) => setForm({ ...form, driver: v })}
            options={[
              { value: "s3", label: "S3" },
              { value: "oss", label: "OSS" },
              { value: "cos", label: "COS" },
              { value: "local", label: t("admin:storageConfigs.driverLocal") },
            ]}
          />
          <input
            value={form.endpoint}
            onChange={(e) => setForm({ ...form, endpoint: e.target.value })}
            placeholder={form.driver === "oss" ? t("admin:storageConfigs.endpointPlaceholderOss") : "Endpoint"}
            className={inputCls}
          />
          <input
            value={form.bucket}
            onChange={(e) => setForm({ ...form, bucket: e.target.value })}
            placeholder="Bucket"
            className={inputCls}
          />
          <input
            value={form.region}
            onChange={(e) => setForm({ ...form, region: e.target.value })}
            placeholder="Region"
            className={inputCls}
          />
          <input
            value={form.cdn_domain}
            onChange={(e) => setForm({ ...form, cdn_domain: e.target.value })}
            placeholder={t("admin:storageConfigs.cdnPlaceholder")}
            className={inputCls}
          />
        </div>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <input
            value={form.access_key}
            onChange={(e) => setForm({ ...form, access_key: e.target.value })}
            placeholder="Access Key"
            className={inputCls}
          />
          <input
            value={form.secret_key}
            onChange={(e) => setForm({ ...form, secret_key: e.target.value })}
            type="password"
            placeholder="Secret Key"
            className={inputCls}
          />
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-6">
          <label className="flex items-center gap-2.5 text-sm text-muted cursor-pointer select-none">
            <button
              type="button"
              role="switch"
              aria-checked={form.enabled}
              disabled={busy}
              onClick={() => setForm({ ...form, enabled: !form.enabled })}
              className={`${toggleCls} ${form.enabled ? "bg-accent" : "bg-line"}`}
            >
              <span className={`inline-block h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${form.enabled ? "translate-x-6" : "translate-x-1"}`} />
            </button>
            <span>{t("admin:storageConfigs.enabledLabel")}</span>
          </label>
          <label className="flex items-center gap-2.5 text-sm text-muted cursor-pointer select-none">
            <button
              type="button"
              role="switch"
              aria-checked={form.is_default}
              disabled={busy}
              onClick={() => setForm({ ...form, is_default: !form.is_default })}
              className={`${toggleCls} ${form.is_default ? "bg-accent" : "bg-line"}`}
            >
              <span className={`inline-block h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${form.is_default ? "translate-x-6" : "translate-x-1"}`} />
            </button>
            <span>{t("admin:storageConfigs.defaultLabel")}</span>
          </label>
        </div>
        <button
          onClick={save}
          disabled={busy}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
        >
          <Plus size={16} /> {t(form.id ? "admin:storageConfigs.update" : "common.save")}
        </button>
      </div>

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-16 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:storageConfigs.emptyTitle")} description={t("admin:storageConfigs.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div
              key={c.id}
              className={`flex items-center justify-between rounded-2xl border p-4 transition ${form.id === c.id ? "border-accent bg-accent-soft/30" : "border-line bg-surface-raised hover:bg-surface"}`}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-sm">{c.name}</span>
                  {c.is_default && <span className="rounded-full bg-accent/10 px-2 py-0.5 text-[11px] font-medium text-accent">{t("admin:storageConfigs.badgeDefault")}</span>}
                  {!c.enabled && <span className="rounded-full bg-line px-2 py-0.5 text-[11px] text-muted">{t("admin:storageConfigs.badgeDisabled")}</span>}
                </div>
                <span className="mt-0.5 block truncate text-xs text-muted">
                  {c.driver} · {c.endpoint}/{c.bucket}
                </span>
              </div>
              <div className="flex shrink-0 gap-1.5">
                <button
                  onClick={() => startEdit(c)}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent-soft hover:text-accent"
                  title={t("admin:storageConfigs.btnEdit")}
                >
                  <Edit3 size={15} />
                </button>
                <button
                  onClick={() => testConn(c.id)}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent-soft hover:text-accent"
                  title={t("admin:storageConfigs.btnTest")}
                >
                  <Wifi size={15} />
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
        title={t("admin:storageConfigs.deleteTitle")}
        description={pendingName ? t("admin:storageConfigs.deleteDesc", { name: pendingName }) : null}
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
