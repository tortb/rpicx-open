package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/envload"
	"github.com/rpicx-open/backend/internal/events"
	"github.com/rpicx-open/backend/internal/handler"
	"github.com/rpicx-open/backend/internal/lifecycle"
	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/notification"
	"github.com/rpicx-open/backend/internal/oauth"
	"github.com/rpicx-open/backend/internal/project"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/rbac"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/siteinfo"
	"github.com/rpicx-open/backend/internal/sms"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/token"
	"github.com/rpicx-open/backend/internal/upload"
	"github.com/rpicx-open/backend/internal/urlban"
	"github.com/rpicx-open/backend/internal/waf"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	envload.LoadDotEnv(".env", ".env.dev")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	databaseURL := requiredEnv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return err
	}

	redisClient := redis.NewClient(&redis.Options{Addr: getenv("REDIS_ADDR", "localhost:6379"), Password: os.Getenv("REDIS_PASSWORD"), DB: 0})
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return err
	}
	defer redisClient.Close()

	urlBanService, err := urlban.NewService(db, urlBanRedisCache{client: redisClient})
	if err != nil {
		return err
	}
	handler.SetBlockedPageConfig(getenv("BLOCKED_APPEAL_CONTACT", ""))
	webhookQueue, queueErr := queue.NewClient(queue.Config{RedisAddr: getenv("REDIS_ADDR", "localhost:6379"), RedisPassword: os.Getenv("REDIS_PASSWORD"), QueueName: getenv("ASYNQ_QUEUE", "default")})
	var enqueueWebhook func(context.Context, service.WebhookEvent) error
	var enqueueAssetProcess handler.AssetEnqueuer
	var moderationEnabled func(ctx context.Context, mediaType string) bool
	var moderationMode = func(ctx context.Context, mediaType string) string {
		if enqueueAssetProcess == nil {
			return handler.ModerationModeManual
		}
		if moderationEnabled != nil && moderationEnabled(ctx, mediaType) {
			return handler.ModerationModeMachine
		}
		return handler.ModerationModeManual
	}
	if queueErr == nil {
		enqueueWebhook = func(ctx context.Context, event service.WebhookEvent) error {
			_, err := webhookQueue.EnqueueWebhook(ctx, event, 0)
			return err
		}
		enqueueAssetProcess = func(ctx context.Context, assetID, userID, mediaType string) error {
			task := queue.TaskImageProcess
			if mediaType == "video" {
				task = queue.TaskVideoProcess
			}
			if _, err := webhookQueue.EnqueueAsset(ctx, task, queue.AssetPayload{AssetID: assetID, UserID: userID}, 0); err != nil {
				return err
			}
			if moderationEnabled != nil && moderationEnabled(ctx, mediaType) {
				if mediaType == "video" {
					_, err := webhookQueue.EnqueueAsset(ctx, queue.TaskVideoReview, queue.AssetPayload{AssetID: assetID, UserID: userID}, 0)
					return err
				}
				_, err := webhookQueue.EnqueueAsset(ctx, queue.TaskModeration, queue.AssetPayload{AssetID: assetID, UserID: userID}, 0)
				return err
			}
			return nil
		}
	}

	localRoot := getenv("LOCAL_STORAGE_ROOT", filepath.Join(os.TempDir(), "rpicx-open-objects"))
	publicBaseURL := getenv("PUBLIC_ASSET_BASE_URL", "http://localhost:8080/media")
	engine, err := storage.NewLocalStorage(localRoot, publicBaseURL)
	if err != nil {
		return err
	}
	storageConfigID, err := ensureLocalStorageConfig(db, localRoot)
	if err != nil {
		return err
	}

	privatePEM, err := os.ReadFile(requiredEnv("JWT_PRIVATE_KEY_FILE"))
	if err != nil {
		return fmt.Errorf("read JWT private key: %w", err)
	}
	publicPEM, err := os.ReadFile(requiredEnv("JWT_PUBLIC_KEY_FILE"))
	if err != nil {
		return fmt.Errorf("read JWT public key: %w", err)
	}
	privateKey, publicKey, err := auth.ParseRS256Keys(privatePEM, publicPEM)
	if err != nil {
		return err
	}
	rawMFAKey := requiredEnv("MFA_ENCRYPTION_KEY")
	parsedMFAKey, err := base64.StdEncoding.DecodeString(rawMFAKey)
	if err != nil {
		return fmt.Errorf("decode MFA_ENCRYPTION_KEY: %w", err)
	}
	mfaEncrypter, err := security.NewEncrypter(parsedMFAKey)
	if err != nil {
		return fmt.Errorf("MFA_ENCRYPTION_KEY: %w", err)
	}
	issuer := getenv("JWT_ISSUER", "rpicx-open")
	authService, err := auth.NewService(auth.NewGORMStore(db), auth.Config{
		PrivateKey: privateKey, PublicKey: publicKey, Issuer: issuer, MFAEncrypter: mfaEncrypter,
		AccessTTL:            getenvDuration("AUTH_ACCESS_TOKEN_TTL", 10*time.Minute),
		RefreshTTL:           getenvDuration("AUTH_REFRESH_TOKEN_TTL", 30*24*time.Hour),
		RefreshGrace:         time.Duration(getenvInt("AUTH_REFRESH_GRACE_SECONDS", 10)) * time.Second,
		CookieSameSite:       getenv("AUTH_COOKIE_SAMESITE", "strict"),
		ForceSecureCookies:   getenvBool("AUTH_COOKIE_FORCE_SECURE", false),
		RequireSecureCookies: getenv("ENVIRONMENT", "") == "production" && !getenvBool("AUTH_COOKIE_ALLOW_INSECURE", false),
		CSRFSecret:           []byte(os.Getenv("AUTH_CSRF_SECRET")),
	})
	if err != nil {
		return err
	}
	tokenService, err := token.NewService(token.NewGORMStore(db))
	if err != nil {
		return err
	}
	mfaService, err := auth.NewMFAService(auth.NewGORMStore(db), mfaEncrypter)
	if err != nil {
		return err
	}
	// 审查 L4：TOTP 验证码重放抑制（同一时间步只允许成功使用一次）。
	totpReplayGuard := middleware.NewRedisTOTPReplayGuard(redisClient)
	authService.SetTOTPReplayGuard(totpReplayGuard)
	mfaService.SetTOTPReplayGuard(totpReplayGuard)
	sessionService, err := auth.NewSessionService(auth.NewGORMStore(db))
	if err != nil {
		return err
	}
	sessionHandler := handler.NewSessionHandler(sessionService)
	phashStore := service.NewGORMPhashStore(db)
	phashService, err := service.NewPhashService(phashStore, 8)
	if err != nil {
		return err
	}
	albumService, err := service.NewAlbumService(db)
	if err != nil {
		return err
	}
	albumHandler := handler.NewAlbumHandler(albumService)
	timelineHandler := handler.NewTimelineHandler(db)
	geoHandler := handler.NewGeoHandler(db)
	meHandler, err := handler.NewMeHandler(db)
	if err != nil {
		return err
	}
	dynamicEngine, err := storage.NewSwitchableEngine(engine)
	if err != nil {
		return err
	}
	assetBus := events.NewAssetBus()
	lifecycle.Supervise("asset-events-bridge", ctx, 5*time.Second, func() {
		events.BridgeAssetUpdated(ctx, redisClient, assetBus)
	})
	var mediaHandler *handler.MediaHandler
	var shareHandler *handler.ShareHandler
	assetsHandler := handler.NewAssetsHandler(db, enqueueWebhook)
	assetExportHandler := handler.NewAssetExportHandler(db)
	gormStore := upload.NewGORMStore(db)
	uploadService, err := upload.NewService(gormStore, dynamicEngine, upload.Config{
		StorageConfigID: storageConfigID,
		PHash:           phashService,
		Quota:           upload.NewGORMQuotaStore(db),
		MaxFileSize:     int64(getenvInt("MAX_FILE_SIZE", 100<<20)),
		TUSMaxFileSize:  int64(getenvInt("TUS_MAX_FILE_SIZE", 5<<30)),
	})
	if err != nil {
		return err
	}
	appleLivePhotoSvc, err := service.NewAppleLivePhotoService(gormStore)
	if err != nil {
		return err
	}
	motionPhotoSvc, _ := service.NewAndroidMotionPhotoService(engine, gormStore)
	tusState, err := upload.NewRedisTusStateStore(redisClient, "rpicx-open:tus:")
	if err != nil {
		return err
	}
	tusChunks, err := upload.NewFileTusChunkStore(getenv("TUS_CHUNK_ROOT", filepath.Join(os.TempDir(), "rpicx-open-tus")))
	if err != nil {
		return err
	}
	tusService, err := upload.NewTusService(tusState, tusChunks)
	if err != nil {
		return err
	}
	tusHandler := handler.NewTusHandler(tusService, uploadService)
	tusHandler.SetAssetEnqueuer(enqueueAssetProcess)
	tusHandler.SetModerationMode(moderationMode)
	tusHandler.SetLivePhotoPairer(func(ctx context.Context, userID uuid.UUID, batchID string) error {
		_, pairErr := appleLivePhotoSvc.Pair(ctx, userID, batchID)
		return pairErr
	})
	tusHandler.SetWebhook(enqueueWebhook)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			lifecycle.Recover("tus-chunk-cleanup", func() {
				if n, cErr := tusChunks.CleanupOlderThan(25 * time.Hour); cErr == nil && n > 0 {
					log.Printf("tus cleanup: removed %d stale chunk files", n)
				}
			})
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	oauthStates, err := oauth.NewRedisStateStore(redisClient, "rpicx-open:oauth:state:", 10*time.Minute)
	if err != nil {
		return err
	}
	var githubProvider oauth.Provider
	var githubCallback oauth.CallbackProvider
	if githubID, githubSecret, githubRedirect := os.Getenv("GITHUB_CLIENT_ID"), os.Getenv("GITHUB_CLIENT_SECRET"), os.Getenv("GITHUB_REDIRECT_URL"); githubID != "" && githubSecret != "" && githubRedirect != "" {
		provider, providerErr := oauth.NewGitHubProvider(oauth.GitHubConfig{ClientID: githubID, ClientSecret: githubSecret, RedirectURL: githubRedirect})
		if providerErr != nil {
			return providerErr
		}
		adapter := oauth.GithubAdapter{Provider: provider}
		githubProvider, githubCallback = adapter, adapter
	}
	var googleProvider oauth.Provider
	var googleCallback oauth.CallbackProvider
	if googleID, googleSecret, googleRedirect := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), os.Getenv("GOOGLE_REDIRECT_URL"); googleID != "" && googleSecret != "" && googleRedirect != "" {
		provider, providerErr := oauth.NewGoogleProvider(oauth.GoogleConfig{ClientID: googleID, ClientSecret: googleSecret, RedirectURL: googleRedirect})
		if providerErr != nil {
			return providerErr
		}
		adapter := oauth.GoogleAdapter{Provider: provider}
		googleProvider, googleCallback = adapter, adapter
	}
	var featureConfigService *admin.FeatureConfigService
	oauthRuntime := oauth.NewRuntime()
	oauthHandler := oauth.NewOAuthHandler(githubProvider, githubCallback, googleProvider, googleCallback, oauthStates, oauth.NewGORMAccountLinkStore(db), authService)
	oauthHandler.SetRuntime(oauthRuntime)
	oauthHandler.SetPhoneAvailability(func(ctx context.Context) bool {
		return featureConfigService != nil && featureConfigService.Available(ctx, "auth.sms")
	})
	oauthChallenges, err := oauth.NewRedisMFAChallengeStore(redisClient, "rpicx-open:mfa:challenge:")
	if err != nil {
		return err
	}
	oauthHandler.SetChallengeStore(oauthChallenges)
	oauthLinkIntents, err := oauth.NewRedisLinkIntentStore(redisClient, "rpicx-open:oauth:link:", 10*time.Minute)
	if err != nil {
		return err
	}
	oauthHandler.SetLinkIntents(oauthLinkIntents)
	oauthPending, err := oauth.NewRedisPendingIdentityStore(redisClient, "rpicx-open:oauth:pending:", 15*time.Minute)
	if err != nil {
		return err
	}
	oauthHandler.SetPendingIdentities(oauthPending)
	oauthTickets, err := oauth.NewRedisLoginTicketStore(redisClient, "rpicx-open:oauth:ticket:", 2*time.Minute)
	if err != nil {
		return err
	}
	oauthHandler.SetLoginTickets(oauthTickets)
	oauthHandler.FrontendBaseURL = getenv("FRONTEND_BASE_URL", "http://localhost:3000")

	var systemConfigHandler *handler.SystemConfigHandler
	var moderationAdminHandler *handler.ModerationAdminHandler
	var moderationConfigHandler *handler.ModerationConfigHandler
	var moderationCallbackHandler *handler.ModerationCallbackHandler
	var mediaBaseHandler *handler.MediaBaseHandler
	var webhookConfigHandler *handler.WebhookConfigHandler
	var storageRouter *storage.Router
	var mediaProxyHandler *handler.MediaProxyHandler
	rbacService, err := rbac.NewService(db)
	if err != nil {
		return err
	}
	if err := rbacService.EnsureDefaultUserPermissions(ctx); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/system-configs", func(w http.ResponseWriter, r *http.Request) {
		if systemConfigHandler == nil {
			http.Error(w, "system config unavailable", http.StatusServiceUnavailable)
			return
		}
		systemConfigHandler.PublicList(w, r)
	})
	mux.HandleFunc("GET /api/v1/system-configs/media-base", func(w http.ResponseWriter, r *http.Request) {
		if mediaBaseHandler == nil {
			http.Error(w, "media base unavailable", http.StatusServiceUnavailable)
			return
		}
		mediaBaseHandler.ServeHTTP(w, r)
	})
	moderationAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if moderationAdminHandler == nil {
			http.Error(w, "moderation unavailable", http.StatusServiceUnavailable)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/moderation") && r.Method == http.MethodGet {
			middleware.RequirePermission(rbacService, "moderation", "read", http.HandlerFunc(moderationAdminHandler.List)).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/v1/admin/moderation/stats" && r.Method == http.MethodGet {
			middleware.RequirePermission(rbacService, "moderation", "read", http.HandlerFunc(moderationAdminHandler.Stats)).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/moderation/") && r.Method == http.MethodGet {
			middleware.RequirePermission(rbacService, "moderation", "read", http.HandlerFunc(moderationAdminHandler.Preview)).ServeHTTP(w, r)
			return
		}
		middleware.RequirePermission(rbacService, "moderation", "write", http.HandlerFunc(moderationAdminHandler.Transition)).ServeHTTP(w, r)
	})))
	mux.Handle("GET /api/v1/admin/moderation", moderationAdmin)
	mux.Handle("GET /api/v1/admin/moderation/stats", moderationAdmin)
	mux.Handle("GET /api/v1/admin/moderation/{id}", moderationAdmin)
	mux.Handle("POST /api/v1/admin/moderation/{id}", moderationAdmin)
	moderationConfigAuth := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if moderationConfigHandler == nil {
			http.Error(w, "moderation config unavailable", http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodGet {
			middleware.RequirePermission(rbacService, "moderation", "read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/test") {
					moderationConfigHandler.Test(w, r)
				} else {
					moderationConfigHandler.List(w, r)
				}
			})).ServeHTTP(w, r)
			return
		}
		middleware.RequirePermission(rbacService, "moderation", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost:
				if strings.HasSuffix(r.URL.Path, "/test") {
					moderationConfigHandler.Test(w, r)
				} else {
					moderationConfigHandler.Save(w, r)
				}
			case http.MethodDelete:
				moderationConfigHandler.Delete(w, r)
			}
		})).ServeHTTP(w, r)
	})))
	mux.Handle("GET /api/v1/admin/moderation-configs", moderationConfigAuth)
	mux.Handle("POST /api/v1/admin/moderation-configs", moderationConfigAuth)
	mux.Handle("DELETE /api/v1/admin/moderation-configs/{id}", moderationConfigAuth)
	mux.Handle("POST /api/v1/admin/moderation-configs/{id}/test", moderationConfigAuth)
	mux.Handle("POST /api/v1/moderation/callback", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if moderationCallbackHandler == nil {
			http.Error(w, "moderation callback unavailable", http.StatusServiceUnavailable)
			return
		}
		moderationCallbackHandler.Handle(w, r)
	}))
	mux.Handle("/media/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mediaProxyHandler == nil {
			http.NotFound(w, r)
			return
		}
		mediaProxyHandler.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	loginThrottle := middleware.NewRedisLoginThrottle(redisClient,
		getenvInt("LOGIN_THROTTLE_MAX_FAILURES", 5),
		getenvDuration("LOGIN_THROTTLE_LOCKOUT", 15*time.Minute))
	authHandler := handler.NewAuthHandlerWithThrottle(authService, loginThrottle)
	authHandler.SetMFAChallengeStore(oauthChallenges)

	var securityNotifier *notification.Service
	var mailConfigService *admin.MailConfigService
	var mailConfigHandler *handler.MailConfigHandler
	var authEmailHandler *handler.AuthEmailHandler
	var passwordResetHandler *handler.PasswordResetHandler
	var phoneAuthHandler *handler.PhoneAuthHandler
	emailVerifyRate := middleware.NewRateLimiter(redisClient, 5, time.Minute).Named("email-code-verify")
	emailVerifyKey := emailVerifyRate.Middleware(func(r *http.Request) string {
		return "ip:" + security.ClientIP(r)
	})
	authAttemptRate := middleware.NewRateLimiter(redisClient, 20, time.Minute).Named("auth-attempt")
	authAttemptKey := authAttemptRate.Middleware(func(r *http.Request) string {
		return "ip:" + security.ClientIP(r) + ":" + r.URL.Path
	})
	csrfOrigins := strings.Fields(getenv("CSRF_ALLOWED_ORIGINS", ""))
	if len(csrfOrigins) == 0 {
		csrfOrigins = strings.Fields(getenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000"))
	}
	csrfGuard := func(next http.Handler) http.Handler {
		return middleware.CookieCSRFGuard(csrfOrigins, authService.VerifyCSRFTokenForRequest, next)
	}
	mux.Handle("POST /api/v1/auth/refresh", authAttemptKey(csrfGuard(http.HandlerFunc(authHandler.Refresh))))
	mux.Handle("POST /api/v1/auth/logout", authAttemptKey(csrfGuard(http.HandlerFunc(authHandler.Logout))))
	mux.Handle("POST /api/v1/auth/legacy-migrate", authAttemptKey(middleware.OriginGuard(csrfOrigins, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !getenvBool("AUTH_LEGACY_MIGRATION_ENABLED", true) {
			http.Error(w, "legacy migration is closed", http.StatusGone)
			return
		}
		if until := strings.TrimSpace(os.Getenv("AUTH_LEGACY_MIGRATION_UNTIL")); until != "" {
			deadline, err := time.Parse(time.RFC3339, until)
			if err != nil {
				log.Printf("AUTH_LEGACY_MIGRATION_UNTIL=%q is not RFC3339; treating as closed: %v", until, err)
				http.Error(w, "legacy migration is closed", http.StatusGone)
				return
			}
			if time.Now().After(deadline) {
				http.Error(w, "legacy migration is closed", http.StatusGone)
				return
			}
		}
		authHandler.LegacyMigrate(w, r)
	}))))
	mux.Handle("POST /api/v1/auth/mfa/verify", authAttemptKey(http.HandlerFunc(authHandler.VerifyMFA)))
	mux.HandleFunc("GET /api/v1/auth/oauth/github", oauthHandler.BeginGitHub)
	mux.HandleFunc("GET /api/v1/auth/oauth/github/callback", oauthHandler.CallbackGitHub)
	mux.HandleFunc("GET /api/v1/auth/oauth/google", oauthHandler.BeginGoogle)
	mux.HandleFunc("GET /api/v1/auth/oauth/google/callback", oauthHandler.CallbackGoogle)
	mux.HandleFunc("GET /api/v1/auth/oauth/wechat", oauthHandler.BeginWeChat)
	mux.HandleFunc("GET /api/v1/auth/oauth/wechat/callback", oauthHandler.CallbackWeChat)
	mux.HandleFunc("GET /api/v1/auth/oauth/qq", oauthHandler.BeginQQ)
	mux.HandleFunc("GET /api/v1/auth/oauth/qq/callback", oauthHandler.CallbackQQ)
	mux.HandleFunc("GET /api/v1/auth/oauth/status", oauthHandler.StatusHTTP)
	mux.HandleFunc("GET /api/v1/auth/methods", oauthHandler.Methods)
	mux.Handle("GET /api/v1/auth/oauth/{provider}/link", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, http.HandlerFunc(oauthHandler.BeginLink)))
	mux.Handle("POST /api/v1/auth/oauth/mfa/verify", authAttemptKey(http.HandlerFunc(oauthHandler.VerifyMFA)))
	mux.Handle("POST /api/v1/auth/oauth/complete", authAttemptKey(http.HandlerFunc(oauthHandler.CompleteRegistration)))
	mux.Handle("POST /api/v1/auth/oauth/exchange", authAttemptKey(http.HandlerFunc(oauthHandler.Exchange)))
	mux.Handle("GET /api/v1/auth/oauth/identities", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, http.HandlerFunc(oauthHandler.LinkedIdentities)))
	mux.Handle("POST /api/v1/auth/oauth/identities/unlink", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, http.HandlerFunc(oauthHandler.UnlinkIdentity)))

	mux.Handle("POST /api/v1/auth/register", authAttemptKey(http.HandlerFunc(authHandler.Register)))
	mux.Handle("POST /api/v1/auth/phone-code/send", authAttemptKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if phoneAuthHandler == nil {
			http.Error(w, "phone auth unavailable", http.StatusServiceUnavailable)
			return
		}
		phoneAuthHandler.SendCode(w, r)
	})))
	mux.Handle("POST /api/v1/auth/login/phone-code", authAttemptKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if phoneAuthHandler == nil {
			http.Error(w, "phone auth unavailable", http.StatusServiceUnavailable)
			return
		}
		phoneAuthHandler.Login(w, r)
	})))
	mux.Handle("POST /api/v1/auth/phone-bind/email-code/send", authAttemptKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if phoneAuthHandler == nil {
			http.Error(w, "phone auth unavailable", http.StatusServiceUnavailable)
			return
		}
		phoneAuthHandler.SendBindEmailCode(w, r)
	})))
	mux.Handle("POST /api/v1/auth/login", authAttemptKey(http.HandlerFunc(authHandler.Login)))
	mux.HandleFunc("POST /api/v1/auth/email-code/send", func(w http.ResponseWriter, r *http.Request) {
		if authEmailHandler == nil {
			http.Error(w, "email auth unavailable", http.StatusServiceUnavailable)
			return
		}
		authEmailHandler.SendCode(w, r)
	})
	mux.Handle("POST /api/v1/auth/email-code/verify", emailVerifyKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authEmailHandler == nil {
			http.Error(w, "email auth unavailable", http.StatusServiceUnavailable)
			return
		}
		authEmailHandler.Verify(w, r)
	})))
	mux.Handle("POST /api/v1/auth/login/email-code", authAttemptKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authEmailHandler == nil {
			http.Error(w, "email auth unavailable", http.StatusServiceUnavailable)
			return
		}
		authEmailHandler.LoginWithCode(w, r)
	})))
	mux.HandleFunc("POST /api/v1/auth/password/forgot", func(w http.ResponseWriter, r *http.Request) {
		if passwordResetHandler == nil {
			http.Error(w, "password reset unavailable", http.StatusServiceUnavailable)
			return
		}
		passwordResetHandler.Forgot(w, r)
	})
	mux.HandleFunc("POST /api/v1/auth/email-code/send-password", func(w http.ResponseWriter, r *http.Request) {
		if authEmailHandler == nil {
			http.Error(w, "email auth unavailable", http.StatusServiceUnavailable)
			return
		}
		authEmailHandler.SendPasswordCode(w, r)
	})
	mux.Handle("POST /api/v1/auth/password/reset", authAttemptKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if passwordResetHandler == nil {
			http.Error(w, "password reset unavailable", http.StatusServiceUnavailable)
			return
		}
		passwordResetHandler.Reset(w, r)
	})))

	uploadQuota := middleware.QuotaGuard(upload.NewGORMQuotaStore(db), 100<<20)
	uploadRate := middleware.NewRateLimiter(redisClient, int64(getenvInt("UPLOAD_RATE_LIMIT", 30)), time.Minute).Named("upload")
	uploadKey := uploadRate.Middleware(func(r *http.Request) string {
		if userID, ok := middleware.UserID(r); ok {
			return "user:" + userID.String()
		}
		return "ip:" + security.ClientIP(r)
	})

	// 个人 API Token（Authorization: Bearer <PKCS#8 Base64>，兼容旧 rpx_...）只能走这三类入口：
	// 上传（upload scope）、浏览（read）、删除（delete）。改密、会话、Token 管理
	// 等账号级操作仍只认浏览器 JWT，令牌无法越权到这些路径。
	// 上传入口分离：浏览器 Web 会话用 JWT（必须带允许来源），直连 API 必须用
	// 个人 API Token。API Token 路径已在 RequireJWTOrAPIToken 中完成 scope 校验。
	uploadWebOnly := func(next http.Handler) http.Handler {
		return middleware.RequireWebRequestForJWT(csrfOrigins, next)
	}
	apiTokenScope := func(r *http.Request) (string, bool) {
		path := r.URL.Path
		switch {
		case path == "/api/v1/upload", path == "/api/v1/upload/tus", strings.HasPrefix(path, "/api/v1/upload/tus/"):
			return token.ScopeUpload, true
		case r.Method == http.MethodGet && (path == "/api/v1/assets/search" || path == "/api/v1/trash" ||
			path == "/api/v1/timeline" || path == "/api/v1/me/quota" || path == "/api/v1/me" ||
			strings.HasPrefix(path, "/api/v1/assets/") || strings.HasPrefix(path, "/api/v1/media/")):
			return token.ScopeRead, true
		case r.Method == http.MethodDelete && (path == "/api/v1/trash" || strings.HasPrefix(path, "/api/v1/assets/")):
			return token.ScopeDelete, true
		}
		return "", false
	}
	protectedRoutes := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/password/change":
			authHandler.ChangePassword(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/setup":
			handler.NewMFAHandler(mfaService).Setup(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/enable":
			handler.NewMFAHandler(mfaService).Enable(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/disable":
			handler.NewMFAHandler(mfaService).Disable(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/recovery":
			handler.NewMFAHandler(mfaService).Recovery(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/status":
			handler.NewMFAHandler(mfaService).Status(w, r)
		case r.URL.Path == "/api/v1/auth/2fa/recovery-codes":
			handler.NewMFAHandler(mfaService).RegenerateRecoveryCodes(w, r)
		case r.URL.Path == "/api/v1/sessions":
			sessionHandler.List(w, r)
		case r.URL.Path == "/api/v1/sessions/revoke-all":
			// 精确分发：先于通配前缀匹配，否则会被 Revoke 当成 sessionID 解析而 405（审查 M7）。
			sessionHandler.RevokeAll(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v1/sessions/"):
			sessionHandler.Revoke(w, r)
		case r.URL.Path == "/api/v1/upload":
			uploadHandler := handler.NewUploadHandler(uploadService, engine, publicBaseURL, enqueueWebhook)
			uploadHandler.SetAssetEnqueuer(enqueueAssetProcess)
			uploadHandler.SetModerationMode(moderationMode)
			uploadHandler.SetStorageResolver(storageRouter)
			uploadHandler.SetLivePhotoPairer(func(ctx context.Context, userID uuid.UUID, batchID string) error {
				_, pairErr := appleLivePhotoSvc.Pair(ctx, userID, batchID)
				return pairErr
			})
			uploadHandler.SetMotionPhotoSplitter(func(ctx context.Context, asset *model.Asset) error {
				if motionPhotoSvc == nil {
					return nil
				}
				reader, err := engine.Download(ctx, asset.ObjectKey)
				if err != nil {
					return err
				}
				data, readErr := io.ReadAll(io.LimitReader(reader, 260<<20))
				_ = reader.Close()
				if readErr != nil {
					return readErr
				}
				liveAsset, motionAsset, splitErr := motionPhotoSvc.ExtractAndStore(ctx, asset.UserID, asset.StorageConfigID, asset.OriginalName, data)
				if splitErr != nil {
					return nil
				}
				_ = db.WithContext(ctx).Delete(&model.Asset{}, "id = ?", asset.ID).Error
				if uploadService != nil && motionAsset.SizeBytes > 0 {
					_ = upload.NewGORMQuotaStore(db).UpdateUsage(ctx, asset.UserID, motionAsset.SizeBytes)
				}
				if enqueueAssetProcess != nil {
					_ = enqueueAssetProcess(ctx, liveAsset.ID.String(), asset.UserID.String(), "image")
					_ = enqueueAssetProcess(ctx, motionAsset.ID.String(), asset.UserID.String(), "video")
				}
				return nil
			})
			uploadQuota(uploadKey(uploadWebOnly(http.HandlerFunc(uploadHandler.Upload)))).ServeHTTP(w, r)
		case r.URL.Path == "/api/v1/events/assets":
			events.AssetEventsHandler{Bus: assetBus, UserIDFunc: func(req *http.Request) (string, bool) {
				uid, ok := middleware.UserID(req)
				if !ok {
					return "", false
				}
				return uid.String(), true
			}}.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v1/media/"):
			mediaHandler.ServeHTTP(w, r)
		case r.URL.Path == "/api/v1/assets/export" && r.Method == http.MethodPost:
			assetExportHandler.Export(w, r)
		case r.URL.Path == "/api/v1/assets/search" && r.Method == http.MethodGet:
			assetsHandler.Search(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v1/assets/"):
			assetsHandler.ServeHTTP(w, r)
		case r.URL.Path == "/api/v1/trash":
			if r.Method == http.MethodGet {
				assetsHandler.ListTrash(w, r)
			} else if r.Method == http.MethodDelete {
				assetsHandler.EmptyTrash(w, r)
			} else {
				http.NotFound(w, r)
			}
		case r.URL.Path == "/api/v1/shares" && r.Method == http.MethodPost:
			shareHandler.Create(w, r)
		case r.URL.Path == "/api/v1/shares" && r.Method == http.MethodGet:
			shareHandler.List(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v1/shares/") && r.Method == http.MethodDelete:
			shareHandler.Revoke(w, r)
		case r.URL.Path == "/api/v1/upload/tus":
			if r.Method == http.MethodPost {
				uploadQuota(uploadKey(uploadWebOnly(http.HandlerFunc(tusHandler.Init)))).ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
		case strings.HasPrefix(r.URL.Path, "/api/v1/upload/tus/"):
			switch r.Method {
			case http.MethodPatch:
				// 分片写入同样限频（审查 M4），否则单会话可持续刷 PATCH 绕过上传限流。
				uploadKey(uploadWebOnly(http.HandlerFunc(tusHandler.Chunk))).ServeHTTP(w, r)
			case http.MethodPost:
				uploadQuota(uploadKey(uploadWebOnly(http.HandlerFunc(tusHandler.Merge)))).ServeHTTP(w, r)
			default:
				http.NotFound(w, r)
			}
		case strings.HasPrefix(r.URL.Path, "/api/v1/tokens/"):
			handler.NewTokenHandler(tokenService).Revoke(w, r)
		case r.URL.Path == "/api/v1/timeline":
			timelineHandler.ServeHTTP(w, r)
		case r.URL.Path == "/api/v1/me":
			if r.Method == http.MethodGet {
				meHandler.Get(w, r)
			} else if r.Method == http.MethodPut {
				meHandler.Update(w, r)
			} else {
				http.NotFound(w, r)
			}
		case r.URL.Path == "/api/v1/me/quota" && r.Method == http.MethodGet:
			meHandler.Quota(w, r)
		case r.URL.Path == "/api/v1/geo/assets":
			geoHandler.GeoJSON(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v1/albums"):
			albumHandler.ServeHTTP(w, r)
		case r.URL.Path == "/api/v1/tokens":
			tokenHandler := handler.NewTokenHandler(tokenService)
			if r.Method == http.MethodPost {
				tokenHandler.Create(w, r)
			} else {
				tokenHandler.List(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	})
	protected := middleware.RequireJWTOrAPIToken(publicKey, issuer, db, tokenService, apiTokenScope, protectedRoutes)
	shareVerifyRate := middleware.NewRateLimiter(redisClient, 10, time.Minute).Named("share-verify")
	shareVerifyKey := shareVerifyRate.Middleware(func(r *http.Request) string {
		return "ip:" + security.ClientIP(r)
	})
	mux.HandleFunc("GET /api/v1/shares/{token}", func(w http.ResponseWriter, r *http.Request) {
		shareHandler.GetPublic(w, r)
	})
	mux.Handle("POST /api/v1/shares/{token}/verify", shareVerifyKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shareHandler.Verify(w, r)
	})))
	mux.HandleFunc("GET /api/v1/shares/{token}/media", func(w http.ResponseWriter, r *http.Request) {
		shareHandler.ServeMedia(w, r)
	})
	phashHandler := handler.NewPhashHandler(phashService, phashStore)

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

	mailConfigService, err = admin.NewMailConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	mailConfigHandler = handler.NewMailConfigHandler(mailConfigService)
	emailCodeService, err := service.NewEmailCodeService(redisClient)
	if err != nil {
		return err
	}
	oauthHandler.SetEmailCodes(emailCodeService)
	phoneCodeService, err := service.NewPhoneCodeService(redisClient)
	if err != nil {
		return err
	}
	mailOf := func(ctx context.Context) (mail.Provider, error) {
		return mailConfigService.Runtime(ctx)
	}
	phoneAuthHandler = handler.NewPhoneAuthHandler(phoneCodeService, func(r *http.Request) (sms.Provider, error) {
		if featureConfigService == nil || !featureConfigService.Available(r.Context(), "auth.sms") {
			return nil, admin.ErrFeatureUnavailable
		}
		cfg, secrets, err := featureConfigService.Get(r.Context(), "auth.sms")
		if err != nil || !cfg.Enabled {
			return nil, admin.ErrFeatureUnavailable
		}
		var config sms.Config
		if err := json.Unmarshal(cfg.Config, &config); err != nil {
			return nil, err
		}
		credentials := sms.Credentials{AccessKeyID: secrets["access_key_id"], AccessKeySecret: secrets["access_key_secret"], SecretID: secrets["secret_id"], SecretKey: secrets["secret_key"], AppID: secrets["app_id"]}
		if credentials.AccessKeyID == "" {
			credentials.AccessKeyID = secrets["access_key"]
		}
		if credentials.AccessKeySecret == "" {
			credentials.AccessKeySecret = secrets["secret_key"]
		}
		return &sms.Client{Config: config, Credentials: credentials}, nil
	}, authService, emailCodeService, mailOf)
	phoneAuthHandler.SetMFAChallengeStore(oauthChallenges)

	authEmailHandler = handler.NewAuthEmailHandler(emailCodeService, authService, mailOf)
	authEmailHandler.SetMFAChallengeStore(oauthChallenges)
	passwordResetHandler = handler.NewPasswordResetHandler(emailCodeService, authService, mailOf)
	storageFactory, err := storage.NewFactory(configEncrypter)
	if err != nil {
		return err
	}
	storageRouter, err = storage.NewRouter(storageFactory, storage.NewGORMConfigLoader(db))
	if err != nil {
		return err
	}
	mediaBaseHandler = handler.NewMediaBaseHandler(db, storageRouter)
	mediaProxyHandler, err = handler.NewMediaProxyHandler(db, storageRouter)
	if err != nil {
		return err
	}
	mediaHandler, err = handler.NewMediaHandler(db, storageRouter)
	if err != nil {
		return err
	}
	shareHandler, err = handler.NewShareHandler(db, storageRouter, []byte(getenv("SHARE_SIGNING_SECRET", configKeyRaw)))
	if err != nil {
		return err
	}
	mediaProxyHandler.SetBanChecker(urlBanService.Check)
	mediaHandler.SetBanChecker(urlBanService.Check)
	shareHandler.SetBanChecker(urlBanService.Check)
	shareHandler.SetFrontendBaseURL(getenv("FRONTEND_BASE_URL", "http://localhost:3000"))
	routerEngine, err := storage.NewRouterEngine(storageRouter)
	if err != nil {
		return err
	}
	assetsHandler.SetStorageResolver(storageRouter)
	storageConfigService, err := admin.NewStorageConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	auditHub := audit.NewHub(db, audit.DefaultHubConfig())
	if forwardURL := getenv("LOG_FORWARD_URL", ""); forwardURL != "" {
		auditHub.UseSink(audit.NewHTTPForwarder(forwardURL, getenv("LOG_FORWARD_TOKEN", "")))
		log.Printf("audit: log forwarder enabled -> %s", forwardURL)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := auditHub.Shutdown(flushCtx); err != nil {
			log.Printf("audit hub flush incomplete: %v", err)
		}
		stats := auditHub.Stats()
		log.Printf("audit hub: written=%d dropped=%d failed=%d", stats.Written, stats.Dropped, stats.Failed)
	}()
	auditHub.UseRoleResolver(func(_ context.Context, id uuid.UUID) (string, error) { return rbacService.Role(id) })
	auditLogger, err := audit.NewLogger(db, auditHub)
	if err != nil {
		return err
	}
	featureConfigService, err = admin.NewFeatureConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	authHandler.SetAudit(auditLogger)
	loginThrottle.SetObservers(func(ctx context.Context, dimension, accountHash string) {
		_ = auditLogger.Log(ctx, audit.Entry{Action: audit.ActionAccountLocked, Resource: "account",
			Metadata: map[string]interface{}{"result": "locked", "dimension": dimension, "account": accountHash}})
	}, func(ctx context.Context, dimension, accountHash string) {
		_ = auditLogger.Log(ctx, audit.Entry{Action: audit.ActionAccountUnlocked, Resource: "account",
			Metadata: map[string]interface{}{"result": "unlocked", "dimension": dimension, "account": accountHash}})
	})
	sessionHandler.SetAudit(auditLogger)
	mux.Handle("POST /api/v1/sessions/revoke-all", protected)
	passwordResetHandler.SetAudit(auditLogger)
	authEmailHandler.SetSecurityReporter(authHandler.SecurityReporter)
	phoneAuthHandler.SetSecurityReporter(authHandler.SecurityReporter)
	authService.SetRefreshReuseHandler(func(userID, familyID uuid.UUID) {
		_ = auditLogger.Log(context.Background(), audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionAuthRefreshReuse,
			Resource:   "user",
			ResourceID: &userID,
			Metadata:   map[string]interface{}{"result": "detected", "session_id": familyID.String()},
		})
		if securityNotifier == nil {
			return
		}
		recipients := strings.Fields(os.Getenv("SECURITY_ALERT_EMAILS"))
		if len(recipients) == 0 {
			return
		}
		_ = securityNotifier.SendNodeHealthAlert(context.Background(), recipients,
			"长期凭据重放告警",
			"检测到已作废的 refresh token 被再次使用，该账号的全部会话已吊销。请确认是否为本人操作，必要时重置密码。",
			"refresh-reuse:"+familyID.String())
	})
	assetsHandler.SetAudit(auditLogger)
	shareHandler.SetAudit(auditLogger)
	if err := dynamicEngine.Set(routerEngine); err != nil {
		return err
	}

	notifAdapter, notifSvc := buildNotifier(db, mailConfigService)
	if notifSvc != nil {
		securityNotifier = notifSvc
	}

	systemConfigService, err := admin.NewSystemConfigService(db, redisClient)
	if err != nil {
		return err
	}
	systemConfigHandler = handler.NewSystemConfigHandler(systemConfigService, auditLogger)
	siteInfoWatermarker := siteinfo.NewWatermarker(getenv("SITEINFO_WATERMARK_FONT", ""))
	siteInfoService := siteinfo.NewService(db, siteinfo.NewEngineFileStore(dynamicEngine), siteInfoWatermarker)
	siteInfoHandler := handler.NewSiteInfoHandler(siteInfoService, auditLogger)
	refreshBlockedAppeals := func() {
		payload, err := siteInfoService.PublicPayload(context.Background())
		if err != nil {
			log.Printf("site-info: refresh blocked page contacts failed, keeping previous: %v", err)
			return
		}
		var contacts []handler.AppealContact
		for _, ch := range payload.Channels {
			show := false
			for _, s := range ch.ShowOn {
				if s == siteinfo.ShowOnErrorPages {
					show = true
					break
				}
			}
			if !show {
				continue
			}
			href := ch.URL
			if href == "" && ch.Platform == siteinfo.PlatformEmail {
				href = "mailto:" + ch.Value
			}
			label := ch.TitleI18N[siteinfo.LocaleZhCN]
			if label == "" {
				for _, v := range ch.TitleI18N {
					if v != "" {
						label = v
						break
					}
				}
			}
			contacts = append(contacts, handler.AppealContact{Label: label, Href: href})
		}
		handler.SetBlockedAppealContacts(contacts)
	}
	siteInfoService.OnInvalidate(refreshBlockedAppeals)
	refreshBlockedAppeals()
	storageConfigHandler := handler.NewStorageConfigHandler(storageConfigService, auditLogger, storageRouter.Invalidate)

	wafService, err := waf.NewService(db)
	if err != nil {
		return err
	}
	wafHandler := handler.NewWafHandler(wafService)
	wafAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "write", http.HandlerFunc(wafHandler.ServeHTTP))))
	mux.Handle("/api/v1/admin/waf/", wafAdmin)
	wafInternalHandler := handler.NewWafInternalHandler(wafService)
	wafInternalAuth := middleware.RequireNodeAgentSecret(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/waf-events") && r.Method == http.MethodPost {
			wafInternalHandler.Report(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/waf-allowlist") && r.Method == http.MethodGet {
			wafInternalHandler.Allowlist(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	mux.Handle("POST /api/v1/internal/waf-events", wafInternalAuth)
	mux.Handle("GET /api/v1/internal/waf-allowlist", wafInternalAuth)

	urlBanHandler := handler.NewUrlBanHandler(urlBanService, auditLogger)
	urlBanRead := middleware.RequirePermission(rbacService, "moderation", "read", http.HandlerFunc(urlBanHandler.ServeHTTP))
	urlBanWrite := middleware.RequirePermission(rbacService, "moderation", "write", http.HandlerFunc(urlBanHandler.ServeHTTP))
	urlBanAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			urlBanRead.ServeHTTP(w, r)
			return
		}
		urlBanWrite.ServeHTTP(w, r)
	})))
	mux.Handle("/api/v1/admin/url-bans", urlBanAdmin)
	mux.Handle("/api/v1/admin/url-bans/", urlBanAdmin)
	urlBanInternalAuth := middleware.RequireNodeAgentSecret(http.HandlerFunc(handler.NewUrlBanInternalHandler(urlBanService).ServeHTTP))
	mux.Handle("GET /api/v1/internal/url-bans", urlBanInternalAuth)

	clientIPDiag := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db,
		middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "read", handler.NewClientIPDiagHandler())))
	mux.Handle("GET /api/v1/admin/client-ip-diag", clientIPDiag)

	projectService, err := project.NewService(db, storageRouter)
	if err != nil {
		return err
	}
	projectService.SetMaxUploadSize(int64(getenvInt("PROJECT_MAX_UPLOAD_SIZE", 5<<30)))
	// 项目直传确认后计入用户存储配额（审查 M1）。
	projectService.SetQuotaStore(upload.NewGORMQuotaStore(db))
	if webhookQueue != nil {
		projectService.SetEnqueuer(func(ctx context.Context, taskType string, payload []byte, delay time.Duration) error {
			_, err := webhookQueue.EnqueueProjectTask(ctx, taskType, payload, delay)
			return err
		})
	}
	projectService.SetUrlBanChecker(urlBanService.Check)
	projectHandler := handler.NewProjectHandler(projectService)
	projectRoute := func(minRole string, next http.Handler) http.Handler {
		memberAuth := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.RequireProjectRole(db, minRole)(next))
		apiKeyAuth := middleware.RequireProjectAPIKey(projectService, minRole)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-API-Key") != "" {
				apiKeyAuth.ServeHTTP(w, r)
				return
			}
			memberAuth.ServeHTTP(w, r)
		})
	}
	viewer, adminRole, developer, owner := model.ProjectRoleViewer, model.ProjectRoleAdmin, model.ProjectRoleDeveloper, model.ProjectRoleOwner
	// 项目直传建会话按 IP+项目限频（审查 M1）：防止无限签发 presign URL 消耗存储/流量。
	projectUploadRate := middleware.NewRateLimiter(redisClient, int64(getenvInt("PROJECT_UPLOAD_RATE_LIMIT", 30)), time.Minute).Named("project-upload")
	projectUploadKey := projectUploadRate.Middleware(func(r *http.Request) string {
		return "ip:" + security.ClientIP(r) + ":project:" + r.PathValue("projectId")
	})
	mux.Handle("GET /api/v1/projects", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, http.HandlerFunc(projectHandler.ListProjects)))
	mux.Handle("POST /api/v1/projects", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, http.HandlerFunc(projectHandler.CreateProject)))
	mux.Handle("GET /api/v1/projects/{projectId}", projectRoute(viewer, http.HandlerFunc(projectHandler.GetProject)))
	mux.Handle("PATCH /api/v1/projects/{projectId}", projectRoute(adminRole, http.HandlerFunc(projectHandler.UpdateProject)))
	mux.Handle("DELETE /api/v1/projects/{projectId}", projectRoute(owner, http.HandlerFunc(projectHandler.DeleteProject)))
	mux.Handle("GET /api/v1/projects/{projectId}/members", projectRoute(viewer, http.HandlerFunc(projectHandler.ListMembers)))
	mux.Handle("POST /api/v1/projects/{projectId}/members", projectRoute(adminRole, http.HandlerFunc(projectHandler.AddMember)))
	mux.Handle("DELETE /api/v1/projects/{projectId}/members/{userId}", projectRoute(adminRole, http.HandlerFunc(projectHandler.RemoveMember)))
	mux.Handle("POST /api/v1/projects/{projectId}/members/{userId}/transfer", projectRoute(owner, http.HandlerFunc(projectHandler.TransferOwnership)))
	mux.Handle("GET /api/v1/projects/{projectId}/logs", projectRoute(viewer, http.HandlerFunc(projectHandler.ListLogs)))
	mux.Handle("GET /api/v1/projects/{projectId}/api-keys", projectRoute(viewer, http.HandlerFunc(projectHandler.ListAPIKeys)))
	mux.Handle("POST /api/v1/projects/{projectId}/api-keys", projectRoute(adminRole, http.HandlerFunc(projectHandler.CreateAPIKey)))
	mux.Handle("DELETE /api/v1/projects/{projectId}/api-keys/{keyId}", projectRoute(adminRole, http.HandlerFunc(projectHandler.RevokeAPIKey)))
	mux.Handle("POST /api/v1/projects/{projectId}/uploads", projectUploadKey(projectRoute(developer, http.HandlerFunc(projectHandler.CreateUpload))))
	mux.Handle("POST /api/v1/projects/{projectId}/uploads/{uploadId}/confirm", projectRoute(developer, http.HandlerFunc(projectHandler.ConfirmUpload)))
	mux.Handle("DELETE /api/v1/projects/{projectId}/uploads/{uploadId}", projectRoute(developer, http.HandlerFunc(projectHandler.CancelUpload)))
	mux.Handle("GET /api/v1/projects/{projectId}/files", projectRoute(viewer, http.HandlerFunc(projectHandler.ListFiles)))
	mux.Handle("POST /api/v1/projects/{projectId}/files/presign", projectRoute(developer, http.HandlerFunc(projectHandler.PresignDownload)))

	authHandler.OnUserRegistered = func(ctx context.Context, userID uuid.UUID) error {
		return db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).
			Update("storage_quota_bytes", systemConfigService.DefaultQuotaBytes(ctx)).Error
	}
	phoneAuthHandler.OnUserRegistered = authHandler.OnUserRegistered
	oauthHandler.OnUserRegistered = authHandler.OnUserRegistered

	moderationService, err := moderation.NewAdminService(db)
	if err != nil {
		return err
	}
	moderationService.SetBlockSink(urlBanService.ModerationBlockSink(urlban.NewGORMAssetLookup(db)))
	moderationAdminHandler = handler.NewModerationAdminHandler(moderationService, storageRouter)
	moderationAdminHandler.SetWebhook(enqueueWebhook)
	moderationAdminHandler.SetAudit(auditLogger)
	var assetBlocked func(ctx context.Context, assetID, fileName, reason string) error
	if notifAdapter != nil {
		assetBlocked = notifAdapter.OnAssetBlocked
		moderationAdminHandler.SetOnAssetBlocked(assetBlocked)
	}
	var moderationRuntime admin.RuntimeSource
	if moderationConfigSvc, err := admin.NewModerationConfigService(db, configEncrypter); err == nil {
		moderationRuntime = moderationConfigSvc
		moderationConfigHandler = handler.NewModerationConfigHandler(moderationConfigSvc)
		callbackFSM, fsmErr := service.NewModerationFSM(service.NewGORMModerationStore(db), urlBanService.ModerationBlockSink(urlban.NewGORMAssetLookup(db)))
		if fsmErr == nil {
			moderationCallbackHandler = handler.NewModerationCallbackHandler(moderationConfigSvc, callbackFSM)
			if assetBlocked != nil {
				moderationCallbackHandler.SetOnAssetBlocked(assetBlocked)
			}
			moderationCallbackHandler.SetUploadSessionModeration(func(ctx context.Context, sessionID uuid.UUID, target string) error {
				return projectService.SetSessionModeration(ctx, sessionID, target, "aliyun-callback")
			})
		}
	}
	moderationEnabled = func(ctx context.Context, mediaType string) bool {
		return admin.MachineReviewEnabled(ctx, moderationRuntime, mediaType, os.Getenv)
	}
	webhookService, err := admin.NewWebhookConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	webhookConfigHandler = handler.NewWebhookConfigHandler(webhookService)
	impersonationService, err := service.NewImpersonationService(db, auditLogger)
	if err != nil {
		return err
	}
	impersonationHandler := handler.NewImpersonationHandler(impersonationService)
	adminUsersService, err := admin.NewUserService(db)
	if err != nil {
		return err
	}
	adminUsersHandler := handler.NewAdminUsersHandler(adminUsersService, auditLogger)
	adminRoutes := middleware.RequirePermission(rbacService, "phash_blacklist", "read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			phashHandler.Create(w, r)
			return
		}
		if r.Method == http.MethodGet {
			phashHandler.List(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/phash/") {
			if r.Method != http.MethodDelete {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			middleware.RequirePermission(rbacService, "phash_blacklist", "write", http.HandlerFunc(phashHandler.Delete)).ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	adminProtected := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), adminRoutes))
	adminUsersBase := middleware.AdminUsersRBAC(rbacService, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/users" {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			adminUsersHandler.List(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		adminUsersHandler.Action(w, r)
	}))
	adminBase := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/admin/health" && r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/api/v1/admin/phash" {
			if r.Method == http.MethodPost {
				phashHandler.Create(w, r)
			} else {
				phashHandler.List(w, r)
			}
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/phash/") {
			if r.Method != http.MethodDelete {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			phashHandler.Delete(w, r)
			return
		}
		http.NotFound(w, r)
	}))))
	mux.Handle("/admin/", adminBase)
	mux.Handle("/api/v1/admin/phash", adminProtected)
	mux.Handle("/api/v1/admin/phash/", adminProtected)
	mux.Handle("/api/v1/admin/users", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), adminUsersBase)))
	mux.Handle("/api/v1/admin/users/", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), adminUsersBase)))
	statsAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "read", http.HandlerFunc(handler.NewAdminStatsHandler(db, redisClient, "dev").Stats))))
	mux.Handle("GET /api/v1/admin/stats", statsAdmin)
	auditLogsAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "read", http.HandlerFunc(handler.NewAdminAuditLogHandler(db).List))))
	mux.Handle("GET /api/v1/admin/audit-logs", auditLogsAdmin)
	logQueryHandler, err := handler.NewLogQueryHandler(db, auditHub)
	if err != nil {
		return err
	}
	logAdminGuard := func(action string, fn http.HandlerFunc) http.Handler {
		return middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db,
			middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)),
				middleware.RequirePermission(rbacService, "log", action, fn)))
	}
	mux.Handle("GET /api/v1/admin/logs/violations", logAdminGuard("read", http.HandlerFunc(logQueryHandler.Violations)))
	mux.Handle("GET /api/v1/admin/logs/user-actions", logAdminGuard("read", http.HandlerFunc(logQueryHandler.UserActions)))
	mux.Handle("GET /api/v1/admin/logs/api-access", logAdminGuard("read", http.HandlerFunc(logQueryHandler.ApiAccess)))
	mux.Handle("GET /api/v1/admin/logs/admin-access", logAdminGuard("read", http.HandlerFunc(logQueryHandler.AdminAccess)))
	mux.Handle("GET /api/v1/admin/logs/retention", logAdminGuard("read", http.HandlerFunc(logQueryHandler.Retention)))
	mux.Handle("PUT /api/v1/admin/logs/retention", logAdminGuard("write", http.HandlerFunc(logQueryHandler.UpdateRetention)))
	mux.Handle("GET /api/v1/admin/logs/archive-jobs", logAdminGuard("read", http.HandlerFunc(logQueryHandler.ArchiveJobs)))
	mux.Handle("GET /api/v1/admin/logs/export", logAdminGuard("read", http.HandlerFunc(logQueryHandler.Export)))
	logExportTasks, err := handler.NewLogExportTaskHandler(db, logQueryHandler, auditHub)
	if err != nil {
		return err
	}
	if queueErr == nil && webhookQueue != nil {
		logExportTasks.SetQueue(logExportQueue{client: webhookQueue})
	}
	if notifSvc != nil {
		logExportTasks.SetNotifier(notifSvc)
	}
	mux.Handle("POST /api/v1/admin/logs/export-tasks", logAdminGuard("read", http.HandlerFunc(logExportTasks.Create)))
	mux.Handle("GET /api/v1/admin/logs/export-tasks", logAdminGuard("read", http.HandlerFunc(logExportTasks.List)))
	mux.Handle("GET /api/v1/admin/logs/export-tasks/{id}/download", logAdminGuard("read", http.HandlerFunc(logExportTasks.Download)))
	userLogs := func(fn http.HandlerFunc) http.Handler {
		return middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, fn)
	}
	mux.Handle("GET /api/v1/me/security-logs", userLogs(http.HandlerFunc(logQueryHandler.MySecurityLogs)))
	mux.Handle("GET /api/v1/me/violations", userLogs(http.HandlerFunc(logQueryHandler.MyViolations)))
	mux.Handle("GET /api/v1/me/api-usage", userLogs(http.HandlerFunc(logQueryHandler.MyApiUsage)))
	personalDataHandler, err := handler.NewPersonalDataHandler(db)
	if err != nil {
		return err
	}
	personalDataHandler.SetAudit(auditLogger)
	mux.Handle("GET /api/v1/me/data-export", userLogs(http.HandlerFunc(personalDataHandler.Export)))
	mux.Handle("POST /api/v1/me/deactivate", userLogs(http.HandlerFunc(personalDataHandler.RequestDeactivate)))
	mux.Handle("DELETE /api/v1/me/deactivate", userLogs(http.HandlerFunc(personalDataHandler.CancelDeactivate)))

	storageAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "storage_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/storage-configs" && r.Method == http.MethodGet {
			storageConfigHandler.List(w, r)
			return
		}
		if r.URL.Path == "/api/v1/admin/storage-configs" && r.Method == http.MethodPost {
			storageConfigHandler.Save(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/test") && r.Method == http.MethodPost {
			storageConfigHandler.Test(w, r)
			return
		}
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		storageConfigHandler.Delete(w, r)
	}))))
	mux.Handle("/api/v1/admin/storage-configs", storageAdmin)
	mux.Handle("/api/v1/admin/storage-configs/", storageAdmin)
	webhookAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if webhookConfigHandler == nil {
			http.Error(w, "webhook unavailable", http.StatusServiceUnavailable)
			return
		}
		webhookConfigHandler.ServeHTTP(w, r)
	}))))
	mux.Handle("/api/v1/admin/webhooks", webhookAdmin)
	mux.Handle("/api/v1/admin/webhooks/", webhookAdmin)
	mailAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mailConfigHandler == nil {
			http.Error(w, "mail config unavailable", http.StatusServiceUnavailable)
			return
		}
		mailConfigHandler.ServeHTTP(w, r)
	}))))
	mux.Handle("/api/v1/admin/mail-config", mailAdmin)
	mux.Handle("/api/v1/admin/mail-config/", mailAdmin)
	mux.Handle("POST /api/v1/admin/impersonate", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequireSuperAdmin(rbacService, http.HandlerFunc(impersonationHandler.Start)))))
	mux.Handle("POST /api/v1/admin/impersonate/end", middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequireSuperAdmin(rbacService, http.HandlerFunc(impersonationHandler.End)))))

	oauthConfigService, err := admin.NewOAuthConfigService(db, configEncrypter)
	if err != nil {
		return err
	}
	if err := admin.MigrateWeChatQQFeatureConfigs(ctx, db, configEncrypter); err != nil {
		log.Printf("warn: oauth config migration: %v", err)
	}
	refreshOAuth := func() error {
		runtime, err := oauthConfigService.Runtime(ctx)
		if err != nil {
			return err
		}
		oauthRuntime.Set(runtime)
		return nil
	}
	if err := refreshOAuth(); err != nil {
		return err
	}
	featureConfigHandler := handler.NewFeatureConfigHandler(featureConfigService, auditLogger, refreshOAuth)
	featureConfigAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			middleware.RequirePermission(rbacService, "system_config", "read", http.HandlerFunc(featureConfigHandler.List)).ServeHTTP(w, r)
			return
		}
		middleware.RequirePermission(rbacService, "system_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost:
				featureConfigHandler.Save(w, r)
			case http.MethodDelete:
				featureConfigHandler.Delete(w, r)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
		})).ServeHTTP(w, r)
	})))
	mux.Handle("GET /api/v1/admin/feature-configs", featureConfigAdmin)
	mux.Handle("POST /api/v1/admin/feature-configs", featureConfigAdmin)
	mux.Handle("DELETE /api/v1/admin/feature-configs/{key}", featureConfigAdmin)
	oauthConfigHandler := handler.NewOAuthConfigHandler(oauthConfigService, auditLogger, refreshOAuth)
	oauthAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "oauth_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/oauth-configs" && r.Method == http.MethodGet {
			oauthConfigHandler.List(w, r)
			return
		}
		if r.URL.Path == "/api/v1/admin/oauth-configs" && r.Method == http.MethodPost {
			oauthConfigHandler.Save(w, r)
			return
		}
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		oauthConfigHandler.Delete(w, r)
	}))))
	mux.Handle("/api/v1/admin/oauth-configs", oauthAdmin)
	mux.Handle("/api/v1/admin/oauth-configs/", oauthAdmin)
	systemAdmin := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "system_config", "write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/system-configs" && r.Method == http.MethodGet {
			systemConfigHandler.List(w, r)
			return
		}
		if r.URL.Path == "/api/v1/admin/system-configs" && r.Method == http.MethodPost {
			systemConfigHandler.Set(w, r)
			return
		}
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		systemConfigHandler.Delete(w, r)
	}))))
	mux.Handle("/api/v1/admin/system-configs", systemAdmin)
	mux.Handle("/api/v1/admin/system-configs/", systemAdmin)

	mux.HandleFunc("GET /api/v1/site-info", siteInfoHandler.PublicPayload)
	mux.HandleFunc("GET /api/v1/site-files/{id}", siteInfoHandler.PublicFile)
	siteInfoAdminRate := middleware.NewRateLimiter(redisClient, 120, time.Minute).Named("site-info-admin")
	siteInfoRL := func(next http.Handler) http.Handler {
		return siteInfoAdminRate.Middleware(func(req *http.Request) string {
			if uid, ok := middleware.UserID(req); ok {
				return "user:" + uid.String()
			}
			return "ip:" + security.ClientIP(req)
		})(next)
	}
	siteInfoAdminRead := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "site_info", "read", siteInfoRL(http.HandlerFunc(siteInfoHandler.ServeAdmin)))))
	siteInfoAdminWrite := middleware.RequireJWTWithKeyAndUserStore(publicKey, issuer, db, middleware.Admin2FA(auth.NewAdmin2FAStore(auth.NewGORMStore(db)), middleware.RequirePermission(rbacService, "site_info", "write", siteInfoRL(http.HandlerFunc(siteInfoHandler.ServeAdmin)))))
	siteInfoAdmin := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			siteInfoAdminRead.ServeHTTP(w, r)
			return
		}
		siteInfoAdminWrite.ServeHTTP(w, r)
	})
	mux.Handle("/api/v1/admin/site-info", siteInfoAdmin)
	mux.Handle("/api/v1/admin/site-info/", siteInfoAdmin)
	mux.Handle("/api/v1/auth/2fa/", protected)
	mux.Handle("POST /api/v1/auth/password/change", protected)
	mux.Handle("/api/v1/sessions", protected)
	mux.Handle("/api/v1/sessions/", protected)
	mux.Handle("/api/v1/upload", protected)
	mux.Handle("/api/v1/upload/tus", protected)
	mux.Handle("/api/v1/upload/tus/", protected)
	mux.Handle("/api/v1/tokens", protected)
	mux.Handle("/api/v1/tokens/", protected)
	mux.Handle("/api/v1/albums", protected)
	mux.Handle("/api/v1/albums/", protected)
	mux.Handle("GET /api/v1/timeline", protected)
	mux.Handle("GET /api/v1/geo/assets", protected)
	mux.Handle("/api/v1/me", protected)
	mux.Handle("GET /api/v1/me/quota", protected)
	mux.Handle("/api/v1/events/assets", protected)
	mux.Handle("/api/v1/media/", protected)
	mux.Handle("/api/v1/assets/", protected)
	mux.Handle("GET /api/v1/trash", protected)
	mux.Handle("DELETE /api/v1/trash", protected)
	mux.Handle("/api/v1/shares", protected)
	mux.Handle("/api/v1/shares/", protected)

	allowedOrigins := strings.Fields(getenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000"))
	serverHandler := middleware.SecurityHeaders(middleware.SecurityHeadersConfig{AllowedOrigins: allowedOrigins, MaxBodyBytes: 100 << 20, HSTS: getenv("ENVIRONMENT", "production") == "production"}, logging(auditHub, middleware.AdminAudit(auditLogger, security.ClientIP, mux)))
	server := &http.Server{Addr: getenv("HTTP_ADDR", ":8080"), Handler: serverHandler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		env = "production"
	}
	if env != "production" || strings.EqualFold(os.Getenv("ADMIN_SEED"), "true") {
		adminEmail := getenv("ADMIN_SEED_EMAIL", "admin@example.com")
		adminPassword := getenv("ADMIN_SEED_PASSWORD", "")
		if adminPassword == "" {
			log.Printf("warn: ADMIN_SEED_PASSWORD is empty; skipping dev admin seed")
		} else if err := auth.SeedDevAdmin(db, adminEmail, adminPassword); err != nil {
			log.Printf("warn: dev admin seed skipped: %v", err)
		} else {
			log.Printf("dev admin seeded: %s", adminEmail)
			var seeded model.User
			if err := db.Where("email = ? AND deleted_at IS NULL", strings.ToLower(strings.TrimSpace(adminEmail))).First(&seeded).Error; err == nil {
				if seeded.StorageQuotaBytes == 0 {
					grantCtx := context.Background()
					if err := db.WithContext(grantCtx).Model(&model.User{}).Where("id = ?", seeded.ID).
						Update("storage_quota_bytes", systemConfigService.DefaultQuotaBytes(grantCtx)).Error; err != nil {
						log.Printf("warn: set default quota for seeded admin: %v", err)
					}
				}
			}
		}
	}

	log.Printf("api listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func buildNotifier(db *gorm.DB, mailConfigService *admin.MailConfigService) (*notification.Adapter, *notification.Service) {
	if mailConfigService == nil {
		return nil, nil
	}
	mailer, err := mailConfigService.Runtime(context.Background())
	if err != nil {
		return nil, nil
	}
	svc, err := notification.NewService(db, mailer, "rpicx-open")
	if err != nil {
		return nil, nil
	}
	return notification.NewAdapter(svc, db), svc
}

func ensureLocalStorageConfig(db *gorm.DB, root string) (uuid.UUID, error) {
	var config model.StorageConfig
	err := db.Where("name = ?", "local-default").First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		isDefault := true
		var total int64
		if countErr := db.Model(&model.StorageConfig{}).Count(&total).Error; countErr == nil && total > 0 {
			isDefault = false
		}
		config = model.StorageConfig{ID: uuid.New(), Name: "local-default", Driver: "local", Endpoint: root, Bucket: "local", Credentials: []byte(`{}`), IsDefault: isDefault, Enabled: true}
		if err := db.Create(&config).Error; err != nil {
			return uuid.Nil, err
		}
		return config.ID, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	if config.Endpoint == "" {
		if err := db.Model(&config).Update("endpoint", root).Error; err != nil {
			return uuid.Nil, err
		}
	}
	return config.ID, nil
}

func logging(sink middleware.ApiSink, next http.Handler) http.Handler {
	return middleware.ApiAccessLog(sink, security.ClientIP, next)
}

type logExportQueue struct{ client *queue.Client }

func (q logExportQueue) EnqueueLogExport(ctx context.Context, taskID string) error {
	_, err := q.client.EnqueueLogExport(ctx, taskID)
	return err
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func getenvBool(key string, fallback bool) bool {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			return parsed
		}
	}
	return fallback
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil {
			return parsed
		}
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	if s := os.Getenv(key); s != "" {
		n, err := strconv.Atoi(s)
		if err == nil {
			return n
		}
	}
	return fallback
}
func requiredEnv(key string) string { return os.Getenv(key) }

type urlBanRedisCache struct{ client *redis.Client }

func (c urlBanRedisCache) Get(ctx context.Context, key string) (string, error) {
	v, err := c.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return v, err
}

func (c urlBanRedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

func (c urlBanRedisCache) Del(ctx context.Context, keys ...string) error {
	return c.client.Del(ctx, keys...).Err()
}
