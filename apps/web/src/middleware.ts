import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";
import { LOCALE_COOKIE, isSupportedLocale, pickFromAcceptLanguage } from "@/lib/i18n/locale";
import { buildCSP } from "@/lib/csp";

const isProduction = process.env.NODE_ENV === "production";

// i18n：语言不经 URL 路径。未设置 rpicx-locale cookie 时按 Accept-Language 归一化后写入，
// 使 SSR/客户端首屏语言一致（root layout 亦按同一优先级兜底判定）。
function detectLocale(request: NextRequest): string {
  const existing = request.cookies.get(LOCALE_COOKIE)?.value;
  if (existing && isSupportedLocale(existing)) return existing;
  return pickFromAcceptLanguage(request.headers.get("accept-language"));
}

export function middleware(request: NextRequest) {
  // S-29：生产 CSP 每次响应生成独立 nonce——
  // 1) 放进请求头 Content-Security-Policy，Next 会据此给自身的引导脚本批量带上 nonce；
  // 2) 放进 x-nonce，root layout 的主题内联脚本读取后声明 nonce；
  // 3) 响应头回写下发给浏览器执行。开发模式不带 nonce（保留 HMR 所需 unsafe-inline/eval）。
  const nonce = isProduction ? crypto.randomUUID().replaceAll("-", "") : "";
  const csp = buildCSP(isProduction, nonce || undefined);
  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  if (isProduction) requestHeaders.set("Content-Security-Policy", csp);
  const attachCSP = (response: NextResponse) => {
    response.headers.set("Content-Security-Policy", csp);
    return response;
  };

  const hasRefreshToken = (request.cookies.has("rpicx_signed_in") || request.cookies.has("rpicx-session"));
  // 需要登录才能访问的路径
  const protectedPaths = [
    "/library",
    "/albums",
    "/shared",
    "/links",
    "/trash",
    "/projects",
    "/settings",
    "/asset",
  ];
  const needsAuth = protectedPaths.some((p) =>
    request.nextUrl.pathname.startsWith(p)
  );
  if (!hasRefreshToken && needsAuth) {
    return attachCSP(NextResponse.redirect(new URL("/login", request.url)));
  }
  // Spec 17-6：后端直出的静态拦截页没有脚本、也写不了 cookie，它的语言入口用 ?lang=<locale>
  // 深链。这里把值写进 rpicx-locale cookie 并去掉该参数后回到同一路径——路径保持不变，
  // 之后 SSR/客户端首帧都按新 cookie 呈现。站内切换器仍只写 cookie、不碰 URL。
  const langParam = request.nextUrl.searchParams.get("lang");
  if (langParam && isSupportedLocale(langParam)) {
    const cleanUrl = request.nextUrl.clone();
    cleanUrl.searchParams.delete("lang");
    const redirected = NextResponse.redirect(cleanUrl);
    redirected.cookies.set(LOCALE_COOKIE, langParam, {
      path: "/",
      maxAge: 31536000,
      sameSite: "lax",
    });
    return attachCSP(redirected);
  }
  const response = NextResponse.next({ request: { headers: requestHeaders } });
  if (!request.cookies.has("rpicx-locale")) {
    response.cookies.set("rpicx-locale", detectLocale(request), {
      path: "/",
      maxAge: 31536000,
      sameSite: "lax",
    });
  }
  return attachCSP(response);
}

export const config = {
  // 全站生效：CSP（含 nonce）必须覆盖每个 HTML 文档；静态资源与图标无需经过。
  matcher: ["/((?!_next/|favicon.ico).*)"],
};
