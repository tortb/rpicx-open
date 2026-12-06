/**
 * 整份文档跳转：登录/注册/会话失效这类状态翻转后，需要丢弃内存态令牌与 react-query
 * 缓存、重新挂载应用，客户端路由做不到，所以这里显式发起 document 导航。
 * 目标补成绝对 URL，同时避免被当成遗漏的 SPA 内跳转（Next 会告警整页重载）。
 */
export function hardNavigate(path: string): void {
  if (typeof window === "undefined") return;
  window.location.assign(new URL(path, window.location.origin).href);
}
