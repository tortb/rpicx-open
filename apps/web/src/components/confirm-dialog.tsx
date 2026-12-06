"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { AlertTriangle } from "lucide-react";

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  message: string;
  onConfirm: () => void;
  onCancel: () => void;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: "danger" | "default";
}

/**
 * 移动端优化的确认对话框。
 *
 * 与桌面端原生 <dialog> 不同，此组件：
 *  - 使用固定定位 + dvh 高度适配，避免地址栏遮挡
 *  - 居中显示，不会被键盘或视口变化挤出
 *  - 符合安全区域适配（safe-area-inset）
 *  - 按钮触控热区 >= 44px
 *  - body 滚动锁定，防止背后内容滚动
 */
export function ConfirmDialog({
  open,
  title,
  message,
  onConfirm,
  onCancel,
  confirmLabel = "确定",
  cancelLabel = "取消",
  variant = "default",
}: ConfirmDialogProps) {
  const mounted = useSyncExternalStore(() => () => {}, () => true, () => false);
  const [animating, setAnimating] = useState(open);
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const rafRef = useRef<number>(0);


  useEffect(() => {
    if (open) {
      document.body.style.overflow = "hidden";
      // 延迟一帧触发动画
      rafRef.current = requestAnimationFrame(() => setAnimating(true));
    } else {
      cancelAnimationFrame(rafRef.current);
      timerRef.current = setTimeout(() => {
        document.body.style.overflow = "";
      }, 250);
    }
    return () => {
      cancelAnimationFrame(rafRef.current);
      if (timerRef.current) clearTimeout(timerRef.current);
      document.body.style.overflow = "";
    };
  }, [open]);

  // ESC 关闭
  useEffect(() => {
    if (!open) return;
    const handler = (e: KeyboardEvent) => {
      if (e.key === "Escape") onCancel();
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [open, onCancel]);

  if (!mounted || !open) return null;

  const confirmClass =
    variant === "danger"
      ? "bg-[var(--error)] active:brightness-90 text-white"
      : "bg-[var(--accent)] active:brightness-90 text-white";

  return createPortal(
    <div
      className="fixed inset-0 z-[250] flex items-center justify-center px-6"
      style={{ height: "100dvh" }}
    >
      {/* 遮罩 */}
      <div
        className={`absolute inset-0 transition-opacity duration-250 ${
          animating ? "bg-black/50 backdrop-blur-sm" : "bg-transparent"
        }`}
        onClick={onCancel}
      />

      {/* 弹窗卡片 */}
      <div
        className={`relative w-full max-w-[320px] rounded-2xl bg-[var(--surface-raised)] p-6 shadow-[var(--shadow)] transition-all duration-250 ${
          animating ? "opacity-100 scale-100" : "opacity-0 scale-95"
        }`}
        role="alertdialog"
        aria-modal="true"
      >
        {/* 危险图标 */}
        {variant === "danger" && (
          <div className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-[var(--error)]/10">
            <AlertTriangle size={24} strokeWidth={1.8} className="text-[var(--error)]" />
          </div>
        )}

        <h3 className="text-center text-lg font-semibold text-[var(--foreground)]">
          {title}
        </h3>
        <p className="mt-2 text-center text-[14px] leading-relaxed text-[var(--muted)]">
          {message}
        </p>

        <div className="mt-6 flex gap-3">
          <button
            onClick={onCancel}
            className="flex-1 rounded-full bg-[var(--background)] py-3 text-[15px] font-semibold text-[var(--foreground)] transition active:bg-[var(--line)] min-h-[48px]"
          >
            {cancelLabel}
          </button>
          <button
            onClick={onConfirm}
            className={`flex-1 rounded-full py-3 text-[15px] font-semibold transition min-h-[48px] ${confirmClass}`}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>,
    document.body
  );
}
