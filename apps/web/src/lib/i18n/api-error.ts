import { getActiveI18n } from "./config";

// HTTP 状态 → 通用错误码兜底（后端未给 error_code 时）。
// 只在缺码时用：同一个状态可能对应多种原因（403 可能是没权限、账号受限等，
// 413 可能是单个文件超限也可能是空间已满），后端给了 error_code 就绝不能再用这里。
const STATUS_FALLBACK: Record<number, string> = {
  400: "invalid_request",
  401: "unauthorized",
  402: "storage_plan_required",
  403: "forbidden",
  404: "not_found",
  405: "invalid_request",
  409: "conflict",
  413: "file_too_large",
  415: "file_type_forbidden",
  429: "rate_limited",
  500: "internal",
  502: "internal",
  503: "service_unavailable",
};

/**
 * 把后端错误本地化：优先用稳定错误码 error_code 查当前语言文案（Spec 09），
 * 缺码时按 HTTP 状态兜底，仍无翻译才回落后端 message。
 */
export function localizeApiError(
  errorCode: string | undefined,
  serverMessage: string | undefined,
  status: number
): string {
  const i18n = getActiveI18n();
  const key = errorCode || STATUS_FALLBACK[status];
  if (key && i18n.exists(`errors:${key}`)) return i18n.t(`errors:${key}`);
  return serverMessage || i18n.t("errors:unknown");
}
