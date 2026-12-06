"use client";

import { useSearchParams } from "next/navigation";
import { Copy, Github, KeyRound, Link2, LoaderCircle, Monitor, Shield, ShieldCheck, Smartphone } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { QRCodeSVG } from "qrcode.react";
import { FormEvent, Suspense, useEffect, useMemo, useState } from "react";
import { ThemeToggle } from "@/components/theme-toggle";
import {
  changePassword, disable2FA, enable2FA, fetch2FAStatus, fetchSessions,
  regenerateRecoveryCodes, revokeAllSessions, revokeSession, setup2FA,
  fetchLinkedIdentities, unlinkIdentity, linkOAuth,
  type TwoFactorSetup, type UserSession, type LinkedIdentity,
} from "@/lib/api";
import { ROUTES } from "@/lib/routes";
import { safeOAuthURL } from "@/lib/safe-href";
import { getCurrentSessionId, getOAuthStatus, logout, type OAuthStatus } from "@/lib/auth";
import { useI18n } from "@/lib/i18n/provider";
import { useFormatter } from "@/lib/i18n/format";

function Section({ title, icon, children }: { title: string; icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-[var(--line)] bg-[var(--surface)] p-6">
      <h2 className="mb-4 flex items-center gap-2 text-base font-semibold tracking-tight">
        <span className="text-[var(--accent)]">{icon}</span>{title}
      </h2>
      {children}
    </section>
  );
}

type Translate = ReturnType<typeof useI18n>["t"];

// 渠道品牌名多数各语言一致，仅微信需要本地化；未登记的渠道 id 原样显示
function providerLabel(t: Translate, provider: string): string {
  if (provider === "wechat") return t("settings:security.providerWechat");
  const brand: Record<string, string> = { github: "GitHub", google: "Google", qq: "QQ" };
  return brand[provider] ?? provider;
}

// 非 GitHub 的第三方登录用字母/文字徽标展示（避免额外引入品牌图标资源）
function providerBadge(t: Translate, provider: string): string {
  if (provider === "wechat") return t("settings:security.providerBadgeWechat");
  const badge: Record<string, string> = { google: "G", qq: "Q" };
  return badge[provider] ?? "?";
}

export default function SecuritySettingsPage() {
  const { t } = useI18n();
  return (
    <Suspense fallback={
      <main className="min-h-screen bg-[var(--background)] px-6 py-6 sm:px-10 lg:px-16" aria-busy="true" aria-label={t("settings:security.loadingAria")}>
        <div className="mx-auto flex max-w-[720px] items-center gap-3">
          <div className="skeleton-shimmer h-4 w-10 rounded-md" />
          <div className="skeleton-shimmer h-8 w-20 rounded-md" />
          <div className="skeleton-shimmer ml-auto h-9 w-9 rounded-full" />
        </div>
        <div className="mx-auto mt-6 flex max-w-[720px] flex-col gap-6">
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="rounded-2xl border border-[var(--line)] bg-[var(--surface)] p-6">
              <div className="skeleton-shimmer h-4 w-24 rounded-md" />
              <div className="skeleton-shimmer mt-5 h-12 w-full rounded-2xl" />
              <div className="skeleton-shimmer mt-3 h-11 w-28 rounded-full" />
            </div>
          ))}
        </div>
      </main>
    }>
      <SecuritySettingsContent />
    </Suspense>
  );
}

