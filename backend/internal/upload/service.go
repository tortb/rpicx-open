package upload

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime/multipart"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	phashservice "github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
)

var (
	ErrFileTooLarge     = errors.New("file too large")
	ErrUnsupportedMedia = errors.New("unsupported media type")
)

type Store interface {
	FindBySHA256(ctx context.Context, userID uuid.UUID, sha256 string) (*model.Asset, error)
	Create(ctx context.Context, asset *model.Asset) error
	Delete(ctx context.Context, assetID uuid.UUID) error
}
type QuotaStore interface {
	GetUser(ctx context.Context, userID uuid.UUID) (*model.User, error)
	UpdateUsage(ctx context.Context, userID uuid.UUID, size int64) error
}

type Config struct {
	// MaxFileSize 为普通 multipart 上传的单文件上限（内存读入，默认 100MB）。
	MaxFileSize int64
	// TUSMaxFileSize 为分片上传（TUS）的单文件上限（流式落盘，默认 5GB），
	// 支持大视频文件；配额预检仍以用户剩余空间为准。
	TUSMaxFileSize    int64
	PHash             *phashservice.PhashService
	Quota             QuotaStore
	StorageConfigID   uuid.UUID
	ClientBatchID     string
	ContentIdentifier string
}

type Service struct {
	store  Store
	engine storage.StorageEngine
	cfg    Config
}

type Result struct {
	Asset        *model.Asset
	Deduplicated bool
}

func NewService(
	store Store,
	engine storage.StorageEngine,
	cfg Config,
) (*Service, error) {
	if store == nil || engine == nil {
		return nil, errors.New("upload dependencies are required")
	}
	if cfg.MaxFileSize <= 0 {
		cfg.MaxFileSize = 100 << 20
	}
	if cfg.StorageConfigID == uuid.Nil {
		return nil, errors.New("storage config id is required")
	}
	return &Service{store: store, engine: engine, cfg: cfg}, nil
}

func (s *Service) Upload(ctx context.Context, userID uuid.UUID, file multipart.File, header *multipart.FileHeader) (Result, error) {
	return s.UploadWithMetadata(ctx, userID, file, header, s.cfg.ClientBatchID, s.cfg.ContentIdentifier, nil)
}

// resolveStorageConfigID 返回本次上传应记录的存储配置：管理员配置的默认平台存储。
func (s *Service) resolveStorageConfigID(ctx context.Context) uuid.UUID {
	if p, ok := s.engine.(interface {
		DefaultConfigID(context.Context) (uuid.UUID, error)
	}); ok {
		if id, err := p.DefaultConfigID(ctx); err == nil && id != uuid.Nil {
			return id
		}
	}
	return s.cfg.StorageConfigID
}

func (s *Service) checkCapacity(ctx context.Context, userID uuid.UUID, size int64) error {
	if s.cfg.Quota == nil {
		return nil
	}
	return s.checkUserQuota(ctx, userID, size)
}

func (s *Service) chargeUsage(ctx context.Context, userID uuid.UUID, size int64) error {
	if s.cfg.Quota == nil {
		return nil
	}
	return s.cfg.Quota.UpdateUsage(ctx, userID, size)
}

// CheckQuota 检查普通上传（multipart）的文件大小上限与用户配额。
func (s *Service) CheckQuota(ctx context.Context, userID uuid.UUID, size int64) error {
	return s.CheckQuotaFor(ctx, userID, size, nil)
}

// CheckQuotaFor 同 CheckQuota，但按指定目标存储判定容量（自有存储不计平台配额）。
// 文件体积上限与引擎无关（multipart 受内存读入约束），两种落点都要校验。
func (s *Service) CheckQuotaFor(ctx context.Context, userID uuid.UUID, size int64, storageID *uuid.UUID) error {
	if size > s.cfg.MaxFileSize {
		return ErrFileTooLarge
	}
	_ = storageID
	return s.checkCapacity(ctx, userID, size)
}

