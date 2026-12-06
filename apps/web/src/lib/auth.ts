import { ROUTES } from "@/lib/routes";
import { httpError } from "@/lib/upload-error";
import { localizeApiError } from "@/lib/i18n/api-error";
import { hardNavigate } from "@/lib/navigation";

export type AuthTokens = {
  access_token: string;
  /** 仅平滑迁移与测试使用；生产响应体里不会出现长期凭据（Spec 12）。 */
  refresh_token?: string;
  token_type: "Bearer";
  expires_in: number;
  session_id?: string;
  csrf_token?: string;
};

export type AuthUser = { id: string; email: string; nickname: string; preferred_language?: string | null };
type AuthResponse = { user: AuthUser; tokens: AuthTokens };
type APIEnvelope<T> = { code: number; error_code?: string; message: string; data: T };

// Spec 12：access token 只活在内存里，刷新页面向 /auth/refresh 静默换取；
// refresh token 由 HttpOnly Cookie 承载，JS 永远读不到（S-30）。
const LEGACY_KEYS = ["rpicx-refresh-token", "rpicx-access-token", "rpicx-session-id"] as const;
const SIGNED_IN_COOKIE = "rpicx_signed_in";
const LEGACY_SIGNED_IN_COOKIE = "rpicx-session";
const CSRF_HEADER = "X-CSRF-Token";
const AUTH_CHANNEL = "rpicx-auth";
const REFRESH_LOCK = "rpicx-auth-refresh";

export const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

let accessToken: string | null = null;
let sessionId: string | null = null;
let refreshPromise: Promise<string | null> | null = null;
let channel: BroadcastChannel | null = null;

function authChannel(): BroadcastChannel | null {
  if (typeof window === "undefined" || typeof BroadcastChannel === "undefined") return null;
  channel ??= new BroadcastChannel(AUTH_CHANNEL);
  return channel;
}

// 读到其他标签页的状态变化：登出要立刻让所有标签页生效，
// 新令牌要让等待中的标签页直接复用，避免跨标签并发刷新（Spec 12 §3.3）。
if (typeof window !== "undefined") {
  const broadcast = authChannel();
  if (broadcast) {
    broadcast.onmessage = (event: MessageEvent<{ type: string; accessToken?: string; sessionId?: string }>) => {
      const message = event.data;
      if (message?.type === "signed-out") {
        accessToken = null;
        sessionId = null;
        clearSignedInMarker();
        if (!/^\/(login|register|auth)(\/|$)/.test(window.location.pathname)) hardNavigate(ROUTES.login);
      } else if (message?.type === "token" && message.accessToken) {
        accessToken = message.accessToken;
        sessionId = message.sessionId ?? sessionId;
        markSignedIn();
      }
    };
  }
}

function broadcast(message: { type: string; accessToken?: string; sessionId?: string }) {
  authChannel()?.postMessage(message);
}

function readCookie(name: string): string | null {
  if (typeof document === "undefined") return null;
  const match = document.cookie.match(new RegExp(`(?:^|; )${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}=([^;]*)`));
  return match ? decodeURIComponent(match[1]) : null;
}

function csrfToken(): string {
  return readCookie("__Host-rpicx_csrf") ?? readCookie("rpicx_csrf") ?? "";
}

// 登录标记 Cookie 只用于 Next 中间件的路由跳转，不含任何凭据，也不被后端信任。
function markSignedIn() {
  if (typeof document === "undefined") return;
  document.cookie = `${SIGNED_IN_COOKIE}=1; Path=/; SameSite=Lax; Max-Age=2592000`;
  document.cookie = `${LEGACY_SIGNED_IN_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax`;
}

function clearSignedInMarker() {
  if (typeof document === "undefined") return;
  document.cookie = `${SIGNED_IN_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax`;
  document.cookie = `${LEGACY_SIGNED_IN_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax`;
}

/** 平滑迁移用：旧版本留在 localStorage 里的长期凭据（Spec 12 §7）。 */
function legacyRefreshToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem("rpicx-refresh-token"); // auth-storage:legacy
}

function clearLegacyStorage() {
  if (typeof window === "undefined") return;
  for (const key of LEGACY_KEYS) window.localStorage.removeItem(key);
  window.sessionStorage.removeItem("rpicx-access-token"); // auth-storage:legacy
}

function applySession(tokens: AuthTokens) {
  accessToken = tokens.access_token;
  sessionId = tokens.session_id ?? null;
  markSignedIn();
  broadcast({ type: "token", accessToken: tokens.access_token, sessionId: tokens.session_id });
}

