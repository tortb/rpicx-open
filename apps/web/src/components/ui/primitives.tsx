"use client";

import {
  forwardRef,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type TextareaHTMLAttributes,
} from "react";
import { AlertTriangle, Inbox, Loader2, RotateCcw } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";

export function cx(...parts: (string | false | null | undefined)[]) {
  return parts.filter(Boolean).join(" ");
}

/* ------------------------------------------------------------------ Button */

type ButtonVariant = "primary" | "secondary" | "ghost" | "danger" | "link";
type ButtonSize = "sm" | "md" | "lg";

const BUTTON_VARIANT: Record<ButtonVariant, string> = {
  primary: "bg-accent text-accent-foreground hover:brightness-110 shadow-xs",
  secondary: "bg-surface text-foreground border border-line hover:bg-surface-sunken",
  ghost: "text-foreground hover:bg-accent-soft",
  danger: "bg-error text-white hover:brightness-110 shadow-xs",
  link: "text-accent hover:underline px-0",
};

const BUTTON_SIZE: Record<ButtonSize, string> = {
  sm: "h-9 px-3 text-[13px] rounded-xl gap-1.5",
  md: "h-11 px-4 text-sm rounded-2xl gap-2",
  lg: "h-12 px-5 text-[15px] rounded-2xl gap-2",
};

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  icon?: ReactNode;
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = "primary", size = "md", loading = false, icon, className, children, disabled, ...rest },
  ref
) {
  return (
    <button
      ref={ref}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cx(
        "inline-flex shrink-0 items-center justify-center font-medium transition-standard outline-none focus-visible:ring-2 focus-visible:ring-accent/40 disabled:cursor-not-allowed disabled:opacity-55",
        BUTTON_VARIANT[variant],
        BUTTON_SIZE[size],
        className
      )}
      {...rest}
    >
      {loading ? <Loader2 size={16} className="animate-spin" /> : icon}
      {children}
    </button>
  );
});

export const IconButton = forwardRef<HTMLButtonElement, ButtonHTMLAttributes<HTMLButtonElement> & { label: string }>(
  function IconButton({ label, className, children, ...rest }, ref) {
    return (
      <button
        ref={ref}
        aria-label={label}
        title={label}
        className={cx(
          "inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted transition-standard hover:bg-surface hover:text-foreground focus-visible:ring-2 focus-visible:ring-accent/40",
          className
        )}
        {...rest}
      >
        {children}
      </button>
    );
  }
);

/* ------------------------------------------------------------------- Badge */

type BadgeTone = "neutral" | "accent" | "success" | "warning" | "error" | "info";

const BADGE_TONE: Record<BadgeTone, string> = {
  neutral: "bg-surface text-muted-strong border-line",
  accent: "bg-accent-soft text-accent border-transparent",
  success: "bg-success-soft text-success border-transparent",
  warning: "bg-warning-soft text-warning border-transparent",
  error: "bg-error-soft text-error border-transparent",
  info: "bg-info-soft text-info border-transparent",
};

export function Badge({
  tone = "neutral",
  children,
  className,
  icon,
}: {
  tone?: BadgeTone;
  children: ReactNode;
  className?: string;
  icon?: ReactNode;
}) {
  return (
    <span
      className={cx(
        "inline-flex items-center gap-1 rounded-pill border px-2.5 py-0.5 text-[12px] font-medium",
        BADGE_TONE[tone],
        className
      )}
    >
      {icon}
      {children}
    </span>
  );
}

/** 可关闭的筛选标签（用于「已应用的筛选条件」一行）。 */
export function Tag({
  children,
  onRemove,
  removeLabel,
}: {
  children: ReactNode;
  onRemove?: () => void;
  removeLabel?: string;
}) {
  return (
    <span className="inline-flex max-w-full items-center gap-1 rounded-pill border border-line bg-surface px-2.5 py-1 text-[12px] text-foreground">
      <span className="truncate">{children}</span>
      {onRemove && (
        <button
          type="button"
          onClick={onRemove}
          aria-label={removeLabel}
          className="shrink-0 rounded-full text-muted transition hover:text-foreground"
        >
          <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden>
            <path d="M3 3l6 6M9 3l-6 6" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
          </svg>
        </button>
      )}
    </span>
  );
}