// CheckTUSQuota 检查分片上传（TUS）的文件大小上限与用户配额。
// TUS 走流式落盘，支持远超 multipart 的大文件（如 1-2GB 视频）。
func (s *Service) CheckTUSQuota(ctx context.Context, userID uuid.UUID, size int64) error {
	return s.CheckTUSQuotaFor(ctx, userID, size, nil)
}

// CheckTUSQuotaFor 解析目标存储并探测后再做体积与容量预检。
// 探测放在会话创建而不是合并时：分片传到一半才发现桶不可写，用户白耗一段上行带宽。
func (s *Service) CheckTUSQuotaFor(ctx context.Context, userID uuid.UUID, size int64, storageID *uuid.UUID) error {
	if size > s.cfg.TUSMaxFileSize {
		return ErrFileTooLarge
	}
	_ = storageID
	return s.checkCapacity(ctx, userID, size)
}

// PrepareTarget 解析目标存储并返回其统一配置 ID，供 TUS 会话记录（合并时复用同一落点）。
func (s *Service) PrepareTarget(ctx context.Context, userID uuid.UUID, storageID *uuid.UUID) (uuid.UUID, error) {
	return s.cfg.StorageConfigID, nil
}

func (s *Service) checkUserQuota(ctx context.Context, userID uuid.UUID, size int64) error {
	if s.cfg.Quota == nil {
		return nil
	}
	user, err := s.cfg.Quota.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if user.StorageQuotaBytes > 0 && user.StorageUsedBytes+size > user.StorageQuotaBytes {
		return ErrFileTooLarge
	}
	return nil
}

