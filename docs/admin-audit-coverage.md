# 管理员操作日志覆盖矩阵（Spec 17 §12）

本文件由测试生成，请勿手工编辑：路由清单取自 `backend/cmd/api/main.go` 的 mux 注册语句，审计动作取自 `backend/internal/audit/admin_routes.go` 的 `AdminRouteRules`。

重新生成：

```bash
cd backend && go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix
```

## 盘点口径

- 只统计 `/api/v1/admin/` 前缀下的管理端 API。`/admin/` 仅提供受保护的 `/admin/health` 探活，不承载静态页、不改动任何数据，不在矩阵内。
- 写操作（POST/PUT/PATCH/DELETE）无论映射表是否登记都会留痕：未登记时落兜底动作 `admin.config.<method>` 并在 metadata 标 `mapped=false`；「忘了登记」只会让动作名变模糊，不会让日志消失，且守卫用例会因此失败。
- 只读接口默认不留痕：只有登记为敏感（导出、查看明文/原件、回显转发头）的读才记，否则审计会被列表翻页淹没，真正需要取证的配置变更反而找不到。
- 变更前后摘要：中间件在请求路径上只拿得到请求体，记的是**变更后**摘要（JSON 解析后统一脱敏）；`before` 只有 handler 自己读得到旧值。handler 已按业务动作留痕（带完整前后）的请求，中间件按请求级审计上下文判断「本次已留痕」，不再重复落一行通用动作。
- 角色（`actor_role`）由审计管道在后台按操作者补齐，请求 ID（`request_id`）由请求级上下文补齐，因此 handler 侧沿用旧签名写出的审计行同样满足 Spec 17-12 的必填字段。
- 日志表沿用统一审计体系：`audit_logs` 总账 + `admin_access_logs` 等分表镜像，本项不新建表、不重复表（与 Spec 12 的认证/登录审计同一套模型）。

## 覆盖率

- 管理端路由注册条目：**46**
- 写操作探测项（写方法 × 注册条目，挂载式注册按四个写方法并含子树探测）：**86**
- 其中在映射表登记了审计动作：**86**（覆盖率 **100.0%**）
- 登记为敏感读、需要留痕的路由：**8**
- 未覆盖项：**无**。所有管理端写路由都能解析出审计动作。

## 一、管理端路由 → 审计动作覆盖矩阵

方法列按 `mux` 注册原文给出：`*` 表示挂载式注册（不区分方法），其下每个方法与命中的动作分行列出；`…` 表示该挂载下的子路由。

