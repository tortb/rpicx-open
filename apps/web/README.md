# apps/web

rpicx-open 的 Next.js 前端（App Router）。与同仓库的 Go API（默认 `http://localhost:8080`）配合使用。

## 环境要求

- Node 20（Docker 与 CI 使用该版本；`.nvmrc` 指向 24）
- 后端 API 已启动；浏览器直连 API，需要后端配置对应的 CORS / CSRF Origin

## 环境变量

均为构建期常量（`NEXT_PUBLIC_*`），修改后需重新构建：

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080/api/v1` | API 基础地址 |
| `NEXT_PUBLIC_ASSET_EVENTS_URL` | `http://localhost:8080/api/v1/events/assets` | 资产事件 SSE 地址 |
| `NEXT_PUBLIC_SITE_URL` | `http://localhost:3000` | `sitemap.xml` / `robots.txt` 使用的站点地址 |

Docker 构建通过 `--build-arg` 传入这三个变量，见仓库根目录 `docker-compose.yml`。

## 本地开发

```bash
npm ci
npm run dev
```

打开 `http://localhost:3000`。后端需允许该 Origin：

```dotenv
CORS_ALLOWED_ORIGINS=http://localhost:3000
CSRF_ALLOWED_ORIGINS=http://localhost:3000
FRONTEND_BASE_URL=http://localhost:3000
```

用 HTTP 本地调试时，后端需设置 `ENVIRONMENT=development`（或 `AUTH_COOKIE_ALLOW_INSECURE=true`），否则生产模式会拒绝下发登录 Cookie。

## 常用脚本

| 命令 | 说明 |
| --- | --- |
| `npm run dev` | 开发服务器（端口 3000） |
| `npm run build` | 生产构建；自动先执行 `prebuild` 门禁 |
| `npm start` | 启动生产构建 |
| `npm run lint` | ESLint |
| `npm run lint:i18n` | 对核心页面 / 组件执行零警告 i18n 检查 |
| `npm run typecheck` | `tsc --noEmit` |
| `npm test` | `node --test` |

`prebuild` 包含四类检查：

- 路由注册表与 `src/app` 页面一致，导航无死链
- 四种语言的 i18n key / 占位符一致
- 浏览器存储中不得出现长期凭据
- 核心页面 i18n 规则零警告

## 目录结构

```
src/app          路由与页面（(app) 为用户区，admin 为管理后台）
src/components   共享组件（时间线、上传队列、查看器、导航等）
src/lib          API 客户端、鉴权与刷新、TUS 上传、路由注册表、i18n
src/middleware.ts  CSP（生产含 per-request nonce）、登录态粗校验、语言 Cookie
public/locales   zh-CN / zh-TW / en / fr 文案
scripts          prebuild 校验脚本
```

## 鉴权模型

- Access Token 只保存在内存中，经 `Authorization: Bearer` 发送
- Refresh Token 由后端写入 HttpOnly Cookie，前端 JS 不可读
- 刷新为单飞（同一时刻仅一个刷新请求），跨标签页通过 `BroadcastChannel` 同步
- 历史版本遗留的 localStorage 凭据仅在受控迁移代码中出现，由 `prebuild` 门禁限制数量

## 国际化

语言通过 Cookie + `Accept-Language` 判定，不使用 URL 前缀；切换语言只写 Cookie。新增文案需同步更新 `public/locales` 下四种语言文件。
