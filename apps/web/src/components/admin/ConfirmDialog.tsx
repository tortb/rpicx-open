"use client";

import { ReactNode, useEffect } from "react";
import { useI18n } from "@/lib/i18n/provider";

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description?: ReactNode;
  confirmText?: string;
  cancelText?: string;
  danger?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmText,
  cancelText,
  danger,
  busy,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const { t } = useI18n();
  const confirmLabel = confirmText ?? t("admin:shared.defaultConfirm");
  const cancelLabel = cancelText ?? t("admin:shared.defaultCancel");
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onCancel();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onCancel]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/30" onClick={onCancel} />
      <div
        role="dialog"
        aria-modal="true"
        className="relative w-full max-w-sm rounded-xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]"
      >
        <h3 className="text-[16px] font-semibold text-foreground">{title}</h3>
        {description && <div className="mt-2 text-[13px] leading-relaxed text-muted">{description}</div>}
        <div className="mt-5 flex justify-end gap-2">
          <button
            type="button"
            onClick={onCancel}
            disabled={busy}
            className="rounded-lg border border-line px-3 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface disabled:opacity-50"
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            onClick={onConfirm}
            disabled={busy}
            className={`rounded-lg px-3 py-2 text-[13px] font-medium text-white transition-colors disabled:opacity-50 ${
              danger ? "bg-error hover:bg-error/90" : "bg-accent hover:bg-accent/90"
            }`}
          >
            {busy ? t("admin:shared.busy") : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