/* ---------------------------------------------------------------- Skeleton */

export function Skeleton({ className }: { className?: string }) {
  return <div className={cx("skeleton-shimmer rounded-lg", className)} aria-hidden />;
}

/* -------------------------------------------------------------- 四态展示 */

export function EmptyState({
  title,
  description,
  action,
  icon,
  className,
}: {
  title?: string;
  description?: string;
  action?: ReactNode;
  icon?: ReactNode;
  className?: string;
}) {
  const { t } = useI18n();
  return (
    <div className={cx("flex flex-col items-center justify-center gap-3 px-6 py-14 text-center", className)}>
      <div className="flex h-14 w-14 items-center justify-center rounded-full bg-surface text-muted">
        {icon ?? <Inbox size={24} strokeWidth={1.6} />}
      </div>
      <div className="space-y-1">
        <p className="text-[15px] font-semibold text-foreground">{title ?? t("common.empty")}</p>
        {description && <p className="text-safe mx-auto max-w-sm text-[13px] leading-relaxed text-muted">{description}</p>}
      </div>
      {action}
    </div>
  );
}

export function ErrorState({
  title,
  description,
  onRetry,
  retryLabel,
  className,
}: {
  title?: string;
  description?: string;
  onRetry?: () => void;
  retryLabel?: string;
  className?: string;
}) {
  const { t } = useI18n();
  return (
    <div className={cx("flex flex-col items-center justify-center gap-3 px-6 py-14 text-center", className)} role="alert">
      <div className="flex h-14 w-14 items-center justify-center rounded-full bg-error-soft text-error">
        <AlertTriangle size={24} strokeWidth={1.6} />
      </div>
      <div className="space-y-1">
        <p className="text-[15px] font-semibold text-foreground">{title ?? t("common.error")}</p>
        {description && <p className="text-safe mx-auto max-w-md text-[13px] leading-relaxed text-muted">{description}</p>}
      </div>
      {onRetry && (
        <Button variant="secondary" size="sm" icon={<RotateCcw size={15} />} onClick={onRetry}>
          {retryLabel ?? t("common.retry")}
        </Button>
      )}
    </div>
  );
}

/** 无权限态。 */
export function ForbiddenState({ description }: { description?: string }) {
  const { t } = useI18n();
  return (
    <div className="flex flex-col items-center justify-center gap-3 px-6 py-14 text-center">
      <div className="flex h-14 w-14 items-center justify-center rounded-full bg-warning-soft text-warning">
        <AlertTriangle size={24} strokeWidth={1.6} />
      </div>
      <p className="text-[15px] font-semibold text-foreground">{t("errors:forbidden")}</p>
      {description && <p className="text-safe max-w-md text-[13px] text-muted">{description}</p>}
    </div>
  );
}

/* ----------------------------------------------------------------- Progress */

export function ProgressBar({ value, className }: { value: number; className?: string }) {
  const pct = Math.max(0, Math.min(100, value));
  return (
    <div
      role="progressbar"
      aria-valuenow={Math.round(pct)}
      aria-valuemin={0}
      aria-valuemax={100}
      className={cx("h-2 w-full overflow-hidden rounded-pill bg-surface-sunken", className)}
    >
      <div
        className="h-full rounded-pill bg-accent transition-[width] duration-300 ease-standard"
        style={{ width: `${pct}%` }}
      />
    </div>
  );
}

