"use client";

import { useEffect, useState } from "react";
import { Pencil, Plus, Power, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { fetchOAuthConfigs, saveOAuthConfig, deleteOAuthConfig, type OAuthConfigItem } from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

const inputCls =
  "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";

// Spec 17-3：微信 / QQ 也从合规页迁到这里，四家第三方登录统一由本页管理。
// 值是品牌名（不随语言变化），故不进 i18n。
const PROVIDER_LABELS: Record<string, string> = { github: "GitHub", google: "Google", wechat: "WeChat", qq: "QQ" };
const PROVIDERS = ["github", "google", "wechat", "qq"] as const;

export default function AdminOAuthConfigsPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<OAuthConfigItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({
    id: "",
    provider: "github",
    client_id: "",
    client_secret: "",
    redirect_url: "",
    enabled: true,
  });
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      setConfigs((await fetchOAuthConfigs()).items);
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
        setConfigs((await fetchOAuthConfigs()).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  const save = async () => {
    if (!form.client_id.trim()) return;
    setBusy(true);
    try {
      await saveOAuthConfig({
        ...(form.id ? { id: form.id } : {}),
        provider: form.provider,
        client_id: form.client_id.trim(),
        ...(form.client_secret.trim() ? { client_secret: form.client_secret.trim() } : {}),
        redirect_url: form.redirect_url.trim(),
        enabled: form.enabled,
      });
      setForm({ id: "", provider: "github", client_id: "", client_secret: "", redirect_url: "", enabled: true });
      success(form.id ? t("admin:oauthConfigs.doneUpdated") : t("admin:oauthConfigs.doneSaved"));
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const startEdit = (c: OAuthConfigItem) => {
    setForm({
      id: c.id,
      provider: c.provider,
      client_id: c.client_id,
      client_secret: "",
      redirect_url: c.redirect_url,
      enabled: c.enabled,
    });
    window.scrollTo({ top: 0, behavior: "smooth" });
  };

  const toggleEnabled = async (c: OAuthConfigItem) => {
    setBusy(true);
    try {
      await saveOAuthConfig({
        id: c.id,
        provider: c.provider,
        client_id: c.client_id,
        redirect_url: c.redirect_url,
        enabled: !c.enabled,
      });
      success(c.enabled ? t("admin:oauthConfigs.disabled") : t("admin:oauthConfigs.enabled"));
      await load();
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
      await deleteOAuthConfig(pendingDelete);
      success(t("admin:oauthConfigs.doneDeleted"));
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
        title={t("admin:nav.items.oauthConfigs")}
        description={t("admin:oauthConfigs.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.oauthConfigs") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={load} />
        </div>
      )}

      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-3 text-sm font-semibold">{form.id ? t("admin:oauthConfigs.formEditTitle") : t("admin:oauthConfigs.formCreateTitle")}</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <Select
            value={form.provider}
            onChange={(v) => setForm({ ...form, provider: v })}
            options={PROVIDERS.map((value) => ({ value, label: PROVIDER_LABELS[value] }))}
          />
          <input
            value={form.client_id}
            onChange={(e) => setForm({ ...form, client_id: e.target.value })}
            placeholder="Client ID"
            className={inputCls}
          />
          <input
            value={form.client_secret}
            onChange={(e) => setForm({ ...form, client_secret: e.target.value })}
            type="password"
            placeholder={form.id ? t("admin:oauthConfigs.secretKeepPlaceholder") : "Client Secret"}
            className={inputCls}
          />
          <div className="sm:col-span-2">
            <input
              value={form.redirect_url}
              onChange={(e) => setForm({ ...form, redirect_url: e.target.value })}
              placeholder="Redirect URL"
              className={`${inputCls} w-full`}
            />
            <p className="mt-1.5 text-xs text-muted">
              {t("admin:oauthConfigs.hintCallbackPrefix")}
              <code className="rounded bg-surface px-1 py-0.5 text-[11px]">https://{t("admin:oauthConfigs.hintCallbackDomain")}/api/v1/auth/oauth/{form.provider}/callback</code>
              {/* 各家开放平台的名字是品牌名，但仍按语言给出正式中文/法文称谓，避免页面里出现硬编码字符串。 */}
              {form.provider === "github"
                ? t("admin:oauthConfigs.platform.github")
                : form.provider === "google"
                  ? t("admin:oauthConfigs.platform.google")
                  : form.provider === "wechat"
                    ? t("admin:oauthConfigs.platform.wechat")
                    : t("admin:oauthConfigs.platform.qq")}
            </p>
          </div>
          <label className="flex items-center gap-2 text-sm text-muted sm:col-span-2">
            <input
              type="checkbox"
              checked={form.enabled}
              onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
              className="h-4 w-4 accent-[var(--accent)]"
            />
            {t("admin:oauthConfigs.toggleEnableNow")}
          </label>
        </div>
        <div className="mt-4 flex gap-2">
          <button
            onClick={save}
            disabled={busy || !form.client_id.trim()}
            className="inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
          >
            <Plus size={16} /> {form.id ? t("admin:oauthConfigs.btnSaveChanges") : t("common.save")}
          </button>
          {form.id && (
            <button
              onClick={() => setForm({ id: "", provider: "github", client_id: "", client_secret: "", redirect_url: "", enabled: true })}
              className="inline-flex items-center gap-2 rounded-full border border-line px-5 py-2.5 text-sm font-medium transition hover:border-accent"
            >
              {t("admin:oauthConfigs.btnCancelEdit")}
            </button>
          )}
        </div>
      </div>

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-16 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:oauthConfigs.emptyTitle")} description={t("admin:oauthConfigs.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div key={c.id} className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-line bg-surface-raised p-4">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-sm">{PROVIDER_LABELS[c.provider] ?? c.provider}</span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                      c.enabled ? "bg-success/10 text-success" : "bg-surface text-muted"
                    }`}
                  >
                    {c.enabled ? t("admin:oauthConfigs.enabled") : t("admin:oauthConfigs.disabled")}
                  </span>
                </div>
                <p className="mt-1 truncate text-xs text-muted" data-testid="oauth-secret-state">
                  Client ID: {c.client_id || "—"} · {t("admin:oauthConfigs.lblCallback")}: {c.redirect_url || "—"} ·{" "}
                  {c.secret_configured && c.secret_tail
                    ? t("admin:oauthConfigs.secretConfigured", { tail: c.secret_tail })
                    : t("admin:oauthConfigs.secretConfigured", { tail: "••••" })}
                  {!c.secret_configured && ` (${t("admin:oauthConfigs.secretMissing")})`}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-1.5">
                <button
                  onClick={() => void toggleEnabled(c)}
                  disabled={busy}
                  className={`inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition disabled:opacity-50 ${
                    c.enabled
                      ? "border border-line text-muted hover:border-error hover:text-error"
                      : "bg-accent text-white hover:brightness-105"
                  }`}
                  title={c.enabled ? t("admin:oauthConfigs.btnDisable") : t("admin:oauthConfigs.btnEnable")}
                >
                  <Power size={13} /> {c.enabled ? t("admin:oauthConfigs.btnDisable") : t("admin:oauthConfigs.btnEnable")}
                </button>
                <button
                  onClick={() => startEdit(c)}
                  className="inline-flex h-8 items-center gap-1.5 rounded-full border border-line px-3 text-xs font-medium transition hover:border-accent hover:text-accent"
                  title={t("admin:oauthConfigs.btnEdit")}
                >
                  <Pencil size={13} /> {t("admin:oauthConfigs.btnEdit")}
                </button>
                <button
                  onClick={() => setPendingDelete(c.id)}
                  className="inline-flex h-8 items-center rounded-full border border-line px-2.5 text-muted transition hover:border-error hover:text-error"
                  title={t("common.delete")}
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        title={t("admin:oauthConfigs.deleteTitle")}
        description={pendingName ? t("admin:oauthConfigs.deleteDesc", { name: PROVIDER_LABELS[pendingName] ?? pendingName }) : null}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
