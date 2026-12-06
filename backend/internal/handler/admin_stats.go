package handler

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

// AdminStatsHandler 聚合控制台所需的全局统计指标，供 GET /api/v1/admin/stats 使用。
type AdminStatsHandler struct {
	db      *gorm.DB
	rdb     *redis.Client
	version string
}

func NewAdminStatsHandler(db *gorm.DB, rdb *redis.Client, version string) *AdminStatsHandler {
	return &AdminStatsHandler{db: db, rdb: rdb, version: version}
}

// Stats 返回运营/安全/系统状态聚合数据。
func (h *AdminStatsHandler) Stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	since := now.Add(-24 * time.Hour)

	var totalUsers, newUsersToday, pendingMod int64
	h.db.Model(&model.User{}).Count(&totalUsers)
	h.db.Model(&model.User{}).Where("created_at >= ?", todayStart).Count(&newUsersToday)
	h.db.Model(&model.Asset{}).Where("moderation_status = ?", "pending-review").Count(&pendingMod)

	var storageUsed, storageQuota int64
	if row := h.db.Model(&model.Asset{}).Select("COALESCE(sum(size_bytes),0)").Row(); row != nil {
		_ = row.Scan(&storageUsed)
	}
	if row := h.db.Model(&model.User{}).Select("COALESCE(sum(storage_quota_bytes),0)").Row(); row != nil {
		_ = row.Scan(&storageQuota)
	}

	var adminTotal, mfaEnabled int64
	h.db.Model(&model.User{}).Where("role = ?", "admin").Count(&adminTotal)
	h.db.Raw("SELECT count(*) FROM mfa_factors f JOIN users u ON u.id = f.user_id WHERE f.enabled = true AND u.role = 'admin' AND f.deleted_at IS NULL AND u.deleted_at IS NULL").Scan(&mfaEnabled)
	mfaRequired := adminTotal - mfaEnabled
	if mfaRequired < 0 {
		mfaRequired = 0
	}

	var anomalies int64
	h.db.Model(&model.AuditLog{}).Where("created_at >= ? AND action = ?", since, "auth.refresh_reuse").Count(&anomalies)

	type recentUser struct {
		ID        uuid.UUID `json:"id"`
		Email     string    `json:"email"`
		Nickname  string    `json:"nickname"`
		Role      string    `json:"role"`
		CreatedAt time.Time `json:"created_at"`
	}
	var recentUsers []recentUser
	h.db.Model(&model.User{}).Select("id, email, nickname, role, created_at").
		Order("created_at desc").Limit(5).Scan(&recentUsers)

	type recentAnomaly struct {
		ID        uuid.UUID  `json:"id"`
		Action    string     `json:"action"`
		ActorID   *uuid.UUID `json:"actor_id"`
		CreatedAt time.Time  `json:"created_at"`
	}
	var recentAnomalies []recentAnomaly
	h.db.Model(&model.AuditLog{}).Select("id, action, actor_id, created_at").
		Where("action = ?", "auth.refresh_reuse").Order("created_at desc").Limit(5).Scan(&recentAnomalies)

	dbStatus := "up"
	if err := h.db.Exec("SELECT 1").Error; err != nil {
		dbStatus = "down"
	}
	redisStatus := "up"
	if err := h.rdb.Ping(ctx).Err(); err != nil {
		redisStatus = "down"
	}

	resp := map[string]interface{}{
		"generated_at": now,
		"users": map[string]int64{
			"total":     totalUsers,
			"new_today": newUsersToday,
		},
		"moderation": map[string]int64{
			"pending": pendingMod,
		},
		"storage": map[string]int64{
			"used_bytes":  storageUsed,
			"quota_bytes": storageQuota,
		},
		"security": map[string]int64{
			"admin_total":             adminTotal,
			"mfa_enabled_admins":      mfaEnabled,
			"mfa_enrollment_required": mfaRequired,
			"anomalies_24h":           anomalies,
		},
		"system": map[string]string{
			"api":      "up",
			"database": dbStatus,
			"redis":    redisStatus,
			"version":  h.version,
		},
		"recent_users":     recentUsers,
		"recent_anomalies": recentAnomalies,
	}
	writeJSON(w, http.StatusOK, resp)
}
