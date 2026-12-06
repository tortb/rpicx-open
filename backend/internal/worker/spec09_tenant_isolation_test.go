package worker

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/storage"
)

// recordingEngine 只实现 Download：记录「哪个 engine 被用来下载哪个 key」后立即失败，
// 让 Process 在第一步返回，从而只验证 engine 选择是否正确，不牵入 vips/ffmpeg 等外部依赖。
type recordingEngine struct {
	storage.StorageEngine
	name  string
	mu    *sync.Mutex
	calls *[]string
}

func (e recordingEngine) Download(_ context.Context, key string) (io.ReadCloser, error) {
	e.mu.Lock()
	*e.calls = append(*e.calls, e.name+"|"+key)
	e.mu.Unlock()
	return nil, errors.New("stop after download")
}

type nilImageProcessor struct {
	ImageProcessor
}

type nilMediaMetadataStore struct {
	MediaMetadataStore
}

// pairLookup 同时实现 AssetObjectLookup 与 AssetStorageLookup，
// 把 assetID 映射到「它自己的 key + 它自己的 storage 配置」。
type pairLookup struct {
	byAsset map[string]struct {
		key      string
		configID uuid.UUID
	}
}

func (l pairLookup) ObjectKey(_ context.Context, assetID string) (string, error) {
	row, ok := l.byAsset[assetID]
	if !ok {
		return "", errors.New("asset not found")
	}
	return row.key, nil
}

func (l pairLookup) ObjectStorage(_ context.Context, assetID string) (string, uuid.UUID, error) {
	row, ok := l.byAsset[assetID]
	if !ok {
		return "", uuid.Nil, errors.New("asset not found")
	}
	return row.key, row.configID, nil
}

type mapResolver struct {
	engines map[uuid.UUID]storage.StorageEngine
}

func (r mapResolver) Engine(_ context.Context, id uuid.UUID) (storage.StorageEngine, error) {
	engine, ok := r.engines[id]
	if !ok {
		return nil, errors.New("no engine for config")
	}
	return engine, nil
}

// H1 回归：并发处理图像任务时，每个任务必须只使用「该资产自己的」存储引擎。
// 原实现把解析出的 engine 写进单例 worker.storage 再 defer 归还，
// asynq 并发度 10 会让任务 A 在用户 B 的桶上读对象（跨租户读写）。
func TestImageTaskHandlerDoesNotCrossTenantsUnderConcurrency(t *testing.T) {
	var mu sync.Mutex
	var calls []string

	configA, configB := uuid.New(), uuid.New()
	engineA := recordingEngine{name: "bucket-A", mu: &mu, calls: &calls}
	engineB := recordingEngine{name: "bucket-B", mu: &mu, calls: &calls}

	assetsA := uuid.NewString()
	assetsB := uuid.NewString()
	keyA := "userA/2026-10-02/a.jpg"
	keyB := "userB/2026-10-02/b.jpg"

	lookup := pairLookup{byAsset: map[string]struct {
		key      string
		configID uuid.UUID
	}{
		assetsA: {key: keyA, configID: configA},
		assetsB: {key: keyB, configID: configB},
	}}
	resolver := mapResolver{engines: map[uuid.UUID]storage.StorageEngine{configA: engineA, configB: engineB}}

	base, err := NewImageWorker(engineA, nilImageProcessor{}, nilMediaMetadataStore{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewImageTaskHandler(base, lookup, resolver)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 60; i++ {
		for _, id := range []string{assetsA, assetsB} {
			wg.Add(1)
			go func(assetID string) {
				defer wg.Done()
				// Download 一定失败（fake 引擎刻意返回 error），这里不关心返回值，只关心 engine 归属。
				_ = handler.Handle(context.Background(), queue.AssetPayload{AssetID: assetID})
			}(id)
		}
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 120 {
		t.Fatalf("期望 120 次下载调用，实际 %d", len(calls))
	}
	for _, call := range calls {
		switch call {
		case "bucket-A|" + keyA, "bucket-B|" + keyB:
			continue
		default:
			t.Fatalf("跨租户对象访问：engine 与 key 不匹配 → %s", call)
		}
	}
}

// H1 回归：单例 worker 上预设的 storage 不得被任务改写，
// 本任务必须改用「该资产解析出的」engine 去读对象。
func TestImageTaskHandlerLeavesSingletonStorageUntouched(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	sentinel := recordingEngine{name: "sentinel", mu: &mu, calls: &calls}
	base, err := NewImageWorker(sentinel, nilImageProcessor{}, nilMediaMetadataStore{})
	if err != nil {
		t.Fatal(err)
	}
	configA := uuid.New()
	other := recordingEngine{name: "other", mu: &mu, calls: &calls}
	lookup := pairLookup{byAsset: map[string]struct {
		key      string
		configID uuid.UUID
	}{"asset-1": {key: "k1", configID: configA}}}
	handler, err := NewImageTaskHandler(base, lookup, mapResolver{
		engines: map[uuid.UUID]storage.StorageEngine{configA: other},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = handler.Handle(context.Background(), queue.AssetPayload{AssetID: "asset-1"})
	// 唯一一次下载必须落在解析出的 other 引擎上，而不是单例预置的 sentinel ——
	// 说明 engine 是按任务选取的，不再通过写单例字段传递。
	if len(calls) != 1 || calls[0] != "other|k1" {
		t.Fatalf("未按资产自身存储解析引擎，实际调用：%v", calls)
	}
}
