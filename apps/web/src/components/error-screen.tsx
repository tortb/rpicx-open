"use client";

import type { ReactNode } from "react";

/**
 * 统一的「边缘页面」样式：404 / 500 / 客户端错误边界共用。
 * 目标：不出现白屏、原始错误码或 JSON，始终给出可理解的说明与可执行动作。
 */
export function ErrorScreen({
  code,
  title,
  description,
  actions,
  glyph,
}: {
  code: string;
  title: string;
  description?: string;
  actions?: ReactNode;
  glyph?: ReactNode;
}) {
  return (
    <main
      className="flex min-h-[70dvh] flex-col items-center justify-center px-6 py-16 text-center"
      data-testid="error-screen"
    >
      <div className="card-surface glass-thin flex w-full max-w-md flex-col items-center gap-4 px-8 py-10">
        <div className="flex flex-col items-center gap-2">
          <div className="flex h-16 w-16 items-center justify-center rounded-full bg-accent-soft text-accent">
            {glyph ?? <span className="text-[22px] font-semibold tracking-tight">{code}</span>}
          </div>
          {glyph && (
            <span className="text-[12px] font-medium tracking-[0.2em] text-muted">{code}</span>
          )}
        </div>
        <div className="space-y-1.5">
          <h1 className="text-safe text-[19px] font-semibold tracking-tight text-foreground-strong">
            {title}
          </h1>
          {description && (
            <p className="text-safe mx-auto max-w-sm text-[13px] leading-relaxed text-muted">
              {description}
            </p>
          )}
        </div>
        {actions && <div className="mt-2 flex flex-wrap items-center justify-center gap-3">{actions}</div>}
      </div>
    </main>
  );
}
