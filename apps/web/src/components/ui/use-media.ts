"use client";

import { useEffect, useState, useSyncExternalStore } from "react";

const noopSubscribe = () => () => {};

/** 是否已挂载到客户端（避免 SSR/CSR 首帧不一致导致 Portal 报错）。 */
export function useMounted(): boolean {
  return useSyncExternalStore(noopSubscribe, () => true, () => false);
}

/**
 * 是否处于「触屏/小屏」上下文：用于把下拉、菜单从浮层切换为底部面板（bottom sheet）。
 * 断点取 640px（Tailwind sm），并叠加 pointer:coarse 触屏判定。
 */
export function useIsMobile(breakpoint = 640): boolean {
  const [isMobile, setIsMobile] = useState(false);

  useEffect(() => {
    const widthQuery = window.matchMedia(`(max-width: ${breakpoint - 1}px)`);
    const coarseQuery = window.matchMedia("(pointer: coarse)");
    const update = () => setIsMobile(widthQuery.matches || coarseQuery.matches);
    update();
    widthQuery.addEventListener("change", update);
    coarseQuery.addEventListener("change", update);
    return () => {
      widthQuery.removeEventListener("change", update);
      coarseQuery.removeEventListener("change", update);
    };
  }, [breakpoint]);

  return isMobile;
}

/** 是否偏好减弱动效（尊重 prefers-reduced-motion）。 */
export function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  return reduced;
}
