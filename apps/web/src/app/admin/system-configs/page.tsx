"use client";

import { useEffect, useState } from "react";
import { Pencil, Plus, Trash2, Zap } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { FooterFilingSection } from "@/components/admin/footer-filing-section";
import { Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import {
  fetchSystemConfigs,
  setSystemConfig,
  deleteSystemConfig,
  type SystemConfigItem,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

interface QuickForm {
  siteName: string;
  siteDescription: string;
  siteLogoUrl: string;
  footerText: string;
  footerLinks: string;
  announcementEnabled: boolean;
  announcementText: string;
  announcementType: string;
  defaultStorageQuota: string;
}

// 常见配置 key 的中文可读标签，便于管理后台识别
const KEY_LABELS = (t: Translate): Record<string, string> => ({
  "site.name": t("admin:systemConfigs.labelSiteName"),
  "site.description": t("admin:systemConfigs.labelSiteDesc"),
  "site.logo_url": t("admin:systemConfigs.keySiteLogoUrl"),
  "site.footer_text": t("admin:systemConfigs.labelFooterText"),
  "site.footer_links": t("admin:systemConfigs.keySiteFooterLinks"),
  "site.announcement_enabled": t("admin:systemConfigs.labelAnnouncementEnabled"),
  "site.announcement_type": t("admin:systemConfigs.labelAnnouncementType"),
  "site.announcement_text": t("admin:systemConfigs.labelAnnouncementText"),
  "storage.default_quota_bytes": t("admin:systemConfigs.keyStorageDefaultQuota"),
  "registration.open": t("admin:systemConfigs.keyRegistrationOpen"),
});

function keyLabel(t: Translate, key: string) {
  return KEY_LABELS(t)[key] ?? key;
}

function initQuickForm(configs: SystemConfigItem[]): QuickForm {
  const find = (k: string) => configs.find((c) => c.key === k)?.value ?? "";
  return {
    siteName: find("site.name"),
    siteDescription: find("site.description"),
    siteLogoUrl: find("site.logo_url"),
    footerText: find("site.footer_text"),
    footerLinks: find("site.footer_links"),
    announcementEnabled: find("site.announcement_enabled") === "true",
    announcementText: find("site.announcement_text"),
    announcementType: find("site.announcement_type") || "info",
    defaultStorageQuota: (() => {
    const raw = find("storage.default_quota_bytes");
    return raw ? String(Math.round(Number(raw) / 1073741824 * 10) / 10) : "10";
  })(),
  };
}

export default function AdminSystemConfigsPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<SystemConfigItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({ key: "", value: "" });
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [quickBusy, setQuickBusy] = useState(false);
  const [quickForm, setQuickForm] = useState<QuickForm>({
    siteName: "",
    siteDescription: "",
    siteLogoUrl: "",
    footerText: "",
    footerLinks: "",
    announcementEnabled: false,
    announcementText: "",
    announcementType: "info",
    defaultStorageQuota: "10",
  });

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const items = (await fetchSystemConfigs()).items;
        setConfigs(items);
        setQuickForm(initQuickForm(items));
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
      const items = (await fetchSystemConfigs()).items;
      setConfigs(items);
      setQuickForm(initQuickForm(items));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const save = async () => {
    if (!form.key) return;
    setBusy(true);
    try {
      await setSystemConfig(form.key, form.value);
      setForm({ key: "", value: "" });
      success(t("admin:systemConfigs.doneSet"));
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const saveQuickConfig = async () => {
    setQuickBusy(true);
    try {
      const entries: [string, string][] = [
        ["site.name", quickForm.siteName],
        ["site.description", quickForm.siteDescription],
        ["site.logo_url", quickForm.siteLogoUrl],
        ["site.footer_text", quickForm.footerText],
        ["site.footer_links", quickForm.footerLinks],
        ["site.announcement_enabled", quickForm.announcementEnabled ? "true" : "false"],
        ["site.announcement_text", quickForm.announcementText],
        ["site.announcement_type", quickForm.announcementType],
        ["storage.default_quota_bytes", String(Math.round(Number(quickForm.defaultStorageQuota) * 1073741824))],
      ];
      await Promise.all(entries.map(([k, v]) => setSystemConfig(k, v)));
      success(t("admin:systemConfigs.doneQuickSaved"));
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setQuickBusy(false);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteSystemConfig(pendingDelete);
      success(t("admin:systemConfigs.doneDeleted"));
      setPendingDelete(null);
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pendingName = configs.find((c) => c.key === pendingDelete)?.key;

  const editConfig = (c: SystemConfigItem) => {
    setForm({ key: c.key, value: c.value });
    document.getElementById("custom-config-form")?.scrollIntoView({ behavior: "smooth", block: "center" });
    document.getElementById("custom-config-value")?.focus();
  };

  return (
    <div>
      <PageHeader
        title={t("admin:nav.items.systemConfigs")}
        description={t("admin:systemConfigs.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.systemConfigs") }]}
      />
      {/* Spec 17-5：页脚与备案的唯一编辑入口（数据仍存 site_profile，站点信息页不再重复提供） */}
      <FooterFilingSection />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={reload} />
        </div>
      )}

      {/* 快速配置 */}
      <section className="mb-6 rounded-2xl border border-line bg-surface-raised p-6">
        <div className="mb-4 flex items-center gap-2">
          <Zap size={18} className="text-warning" />
          <h2 className="text-base font-semibold text-foreground">{t("admin:systemConfigs.quickTitle")}</h2>
        </div>

        <div className="grid gap-5 sm:grid-cols-2">
          {/* 站点名称 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelSiteName")}</label>
            <input
              value={quickForm.siteName}
              onChange={(e) => setQuickForm({ ...quickForm, siteName: e.target.value })}
              placeholder="Rpicx"
              className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
          </div>

          {/* 站点描述 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelSiteDesc")}</label>
            <input
              value={quickForm.siteDescription}
              onChange={(e) => setQuickForm({ ...quickForm, siteDescription: e.target.value })}
              placeholder={t("admin:systemConfigs.siteDescPlaceholder")}
              className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
          </div>

          {/* 站点 Logo：浏览器标签页图标、iOS 主屏图标与 PWA 图标都以它为准 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground" htmlFor="site-logo-url">
              {t("admin:systemConfigs.keySiteLogoUrl")}
            </label>
            <input
              id="site-logo-url"
              value={quickForm.siteLogoUrl}
              onChange={(e) => setQuickForm({ ...quickForm, siteLogoUrl: e.target.value })}
              placeholder="https://example.com/logo.png"
              className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
            <p className="mt-1 text-[12px] leading-relaxed text-muted" data-testid="site-logo-hint">
              {t("admin:systemConfigs.logoHint")}
            </p>
          </div>

          {/* 页脚版权文本 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelFooterText")}</label>
            <input
              value={quickForm.footerText}
              onChange={(e) => setQuickForm({ ...quickForm, footerText: e.target.value })}
              placeholder="© 2026 Rpicx"
              className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
          </div>

          {/* 页脚链接 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelFooterLinks")}</label>
            <textarea
              value={quickForm.footerLinks}
              onChange={(e) => setQuickForm({ ...quickForm, footerLinks: e.target.value })}
              placeholder={t("admin:systemConfigs.footerLinksPlaceholder")}
              rows={3}
              className="w-full resize-y rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
          </div>

          {/* 公告启用 */}
          <div>
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelAnnouncementEnabled")}</label>
            <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-line bg-surface px-4 py-2.5">
              <span className="text-sm text-foreground">
                {quickForm.announcementEnabled ? t("admin:systemConfigs.statusEnabled") : t("admin:systemConfigs.statusDisabled")}
              </span>
              <div className="relative ml-auto">
                <input
                  type="checkbox"
                  checked={quickForm.announcementEnabled}
                  onChange={(e) => setQuickForm({ ...quickForm, announcementEnabled: e.target.checked })}
                  className="peer sr-only"
                />
                <div className="h-5 w-9 rounded-full bg-line transition-colors peer-checked:bg-accent" />
                <div className="absolute left-0.5 top-0.5 h-4 w-4 rounded-full bg-white shadow transition-transform peer-checked:translate-x-4" />
              </div>
            </label>
          </div>

          {/* 公告类型 */}
          <div>
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelAnnouncementType")}</label>
            <Select
              value={quickForm.announcementType}
              onChange={(v) => setQuickForm({ ...quickForm, announcementType: v })}
              options={[
                { value: "info", label: t("admin:systemConfigs.typeInfo") },
                { value: "warning", label: t("admin:systemConfigs.typeWarning") },
                { value: "error", label: t("admin:systemConfigs.typeError") },
              ]}
            />
          </div>

          {/* 公告文本 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelAnnouncementText")}</label>
            <textarea
              value={quickForm.announcementText}
              onChange={(e) => setQuickForm({ ...quickForm, announcementText: e.target.value })}
              placeholder={t("admin:systemConfigs.announcementTextPlaceholder")}
              rows={2}
              className="w-full resize-y rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
          </div>

          {/* 默认存储空间 */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-[13px] font-medium text-foreground">{t("admin:systemConfigs.labelDefaultQuota")}</label>
            <input
              type="number"
              value={quickForm.defaultStorageQuota}
              onChange={(e) => setQuickForm({ ...quickForm, defaultStorageQuota: e.target.value })}
              placeholder="10"
              min="0"
              step="0.5"
              className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
            />
            <p className="mt-1 text-xs text-muted">
              {t("admin:systemConfigs.hintDefaultQuota")}
            </p>
          </div>
        </div>

        <div className="mt-5 flex justify-end">
          <button
            onClick={saveQuickConfig}
            disabled={quickBusy}
            className="inline-flex items-center gap-2 rounded-full bg-accent px-6 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
          >
            <Zap size={16} /> {t("admin:systemConfigs.btnSaveQuick")}
          </button>
        </div>
      </section>

      {/* 自定义 Key-Value */}
      <div id="custom-config-form" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface-raised p-5 sm:flex-row">
        <input
          value={form.key}
          onChange={(e) => setForm({ ...form, key: e.target.value })}
          placeholder={t("admin:systemConfigs.keyPlaceholder")}
          className="flex-1 rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
        />
        <input
          id="custom-config-value"
          value={form.value}
          onChange={(e) => setForm({ ...form, value: e.target.value })}
          placeholder="Value"
          className="flex-1 rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
        />
        <button
          onClick={save}
          disabled={busy}
          className="inline-flex shrink-0 items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
        >
          <Plus size={16} /> {t("admin:systemConfigs.btnSet")}
        </button>
      </div>

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-14 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:systemConfigs.emptyTitle")} description={t("admin:systemConfigs.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div
              key={c.key}
              className="flex items-center justify-between gap-3 rounded-2xl border border-line bg-surface-raised p-4"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                  <span className="text-sm font-semibold text-foreground">{keyLabel(t, c.key)}</span>
                  <code className="truncate text-[11px] text-muted">{c.key}</code>
                </div>
                <p className="mt-1 truncate text-xs text-muted">
                  {c.value || <span className="text-warning/70">{t("admin:systemConfigs.valueUnset")}</span>}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-1">
                <button
                  onClick={() => editConfig(c)}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent/10 hover:text-accent"
                  title={t("admin:systemConfigs.btnEdit")}
                >
                  <Pencil size={15} />
                </button>
                <button
                  onClick={() => setPendingDelete(c.key)}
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
        title={t("admin:systemConfigs.deleteTitle")}
        description={pendingName ? t("admin:systemConfigs.deleteDesc", { name: keyLabel(t, pendingName), configKey: pendingName }) : null}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
