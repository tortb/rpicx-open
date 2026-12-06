package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

func TestParseShareExpiry(t *testing.T) {
	cases := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"7d", 7 * 24 * time.Hour, false},
		{"30d", 30 * 24 * time.Hour, false},
		{"24h", 24 * time.Hour, false},
		{"2h30m", 2*time.Hour + 30*time.Minute, false},
		{"720h", 30 * 24 * time.Hour, false},
		{"", 0, true},
		{"0d", 0, true},
		{"-1d", 0, true},
		{"abc", 0, true},
		{"31d", 0, true},
		{"400d", 0, true},
		{"721h", 0, true},
	}
	for _, c := range cases {
		got, err := parseShareExpiry(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%q: want error", c.in)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("%q: got %v err=%v want %v", c.in, got, err, c.want)
		}
	}
}

func TestShareMediaSignatureRoundTrip(t *testing.T) {
	h := &ShareHandler{signingSecret: []byte("test-secret"), now: time.Now}
	assetID := uuid.New()
	expire := h.now().Add(time.Hour).Unix()
	sig := h.mediaSignature("tok123", assetID, "obj/key.jpg", expire)
	if !h.verifyMediaSignature("tok123", assetID, "obj/key.jpg", expire, sig) {
		t.Fatal("valid signature rejected")
	}
	if h.verifyMediaSignature("tok123", assetID, "obj/other.jpg", expire, sig) {
		t.Fatal("signature accepted for different object key")
	}
	if h.verifyMediaSignature("tok124", assetID, "obj/key.jpg", expire, sig) {
		t.Fatal("signature accepted for different token")
	}
	if h.verifyMediaSignature("tok123", assetID, "obj/key.jpg", expire+1, sig) {
		t.Fatal("signature accepted for different expiry")
	}
	if h.verifyMediaSignature("tok123", assetID, "obj/key.jpg", expire, "tampered") {
		t.Fatal("tampered signature accepted")
	}
}

// TestShareFlow exercises create -> public resolve -> password verify -> signed
// media stream -> revoke against a real PostgreSQL via TEST_DATABASE_URL (CI),
// skipped locally otherwise.
func TestShareFlow(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	if err := db.Create(&model.User{ID: userID, Email: "share-" + userID.String() + "@example.test", PasswordHash: "test"}).Error; err != nil {
		t.Fatal(err)
	}
	storageCfg := model.StorageConfig{ID: uuid.New(), Name: "share-test-" + userID.String(), Driver: "local", Enabled: true}
	if err := db.Create(&storageCfg).Error; err != nil {
		t.Fatal(err)
	}
	assetID := uuid.New()
	asset := model.Asset{ID: assetID, UserID: userID, StorageConfigID: storageCfg.ID, ObjectKey: "share/" + assetID.String() + ".jpg", OriginalName: "a.jpg", MediaType: "image", MIMEType: "image/jpeg", SizeBytes: 5, MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64), Status: "active", ModerationStatus: "approved"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	h, err := NewShareHandler(db, mediaResolver{engine: &mediaEngine{objects: map[string][]byte{asset.ObjectKey: {1, 2, 3, 4, 5}}}}, []byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/shares", bytes.NewBufferString(`{"asset_id":"`+assetID.String()+`","password":"secret123","expires_in":"7d"}`))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDContextKey, userID))
	rec := httptest.NewRecorder()
	h.Create(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Data struct {
			Token            string `json:"token"`
			RequiresPassword bool   `json:"requires_password"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	token := created.Data.Token
	if token == "" || !created.Data.RequiresPassword {
		t.Fatalf("unexpected create response: %s", rec.Body.String())
	}

	// Public resolve must NOT leak the asset before password verification.
	rec = httptest.NewRecorder()
	h.GetPublic(rec, httptest.NewRequest(http.MethodGet, "/api/v1/shares/"+token, nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"asset"`) {
		t.Fatalf("public get leaked asset: %d %s", rec.Code, rec.Body.String())
	}

	// Wrong password -> 401.
	rec = httptest.NewRecorder()
	h.Verify(rec, httptest.NewRequest(http.MethodPost, "/api/v1/shares/"+token+"/verify", bytes.NewBufferString(`{"password":"nope"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status=%d", rec.Code)
	}

	// Correct password -> asset + signed media URL.
	rec = httptest.NewRecorder()
	h.Verify(rec, httptest.NewRequest(http.MethodPost, "/api/v1/shares/"+token+"/verify", bytes.NewBufferString(`{"password":"secret123"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("verify status=%d body=%s", rec.Code, rec.Body.String())
	}
	var verified struct {
		Data struct {
			MediaURL string `json:"media_url"`
			Asset    struct {
				ID string `json:"id"`
			} `json:"asset"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &verified); err != nil {
		t.Fatal(err)
	}
	if verified.Data.Asset.ID != assetID.String() || verified.Data.MediaURL == "" {
		t.Fatalf("verify response incomplete: %s", rec.Body.String())
	}

	// Signed media stream works.
	rec = httptest.NewRecorder()
	h.ServeMedia(rec, httptest.NewRequest(http.MethodGet, verified.Data.MediaURL, nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 5 {
		t.Fatalf("media status=%d len=%d", rec.Code, rec.Body.Len())
	}

	// Revoke the share, then it must resolve to 404.
	var shareRow model.Share
	if err := db.Where("token = ?", token).First(&shareRow).Error; err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	revokeReq := httptest.NewRequest(http.MethodDelete, "/api/v1/shares/"+shareRow.ID.String(), nil)
	revokeReq = revokeReq.WithContext(context.WithValue(revokeReq.Context(), middleware.UserIDContextKey, userID))
	h.Revoke(rec, revokeReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.GetPublic(rec, httptest.NewRequest(http.MethodGet, "/api/v1/shares/"+token, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("resolved revoked share: %d", rec.Code)
	}
}
