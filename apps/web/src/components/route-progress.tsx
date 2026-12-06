"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";

/**
 * 路由切换加载进度条（顶部固定）。
 * App Router 无原生路由事件，这里基于 pathname 变化播放动画：
 * 0 → 85%（平滑）→ 100%（收尾）→ 消失。仅作为视觉反馈，不代表真实加载进度。
 */
export function RouteProgress() {
  const pathname = usePathname();
  const [visible, setVisible] = useState(false);
  const [progress, setProgress] = useState(0);
  const first = useRef(true);
  const timers = useRef<ReturnType<typeof setTimeout>[]>([]);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    timers.current.forEach(clearTimeout);
    timers.current = [];
    setProgress(0);
    setVisible(true);
    const raf = requestAnimationFrame(() => setProgress(85));
    timers.current.push(
      setTimeout(() => {
        setProgress(100);
        timers.current.push(setTimeout(() => setVisible(false), 300));
      }, 600)
    );
    return () => {
      cancelAnimationFrame(raf);
      timers.current.forEach(clearTimeout);
    };
  }, [pathname]);

  if (!visible) return null;
  return (
    <div className="pointer-events-none fixed inset-x-0 top-0 z-[100] h-[3px] bg-accent/15">
      <div
        className="h-full bg-accent transition-[width] duration-500 ease-out"
        style={{ width: `${progress}%` }}
      />
    </div>
  );
}