/** 环形进度（用于容量用量展示）。 */
export function ProgressRing({
  value,
  size = 96,
  stroke = 8,
  label,
  sublabel,
}: {
  value: number;
  size?: number;
  stroke?: number;
  label?: string;
  sublabel?: string;
}) {
  const pct = Math.max(0, Math.min(100, value));
  const radius = (size - stroke) / 2;
  const circumference = 2 * Math.PI * radius;
  const offset = circumference - (pct / 100) * circumference;
  return (
    <div className="relative inline-flex items-center justify-center" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="-rotate-90" role="img" aria-label={label}>
        <circle cx={size / 2} cy={size / 2} r={radius} fill="none" stroke="var(--surface-sunken)" strokeWidth={stroke} />
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke="var(--accent)"
          strokeWidth={stroke}
          strokeLinecap="round"
          strokeDasharray={circumference}
          strokeDashoffset={offset}
          className="transition-[stroke-dashoffset] duration-500 ease-emphasized"
        />
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center">
        <span className="text-[15px] font-semibold text-foreground">{label ?? `${Math.round(pct)}%`}</span>
        {sublabel && <span className="text-[11px] text-muted">{sublabel}</span>}
      </div>
    </div>
  );
}

/* ---------------------------------------------------------- Switch / Check */

export function Switch({
  checked,
  onChange,
  disabled,
  label,
  id,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  label?: string;
  id?: string;
}) {
  return (
    <button
      type="button"
      id={id}
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cx(
        "relative inline-flex h-7 w-12 shrink-0 items-center rounded-pill border border-transparent transition-colors duration-200 focus-visible:ring-2 focus-visible:ring-accent/40 disabled:cursor-not-allowed disabled:opacity-50",
        checked ? "bg-accent" : "bg-line-strong"
      )}
    >
      <span
        className={cx(
          "inline-block h-6 w-6 transform rounded-full bg-white shadow-sm transition-transform duration-200 ease-emphasized",
          checked ? "translate-x-[22px]" : "translate-x-[2px]"
        )}
      />
    </button>
  );
}

