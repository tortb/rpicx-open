package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Spec 17-1：审核状态机只在真实转入 blocked 时联动封禁，重复回调不重复处置。

// sinkRecorder 记录 BlockSink 的调用次数与最后一次入参。
type sinkRecorder struct {
	calls  int
	asset  uuid.UUID
	source string
	reason string
	err    error
}

func (r *sinkRecorder) sink(ctx context.Context, assetID uuid.UUID, provider, reason string) error {
	r.calls++
	r.asset = assetID
	r.source = provider
	r.reason = reason
	return r.err
}

func TestBlockSinkFiresOnlyOnBlockedTransition(t *testing.T) {
	ctx := context.Background()
	assetID := uuid.New()
	store := &fsmStore{status: ModerationPending}
	rec := &sinkRecorder{}
	fsm, err := NewModerationFSM(store, rec.sink)
	if err != nil {
		t.Fatal(err)
	}

	// 通过/待审不涉及封禁联动。
	if err := fsm.Transition(ctx, assetID, ModerationPending, "aliyun-callback", "review"); err != nil {
		t.Fatal(err)
	}
	if err := fsm.Transition(ctx, assetID, ModerationApproved, "aliyun-callback", "pass"); err != nil {
		t.Fatal(err)
	}
	if rec.calls != 0 {
		t.Fatalf("放行/待审不应触发封禁，calls=%d", rec.calls)
	}

	// 违规：转入 blocked 并带上服务商与原因。
	if err := fsm.Transition(ctx, assetID, ModerationBlocked, "aliyun-callback", "porn:0.98"); err != nil {
		t.Fatal(err)
	}
	if rec.calls != 1 || rec.asset != assetID || rec.source != "aliyun-callback" || rec.reason != "porn:0.98" {
		t.Fatalf("违规应联动封禁一次，rec=%+v", rec)
	}

	// blocked 是终态：同一结果重复回调被状态机拒绝，不会再触发封禁。
	dupErr := fsm.Transition(ctx, assetID, ModerationBlocked, "aliyun-callback", "porn:0.98")
	if !errors.Is(dupErr, ErrIllegalModerationTransition) {
		t.Fatalf("重复违规回调应被判为非法转移，err=%v", dupErr)
	}
	if rec.calls != 1 {
		t.Fatalf("重复回调不应二次封禁，calls=%d", rec.calls)
	}
}

func TestBlockSinkErrorPropagates(t *testing.T) {
	store := &fsmStore{status: ModerationPending}
	rec := &sinkRecorder{err: errors.New("封禁写入失败")}
	fsm, err := NewModerationFSM(store, rec.sink)
	if err != nil {
		t.Fatal(err)
	}
	if err := fsm.Transition(context.Background(), uuid.New(), ModerationBlocked, "worker", "illegal"); err == nil {
		t.Fatalf("封禁失败必须上抛，否则违规内容会被静默放行")
	}
}

func TestNilBlockSinkKeepsLegacyBehaviour(t *testing.T) {
	store := &fsmStore{status: ModerationPending}
	fsm, err := NewModerationFSM(store)
	if err != nil {
		t.Fatal(err)
	}
	if err := fsm.Transition(context.Background(), uuid.New(), ModerationBlocked, "admin", "policy"); err != nil {
		t.Fatalf("未注入联动时只改状态，err=%v", err)
	}
	if store.status != ModerationBlocked {
		t.Fatalf("状态应已更新，实际 %s", store.status)
	}
}
