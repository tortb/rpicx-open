"use client";

import { useCallback, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Trash2 } from "lucide-react";

interface SwipeableCardProps {
  children: ReactNode;
  /** 删除回调 */
  onDelete: () => void;
  /** 自定义右侧操作按钮（默认只有一个删除） */
  actions?: { key: string; label: string; icon?: ReactNode; danger?: boolean; onClick: () => void }[];
  /** 是否禁用滑动 */
  disabled?: boolean;
}

/**
 * 左滑显示删除按钮的卡片容器（类似 iOS 列表交互）。
 *
 * 特性：
 *  - 触摸滑动阈值 60px 展开操作区域
 *  - 点击空白区域自动收回
 *  - 删除按钮最小触控区域 44x44px
 *  - 同时保留原有点击/右键等事件
 */
export function SwipeableCard({ children, onDelete, actions, disabled }: SwipeableCardProps) {
  const [swipeX, setSwipeX] = useState(0);
  const startX = useRef(0);
  const startY = useRef(0);
  const isSwipingH = useRef(false);
  const openedRef = useRef(false);

  const actionButtons =
    actions ??
    ([
      {
        key: "delete",
        label: "删除",
        icon: <Trash2 size={18} />,
        danger: true,
        onClick: onDelete,
      },
    ] as const);

  const actionWidth = actionButtons.length * 72; // 每个按钮约 72px

  const handleTouchStart = useCallback(
    (e: React.TouchEvent) => {
      if (disabled) return;
      startX.current = e.touches[0].clientX;
      startY.current = e.touches[0].clientY;
      isSwipingH.current = false;
    },
    [disabled]
  );

  const handleTouchMove = useCallback(
    (e: React.TouchEvent) => {
      if (disabled) return;
      const dx = e.touches[0].clientX - startX.current;
      const dy = e.touches[0].clientY - startY.current;

      // 判断水平滑动（水平位移 > 垂直位移 且 > 10px）
      if (!isSwipingH.current && Math.abs(dx) > 10 && Math.abs(dx) > Math.abs(dy)) {
        isSwipingH.current = true;
      }

      if (isSwipingH.current) {
        // 限制滑动范围：展开不超过 actionWidth，右滑不超过 0（关闭状态）
        const newX = openedRef.current
          ? Math.max(-actionWidth, Math.min(0, dx - actionWidth))
          : Math.max(-actionWidth, Math.min(0, dx));
        setSwipeX(newX);
      }
    },
    [disabled, actionWidth]
  );

  const handleTouchEnd = useCallback(() => {
    if (disabled || !isSwipingH.current) return;
    isSwipingH.current = false;

    // 滑过半程 → 展开；否则收回
    if (swipeX < -actionWidth * 0.4) {
      setSwipeX(-actionWidth);
      openedRef.current = true;
    } else {
      setSwipeX(0);
      openedRef.current = false;
    }
  }, [disabled, swipeX, actionWidth]);

  // 点击外部关闭
  const handleClickOutside = useCallback(() => {
    if (openedRef.current) {
      setSwipeX(0);
      openedRef.current = false;
    }
  }, []);

  return (
    <div className="relative overflow-hidden">
      {/* 操作按钮（在卡片背后） */}
      <div
        className="absolute right-0 top-0 bottom-0 flex items-stretch"
        style={{ width: actionWidth }}
      >
        {actionButtons.map((btn) => (
          <button
            key={btn.key}
            onClick={(e) => {
              e.stopPropagation();
              btn.onClick();
              setSwipeX(0);
              openedRef.current = false;
            }}
            className={`flex w-[72px] flex-col items-center justify-center gap-1 text-xs font-medium transition-colors ${
              btn.danger
                ? "bg-[var(--error)] text-white"
                : "bg-[var(--accent)] text-white"
            }`}
          >
            {btn.icon}
            {btn.label}
          </button>
        ))}
      </div>

      {/* 卡片主体（可滑动） */}
      <div
        className="relative bg-[var(--background)] transition-transform duration-200 ease-out"
        style={{
          transform: `translateX(${swipeX}px)`,
        }}
        onTouchStart={handleTouchStart}
        onTouchMove={handleTouchMove}
        onTouchEnd={handleTouchEnd}
        onClick={handleClickOutside}
      >
        {children}
      </div>
    </div>
  );
}