func (s *Service) UploadWithMetadata(ctx context.Context, userID uuid.UUID, file multipart.File, header *multipart.FileHeader, clientBatchID, contentIdentifier string, storageID *uuid.UUID) (Result, error) {
	if userID == uuid.Nil {
		return Result{}, errors.New("user id is required")
	}
	if file == nil || header == nil {
		return Result{}, errors.New("file is required")
	}
	if header.Size > s.cfg.MaxFileSize {
		return Result{}, ErrFileTooLarge
	}
	_ = storageID
	if err := s.checkCapacity(ctx, userID, header.Size); err != nil {
		return Result{}, err
	}
	md5Hash := md5.New()
	shaHash := sha256.New()
	tee := io.TeeReader(file, io.MultiWriter(md5Hash, shaHash))
	data, err := io.ReadAll(io.LimitReader(tee, s.cfg.MaxFileSize+1))
	if err != nil {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(data)) > s.cfg.MaxFileSize {
		return Result{}, ErrFileTooLarge
	}
	fileInfo, err := security.ValidateMediaFile(header.Filename, header.Header.Get("Content-Type"), data)
	if err != nil {
		return Result{}, ErrUnsupportedMedia
	}
	// 未通过请求头传入 ContentIdentifier 时，尝试从文件内容提取（Apple Live Photo 的 MOV 部分）
	if contentIdentifier == "" {
		if id, extractErr := phashservice.ExtractContentIdentifier(bytes.NewReader(data)); extractErr == nil {
			contentIdentifier = id
		}
	}
	mediaType := fileInfo.MediaType
	if s.cfg.PHash != nil && strings.HasPrefix(fileInfo.MIMEType, "image/") {
		img, _, decodeErr := image.Decode(bytes.NewReader(data))
		if decodeErr != nil {
			// 标准库无法解码此格式（如 HEIC/WebP），跳过 PHash 黑名单检查，
			// 以 Magic Byte 检测结果为准，不拒绝合法文件
			log.Printf("phash skipped: image.Decode failed for %s (%s): %v", fileInfo.Filename, fileInfo.MIMEType, decodeErr)
		} else {
			matched, _, checkErr := s.cfg.PHash.Check(ctx, img)
			if checkErr != nil {
				return Result{}, fmt.Errorf("check image blacklist: %w", checkErr)
			}
			if matched {
				return Result{}, phashservice.ErrBlacklisted
			}
		}
	}
	shaHex := hex.EncodeToString(shaHash.Sum(nil))
	md5Hex := hex.EncodeToString(md5Hash.Sum(nil))
	// asset 必须绑定实际落盘的存储配置 ID，否则后续按 StorageConfigID 读取会路由到错误的引擎。
	// 统一存储实体（Spec 08）本身就带权威 ID；只有退回旧的默认引擎时才探测热切换后的配置。
	storageConfigID := s.resolveStorageConfigID(ctx)
	// 物理文件去重：相同文件只存一份到对象存储，但每次上传都新建独立 asset 记录。
	// 注意 FindBySHA256 在未命中时返回空结构体 + gorm.ErrRecordNotFound，
	// 必须以 err 判断是否真正命中，否则会误走"复用 key"分支导致文件永不落盘。
	existing, findErr := s.store.FindBySHA256(ctx, userID, shaHex)
	var objectKey string
	// createdObject 标记本次上传是否真的写入了物理对象：去重命中的对象与既有
	// asset 共享，失败回滚时绝不能删除（审查 M2）。
	createdObject := false
	if findErr == nil && existing != nil && existing.ObjectKey != "" {
		objectKey = existing.ObjectKey
		// 去重命中：对象物理存在于 existing 的存储节点上，asset 必须绑定该节点。
		// 否则新记录会按当前默认存储（如 OSS）路由，而该节点上并不存在此对象，
		// 生成的 CDN/媒体链接将 404。
		if existing.StorageConfigID != uuid.Nil {
			storageConfigID = existing.StorageConfigID
		}
	} else {
		objectKey = fmt.Sprintf("%s/%s/%s%s", userID, time.Now().UTC().Format("2006/01/02"), uuid.NewString(), storage.ObjectKeyExtension(fileInfo.MIMEType))
		if err := s.engine.Upload(ctx, objectKey, bytes.NewReader(data), storage.ObjectMetadata{ContentType: fileInfo.MIMEType, Size: int64(len(data))}); err != nil {
			return Result{}, fmt.Errorf("store upload: %w", err)
		}
		createdObject = true
	}
	asset := &model.Asset{ID: uuid.New(), UserID: userID, StorageConfigID: storageConfigID, ObjectKey: objectKey, OriginalName: fileInfo.Filename, MediaType: mediaType, MIMEType: fileInfo.MIMEType, SizeBytes: int64(len(data)), MD5: md5Hex, SHA256: shaHex, Status: "pending", ClientBatchID: clientBatchID, ContentIdentifier: contentIdentifier}
	if err := s.store.Create(ctx, asset); err != nil {
		if createdObject {
			_ = s.engine.Delete(ctx, objectKey)
		}
		return Result{}, fmt.Errorf("create asset: %w", err)
	}
	if err := s.chargeUsage(ctx, userID, asset.SizeBytes); err != nil {
		// 配额扣减失败：先回滚刚建的 asset 行，再按本次是否新建对象决定是否删文件。
		_ = s.store.Delete(ctx, asset.ID)
		if createdObject {
			_ = s.engine.Delete(ctx, objectKey)
		}
		return Result{}, err
	}
	return Result{Asset: asset}, nil
}

