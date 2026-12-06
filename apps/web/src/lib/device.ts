"use client";

import { useEffect, useState, useSyncExternalStore } from "react";

/**
 * 设备与浏览器环境检测工具。
 *
 * 覆盖场景：触屏设备 / iOS / Android / 微信内置浏览器 / PWA 独立模式，
 * 用于驱动移动端与桌面端不同的交互组件渲染（ActionSheet、触屏手势预览等）。
 */

const emptyDeviceInfo = {
  isMobile: false,
  isIOS: false,
  isAndroid: false,
  isWeChat: false,
  isPWA: false,
  hasCoarsePointer: false,
};

type DeviceInfo = typeof emptyDeviceInfo;

let cachedDeviceInfo: DeviceInfo | undefined;

function getDeviceInfo(): DeviceInfo {
  const ua = navigator.userAgent || "";
  const iOS = /iPhone|iPad|iPod/i.test(ua);
  const android = /Android/i.test(ua);
  const coarse = window.matchMedia?.("(pointer: coarse)").matches ?? false;
  const next = {
    isMobile: (coarse || iOS || android) && window.innerWidth < 768,
    isIOS: iOS,
    isAndroid: android,
    isWeChat: /MicroMessenger/i.test(ua),
    isPWA: window.matchMedia?.("(display-mode: standalone)").matches ?? false,
    hasCoarsePointer: coarse,
  };

  if (cachedDeviceInfo && Object.keys(next).every((key) => cachedDeviceInfo![key as keyof DeviceInfo] === next[key as keyof DeviceInfo])) {
    return cachedDeviceInfo;
  }
  cachedDeviceInfo = next;
  return next;
}

function subscribeDevice(callback: () => void) {
  const displayMode = window.matchMedia?.("(display-mode: standalone)");
  const pointer = window.matchMedia?.("(pointer: coarse)");
  window.addEventListener("resize", callback);
  window.addEventListener("orientationchange", callback);
  displayMode?.addEventListener?.("change", callback);
  pointer?.addEventListener?.("change", callback);
  return () => {
    window.removeEventListener("resize", callback);
    window.removeEventListener("orientationchange", callback);
    displayMode?.removeEventListener?.("change", callback);
    pointer?.removeEventListener?.("change", callback);
  };
}

export function useDevice() {
  const info = useSyncExternalStore(subscribeDevice, getDeviceInfo, () => emptyDeviceInfo);
  const ready = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false
  );

  return { ...info, ready };
}

/**
 * 获取移动端安全视口高度（避免 100vh 受地址栏影响）。
 *
 * 优先级：
 *  1. window.visualViewport?.height（实时、最准确）
 *  2. CSS dvh/svh（通过读取 --dvh 变量，由 CSS 设置）
 */
export function useSafeViewportHeight(): number {
  const [height, setHeight] = useState<number>(() => {
    if (typeof window === "undefined") return 0;
    return window.visualViewport?.height ?? window.innerHeight;
  });

  useEffect(() => {
    const update = () => {
      setHeight(window.visualViewport?.height ?? window.innerHeight);
    };
    window.visualViewport?.addEventListener("resize", update);
    window.visualViewport?.addEventListener("scroll", update);
    return () => {
      window.visualViewport?.removeEventListener("resize", update);
      window.visualViewport?.removeEventListener("scroll", update);
    };
  }, []);

  return height;
}

/** CSS 变量方式设置 dvh，JS fallback */
export function getDvhCSS(): string {
  if (typeof window === "undefined") return "100dvh";
  const vv = window.visualViewport;
  if (vv) return `${vv.height}px`;
  return CSS.supports?.("height", "100dvh") ? "100dvh" : `${window.innerHeight}px`;
}

/**
 * 初始化 dvh 动态视口高度 JS fallback。
 *
 * 在不支持 100dvh 的浏览器（主要通过检测 visualViewport 存在）中，
 * 监听 resize/scroll 事件动态更新 --dvh CSS 变量，保证全屏定位元素
 * 不受地址栏展开/收起影响。
 *
 * 应在根布局中调用一次（如 layout.tsx 的 useEffect）。
 */
export function initDvhFallback(): () => void {
  if (typeof window === "undefined") return () => {};

  // 现代浏览器普遍支持 dvh，且无 visualViewport 的老浏览器基本不会是移动端
  const supportsDvh = CSS.supports?.("height", "100dvh");
  const vv = window.visualViewport;
  if (supportsDvh && !vv) return () => {}; // 桌面端无需 fallback

  const update = () => {
    const h = vv?.height ?? window.innerHeight;
    document.documentElement.style.setProperty("--dvh", `${h}px`);
    document.documentElement.style.setProperty("--svh", `${h}px`);
  };

  update();
  vv?.addEventListener("resize", update);
  vv?.addEventListener("scroll", update);
  window.addEventListener("resize", update);
  window.addEventListener("orientationchange", update);

  return () => {
    vv?.removeEventListener("resize", update);
    vv?.removeEventListener("scroll", update);
    window.removeEventListener("resize", update);
    window.removeEventListener("orientationchange", update);
  };
}
