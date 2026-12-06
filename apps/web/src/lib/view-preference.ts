"use client";

import { useSyncExternalStore } from "react";

/** 文件库视图偏好：网格/列表 + 缩略图大小，写入 localStorage 后跨标签页与刷新都保持。 */
export type LibraryView = "grid" | "list";
export type ThumbDensity = "compact" | "cozy" | "large";

export const LIBRARY_VIEW_KEY = "rpicx-library-view";
export const LIBRARY_DENSITY_KEY = "rpicx-library-density";

const VIEWS: LibraryView[] = ["grid", "list"];
const DENSITIES: ThumbDensity[] = ["compact", "cozy", "large"];
const EVENT = "rpicx-view-preference";
const DEFAULT_SNAPSHOT = "grid|cozy";

function readValue<T extends string>(key: string, allowed: T[], fallback: T): T {
  if (typeof window === "undefined") return fallback;
  const raw = window.localStorage.getItem(key);
  return allowed.includes(raw as T) ? (raw as T) : fallback;
}

// getSnapshot 返回字符串，按值比较即可稳定；偏好变化时用自定义事件唤醒所有订阅者。
function getSnapshot(): string {
  return `${readValue(LIBRARY_VIEW_KEY, VIEWS, "grid")}|${readValue(LIBRARY_DENSITY_KEY, DENSITIES, "cozy")}`;
}

function subscribe(onChange: () => void): () => void {
  window.addEventListener(EVENT, onChange);
  window.addEventListener("storage", onChange);
  return () => {
    window.removeEventListener(EVENT, onChange);
    window.removeEventListener("storage", onChange);
  };
}

function writePreference(key: string, value: string) {
  if (typeof window === "undefined") return;
  window.localStorage.setItem(key, value);
  window.dispatchEvent(new Event(EVENT));
}

export function useLibraryView() {
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, () => DEFAULT_SNAPSHOT);
  const [view, density] = snapshot.split("|") as [LibraryView, ThumbDensity];
  return {
    view,
    density,
    setView: (next: LibraryView) => writePreference(LIBRARY_VIEW_KEY, next),
    setDensity: (next: ThumbDensity) => writePreference(LIBRARY_DENSITY_KEY, next),
  };
}

/** 网格列数：视口越大列越多；density 越小图越密（compact 更小、large 更大）。 */
export function columnsForDensity(base: number, density: ThumbDensity): number {
  const step = density === "compact" ? 1 : density === "large" ? -1 : 0;
  return Math.min(12, Math.max(2, base + step));
}
