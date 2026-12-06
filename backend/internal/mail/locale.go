package mail

import "strings"

// Spec 09：邮件按收件人语言偏好渲染。Locale 与前端 public/locales 的语言集合一致。
type Locale string

const (
	LocaleZhCN Locale = "zh-CN"
	LocaleZhTW Locale = "zh-TW"
	LocaleEN   Locale = "en"
	LocaleFR   Locale = "fr"
)

// NormalizeLocale 把用户偏好/语言标签归一化到受支持集合，未知一律回落简中。
func NormalizeLocale(raw string) Locale {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch lower {
	case "zh-cn", "zh-hans", "zh":
		return LocaleZhCN
	case "zh-tw", "zh-hk", "zh-mo", "zh-hant":
		return LocaleZhTW
	case "en", "en-us", "en-gb":
		return LocaleEN
	case "fr", "fr-fr", "fr-ca":
		return LocaleFR
	}
	if strings.HasPrefix(lower, "zh") {
		if strings.Contains(lower, "tw") || strings.Contains(lower, "hk") || strings.Contains(lower, "hant") {
			return LocaleZhTW
		}
		return LocaleZhCN
	}
	if strings.HasPrefix(lower, "fr") {
		return LocaleFR
	}
	if strings.HasPrefix(lower, "en") {
		return LocaleEN
	}
	return LocaleZhCN
}

// copy 是各模板的可本地化文案集合；HTML 骨架共用，仅正文随语言切换。
type copy struct {
	// 验证码
	VerifyTitle  string
	VerifyNote   string
	VerifyIgnore string

	// 异步日志导出完成
	ExportDoneTitle     string
	ExportDoneIntroFmt  string // %d=行数
	ExportDoneExpiryFmt string // %s=下载截止时间
	ExportDoneFooter    string

	// 内容违规
	BlockTitle   string
	BlockIntro   string
	FileLabel    string
	ReasonLabel  string
	ExpiresLabel string
	BlockFooter  string

	// 主题行
	SubjectExportDoneFmt string // %s=导出文件名
	SubjectBlockFmt      string // %s=文件名
	SubjectVerify        string
}

var catalogs = map[Locale]copy{
	LocaleZhCN: {
		VerifyTitle: "你的验证码", VerifyNote: "5 分钟内有效，请勿分享给他人。",
		VerifyIgnore:        "如果你没有请求此验证码，请忽略这封邮件。",
		ExportDoneTitle:     "日志导出已完成",
		ExportDoneIntroFmt:  "你申请的日志导出任务已完成，共 %d 行。",
		ExportDoneExpiryFmt: "下载链接有效至：%s",
		ExportDoneFooter:    "导出文件含日志数据，请在有效期内下载；过期后文件会被自动删除，导出记录仍保留以供审计。",
		BlockTitle:          "内容违规通知", BlockIntro: "你上传的文件因违反内容政策已被移除。",
		FileLabel: "文件名", ReasonLabel: "违规原因", ExpiresLabel: "下载有效期",
		BlockFooter:          "如果你认为此判定有误，请联系站点管理员。",
		SubjectExportDoneFmt: "rpicx-open 日志导出完成 - %s",
		SubjectBlockFmt:      "rpicx-open 内容违规通知 - %s", SubjectVerify: "rpicx-open 验证码",
	},
	LocaleZhTW: {
		VerifyTitle: "你的驗證碼", VerifyNote: "5 分鐘內有效，請勿分享給他人。",
		VerifyIgnore:        "如果你沒有請求此驗證碼，請忽略這封郵件。",
		ExportDoneTitle:     "日誌匯出已完成",
		ExportDoneIntroFmt:  "你申請的日誌匯出任務已完成，共 %d 列。",
		ExportDoneExpiryFmt: "下載連結有效至：%s",
		ExportDoneFooter:    "匯出檔案含日誌資料，請在有效期內下載；逾期檔案會被自動刪除，匯出記錄仍保留以供稽核。",
		BlockTitle:          "內容違規通知", BlockIntro: "你上傳的檔案因違反內容政策已被移除。",
		FileLabel: "檔案名稱", ReasonLabel: "違規原因", ExpiresLabel: "下載有效期",
		BlockFooter:          "如果你認為此判定有誤，請聯絡站點管理員。",
		SubjectExportDoneFmt: "rpicx-open 日誌匯出完成 - %s",
		SubjectBlockFmt:      "rpicx-open 內容違規通知 - %s", SubjectVerify: "rpicx-open 驗證碼",
	},
	LocaleEN: {
		VerifyTitle: "Your verification code", VerifyNote: "Valid for 5 minutes. Do not share it with anyone.",
		VerifyIgnore:        "If you didn't request this code, please ignore this email.",
		ExportDoneTitle:     "Your log export is ready",
		ExportDoneIntroFmt:  "The log export you requested finished with %d rows.",
		ExportDoneExpiryFmt: "Download link valid until: %s",
		ExportDoneFooter:    "The file contains log data, so download it before the link expires. Expired files are deleted automatically while the export record is kept for auditing.",
		BlockTitle:          "Content violation notice", BlockIntro: "Your uploaded file was removed for violating our content policy.",
		FileLabel: "File name", ReasonLabel: "Reason", ExpiresLabel: "Download valid until",
		BlockFooter:          "If you believe this is a mistake, contact the site administrator.",
		SubjectExportDoneFmt: "rpicx-open log export ready - %s",
		SubjectBlockFmt:      "rpicx-open content violation notice - %s", SubjectVerify: "rpicx-open verification code",
	},
	LocaleFR: {
		VerifyTitle: "Votre code de vérification", VerifyNote: "Valable 5 minutes. Ne le partagez avec personne.",
		VerifyIgnore:        "Si vous n'avez pas demandé ce code, ignorez cet e-mail.",
		ExportDoneTitle:     "Votre export de journaux est prêt",
		ExportDoneIntroFmt:  "L’export de journaux demandé est terminé : %d lignes.",
		ExportDoneExpiryFmt: "Lien de téléchargement valide jusqu’au : %s",
		ExportDoneFooter:    "Le fichier contient des données de journal : téléchargez-le avant l’expiration du lien. Les fichiers expirés sont supprimés automatiquement, l’enregistrement de l’export reste conservé pour l’audit.",
		BlockTitle:          "Notification de contenu illicite", BlockIntro: "Votre fichier a été supprimé pour non-respect de notre politique de contenu.",
		FileLabel: "Nom du fichier", ReasonLabel: "Motif", ExpiresLabel: "Téléchargement valable jusqu’au",
		BlockFooter:          "Si vous pensez qu'il s'agit d'une erreur, contactez l'administrateur du site.",
		SubjectExportDoneFmt: "rpicx-open export de journaux prêt - %s",
		SubjectBlockFmt:      "rpicx-open notification de contenu illicite - %s", SubjectVerify: "rpicx-open code de vérification",
	},
}

func copyFor(l Locale) copy {
	if c, ok := catalogs[l]; ok {
		return c
	}
	return catalogs[LocaleZhCN]
}
