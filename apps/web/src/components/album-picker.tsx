"use client";

import { useEffect, useState } from "react";
import { Folder, FolderPlus, LoaderCircle, X } from "lucide-react";
import Link from "next/link";
import { addAssetsToAlbum, fetchAlbums, type Album } from "@/lib/api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 选择相册弹窗：把选中的照片加入某个相册。
 * 使用页面内自定义弹窗（不使用浏览器原生 confirm/alert）。
 */
export function AlbumPicker({
  open,
  assetIds,
  onClose,
  onAdded,
}: {
  open: boolean;
  assetIds: string[];
  onClose: () => void;
  onAdded: (albumName: string) => void;
}) {
  const { t } = useI18n();
  const [albums, setAlbums] = useState<Album[]>([]);
  const [loading, setLoading] = useState(false);
  const [addingId, setAddingId] = useState<string | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open || assetIds.length === 0) return;
    let active = true;
    const loadAlbums = async () => {
      setError("");
      setLoading(true);
      try {
        const result = await fetchAlbums();
        if (active) setAlbums(result.items);
      } catch (e) {
        if (active) setError((e as Error).message || t("common:albums.pickerLoadFailed"));
      } finally {
        if (active) setLoading(false);
      }
    };
    void loadAlbums();
    return () => { active = false; };
  }, [open, assetIds, t]);

  if (!open) return null;

  async function handleAdd(album: Album) {
    if (addingId) return;
    setAddingId(album.id);
    setError("");
    try {
      await addAssetsToAlbum(album.id, assetIds);
      onAdded(album.name);
      onClose();
    } catch (e) {
      setError((e as Error).message || t("common:albums.pickerAddFailed"));
    } finally {
      setAddingId(null);
    }
  }

  return (
    <div className="fixed inset-0 z-[90] flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/50 backdrop-blur-md" onClick={onClose} />
      <div className="relative z-10 w-full max-w-[420px] rounded-xl border border-line bg-surface-raised shadow-[var(--shadow)]">
        <div className="flex items-center justify-between border-b border-line px-5 py-4">
          <h3 className="text-[15px] font-semibold text-foreground">{t("common:albums.addToAlbum")}</h3>
          <button onClick={onClose} className="rounded-full p-1.5 text-muted transition hover:bg-surface hover:text-foreground" aria-label={t("common:common.close")}>
            <X size={18} />
          </button>
        </div>

        <div className="max-h-[50vh] overflow-y-auto p-3">
          {error && <p className="mb-2 rounded-lg bg-error/10 px-3 py-2 text-[13px] text-error">{error}</p>}
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-10 text-sm text-muted">
              <LoaderCircle size={16} className="animate-spin" /> {t("common:albums.pickerLoading")}
            </div>
          ) : albums.length === 0 ? (
            <div className="flex flex-col items-center gap-2 py-10 text-center text-muted">
              <FolderPlus size={28} strokeWidth={1.3} />
              <p className="text-sm">{t("common:albums.empty")}</p>
              <Link href={ROUTES.albums} className="text-sm font-medium text-accent hover:underline">{t("common:albums.goCreate")}</Link>
            </div>
          ) : (
            <ul className="space-y-1">
              {albums.map((album) => (
                <li key={album.id}>
                  <button
                    onClick={() => void handleAdd(album)}
                    disabled={addingId !== null}
                    className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition hover:bg-accent-soft disabled:opacity-60"
                  >
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-surface text-muted">
                      <Folder size={17} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[14px] font-medium text-foreground">{album.name}</span>
                      {album.description && <span className="block truncate text-xs text-muted">{album.description}</span>}
                    </span>
                    {addingId === album.id && <LoaderCircle size={15} className="animate-spin text-muted" />}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="border-t border-line px-5 py-3 text-xs text-muted">
          {t("common:albums.pickerPhotoCount", { n: assetIds.length })}
        </div>
      </div>
    </div>
  );
}
