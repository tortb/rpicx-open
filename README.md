# rpicx-open

开源的图片 / 视频 / 实况照片管理平台，可自托管。支持时间线浏览、相册、分享外链、图片编辑、实况照片配对、项目级 API Key、内容审核与完整的用户 / 管理员体系。

## 功能

- 上传与存储：默认使用本地磁盘，开箱即用；管理员可添加 S3 兼容对象存储（阿里云 OSS / AWS S3 / MinIO）并设为默认。媒体默认由 API 代理访问，不直接暴露桶地址。
- 浏览与整理：时间线、相册、搜索、回收站、分享外链（可设密码与有效期）
- 实况照片：Apple Live Photo（JPEG + MOV）配对与安卓 Motion Photo 拆分
- 用户体系：邮箱注册，密码 / 邮箱验证码 / 手机号验证码登录（邮件与短信服务在管理后台配置），GitHub / Google / 微信 / QQ OAuth，2FA，HttpOnly Cookie 会话与刷新令牌轮换
- API：个人 API Token（上传 / 读取 / 删除 scope），项目 API Key（仅限项目上传与文件接口），请求日志
- 内容安全：可插拔审核框架，可选阿里云内容安全适配器；违规内容封禁
- 管理后台：用户、内容审核、封禁、日志、存储、邮件、OAuth、RBAC、WAF、站点信息；管理员必须启用 TOTP 2FA 才能访问管理接口
- 配额：默认赠送容量 + 管理员按用户调整
- 国际化：简体中文 / 繁體中文 / English / Français

## 快速开始

需要 Docker 与 Docker Compose。

```bash
cp .env.example .env
# 至少设置 POSTGRES_PASSWORD（必填，且需 URL 安全：不能含 @ : / ? #）
docker compose up -d --build
```

打开 `http://localhost:3000`。

- `migrate` 服务会在启动时自动执行 `migrations/0001_init.sql`；`api` / `worker` 依赖它成功完成。
- 后端容器首次启动会在 `rpicxkeys` 卷中生成 JWT RSA 密钥对，并生成 `CONFIG_ENCRYPTION_KEY`、`MFA_ENCRYPTION_KEY`、`AUTH_CSRF_SECRET`、`SHARE_SIGNING_SECRET`（未在 `.env` 显式提供时）。该卷必须与数据库一起备份，丢失会导致会话、已加密的存储 / OAuth / 邮件配置与 2FA 密钥不可用。
- 用 HTTP 本地试用时，请把 `.env` 中的 `ENVIRONMENT` 设为 `development`（或设置 `AUTH_COOKIE_ALLOW_INSECURE=true`）；生产模式会拒绝在非 HTTPS 请求上下发登录 Cookie。
- 如需自动创建首个管理员：设置 `ADMIN_SEED=true` 并填写 `ADMIN_SEED_EMAIL` / `ADMIN_SEED_PASSWORD`。生产环境只有显式设置 `ADMIN_SEED=true` 才会创建；密码为空则跳过。管理员首次进入后台需要绑定 TOTP 2FA。
- 从旧镜像 / 旧版本升级时，若容器报密钥目录权限错误，先执行 `chown -R 10001:10001 <rpicxkeys 卷挂载点>`。

零云账号体验（内置 MinIO）：

```bash
# 先在 .env 中设置强口令 MINIO_ROOT_USER / MINIO_ROOT_PASSWORD
docker compose --profile minio up -d --build
```

在 MinIO 控制台（`http://127.0.0.1:9001`）创建 Bucket，然后在「管理后台 → 存储配置」新增：

- Endpoint: `http://minio:9000`
- Bucket: 你在 MinIO 中创建的桶名
- Access Key / Secret Key: 即 `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD`

测试连接通过后设为默认存储。程序不会自动创建 bucket；MinIO 端口默认只绑定 `127.0.0.1`，浏览器访问媒体走 API 代理，无需直连 9000。若通过项目 API 获取预签名直链，客户端需要能访问你对外暴露的 Endpoint，并保持管理凭据为强口令。

更完整的反向代理、备份与运维说明见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)。

## 配置

全部配置项见 [`.env.example`](.env.example)。生产环境请务必：

- 使用随机、独立的 `JWT`、`CONFIG_ENCRYPTION_KEY`、`MFA_ENCRYPTION_KEY`、`AUTH_CSRF_SECRET`、`SHARE_SIGNING_SECRET`（不设置时容器会自动生成并持久化到 `rpicxkeys` 卷）
- 通过反向代理提供 HTTPS，设置 `AUTH_COOKIE_FORCE_SECURE=true`，并正确配置 `TRUSTED_PROXY_CIDRS`
- 将 `CORS_ALLOWED_ORIGINS`、`CSRF_ALLOWED_ORIGINS`、`FRONTEND_BASE_URL` 限制为实际站点域名
- 不要提交真实 `.env` 或密钥文件

`NEXT_PUBLIC_*` 是前端构建期常量，更换域名或 API 地址后必须重新构建 `web` 镜像。

数据库只有一份初始迁移 `migrations/0001_init.sql`，面向全新安装，不支持从其他版本或商业版就地升级。

## 架构

```
apps/web        Next.js 16 前端（App Router，Node 20）
backend         Go API / worker / migrate（PostgreSQL + Redis + asynq）
migrations      初始 schema
docs/openapi.yaml  OpenAPI 3 描述
```

- 上传：multipart / TUS 分片；浏览器上传需来自允许的前端 Origin，直接调用 API 上传需个人 API Token；缩略图与视频派生由 worker 生成（镜像内置 vips / ffmpeg / ffprobe）
- 存储：`internal/storage` 提供本地与 S3 兼容引擎，业务写入管理员配置的存储；默认使用本地存储
- 审核：上传后按配置入队机器审核；未配置适配器时进入人工审核队列
- 会话：RS256 JWT + HttpOnly Cookie，刷新令牌轮换与重放检测；`/auth/refresh`、`/auth/logout` 强制 Origin + CSRF 双重提交校验
- 管理接口：`/api/v1/admin/*` 需要管理员角色且已启用 TOTP 2FA，逐操作 RBAC 授权并记录审计日志；覆盖矩阵见 [docs/admin-audit-coverage.md](docs/admin-audit-coverage.md)
- 健康检查：`GET /healthz`

## 开发

- 后端：Go 1.26（见 `backend/go.mod`）。`cd backend && go build ./... && go vet ./... && go test ./...`。依赖 PostgreSQL / Redis 的集成测试通过 `TEST_DATABASE_URL`、`TEST_REDIS_ADDR`（及 `TEST_REDIS_PASSWORD`）启用，未设置时自动跳过。
- 前端：Node 20（Docker / CI；`.nvmrc` 指向 24）。`cd apps/web && npm ci && npm run typecheck && npm run lint && npm run build`。
- 修改管理端路由或权限后，重新生成审计覆盖矩阵：

  ```bash
  cd backend && go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix
  ```

更多约定见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 贡献

见 [CONTRIBUTING.md](CONTRIBUTING.md)。安全问题请按 [SECURITY.md](SECURITY.md) 私下报告，不要公开 issue。

## 许可证

AGPL-3.0，见 [LICENSE](LICENSE)。
