// 前端 CSP 口径（S-29）。生产与开发分两套：
// - 生产：script-src 只放行自身脚本 + 每次响应独立 nonce，并由 middleware 把
//   nonce 同步给 Next 的内联引导脚本与 root layout 的主题脚本；不再使用
//   'unsafe-inline'（正是它让任意注入的内联脚本获得执行权）。
// - 开发：必须保留 HMR 所需的 ws/eval/内联热更新脚本，否则本地与 e2e 起不来。
// connect-src 生产只留 https/wss：明文 http 外联等于给注入脚本开了外传通道。
export function buildCSP(production: boolean, nonce?: string): string {
  const scriptSrc = production
    ? `script-src 'self'${nonce ? ` 'nonce-${nonce}'` : ""}`
    : "script-src 'self' 'unsafe-inline' 'unsafe-eval'";
  const connectSrc = production
    ? "connect-src 'self' https: wss:"
    : "connect-src 'self' http: https: ws: wss:";
  return [
    "default-src 'self'",
    scriptSrc,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "media-src 'self' blob: https:",
    // worker-src：hls.js 用 blob URL 建内联 Worker（asset-viewer），缺这条会落回 default-src 被拦（S-63）
    "worker-src 'self' blob:",
    "font-src 'self' data:",
    connectSrc,
    "object-src 'none'",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join("; ");
}
