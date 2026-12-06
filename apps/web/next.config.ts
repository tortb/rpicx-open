import type { NextConfig } from "next";

/**
 * 历史路径兼容重定向集中在这里维护，避免散落到页面组件中。
 */
// 前端安全响应头：与后端 middleware.SecurityHeaders 保持同一套基线，
// 覆盖 XSS 兜底（CSP）、点击劫持（frame-ancestors / X-Frame-Options）、
// MIME 嗅探、Referer 泄露与浏览器能力滥用。
//
// CSP 不在这里下发：它是每次响应各不相同的（含 per-request nonce，S-29），
// 统一由 src/middleware.ts 生成（口径见 src/lib/csp.ts），避免同一响应出现
// 两份 CSP 头导致浏览器叠加执行、口径分裂。
const securityHeaders = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  { key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" },
];

const nextConfig: NextConfig = {
  async redirects() {
    return [
      { source: "/admin/mail-config", destination: "/admin/login-config", statusCode: 302 },
    ];
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
