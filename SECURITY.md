# Security Policy

## 报告漏洞

请勿在公开 issue 中披露漏洞。优先使用代码托管平台的私密安全报告渠道（例如 GitHub Security Advisories 的 “Report a vulnerability”）；若所在平台不提供该功能，请私下联系仓库维护者，不要公开复现步骤、受影响版本或利用细节。

报告中请尽量包含：

- 受影响的提交 / 版本与部署方式
- 复现步骤与前置条件
- 影响范围（机密性 / 完整性 / 可用性）
- 可选修复建议

## 处理流程

- 确认收到后会评估影响并尽快修复；修复发布后再公开细节
- 如需协调披露时间，请在报告中说明
- 若漏洞已被在野利用，请明确标注，便于优先处理

## 支持范围

- 仅支持默认分支与最新发布版本
- 开源版只提供一份初始数据库 schema，不支持从商业版或其他版本就地升级；由此产生的迁移问题不属于安全支持范围
- 第三方依赖的上游漏洞请同时反馈给上游维护者

## 自托管安全基线

部署与运维要求见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)，至少应做到：

- 全站 HTTPS，设置 `AUTH_COOKIE_FORCE_SECURE=true`，不要把 `api:8080` 直接暴露到公网
- 使用独立、强随机的 JWT 与对称密钥；备份 `rpicxkeys` 卷且不将其提交到版本库
- `CORS_ALLOWED_ORIGINS` / `CSRF_ALLOWED_ORIGINS` 只包含实际站点域名
- 管理员启用 TOTP 2FA；`NODE_AGENT_SECRET` 使用强随机值，不启用内部接口时保持为空
- 定期备份数据库、`rpicxkeys`、`rpicxdata` 与对象存储桶
