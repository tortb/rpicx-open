"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useMounted } from "./use-media";

export type ToastType = "success" | "error" | "info" | "warning";

type ToastAction = { label: string; onClick: () => void };

type ToastItem = {
  id: number;
  type: ToastType;
  message: string;
  action?: ToastAction;
  duration: number;
};

type ToastOptions = { action?: ToastAction; duration?: number };

export type ToastApi = {
  toast: (message: string, type?: ToastType, options?: ToastOptions) => void;
  success: (message: string, options?: ToastOptions) => void;
  error: (message: string, options?: ToastOptions) => void;
  info: (message: string, options?: ToastOptions) => void;
  warning: (message: string, options?: ToastOptions) => void;
  /** 带「撤销」操作的成功提示（用于删除等可回退操作）。 */
  withUndo: (message: string, onUndo: () => void, undoLabel?: string) => void;
  dismiss: (id: number) => void;
};

const ToastContext = createContext<ToastApi | null>(null);

/** 统一 Toast API：成功/失败/提示/警告，支持操作按钮与撤销。 */
export function useToast(): ToastApi {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error("useToast must be used within <ToastProvider>");
  return ctx;
}

const ICONS: Record<ToastType, typeof CheckCircle2> = {
  success: CheckCircle2,
  error: AlertCircle,
  warning: AlertTriangle,
  info: Info,
};

const ICON_COLOR: Record<ToastType, string> = {
  success: "text-success",
  error: "text-error",
  warning: "text-warning",
  info: "text-info",
};

let counter = 0;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const timers = useRef(new Map<number, ReturnType<typeof setTimeout>>());

  const dismiss = useCallback((id: number) => {
    setItems((its) => its.filter((i) => i.id !== id));
    const t = timers.current.get(id);
    if (t) {
      clearTimeout(t);
      timers.current.delete(id);
    }
  }, []);

  const push = useCallback(
    (message: string, type: ToastType, options?: ToastOptions) => {
      const id = ++counter;
      const duration = options?.duration ?? (options?.action ? 6000 : 4000);
      setItems((its) => [...its.slice(-4), { id, type, message, action: options?.action, duration }]);
      timers.current.set(
        id,
        setTimeout(() => dismiss(id), duration)
      );
    },
    [dismiss]
  );

  const api = useMemo<ToastApi>(
    () => ({
      toast: (m, type = "info", o) => push(m, type, o),
      success: (m, o) => push(m, "success", o),
      error: (m, o) => push(m, "error", o),
      info: (m, o) => push(m, "info", o),
      warning: (m, o) => push(m, "warning", o),
      withUndo: (m, onUndo, undoLabel) =>
        push(m, "success", {
          action: { label: undoLabel ?? "undo", onClick: onUndo },
          duration: 6000,
        }),
      dismiss,
    }),
    [push, dismiss]
  );

  return (
    <ToastContext.Provider value={api}>
      {children}
      <ToastViewport items={items} onDismiss={dismiss} />
    </ToastContext.Provider>
  );
}

function ToastViewport({ items, onDismiss }: { items: ToastItem[]; onDismiss: (id: number) => void }) {
  const mounted = useMounted();
  const { t } = useI18n();
  if (!mounted) return null;

  return createPortal(
    <div
      className="pointer-events-none fixed inset-x-0 bottom-0 z-toast flex flex-col items-center gap-2 px-4 pb-[calc(env(safe-area-inset-bottom,0px)+1rem)] sm:items-end sm:pb-4 sm:pr-4"
      aria-live="polite"
      aria-atomic="false"
    >
      {items.map((item) => {
        const Icon = ICONS[item.type];
        return (
          <div
            key={item.id}
            role="status"
            className="pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-2xl border border-line bg-surface-raised px-4 py-3 shadow-lg glass-thin animate-in fade-in slide-in-from-bottom-2 sm:max-w-[380px]"
          >
            <Icon size={18} className={`mt-0.5 shrink-0 ${ICON_COLOR[item.type]}`} />
            <p className="text-safe flex-1 text-[13px] leading-snug text-foreground">{item.message}</p>
            {item.action && (
              <button
                type="button"
                onClick={() => {
                  item.action?.onClick();
                  onDismiss(item.id);
                }}
                className="shrink-0 rounded-lg px-2 py-0.5 text-[13px] font-semibold text-accent transition hover:bg-accent-soft"
              >
                {item.action.label === "undo" ? t("common.undo") : item.action.label}
              </button>
            )}
            <button
              type="button"
              onClick={() => onDismiss(item.id)}
              aria-label={t("common.close")}
              className="shrink-0 rounded-lg p-0.5 text-muted transition hover:text-foreground"
            >
              <X size={14} />
            </button>
          </div>
        );
      })}
    </div>,
    document.body
  );
}
