"use client";

import { useState, useEffect } from "react";
import { FolderOpen, Plus } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import Link from "next/link";
import { ThemeToggle } from "@/components/theme-toggle";
import Dialog from "@/components/dialog";
import { apiFetch } from "@/lib/auth";
import type { Album } from "@/lib/api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

export default function AlbumsPage() {
  const { t } = useI18n();
  const [albums, setAlbums] = useState<Album[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [newName, setNewName] = useState("");
  const [creating, setCreating] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<{ id: string; name: string } | null>(null);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);

  const refresh = async () => {
    try { const result = await apiFetch<{ items: Album[] }>("/albums"); setAlbums(result.items); setError(null); }
    catch (e) { setError((e as Error).message); }
  };

  useEffect(() => {
    (async () => {
      try { const result = await apiFetch<{ items: Album[] }>("/albums"); setAlbums(result.items); setError(null); }
      catch (e) { setError((e as Error).message); }
      finally { setLoading(false); }
    })();
  }, []);

  const create = async () => {
    if (!newName.trim()) return;
    setCreating(true);
    try { await apiFetch("/albums", { method: "POST", body: JSON.stringify({ name: newName.trim(), description: "" }) }); setNewName(""); await refresh(); }
    catch (e) { setError((e as Error).message); }
    finally { setCreating(false); }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleteDialogOpen(false);
    const { id } = deleteTarget;
    setDeleteTarget(null);
    try { await apiFetch(`/albums/${id}`, { method: "DELETE" }); await refresh(); }
    catch (e) { setError((e as Error).message); }
  };

  return (
    <main className="min-h-screen animate-page-enter bg-background px-6 py-6 text-foreground sm:px-10 lg:px-16">
      <PageHeader
        title={t("common:nav.albums")}
        back={{ href: ROUTES.library, label: t("common:nav.library") }}
        actions={<ThemeToggle />}
        className="mx-auto mb-0 max-w-[960px]"
      />
      <div className="mx-auto max-w-[960px] pt-10">
        <div className="flex gap-3 mb-8">
          <input value={newName} onChange={(e) => setNewName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && create()} placeholder={t("common:albums.newNamePlaceholder")} className="flex-1 rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent" />
          <button onClick={create} disabled={creating || !newName.trim()} className="inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"><Plus size={16} />{creating ? t("common:albums.creating") : t("common:albums.create")}</button>
        </div>
        {loading ? (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3" aria-busy="true" aria-label={t("common:albums.loadingAria")}>
            {Array.from({ length: 6 }).map((_, i) => (
              <div key={i} className="rounded-xl border border-line bg-surface-raised p-5">
                <div className="skeleton-shimmer h-4 w-1/2 rounded-md" />
                <div className="skeleton-shimmer mt-3 h-3 w-3/4 rounded-md" />
              </div>
            ))}
          </div>
        ) :
         error ? <div className="rounded-xl bg-red-500/10 p-3 text-sm text-red-500">{error}</div> :
         albums.length === 0 ? <div className="flex flex-col items-center py-20 gap-2 text-muted"><FolderOpen size={36} strokeWidth={1.3} /><p className="text-sm">{t("common:albums.empty")}</p></div> : (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {albums.map((a) => (
              <Link key={a.id} href={ROUTES.albumDetail(a.id)} className="group rounded-xl border border-line bg-surface-raised p-5 transition-colors hover:border-accent/40">
                <div className="flex items-center justify-between"><h3 className="font-semibold">{a.name}</h3><button onClick={(e) => { e.preventDefault(); setDeleteTarget({ id: a.id, name: a.name }); setDeleteDialogOpen(true); }} className="rounded-full p-1 text-muted opacity-0 transition group-hover:opacity-100 hover:text-red-500">×</button></div>
                {a.description && <p className="mt-2 text-sm text-muted line-clamp-2">{a.description}</p>}
              </Link>
            ))}
          </div>
        )}
      </div>
      {deleteTarget && (
        <Dialog
          open={deleteDialogOpen}
          title={t("common:albums.deleteTitle")}
          message={t("common:albums.deleteMessage", { name: deleteTarget.name })}
          onConfirm={confirmDelete}
          onCancel={() => { setDeleteDialogOpen(false); setDeleteTarget(null); }}
          variant="danger"
          confirmLabel={t("common:common.delete")}
        />
      )}
    </main>
  );
}