| 方法 | 路径 | 审计动作 | 记日志 | 变更前后摘要 | 对象类型 | 备注 |
| --- | --- | --- | --- | --- | --- | --- |
| `GET` | `/api/v1/admin/audit-logs` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `audit_log` |  |
| `GET` | `/api/v1/admin/client-ip-diag` | `admin.client_ip.diag` | 是（敏感读） | 否（记查询条件，脱敏） | `client_ip` | 敏感读：回显转发头原文，可能含 Authorization/Cookie 值，落库前后均走脱敏 |
| `GET` | `/api/v1/admin/feature-configs` | `admin.feature_config.list` | 否（普通读） | — | `feature_config` | 开关列表读：不记（Sensitive=false），切换开关本身才是取证点 |
| `POST` | `/api/v1/admin/feature-configs` | `admin.feature_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `feature_config` |  |
| `DELETE` | `/api/v1/admin/feature-configs/{key}` | `admin.feature_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `feature_config` | {key} 不是 UUID，对象主键以 metadata.object_key 落库 路径参数：key |
| `POST` | `/api/v1/admin/impersonate` | `admin.impersonate.start` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `user` | 以用户身份读写数据的前置动作，追责起点 |
| `POST` | `/api/v1/admin/impersonate/end` | `admin.impersonate.end` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `user` |  |
| `GET` | `/api/v1/admin/logs/admin-access` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `log_admin_access` |  |
| `GET` | `/api/v1/admin/logs/api-access` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `log_api_access` |  |
| `GET` | `/api/v1/admin/logs/archive-jobs` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `log_archive_job` |  |
| `GET` | `/api/v1/admin/logs/export` | `admin.log.export` | 是（handler 留痕） | 行数/格式/时间范围/筛选摘要（handler 记录，脱敏） | `log_export` | 导出由 handler 自己留痕（格式/行数/时间范围/筛选摘要），中间件不重复落行（Sensitive=false） |
| `GET` | `/api/v1/admin/logs/export-tasks` | `admin.log.query` | 否（普通读） | — | `log_export_task` | 导出任务台账读：不记（Sensitive=false），列的是自己发起的任务，产物内容才是敏感面且有单独审计 |
| `POST` | `/api/v1/admin/logs/export-tasks` | `admin.log.export.create` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `log_export_task` | 创建异步导出任务；handler 按 admin.log.export.create 留痕，含任务 ID/格式/预计行数/是否明文 |
| `GET` | `/api/v1/admin/logs/export-tasks/{id}/download` | `admin.log.export.download` | 是（handler 留痕） | 行数/格式/时间范围/筛选摘要（handler 记录，脱敏） | `log_export_task` | 下载异步导出产物；handler 按 admin.log.export.download 留痕，每次下载都单独记 路径参数：id |
| `GET` | `/api/v1/admin/logs/retention` | `admin.log.query` | 否（普通读） | — | `log_retention_policy` | 保留策略本身不含个人信息，读不记（Sensitive=false） |
| `PUT` | `/api/v1/admin/logs/retention` | `admin.log.retention.update` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `log_retention_policy` | 缩短保留期等于销毁取证数据 |
| `GET` | `/api/v1/admin/logs/user-actions` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `log_user_action` |  |
| `GET` | `/api/v1/admin/logs/violations` | `admin.log.query` | 是（敏感读） | 否（记查询条件，脱敏） | `log_violation` |  |
| `GET` | `/api/v1/admin/mail-config` | `admin.mail_config.write` | 否（普通读） | — | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/mail-config` | `admin.mail_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | SMTP 密码走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/mail-config` | `admin.mail_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/mail-config/` | `admin.mail_config.write` | 否（普通读） | — | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/mail-config/` | `admin.mail_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | SMTP 密码走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/mail-config/` | `admin.mail_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/mail-config/…` | `admin.mail_config.write` | 否（普通读） | — | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/mail-config/…` | `admin.mail_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/mail-config/…` | `admin.mail_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `mail_config` | 路径参数：id |
| `GET` | `/api/v1/admin/moderation` | `admin.moderation.list` | 否（普通读） | — | `asset` | 队列列表读：不记（Sensitive=false）；逐条查看未过审原图的 GET /moderation/{id} 已登记为敏感读 |
| `GET` | `/api/v1/admin/moderation-configs` | `admin.moderation_config.list` | 否（普通读） | — | `moderation_config` | 配置列表读：不记（Sensitive=false），逐条修改才是取证点 |
| `POST` | `/api/v1/admin/moderation-configs` | `admin.moderation_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `moderation_config` |  |
| `DELETE` | `/api/v1/admin/moderation-configs/{id}` | `admin.moderation_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `moderation_config` | 路径参数：id |
| `POST` | `/api/v1/admin/moderation-configs/{id}/test` | `admin.moderation_config.test` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `moderation_config` | 路径参数：id |
| `GET` | `/api/v1/admin/moderation/stats` | `admin.moderation.stats` | 否（普通读） | — | `asset` | 审核概览读：数字汇总不含原图或个人信息明细，不记（Sensitive=false） |
| `GET` | `/api/v1/admin/moderation/{id}` | `admin.moderation.preview` | 是（敏感读） | 否（记查询条件，脱敏） | `asset` | 敏感读：查看未过审原图明文 路径参数：id |
| `POST` | `/api/v1/admin/moderation/{id}` | `admin.moderation.transition` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `asset` | 路径参数：id |
| `GET` | `/api/v1/admin/oauth-configs` | `admin.oauth_config.write` | 否（普通读） | — | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/oauth-configs` | `admin.oauth_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | client_secret 走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/oauth-configs` | `admin.oauth_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/oauth-configs/` | `admin.oauth_config.write` | 否（普通读） | — | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/oauth-configs/` | `admin.oauth_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | client_secret 走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/oauth-configs/` | `admin.oauth_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/oauth-configs/…` | `admin.oauth_config.write` | 否（普通读） | — | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/oauth-configs/…` | `admin.oauth_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/oauth-configs/…` | `admin.oauth_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `oauth_config` | 路径参数：id |
| `GET` | `/api/v1/admin/phash` | `admin.phash.write` | 否（普通读） | — | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/phash` | `admin.phash.create` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/phash` | `admin.phash.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/phash/` | `admin.phash.write` | 否（普通读） | — | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/phash/` | `admin.phash.create` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/phash/` | `admin.phash.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/phash/…` | `admin.phash.write` | 否（普通读） | — | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/phash/…` | `admin.phash.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/phash/…` | `admin.phash.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `phash` | 路径参数：id |
| `GET` | `/api/v1/admin/site-info` | `admin.site_info.write` | 否（普通读） | — | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/site-info` | `admin.site_info.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/site-info/` | `admin.site_info.write` | 否（普通读） | — | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/site-info/` | `admin.site_info.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/site-info/…` | `admin.site_info.write` | 否（普通读） | — | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/site-info/…` | `admin.site_info.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `site_info` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/stats` | `admin.stats.read` | 否（普通读） | — | `stats` | 概览汇总读：不记（Sensitive=false），数字汇总不含个人信息明细 |
| `GET` | `/api/v1/admin/storage-configs` | `admin.storage_config.write` | 否（普通读） | — | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/storage-configs` | `admin.storage_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 请求体含 AK/SK：access_key/secret_key 走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/storage-configs` | `admin.storage_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/storage-configs/` | `admin.storage_config.write` | 否（普通读） | — | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/storage-configs/` | `admin.storage_config.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 请求体含 AK/SK：access_key/secret_key 走脱敏 |
| `PUT/PATCH/DELETE` | `/api/v1/admin/storage-configs/` | `admin.storage_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/storage-configs/…` | `admin.storage_config.write` | 否（普通读） | — | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/storage-configs/…` | `admin.storage_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/storage-configs/…` | `admin.storage_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `storage_config` | 路径参数：id |
| `GET` | `/api/v1/admin/system-configs` | `admin.system_config.write` | 否（普通读） | — | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/system-configs` | `admin.system_config.set` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/system-configs` | `admin.system_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/system-configs/` | `admin.system_config.write` | 否（普通读） | — | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/system-configs/` | `admin.system_config.set` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/system-configs/` | `admin.system_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/system-configs/…` | `admin.system_config.write` | 否（普通读） | — | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/system-configs/…` | `admin.system_config.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/system-configs/…` | `admin.system_config.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `system_config` | {key} 不是 UUID，对象主键以 metadata.object_key 落库 路径参数：key |
| `GET` | `/api/v1/admin/url-bans` | `admin.url_ban.write` | 否（普通读） | — | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/url-bans` | `admin.url_ban.create` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/url-bans` | `admin.url_ban.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/url-bans/` | `admin.url_ban.write` | 否（普通读） | — | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/url-bans/` | `admin.url_ban.create` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/url-bans/` | `admin.url_ban.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/url-bans/…` | `admin.url_ban.write` | 否（普通读） | — | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/url-bans/…` | `admin.url_ban.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/url-bans/…` | `admin.url_ban.lift` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `url_ban` | 路径参数：id |
| `GET` | `/api/v1/admin/users` | `admin.user.list` | 否（普通读） | — | `user` | 列表读：handler 已按 admin.user.list 留痕，中间件不重复落行（Sensitive=false） |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/users` | `admin.user.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `user` | 兜底动作，覆盖挂载下未逐条登记的写子路由；挂载式注册兜底：用户管理下未逐条登记的新写路由 |
| `GET` | `/api/v1/admin/users/` | `admin.user.list` | 否（普通读） | — | `user` | 列表读：handler 已按 admin.user.list 留痕，中间件不重复落行（Sensitive=false） |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/users/` | `admin.user.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `user` | 兜底动作，覆盖挂载下未逐条登记的写子路由；挂载式注册兜底：用户管理下未逐条登记的新写路由 |
| `GET` | `/api/v1/admin/users/…` | `admin.user.write` | 否（普通读） | — | `user` | 兜底动作，覆盖挂载下未逐条登记的写子路由；挂载式注册兜底：用户管理下未逐条登记的新写路由 |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/users/…` | `admin.user.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `user` | 兜底动作，覆盖挂载下未逐条登记的写子路由；挂载式注册兜底：用户管理下未逐条登记的新写路由 |
| `GET` | `/api/v1/admin/waf/` | `admin.waf.write` | 否（普通读） | — | `waf` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/waf/` | `admin.waf.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `waf` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/waf/…` | `admin.waf.write` | 否（普通读） | — | `waf` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH/DELETE` | `/api/v1/admin/waf/…` | `admin.waf.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `waf` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/webhooks` | `admin.webhook.write` | 否（普通读） | — | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/webhooks` | `admin.webhook.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/webhooks` | `admin.webhook.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/webhooks/` | `admin.webhook.write` | 否（普通读） | — | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST` | `/api/v1/admin/webhooks/` | `admin.webhook.save` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` |  |
| `PUT/PATCH/DELETE` | `/api/v1/admin/webhooks/` | `admin.webhook.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `GET` | `/api/v1/admin/webhooks/…` | `admin.webhook.write` | 否（普通读） | — | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `POST/PUT/PATCH` | `/api/v1/admin/webhooks/…` | `admin.webhook.write` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` | 兜底动作，覆盖挂载下未逐条登记的写子路由； |
| `DELETE` | `/api/v1/admin/webhooks/…` | `admin.webhook.delete` | 是 | 变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准 | `webhook` | 路径参数：id |

