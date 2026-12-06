"use client";

import { useEffect, useState } from "react";
import { LoaderCircle, CheckCircle2, AlertTriangle } from "lucide-react";
import { ROUTES } from "@/lib/routes";
import { exchangeOAuthTicket } from "@/lib/auth";
import { hardNavigate } from "@/lib/navigation";
import { useI18n } from "@/lib/i18n/provider";

type CallbackMessage = "loading" | "success" | "missingTicket" | "invalidTicket";

export default function AuthCallbackPage() {
  const { t } = useI18n();
  const [status, setStatus] = useState<"loading" | "ok" | "error">("loading");
  // 状态里存文案键而不是成品文案：切语言时提示语跟着换，effect 也不必因 t 重跑换票。
  const [message, setMessage] = useState<CallbackMessage>("loading");

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const ticket = params.get("ticket");

    void (async () => {
      if (!ticket) {
        setStatus("error");
        setMessage("missingTicket");
        return;
      }
      try {
        await exchangeOAuthTicket(ticket);
        setStatus("ok");
        setMessage("success");
        window.history.replaceState({}, "", ROUTES.authCallback);
        setTimeout(() => { hardNavigate(ROUTES.library); }, 600);
      } catch {
        setStatus("error");
        setMessage("invalidTicket");
      }
    })();
  }, []);

  const messageText: Record<CallbackMessage, string> = {
    loading: t("auth:callback.loading"),
    success: t("auth:callback.success"),
    missingTicket: t("auth:callback.missingTicket"),
    invalidTicket: t("auth:callback.invalidTicket"),
  };

  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-[var(--background)] px-6 text-[var(--foreground)]">
      {status === "loading" && <LoaderCircle className="animate-spin text-[var(--accent)]" size={32} />}
      {status === "ok" && <CheckCircle2 className="text-green-500" size={32} />}
      {status === "error" && <AlertTriangle className="text-amber-500" size={32} />}
      <p className="text-sm text-[var(--muted)]">{messageText[message]}</p>
      {status === "error" && (
        <a href={ROUTES.login} className="mt-2 text-sm font-medium text-[var(--accent)]">{t("auth:backToLogin")}</a>
      )}
    </main>
  );
}