function SecuritySettingsContent() {
  const { t } = useI18n();
  const fmt = useFormatter();
  const searchParams = useSearchParams();
  const oauthBound = searchParams.get("oauth_bound");
  const oauthError = searchParams.get("oauth_error");

  // 修改密码
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [passwordSaving, setPasswordSaving] = useState(false);
  const [passwordMsg, setPasswordMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // 2FA
  const [twoFAEnabled, setTwoFAEnabled] = useState(false);
  const [twoFALoading, setTwoFALoading] = useState(true);
  const [setup, setSetup] = useState<TwoFactorSetup | null>(null);
  const [twoFACode, setTwoFACode] = useState("");
  const [twoFAAction, setTwoFAAction] = useState<"setup" | "enable" | "disable" | "regenerate" | null>(null);
  const [twoFAError, setTwoFAError] = useState("");

  // 会话
  const [sessions, setSessions] = useState<UserSession[]>([]);
  const [sessionsLoading, setSessionsLoading] = useState(true);
  const [revokingId, setRevokingId] = useState<string | null>(null);
  const [revokingAll, setRevokingAll] = useState(false);

  // OAuth 绑定身份
  const [identities, setIdentities] = useState<LinkedIdentity[]>([]);
  const [identitiesLoading, setIdentitiesLoading] = useState(true);
  const [unlinkingId, setUnlinkingId] = useState<string | null>(null);
  const [oauthStatus, setOAuthStatus] = useState<OAuthStatus>({ github: false, google: false, wechat: false, qq: false });
  const [linkingProvider, setLinkingProvider] = useState<string | null>(null);
  const [linkError, setLinkError] = useState<string | null>(null);

  useEffect(() => {
    (async () => {
      setTwoFALoading(true);
      try {
        const status = await fetch2FAStatus();
        setTwoFAEnabled(status.enabled);
        if (!status.enabled) setSetup(null);
      } catch { /* 状态读取失败时不阻塞页面 */ }
      finally { setTwoFALoading(false); }

      setSessionsLoading(true);
      try { setSessions(await fetchSessions()); }
      finally { setSessionsLoading(false); }

      setIdentitiesLoading(true);
      try { setIdentities((await fetchLinkedIdentities()).identities ?? []); }
      catch { /* 身份列表加载失败不阻塞页面 */ }
      finally { setIdentitiesLoading(false); }

      getOAuthStatus().then(setOAuthStatus).catch(() => undefined);
    })();
  }, []);

  // 绑定回调结果：来自 URL 参数（oauth_bound / oauth_error）或发起绑定失败
  const oauthMsg = useMemo<{ ok: boolean; text: string } | null>(() => {
    if (linkError) return { ok: false, text: linkError };
    if (oauthBound) return { ok: true, text: t("settings:security.oauthBound", { provider: providerLabel(t, oauthBound) }) };
    if (oauthError) return { ok: false, text: oauthError };
    return null;
  }, [linkError, oauthBound, oauthError, t]);

  // 展示一次回调结果后清理 URL 参数
  useEffect(() => {
    if (!oauthBound && !oauthError) return;
    window.history.replaceState({}, "", window.location.pathname);
  }, [oauthBound, oauthError]);

  async function handleLink(provider: string) {
    if (linkingProvider) return;
    setLinkingProvider(provider);
    setLinkError(null);
    try {
      const { url } = await linkOAuth(provider);
      // 仅接受已知提供方的 https 地址；异常响应一律不跳转（前端审查 L2）。
      const target = safeOAuthURL(url);
      if (!target) {
        setLinkError(t("settings:security.linkFailed"));
        setLinkingProvider(null);
        return;
      }
      window.location.assign(target);
    } catch (e) {
      setLinkError(e instanceof Error ? e.message : t("settings:security.linkFailed"));
      setLinkingProvider(null);
    }
  }

  async function loadTwoFA() {
    setTwoFALoading(true);
    try {
      const status = await fetch2FAStatus();
      setTwoFAEnabled(status.enabled);
      if (!status.enabled) setSetup(null);
    } catch { /* 状态读取失败时不阻塞页面 */ }
    finally { setTwoFALoading(false); }
  }

  async function submitPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (passwordSaving) return;
    if (newPassword !== confirmPassword) {
      setPasswordMsg({ ok: false, text: t("settings:security.passwordMismatch") });
      return;
    }
    setPasswordSaving(true);
    setPasswordMsg(null);
    try {
      await changePassword(currentPassword, newPassword);
      setPasswordMsg({ ok: true, text: t("settings:security.passwordUpdated") });
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
    } catch (err) {
      setPasswordMsg({ ok: false, text: err instanceof Error ? err.message : t("settings:security.passwordUpdateFailed") });
    } finally {
      setPasswordSaving(false);
    }
  }

  async function beginSetup() {
    setTwoFAAction("setup");
    setTwoFAError("");
    try {
      setSetup(await setup2FA());
    } catch (err) {
      setTwoFAError(err instanceof Error ? err.message : t("settings:security.setupFailed"));
      setTwoFAAction(null);
    }
  }

  async function confirmTwoFA() {
    if (!setup || !twoFACode.trim()) return;
    setTwoFAAction("enable");
    setTwoFAError("");
    try {
      await enable2FA(twoFACode.trim());
      setSetup(null);
      setTwoFACode("");
      setTwoFAEnabled(true);
      await loadTwoFA();
    } catch (err) {
      setTwoFAError(err instanceof Error ? err.message : t("settings:security.invalidCode"));
    } finally {
      setTwoFAAction(null);
    }
  }

  async function disableTwoFA() {
    if (!twoFACode.trim()) return;
    setTwoFAAction("disable");
    setTwoFAError("");
    try {
      await disable2FA(twoFACode.trim());
      setTwoFACode("");
      setTwoFAEnabled(false);
    } catch (err) {
      setTwoFAError(err instanceof Error ? err.message : t("settings:security.invalidCode"));
    } finally {
      setTwoFAAction(null);
    }
  }

  async function regenerateCodes() {
    if (!twoFACode.trim()) return;
    setTwoFAAction("regenerate");
    setTwoFAError("");
    try {
      const result = await regenerateRecoveryCodes(twoFACode.trim());
      setSetup({ secret: "", otpauth_uri: "", recovery_codes: result.recovery_codes });
      setTwoFACode("");
    } catch (err) {
      setTwoFAError(err instanceof Error ? err.message : t("settings:security.regenerateFailed"));
    } finally {
      setTwoFAAction(null);
    }
  }

  async function handleRevokeSession(id: string) {
    setRevokingId(id);
    try {
      await revokeSession(id);
      setSessions((prev) => prev.filter((s) => s.id !== id));
    } finally {
      setRevokingId(null);
    }
  }

  // 退出所有设备：服务端吊销全部会话链后，本机也一并退出（回到登录页）。
  async function handleRevokeAllSessions() {
    setRevokingAll(true);
    try {
      await revokeAllSessions();
      setSessions([]);
      await logout();
    } finally {
      setRevokingAll(false);
    }
  }

  async function handleUnlinkIdentity(provider: string, providerId: string) {
    setUnlinkingId(`${provider}:${providerId}`);
    try {
      await unlinkIdentity(provider, providerId);
      setIdentities((prev) => prev.filter((i) => !(i.provider === provider && i.provider_id === providerId)));
    } finally {
      setUnlinkingId(null);
    }
  }

  function deviceLabel(session: UserSession): string {
    return session.device_name || t("settings:security.unknownDevice");
  }

  function relativeTime(dateStr: string, now: number): string {
    const diff = now - new Date(dateStr).getTime();
    const seconds = Math.floor(diff / 1000);
    if (seconds < 60) return t("settings:security.justNow");
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return t("settings:security.minutesAgo", { n: minutes });
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return t("settings:security.hoursAgo", { n: hours });
    const days = Math.floor(hours / 24);
    if (days < 30) return t("settings:security.daysAgo", { n: days });
    return fmt.date(dateStr);
  }

  function maskIP(ip: string | undefined | null): string {
    if (!ip) return t("settings:security.unknownIp");
    // 对 IPv4 做部分脱敏显示（如 121.34.xx.xx）
    const parts = ip.split(".");
    if (parts.length === 4) return `${parts[0]}.${parts[1]}.xx.xx`;
    return ip;
  }

  const now = new Date().getTime();

  // 已启用但当前账号尚未绑定的登录方式（可发起绑定）
  const availableProviders = (["github", "google", "wechat", "qq"] as const).filter(
    (p) => oauthStatus[p] && !identities.some((i) => i.provider === p),
  );
  const hasOAuthSection = availableProviders.length > 0 || identities.length > 0;

  return (
    <main className="min-h-screen animate-page-enter bg-[var(--background)] px-6 py-6 text-[var(--foreground)] sm:px-10 lg:px-16">
      <PageHeader
        title={t("settings:navSecurity")}
        back={{ href: ROUTES.settings, label: t("settings:title") }}
        actions={<ThemeToggle />}
        className="mx-auto mb-0 max-w-[720px]"
      />

      <div className="mx-auto mt-6 flex max-w-[720px] flex-col gap-6">
        {/* 修改密码 */}
        <Section title={t("settings:security.passwordTitle")} icon={<KeyRound size={16} />}>
          <form onSubmit={submitPassword} className="space-y-4">
            <label className="block">
              <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:security.currentPassword")}</span>
              <input required type="password" value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)}
                className="h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" />
            </label>
            <label className="block">
              <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:security.newPassword")}</span>
              <input required minLength={8} type="password" value={newPassword} onChange={(e) => setNewPassword(e.target.value)}
                className="h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" placeholder={t("settings:security.newPasswordPlaceholder")} />
            </label>
            <label className="block">
              <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:security.confirmPassword")}</span>
              <input required minLength={8} type="password" value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)}
                className="h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" />
            </label>
            {passwordMsg && (
              <p className={`rounded-xl px-4 py-3 text-sm ${passwordMsg.ok ? "bg-green-500/10 text-green-500" : "bg-red-500/10 text-red-500"}`}>{passwordMsg.text}</p>
            )}
            <button disabled={passwordSaving} className="inline-flex h-11 items-center justify-center gap-2 rounded-full bg-[var(--accent)] px-6 font-semibold text-white transition hover:brightness-105 disabled:cursor-wait disabled:opacity-60">
              {passwordSaving && <LoaderCircle size={16} className="animate-spin" />}{t("settings:security.updatePassword")}
            </button>
          </form>
        </Section>

        {/* 两步验证 */}
        <Section title={t("settings:security.twoFactorTitle")} icon={<Shield size={16} />}>
          {twoFALoading ? (
            <div className="space-y-3" aria-busy="true" aria-label={t("settings:security.twoFactorLoadingAria")}>
              <div className="skeleton-shimmer h-11 w-full rounded-xl" />
              <div className="skeleton-shimmer h-10 w-36 rounded-full" />
            </div>
          ) : twoFAEnabled ? (
            <div className="space-y-4">
              <div className="flex items-center gap-2 rounded-xl bg-green-500/10 px-4 py-3 text-sm text-green-500">
                <ShieldCheck size={16} /> {t("settings:security.twoFactorEnabledNotice")}
              </div>
              <div className="space-y-3">
                <label className="block">
                  <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:security.twoFactorCodePrompt")}</span>
                  <input inputMode="numeric" maxLength={6} value={twoFACode} onChange={(e) => setTwoFACode(e.target.value.replace(/\D/g, ""))}
                    className="h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 tracking-[0.4em] outline-none transition focus:border-[var(--accent)]" placeholder="000000" />
                </label>
                {twoFAError && <p className="rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-500">{twoFAError}</p>}
                <div className="flex flex-wrap gap-2">
                  <button onClick={() => void regenerateCodes()} disabled={twoFAAction !== null || !twoFACode.trim()}
                    className="inline-flex h-10 items-center gap-2 rounded-full border border-[var(--line)] px-4 text-sm font-medium transition hover:border-[var(--accent)] disabled:opacity-50">
                    {twoFAAction === "regenerate" && <LoaderCircle size={14} className="animate-spin" />}{t("settings:security.regenerateRecoveryCodes")}
                  </button>
                  <button onClick={() => void disableTwoFA()} disabled={twoFAAction !== null || !twoFACode.trim()}
                    className="inline-flex h-10 items-center gap-2 rounded-full bg-red-500/10 px-4 text-sm font-medium text-red-500 transition hover:bg-red-500/20 disabled:opacity-50">
                    {twoFAAction === "disable" && <LoaderCircle size={14} className="animate-spin" />}{t("settings:security.disableTwoFactor")}
                  </button>
                </div>
              </div>
            </div>
          ) : (
            <div className="space-y-4">
              <p className="text-sm text-[var(--muted)]">{t("settings:security.twoFactorIntro")}</p>
              {!setup && (
                <button onClick={() => void beginSetup()} disabled={twoFAAction !== null}
                  className="inline-flex h-10 items-center gap-2 rounded-full bg-[var(--accent)] px-5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-60">
                  {twoFAAction === "setup" && <LoaderCircle size={14} className="animate-spin" />}{t("settings:security.enableTwoFactor")}
                </button>
              )}
              {setup && (
                <div className="space-y-4 rounded-xl border border-[var(--line)] bg-[var(--surface-raised)] p-4">
                  <p className="text-sm text-[var(--muted)]">{t("settings:security.setupStep1")}</p>
                  {setup.otpauth_uri && (
                    <div className="flex justify-center rounded-xl bg-white p-4">
                      <QRCodeSVG value={setup.otpauth_uri} size={168} />
                    </div>
                  )}
                  <div className="flex items-center gap-2">
                    <code className="flex-1 rounded-lg bg-[var(--surface)] px-3 py-2 font-mono text-sm tracking-wider">{setup.secret}</code>
                    <button type="button" onClick={() => void navigator.clipboard?.writeText(setup.secret)}
                      className="inline-flex h-9 items-center gap-1 rounded-full border border-[var(--line)] px-3 text-xs font-medium transition hover:border-[var(--accent)]">
                      <Copy size={12} /> {t("settings:security.copy")}
                    </button>
                  </div>
                  <div>
                    <p className="mb-2 text-sm font-medium">{t("settings:security.recoveryCodesNote")}</p>
                    <div className="grid grid-cols-2 gap-1.5">
                      {setup.recovery_codes.map((code) => (
                        <code key={code} className="rounded-lg bg-[var(--surface)] px-3 py-1.5 text-center font-mono text-xs">{code}</code>
                      ))}
                    </div>
                  </div>
                  <label className="block">
                    <span className="mb-2 block text-sm text-[var(--muted)]">{t("settings:security.setupStep2")}</span>
                    <input inputMode="numeric" maxLength={6} value={twoFACode} onChange={(e) => setTwoFACode(e.target.value.replace(/\D/g, ""))}
                      className="h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 tracking-[0.4em] outline-none transition focus:border-[var(--accent)]" placeholder="000000" />
                  </label>
                  {twoFAError && <p className="rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-500">{twoFAError}</p>}
                  <div className="flex gap-2">
                    <button onClick={() => void confirmTwoFA()} disabled={twoFAAction !== null || !twoFACode.trim()}
                      className="inline-flex h-10 items-center gap-2 rounded-full bg-[var(--accent)] px-5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-60">
                      {twoFAAction === "enable" && <LoaderCircle size={14} className="animate-spin" />}{t("settings:security.confirmEnable")}
                    </button>
                    <button onClick={() => { setSetup(null); setTwoFACode(""); setTwoFAError(""); }}
                      className="inline-flex h-10 items-center rounded-full border border-[var(--line)] px-5 text-sm font-medium transition hover:border-[var(--accent)]">{t("settings:security.cancel")}</button>
                  </div>
                </div>
              )}
            </div>
          )}
        </Section>

        {/* 会话管理 */}
        <Section title={t("settings:security.sessionsTitle")} icon={<Monitor size={16} />}>
          {sessionsLoading ? (
            <ul className="divide-y divide-[var(--line)]" aria-busy="true" aria-label={t("settings:security.sessionsLoadingAria")}>
              {Array.from({ length: 2 }).map((_, i) => (
                <li key={i} className="flex items-center gap-3 py-3">
                  <div className="skeleton-shimmer h-9 w-9 shrink-0 rounded-full" />
                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="skeleton-shimmer h-3.5 w-1/3 rounded-md" />
                    <div className="skeleton-shimmer h-3 w-1/2 rounded-md" />
                  </div>
                  <div className="skeleton-shimmer h-7 w-14 shrink-0 rounded-full" />
                </li>
              ))}
            </ul>
          ) : sessions.length === 0 ? (
            <p className="py-4 text-sm text-[var(--muted)]">{t("settings:security.sessionsEmpty")}</p>
          ) : (
            <ul className="divide-y divide-[var(--line)]">
              {sessions.map((session) => {
                const isCurrent = getCurrentSessionId() === session.id;
                return (
                <li key={session.id} className="flex items-center gap-3 py-3">
                  <span className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-full ${isCurrent ? "bg-[var(--accent-soft)]" : "bg-[var(--surface-raised)]"}`}>
                    <Smartphone size={16} className={isCurrent ? "text-[var(--accent)]" : "text-[var(--muted)]"} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">
                      {deviceLabel(session)}
                      {isCurrent && <span className="ml-1.5 text-[11px] font-normal text-[var(--accent)]">{t("settings:security.thisDevice")}</span>}
                    </p>
                    <p className="truncate text-xs text-[var(--muted)]">
                      {maskIP(session.ip_address)} · {relativeTime(session.last_seen_at, now)}
                    </p>
                  </div>
                  <button
                    onClick={() => void handleRevokeSession(session.id)}
                    disabled={revokingId === session.id}
                    className="inline-flex h-8 shrink-0 items-center rounded-full border border-[var(--line)] px-3 text-xs font-medium transition hover:border-red-400 hover:text-red-500 disabled:opacity-50"
                  >
                    {revokingId === session.id ? <LoaderCircle size={13} className="animate-spin" /> : t("settings:security.revoke")}
                  </button>
                </li>
                );
              })}
            </ul>
          )}
          {sessions.length > 0 && (
            <div className="mt-4 flex items-center justify-between gap-3 border-t border-[var(--line)] pt-4">
              <p className="text-xs text-[var(--muted)]">{t("settings:security.sessionsRevokeAllHint")}</p>
              <button
                onClick={() => void handleRevokeAllSessions()}
                disabled={revokingAll}
                className="inline-flex h-8 shrink-0 items-center rounded-full border border-[var(--line)] px-3 text-xs font-medium transition hover:border-red-400 hover:text-red-500 disabled:opacity-50"
              >
                {revokingAll ? <LoaderCircle size={13} className="animate-spin" /> : t("settings:security.sessionsRevokeAll")}
              </button>
            </div>
          )}
        </Section>

        {/* OAuth 绑定登录方式 */}
        <Section title={t("settings:security.oauthTitle")} icon={<Link2 size={16} />}>
          {!hasOAuthSection ? (
            <p className="py-4 text-sm text-[var(--muted)]">
              {t("settings:security.oauthEmpty")}
            </p>
          ) : (
            <div className="space-y-3">
              {oauthMsg && (
                <p className={`rounded-xl px-4 py-3 text-sm ${oauthMsg.ok ? "bg-green-500/10 text-green-500" : "bg-red-500/10 text-red-500"}`}>{oauthMsg.text}</p>
              )}
              {identitiesLoading ? (
                <div className="space-y-3" aria-busy="true" aria-label={t("settings:security.oauthLoadingAria")}>
                  {Array.from({ length: 2 }).map((_, i) => (
                    <div key={i} className="flex items-center gap-3 rounded-xl border border-[var(--line)] bg-[var(--surface-raised)] px-4 py-3">
                      <div className="skeleton-shimmer h-5 w-5 shrink-0 rounded-full" />
                      <div className="min-w-0 flex-1 space-y-2">
                        <div className="skeleton-shimmer h-3.5 w-24 rounded-md" />
                        <div className="skeleton-shimmer h-3 w-40 rounded-md" />
                      </div>
                      <div className="skeleton-shimmer h-8 w-14 shrink-0 rounded-full" />
                    </div>
                  ))}
                </div>
              ) : (
                <>
                  {identities.map((id) => {
                    const key = `${id.provider}:${id.provider_id}`;
                    return (
                      <div key={key} className="flex items-center gap-3 rounded-xl border border-[var(--line)] bg-[var(--surface-raised)] px-4 py-3">
                        {id.provider === "github"
                          ? <Github size={20} className="shrink-0 text-[var(--muted)]" />
                          : <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--surface-raised)] text-xs font-bold text-[var(--muted)]">{providerBadge(t, id.provider)}</span>}
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium">{providerLabel(t, id.provider)}</p>
                          <p className="truncate text-xs text-[var(--muted)]">{id.email || t("settings:security.bound")}</p>
                        </div>
                        <button
                          onClick={() => void handleUnlinkIdentity(id.provider, id.provider_id)}
                          disabled={unlinkingId === key}
                          className="inline-flex h-8 shrink-0 items-center rounded-full border border-[var(--line)] px-3 text-xs font-medium transition hover:border-red-400 hover:text-red-500 disabled:opacity-50"
                        >
                          {unlinkingId === key ? <LoaderCircle size={13} className="animate-spin" /> : t("settings:security.unlink")}
                        </button>
                      </div>
                    );
                  })}
                  {availableProviders.length > 0 && (
                    <div className="flex flex-wrap gap-2 pt-1">
                      {availableProviders.map((p) => (
                        <button
                          key={p}
                          onClick={() => void handleLink(p)}
                          disabled={linkingProvider !== null}
                          className="inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--line)] px-4 text-sm font-medium transition hover:border-[var(--accent)] hover:text-[var(--accent)] disabled:opacity-50"
                        >
                          {linkingProvider === p ? <LoaderCircle size={14} className="animate-spin" /> : (p === "github" ? <Github size={15} /> : <span className="text-xs font-bold">{providerBadge(t, p)}</span>)}
                          {t("settings:security.linkProvider", { provider: providerLabel(t, p) })}
                        </button>
                      ))}
                    </div>
                  )}
                </>
              )}
            </div>
          )}
        </Section>
      </div>
    </main>
  );
}
