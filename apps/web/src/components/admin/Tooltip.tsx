"use client";

import { ReactNode } from "react";

/**
 * 轻量级悬停提示：hover 时在按钮上方显示用途文字。
 * 替代原生 title（Linux 下浏览器常不显示原生 tooltip）。
 */
export function Tooltip({ label, children }: { label: string; children: ReactNode }) {
  return (
    <span className="group/tip relative inline-flex">
      {children}
      <span className="pointer-events-none absolute bottom-full left-1/2 z-50 mb-1.5 -translate-x-1/2 whitespace-nowrap rounded-md bg-foreground px-2 py-1 text-[11px] font-medium text-background opacity-0 shadow-lg transition-opacity group-hover/tip:opacity-100">
        {label}
      </span>
    </span>
  );
}