export function Checkbox({
  checked,
  onChange,
  disabled,
  label,
  id,
  indeterminate = false,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  label?: ReactNode;
  id?: string;
  indeterminate?: boolean;
}) {
  return (
    <label className="inline-flex cursor-pointer items-center gap-2 select-none">
      <span className="relative inline-flex h-5 w-5 shrink-0 items-center justify-center">
        <input
          id={id}
          type="checkbox"
          className="peer sr-only"
          checked={checked}
          disabled={disabled}
          onChange={(e) => onChange(e.target.checked)}
        />
        <span
          aria-hidden
          className={cx(
            "flex h-5 w-5 items-center justify-center rounded-md border transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-accent/40",
            checked || indeterminate ? "border-accent bg-accent text-accent-foreground" : "border-line-strong bg-surface-raised",
            disabled && "opacity-50"
          )}
        >
          {indeterminate ? (
            <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden>
              <path d="M2.5 6h7" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          ) : checked ? (
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden>
              <path d="M2.5 6.2l2.4 2.3L9.5 3.5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          ) : null}
        </span>
      </span>
      {label}
    </label>
  );
}

/* ------------------------------------------------------------ Tabs / Seg */

export function Tabs({
  items,
  value,
  onChange,
  className,
}: {
  items: { value: string; label: string; count?: number }[];
  value: string;
  onChange: (v: string) => void;
  className?: string;
}) {
  return (
    <div role="tablist" className={cx("flex gap-1 overflow-x-auto no-scrollbar", className)}>
      {items.map((item) => {
        const active = item.value === value;
        return (
          <button
            key={item.value}
            role="tab"
            aria-selected={active}
            onClick={() => onChange(item.value)}
            className={cx(
              "relative inline-flex shrink-0 items-center gap-1.5 rounded-xl px-3.5 py-2 text-sm font-medium transition-standard",
              active ? "bg-accent-soft text-accent" : "text-muted hover:bg-surface hover:text-foreground"
            )}
          >
            {item.label}
            {item.count !== undefined && <span className="text-[11px] opacity-70">{item.count}</span>}
          </button>
        );
      })}
    </div>
  );
}

/** 分段控件（网格/列表切换等）。 */
export function SegmentedControl({
  items,
  value,
  onChange,
  ariaLabel,
}: {
  items: { value: string; label: ReactNode; title?: string }[];
  value: string;
  onChange: (v: string) => void;
  ariaLabel?: string;
}) {
  return (
    <div role="radiogroup" aria-label={ariaLabel} className="inline-flex rounded-xl border border-line bg-surface p-0.5">
      {items.map((item) => {
        const active = item.value === value;
        return (
          <button
            key={item.value}
            role="radio"
            aria-checked={active}
            title={item.title}
            onClick={() => onChange(item.value)}
            className={cx(
              "inline-flex h-9 min-w-9 items-center justify-center rounded-[9px] px-2.5 text-[13px] font-medium transition-standard",
              active ? "bg-surface-raised text-foreground shadow-xs" : "text-muted hover:text-foreground"
            )}
          >
            {item.label}
          </button>
        );
      })}
    </div>
  );
}

/* -------------------------------------------------------------- Pagination */

export function Pagination({
  page,
  pageSize,
  total,
  onChange,
  className,
}: {
  page: number;
  pageSize: number;
  total: number;
  onChange: (page: number) => void;
  className?: string;
}) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const pages: number[] = [];
  const start = Math.max(1, Math.min(page - 1, totalPages - 2));
  for (let p = start; p < start + 3 && p <= totalPages; p++) pages.push(p);
  return (
    <nav className={cx("flex items-center justify-center gap-1.5", className)} aria-label="pagination">
      <button
        type="button"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className="h-9 rounded-xl border border-line px-3 text-[13px] text-foreground transition disabled:opacity-40"
      >
        ‹
      </button>
      {pages.map((p) => (
        <button
          key={p}
          type="button"
          aria-current={p === page ? "page" : undefined}
          onClick={() => onChange(p)}
          className={cx(
            "h-9 min-w-9 rounded-xl px-3 text-[13px] font-medium transition",
            p === page ? "bg-accent text-accent-foreground" : "border border-line text-foreground hover:bg-surface"
          )}
        >
          {p}
        </button>
      ))}
      <button
        type="button"
        disabled={page >= totalPages}
        onClick={() => onChange(page + 1)}
        className="h-9 rounded-xl border border-line px-3 text-[13px] text-foreground transition disabled:opacity-40"
      >
        ›
      </button>
    </nav>
  );
}

/* ------------------------------------------------------------------- Form */

export function Field({
  label,
  hint,
  error,
  required,
  htmlFor,
  children,
  className,
}: {
  label?: string;
  hint?: string;
  error?: string;
  required?: boolean;
  htmlFor?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={cx("space-y-1.5", className)}>
      {label && (
        <label htmlFor={htmlFor} className="block text-[12px] font-medium text-muted-strong">
          {label}
          {required && <span className="ml-0.5 text-error">*</span>}
        </label>
      )}
      {children}
      {error ? (
        <p className="text-safe text-[12px] text-error" role="alert">
          {error}
        </p>
      ) : (
        hint && <p className="text-safe text-[12px] text-muted">{hint}</p>
      )}
    </div>
  );
}

export const TextInput = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean }>(
  function TextInput({ className, invalid, ...rest }, ref) {
    return (
      <input
        ref={ref}
        aria-invalid={invalid || undefined}
        className={cx(
          "h-11 w-full rounded-xl border bg-surface-raised px-3.5 text-sm text-foreground outline-none transition placeholder:text-muted/60 focus:ring-4",
          invalid
            ? "border-error focus:border-error focus:ring-error/15"
            : "border-line focus:border-accent focus:ring-accent/15",
          className
        )}
        {...rest}
      />
    );
  }
);

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }>(
  function Textarea({ className, invalid, ...rest }, ref) {
    return (
      <textarea
        ref={ref}
        aria-invalid={invalid || undefined}
        className={cx(
          "w-full rounded-xl border bg-surface-raised px-3.5 py-2.5 text-sm text-foreground outline-none transition placeholder:text-muted/60 focus:ring-4",
          invalid ? "border-error focus:ring-error/15" : "border-line focus:border-accent focus:ring-accent/15",
          className
        )}
        {...rest}
      />
    );
  }
);
