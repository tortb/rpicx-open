"use client";

import { useEffect, useRef, type ReactNode } from "react";

type Props = {
  open: boolean;
  title: string;
  message: string;
  onConfirm: () => void;
  onCancel: () => void;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: "danger" | "default";
  children?: ReactNode;
};

export default function Dialog({
  open,
  title,
  message,
  onConfirm,
  onCancel,
  confirmLabel = "确定",
  cancelLabel = "取消",
  variant = "default",
  children,
}: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    if (open) {
      dialogRef.current?.showModal();
    } else {
      dialogRef.current?.close();
    }
  }, [open]);

  const confirmClass = variant === "danger"
    ? "bg-error hover:brightness-110 text-white"
    : "bg-accent hover:brightness-110 text-white";

  return (
    <dialog
      ref={dialogRef}
      onClose={onCancel}
      className="m-auto max-h-[calc(100dvh-3rem)] overflow-y-auto rounded-xl border border-line bg-surface-raised p-0 shadow-[var(--shadow)] backdrop:bg-black/50 open:flex open:flex-col"
    >
      <div className="px-6 pt-6 pb-4">
        <h3 className="text-lg font-bold text-foreground">{title}</h3>
        <p className="mt-2 text-sm text-muted">{message}</p>
        {children && <div className="mt-4">{children}</div>}
      </div>
      <div className="flex justify-end gap-3 border-t border-line px-6 py-4">
        <button
          onClick={onCancel}
          className="rounded-full bg-surface px-4 py-2 text-sm font-medium text-foreground transition hover:bg-line"
        >
          {cancelLabel}
        </button>
        <button onClick={onConfirm} className={`rounded-full px-4 py-2 text-sm font-medium transition ${confirmClass}`}>
          {confirmLabel}
        </button>
      </div>
    </dialog>
  );
}
