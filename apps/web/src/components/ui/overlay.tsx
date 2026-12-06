"use client";

import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useIsMobile, useMounted } from "./use-media";

/** 打开浮层时锁定 body 滚动（防止背景滚动 / iOS 穿透）。 */
export function useBodyScrollLock(active: boolean) {
  useEffect(() => {
    if (!active) return;
    const original = document.body.style.overflow;
    const padRight = window.innerWidth - document.documentElement.clientWidth;
    document.body.style.overflow = "hidden";
    if (padRight > 0) document.body.style.paddingRight = `${padRight}px`;
    return () => {
      document.body.style.overflow = original;
      document.body.style.paddingRight = "";
    };
  }, [active]);
}

const FOCUSABLE =
  'a[href],button:not([disabled]),textarea:not([disabled]),input:not([disabled]),select:not([disabled]),[tabindex]:not([tabindex="-1"])';

/** 焦点管理：打开时聚焦容器内首个可聚焦元素，Tab 在容器内循环，关闭后归还焦点。 */
function useFocusTrap(active: boolean, ref: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    if (!active) return;
    const previous = document.activeElement as HTMLElement | null;
    const container = ref.current;
    const first = container?.querySelector<HTMLElement>(FOCUSABLE);
    (first ?? container)?.focus();

    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Tab" || !container) return;
      const nodes = Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
        (n) => n.offsetParent !== null || n === document.activeElement
      );
      if (nodes.length === 0) return;
      const firstEl = nodes[0];
      const lastEl = nodes[nodes.length - 1];
      if (e.shiftKey && document.activeElement === firstEl) {
        e.preventDefault();
        lastEl.focus();
      } else if (!e.shiftKey && document.activeElement === lastEl) {
        e.preventDefault();
        firstEl.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      previous?.focus?.();
    };
  }, [active, ref]);
}

function useEscape(active: boolean, onClose: () => void) {
  useEffect(() => {
    if (!active) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [active, onClose]);
}

/** 居中模态对话框：统一层级、焦点管理、ESC / 遮罩关闭、背景滚动锁定。 */
export function Dialog({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  size = "md",
  ariaLabel,
}: {
  open: boolean;
  onClose: () => void;
  title?: string;
  description?: string;
  children?: ReactNode;
  footer?: ReactNode;
  size?: "sm" | "md" | "lg";
  ariaLabel?: string;
}) {
  const { t } = useI18n();
  const mounted = useMounted();
  const ref = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const descId = useId();
  useBodyScrollLock(open);
  useEscape(open, onClose);
  useFocusTrap(open, ref);

  if (!mounted || !open) return null;

  const width = size === "sm" ? "max-w-sm" : size === "lg" ? "max-w-2xl" : "max-w-lg";

  return createPortal(
    <div className="fixed inset-0 z-modal flex items-end justify-center p-0 sm:items-center sm:p-4">
      <div className="absolute inset-0 bg-overlay animate-[overlay-in_0.2s_ease-out]" onClick={onClose} aria-hidden />
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-label={ariaLabel ?? title}
        aria-labelledby={title ? titleId : undefined}
        aria-describedby={description ? descId : undefined}
        tabIndex={-1}
        className={`relative flex max-h-[92dvh] w-full ${width} flex-col overflow-hidden rounded-t-3xl bg-surface-raised shadow-lg animate-scale-in sm:rounded-3xl`}
      >
        {(title || description) && (
          <div className="flex items-start justify-between gap-4 px-6 pt-5 pb-3">
            <div className="min-w-0">
              {title && (
                <h2 id={titleId} className="text-safe text-[17px] font-semibold tracking-tight text-foreground">
                  {title}
                </h2>
              )}
              {description && (
                <p id={descId} className="text-safe mt-1 text-[13px] leading-relaxed text-muted">
                  {description}
                </p>
              )}
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label={t("common.close")}
              className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-muted transition hover:bg-surface"
            >
              <X size={18} />
            </button>
          </div>
        )}
        {children && <div className="min-h-0 flex-1 overflow-y-auto px-6 pb-2">{children}</div>}
        {footer && (
          <div className="flex items-center justify-end gap-3 border-t border-line px-6 py-4 pb-safe">
            {footer}
          </div>
        )}
        {!footer && !title && (
          <button
            type="button"
            onClick={onClose}
            aria-label={t("common.close")}
            className="absolute right-3 top-3 flex h-9 w-9 items-center justify-center rounded-full text-muted transition hover:bg-surface"
          >
            <X size={18} />
          </button>
        )}
      </div>
    </div>,
    document.body
  );
}

/** 底部面板（移动端弹出层 / ActionSheet 容器）：自动避开安全区，内容可滚动。 */
export function BottomSheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title?: string;
  children: ReactNode;
}) {
  const { t } = useI18n();
  const mounted = useMounted();
  const ref = useRef<HTMLDivElement>(null);
  useBodyScrollLock(open);
  useEscape(open, onClose);
  useFocusTrap(open, ref);

  if (!mounted || !open) return null;

  return createPortal(
    <div className="fixed inset-0 z-sheet flex items-end justify-center">
      <div className="absolute inset-0 bg-overlay animate-[overlay-in_0.2s_ease-out]" onClick={onClose} aria-hidden />
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        className="sheet-panel animate-slide-up"
      >
        <div className="sheet-grabber" />
        <div className="flex items-center justify-between px-4 pb-1">
          {title ? (
            <span className="truncate text-[15px] font-semibold text-foreground">{title}</span>
          ) : (
            <span />
          )}
          <button
            type="button"
            onClick={onClose}
            aria-label={t("common.close")}
            className="flex h-9 w-9 items-center justify-center rounded-full text-muted transition hover:bg-surface"
          >
            <X size={18} />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
      </div>
    </div>,
    document.body
  );
}

