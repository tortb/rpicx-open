package handler

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

type TimelineHandler struct {
	db *gorm.DB
}

func NewTimelineHandler(db *gorm.DB) *TimelineHandler { return &TimelineHandler{db: db} }

func (h *TimelineHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := 20

	// 按创建时间排序（上传时 shot_at 可能为空，以 created_at 兜底）
	q := h.db.WithContext(r.Context()).Where("user_id = ? AND deleted_at IS NULL", userID)
	q = q.Order("COALESCE(shot_at, created_at) DESC")
	if cursor != "" {
		t, err := time.Parse(time.RFC3339, cursor)
		if err != nil {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid cursor format (RFC3339)")
			return
		}
		q = q.Where("COALESCE(shot_at, created_at) < ?", t)
	}
	var assets []model.Asset
	if err := q.Limit(limit + 1).Find(&assets).Error; err != nil {
		internalAPIError(w, r, err)
		return
	}
	// Group by day
	type DayGroup struct {
		Date   string        `json:"date"`
		Assets []model.Asset `json:"assets"`
	}
	groups := make([]DayGroup, 0)
	for _, a := range assets {
		// 分组日必须与排序键 COALESCE(shot_at, created_at) 一致，否则同一日期会因
		// shot_at/created_at 交错被拆成多个同 key 分组（前端虚拟滚动 key 冲突）。
		sortTime := a.CreatedAt
		if a.ShotAt != nil {
			sortTime = *a.ShotAt
		}
		day := sortTime.Format("2006-01-02")
		if len(groups) == 0 || groups[len(groups)-1].Date != day {
			groups = append(groups, DayGroup{Date: day, Assets: []model.Asset{}})
		}
		groups[len(groups)-1].Assets = append(groups[len(groups)-1].Assets, a)
	}
	var nextCursor string
	if len(assets) > limit {
		last := assets[limit-1]
		if last.ShotAt != nil {
			nextCursor = last.ShotAt.Format(time.RFC3339)
		} else {
			nextCursor = last.CreatedAt.Format(time.RFC3339)
		}
		assets = assets[:limit]
		// Rebuild groups with the truncated slice
		groups = make([]DayGroup, 0)
		for _, a := range assets {
			sortTime := a.CreatedAt
			if a.ShotAt != nil {
				sortTime = *a.ShotAt
			}
			day := sortTime.Format("2006-01-02")
			if len(groups) == 0 || groups[len(groups)-1].Date != day {
				groups = append(groups, DayGroup{Date: day, Assets: []model.Asset{}})
			}
			groups[len(groups)-1].Assets = append(groups[len(groups)-1].Assets, a)
		}
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]any{"items": groups, "next_cursor": nextCursor})
}

type GeoHandler struct {
	db *gorm.DB
}

func NewGeoHandler(db *gorm.DB) *GeoHandler { return &GeoHandler{db: db} }

func (h *GeoHandler) GeoJSON(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	type Row struct {
		AssetID   uuid.UUID
		Latitude  float64
		Longitude float64
	}
	var rows []Row
	if err := h.db.WithContext(r.Context()).Raw(
		"SELECT a.id AS asset_id, m.latitude, m.longitude FROM assets a JOIN media_metadata m ON m.asset_id = a.id WHERE a.user_id = ? AND a.deleted_at IS NULL AND m.latitude IS NOT NULL AND m.longitude IS NOT NULL", userID,
	).Scan(&rows).Error; err != nil {
		internalAPIError(w, r, err)
		return
	}
	type Geometry struct {
		Type        string    `json:"type"`
		Coordinates []float64 `json:"coordinates"`
	}
	type Properties struct {
		AssetID string `json:"asset_id"`
	}
	type Feature struct {
		Type       string     `json:"type"`
		Geometry   Geometry   `json:"geometry"`
		Properties Properties `json:"properties"`
	}
	features := make([]Feature, len(rows))
	for i, row := range rows {
		features[i] = Feature{
			Type:       "Feature",
			Geometry:   Geometry{Type: "Point", Coordinates: []float64{row.Longitude, row.Latitude}},
			Properties: Properties{AssetID: row.AssetID.String()},
		}
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]any{"type": "FeatureCollection", "features": features})
}
