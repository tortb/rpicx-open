"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { AlertTriangle, LoaderCircle, MailCheck } from "lucide-react";
import { ROUTES } from "@/lib/routes";
import { completeOAuthRegistration, sendEmailCode } from "@/lib/auth";
import { hardNavigate } from "@/lib/navigation";
import { useI18n } from "@/lib/i18n/provider";

// 授权方名称 → auth 命名空间的文案键（未知枚举回落到通用说法）
const PROVIDER_KEYS: Record<string, string> = { wechat: "auth:complete.providerWechat", qq: "auth:complete.providerQq" };

// 微信/QQ 授权不返回邮箱：授权成功后跳转到本页补充并验证邮箱，完成账号创建/绑定。
export default function AuthCompletePage() {
  const { t } = useI18n();
  const [token, setToken] = useState("");
  const [provider, setProvider] = useState("");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const [loading, setLoading] = useState(false);
  const timer = useRef<ReturnType<typeof setInterval> | undefined>(undefined);

  useEffect(() => () => { if (timer.current) clearInterval(timer.current); }, []);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    Promise.resolve().then(() => {
      setToken(params.get("token") ?? "");
      setProvider(params.get("provider") ?? "");
    });
  }, []);

  const startCountdown = () => {
    setCountdown(60);
    timer.current = setInterval(() => {
      setCountdown(c => { if (c <= 1) { clearInterval(timer.current); return 0; } return c - 1; });
    }, 1000);
  };

  const handleSendCode = async () => {
    if (!email) { setError(t("auth:form.errEmailCode")); return; }
    if (countdown > 0) return;
    setError(""); setInfo("");
    try {
      await sendEmailCode(email, "login");
      setInfo(t("auth:form.codeSentEmail"));
      startCountdown();
    } catch (e) { setError((e as Error).message); }
  };

  const handleSubmit = async () => {
    if (!token) { setError(t("auth:complete.errSession")); return; }
    if (!email || !code) { setError(t("auth:form.errBindFields")); return; }
    setError(""); setLoading(true);
    try {
      await completeOAuthRegistration(token, email, code);
      hardNavigate(ROUTES.library);
    } catch (e) {
      setError(e instanceof Error ? e.message : t("auth:form.errFallback"));
    } finally {
      setLoading(false);
    }
  };

  const inputCls = "h-11 w-full rounded-xl border border-[var(--line)] bg-[var(--surface)] px-4 text-sm outline-none transition focus:border-[var(--accent)] focus:ring-1 focus:ring-[var(--accent)]";
  const providerLabel = t(PROVIDER_KEYS[provider] ?? "auth:complete.providerOther");

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-[var(--background)] px-6 py-12 text-[var(--foreground)]">
      <div className="w-full max-w-[460px]">
        <div className="mb-10 text-center">
          <p className="text-xs font-semibold uppercase tracking-[0.14em] text-[var(--accent)]">Rpicx</p>
          <h1 className="mt-2 text-2xl font-semibold tracking-[-0.025em]">{t("auth:complete.title")}</h1>
          <p className="mt-2 text-[15px] leading-relaxed text-[var(--muted)]">
            {t("auth:complete.desc", { provider: providerLabel })}
          </p>
        </div>

        <div className="rounded-xl border border-[var(--line)] bg-[var(--surface-raised)] p-6 sm:p-8">
          <div className="mb-4">
            <span className="mb-1.5 block text-sm font-medium text-[var(--muted)]">{t("auth:form.email")}</span>
            <input type="email" value={email} onChange={e => setEmail(e.target.value)}
              className={inputCls} placeholder="name@example.com" />
          </div>

          <div className="flex gap-2">
            <input value={code} onChange={e => setCode(e.target.value)}
              placeholder={t("auth:form.codeEmailPh")} className={`flex-1 ${inputCls}`} />
            <button type="button" onClick={handleSendCode} disabled={countdown > 0 || loading}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[var(--line)] px-4 py-3 text-sm font-medium transition hover:border-[var(--accent)] disabled:opacity-50">
              {loading ? <LoaderCircle size={15} className="animate-spin" /> : <MailCheck size={15} />}
              {countdown > 0 ? `${countdown}s` : t("auth:form.getCode")}
            </button>
          </div>

          {info && <p className="mt-4 text-sm text-green-500">{info}</p>}
          {error && <p role="alert" className="mt-4 rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-500">{error}</p>}

          <button type="button" onClick={handleSubmit} disabled={loading}
            className="mt-4 flex h-11 w-full items-center justify-center gap-2 rounded-full bg-[var(--accent)] text-[15px] font-semibold text-white shadow-sm transition hover:brightness-105 disabled:cursor-wait disabled:opacity-60">
            {loading && <LoaderCircle size={17} className="animate-spin" />}
            {t("auth:complete.submit")}
          </button>

          {!token && (
            <p className="mt-4 flex items-center justify-center gap-1.5 text-sm text-amber-500">
              <AlertTriangle size={15} /> {t("auth:complete.expired")}
              <Link href={ROUTES.login} className="font-medium text-[var(--accent)]">{t("auth:complete.relogin")}</Link>
            </p>
          )}
        </div>
      </div>
    </main>
  );
}
