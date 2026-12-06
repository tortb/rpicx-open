"use client";

import { FormEvent, Suspense, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ArrowLeft, ShieldCheck } from "lucide-react";
import { verifyMFA } from "@/lib/auth";
import { ROUTES } from "@/lib/routes";
import { hardNavigate } from "@/lib/navigation";
import { useI18n } from "@/lib/i18n/provider";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { Button, Field, TextInput } from "@/components/ui/primitives";

function TwoFAForm() {
  const searchParams = useSearchParams();
  const { t } = useI18n();
  const challenge = searchParams.get("challenge") ?? "";
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const missingContext = !challenge;

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    // 提交中直接返回 + 按钮 disabled：防重复提交
    if (loading) return;
    if (code.trim().length < 6) { setError(t("auth:mfa.errCode")); return; }
    setError(""); setLoading(true);
    try {
      await verifyMFA(challenge, code.trim());
      hardNavigate(ROUTES.library);
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : t("auth:mfa.fallback"));
    } finally {
      setLoading(false);
    }
  }

  return (
    <main className="flex min-h-dvh animate-page-enter flex-col items-center justify-center bg-background px-5 py-10 pb-safe text-foreground">
      <div className="w-full max-w-[420px]">
        {/* Spec 17-6：二次验证页也提供语言入口（登录流程中途仍需能换语言） */}
        <div className="mb-4 flex justify-end">
          <PublicLocaleNav />
        </div>
        <Link href={ROUTES.login} className="mb-10 inline-flex min-h-9 items-center gap-2 text-sm text-muted transition hover:text-foreground">
          <ArrowLeft size={16} /> {t("auth:mfa.back")}
        </Link>
        <p className="mb-4 text-xs font-semibold uppercase tracking-[0.14em] text-accent">Rpicx</p>
        <h1 className="text-2xl font-semibold tracking-[-0.025em] text-safe">{t("auth:mfa.title")}</h1>
        <p className="mt-2 text-sm leading-relaxed text-muted text-safe">{t("auth:mfa.desc")}</p>

        <form onSubmit={onSubmit} noValidate className="card-surface mt-8 space-y-4 p-5 sm:p-7">
          <Field label={t("auth:mfa.label")} htmlFor="mfa-code" error={error}>
            <TextInput
              id="mfa-code"
              autoFocus
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              pattern="[0-9]{6}"
              value={code}
              onChange={(event) => { setCode(event.target.value.replace(/\D/g, "")); setError(""); }}
              invalid={Boolean(error)}
              className="h-12 text-center text-xl tracking-[0.5em]"
              placeholder="000000"
            />
          </Field>
          {missingContext && (
            <p role="alert" className="text-safe rounded-xl bg-error-soft px-4 py-3 text-sm text-error">{t("auth:mfa.invalid")}</p>
          )}
          <Button type="submit" size="lg" loading={loading} disabled={loading || missingContext} className="w-full rounded-full">
            {t("auth:mfa.submit")}
          </Button>
          <div className="flex items-center justify-center gap-1.5 pt-1 text-xs text-muted text-safe">
            <ShieldCheck size={13} /> {t("auth:mfa.hint")}
          </div>
        </form>
      </div>
    </main>
  );
}

export default function Login2FAPage() {
  return (
    <Suspense fallback={<div className="flex min-h-dvh items-center justify-center"><div className="skeleton-shimmer h-12 w-full max-w-[420px] rounded-2xl" /></div>}>
      <TwoFAForm />
    </Suspense>
  );
}
