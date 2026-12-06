package audit

// Spec 17-2 日志导出与明文查看的审计动作。
//
// 单独成文件的原因：actions.go 由并发的合规任务在改，动作常量又必须集中在 audit 包内
// 才能被分类器与前端 admin:audit.actions.* 文案复用，因此这里只追加导出侧的常量，
// 命名沿用既有「admin.<域>.<动作>」口径。
//
// 每一次导出（同步出文件、异步建任务、异步下载）都要留下「谁、何时、按什么条件、
// 多少行、什么格式」的记录；明文查看（reveal=1）同样记审计——脱敏是默认口径，
// 破例必须可追溯。
const (
	// ActionAdminLogExport 同步导出日志文件（TXT/XLSX）。
	ActionAdminLogExport = "admin.log.export"
	// ActionAdminLogExportPlain 同一次同步导出但产物含未脱敏的邮箱/手机号（仅超级管理员）。
	// 单独一个动作而不是只往 metadata 里塞 plain=true：取证与合规巡检要能一次查询
	// 「谁破过脱敏的例」，靠 JSON 字段过滤很容易被漏掉。
	ActionAdminLogExportPlain = "admin.log.export_plain"
	// ActionAdminLogExportCreate 创建异步导出任务（数据量大时走这条路）。
	ActionAdminLogExportCreate = "admin.log.export.create"
	// ActionAdminLogExportDownload 下载异步导出产物。
	ActionAdminLogExportDownload = "admin.log.export.download"
	// ActionAdminLogReveal 以明文查看邮箱/手机号等身份字段（仅超级管理员）。
	ActionAdminLogReveal = "admin.log.reveal"
)
