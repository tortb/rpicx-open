"use client";
import { ROUTES } from "@/lib/routes";

import Link from "next/link";
import Image from "next/image";
import { Check, CircleUserRound, Save } from "lucide-react";
import { FormEvent, useEffect, useState } from "react";
import { PageHeader } from "@/components/page-header";
import { ThemeToggle } from "@/components/theme-toggle";
import { fetchMe, updateMe, type MeProfile } from "@/lib/api";
import { useI18n } from "@/lib/i18n/provider";
import { useFormatter } from "@/lib/i18n/format";
import { LocaleSwitcher } from "@/components/locale-switcher";

export default function SettingsPage() {
  const { t } = useI18n();
  const fmt = useFormatter();
  const [profile, setProfile] = useState<MeProfile | null>(null);
  const [nickname, setNickname] = useState("");
  const [avatarUrl, setAvatarUrl] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    fetchMe()
      .then((me) => {
        if (cancelled) return;
        setProfile(me);
        setNickname(me.nickname);
        setAvatarUrl(me.avatar_url);
      })
      .catch((err: unknown) => {
        // 兜底文案在渲染时按当前语言取，避免把 t 放进 effect 依赖导致语言切换时重新请求
        if (!cancelled) setError(err instanceof Error ? err.message : "");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => { cancelled = true; };
  }, []);

  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setSaved(false);
    setError("");
    try {
      const me = await updateMe({ nickname, avatar_url: avatarUrl || undefined });
      setProfile(me);
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存失败，请稍后重试");
    } finally {
      setSaving(false);
    }
  }

  const gb = (bytes: number) => fmt.number(bytes / 1024 ** 3, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const storageUsed = gb(profile?.storage_used_bytes ?? 0);
  const storageQuota = profile && profile.storage_quota_bytes > 0 ? gb(profile.storage_quota_bytes) : t("settings:unlimited");

  return (
    <main className="min-h-screen animate-page-enter bg-[var(--background)] px-6 py-6 text-[var(--foreground)] sm:px-10 lg:px-16">
      <PageHeader
        title={t("settings:title")}
        description={t("settings:description")}
        back={{ href: ROUTES.home, label: "rpicx" }}
        actions={<ThemeToggle />}
        className="mx-auto mb-0 max-w-[1100px]"
      />
      <div className="mx-auto max-w-[1100px] pb-16 pt-10">
        <div className="grid gap-10 lg:grid-cols-[220px_1fr]">
          <nav className="space-y-1" aria-label={t("settings:navAria")}>
            <button className="w-full rounded-lg bg-[var(--accent-soft)] px-3 py-2.5 text-left text-sm font-medium text-[var(--accent)]">{t("settings:navAccount")}</button>
            <Link href={ROUTES.settingsSecurity} className="block w-full rounded-lg px-3 py-2.5 text-left text-sm text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]">{t("settings:navSecurity")}</Link>
            <Link href={ROUTES.settingsSecurityLogs} className="block w-full rounded-lg px-3 py-2.5 text-left text-sm text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]">{t("settings:navSecurityLogs")}</Link>
          </nav>
          <section className="max-w-2xl rounded-xl border border-[var(--line)] bg-[var(--surface-raised)] p-6 sm:p-8">
            {loading ? (
              <div className="space-y-6" aria-busy="true" aria-label={t("settings:loadingAria")}>
                <div className="flex items-center gap-4 border-b border-[var(--line)] pb-7">
                  <div className="skeleton-shimmer h-16 w-16 shrink-0 rounded-full" />
                  <div className="space-y-2">
                    <div className="skeleton-shimmer h-4 w-20 rounded-md" />
                    <div className="skeleton-shimmer h-3.5 w-40 rounded-md" />
                  </div>
                </div>
                <div className="space-y-2">
                  <div className="skeleton-shimmer h-3.5 w-12 rounded-md" />
                  <div className="skeleton-shimmer h-12 w-full rounded-2xl" />
                </div>
                <div className="space-y-2">
                  <div className="skeleton-shimmer h-3.5 w-20 rounded-md" />
                  <div className="skeleton-shimmer h-12 w-full rounded-2xl" />
                </div>
                <div className="skeleton-shimmer h-11 w-28 rounded-full" />
              </div>
            ) : profile ? (
              <>
                <div className="flex items-center gap-4 border-b border-[var(--line)] pb-7">
                  <div className="flex h-16 w-16 items-center justify-center overflow-hidden rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                    {avatarUrl ? <Image src={avatarUrl} alt={t("settings:avatarAlt")} width={64} height={64} unoptimized className="h-full w-full object-cover" /> : <CircleUserRound size={30} strokeWidth={1.5} />}
                  </div>
                  <div>
                    <h2 className="font-semibold">{t("settings:accountTitle")}</h2>
                    <p className="mt-1 text-sm text-[var(--muted)]">{profile.email}</p>
                  </div>
                </div>
                <form onSubmit={saveProfile} className="mt-8 space-y-5">
                  <label className="block">
                    <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:nickname")}</span>
                    <input required value={nickname} onChange={(event) => setNickname(event.target.value)} className="h-12 w-full rounded-2xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" />
                  </label>
                  <label className="block">
                    <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:avatarUrl")}</span>
                    <input type="url" value={avatarUrl} onChange={(event) => setAvatarUrl(event.target.value)} className="h-12 w-full rounded-2xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" placeholder="https://..." />
                  </label>
                  {profile.storage_quota_bytes > 0 && (
                    <div className="rounded-2xl bg-[var(--surface)] px-4 py-3">
                      <div className="flex items-center justify-between text-sm">
                        <span className="text-[var(--muted)]">{t("settings:platformUsage")}</span>
                        <span className="font-medium">{storageUsed} GB / {storageQuota} GB</span>
                      </div>
                      <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[var(--line)]">
                        <div className="h-full rounded-full bg-[var(--accent)] transition-all" style={{ width: `${Math.min(100, (profile.storage_used_bytes / profile.storage_quota_bytes) * 100)}%` }} />
                      </div>
                    </div>
                  )}
                  <div className="rounded-2xl bg-[var(--surface)] px-4 py-3">
                    <Link href={ROUTES.settingsAPIKeys} className="text-sm font-medium text-[var(--accent)] hover:underline">
                      {t("settings:apiKeysLink")}
                    </Link>
                  </div>
                  {error && <p role="alert" className="rounded-2xl bg-[var(--error)]/10 px-4 py-3 text-sm text-[var(--error)]">{error}</p>}
                  <div className="flex items-center justify-end gap-3 pt-3">
                    <span className="text-sm text-[var(--success)]">{saved && <span className="inline-flex items-center gap-1"><Check size={15} /> {t("settings:saved")}</span>}</span>
                    <button disabled={saving} className="inline-flex h-11 items-center gap-2 rounded-full bg-[var(--foreground)] px-5 text-sm font-medium text-[var(--background)] transition hover:opacity-80 disabled:opacity-50">
                      <Save size={16} />{saving ? t("settings:saving") : t("settings:saveChanges")}
                    </button>
                  </div>
                </form>
              </>
            ) : (
              <div className="flex flex-col items-center gap-3 py-16">
                <p className="text-sm text-[var(--muted)]">{error || t("settings:loadFailed")}</p>
                <Link href={ROUTES.login} className="rounded-full bg-[var(--accent)] px-5 py-2.5 text-sm font-medium text-white">{t("settings:goLogin")}</Link>
              </div>
            )}
            <div className="mt-8 border-t border-[var(--line)] pt-6">
              <h2 className="font-semibold">{t("settings:preferencesTitle")}</h2>
              <div className="mt-3 max-w-xs">
                <LocaleSwitcher variant="row" />
              </div>
              <p className="mt-2 text-xs text-[var(--muted)]">{t("settings:languageHint")}</p>
            </div>
          </section>
        </div>
      </div>
    </main>
  );
}
