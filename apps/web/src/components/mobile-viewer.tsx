"use client";

import { useRef, useCallback, useState, useEffect, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import Image from "next/image";
import { ChevronLeft, ChevronRight, X, Download } from "lucide-react";
import { useRouter } from "next/navigation";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 移动端触屏手势图片/视频预览器。
 *
 * 基于原生 touch 事件实现，不引入额外手势库（保持零依赖）：
 *  - 双指缩放（pinch zoom）+ 双击放大/还原
 *  - 左右滑动切换图片
 *  - 下拉关闭（pull-to-dismiss）
 *  - 视频原生控件 + playsinline（避免 iOS 自动全屏）
 *  - 全屏 fixed 定位 + safe-area-inset 适配
 */

interface MobileViewerProps {
  open: boolean;
  onClose: () => void;
  /** 媒体 URL 列表 */
  urls: string[];
  /** 当前索引 */
  index: number;
  /** 媒体类型：image 或 video */
  type?: "image" | "video";
  /** 文件名（底部展示） */
  name?: string;
  /** 切换回调 */
  onIndexChange?: (index: number) => void;
  /** 下载回调 */
  onDownload?: () => void;
}

export function MobileViewer({
  open,
  onClose,
  urls,
  index,
  type = "image",
  name,
  onIndexChange,
  onDownload,
}: MobileViewerProps) {
  const { t } = useI18n();
  const router = useRouter();
  const containerRef = useRef<HTMLDivElement>(null);
  const mounted = useSyncExternalStore(() => () => {}, () => true, () => false);
  const currentIndexRef = useRef(index);
  const resetTransformRef = useRef<() => void>(() => {});

  // --- 缩放状态 ---
  const [scale, setScale] = useState(1);

  // --- 手势追踪 ---
  const touchesRef = useRef<Record<number, { x: number; y: number }>>({});
  const initialPinchDistance = useRef(0);
  const initialScale = useRef(1);
  const isPinching = useRef(false);
  const lastTapTime = useRef(0);

  // --- 滑动切换 ---
  const swipeStart = useRef({ x: 0, y: 0, time: 0 });
  const isSwiping = useRef(false);

  // --- 下拉关闭 ---
  const pullStartY = useRef(0);
  const isPullingDown = useRef(false);
  const [dismissOffset, setDismissOffset] = useState(0);
  const [dismissOpacity, setDismissOpacity] = useState(1);

  useEffect(() => {
    currentIndexRef.current = index;
    resetTransformRef.current();
  }, [index]);

  // body 滚动锁定
  useEffect(() => {
    if (open) {
      document.body.style.overflow = "hidden";
    } else {
      document.body.style.overflow = "";
    }
    return () => { document.body.style.overflow = ""; };
  }, [open]);

  const resetTransform = useCallback(() => {
    setScale(1);
    setDismissOffset(0);
    setDismissOpacity(1);
  }, []);
  useEffect(() => {
    resetTransformRef.current = resetTransform;
  }, [resetTransform]);

  // 双击放大/还原
  const handleDoubleTap = useCallback(() => {
    setScale((prev) => (prev === 1 ? 2.5 : 1));
  }, []);

  // 触摸事件处理
  const handleTouchStart = useCallback(
    (e: React.TouchEvent) => {
      const touches = e.touches;
      const now = Date.now();

      // 双击检测
      if (touches.length === 1 && now - lastTapTime.current < 300 && scale === 1) {
        handleDoubleTap();
        lastTapTime.current = 0;
        return;
      }
      lastTapTime.current = now;

      // 记录所有触点
      for (let i = 0; i < touches.length; i++) {
        const t = touches[i];
        touchesRef.current[t.identifier] = { x: t.clientX, y: t.clientY };
      }

      if (touches.length === 2) {
        // 双指缩放开始
        isPinching.current = true;
        isSwiping.current = false;
        initialScale.current = scale;
        const t0 = touches[0];
        const t1 = touches[1];
        initialPinchDistance.current = Math.hypot(t1.clientX - t0.clientX, t1.clientY - t0.clientY);
      } else if (touches.length === 1 && scale <= 1) {
        // 单指滑动（未缩放时）
        isSwiping.current = true;
        swipeStart.current = { x: touches[0].clientX, y: touches[0].clientY, time: now };
        isPullingDown.current = false;
        pullStartY.current = touches[0].clientY;
      }
    },
    [scale, handleDoubleTap]
  );

  const handleTouchMove = useCallback(
    (e: React.TouchEvent) => {
      const touches = e.touches;

      if (isPinching.current && touches.length >= 2) {
        // 双指缩放
        const t0 = touches[0];
        const t1 = touches[1];
        const dist = Math.hypot(t1.clientX - t0.clientX, t1.clientY - t0.clientY);
        if (initialPinchDistance.current > 0) {
          const newScale = Math.max(0.5, Math.min(5, initialScale.current * (dist / initialPinchDistance.current)));
          setScale(Math.round(newScale * 4) / 4);
        }
      } else if (isSwiping.current && scale <= 1 && touches.length === 1) {
        const dx = touches[0].clientX - swipeStart.current.x;
        const dy = touches[0].clientY - swipeStart.current.y;

        // 判断是横向滑动还是下拉（仅在顶部下拉时触发关闭手势）
        if (!isPullingDown.current && Math.abs(dx) < Math.abs(dy) && dy > 30) {
          // 检查页面是否在顶部（容器 scrollTop 为 0）
          const container = containerRef.current;
          if (container && container.scrollTop <= 0) {
            isPullingDown.current = true;
            isSwiping.current = false;
          }
        }

        if (isPullingDown.current) {
          const offset = Math.max(0, dy - 30);
          setDismissOffset(offset);
          setDismissOpacity(Math.max(0, 1 - offset / 300));
        }
      }
    },
    [scale]
  );

  const goTo = useCallback((newIndex: number) => {
    if (newIndex < 0 || newIndex >= urls.length) return;
    resetTransform();
    currentIndexRef.current = newIndex;
    onIndexChange?.(newIndex);
  }, [urls.length, onIndexChange, resetTransform]);

  const handleTouchEnd = useCallback(
    (e: React.TouchEvent) => {
      // 清理触点记录
      for (let i = 0; i < e.changedTouches.length; i++) {
        delete touchesRef.current[e.changedTouches[i].identifier];
      }

      if (isPullingDown.current) {
        // 下拉超过阈值 → 关闭
        if (dismissOffset > 150) {
          onClose();
          resetTransform();
        } else {
          // 回弹
          setDismissOffset(0);
          setDismissOpacity(1);
        }
        isPullingDown.current = false;
        return;
      }

      if (isPinching.current) {
        isPinching.current = false;
        // 缩放回到 1 时重置
        if (scale <= 1.05) setScale(1);
      }

      if (isSwiping.current && scale <= 1) {
        isSwiping.current = false;
        const dx = (e.changedTouches[0]?.clientX ?? 0) - swipeStart.current.x;
        const dt = Date.now() - swipeStart.current.time;

        // 快速滑动（velocity > 0.3px/ms）或滑动超过 60px
        const velocity = dt > 0 ? Math.abs(dx) / dt : 0;
        const activeIndex = currentIndexRef.current;
        if (Math.abs(dx) > 60 || velocity > 0.3) {
          if (dx < -60 && activeIndex < urls.length - 1) {
            goTo(activeIndex + 1);
          } else if (dx > 60 && activeIndex > 0) {
            goTo(activeIndex - 1);
          }
        }
      }

      // 清理
      touchesRef.current = {};
      isPinching.current = false;
      isSwiping.current = false;
      isPullingDown.current = false;
    },
    [scale, dismissOffset, urls.length, onClose, resetTransform, goTo]
  );

  const handleBack = useCallback(() => {
    router.back();
  }, [router]);

  if (!mounted || !open || urls.length === 0) return null;

  const currentUrl = urls[index];

  return createPortal(
    <div
      className="fixed inset-0 z-[300] bg-black"
      style={{ height: "100dvh" }}
    >
      {/* 顶部工具栏 */}
      <div
        className="absolute top-0 left-0 right-0 z-10 flex items-center justify-between px-4 py-3"
        style={{ paddingTop: "max(env(safe-area-inset-top, 12px), 12px)" }}
      >
        <button
          onClick={handleBack}
          className="flex h-10 w-10 items-center justify-center rounded-full bg-white/10 text-white transition active:bg-white/25"
          aria-label={t("common:common.back")}
        >
          <ChevronLeft size={22} />
        </button>

        <span className="text-[15px] font-medium text-white/90">
          {index + 1} / {urls.length}
        </span>

        <div className="flex items-center gap-2">
          {onDownload && (
            <button
              onClick={onDownload}
              className="flex h-10 w-10 items-center justify-center rounded-full bg-white/10 text-white transition active:bg-white/25"
              aria-label={t("common:viewer.download")}
            >
              <Download size={18} />
            </button>
          )}
          <button
            onClick={onClose}
            className="flex h-10 w-10 items-center justify-center rounded-full bg-white/10 text-white transition active:bg-white/25"
            aria-label={t("common:common.close")}
          >
            <X size={20} />
          </button>
        </div>
      </div>

      {/* 主内容区域 */}
      <div
        ref={containerRef}
        className="flex h-full items-center justify-center overflow-hidden"
        onTouchStart={handleTouchStart}
        onTouchMove={handleTouchMove}
        onTouchEnd={handleTouchEnd}
        style={{
          transform: `translateY(${dismissOffset}px)`,
          opacity: dismissOpacity,
          transition: dismissOffset > 0 ? "none" : "transform 0.3s ease, opacity 0.3s ease",
        }}
      >
        {type === "video" ? (
          <video
            src={currentUrl}
            controls
            playsInline
            autoPlay
            className="max-h-full max-w-full rounded-lg"
            style={{ maxHeight: "calc(100dvh - 120px)" }}
          />
        ) : (
          <Image
            src={currentUrl}
            alt={name ?? ""}
            width={1600}
            height={1200}
            unoptimized
            className="max-h-full max-w-full object-contain"
            style={{
              transform: `scale(${scale})`,
              touchAction: "none",
            }}
            draggable={false}
          />
        )}
      </div>

      {/* 底部信息栏 */}
      {name && (
        <div
          className="absolute bottom-0 left-0 right-0 bg-gradient-to-t from-black/70 to-transparent px-6 py-8 pointer-events-none"
          style={{ paddingBottom: "max(env(safe-area-inset-bottom, 16px), 16px)" }}
        >
          <p className="text-[15px] font-medium text-white line-clamp-1">{name}</p>
        </div>
      )}

      {/* 左右切换指示 (有线框时显示) */}
      {urls.length > 1 && scale <= 1 && (
        <>
          {index > 0 && (
            <div className="absolute left-2 top-1/2 -translate-y-1/2 pointer-events-none">
              <ChevronLeft size={28} className="text-white/30" />
            </div>
          )}
          {index < urls.length - 1 && (
            <div className="absolute right-2 top-1/2 -translate-y-1/2 pointer-events-none">
              <ChevronRight size={28} className="text-white/30" />
            </div>
          )}
        </>
      )}

      {/* 缩放指示器 */}
      {scale > 1 && (
        <div className="absolute bottom-24 left-1/2 -translate-x-1/2 rounded-full bg-white/20 px-3 py-1 text-xs text-white backdrop-blur-sm">
          {Math.round(scale * 100)}%
        </div>
      )}
    </div>,
    document.body
  );
}
