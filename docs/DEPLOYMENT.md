# 自托管部署与运维

面向 Docker Compose 生产部署。快速体验步骤见根目录 [README](../README.md)。

## 组件与要求

- Docker 24+ 与 Docker Compose v2
- PostgreSQL 14+（compose 内置 16）；Redis 6.2+（compose 内置 7，用于队列、限流、会话缓存）
- 可选对象存储：本地磁盘默认可用；生产建议 S3 兼容存储（阿里云 OSS / AWS S3 / MinIO）
- `api` / `worker` / `migrate` 镜像内置 `vips`、`ffmpeg`、`ffprobe`，缩略图与视频派生开箱可用

## 首次部署

1. 准备配置：

   ```bash
   cp .env.example .env
   ```

   至少设置 `POSTGRES_PASSWORD`，且必须 URL 安全（不能含 `@ : / ? #`）。compose 会用它在容器内拼出 `DATABASE_URL`。

2. 配置域名与反向代理：

   - `CORS_ALLOWED_ORIGINS`、`CSRF_ALLOWED_ORIGINS`：前端 Origin 白名单，**空格分隔**的精确 `scheme://host[:port]`；`CSRF_ALLOWED_ORIGINS` 为空时回退使用 `CORS_ALLOWED_ORIGINS`
   - `FRONTEND_BASE_URL`：站点对外地址，用于分享链接与 OAuth 回跳
   - `TRUSTED_PROXY_CIDRS`：可信反向代理来源网段（逗号分隔 CIDR 或裸 IP）。未配置时默认信任回环与 RFC1918 / ULA 内网段；前置 CDN 时必须追加 CDN 网段，否则审计、限流和登录锁定记录到的是 CDN 节点 IP
   - `PUBLIC_ASSET_BASE_URL`：本地存储生成对象公开 URL 的前缀，默认 `http://localhost:8080/media`；生产应改为 `https://<站点域名>/media`
   - `NEXT_PUBLIC_API_BASE_URL`、`NEXT_PUBLIC_ASSET_EVENTS_URL`、`NEXT_PUBLIC_SITE_URL`：前端**构建期**常量。换域名或改 API 地址后必须 `docker compose build web` 再重启，不能只改运行时环境变量

3. 启用 HTTPS：

   - 反向代理终止 TLS，并向 `api` 传递 `X-Forwarded-Proto: https`
   - 设置 `AUTH_COOKIE_FORCE_SECURE=true`
   - 首装不要设置 `AUTH_COOKIE_ALLOW_INSECURE`：`ENVIRONMENT=production` 且未显式放行时，API 会拒绝在非 HTTPS 请求上下发登录 Cookie（fail-closed）
   - compose 默认把 `api:8080` 与 `web:3000` 映射到所有网卡，生产环境请只在反向代理后面暴露，或自行改为绑定 `127.0.0.1`

4. 启动：

   ```bash
   docker compose up -d --build
   ```

   - `migrate` 是一次性服务，执行 `migrations/0001_init.sql`；失败会阻止 `api` / `worker` 启动
   - 后端容器首次启动在 `rpicxkeys` 卷中生成 JWT RSA 密钥对，并在未显式提供时生成 `CONFIG_ENCRYPTION_KEY`、`MFA_ENCRYPTION_KEY`、`AUTH_CSRF_SECRET`、`SHARE_SIGNING_SECRET`
   - `rpicxkeys` 卷必须与数据库一起备份。丢失后所有会话失效，已加密的存储 / OAuth / 邮件配置与 2FA 密钥不可恢复

5. 创建管理员：

   在 `.env` 设置：

   ```dotenv
   ADMIN_SEED=true
   ADMIN_SEED_EMAIL=admin@example.com
   ADMIN_SEED_PASSWORD=<强密码>
   ```

   生产环境只有 `ADMIN_SEED=true` 才会创建；`ADMIN_SEED_PASSWORD` 为空时跳过。非生产环境（`ENVIRONMENT` 非 `production`）即使不设 `ADMIN_SEED` 也会尝试创建，但同样要求密码非空。

   管理员登录后必须先在个人安全设置中绑定 TOTP 2FA，否则 `/api/v1/admin/*` 一律拒绝。

6. 配置存储：

   - 默认使用本地存储：`LOCAL_STORAGE_ROOT=/data/objects`（`rpicxdata` 卷），首次启动自动创建默认存储配置，无需额外操作
   - 管理后台 → 存储配置 → 新增 S3 兼容存储（Endpoint / Bucket / Region / BasePath / 访问域名），测试连接通过后设为默认
   - 程序不会自动创建 bucket，请先在 OSS / S3 / MinIO 中创建
   - 媒体默认经 API 代理访问（登录态 `/api/v1/media/...`，公开 `/media/...`），浏览器无需直连对象存储；若存储配置填写了访问域名（CDN），媒体请求会 302 到该域名，请只使用可信 HTTPS 域名

7. 配置默认配额（可选）：

   管理后台 → 系统配置 → `storage.default_quota_bytes`。已有用户可在用户管理中单独调整。

## 内置 MinIO（可选）

```bash
# 必须先在 .env 设置强随机 MINIO_ROOT_USER / MINIO_ROOT_PASSWORD
docker compose --profile minio up -d --build
```