## 二、待接线、不审计与争议项（如实登记）

- **日志导出与明文查看（Spec 17 §2）**：以下动作常量已在 `backend/internal/audit/export_actions.go` 定义，但后端代码尚未引用，属于预留能力；接线时必须同步在 `AdminRouteRules` 登记动作并重新生成本矩阵：
  尚未被引用的动作：`admin.log.reveal`
- `GET /api/v1/admin/site-info/files/{id}`（未加水印原件）：登记为**不记日志**。后台资质列表把它当缩略图内嵌渲染，逐条留痕会被页面加载淹没；该路径受 `site_info:read` + 管理员 2FA 保护，且原件的上传/发布/删除动作均已留痕。
- `GET /api/v1/admin/logs/retention`：登记为**不记日志**。保留策略本身不含个人信息，改动策略（`PUT`）才是需要追责的动作，已登记为 `admin.log.retention.update`。
- `/admin/`（仅受保护的 `/admin/health` 探活）：不审计——不改动数据，也不承载静态页。
- `GET /api/v1/admin/client-ip-diag`：映射表登记为**敏感读并留痕**（回显转发头原文，可能带 Authorization/Cookie 值，落库前后都脱敏）。

## 三、装配与字段落点

- 装配点：`middleware.AdminAudit(auditLogger, security.ClientIP, mux)` 包在路由外侧（`cmd/api/main.go`），新增管理端接口天然在覆盖范围内，不需要逐个 handler 接线。
- 字段落点（`audit_logs` 总账，按动作镜像到 `admin_access_logs`）：操作者 = `actor_id`，角色 = `actor_role`，动作 = `action`，对象类型 = `resource`，对象 ID = `resource_id`（UUID）或 `metadata.object_key`（非 UUID 主键），变更前后 = `before`/`after`（统一脱敏），IP = `ip_address`，时间 = `created_at`，结果 = `result` + `status_code`，请求 ID = `request_id`。
- 去重规则：handler 若已按业务动作写审计（带变更前后完整摘要），中间件依据同一请求上下文里的留痕标记跳过，一次管理端操作在总账里只留一行。
- 校验入口：`go test ./internal/audit ./internal/middleware`，其中 `admin_coverage_test.go` 是「新增写接口没登记就必须失败」的守卫，`coverage_matrix_test.go` 保证本文件与代码盘点一致。
