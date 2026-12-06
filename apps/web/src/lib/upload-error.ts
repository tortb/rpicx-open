/** 带 HTTP 状态码的错误：上传重试策略据此区分「网络抖动/服务端故障」与「文件本身被拒」。 */
export type HttpError = Error & {
  status?: number;
  /**
   * 后端原文（Spec 09 本地化之前的 message/error 字段）。统一存储模型的拒绝原因带动态细节
   * （缺哪个权限、还剩几个文件），通用译文会把它抹成「操作冲突」，所以留着给存储相关界面用。
   */
  serverMessage?: string;
};

export function httpError(message: string, status?: number): HttpError {
  const error = new Error(message) as HttpError;
  if (status !== undefined) error.status = status;
  return error;
}

/** 无状态码表示 fetch 网络层异常；超时/限流/5xx 属于临时故障，其余 4xx 重试无意义。 */
export function isRetryable(error: unknown): boolean {
  const status = (error as HttpError | null)?.status;
  if (status === undefined) return true;
  // 502 不重试：统一存储模型用它回传「目标存储写入探测失败」，重试只会再撞一次坏桶，
  // 还会让用户以为文件最终传上去了。
  return status === 408 || status === 429 || (status >= 500 && status !== 502);
}

/**
 * 存储类界面（上传队列 / 默认上传存储 / 存储解绑）的错误文案：以服务端原文为准，
 * 再补一句「下一步做什么」。402 必须给出明确处置，否则用户会当成网络错误反复重试。
 */
export function describeStorageError(error: unknown, fallback = "操作失败"): string {
  const e = error as HttpError | null;
  const message = e?.serverMessage || (e instanceof Error && e.message ? e.message : "") || fallback;
  if (e?.status === 402) return `${message}（请联系管理员处理）`;
  if (e?.status === 502) return `${message}（在存储设置里重新测试通过后才能上传）`;
  return message;
}
