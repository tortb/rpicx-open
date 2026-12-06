package audit

const (
	ActionAuthRegister         = "auth.register"
	ActionAuthLogin            = "auth.login"
	ActionAuthLoginCode        = "auth.login.code"
	ActionAuthMFA              = "auth.mfa.verify"
	ActionAuthLegacyMigrate    = "auth.login.legacy_migrate"
	ActionAuthRefreshReuse     = "auth.refresh_reuse"
	ActionAuthPasswordReset    = "auth.password.reset"
	ActionAuthPhoneBind        = "auth.phone.bind"
	ActionAccountLocked        = "account.locked"
	ActionAccountUnlocked      = "account.unlocked"
	ActionSessionRevoke        = "session.revoke"
	ActionTokenCreate          = "api_token.create"
	ActionTokenRevoke          = "api_token.revoke"
	ActionModerationTransition = "moderation.transition"
	ActionAssetUpload          = "asset.upload"
)
