/**
 * 外链格式化：资产详情页（单个）与文件库（批量复制）共用同一套规则，
 * 避免两处实现漂移。URL 由调用方解析（含 Spec 06/08 的审核闸门口径）。
 */
export type LinkFormat = "url" | "markdown" | "markdown_linked" | "html" | "bbcode";

const VIDEO_EXTS = /\.(mp4|mov|mkv|webm|avi|flv|wmv|m4v|m2ts|ts)$/i;

export function isVideoKey(key: string): boolean {
  return VIDEO_EXTS.test(key);
}

export function formatLink(format: LinkFormat, url: string, name: string, video: boolean): string {
  switch (format) {
    case "url":
      return url;
    case "markdown":
      // 视频/非图片用文本链接而非图片语法
      return video ? `[${name}](${url})` : `![${name}](${url})`;
    case "markdown_linked":
      return video ? `[${name}](${url})` : `[![${name}](${url})](${url})`;
    case "html":
      return video
        ? `<video src="${url}" controls></video>`
        : `<img src="${url}" alt="${name}" />`;
    case "bbcode":
      return video ? `[url=${url}]${name}[/url]` : `[img]${url}[/img]`;
    default:
      return url;
  }
}

/** 批量复制菜单的四种常用格式（标签为语言中性缩写，无需翻译）。 */
export const COPY_LINK_FORMATS: { key: LinkFormat; label: string }[] = [
  { key: "url", label: "URL" },
  { key: "markdown", label: "Markdown" },
  { key: "html", label: "HTML" },
  { key: "bbcode", label: "BBCode" },
];
