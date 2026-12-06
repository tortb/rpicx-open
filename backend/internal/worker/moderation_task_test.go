package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/service"
)

type moderationLookup struct{ err error }

func (m moderationLookup) ObjectKeyAndMIME(context.Context, string) (string, string, error) {
	return "", "", m.err
}
func TestModerationWorkerRequiresDependencies(t *testing.T) {
	if _, err := NewModerationWorker(nil, nil, nil, nil); err == nil {
		t.Fatal("expected dependency error")
	}
}
func TestModerationWorkerPropagatesAssetLookupError(t *testing.T) {
	lookupErr := errors.New("asset missing")
	provider, _ := moderation.NewService([]moderation.Provider{fakeModerationProvider{}}, "fake")
	fsm, _ := service.NewModerationFSM(&fsmModerationStore{})
	worker, err := NewModerationWorker(&imageStorage{}, provider, moderationLookup{err: lookupErr}, fsm)
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Process(context.Background(), queue.AssetPayload{AssetID: "id"}); !errors.Is(err, lookupErr) {
		t.Fatalf("err=%v", err)
	}
}
