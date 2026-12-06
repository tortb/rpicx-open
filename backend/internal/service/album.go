package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

var (
	ErrAlbumNotFound = errors.New("album not found")
	ErrNotOwner      = errors.New("only album owner can perform this action")
)

type AlbumService struct {
	db *gorm.DB
}

func NewAlbumService(db *gorm.DB) (*AlbumService, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &AlbumService{db: db}, nil
}

func (s *AlbumService) Create(ctx context.Context, userID uuid.UUID, name, description string) (*model.Album, error) {
	if name == "" {
		return nil, errors.New("album name is required")
	}
	a := model.Album{ID: uuid.New(), UserID: userID, Name: name, Description: description}
	if err := s.db.WithContext(ctx).Create(&a).Error; err != nil {
		return nil, fmt.Errorf("create album: %w", err)
	}
	return &a, nil
}

func (s *AlbumService) Update(ctx context.Context, albumID, userID uuid.UUID, name, description *string, isPublic *bool) (*model.Album, error) {
	var a model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", albumID).First(&a).Error; err != nil {
		return nil, ErrAlbumNotFound
	}
	if a.UserID != userID {
		return nil, ErrNotOwner
	}
	updates := map[string]any{}
	if name != nil {
		updates["name"] = *name
	}
	if description != nil {
		updates["description"] = *description
	}
	if isPublic != nil {
		updates["is_public"] = *isPublic
	}
	if len(updates) > 0 {
		if err := s.db.WithContext(ctx).Model(&a).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	return &a, nil
}

func (s *AlbumService) Delete(ctx context.Context, albumID, userID uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", albumID, userID).Delete(&model.Album{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAlbumNotFound
	}
	return nil
}

func (s *AlbumService) Get(ctx context.Context, albumID, userID uuid.UUID) (*model.Album, error) {
	var a model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", albumID).First(&a).Error; err != nil {
		return nil, ErrAlbumNotFound
	}
	if a.UserID != userID && !a.IsPublic {
		var count int64
		if err := s.db.WithContext(ctx).Model(&model.AlbumCollaborator{}).Where("album_id = ? AND user_id = ?", albumID, userID).Count(&count).Error; err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, ErrAlbumNotFound
		}
	}
	return &a, nil
}

func (s *AlbumService) List(ctx context.Context, userID uuid.UUID, cursor string, limit int) ([]model.Album, string, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	q := s.db.WithContext(ctx).Where("user_id = ? AND deleted_at IS NULL", userID).Order("created_at DESC").Limit(limit + 1)
	if cursor != "" {
		cursorID, err := uuid.Parse(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("invalid cursor: %w", err)
		}
		q = q.Where("created_at < (SELECT created_at FROM albums WHERE id = ?)", cursorID)
	}
	var albums []model.Album
	if err := q.Find(&albums).Error; err != nil {
		return nil, "", err
	}
	var nextCursor string
	if len(albums) > limit {
		nextCursor = albums[limit-1].ID.String()
		albums = albums[:limit]
	}
	return albums, nextCursor, nil
}

func (s *AlbumService) AddAssets(ctx context.Context, albumID, userID uuid.UUID, assetIDs []uuid.UUID) error {
	var a model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", albumID, userID).First(&a).Error; err != nil {
		return ErrAlbumNotFound
	}
	if len(assetIDs) == 0 {
		return nil
	}
	// Verify all assets belong to the user before adding
	var ownedCount int64
	if err := s.db.WithContext(ctx).Model(&model.Asset{}).Where("id IN ? AND user_id = ? AND deleted_at IS NULL", assetIDs, userID).Count(&ownedCount).Error; err != nil {
		return err
	}
	if int(ownedCount) != len(assetIDs) {
		return errors.New("some assets not found or not owned by you")
	}
	entries := make([]model.AlbumAsset, len(assetIDs))
	for i, aid := range assetIDs {
		entries[i] = model.AlbumAsset{AlbumID: albumID, AssetID: aid, SortOrder: i}
	}
	return s.db.WithContext(ctx).Create(&entries).Error
}

func (s *AlbumService) RemoveAssets(ctx context.Context, albumID, userID uuid.UUID, assetIDs []uuid.UUID) error {
	var a model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", albumID, userID).First(&a).Error; err != nil {
		return ErrAlbumNotFound
	}
	return s.db.WithContext(ctx).Where("album_id = ? AND asset_id IN ?", albumID, assetIDs).Delete(&model.AlbumAsset{}).Error
}

func (s *AlbumService) ListAssets(ctx context.Context, albumID, userID uuid.UUID, cursor string, limit int) ([]model.Asset, string, error) {
	// Verify access: owner, collaborator, or public album
	var album model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", albumID).First(&album).Error; err != nil {
		return nil, "", ErrAlbumNotFound
	}
	if album.UserID != userID && !album.IsPublic {
		var count int64
		if err := s.db.WithContext(ctx).Model(&model.AlbumCollaborator{}).Where("album_id = ? AND user_id = ?", albumID, userID).Count(&count).Error; err != nil {
			return nil, "", err
		}
		if count == 0 {
			return nil, "", ErrAlbumNotFound
		}
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	var assets []model.Asset
	q := s.db.WithContext(ctx).
		Joins("JOIN album_assets ON album_assets.asset_id = assets.id").
		Where("album_assets.album_id = ? AND assets.deleted_at IS NULL", albumID).
		Order("album_assets.sort_order ASC").Limit(limit + 1)
	if album.UserID != userID {
		// 非 owner（协作者或公开访问）只看审核通过的资产：
		// 待审/封禁内容不应通过相册共享泄漏给他人（审查 L8）。
		q = q.Where("assets.moderation_status = ?", security.ModerationApproved)
	}
	if err := q.Find(&assets).Error; err != nil {
		return nil, "", err
	}
	// cursor pagination ignored for now; albums typically are small
	return assets, "", nil
}

func (s *AlbumService) AddCollaborator(ctx context.Context, albumID, ownerID, collabUserID uuid.UUID, role string) error {
	var a model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", albumID, ownerID).First(&a).Error; err != nil {
		return ErrAlbumNotFound
	}
	c := model.AlbumCollaborator{AlbumID: albumID, UserID: collabUserID, Role: role}
	return s.db.WithContext(ctx).Create(&c).Error
}

func (s *AlbumService) RemoveCollaborator(ctx context.Context, albumID, ownerID, collabUserID uuid.UUID) error {
	var album model.Album
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", albumID, ownerID).First(&album).Error; err != nil {
		return ErrAlbumNotFound
	}
	res := s.db.WithContext(ctx).Where("album_id = ? AND user_id = ?", albumID, collabUserID).Delete(&model.AlbumCollaborator{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("collaborator not found")
	}
	return nil
}
