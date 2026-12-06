"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams, useSearchParams } from "next/navigation";
import { AssetViewer } from "@/components/asset-viewer";
import { fetchAssetDetail } from "@/lib/api";

export default function AssetDetailPage() {
  const params = useParams<{ id: string }>();
  const searchParams = useSearchParams();
  const { data, isLoading, error } = useQuery({
    queryKey: ["asset", params.id],
    queryFn: () => fetchAssetDetail(params.id),
    enabled: !!params.id,
  });

  return (
    <AssetViewer
      asset={data?.asset ?? null}
      metadata={data?.metadata}
      hlsUrl={data?.hls_url}
      livePhotoMotionUrl={data?.live_photo_motion_url}
      loading={isLoading}
      error={error ? (error as Error).message : null}
      // 优先使用后端返回的相邻资产（每次切换随详情重新获取，可持续浏览）；
      // 兼容旧数据时回退到 URL 参数
      prevAssetId={data?.prev_asset_id ?? searchParams.get("prev") ?? undefined}
      nextAssetId={data?.next_asset_id ?? searchParams.get("next") ?? undefined}
    />
  );
}
