"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { ROUTES } from "@/lib/routes";
import { ArrowLeft, LoaderCircle, MailCheck } from "lucide-react";
import { useState } from "react";
import { sendEmailCode, RESET_CODE_STORAGE_KEY } from "@/lib/auth";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { useI18n } from "@/lib/i18n/provider";

export default function ForgotPasswordPage() {
  const { t } = useI18n();
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sent, setSent] = useState(false);

  const send = async () => {
    if (!email || countdown > 0) return;
    setLoading(true); setError(null);
    try {
      await sendEmailCode(email, "password");
      setSent(true); setCountdown(60);
      const timer = setInterval(() => setCountdown(c => (c <= 1 ? (clearInterval(timer), 0) : c - 1)), 1000);
    } catch (e) { setError((e as Error).message); }
    finally { setLoading(false); }
  };

  const next = () => {
    if (!code) { setError(t("auth:form.errCode")); return; }
    // 验证码只进 sessionStorage，不进 URL（前端审查 L3）。
    try { window.sessionStorage.setItem(RESET_CODE_STORAGE_KEY, code); } catch { /* 隐私模式：退化为本页停留 */ }
    router.replace(`${ROUTES.resetPassword}?email=${encodeURIComponent(email)}`);
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-[var(--background)] px-6 py-12 text-[var(--foreground)]">
      <div className="w-full max-w-[420px]">
        {/* Spec 17-6：找回密码同样是公开页，需要语言入口 */}
        <div className="mb-4 flex justify-end">
          <PublicLocaleNav />
        </div>
        <Link href={ROUTES.login} className="mb-16 inline-flex items-center gap-2 text-sm text-[var(--muted)] transition hover:text-[var(--foreground)]"><ArrowLeft size={16} /> {t("auth:backToLogin")}</Link>
        <h1 className="text-4xl font-semibold tracking-[-0.05em]">{t("auth:forgot.title")}</h1>
        <p className="mt-4 text-[var(--muted)]">{t("auth:forgot.desc")}</p>

        <div className="mt-10 space-y-4">
          <input type="email" value={email} onChange={e => setEmail(e.target.value)} disabled={sent} placeholder={t("auth:form.email")} className="h-12 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)] disabled:opacity-50" />
          {sent && (
            <div className="flex gap-2">
              <input value={code} onChange={e => setCode(e.target.value)} placeholder={t("auth:form.codeEmailPh")} className="flex-1 h-12 rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 outline-none transition focus:border-[var(--accent)]" />
              <button type="button" onClick={send} disabled={countdown > 0 || loading} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--line)] px-4 text-sm font-medium transition hover:border-[var(--accent)] disabled:opacity-50">{loading ? <LoaderCircle size={15} className="animate-spin" /> : <MailCheck size={15} />}{countdown > 0 ? `${countdown}s` : t("auth:forgot.resend")}</button>
            </div>
          )}
          {error && <p role="alert" className="rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-500">{error}</p>}

          {!sent ? (
            <button onClick={send} disabled={loading} className="flex h-12 w-full items-center justify-center gap-2 rounded-full bg-[var(--accent)] font-semibold text-white transition hover:brightness-105 disabled:opacity-60">{loading && <LoaderCircle size={17} className="animate-spin" />} {t("auth:forgot.sendCode")}</button>
          ) : (
            <button onClick={next} className="flex h-12 w-full items-center justify-center rounded-full bg-[var(--accent)] font-semibold text-white transition hover:brightness-105">{t("auth:forgot.next")}</button>
          )}
        </div>
      </div>
    </main>
  );
}
