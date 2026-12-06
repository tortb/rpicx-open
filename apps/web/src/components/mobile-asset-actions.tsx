"use client";

import { Eye, Edit3, FolderPlus, Link2, Trash2 } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { ActionSheet, type ActionSheetItem } from "./action-sheet";

export type AssetMobileAction = "view" | "edit" | "add-to-album" | "generate-links" | "delete";

interface MobileAssetActionsProps {
  open: boolean;
  onClose: () => void;
  onAction: (action: AssetMobileAction) => void;
}

/**
 * 移动端资产操作面板（通过 ActionSheet 弹出）。
 *
 * 替代桌面端右键菜单，通过长按或点击触发，
 * 包含查看、编辑、加入相册、生成外链、删除等操作。
 */
export function MobileAssetActions({ open, onClose, onAction }: MobileAssetActionsProps) {
  const { t } = useI18n();
  const items: ActionSheetItem[] = [
    { key: "view", label: t("common:mediaGrid.viewLarge"), icon: <Eye size={20} />, onClick: () => onAction("view") },
    { key: "edit", label: t("common:mediaGrid.editImage"), icon: <Edit3 size={20} />, onClick: () => onAction("edit") },
    { key: "add-to-album", label: t("common:albums.addToAlbum"), icon: <FolderPlus size={20} />, onClick: () => onAction("add-to-album") },
    { key: "generate-links", label: t("common:mediaGrid.generateLinks"), icon: <Link2 size={20} />, onClick: () => onAction("generate-links") },
    { key: "delete", label: t("common:common.delete"), icon: <Trash2 size={20} />, danger: true, onClick: () => onAction("delete") },
  ];

  return <ActionSheet open={open} onClose={onClose} title={t("common:mediaGrid.actionsTitle")} items={items} />;
}
