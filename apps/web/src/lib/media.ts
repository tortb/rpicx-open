/**
 * 媒体链接解析工具。
 *
 * 后端 /api/v1/system-configs/media-base 返回：
 *  - base_url：默认存储配置的 CDN 基础地址（https://cdn.example.com），对象 URL = base + "/" + objectKey；
 *  - nodes：所有已启用且配置了 CDN 域名的存储节点映射（storageConfigID → "https://cdn"）。
 *
 * 解析优先级：
 *  1. 传入资产所属存储节点（storage_config_id）且该节点配置了 CDN → 使用该节点 CDN；
 *  2. 默认存储配置了 CDN → 使用默认 CDN；
 *  3. 都不满足 → 回退到后端 origin 的 /media/ 路径（后端 /media/ 代理从资产
 *     所在存储引擎流式返回，OSS 私有桶经 SDK 凭证读取）。
 */
import { useEffect, useState } from "react";
import { apiFetch, API_BASE } from "./auth";

const API_ORIGIN = API_BASE.replace(/\/api\/v1\/?$/, "");

type MediaBase = { base_url: string; nodes?: Record<string, string> };

let cache: MediaBase | null | undefined;
let inflight: Promise<MediaBase> | null = null;

async function getMediaBase(): Promise<MediaBase> {
  if (cache !== undefined) return cache ?? { base_url: "", nodes: {} };
  inflight ??= (async () => {
    try {
      const data = await apiFetch<MediaBase>("/system-configs/media-base", { cache: "no-store" });
      return {
        base_url: (data?.base_url ?? "").replace(/\/+$/, ""),
        nodes: data?.nodes ?? {},
      };
    } catch {
      return { base_url: "", nodes: {} };
    }
  })().finally(() => { inflight = null; });
  const base = await inflight;
  cache = base;
  return base;
}

/**
 * 生成指定对象的可访问媒体 URL。
 * storageConfigID 为资产所属存储节点 ID：
 *  - 该节点配置了 CDN → 直接使用节点 CDN 链接；
 *  - 该节点未配置 CDN → 回退默认存储的 CDN（CDN 回源后端代理，任意引擎都能服务）；
 * 未传 storageConfigID 时使用默认存储的 CDN（base_url）兜底。
 * moderationStatus 为资产审核状态：非 approved（含空值以外的未知态）时一律走后端
 * /media/ 代理。CDN/桶直链一经拼出就不再受后端审核与封禁判定，还会被边缘缓存，
 * 等于让未过审内容可被取回（S-42）。不传该参数时保持原行为（调用方无审核信息）。
 */
export async function mediaUrl(objectKey: string, storageConfigID?: string, moderationStatus?: string): Promise<string> {
  if (moderationStatus && moderationStatus !== "approved") return `${API_ORIGIN}/media/${objectKey}`;
  const mb = await getMediaBase();
  if (storageConfigID) {
    const nodeBase = mb.nodes?.[storageConfigID];
    if (nodeBase) return `${nodeBase}/${objectKey}`;
    // 该节点未单独配置 CDN 时，回退到默认存储的 CDN（CDN 回源后端代理，
    // 任意引擎的文件都能服务），避免直接落到 /media/ 兜底路径。
    if (mb.base_url) return `${mb.base_url}/${objectKey}`;
    return `${API_ORIGIN}/media/${objectKey}`;
  }
  if (mb.base_url) return `${mb.base_url}/${objectKey}`;
  return `${API_ORIGIN}/media/${objectKey}`;
}

/**
 * 组件内异步解析资产的可访问媒体 URL（CDN 优先，未配置时回退后端 /media/ 代理）。
 * media-base 为模块级缓存：首次请求后立即返回，适合缩略图/查看器等渲染前取回 src。
 */
export function useMediaUrl(objectKey?: string, storageConfigID?: string, moderationStatus?: string): string {
  const [url, setUrl] = useState("");
  useEffect(() => {
    if (!objectKey) return;
    let cancelled = false;
    void mediaUrl(objectKey, storageConfigID, moderationStatus).then((u) => { if (!cancelled) setUrl(u); });
    return () => { cancelled = true; };
  }, [objectKey, storageConfigID, moderationStatus]);
  return url;
}
