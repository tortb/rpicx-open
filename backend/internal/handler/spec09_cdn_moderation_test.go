package handler

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

// S-42：未过审对象不得拿到 CDN 直链。CDN/桶直链一旦发出就绕过后端的审核与封禁
// 判定（并会被边缘缓存），只有 approved 才允许直链，其余一律走每次请求都重判的
// /media/ 代理。
func TestAssetsMediaURLRequiresApprovedModeration(t *testing.T) {
	storageID := uuid.New()
	h := &AssetsHandler{resolver: mediaResolver{cdn: "cdn.example.com"}}
	cases := []struct {
		status   string
		wantCDN  bool
		wantPath string
	}{
		{status: "approved", wantCDN: true, wantPath: "https://cdn.example.com/u/2026/a.png"},
		{status: "pending-review", wantPath: "/media/u/2026/a.png"},
		{status: "blocked", wantPath: "/media/u/2026/a.png"},
		{status: "", wantPath: "/media/u/2026/a.png"},
	}
	for _, tc := range cases {
		asset := &model.Asset{ObjectKey: "u/2026/a.png", StorageConfigID: storageID, ModerationStatus: tc.status}
		got := h.mediaURL(context.Background(), asset)
		if got != tc.wantPath {
			t.Fatalf("status=%q got %q, want %q", tc.status, got, tc.wantPath)
		}
		if !tc.wantCDN && strings.Contains(got, "cdn.example.com") {
			t.Fatalf("status=%q 未过审却拿到 CDN 直链: %s", tc.status, got)
		}
	}
}

// 反证的另一半：resolver 没配 CDN 时，已过审也仍应回退代理路径而不是空串。
func TestAssetsMediaURLFallsBackWithoutCDN(t *testing.T) {
	h := &AssetsHandler{resolver: mediaResolver{}}
	asset := &model.Asset{ObjectKey: "u/2026/a.png", StorageConfigID: uuid.New(), ModerationStatus: "approved"}
	if got := h.mediaURL(context.Background(), asset); got != "/media/u/2026/a.png" {
		t.Fatalf("got %q", got)
	}
}
