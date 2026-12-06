package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

// AdminAuditLogHandler 提供审计日志的只读列表接口（GET /api/v1/admin/audit-logs）。
type AdminAuditLogHandler struct{ db *gorm.DB }

func NewAdminAuditLogHandler(db *gorm.DB) *AdminAuditLogHandler {
	return &AdminAuditLogHandler{db: db}
}

type auditLogView struct {
	ID         uuid.UUID  `json:"id"`
	ActorID    *uuid.UUID `json:"actor_id"`
	ActorEmail string     `json:"actor_email,omitempty"`
	Action     string     `json:"action"`
	Resource   string     `json:"resource"`
	ResourceID *uuid.UUID `json:"resource_id"`
	IPAddress  string     `json:"ip_address"`
	CreatedAt  time.Time  `json:"created_at"`
}

// List 返回审计日志（支持 action 筛选、关键字搜索、分页）。
func (h *AdminAuditLogHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	action := q.Get("action")
	search := q.Get("q")

	db := h.db.Model(&model.AuditLog{})
	if action != "" {
		db = db.Where("action = ?", action)
	}
	if search != "" {
		like := "%" + search + "%"
		db = db.Where("action ILIKE ? OR ip_address ILIKE ? OR resource ILIKE ?", like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count audit logs")
		return
	}

	var logs []model.AuditLog
	if err := db.Order("created_at desc").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list audit logs")
		return
	}

	actorIDs := make([]uuid.UUID, 0, len(logs))
	for _, l := range logs {
		if l.ActorID != nil {
			actorIDs = append(actorIDs, *l.ActorID)
		}
	}
	emailByID := map[uuid.UUID]string{}
	if len(actorIDs) > 0 {
		var users []struct {
			ID    uuid.UUID `gorm:"column:id"`
			Email string    `gorm:"column:email"`
		}
		h.db.Model(&model.User{}).Where("id IN ?", actorIDs).Select("id, email").Scan(&users)
		for _, u := range users {
			emailByID[u.ID] = u.Email
		}
	}

	views := make([]auditLogView, 0, len(logs))
	for _, l := range logs {
		v := auditLogView{
			ID:         l.ID,
			ActorID:    l.ActorID,
			Action:     l.Action,
			Resource:   l.Resource,
			ResourceID: l.ResourceID,
			IPAddress:  l.IPAddress,
			CreatedAt:  l.CreatedAt,
		}
		if l.ActorID != nil {
			v.ActorEmail = emailByID[*l.ActorID]
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": views, "total": total})
}
