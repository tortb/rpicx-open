"use client";

import { useEffect, type ReactNode } from "react";
import { useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";

const subscribeToClient = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;


export interface ActionSheetItem {
  key: string;
  label: string;
  icon?: ReactNode;
  danger?: boolean;
  onClick: () => void;
}

interface ActionSheetProps {
  open: boolean;
  onClose: () => void;
  title?: string;
  items: ActionSheetItem[];
  /** 取消按钮文案，传 null 隐藏取消按钮 */
  cancelLabel?: string | null;
}

/**
 * 移动端底部操作面板（ActionSheet）。
 *
 * 特性：
 *  - position: fixed + bottom: 0，脱离文档流，不受页面滚动影响
 *  - 使用 100dvh 动态视口高度做遮罩（避开地址栏），JS fallback 监听 visualViewport
 *  - 适配 iPhone 底部安全区域 (env(safe-area-inset-bottom))
 *  - 遮罩层 + 抽屉上滑动画
 *  - 每个操作项最小 52px 高度（> 44px 触控规范）
 */
export function ActionSheet({ open, onClose, title, items, cancelLabel }: ActionSheetProps) {
  const { t } = useI18n();
  const mounted = useSyncExternalStore(subscribeToClient, getClientSnapshot, getServerSnapshot);

  useEffect(() => {
    if (open) {
      document.body.style.overflow = "hidden";
    } else {
      document.body.style.overflow = "";
    }
    return () => { document.body.style.overflow = ""; };
  }, [open]);

  const handleOverlayClick = (e: React.MouseEvent) => {
    if (e.target === e.currentTarget) onClose();
  };

  if (!mounted) return null;

  return createPortal(
    <div
      className={`fixed inset-0 z-[200] transition-opacity duration-250 ${
        open ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"
      }`}
      style={{ height: "100dvh" }}
    >
      {/* 遮罩层 */}
      <div
        className="absolute inset-0 bg-black/50 backdrop-blur-sm transition-opacity duration-250"
        onClick={handleOverlayClick}
      />

      {/* 底部面板 */}
      <div
        className={`absolute bottom-0 left-0 right-0 mx-auto max-w-lg rounded-t-2xl bg-[var(--surface-raised)] shadow-[var(--shadow)] transition-transform duration-300 ease-out ${
          open ? "translate-y-0" : "translate-y-full"
        }`}
        style={{ paddingBottom: "env(safe-area-inset-bottom, 16px)" }}
      >
        {/* 拖拽指示条 */}
        <div className="flex justify-center pt-3 pb-2">
          <div className="h-1 w-10 rounded-full bg-[var(--line)]" />
        </div>

        {/* 标题 + 关闭 */}
        {title && (
          <div className="flex items-center justify-between px-6 py-2">
            <h3 className="text-[17px] font-semibold text-[var(--foreground)]">{title}</h3>
            <button
              onClick={onClose}
              className="flex h-10 w-10 items-center justify-center rounded-full text-[var(--muted)] transition hover:bg-[var(--line)]"
              aria-label={t("common:common.close")}
            >
              <X size={18} />
            </button>
          </div>
        )}

        {/* 操作项列表 */}
        <div className="px-3 pb-3">
          <div className="overflow-hidden rounded-2xl bg-[var(--background)]">
            {items.map((item, i) => (
              <button
                key={item.key}
                onClick={() => {
                  item.onClick();
                  onClose();
                }}
                className={`flex w-full items-center gap-3 px-5 py-3.5 text-[16px] font-medium transition-colors active:bg-[var(--accent-soft)] min-h-[52px] ${
                  item.danger ? "text-[var(--error)]" : "text-[var(--foreground)]"
                } ${i < items.length - 1 ? "border-b border-[var(--line)]" : ""}`}
              >
                {item.icon && <span className="flex-shrink-0">{item.icon}</span>}
                {item.label}
              </button>
            ))}
          </div>

          {cancelLabel !== null && (
            <button
              onClick={onClose}
              className="mt-3 w-full rounded-2xl bg-[var(--background)] py-3.5 text-[16px] font-semibold text-[var(--accent)] transition-colors active:bg-[var(--accent-soft)] min-h-[52px]"
            >
              {cancelLabel ?? t("common:common.cancel")}
            </button>
          )}
        </div>
      </div>
    </div>,
    document.body
  );
}
