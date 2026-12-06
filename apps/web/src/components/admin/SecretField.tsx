"use client";

import { Check, Copy, Eye, EyeOff } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useState } from "react";

interface SecretFieldProps {
  value: string;
  className?: string;
  revealLabel?: string;
  hideLabel?: string;
  copyLabel?: string;
}

export function SecretField({ value, className = "" }: SecretFieldProps) {
  const { t } = useI18n();
  const [revealed, setRevealed] = useState(false);
  const [copied, setCopied] = useState(false);

  const masked = value ? "•".repeat(Math.min(Math.max(value.length, 12), 32)) : "—";
  const display = revealed ? value : masked;

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard unavailable */
    }
  };

  return (
    <div className={`inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-2 py-1 font-mono text-[12px] text-foreground ${className}`}>
      <span className="select-none break-all">{display}</span>
      <button
        type="button"
        onClick={() => setRevealed((v) => !v)}
        className="text-muted transition-colors hover:text-foreground"
        title={t(revealed ? "admin:shared.hide" : "admin:shared.show")}
      >
        {revealed ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
      </button>
      <button type="button" onClick={copy} className="text-muted transition-colors hover:text-foreground" title={t("admin:shared.copy")}>
        {copied ? <Check className="h-3.5 w-3.5 text-success" /> : <Copy className="h-3.5 w-3.5" />}
      </button>
    </div>
  );
}