/** 危险操作确认：说明后果，danger 变体用错误色强调。 */
export function ConfirmDialog({
  open,
  onClose,
  onConfirm,
  title,
  message,
  confirmLabel,
  cancelLabel,
  variant = "default",
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: "danger" | "default";
}) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const run = useCallback(async () => {
    if (busy) return;
    setBusy(true);
    try {
      await onConfirm();
      onClose();
    } finally {
      setBusy(false);
    }
  }, [busy, onConfirm, onClose]);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={title}
      size="sm"
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            className="touch-target rounded-full bg-surface px-5 text-sm font-medium text-foreground transition hover:bg-surface-sunken"
          >
            {cancelLabel ?? t("common.cancel")}
          </button>
          <button
            type="button"
            onClick={run}
            disabled={busy}
            className={`touch-target rounded-full px-5 text-sm font-semibold text-white transition disabled:opacity-60 ${
              variant === "danger" ? "bg-error hover:brightness-110" : "bg-accent hover:brightness-110"
            }`}
          >
            {confirmLabel ?? t("common.confirm")}
          </button>
        </>
      }
    >
      <p className="text-safe pb-2 text-[14px] leading-relaxed text-muted">{message}</p>
    </Dialog>
  );
}

/** 轻量浮层气泡：点击外部 / ESC 关闭，自动在锚点上下翻转避让视口。 */
export function Popover({
  trigger,
  children,
  align = "start",
  ariaLabel,
  className = "",
}: {
  trigger: ReactNode;
  children: ReactNode;
  align?: "start" | "center" | "end";
  ariaLabel?: string;
  className?: string;
}) {
  const mounted = useMounted();
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const anchorRef = useRef<HTMLSpanElement>(null);
  const popRef = useRef<HTMLDivElement>(null);
  const [style, setStyle] = useState<React.CSSProperties>({});

  useEscape(open, () => setOpen(false));

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (
        !anchorRef.current?.contains(target) &&
        !popRef.current?.contains(target)
      ) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  useEffect(() => {
    if (!open || isMobile) return;
    const rect = anchorRef.current?.getBoundingClientRect();
    const pop = popRef.current?.getBoundingClientRect();
    if (!rect || !pop) return;
    const gap = 8;
    const left =
      align === "end"
        ? rect.right - pop.width
        : align === "center"
          ? rect.left + rect.width / 2 - pop.width / 2
          : rect.left;
    const below = window.innerHeight - rect.bottom - gap;
    const above = rect.top - gap;
    const top = below >= pop.height || below >= above ? rect.bottom + gap : rect.top - pop.height - gap;
    setStyle({
      position: "fixed",
      left: Math.max(8, Math.min(left, window.innerWidth - pop.width - 8)),
      top: Math.max(8, Math.min(top, window.innerHeight - pop.height - 8)),
    });
  }, [open, isMobile, align]);

  return (
    <>
      <span ref={anchorRef} className={`contents ${className}`} aria-label={ariaLabel}>
        <span onClick={() => setOpen((o) => !o)} className="contents">
          {trigger}
        </span>
      </span>
      {open && mounted && (
        <>
          {isMobile && <div className="fixed inset-0 z-popover" onClick={() => setOpen(false)} aria-hidden />}
          <div
            ref={popRef}
            role="dialog"
            data-popover-content=""
            style={isMobile ? undefined : style}
            className={
              isMobile
                ? "z-popover"
                : "z-popover max-w-[min(360px,calc(100vw-24px))] rounded-2xl border border-line bg-surface-raised p-3 shadow-lg glass-thin animate-scale-in"
            }
          >
            {children}
          </div>
        </>
      )}
    </>
  );
}
