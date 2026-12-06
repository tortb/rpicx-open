package security

// 资产/项目上传的审核状态取值。唯一来源为 migrations/0007_moderation.sql 的
// CHECK (moderation_status IN ('approved','pending-review','blocked'))；
// 其他包一律引用这里，避免新增状态时漏改某条链路（曾有三处各自定义）。
const (
	ModerationApproved = "approved"
	ModerationPending  = "pending-review"
	ModerationBlocked  = "blocked"
)

func IsPubliclyServed(status string) bool {
	return status == ModerationApproved
}
