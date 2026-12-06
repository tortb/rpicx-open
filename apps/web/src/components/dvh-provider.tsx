"use client";

import { useEffect } from "react";
import { initDvhFallback } from "@/lib/device";

/**
 * 客户端组件：挂载时初始化 dvh 动态视口高度 JS fallback，
 * 确保 ActionSheet、全屏预览等 fixed 定位组件不受移动端地址栏影响。
 */
export function DvhProvider({ children }: { children: React.ReactNode }) {
  useEffect(() => {
    const cleanup = initDvhFallback();
    return cleanup;
  }, []);

  return <>{children}</>;
}
