"use client";

import { useEffect, useMemo, useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Check, Copy, ImageIcon } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { ThemeToggle } from "@/components/theme-toggle";
import { BatchLinkGenerator } from "@/components/link-generator";
import { fetchTimeline, type Asset } from "@/lib/api";
import { mediaUrl } from "@/lib/media";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

function CopyBtn({ text }: { text: string }) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  return (
    <button
      onClick={async () => { await navigator.clipboard.writeText(text); setCopied(true); setTimeout(() => setCopied(false), 1500); }}
      className="inline-flex items-center gap-1 rounded-lg bg-surface px-2.5 py-1.5 text-[11px] font-medium text-foreground transition hover:bg-accent hover:text-white"
    >
      {copied ? <Check size={12} /> : <Copy size={12} />}
      {copied ? t("common:common.copied") : t("common:links.directLink")}
    </button>
  );
}

export default function LinksPage() {
  const { t } = useI18n();
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [urls, setUrls] = useState<Record<string, string>>({});
  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, error } =
    useInfiniteQuery({
      queryKey: ["links-assets"],
      queryFn: ({ pageParam }) => fetchTimeline(pageParam as string | undefined),
      initialPageParam: undefined as string | undefined,
      getNextPageParam: (last) => last.next_cursor || undefined,
      staleTime: 30_000,
    });

  const allAssets: Asset[] = useMemo(
    () => data?.pages.flatMap((p) => p.items.flatMap((g) => g.assets)) ?? [],
    [data]
  );

  // 直链按资产实际存储节点生成（OSS→CDN，本地→/media/ 代理），保证链接真实可用。
  useEffect(() => {
    let cancelled = false;
    (async () => {
      const entries = await Promise.all(allAssets.map(async (a) => [a.object_key, await mediaUrl(a.object_key, a.storage_config_id, a.moderation_status)] as const));
      if (!cancelled) setUrls(Object.fromEntries(entries));
    })();
    return () => { cancelled = true; };
  }, [allAssets]);

  const toggle = (id: string) => setSelected((prev) => { const n = new Set(prev); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const selectedAssets = allAssets.filter((a) => selected.has(a.id));

  if (error) return <div className="flex min-h-screen items-center justify-center text-muted"><p className="text-lg font-medium">{t("common:common.loadFailed")}</p></div>;

  return (
    <main className="min-h-screen animate-page-enter bg-background px-6 py-6 text-foreground sm:px-10 lg:px-16">
      <PageHeader
        title={t("common:links.title")}
        description={t("common:links.description")}
        back={{ href: ROUTES.library, label: t("common:nav.library") }}
        actions={<ThemeToggle />}
        className="mx-auto mb-0 max-w-[1280px]"
      />
      <div className="mx-auto max-w-[1280px] pt-10">
        {selectedAssets.length > 0 && (
          <div className="mt-6">
            <BatchLinkGenerator assets={selectedAssets.map((a) => ({ objectKey: a.object_key, originalName: a.original_name, storageConfigID: a.storage_config_id, moderationStatus: a.moderation_status }))} />
          </div>
        )}

        {isLoading ? (
          <div className="mt-8 overflow-x-auto" aria-busy="true" aria-label={t("common:links.loadingAria")}>
            <table className="w-full text-left text-sm">
              <tbody>
                {Array.from({ length: 6 }).map((_, i) => (
                  <tr key={i} className="border-b border-line/50">
                    <td className="py-3 pr-4"><div className="skeleton-shimmer h-5 w-5 rounded" /></td>
                    <td className="py-3 pr-4"><div className="skeleton-shimmer h-3.5 w-40 rounded-md" /></td>
                    <td className="py-3 pr-4"><div className="skeleton-shimmer h-3 w-12 rounded-md" /></td>
                    <td className="py-3 pr-4"><div className="skeleton-shimmer h-3 w-14 rounded-md" /></td>
                    <td className="py-3 pr-4"><div className="skeleton-shimmer h-7 w-16 rounded-full" /></td>
                    <td className="py-3"><div className="skeleton-shimmer h-7 w-20 rounded-full" /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : allAssets.length === 0 ? (
          <div className="flex min-h-[40vh] flex-col items-center justify-center gap-2 text-muted">
            <ImageIcon size={32} strokeWidth={1.3} />
            <p className="text-sm">{t("common:links.empty")}</p>
          </div>
        ) : (
          <div className="mt-8 overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr className="border-b border-line text-[11px] text-muted">
                  <th className="pb-3 pr-4 font-medium w-10">#</th>
                  <th className="pb-3 pr-4 font-medium">{t("common:viewer.fileName")}</th>
                  <th className="pb-3 pr-4 font-medium">{t("common:viewer.fileType")}</th>
                  <th className="pb-3 pr-4 font-medium">{t("common:viewer.fileSize")}</th>
                  <th className="pb-3 pr-4 font-medium">{t("common:links.directLink")}</th>
                  <th className="pb-3 font-medium">Markdown</th>
                </tr>
              </thead>
              <tbody>
                {allAssets.map((a) => {
                  const url = urls[a.object_key] ?? `${a.object_key ? "/media/" + a.object_key : ""}`;
                  const isVideo = /\.(mp4|mov|mkv|webm|avi|flv|wmv|m4v|m2ts|ts)$/i.test(a.object_key);
                  const md = isVideo ? `[${a.original_name}](${url})` : `![${a.original_name}](${url})`;
                  return (
                    <tr key={a.id} className={`border-b border-line/50 transition ${selected.has(a.id) ? "bg-accent-soft" : "hover:bg-surface"}`}>
                      <td className="py-3 pr-4">
                        <button onClick={() => toggle(a.id)} className={`flex h-5 w-5 items-center justify-center rounded border-2 transition ${selected.has(a.id) ? "border-accent bg-accent text-white" : "border-line"}`}>
                          {selected.has(a.id) && <Check size={12} />}
                        </button>
                      </td>
                      <td className="py-3 pr-4 font-medium max-w-[280px] truncate">{a.original_name}</td>
                      <td className="py-3 pr-4 text-muted text-xs">{a.media_type}</td>
                      <td className="py-3 pr-4 text-muted text-xs">{(a.size_bytes / 1024).toFixed(1)} KB</td>
                      <td className="py-3 pr-4"><CopyBtn text={url} /></td>
                      <td className="py-3"><CopyBtn text={md} /></td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {hasNextPage && (
          <div className="flex justify-center py-10">
            <button onClick={() => fetchNextPage()} disabled={isFetchingNextPage} className="rounded-full border border-line px-5 py-2 text-sm text-muted transition hover:text-foreground disabled:opacity-50">
              {isFetchingNextPage ? t("common:links.loadingMore") : t("common:links.loadMore")}
            </button>
          </div>
        )}
      </div>
    </main>
  );
}
