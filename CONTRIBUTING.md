# Contributing

## 工作流

1. Fork 并创建分支，保持改动聚焦。
2. 提交信息说明“为什么”；PR 描述写清改动范围、行为变化与验证方式。
3. 不要提交真实密钥、令牌、域名、邮箱或个人信息；测试夹具使用同形状的合成值。

## 后端（Go 1.26）

```bash
cd backend
gofmt -l .        # 应无输出
go build ./...
go vet ./...
go test ./...
```

- 依赖 PostgreSQL / Redis 的集成测试在未设置 `TEST_DATABASE_URL`、`TEST_REDIS_ADDR`（可选 `TEST_REDIS_PASSWORD`）时自动跳过。
- 修改管理后台路由、权限或审计规则后，重新生成覆盖矩阵并一并提交 `docs/admin-audit-coverage.md`：

  ```bash
  go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix
  ```

- 数据库变更：不要修改已发布的 `migrations/0001_init.sql`；新增编号迁移，并同时提供成对的 `.down.sql`（`cmd/migrate` 会校验其存在）。

## 前端（Node 20，`.nvmrc` 指向 24）

```bash
cd apps/web
npm ci
npm run typecheck
npm run lint
npm run build
```

- `npm run build` 前会自动执行 `prebuild` 校验：路由注册表与页面一致性、四种语言 i18n key / 占位符一致性、浏览器存储中不得出现长期凭据。新增页面需同步更新 `src/lib/routes.ts`；新增文案需同步更新 `public/locales/{zh-CN,zh-TW,en,fr}`。
- 可选：`npm test`（`node --test`）。

## 文档同步

- 接口变更同步更新 `docs/openapi.yaml`，确保 YAML 可解析，且新增操作包含 `security` 声明与参数说明。
- 配置项变更同步更新 `.env.example` 与 `docs/DEPLOYMENT.md`；功能变化同步更新 `README.md` 与 `CHANGELOG.md`。
