"use client";

import { ClipboardPaste, UploadCloud } from "lucide-react";
import { DragEvent, useRef, useState } from "react";
import { useUploadQueue } from "@/lib/upload-queue";
import { useI18n } from "@/lib/i18n/provider";

export function UploadDropzone() {
  const { t } = useI18n();
  const addFiles = useUploadQueue((state) => state.addFiles);
  const inputRef = useRef<HTMLInputElement>(null);
  const [active, setActive] = useState(false);

  function accept(files: FileList | File[]) {
    const selected = Array.from(files).filter((file) => {
      if (file.type && (file.type.startsWith("image/") || file.type.startsWith("video/"))) return true;
      // 移动端部分浏览器返回空 MIME（尤其视频），按扩展名兜底
      const ext = file.name.split(".").pop()?.toLowerCase() || "";
      return ["jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "mp4", "mov", "avi", "webm", "m4v"].includes(ext);
    });
    if (selected.length) addFiles(selected);
  }
  function onDrop(event: DragEvent<HTMLDivElement>) { event.preventDefault(); setActive(false); accept(event.dataTransfer.files); }

  // iOS 上 accept 同时含 image/* 与 video/* 时相册里视频不可选，触屏设备放开限制，
  // 由 accept() 客户端过滤，保证移动端能选择视频。
  const pickerAccept = typeof window !== "undefined" && window.matchMedia?.("(pointer: coarse)").matches ? undefined : "image/*,video/*";

  return (
    <div onDragOver={(event) => { event.preventDefault(); setActive(true); }} onDragLeave={() => setActive(false)} onDrop={onDrop} onPaste={(event) => accept(event.clipboardData.files)} className={`rounded-2xl border border-dashed p-10 text-center transition-colors ${active ? "border-[var(--accent)] bg-[var(--accent-soft)]" : "border-[var(--line)] bg-[var(--surface)]"}`}>
      <input ref={inputRef} type="file" accept={pickerAccept} multiple className="sr-only" onChange={(event) => event.target.files && accept(event.target.files)} />
      <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]"><UploadCloud size={25} strokeWidth={1.6} /></div>
      <h2 className="mt-5 font-semibold">{t("common:upload.dropzoneTitle")}</h2>
      <p className="mt-2 text-sm text-[var(--muted)]">{t("common:upload.dropzoneHint")}</p>
      <div className="mt-6 flex flex-wrap justify-center gap-3"><button onClick={() => inputRef.current?.click()} className="inline-flex h-11 items-center rounded-full bg-[var(--foreground)] px-5 text-sm font-medium text-[var(--background)] transition hover:opacity-80">{t("common:ui.uploadFiles")}</button><span className="inline-flex h-11 items-center gap-2 rounded-full border border-[var(--line)] px-4 text-sm text-[var(--muted)]"><ClipboardPaste size={16} /> {t("common:upload.pasteSupported")}</span></div>
    </div>
  );
}
