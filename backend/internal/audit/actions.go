package audit

const (
	ActionAdminUserList    = "admin.user.list"
	ActionAdminUserBan     = "admin.user.ban"
	ActionAdminUserUnban   = "admin.user.unban"
	ActionAdminUserRole    = "admin.user.role"
	ActionAdminUserLogout  = "admin.user.logout"
	ActionImpersonateStart = "admin.impersonate.start"
	ActionImpersonateEnd   = "admin.impersonate.end"

	ActionAuthLogout         = "auth.logout"
	ActionAuthPasswordChange = "auth.password.change"

	ActionAssetDelete  = "asset.delete"
	ActionAssetRestore = "asset.restore"
	ActionAssetShare   = "asset.share.create"
	ActionShareRevoke  = "asset.share.revoke"
	ActionAlbumShare   = "album.share.create"

	// 容量配额相关审计
	ActionStorageDefaultQuota = "admin.storage.default_quota" // 修改默认赠送容量

	ActionAdminUserEmail = "admin.user.email"
	ActionAdminUserPasswordReset = "admin.user.password_reset"
	ActionAdminUserStorageQuota  = "admin.user.storage_quota"
	ActionAdminUserDeactivate    = "admin.user.deactivate"

	// URL 封禁（Spec 02）：封禁/解封都必须进统一审计日志，含操作人、时间、pattern、原因。
	ActionAdminUrlBan  = "admin.url_ban.create"
	ActionAdminUrlLift = "admin.url_ban.lift"
)
