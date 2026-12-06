package events

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAssetEventsHandlerStreamsUpdates(t *testing.T) {
	bus := NewAssetBus()
	handler := AssetEventsHandler{Bus: bus, UserIDFunc: func(*http.Request) (string, bool) { return "user-1", true }}
	server := httptest.NewServer(handler)
	defer server.Close()
	response, err := http.Get(server.URL)
	if err != nil { t.Fatal(err) }
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") { t.Fatalf("status=%d content-type=%q", response.StatusCode, response.Header.Get("Content-Type")) }
	result := make(chan string, 1)
	go func() { scanner := bufio.NewScanner(response.Body); for scanner.Scan() { if strings.HasPrefix(scanner.Text(), "data: ") { result <- scanner.Text(); return } } }()
	deadline := time.After(time.Second)
	for { select { case <-deadline: t.Fatal("event not streamed"); case data := <-result: if !strings.Contains(data, `"asset_id":"asset-1"`) { t.Fatalf("data=%s", data) }; return; default: bus.Publish(AssetUpdated{AssetID: "asset-1", OwnerID: "user-1", Status: "active"}); time.Sleep(10 * time.Millisecond) } }
}

func TestAssetBusSubscriptionCloses(t *testing.T) {
	bus := NewAssetBus(); ctx, cancel := context.WithCancel(context.Background()); channel := bus.Subscribe(ctx); cancel(); select { case _, ok := <-channel: if ok { t.Fatal("event channel remained open") }; case <-time.After(time.Second): t.Fatal("subscription did not close") }
}
