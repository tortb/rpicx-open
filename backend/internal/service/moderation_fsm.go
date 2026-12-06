package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// 取值统一定义在 security 包（与 0007 的 CHECK 约束一致），这里只做别名。
const (
	ModerationApproved = security.ModerationApproved
	ModerationPending  = security.ModerationPending
	ModerationBlocked  = security.ModerationBlocked
)

var ErrIllegalModerationTransition = errors.New("illegal moderation transition")

type ModerationStore interface {
	GetStatus(ctx context.Context, assetID uuid.UUID) (string, error)
	SetStatus(ctx context.Context, assetID uuid.UUID, status string) error
	AddAudit(ctx context.Context, audit *model.ModerationAudit) error
}
// BlockSink 审核判定违规后的联动动作（Spec 17-1）：把内容写入统一的封禁表 url_bans，
// 使「审核违规」与「管理员手动封禁」成为同一套事实。由 main/worker 注入 urlban.Service。
// 只有真实发生 pending/approved → blocked 的转移才会调用它；blocked 是终态，
// 因此审核服务商重复回调同一结果时不会重复封禁（幂等）。
type BlockSink func(ctx context.Context, assetID uuid.UUID, provider, reason string) error

type ModerationFSM struct {
	store     ModerationStore
	blockSink BlockSink
}

func NewModerationFSM(store ModerationStore, blockSink ...BlockSink) (*ModerationFSM, error) {
	if store == nil {
		return nil, errors.New("moderation store is required")
	}
	f := &ModerationFSM{store: store}
	if len(blockSink) > 0 {
		f.blockSink = blockSink[0]
	}
	return f, nil
}
func (f *ModerationFSM) Transition(ctx context.Context, assetID uuid.UUID, to, provider, reason string) error {
	if assetID == uuid.Nil {
		return ErrIllegalModerationTransition
	}
	from, err := f.store.GetStatus(ctx, assetID)
	if err != nil {
		return err
	}
	if !allowedModerationTransition(from, to) {
		return fmt.Errorf("%w: %s -> %s", ErrIllegalModerationTransition, from, to)
	}
	if err := f.store.SetStatus(ctx, assetID, to); err != nil {
		return err
	}
	if to == ModerationBlocked && f.blockSink != nil {
		if err := f.blockSink(ctx, assetID, provider, reason); err != nil {
			return fmt.Errorf("封禁违规内容失败: %w", err)
		}
	}
	return f.store.AddAudit(ctx, &model.ModerationAudit{ID: uuid.New(), AssetID: assetID, FromStatus: from, ToStatus: to, Provider: provider, Reason: reason, CreatedAt: time.Now()})
}
func allowedModerationTransition(from, to string) bool {
	switch from {
	case ModerationPending:
		return to == ModerationApproved || to == ModerationPending || to == ModerationBlocked
	case ModerationApproved:
		return to == ModerationPending || to == ModerationBlocked
	case ModerationBlocked:
		return false
	default:
		return false
	}
}
