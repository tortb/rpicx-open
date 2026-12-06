# Changelog

## Unreleased

### Security

- 认证与会话：CSRF 校验绑定刷新会话链；TOTP 同一时间步防重放；OAuth state 与浏览器绑定、登录票据改用 HttpOnly Cookie；管理端 2FA 覆盖 WAF / URL 封禁等全部管理端点；补齐会话撤销路由。
- 上传与存储：失败路径保护共享对象；物理删除前引用计数；TUS 按会话加锁并补 PHash 检查；项目直传配额原子更新、孤儿会话清理与频控。
- 安全基线：SSRF 默认拒绝回环地址；日志转发仅允许 HTTPS 且禁止跳转、出口脱敏；API 访问日志 query 脱敏；multipart 内存阈值下调。
- 前端：外链 / mailto / OAuth 跳转白名单；重置验证码移出 URL；管理端路径参数编码；TUS Location 强制同源。
- 部署：compose 移除默认口令；MinIO 端口仅绑定回环；容器非 root 运行；入口脚本收紧密钥权限，无法收紧时拒绝启动。

### Changed

- 文档与实现对齐：README、部署文档、OpenAPI 与安全 / 贡献指南按实际路由、鉴权、环境变量和默认行为重写。
- 前端移除不存在的 `/storage-sources` 接口调用；compose 支持 `NEXT_PUBLIC_SITE_URL` 构建期配置。
- 删除孤立的 `cmd/probe-agent`：其上报的 `/api/v1/internal/health-reports` 已随节点/状态页移除。

## 1.0.0

首个开源版本。

- 图片 / 视频 / 实况照片上传、浏览、编辑、相册与分享
- 默认本地存储，可选管理员配置的 S3 兼容存储与默认用户配额
- 邮箱 / 手机号 / OAuth 登录、2FA、个人 API Token、项目 API Key
- 内容审核框架（可选阿里云适配器）与封禁处理
- 管理后台：用户、审核、日志、存储、邮件、OAuth、RBAC、WAF、站点信息
- Docker Compose 自托管（PostgreSQL + Redis + Web + Worker，可选 MinIO）
