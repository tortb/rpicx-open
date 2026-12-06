package events

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
)

type AssetUpdated struct {
	AssetID      string `json:"asset_id"`
	OwnerID      string `json:"owner_id"` // S-14 修复：必须填入资产所有者 ID，handler 侧据此过滤
	Status       string `json:"status"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
}

type AssetBus struct {
	mu     sync.RWMutex
	nextID int
	subs   map[int]chan AssetUpdated
}

func NewAssetBus() *AssetBus { return &AssetBus{subs: make(map[int]chan AssetUpdated)} }

func (b *AssetBus) Publish(event AssetUpdated) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

// Subscribe 向全局 channel 订阅（内部使用，不对外暴露给 handler）。
func (b *AssetBus) Subscribe(ctx context.Context) <-chan AssetUpdated {
	return b.subscribe(ctx, "")
}

// SubscribeFor 向指定 ownerID 订阅：只投递 OwnerID 匹配的事件。
// S-14 修复：防止任意已登录用户通过 SSE 收到全站资产事件。
// OwnerID 为空的事件（旧进程发出）被丢弃，不投递给任何订阅者。
func (b *AssetBus) SubscribeFor(ctx context.Context, ownerID string) <-chan AssetUpdated {
	if ownerID == "" {
		// fail-closed：缺少 owner 信息时不投递任何事件。
		ch := make(chan AssetUpdated)
		close(ch)
		return ch
	}
	return b.subscribe(ctx, ownerID)
}

func (b *AssetBus) subscribe(ctx context.Context, ownerID string) <-chan AssetUpdated {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	raw := make(chan AssetUpdated, 8)
	b.subs[id] = raw
	b.mu.Unlock()

	out := make(chan AssetUpdated, 8)
	go func() {
		defer func() {
			b.mu.Lock()
			delete(b.subs, id)
			close(raw)
			b.mu.Unlock()
			close(out)
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-raw:
				if !ok {
					return
				}
				// 过滤：只投递属于该 owner 的事件。
				if ownerID == "" || ev.OwnerID == ownerID {
					select {
					case out <- ev:
					default:
					}
				}
			}
		}
	}()
	return out
}

// UserIDExtractor 从 HTTP 请求中取出当前用户 ID 的函数，由路由装配层注入，
// 使 events 包无需 import middleware 包。
type UserIDExtractor func(*http.Request) (string, bool)

type AssetEventsHandler struct {
	Bus         *AssetBus
	UserIDFunc  UserIDExtractor // S-14：必须注入，否则 handler 拒绝所有请求
}

func (h AssetEventsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Bus == nil {
		http.Error(w, "event bus unavailable", http.StatusServiceUnavailable)
		return
	}
	// S-14：获取当前用户 ID，无有效 ID 时 fail-closed。
	if h.UserIDFunc == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	userID, ok := h.UserIDFunc(r)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	flusher, ok2 := w.(http.Flusher)
	if !ok2 {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()
	// SubscribeFor 只向本 handler 推送属于该用户的事件。
	for event := range h.Bus.SubscribeFor(r.Context(), userID) {
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}
		_, _ = w.Write([]byte("event: asset.updated\ndata: " + string(data) + "\n\n"))
		flusher.Flush()
	}
}

var ErrEventBusUnavailable = errors.New("event bus unavailable")
