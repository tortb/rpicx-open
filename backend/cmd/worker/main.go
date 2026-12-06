package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/envload"
	"github.com/rpicx-open/backend/internal/events"
	"github.com/rpicx-open/backend/internal/handler"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/notification"
	"github.com/rpicx-open/backend/internal/project"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/rbac"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/urlban"
	"github.com/rpicx-open/backend/internal/worker"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	envload.LoadDotEnv(".env", ".env.dev")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return err
	}
	localRoot := getenv("LOCAL_STORAGE_ROOT", filepath.Join(os.TempDir(), "rpicx-open-objects"))
	engine, err := storage.NewLocalStorage(localRoot, "")
	if err != nil {
		return err
	}
	processor, err := worker.NewVipsImageProcessor(getenv("VIPS_BIN", "vips"), 15*time.Minute)
	if err != nil {
		return err
	}
	configKeyRaw := os.Getenv("CONFIG_ENCRYPTION_KEY")
	if configKeyRaw == "" {
		return errors.New("CONFIG_ENCRYPTION_KEY is required")
	}
	configKey, err := base64.StdEncoding.DecodeString(configKeyRaw)
	if err != nil {
		return err
	}
	configEncrypter, err := security.NewEncrypter(configKey)
	if err != nil {
		return err
	}
	storageFactory, err := storage.NewFactory(configEncrypter)
	if err != nil {
		return err
	}
	storageRouter, err := storage.NewRouter(storageFactory, storage.NewGORMConfigLoader(db))
	if err != nil {
		return err
	}
	imageWorker, err := worker.NewImageWorker(engine, processor, worker.NewGORMMediaMetadataStore(db))
	if err != nil {
		return err
	}
	imageTasks, err := worker.NewImageTaskHandler(imageWorker, worker.NewGORMAssetObjectLookup(db), storageRouter)
	if err != nil {
		return err
	}
	ffmpegTools, err := worker.NewFFmpegToolchain(getenv("FFPROBE_BIN", "ffprobe"), getenv("FFMPEG_BIN", "ffmpeg"), 15*time.Minute)
	if err != nil {
		return err
	}
	videoWorker, err := worker.NewVideoWorker(engine, ffmpegTools, worker.NewGORMMediaMetadataStore(db))
	if err != nil {
		return err
	}
	videoTasks, err := worker.NewVideoTaskHandler(videoWorker, worker.NewGORMAssetObjectLookup(db), storageRouter)
	if err != nil {
		return err
	}

	moderationConfigSvc, err := admin.NewModerationConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	rt, rtErr := moderationConfigSvc.Runtime(context.Background())
	providers := []moderation.Provider{}
	if rtErr == nil && rt.AccessKeyID != "" && rt.AccessKeySecret != "" {
		moderationProvider, providerErr := moderation.NewAliyunProvider(moderation.AliyunProviderConfig{
			AccessKeyID:     rt.AccessKeyID,
			AccessKeySecret: rt.AccessKeySecret,
			Region:          rt.Region,
			EndpointType:    rt.EndpointType,
			ImageService:    rt.ImageService,
			VideoService:    rt.VideoService,
			MaxFrames:       rt.MaxFrames,
			FrameInterval:   rt.FrameInterval,
			OfflineMode:     rt.OfflineMode,
			PollInterval:    rt.PollInterval,
			PollTimeout:     rt.PollTimeout,
			CallbackURL:     rt.CallbackURL,
			Seed:            rt.Seed,
		})
		if providerErr != nil {
			return providerErr
		}
		providers = append(providers, moderationProvider)
	} else {
		region := os.Getenv("MODERATION_REGION")
		accessKeyID := os.Getenv("MODERATION_ACCESS_KEY_ID")
		accessKeySecret := os.Getenv("MODERATION_ACCESS_KEY_SECRET")
		if accessKeyID != "" && accessKeySecret != "" {
			moderationProvider, providerErr := moderation.NewAliyunProvider(moderation.AliyunProviderConfig{
				AccessKeyID:     accessKeyID,
				AccessKeySecret: accessKeySecret,
				Region:          region,
			})
			if providerErr != nil {
				return providerErr
			}
			providers = append(providers, moderationProvider)
		}
	}
	if runtimePath, modelPath := os.Getenv("ONNX_RUNTIME_BIN"), os.Getenv("ONNX_MODEL_PATH"); runtimePath != "" || modelPath != "" {
		classifier, classifierErr := moderation.NewExternalONNXClassifier(runtimePath, modelPath, 30*time.Second)
		if classifierErr != nil {
			return classifierErr
		}
		localProvider, providerErr := moderation.NewLocalONNXProvider(classifier, 0.8)
		if providerErr != nil {
			return providerErr
		}
		providers = append(providers, localProvider)
	}
	var moderationWorker *worker.ModerationWorker
	var videoReviewWorker *worker.VideoReviewWorker
	var moderationSvc *moderation.Service
	if len(providers) == 0 {
		log.Printf("moderation disabled: no provider configured")
	} else {
		moderationSvc, err = moderation.NewService(providers, providers[0].Name())
		if err != nil {
			return err
		}
		banRedis := redis.NewClient(&redis.Options{Addr: getenv("REDIS_ADDR", "localhost:6379"), Password: os.Getenv("REDIS_PASSWORD"), DB: 0})
		defer banRedis.Close()
		urlBanService, banErr := urlban.NewService(db, urlban.RedisCache{Client: banRedis})
		if banErr != nil {
			log.Printf("warn: url ban service unavailable, moderation auto-ban disabled: %v", banErr)
		}
		moderationBlockSink := urlBanService.ModerationBlockSink(urlban.NewGORMAssetLookup(db))
		moderationFSM, err := service.NewModerationFSM(service.NewGORMModerationStore(db), moderationBlockSink)
		if err != nil {
			return err
		}
		moderationWorker, err = worker.NewModerationWorker(engine, moderationSvc, worker.NewGORMModerationAssetLookup(db), moderationFSM, storageRouter)
		if err != nil {
			return err
		}
		frameExtractor, err := worker.NewFFmpegFrameExtractor(ffmpegTools)
		if err != nil {
			return err
		}
		frameModerator, err := moderation.NewFrameModerator(frameExtractor, providers[0])
		if err != nil {
			return err
		}
		var ocrProvider moderation.OCRProvider
		if endpoint, token := os.Getenv("OCR_ENDPOINT"), os.Getenv("OCR_TOKEN"); endpoint != "" && token != "" {
			ocrProvider, err = moderation.NewHTTPTextOCR(endpoint, token, nil)
			if err != nil {
				return err
			}
		}
		var sensitiveMatcher *moderation.SensitiveMatcher
		if keywords := os.Getenv("OCR_SENSITIVE_KEYWORDS"); keywords != "" {
			sensitiveMatcher = moderation.NewSensitiveMatcher(strings.Split(keywords, ","))
		}
		videoReviewWorker, err = worker.NewVideoReviewWorker(engine, moderationSvc, frameModerator, worker.NewGORMModerationAssetLookup(db), moderationFSM, ocrProvider, sensitiveMatcher, 5, storageRouter)
		if err != nil {
			return err
		}
	}

	quotaLifecycle, err := worker.NewQuotaLifecycleWorker(db)
	if err != nil {
		return err
	}
	webhookLoader, err := service.NewWebhookConfigLoader(db, configEncrypter)
	if err != nil {
		return err
	}
	hooks, err := webhookLoader.Load(context.Background())
	if err != nil {
		return err
	}
	webhookDispatcher := service.NewWebhookDispatcher(service.NewWebhookSender(nil, 3, 100*time.Millisecond), hooks)
	_ = webhookDispatcher

	var notifAdapter *notification.Adapter
	if mailConfigSvc, mailErr := admin.NewMailConfigService(db, configEncrypter); mailErr == nil {
		if mailer, runtimeErr := mailConfigSvc.Runtime(context.Background()); runtimeErr == nil {
			if notifSvc, notifErr := notification.NewService(db, mailer, "rpicx-open"); notifErr == nil {
				notifAdapter = notification.NewAdapter(notifSvc, db)
			}
		}
	}
	var blockedCallbacks []func(ctx context.Context, assetID, fileName, reason string) error
	if notifAdapter != nil {
		blockedCallbacks = append(blockedCallbacks, notifAdapter.OnAssetBlocked)
	}
	if len(blockedCallbacks) > 0 {
		chain := func(ctx context.Context, assetID, fileName, reason string) error {
			for _, fn := range blockedCallbacks {
				if fn == nil {
					continue
				}
				if err := fn(ctx, assetID, fileName, reason); err != nil {
					return err
				}
			}
			return nil
		}
		if moderationWorker != nil {
			moderationWorker.SetOnAssetBlocked(chain)
		}
		if videoReviewWorker != nil {
			videoReviewWorker.SetOnAssetBlocked(chain)
		}
	}
	var videoReviewTasks *worker.VideoReviewTaskHandler
	if videoReviewWorker != nil {
		videoReviewTasks, err = worker.NewVideoReviewTaskHandler(videoReviewWorker)
		if err != nil {
			return err
		}
	}
	webhookTasks, err := queue.NewWebhookTaskHandler(webhookLoader.Load, service.NewWebhookSender(nil, 3, 100*time.Millisecond))
	if err != nil {
		return err
	}

	cfg := queue.Config{RedisAddr: getenv("REDIS_ADDR", "localhost:6379"), RedisPassword: os.Getenv("REDIS_PASSWORD"), QueueName: getenv("ASYNQ_QUEUE", "default"), VideoReviewQueueName: getenv("ASYNQ_VIDEO_REVIEW_QUEUE", "")}
	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: 0})
	defer redisClient.Close()
	assetLookup := worker.NewGORMAssetObjectLookup(db)
	publishStatus := func(ctx context.Context, assetID, status string) {
		event := events.AssetUpdated{AssetID: assetID, Status: status}
		if assetID != "" {
			var a model.Asset
			if dbErr := db.WithContext(ctx).Select("user_id").First(&a, "id = ?", assetID).Error; dbErr == nil {
				event.OwnerID = a.UserID.String()
			}
		}
		if status == "active" {
			if key, err := assetLookup.ObjectKey(ctx, assetID); err == nil {
				event.ThumbnailURL = "/api/v1/media/" + key + ".derived/thumb.jpg"
			}
		}
		_ = events.PublishAssetUpdated(ctx, redisClient, event)
	}
	publishBlockedIfNeeded := func(ctx context.Context, assetID string) {
		var asset model.Asset
		if err := db.WithContext(ctx).Where("id = ?", assetID).First(&asset).Error; err == nil && asset.ModerationStatus == "blocked" {
			publishStatus(ctx, assetID, "blocked")
		}
	}
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TaskImageProcess, func(ctx context.Context, task *asynq.Task) error {
		payload, err := queue.DecodeAssetPayload(task)
		if err != nil {
			return err
		}
		if err := imageTasks.Handle(ctx, payload); err != nil {
			return err
		}
		publishStatus(ctx, payload.AssetID, "active")
		return nil
	})
	mux.HandleFunc(queue.TaskVideoProcess, func(ctx context.Context, task *asynq.Task) error {
		payload, err := queue.DecodeAssetPayload(task)
		if err != nil {
			return err
		}
		if err := videoTasks.Handle(ctx, payload); err != nil {
			return err
		}
		publishStatus(ctx, payload.AssetID, "active")
		return nil
	})
	mux.HandleFunc(queue.TaskModeration, func(ctx context.Context, task *asynq.Task) error {
		if moderationWorker == nil {
			return nil
		}
		payload, err := queue.DecodeAssetPayload(task)
		if err != nil {
			return err
		}
		if err := moderationWorker.Process(ctx, payload); err != nil {
			return err
		}
		publishBlockedIfNeeded(ctx, payload.AssetID)
		return nil
	})
	mux.HandleFunc(queue.TaskVideoReview, func(ctx context.Context, task *asynq.Task) error {
		if videoReviewTasks == nil {
			return nil
		}
		payload, err := queue.DecodeAssetPayload(task)
		if err != nil {
			return err
		}
		if err := videoReviewTasks.Handle(ctx, payload); err != nil {
			return err
		}
		publishBlockedIfNeeded(ctx, payload.AssetID)
		return nil
	})
	mux.HandleFunc(queue.TaskWebhook, func(ctx context.Context, task *asynq.Task) error { return webhookTasks.Handle(ctx, task) })
	mux.HandleFunc(queue.TaskQuotaReset, func(ctx context.Context, task *asynq.Task) error { return quotaLifecycle.Reset(ctx) })

	trashCleanup, err := worker.NewTrashCleanupWorker(db, storageRouter)
	if err != nil {
		return err
	}
	mux.HandleFunc(queue.TaskTrashCleanup, func(ctx context.Context, _ *asynq.Task) error { return trashCleanup.Run(ctx) })

	logArchiveWorker, err := worker.NewLogArchiveWorker(db, storageRouter)
	if err != nil {
		return err
	}
	mux.HandleFunc(queue.TaskLogArchive, func(ctx context.Context, _ *asynq.Task) error { return logArchiveWorker.Run(ctx) })

	logExportQuery, err := handler.NewLogQueryHandler(db)
	if err != nil {
		return err
	}
	logExportRunner, err := handler.NewLogExportTaskHandler(db, logExportQuery)
	if err != nil {
		return err
	}
	if notifAdapter != nil {
		if notifMailer, mailErr := admin.NewMailConfigService(db, configEncrypter); mailErr == nil {
			if runtimeMailer, runtimeErr := notifMailer.Runtime(context.Background()); runtimeErr == nil {
				if notifSvc, notifErr := notification.NewService(db, runtimeMailer, "rpicx-open"); notifErr == nil {
					logExportRunner.SetNotifier(notifSvc)
				}
			}
		}
	}
	mux.HandleFunc(queue.TaskLogExportRun, func(ctx context.Context, task *asynq.Task) error {
		var payload struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(task.Payload(), &payload); err != nil {
			return fmt.Errorf("log export payload: %w", err)
		}
		return logExportRunner.RunTask(ctx, payload.TaskID)
	})
	mux.HandleFunc(queue.TaskLogExportCleanup, func(ctx context.Context, _ *asynq.Task) error {
		return logExportRunner.CleanupTasks(ctx)
	})

	projectService, err := project.NewService(db, storageRouter)
	if err != nil {
		return err
	}
	projectService.SetModerationService(moderationSvc)
	if auditLogger, auditErr := audit.NewLogger(db); auditErr == nil {
		if rbacService, rbacErr := rbac.NewService(db); rbacErr == nil {
			auditLogger.SetRoleResolver(func(_ context.Context, id uuid.UUID) (string, error) { return rbacService.Role(id) })
		}
	}
	projectModeration := worker.NewProjectModerationHandler(projectService, moderationSvc)
	mux.HandleFunc(queue.TaskProjectModeration, func(ctx context.Context, task *asynq.Task) error {
		return projectModeration.Handle(ctx, task.Payload())
	})

	asynqWorker, err := queue.NewWorker(cfg, mux)
	if err != nil {
		return err
	}
	scheduler := asynq.NewScheduler(asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB}, nil)
	if _, err := scheduler.Register("0 0 * * *", asynq.NewTask(queue.TaskQuotaReset, nil), asynq.Queue(cfg.QueueName)); err != nil {
		return err
	}
	if _, err := scheduler.Register("13 4 * * *", asynq.NewTask(queue.TaskTrashCleanup, nil), asynq.Queue(cfg.QueueName)); err != nil {
		return err
	}
	if _, err := scheduler.Register("*/10 * * * *", asynq.NewTask(queue.TaskLogExportCleanup, nil), asynq.Queue(cfg.QueueName)); err != nil {
		return err
	}
	if _, err := scheduler.Register("23 4 * * *", asynq.NewTask(queue.TaskLogArchive, nil), asynq.Queue(cfg.QueueName)); err != nil {
		return err
	}
	if err := scheduler.Start(); err != nil {
		return err
	}
	defer scheduler.Shutdown()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; asynqWorker.Shutdown() }()
	return asynqWorker.Run()
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