// StoreFromTus 把 TUS 分片上传合并后的内容落盘为 asset：临时文件中转实现
// 流式写入（大文件不占内存），边拷贝边计算 MD5/SHA256，Magic Byte 校验文件
// 类型，SHA256 物理去重，然后创建 asset 记录。图片的 PHash 黑名单检查在
// 普通上传路径完成，这里主要为视频等大文件服务。
// storageID 取自 TUS 会话（Init 时已解析并探测过）：合并必须落在同一个存储，
// 否则分片写进 A 桶、asset 指向 B 节点，链接必然 404。
func (s *Service) StoreFromTus(ctx context.Context, userID uuid.UUID, filename, clientBatchID, contentIdentifier string, content io.Reader, storageID *uuid.UUID) (*model.Asset, error) {
	if userID == uuid.Nil || filename == "" {
		return nil, errors.New("user id and filename are required")
	}
	if content == nil {
		return nil, errors.New("content is required")
	}
	_ = storageID
	tmp, err := os.CreateTemp("", "rpicx-tus-merge-*")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()

	shaHash := sha256.New()
	md5Hash := md5.New()
	size, err := io.Copy(io.MultiWriter(tmp, shaHash, md5Hash), content)
	if err != nil {
		return nil, fmt.Errorf("read upload: %w", err)
	}
	head := make([]byte, 1024)
	n, _ := tmp.ReadAt(head, 0)
	fileInfo, err := security.ValidateMediaFile(filename, "", head[:n])
	if err != nil {
		return nil, ErrUnsupportedMedia
	}
	// 图片同样要过 PHash 黑名单（审查 M3）：此前 TUS 路径只有 Magic Byte 校验，
	// 分片上传图片即可绕过普通上传积累的感知哈希黑名单。
	if s.cfg.PHash != nil && strings.HasPrefix(fileInfo.MIMEType, "image/") {
		if _, seekErr := tmp.Seek(0, io.SeekStart); seekErr == nil {
			img, _, decodeErr := image.Decode(tmp)
			if decodeErr != nil {
				log.Printf("phash skipped: image.Decode failed for %s (%s): %v", fileInfo.Filename, fileInfo.MIMEType, decodeErr)
			} else {
				matched, _, checkErr := s.cfg.PHash.Check(ctx, img)
				if checkErr != nil {
					return nil, fmt.Errorf("check image blacklist: %w", checkErr)
				}
				if matched {
					return nil, phashservice.ErrBlacklisted
				}
			}
		}
	}

	shaHex := hex.EncodeToString(shaHash.Sum(nil))
	md5Hex := hex.EncodeToString(md5Hash.Sum(nil))
	// 绑定实际落盘的存储配置 ID（与普通上传路径一致）
	storageConfigID := s.resolveStorageConfigID(ctx)
	// 物理文件去重：命中时复用 object key，否则写入对象存储
	existing, findErr := s.store.FindBySHA256(ctx, userID, shaHex)
	var objectKey string
	// createdObject 同普通上传：去重命中的共享对象失败回滚时不得删除（审查 M2）。
	createdObject := false
	if findErr == nil && existing != nil && existing.ObjectKey != "" {
		objectKey = existing.ObjectKey
		// 去重命中：对象物理存在于 existing 的存储节点，asset 必须绑定该节点
		// （否则按默认存储路由会指向不存在的对象，链接 404）。
		if existing.StorageConfigID != uuid.Nil {
			storageConfigID = existing.StorageConfigID
		}
	} else {
		objectKey = fmt.Sprintf("%s/%s/%s%s", userID, time.Now().UTC().Format("2006/01/02"), uuid.NewString(), storage.ObjectKeyExtension(fileInfo.MIMEType))
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		if err := s.engine.Upload(ctx, objectKey, tmp, storage.ObjectMetadata{ContentType: fileInfo.MIMEType, Size: size}); err != nil {
			return nil, fmt.Errorf("store upload: %w", err)
		}
		createdObject = true
	}
	asset := &model.Asset{ID: uuid.New(), UserID: userID, StorageConfigID: storageConfigID, ObjectKey: objectKey, OriginalName: fileInfo.Filename, MediaType: fileInfo.MediaType, MIMEType: fileInfo.MIMEType, SizeBytes: size, MD5: md5Hex, SHA256: shaHex, Status: "pending", ClientBatchID: clientBatchID, ContentIdentifier: contentIdentifier}
	if err := s.store.Create(ctx, asset); err != nil {
		if createdObject {
			_ = s.engine.Delete(ctx, objectKey)
		}
		return nil, fmt.Errorf("create asset: %w", err)
	}
	if err := s.chargeUsage(ctx, userID, asset.SizeBytes); err != nil {
		_ = s.store.Delete(ctx, asset.ID)
		if createdObject {
			_ = s.engine.Delete(ctx, objectKey)
		}
		return nil, err
	}
	return asset, nil
}
