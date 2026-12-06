"use client";

import { useCallback, useRef } from "react";
import { Camera, FolderOpen, FolderPlus, Image as ImageIcon } from "lucide-react";
import { ActionSheet, type ActionSheetItem } from "./action-sheet";
import { useDevice } from "@/lib/device";
import { useMounted } from "@/components/ui/use-media";
import { useI18n } from "@/lib/i18n/provider";

interface MobileUploadProps {
  open: boolean;
  onClose: () => void;
  onFilesSelected: (files: File[]) => void;
}

/**
 * 移动端文件选择组件。
 *
 * 通过 ActionSheet 提供入口：
 *   1. 拍照（capture="environment" 调用后置摄像头）
 *   2. 从相册选择（accept="image/*,video/*" multiple）
 *   3. 从文件选择（无类型限制，由调用方二次过滤）
 *   4. 整个文件夹（浏览器支持 webkitdirectory 时才出现）
 *
 * 使用隐藏的 input[type=file] 触发原生选择器，
 * 每个入口用不同的 accept/capture 属性新建输入实例，
 * 避免 iOS Safari 上 accept 混合 image+video 导致视频不可选的问题。
 */
export function MobileUpload({ open, onClose, onFilesSelected }: MobileUploadProps) {
  const cameraRef = useRef<HTMLInputElement>(null);
  const albumRef = useRef<HTMLInputElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const folderRef = useRef<HTMLInputElement>(null);
  const { hasCoarsePointer } = useDevice();
  const { t } = useI18n();
  const mounted = useMounted();
  const canUploadFolder = mounted && "webkitdirectory" in HTMLInputElement.prototype;

  const handleFiles = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const files = e.target.files;
      if (!files || files.length === 0) return;
      const selected = Array.from(files).filter((file) => {
        if (file.type && (file.type.startsWith("image/") || file.type.startsWith("video/"))) return true;
        const ext = file.name.split(".").pop()?.toLowerCase() || "";
        return ["jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "mp4", "mov", "avi", "webm", "m4v"].includes(ext);
      });
      if (selected.length) onFilesSelected(selected);
      // 重置 input 以便相同文件可再次选择
      e.target.value = "";
    },
    [onFilesSelected]
  );

  const items: ActionSheetItem[] = [
    {
      key: "camera",
      label: t("ui.uploadCamera"),
      icon: <Camera size={20} />,
      onClick: () => cameraRef.current?.click(),
    },
    {
      key: "album",
      label: t("ui.uploadAlbum"),
      icon: <ImageIcon size={20} />,
      onClick: () => albumRef.current?.click(),
    },
    {
      key: "file",
      label: t("ui.uploadFromFiles"),
      icon: <FolderOpen size={20} />,
      onClick: () => fileRef.current?.click(),
    },
    // iOS Safari 不支持 webkitdirectory，不支持时不显示这一项（而不是点了没反应）
    ...(canUploadFolder
      ? [{
          key: "folder",
          label: t("ui.uploadFolder"),
          icon: <FolderPlus size={20} />,
          onClick: () => folderRef.current?.click(),
        }]
      : []),
  ];

  return (
    <>
      {/* 拍照：video/* 在某些安卓上可能无法启动相机，image/* 更可靠 */}
      <input
        ref={cameraRef}
        type="file"
        accept="image/*"
        capture="environment"
        className="sr-only"
        onChange={handleFiles}
      />

      {/* 相册：触屏设备不设 accept 限制（避免 iOS 视频不可选），由 handleFiles 过滤 */}
      <input
        ref={albumRef}
        type="file"
        accept={hasCoarsePointer ? undefined : "image/*,video/*"}
        multiple
        className="sr-only"
        onChange={handleFiles}
      />

      {/* 文件选择器：无类型限制 */}
      <input
        ref={fileRef}
        type="file"
        accept="*/*"
        multiple
        className="sr-only"
        onChange={handleFiles}
      />

      {/* 整个文件夹：非媒体文件由 handleFiles 过滤 */}
      {canUploadFolder && (
        <input
          ref={folderRef}
          type="file"
          multiple
          className="sr-only"
          {...({ webkitdirectory: "", directory: "" } as React.InputHTMLAttributes<HTMLInputElement>)}
          onChange={handleFiles}
        />
      )}

      <ActionSheet
        open={open}
        onClose={onClose}
        title={t("ui.uploadSheetTitle")}
        items={items}
      />
    </>
  );
}
