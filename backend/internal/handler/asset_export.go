package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

type AssetExportHandler struct {
	db *gorm.DB
}

func NewAssetExportHandler(db *gorm.DB) *AssetExportHandler {
	return &AssetExportHandler{db: db}
}

// Export generates an XLSX spreadsheet with asset links in all 5 formats and
// returns it as a file download. The client sends { asset_ids, base_url } in
// the request body.
func (h *AssetExportHandler) Export(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		AssetIDs []string `json:"asset_ids"`
		BaseURL  string   `json:"base_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.AssetIDs) == 0 {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	baseURL := strings.TrimRight(input.BaseURL, "/")

	ids := make([]uuid.UUID, 0, len(input.AssetIDs))
	for _, s := range input.AssetIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid asset id")
			return
		}
		ids = append(ids, id)
	}

	var assets []model.Asset
	if err := h.db.WithContext(r.Context()).
		Where("id IN ? AND user_id = ?", ids, userID).
		Find(&assets).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	fileName := fmt.Sprintf("assets-export-%s.xlsx", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))

	if err := writeExportXLSX(w, assets, baseURL); err != nil {
		writeError(w, http.StatusInternalServerError, "generate xlsx failed")
	}
}

func writeExportXLSX(w io.Writer, assets []model.Asset, baseURL string) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"

	headers := []string{"文件名", "URL", "Markdown", "Markdown（可点击）", "HTML", "BBCode", "上传时间", "文件大小", "状态"}
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F0F0F0"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		// SetCellStr：以纯文本写入，避免以 =/+/-/@ 开头的取值被 Excel 当作公式执行（CSV/公式注入）
		f.SetCellStr(sheet, cell, h)
	}
	f.SetRowStyle(sheet, 1, 1, headerStyle)

	for rowIdx, a := range assets {
		row := rowIdx + 2
		url := fmt.Sprintf("%s/api/v1/media/%s", baseURL, a.ObjectKey)
		name := escapeFileName(a.OriginalName)

		values := []string{
			name,
			url,
			fmt.Sprintf("![%s](%s)", name, url),
			fmt.Sprintf("[![%s](%s)](%s)", name, url, url),
			fmt.Sprintf(`<img src="%s" alt="%s" />`, url, name),
			fmt.Sprintf("[img]%s[/img]", url),
			a.CreatedAt.In(time.Local).Format("2006-01-02 15:04:05"),
			formatFileSize(a.SizeBytes),
			assetStatus(a),
		}
		for colIdx, val := range values {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
			// 文件名与 base_url 均为用户可控输入，必须以文本写入（见上方公式注入说明）
			f.SetCellStr(sheet, cell, val)
		}
	}

	// auto-fit column widths
	for i := range headers {
		col, _ := excelize.ColumnNumberToName(i + 1)
		f.SetColWidth(sheet, col, col, 18)
	}
	f.SetColWidth(sheet, "B", "F", 60) // URL columns wider

	return f.Write(w)
}

func escapeFileName(name string) string {
	name = strings.ReplaceAll(name, `"`, `""`)
	return name
}

func formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func assetStatus(a model.Asset) string {
	if a.Status == "blocked" || a.ModerationStatus == "blocked" {
		return "已屏蔽"
	}
	if a.Status == "pending" || a.ModerationStatus == "pending-review" {
		return "处理中"
	}
	return "正常"
}
