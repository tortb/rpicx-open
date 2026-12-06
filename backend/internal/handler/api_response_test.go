package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestWriteAPIResponseUsesContract(t *testing.T) {
	w := httptest.NewRecorder()
	WriteAPIResponse(w, 200, 0, "ok", map[string]string{"id": "x"})
	var got APIResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Code != 0 || got.Message != "ok" {
		t.Fatalf("response=%+v", got)
	}
}