export function clearSession() {
  accessToken = null;
  sessionId = null;
  clearLegacyStorage();
  clearSignedInMarker();
}

export function getAccessToken() {
  return accessToken;
}

export function getCurrentSessionId() {
  return sessionId;
}

function authHeaders(init: RequestInit): Headers {
  const headers = new Headers(init.headers);
  if (!(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`);
  const csrf = csrfToken();
  if (csrf) headers.set(CSRF_HEADER, csrf);
  headers.set("X-Requested-With", "rpicx");
  return headers;
}

export type OAuthStatus = { github: boolean; google: boolean; wechat: boolean; qq: boolean };

/**
 * 带鉴权读取二进制资源（管理员预览图片等）：<img src> 无法携带内存态 access token，
 * 因此先用 fetch + 认证头取回 Blob，再由调用方 createObjectURL。
 */
export async function fetchAuthorizedBlob(path: string): Promise<Blob> {
  const response = await fetch(`${API_BASE}${path}`, { headers: authHeaders({}), credentials: "include" });
  if (response.status === 401) {
    const nextToken = await singleFlightRefresh();
    if (nextToken) {
      const retry = await fetch(`${API_BASE}${path}`, { headers: authHeaders({}), credentials: "include" });
      if (!retry.ok) throw new Error(`request failed: ${retry.status}`);
      return retry.blob();
    }
  }
  if (!response.ok) throw new Error(`request failed: ${response.status}`);
  return response.blob();
}

export async function getOAuthStatus(): Promise<OAuthStatus> {
  const response = await fetch(`${API_BASE}/auth/oauth/status`, { cache: "no-store" });
  if (!response.ok) throw new Error("OAuth 状态读取失败");
  return (await response.json()) as OAuthStatus;
}

// 微信/QQ 授权不返回邮箱：用一次性 pending token + 邮箱验证码完成注册。
export async function completeOAuthRegistration(token: string, email: string, code: string) {
  const data = await apiFetch<{ user_id: string; tokens: AuthTokens }>("/auth/oauth/complete", {
    method: "POST",
    body: JSON.stringify({ token, email, code }),
  });
  applySession(data.tokens);
  return data.user_id;
}

// 刷新走 Cookie + CSRF 头；跨标签用 Web Locks 串行化，避免同一旧令牌被并发使用。
async function runRefresh(): Promise<string | null> {
  const doRefresh = async (): Promise<string | null> => {
    const response = await fetch(`${API_BASE}/auth/refresh`, {
      method: "POST",
      headers: authHeaders({}),
      credentials: "include",
    });
    if (!response.ok) return null;
    const data = (await response.json().catch(() => null)) as AuthResponse | null;
    if (!data?.tokens?.access_token) return null;
    applySession(data.tokens);
    return data.tokens.access_token;
  };
  if (typeof navigator !== "undefined" && navigator.locks) {
    return navigator.locks.request(REFRESH_LOCK, doRefresh);
  }
  return doRefresh();
}

export async function refreshAccessToken(): Promise<string | null> {
  const token = await runRefresh();
  if (!token) clearSession();
  return token;
}

function singleFlightRefresh(): Promise<string | null> {
  refreshPromise ??= refreshAccessToken().finally(() => {
    refreshPromise = null;
  });
  return refreshPromise;
}

/**
 * authorizedFetch 给需要自己处理响应体（blob / TUS / 流式）的调用方用：
 * 同样的鉴权头、Cookie 与「401 单飞刷新重放一次」语义，但不解析 JSON。
 */
export async function authorizedFetch(path: string, init: RequestInit = {}, retried = false): Promise<Response> {
  const response = await fetch(`${API_BASE}${path}`, { ...init, headers: authHeaders(init), credentials: "include" });
  // 认证入口（/auth/*）收到的 401 是「凭据不对」，不是「access token 过期」：
  // 这类请求不参与刷新重放，否则一次错误的登录会变成两次请求，且错误提示会被重放冲掉。
  const isAuthEntry = path.startsWith("/auth/");
  if (response.status === 401 && !retried && !isAuthEntry) {
    const nextToken = await singleFlightRefresh();
    if (nextToken) return authorizedFetch(path, init, true);
  }
  return response;
}

type RequestOptions = { envelope?: boolean };

export async function apiFetch<T>(path: string, init: RequestInit = {}, retried = false): Promise<T> {
  return apiRequest<T>(path, init, retried, { envelope: true });
}

/**
 * 唯一的请求实现（Spec 12 收口）：全部走这里，单飞刷新因此对整个前端生效，
 * 不再出现「两套 refreshPromise 各自为政」的并发刷新风暴。
 * envelope=false 用于返回裸 JSON 的接口（安全设置/会话管理）。
 */
export async function apiRequest<T>(
  path: string,
  init: RequestInit = {},
  retried = false,
  options: RequestOptions = { envelope: true },
): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, { ...init, headers: authHeaders(init), credentials: "include" });
  // 认证入口（/auth/*）收到的 401 是「凭据不对」，不是「access token 过期」：
  // 这类请求不参与刷新重放，否则一次错误的登录会变成两次请求，且错误提示会被重放冲掉。
  const isAuthEntry = path.startsWith("/auth/");
  if (response.status === 401 && !retried && !isAuthEntry) {
    const nextToken = await singleFlightRefresh();
    if (nextToken) return apiRequest<T>(path, init, true, options);
    // 登录 / 注册 / 验证类接口上的 401 是「凭证不对」，不是「会话过期」：必须把错误交回调用方
    // 就近显示。整页跳回 /login 会把用户刚填的内容与错误提示一起冲掉，表现为「点了没反应」。
    const onAuthEntry = typeof window !== "undefined"
      && /^\/(login|register|auth)(\/|$)/.test(window.location.pathname);
    if (path.startsWith("/auth/") || onAuthEntry) {
      // 落到下面的统一错误抛出
    } else if (typeof window !== "undefined") {
      hardNavigate(ROUTES.login);
      return undefined as never;
    }
  }
  if (response.status === 204) return undefined as T;
  const payload = await response.json().catch(() => null) as T | APIEnvelope<T> | { error?: string } | null;
  if (!response.ok) {
    const error = payload as (APIEnvelope<unknown> & { error?: string }) | null;
    const serverMessage = error?.message ?? error?.error;
    // 按 error_code 查当前语言文案（Spec 09），避免直接展示后端硬编码语言。
    const wrapped = httpError(localizeApiError(error?.error_code, serverMessage, response.status), response.status);
    // 同时留一份后端原文：统一存储模型的拒绝原因带动态细节（缺哪个权限、还剩几个文件），
    // 通用译文会把它抹平，上传与存储设置界面要按原文提示下一步。
    wrapped.serverMessage = serverMessage;
    throw wrapped;
  }
  if (options.envelope && payload && typeof payload === "object" && "code" in payload && "data" in payload) {
    return (payload as APIEnvelope<T>).data;
  }
  return payload as T;
}

/**
 * 平滑迁移（Spec 12 §7）：仍持有旧 localStorage 长期凭据的用户，
 * 上线后首次访问时把它一次性换取成 Cookie 会话，并立即清掉本地副本。
 * 只在确实存在旧凭据时发一次请求；失败也清理，避免每次启动都重试。
 */
export async function migrateLegacySession(): Promise<boolean> {
  const legacy = legacyRefreshToken();
  if (!legacy) return false;
  try {
    const response = await fetch(`${API_BASE}/auth/legacy-migrate`, {
      method: "POST",
      headers: authHeaders({}),
      credentials: "include",
      body: JSON.stringify({ refresh_token: legacy }),
    });
    if (response.ok) {
      const data = (await response.json().catch(() => null)) as { tokens: AuthTokens } | null;
      if (!data?.tokens?.access_token) return false;
      applySession(data.tokens);
      clearLegacyStorage();
      return true;
    }
  } catch {
    // 换取失败不阻塞：清掉旧副本，用户重新登录即可。
  }
  clearLegacyStorage();
  return false;
}

// 恢复登录状态：页面刷新后内存为空，靠 HttpOnly Cookie 静默换新令牌实现"重进网站不掉登录"。
export async function restoreSession(): Promise<boolean> {
  if (getAccessToken()) return true;
  if (await migrateLegacySession()) return true;
  try {
    return (await singleFlightRefresh()) !== null;
  } catch {
    clearSession();
    return false;
  }
}

// 退出登录：服务端吊销当前会话链并清除 Cookie；access 过期时也能直接登出（走 Cookie 分支）。
export async function logout(): Promise<void> {
  try {
    await fetch(`${API_BASE}/auth/logout`, { method: "POST", headers: authHeaders({}), credentials: "include" });
  } catch { /* 服务端撤销失败不阻塞本地清理 */ }
  clearSession();
  broadcast({ type: "signed-out" });
  if (typeof window !== "undefined") hardNavigate(ROUTES.login);
}

export type LoginResult =
  | { status: "ok"; user: AuthUser }
  | { status: "mfa"; challenge: string };

export async function login(email: string, password: string): Promise<LoginResult> {
  const data = await apiFetch<AuthResponse | { mfa_required: true; challenge: string }>("/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
  if ("mfa_required" in data) return { status: "mfa", challenge: data.challenge };
  applySession(data.tokens);
  return { status: "ok", user: data.user };
}

// ---- 二次验证（登录后 MFA）----
export async function verifyMFA(challenge: string, code: string) {
  const data = await apiFetch<AuthResponse>("/auth/mfa/verify", {
    method: "POST",
    body: JSON.stringify({ challenge, code }),
  });
  applySession(data.tokens);
  return data.user;
}

// OAuth 登录回调：用一次性 ticket 换取会话（后端为裸 JSON，非 Envelope）。
export async function exchangeOAuthTicket(ticket: string) {
  const response = await fetch(`${API_BASE}/auth/oauth/exchange`, {
    method: "POST",
    headers: authHeaders({}),
    credentials: "include",
    body: JSON.stringify({ ticket }),
  });
  if (!response.ok) throw new Error("登录凭据无效或已过期，请重试");
  const data = (await response.json()) as { user_id: string; tokens: AuthTokens };
  applySession(data.tokens);
  return data.user_id;
}

// 注册接口返回中性响应（无论邮箱是否已注册），不签发令牌，注册后需手动登录。
export async function register(email: string, password: string, nickname: string) {
  return apiFetch<{ status: string; message: string }>("/auth/register", {
    method: "POST",
    body: JSON.stringify({ email, password, nickname }),
  });
}

// ---- 登录方式动态渲染（FE-20.1）----
export type AuthMethods = { methods: string[] };
export async function getAuthMethods(): Promise<AuthMethods> {
  const response = await fetch(`${API_BASE}/auth/methods`, { cache: "no-store" });
  if (!response.ok) throw new Error("登录方式读取失败");
  return (await response.json()) as AuthMethods;
}

// ---- 邮箱验证码（FE-20.2 / BE-20.3 / BE-20.4）----
// purpose: "login" 用于登录/注册，"password" 用于找回密码
export async function sendEmailCode(email: string, purpose: "login" | "password") {
  return apiFetch<{ status: string }>("/auth/email-code/send" + (purpose === "password" ? "-password" : ""), {
    method: "POST",
    body: JSON.stringify({ email }),
  });
}
export async function verifyEmailCode(email: string, code: string) {
  return apiFetch<{ status: string }>("/auth/email-code/verify", { method: "POST", body: JSON.stringify({ email, code }) });
}
export async function sendPhoneCode(phone: string) {
  return apiFetch<{ status: string }>("/auth/phone-code/send", { method: "POST", body: JSON.stringify({ phone }) });
}
export async function loginWithPhoneCode(phone: string, code: string, details: { email?: string; email_code?: string; password?: string; nickname?: string } = {}): Promise<LoginResult | { status: "bind_required" | "registration_required" }> {
  const data = await apiFetch<AuthResponse | { mfa_required: true; challenge: string } | { status: "bind_required" | "registration_required" }>("/auth/login/phone-code", {
    method: "POST",
    body: JSON.stringify({ phone, code, ...details }),
  });
  if ("mfa_required" in data) return { status: "mfa", challenge: data.challenge };
  if ("status" in data) return data;
  applySession(data.tokens);
  return { status: "ok", user: data.user };
}
export async function sendPhoneBindEmailCode(email: string) {
  return apiFetch<{ status: string }>("/auth/phone-bind/email-code/send", { method: "POST", body: JSON.stringify({ email }) });
}

export async function loginWithEmailCode(email: string, code: string): Promise<LoginResult> {
  const data = await apiFetch<AuthResponse | { mfa_required: true; challenge: string }>("/auth/login/email-code", {
    method: "POST",
    body: JSON.stringify({ email, code }),
  });
  if ("mfa_required" in data) return { status: "mfa", challenge: data.challenge };
  applySession(data.tokens);
  return { status: "ok", user: data.user };
}

// ---- 找回密码（FE-20.5 / BE-20.5）----
// 一次性验证码不放进 URL（历史记录/访问日志泄漏面）：改用 sessionStorage 在
// forgot → reset 两个页面之间传递，读取后立即清除（前端审查 L3）。
export const RESET_CODE_STORAGE_KEY = "rpicx-reset-code";
export async function forgotPassword(email: string) {
  return apiFetch<{ status: string }>("/auth/password/forgot", { method: "POST", body: JSON.stringify({ email }) });
}
export async function resetPassword(email: string, code: string, newPassword: string) {
  return apiFetch<{ status: string }>("/auth/password/reset", { method: "POST", body: JSON.stringify({ email, code, new_password: newPassword }) });
}
