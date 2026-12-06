"use client";

import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import { ROUTES } from "@/lib/routes";
import { ArrowLeft, LoaderCircle, CheckCircle2 } from "lucide-react";
import { useState, useEffect, useRef, Suspense } from "react";
import { resetPassword, RESET_CODE_STORAGE_KEY } from "@/lib/auth";
import { PasswordField } from "@/components/password-field";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { useI18n } from "@/lib/i18n/provider";

function ResetPasswordInner() {
  const { t } = useI18n();
  const params = useSearchParams();
  const router = useRouter();
  const email = params.get("email") || "";
  // 验证码不参与渲染，用 ref 承接一次性读取结果，避免在 effect 里同步 setState
  const codeRef = useRef("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  // 一次性验证码从 sessionStorage 读取并立即清除；兼容旧链接中的 ?code=，
  // 读到后马上从地址栏抹掉（前端审查 L3：验证码不进浏览器历史/日志）。
  useEffect(() => {
    const legacy = params.get("code") || "";
    if (legacy) {
      codeRef.current = legacy;
      const url = new URL(window.location.href);
      url.searchParams.delete("code");
      window.history.replaceState({}, "", url.toString());
      return;
    }
    try {
      const stored = window.sessionStorage.getItem(RESET_CODE_STORAGE_KEY) || "";
      if (stored) {
        window.sessionStorage.removeItem(RESET_CODE_STORAGE_KEY);
        codeRef.current = stored;
      }
    } catch { /* 隐私模式下没有 sessionStorage：用户需返回上一步重试 */ }
  }, [params]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!codeRef.current) { setError(t("auth:form.errCode")); return; }
    if (!password || password.length < 10) { setError(t("auth:form.passwordHint")); return; }
    if (password !== confirm) { setError(t("auth:form.errMismatch")); return; }
    setLoading(true); setError(null);
    try {
      await resetPassword(email, codeRef.current, password);
      setDone(true);
      setTimeout(() => router.push(ROUTES.login), 1200);
    } catch (e2) { setError((e2 as Error).message); }
    finally { setLoading(false); }
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-[var(--background)] px-6 py-12 text-[var(--foreground)]">
      <div className="w-full max-w-[420px]">
        {/* Spec 17-6：重置密码页是公开页，语言入口与其它认证页一致 */}
        <div className="mb-4 flex justify-end">
          <PublicLocaleNav />
        </div>
        <Link href={ROUTES.login} className="mb-16 inline-flex items-center gap-2 text-sm text-[var(--muted)] transition hover:text-[var(--foreground)]"><ArrowLeft size={16} /> {t("auth:backToLogin")}</Link>
        <h1 className="text-4xl font-semibold tracking-[-0.05em]">{t("auth:reset.title")}</h1>
        <p className="mt-4 text-[var(--muted)]">{email ? t("auth:reset.descWithEmail", { email }) : t("auth:reset.descNoEmail")}</p>

        {done ? (
          <div className="mt-10 flex flex-col items-center gap-3">
            <CheckCircle2 size={40} className="text-green-500" />
            <p className="text-sm text-[var(--muted)]">{t("auth:reset.doneNotice")}</p>
          </div>
        ) : (
          <form onSubmit={submit} className="mt-10 space-y-4">
            <div>
              <PasswordField value={password} onChange={setPassword} placeholder={t("auth:reset.newPasswordPh")} autoFocus />
              <p className="mt-1.5 text-xs text-[var(--muted)]">{t("auth:form.passwordHint")}</p>
            </div>
            <PasswordField value={confirm} onChange={setConfirm} placeholder={t("auth:form.confirmPassword")} />
            {error && <p role="alert" className="rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-500">{error}</p>}
            <button disabled={loading} className="flex h-12 w-full items-center justify-center gap-2 rounded-full bg-[var(--accent)] font-semibold text-white transition hover:brightness-105 disabled:opacity-60">{loading && <LoaderCircle size={17} className="animate-spin" />} {t("auth:reset.submit")}</button>
          </form>
        )}
      </div>
    </main>
  );
}

export default function ResetPasswordPage() {
  return <Suspense fallback={<div className="flex min-h-screen items-center justify-center"><LoaderCircle className="animate-spin text-[var(--accent)]" size={28} /></div>}><ResetPasswordInner /></Suspense>;
}
