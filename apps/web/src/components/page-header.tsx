import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import type { ReactNode } from "react";

export interface Crumb {
  label: string;
  href?: string;
}

interface PageHeaderProps {
  title: string;
  description?: string;
  breadcrumbs?: Crumb[];
  /** 返回上级入口，显示在标题左侧 */
  back?: { href: string; label: string };
  actions?: ReactNode;
  /** 由调用方补充外边距 / 最大宽度等布局类 */
  className?: string;
}

export function PageHeader({ title, description, breadcrumbs, back, actions, className = "mb-8" }: PageHeaderProps) {
  return (
    <header className={`flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center ${className}`}>
      <div className="min-w-0">
        {breadcrumbs && breadcrumbs.length > 0 && (
          <nav className="mb-2 flex flex-wrap items-center gap-1 text-[13px] text-muted">
            {breadcrumbs.map((c, i) => (
              <span key={i} className="flex items-center gap-1">
                {c.href ? (
                  <Link href={c.href} className="transition-colors hover:text-foreground hover:underline">
                    {c.label}
                  </Link>
                ) : (
                  <span>{c.label}</span>
                )}
                {i < breadcrumbs.length - 1 && <span className="opacity-50">/</span>}
              </span>
            ))}
          </nav>
        )}
        <div className="flex items-center gap-3">
          {back && (
            <Link
              href={back.href}
              className="inline-flex shrink-0 items-center gap-1.5 text-sm text-muted transition-colors hover:text-foreground"
            >
              <ArrowLeft size={16} /> {back.label}
            </Link>
          )}
          <h1 className="truncate text-2xl font-semibold tracking-[-0.025em] text-foreground">{title}</h1>
        </div>
        {description && <p className="mt-1.5 max-w-2xl text-sm leading-relaxed text-muted">{description}</p>}
      </div>
      {actions && <div className="flex w-full shrink-0 flex-wrap items-center gap-2 sm:w-auto">{actions}</div>}
    </header>
  );
}
