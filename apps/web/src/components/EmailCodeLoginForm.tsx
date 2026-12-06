"use client";

import { useState, useRef, useEffect, useCallback } from "react";
import { LoaderCircle, MailCheck } from "lucide-react";
import { sendEmailCode, loginWithEmailCode } from "@/lib/auth";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 邮箱验证码登录/注册（FE-20.2）。同一组件复用于登录与注册场景：全新邮箱走验证码
 * 流程后直接完成注册并返回登录态；已有邮箱直接登录到已有账号（BE-20.4 统一流程）。
 */
export function EmailCodeLoginForm({
  onSuccess,
}: {
  onSuccess: () => void;
}) {
  const { t } = useI18n();
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setInterval> | undefined>(undefined);

  useEffect(() => () => { if (timer.current) clearInterval(timer.current); }, []);

  const startCountdown = () => {
    setCountdown(60);
    timer.current = setInterval(() => {
      setCountdown(c => {
        if (c <= 1) { if (timer.current) clearInterval(timer.current); return 0; }
        return c - 1;
      });
    }, 1000);
  };

  const sendCode = useCallback(async () => {
    if (!email) { setError(t("auth:form.errEmail")); return; }
    if (countdown > 0) return;
    setLoading(true); setError(null);
    try {
      await sendEmailCode(email, "login");
      setInfo(t("auth:form.codeSentEmail"));
      startCountdown();
    } catch (e) { setError((e as Error).message); }
    finally { setLoading(false); }
  }, [email, countdown, t]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !code) { setError(t("auth:form.errBindFields")); return; }
    setLoading(true); setError(null);
    try {
      // 直接走"验证码即注册即登录"统一流程，无需先 verify 再 login。
      await loginWithEmailCode(email, code);
      onSuccess();
    } catch (e) { setError((e as Error).message); }
    finally { setLoading(false); }
  };

  return (
    <form onSubmit={submit} className="space-y-3">
      <input
        type="email"
        value={email}
        onChange={e => setEmail(e.target.value)}
        placeholder={t("auth:form.email")}
        className="w-full rounded-xl border border-line bg-surface px-4 py-3 text-sm outline-none focus:border-accent"
      />
      <div className="flex gap-2">
        <input
          value={code}
          onChange={e => setCode(e.target.value)}
          placeholder={t("auth:form.codeEmailPh")}
          className="flex-1 rounded-xl border border-line bg-surface px-4 py-3 text-sm outline-none focus:border-accent"
        />
        <button
          type="button"
          onClick={sendCode}
          disabled={countdown > 0 || loading}
          className="inline-flex items-center gap-1.5 rounded-xl border border-line px-4 py-3 text-sm font-medium transition hover:border-accent disabled:opacity-50"
        >
          {loading ? <LoaderCircle size={15} className="animate-spin" /> : <MailCheck size={15} />}
          {countdown > 0 ? `${countdown}s` : t("auth:form.getCode")}
        </button>
      </div>

      {error && <p className="text-sm text-red-500">{error}</p>}
      {info && <p className="text-sm text-green-500">{info}</p>}

      <button
        type="submit"
        disabled={loading}
        className="w-full rounded-xl bg-accent py-3 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
      >
        {loading ? <LoaderCircle size={16} className="mx-auto animate-spin" /> : t("auth:emailCode.submit")}
      </button>
    </form>
  );
}
