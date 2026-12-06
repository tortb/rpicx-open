"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Edit3, Eye, FolderPlus, Link2, Trash2 } from "lucide-react";
import { useDevice } from "@/lib/device";
import { useI18n } from "@/lib/i18n/provider";
import { ActionSheet, type ActionSheetItem } from "./action-sheet";

export type ContextMenuAction = "view" | "edit" | "add-to-album" | "generate-links" | "delete";

interface AssetContextMenuProps {
  x: number;
  y: number;
  onClose: () => void;
  onAction: (action: ContextMenuAction) => void;
}

const menuItems: { key: ContextMenuAction; icon: React.ReactNode; labelKey: string; danger?: boolean }[] = [
  { key: "view", icon: <Eye size={15} />, labelKey: "common:mediaGrid.viewLarge" },
  { key: "edit", icon: <Edit3 size={15} />, labelKey: "common:mediaGrid.edit" },
  { key: "add-to-album", icon: <FolderPlus size={15} />, labelKey: "common:albums.addToAlbum" },
  { key: "generate-links", icon: <Link2 size={15} />, labelKey: "common:mediaGrid.generateLinks" },
  { key: "delete", icon: <Trash2 size={15} />, labelKey: "common:common.delete", danger: true },
];

export function AssetContextMenu({ x, y, onClose, onAction }: AssetContextMenuProps) {
  const { t } = useI18n();
  const ref = useRef<HTMLDivElement>(null);
  const { isMobile } = useDevice();

  useEffect(() => {
    const handler = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onClose();
    };
    const timer = setTimeout(() => document.addEventListener("click", handler), 0);
    document.addEventListener("contextmenu", onClose);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("click", handler);
      document.removeEventListener("contextmenu", onClose);
    };
  }, [onClose]);

  // 根据窗口边界调整位置（桌面端右键菜单）
  const [adjustedPos, setAdjustedPos] = useState({ x, y });
  useEffect(() => {
    if (!ref.current) return;
    const rect = ref.current.getBoundingClientRect();
    let ax = x, ay = y;
    if (ax + rect.width > window.innerWidth) ax = window.innerWidth - rect.width - 8;
    if (ay + rect.height > window.innerHeight) ay = window.innerHeight - rect.height - 8;
    setAdjustedPos({ x: ax, y: ay });
  }, [x, y]);

  // 移动端 → 使用 ActionSheet（通过 createPortal 固定于底部）
  if (isMobile) {
    const sheetItems: ActionSheetItem[] = menuItems.map((item) => ({
      key: item.key,
      label: t(item.labelKey),
      icon: item.icon,
      danger: item.danger,
      onClick: () => onAction(item.key),
    }));

    return createPortal(
      <ActionSheet
        open
        onClose={onClose}
        title={t("common:mediaGrid.actionsTitle")}
        items={sheetItems}
      />,
      document.body
    );
  }

  // 桌面端 → 右键弹出菜单
  return createPortal(
    <div
      ref={ref}
      className="fixed z-[100] min-w-[160px] rounded-2xl border border-line bg-surface-raised p-1.5 shadow-[var(--shadow)] backdrop-blur-xl animate-in fade-in zoom-in-95 duration-150"
      style={{ left: adjustedPos.x, top: adjustedPos.y }}
    >
      {menuItems.map((item) => (
        <button
          key={item.key}
          onClick={() => onAction(item.key)}
          className={`flex min-h-10 w-full items-center gap-2.5 rounded-xl px-3 py-2 text-[13px] font-medium transition-colors ${
            item.danger
              ? "text-red-500 hover:bg-red-500/10"
              : "text-foreground hover:bg-accent-soft hover:text-accent"
          }`}
        >
          {item.icon}
          {t(item.labelKey)}
        </button>
      ))}
    </div>,
    document.body
  );
}
