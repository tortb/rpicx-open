"use client";

import { useEffect, useRef } from "react";
import { authorizedFetch } from "./auth";

type AssetUpdatedEvent = { asset_id: string; status: "pending" | "active" | "blocked"; thumbnail_url?: string };
type Options = { enabled?: boolean; onUpdate: (event: AssetUpdatedEvent) => void };

// Spec 12：事件流改走 fetch + ReadableStream，用 Authorization 头鉴权。
// EventSource 无法设置请求头，旧实现只能把 access token 拼进 URL —— 令牌因此会留在
// 浏览器历史与访问日志里，本 Spec 取消这条回退（后端同步删除了 query 令牌白名单）。
const EVENTS_PATH = "/events/assets";

export function useAssetEvents({ enabled = true, onUpdate }: Options) {
  const onUpdateRef = useRef(onUpdate);
  useEffect(() => {
    onUpdateRef.current = onUpdate;
  }, [onUpdate]);
  useEffect(() => {
    if (!enabled || typeof window === "undefined") return;
    const controller = new AbortController();
    let closed = false;

    const consume = async () => {
      try {
        const response = await authorizedFetch(EVENTS_PATH, {
          headers: { Accept: "text/event-stream" },
          signal: controller.signal,
        });
        if (!response.ok || !response.body) return;
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = "";
        while (!closed) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const frames = buffer.split("\n\n");
          buffer = frames.pop() ?? "";
          for (const frame of frames) {
            const dataLine = frame.split("\n").find((line) => line.startsWith("data:"));
            if (!dataLine) continue;
            try {
              onUpdateRef.current(JSON.parse(dataLine.slice(5).trim()) as AssetUpdatedEvent);
            } catch { /* ignore malformed event */ }
          }
        }
      } catch { /* 连接中断：组件卸载或网络抖动，无需上报 */ }
    };
    void consume();

    return () => {
      closed = true;
      controller.abort();
    };
  }, [enabled]);
}
