package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/rpicx-open/backend/internal/queue"
)

type videoLookup struct {
	key string
	err error
}

func (l videoLookup) ObjectKey(context.Context, string) (string, error) { return l.key, l.err }
func TestVideoTaskHandlerRequiresObjectKey(t *testing.T) {
	handler, err := NewVideoTaskHandler(nil, videoLookup{})
	if err == nil || handler != nil {
		t.Fatalf("handler=%v err=%v", handler, err)
	}
}
func TestVideoTaskHandlerPropagatesLookupError(t *testing.T) {
	lookupErr := errors.New("missing asset")
	videoWorker, _ := NewVideoWorker(&videoStorage{}, fakeVideoTools{}, &videoMetadataStore{})
	handler, err := NewVideoTaskHandler(videoWorker, videoLookup{err: lookupErr})
	if err != nil {
		t.Fatal(err)
	}
	if err := handler.Handle(context.Background(), queue.AssetPayload{AssetID: "id"}); !errors.Is(err, lookupErr) {
		t.Fatalf("err=%v", err)
	}
}
