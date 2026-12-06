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

// S-14 回归：SSE 事件流只投递属于当前用户的事件。
// 覆盖「已登录用户 A 收到用户 B 的资产事件（含对象键）」这一跨租户读取路径。
func TestAssetEventsHandlerDoesNotLeakOtherUsersEvents(t *testing.T) {
	bus := NewAssetBus()
	handler := AssetEventsHandler{Bus: bus, UserIDFunc: func(*http.Request) (string, bool) { return "user-A", true }}
	server := httptest.NewServer(handler)
	defer server.Close()

	response, err := http.Get(server.URL)
	if err != nil { t.Fatal(err) }
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK { t.Fatalf("status=%d", response.StatusCode) }

	lines := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "data: ") { lines <- scanner.Text() }
		}
	}()

	// 持续交替发布「他人事件」与「本人事件」，保证订阅建立后两类都会被尝试投递。
	go func() {
		for i := 0; i < 120; i++ {
			bus.Publish(AssetUpdated{AssetID: "asset-of-B", OwnerID: "user-B", Status: "blocked", ThumbnailURL: "/api/v1/media/B/secret.jpg"})
			bus.Publish(AssetUpdated{AssetID: "asset-of-A", OwnerID: "user-A", Status: "active"})
			time.Sleep(5 * time.Millisecond)
		}
	}()

	gotOwn := false
	deadline := time.After(2 * time.Second)
	for {
		select {
		case line := <-lines:
			if strings.Contains(line, "asset-of-B") || strings.Contains(line, "user-B") || strings.Contains(line, "secret.jpg") {
				t.Fatalf("他人资产事件泄露给 user-A：%s", line)
			}
			if strings.Contains(line, "asset-of-A") { gotOwn = true }
		case <-deadline:
			if !gotOwn { t.Fatal("2s 内未收到本人事件，过滤条件过严（功能回归）") }
			return
		}
	}
}

// S-14 回归：缺少身份时 fail-closed，绝不退化为「订阅全站事件」。
func TestAssetEventsHandlerRejectsWithoutIdentity(t *testing.T) {
	bus := NewAssetBus()
	// 未注入 UserIDFunc（修复前的装配方式）必须拒绝。
	server := httptest.NewServer(AssetEventsHandler{Bus: bus})
	defer server.Close()
	response, err := http.Get(server.URL)
	if err != nil { t.Fatal(err) }
	defer response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized { t.Fatalf("未注入身份提取器时 status=%d，期望 401", response.StatusCode) }

	// 注入了但取不到有效身份（令牌缺失/无效）同样拒绝。
	server2 := httptest.NewServer(AssetEventsHandler{Bus: bus, UserIDFunc: func(*http.Request) (string, bool) { return "", false }})
	defer server2.Close()
	response2, err := http.Get(server2.URL)
	if err != nil { t.Fatal(err) }
	defer response2.Body.Close()
	if response2.StatusCode != http.StatusUnauthorized { t.Fatalf("身份无效时 status=%d，期望 401", response2.StatusCode) }
}

// S-14 回归：OwnerID 为空的事件不投递给任何订阅者，
// 但带 owner 的事件必须能被本人收到（确认过滤器不是「一律丢弃」）。
func TestAssetBusSubscribeForDropsOwnerlessEvents(t *testing.T) {
	bus := NewAssetBus()
	channel := bus.SubscribeFor(context.Background(), "user-A")

	go func() {
		for i := 0; i < 150; i++ {
			bus.Publish(AssetUpdated{AssetID: "ownerless", Status: "active"})
			time.Sleep(2 * time.Millisecond)
		}
	}()

	select {
	case ev := <-channel:
		t.Fatalf("无 owner 的事件被投递：%+v", ev)
	case <-time.After(400 * time.Millisecond):
	}

	bus.Publish(AssetUpdated{AssetID: "owned", OwnerID: "user-A", Status: "active"})
	select {
	case ev := <-channel:
		if ev.AssetID != "owned" { t.Fatalf("收到非预期事件：%+v", ev) }
	case <-time.After(time.Second):
		t.Fatal("本人事件未被投递")
	}
}

// S-14 回归：SubscribeFor("") 返回已关闭通道（fail-closed），
// 防止调用方把空主体误当成「订阅全部用户」。
func TestAssetBusSubscribeForEmptyOwnerIsClosed(t *testing.T) {
	bus := NewAssetBus()
	go func() {
		for i := 0; i < 50; i++ {
			bus.Publish(AssetUpdated{AssetID: "x", OwnerID: "y", Status: "active"})
			time.Sleep(2 * time.Millisecond)
		}
	}()
	channel := bus.SubscribeFor(context.Background(), "")
	select {
	case ev, ok := <-channel:
		if ok { t.Fatalf("空 owner 订阅竟收到事件：%+v", ev) }
	case <-time.After(300 * time.Millisecond):
		t.Fatal("空 owner 订阅通道未被关闭")
	}
}