- MinIO 端口仅绑定 `127.0.0.1:9000`（S3 API）与 `127.0.0.1:9001`（控制台）；空凭据时 MinIO 拒绝启动，不会回落到默认口令
- 在控制台创建 bucket 后，管理后台存储配置填 Endpoint `http://minio:9000` 及同一组 root 凭据
- 浏览器媒体走 API 代理，无需暴露 9000；若通过项目 API 下发预签名直链，客户端需要能访问你对外暴露的 Endpoint

## 端口与上传上限

- Web `3000`，API `8080`，健康检查 `GET /healthz`
- `MAX_FILE_SIZE`：multipart 单文件上限，默认 100 MiB
- `TUS_MAX_FILE_SIZE` / `PROJECT_MAX_UPLOAD_SIZE`：分片上传与项目 API 单文件上限，默认 5 GiB
- `UPLOAD_RATE_LIMIT` / `PROJECT_UPLOAD_RATE_LIMIT`：每分钟上传次数，默认 30
- 分片临时目录 `TUS_CHUNK_ROOT=/data/tus`、导出目录 `EXPORT_DIR=/data/exports` 均位于 `rpicxdata` 卷

## 升级

本项目只带一份初始迁移，**不支持**从商业版或其他版本就地升级；需要迁移时请导出数据后在全新安装中导入。

同仓库内更新版本时：

1. 备份数据库、`rpicxkeys` 与 `rpicxdata`（见下节）
2. 检查 `.env.example` 是否有新增配置项并补入 `.env`
3. `docker compose up -d --build`，`migrate` 会补齐尚未应用的迁移
4. 若 `rpicxkeys` 卷由旧 root 镜像创建，容器会因无法收紧权限而拒绝启动，先执行：

   ```bash
   chown -R 10001:10001 <rpicxkeys 卷挂载点>
   ```

   容器以 uid/gid `10001` 非 root 运行。

修改 `NEXT_PUBLIC_*`、CORS / CSRF 白名单或前端代码后，需要重建 `web` 并重启 `api`。

## 备份与恢复

必须同时备份以下内容，缺少任何一项都无法完整恢复：

- PostgreSQL：`pg_dump`（用户、资产元数据、分享、审计、配置等）
- `rpicxkeys` 卷：JWT 私钥与四个对称密钥。丢失后已加密的配置与 2FA 无法解密
- `rpicxdata` 卷：本地存储对象、`/data/tus` 分片、`/data/exports` 导出文件
- 使用 S3 / MinIO 时：对象桶本身

`redisdata` 仅承载队列、限流与会话缓存，可按需备份；丢失会清空未处理任务与登录会话。

## 运维要点

- 日志：容器 stdout；可选 `LOG_FORWARD_URL` + `LOG_FORWARD_TOKEN` 转发到外部日志服务。转发地址必须是 HTTPS（回环地址除外），且不跟随重定向
- 安全告警邮件：`SECURITY_ALERT_EMAILS`（空格分隔的收件人）配合管理后台启用邮件配置，用于刷新令牌重放等告警
- 登录限流：`LOGIN_THROTTLE_MAX_FAILURES`（默认 5）与 `LOGIN_THROTTLE_LOCKOUT`（默认 15m）
- 封禁申诉联系方式：`BLOCKED_APPEAL_CONTACT`，显示在被封禁用户页面
- 邮件与 OAuth：均在管理后台配置，凭据使用 `CONFIG_ENCRYPTION_KEY` 加密存储；OAuth 支持 GitHub、Google、微信、QQ
- 内容审核：未配置适配器时上传进入人工审核队列；可选阿里云内容安全（`MODERATION_*`）或本地 ONNX / OCR（`ONNX_*`、`OCR_*`）
- 内部节点接口 `/api/v1/internal/*`：默认关闭（503）。启用必须设置强随机 `NODE_AGENT_SECRET`，占位或模板值会被 fail-closed 拒绝
- 旧版 localStorage 刷新令牌迁移端点 `/api/v1/auth/legacy-migrate`：默认启用且无截止时间。全新安装或迁移完成后建议设置 `AUTH_LEGACY_MIGRATION_ENABLED=false`，或至少设置 `AUTH_LEGACY_MIGRATION_UNTIL`（RFC3339）

## 反向代理示例（Nginx）

```nginx
server {
    listen 443 ssl;
    server_name photos.example.com;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        client_max_body_size 110m;   # 至少覆盖 MAX_FILE_SIZE（100 MiB）；直传更大文件时按需调大
    }

    location /api/v1/events/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_buffering off;          # SSE：关闭缓冲，避免事件被攒批
        proxy_read_timeout 3600s;
    }

    location /media/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }
}
```

同时把 `CORS_ALLOWED_ORIGINS`、`CSRF_ALLOWED_ORIGINS`、`FRONTEND_BASE_URL`、`NEXT_PUBLIC_API_BASE_URL`（应指向 `https://photos.example.com/api/v1`）、`NEXT_PUBLIC_ASSET_EVENTS_URL`、`NEXT_PUBLIC_SITE_URL` 调整为对外域名后重建 `web`。
