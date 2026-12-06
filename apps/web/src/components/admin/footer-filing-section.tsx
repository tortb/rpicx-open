"use client";


import { useEffect, useState } from "react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { useToast } from "@/components/admin/Toast";
import { fetchAdminProfile, saveAdminProfile, type AdminProfile } from "@/lib/site-info-api";
import { useI18n } from "@/lib/i18n/provider";

const inputCls = "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";
const labelCls = "mb-1.5 block text-xs font-medium text-muted";

/**
 * Spec 17-5「页脚与备案」统一入口。
 *
 * 单一数据源仍是 site_profile（现网唯一真正生效的那份，site.footer_text 这类
 * system_configs 重复键已由迁移备份后删除），但编辑入口收拢到本页，
 * /admin/site-info 不再提供同一份配置的第二个编辑口（避免两处互相覆盖）。
 *
 * 后台同时标注两类备案号的性质：ICP 备案（工信部网站备案）与
 * 公安联网备案（公安机关网络备案），前台仍按各自规范展示与跳转（Spec 13）。
 */
export function FooterFilingSection() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [profile, setProfile] = useState<AdminProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      setProfile((await fetchAdminProfile()).profile);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    let active = true;
    fetchAdminProfile()
      .then((result) => { if (active) setProfile(result.profile); })
      .catch((e) => { if (active) setError((e as Error).message); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  const patch = (next: Partial<AdminProfile>) => setProfile((prev) => (prev ? { ...prev, ...next } : prev));

  const save = async () => {
    if (!profile) return;
    setBusy(true);
    try {
      await saveAdminProfile(profile);
      success(t("admin:siteInfo.profileSaved"));
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <Skeleton className="h-72 w-full rounded-2xl" />;

  return (
    <section className="rounded-2xl border border-line bg-surface-raised p-5" data-testid="footer-filing-section">
      <h2 className="font-semibold">{t("admin:systemConfigs.footerSectionTitle")}</h2>
      <p className="mt-1 text-sm text-muted">{t("admin:systemConfigs.footerSectionDesc")}</p>
      {error && <div className="mt-4"><ErrorBar message={error} onRetry={load} /></div>}
      {!profile && !error ? (
        <p className="mt-4 text-sm text-muted">{t("admin:systemConfigs.footerSectionEmpty")}</p>
      ) : profile ? (
        <>
          <div className="mt-5 grid gap-4 sm:grid-cols-2">
            <div className="space-y-3">
              <p className="text-sm font-medium">{t("admin:systemConfigs.icpNature")}</p>
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={profile.icp_enabled} onChange={(e) => patch({ icp_enabled: e.target.checked })} />
                {t("admin:systemConfigs.icpEnabledLabel")}
              </label>
              <div>
                <span className={labelCls}>{t("admin:systemConfigs.icpNumberLabel")}</span>
                <input className={`${inputCls} w-full`} value={profile.icp_number} onChange={(e) => patch({ icp_number: e.target.value })} />
              </div>
            </div>
            <div className="space-y-3">
              <p className="text-sm font-medium">{t("admin:systemConfigs.policeNature")}</p>
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={profile.police_enabled} onChange={(e) => patch({ police_enabled: e.target.checked })} />
                {t("admin:systemConfigs.policeEnabledLabel")}
              </label>
              <div>
                <span className={labelCls}>{t("admin:systemConfigs.policeNumberLabel")}</span>
                <input className={`${inputCls} w-full`} value={profile.police_number} onChange={(e) => patch({ police_number: e.target.value })} />
              </div>
              <div>
                <span className={labelCls}>{t("admin:systemConfigs.policeLinkLabel")}</span>
                <input className={`${inputCls} w-full`} value={profile.police_link_template ?? ""} onChange={(e) => patch({ police_link_template: e.target.value })} />
              </div>
            </div>
          </div>
          <div className="mt-4">
            <span className={labelCls}>{t("admin:systemConfigs.filingHostsLabel")}</span>
            <input
              className={`${inputCls} w-full`}
              value={(profile.hosts ?? []).join(", ")}
              onChange={(e) => patch({ hosts: e.target.value.split(",").map((host) => host.trim()).filter(Boolean) })}
            />
            <p className="mt-1.5 text-xs text-muted">{t("admin:systemConfigs.filingHostsHint")}</p>
          </div>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <span className={labelCls}>{t("admin:systemConfigs.copyrightCompanyLabel")}</span>
              <input className={`${inputCls} w-full`} value={profile.company_name ?? ""} onChange={(e) => patch({ company_name: e.target.value })} />
            </div>
            <div>
              <span className={labelCls}>{t("admin:systemConfigs.copyrightStartLabel")}</span>
              <input
                className={`${inputCls} w-full`}
                inputMode="numeric"
                value={profile.start_year ?? ""}
                onChange={(e) => patch({ start_year: Number(e.target.value.replace(/\D/g, "")) || 0 })}
              />
            </div>
          </div>
          <button disabled={busy} onClick={() => void save()} className="mt-5 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white disabled:opacity-50">
            {t("admin:systemConfigs.footerSave")}
          </button>
        </>
      ) : null}
    </section>
  );
}
