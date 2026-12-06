/**
 * 路由注册表 —— 项目中所有导航的唯一真源。
 *
 * 铁律：
 * 1. 所有 <Link href>、router.push、router.replace 的参数必须来自本文件。
 * 2. 新增页面前，先在这里注册，再创建 page.tsx。
 * 3. 修改路由后运行 `npx tsx scripts/check-routes.ts` 校验完整性。
 */

// ---- 用户端（沉浸型相册体验）----
export const ROUTES = {
  // 认证
  login: "/login",
  login2fa: "/login/2fa",
  register: "/register",
  forgotPassword: "/forgot-password",
  resetPassword: "/reset-password",
  authCallback: "/auth/callback",
  authComplete: "/auth/complete",

  // 首页（站点根路径）
  home: "/",

  // 时间线（全部照片）
  library: "/library",

  // 相册
  albums: "/albums",
  albumDetail: (id: string) => `/albums/${id}` as const,

  // 资产详情
  assetDetail: (id: string) => `/asset/${id}` as const,

  // 分享页（公开访客）
  share: (token: string) => `/s/${token}` as const,

  // 共享
  shared: "/shared",

  // 回收站
  trash: "/trash",

  // 外链管理
  links: "/links",

  // 项目（组织文件 + 项目 API Key）
  projects: {
    list: "/projects",
    detail: (id: string) => `/projects/${id}` as const,
    files: (id: string) => `/projects/${id}/files` as const,
    apiKeys: (id: string) => `/projects/${id}/api-keys` as const,
    logs: (id: string) => `/projects/${id}/logs` as const,
    settings: (id: string) => `/projects/${id}/settings` as const,
  },

  // 联系我们（多渠道联系方式，公开可配置）
  contact: "/contact",

  // 设计系统组件展示页（仅内部开发夹具，生产构建 404）
  designSystem: "/dev/design-system",

  // 设置
  settings: "/settings",
  settingsSecurity: "/settings/security",
  settingsSecurityLogs: "/settings/security-logs",
  settingsAPIKeys: "/settings/api-keys",

  // 管理后台
  admin: {
    dashboard: "/admin/dashboard",
    users: "/admin/users",
    moderation: "/admin/moderation",
    moderationConfigs: "/admin/moderation-configs",
    storageConfigs: "/admin/storage-configs",
    oauthConfigs: "/admin/oauth-configs",
    rbac: "/admin/rbac",
    systemConfigs: "/admin/system-configs",
    webhooks: "/admin/webhooks",
    auditLogs: "/admin/audit-logs",
    logs: {
      violations: "/admin/logs/violations",
      userActions: "/admin/logs/user-actions",
      apiAccess: "/admin/logs/api-access",
      adminAccess: "/admin/logs/admin-access",
      retention: "/admin/logs/retention",
    },
    loginConfig: "/admin/login-config",
    mfa: "/admin/mfa",
    waf: "/admin/waf",
    urlBans: "/admin/url-bans",
    siteInfo: "/admin/site-info",
  },
} as const;

/**
 * 动态路由登记表：key 为规范的动态路径（含 [segment]），value 为对应的 page.tsx 相对路径。
 */
export const DYNAMIC_ROUTE_PAGES: Record<string, string> = {
  "/albums/[id]": "albums/[id]/page.tsx",
  "/asset/[id]": "asset/[id]/page.tsx",
  "/s/[token]": "s/[token]/page.tsx",
  "/projects/[id]": "projects/[id]/page.tsx",
  "/projects/[id]/files": "projects/[id]/files/page.tsx",
  "/projects/[id]/api-keys": "projects/[id]/api-keys/page.tsx",
  "/projects/[id]/logs": "projects/[id]/logs/page.tsx",
  "/projects/[id]/settings": "projects/[id]/settings/page.tsx",
};

/**
 * 所有静态路由路径（不含动态段），供 scripts/check-routes.ts 校验完整性。
 */
export const ALL_STATIC_ROUTES: string[] = [
  "/",
  ROUTES.login,
  ROUTES.login2fa,
  ROUTES.register,
  ROUTES.forgotPassword,
  ROUTES.resetPassword,
  ROUTES.authCallback,
  ROUTES.authComplete,
  ROUTES.library,
  ROUTES.albums,
  ROUTES.shared,
  ROUTES.trash,
  ROUTES.links,
  ROUTES.projects.list,
  ROUTES.contact,
  ROUTES.designSystem,
  ROUTES.settings,
  ROUTES.settingsSecurity,
  ROUTES.settingsSecurityLogs,
  ROUTES.settingsAPIKeys,
  ROUTES.admin.dashboard,
  ROUTES.admin.users,
  ROUTES.admin.moderation,
  ROUTES.admin.moderationConfigs,
  ROUTES.admin.rbac,
  ROUTES.admin.storageConfigs,
  ROUTES.admin.oauthConfigs,
  ROUTES.admin.systemConfigs,
  ROUTES.admin.webhooks,
  ROUTES.admin.auditLogs,
  ROUTES.admin.logs.violations,
  ROUTES.admin.logs.userActions,
  ROUTES.admin.logs.apiAccess,
  ROUTES.admin.logs.adminAccess,
  ROUTES.admin.logs.retention,
  ROUTES.admin.loginConfig,
  ROUTES.admin.mfa,
  ROUTES.admin.waf,
  ROUTES.admin.urlBans,
  ROUTES.admin.siteInfo,
];