// 统一日志（Spec 07）里各类动作的中文标签，四类日志页共用。
export const ACTION_LABELS: Record<string, string> = {
  "auth.register": "注册",
  "auth.login": "登录",
  "auth.login.code": "验证码登录",
  "auth.login.legacy_migrate": "旧会话迁移",
  "auth.logout": "登出",
  "auth.mfa.verify": "两步验证",
  "auth.refresh_reuse": "Token 复用",
  "auth.password.change": "修改密码",
  "auth.password.reset": "重置密码",
  "auth.phone.bind": "绑定手机号",
  "account.locked": "账号锁定",
  "account.unlocked": "账号解锁",
  "session.revoke": "撤销会话",
  "api_token.create": "创建 API Token",
  "api_token.revoke": "撤销 API Token",
  "moderation.transition": "内容审核",
  "asset.upload": "上传文件",
  "asset.delete": "删除文件",
  "asset.restore": "恢复文件",
  "asset.share.create": "创建分享",
  "asset.share.revoke": "撤销分享",
  "album.share.create": "共享相册",
  "admin.user.list": "查看用户列表",
  "admin.user.ban": "封禁用户",
  "admin.user.unban": "解封用户",
  "admin.user.role": "修改角色",
  "admin.user.logout": "强制登出",
  "admin.user.email": "修改邮箱",
  "admin.user.password_reset": "密码重置",
  "admin.user.storage_quota": "设置配额",
  "admin.user.capacity_grant": "授予容量",
  "admin.user.deactivate": "注销审批",
  "admin.impersonate.start": "开始模拟",
  "admin.impersonate.end": "结束模拟",
  "admin.storage.default_quota": "默认配额",
  "admin.log.retention.update": "调整日志保留策略",
  "admin.log.shipment.update": "调整日志投递",
};

export const VIOLATION_TYPE_LABELS: Record<string, string> = {
  audit_rejected: "审核驳回",
  url_banned: "URL 封禁",
  reported: "举报成立",
  takedown: "下架",
};

export const TARGET_TYPE_LABELS: Record<string, string> = {
  user: "用户",
  asset: "文件",
  storage: "存储",
  storage_config: "存储配置",
  node: "节点",
  project: "项目",
  log_retention: "日志策略",
};

export function actionLabel(action: string) {
  return ACTION_LABELS[action] ?? action;
}
