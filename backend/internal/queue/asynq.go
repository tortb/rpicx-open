package queue

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"github.com/rpicx-open/backend/internal/service"
)

const (
	TaskImageProcess            = "asset:image_process"
	TaskVideoProcess            = "asset:video_process"
	TaskModeration              = "asset:moderation"
	TaskVideoReview             = "asset:video_review"
	TaskWebhook                 = "asset:webhook"
	TaskQuotaReset              = "quota:reset"
	TaskTrashCleanup            = "asset:trash_cleanup"
	TaskLogArchive              = "log:archive"
	// Spec 17-2：异步日志导出。TaskLogExportRun 带任务 ID 执行一次导出，
	// TaskLogExportCleanup 定时删过期产物并把崩溃残留的 running 收回 failed。
	TaskLogExportRun     = "log:export_run"
	TaskLogExportCleanup = "log:export_cleanup"
)

type AssetPayload struct {
	AssetID string `json:"asset_id"`
	UserID  string `json:"user_id"`
}
type Config struct {
	RedisAddr              string
	RedisPassword          string
	RedisDB                int
	QueueName              string
	VideoReviewQueueName   string
	VideoReviewConcurrency int
}
type Client struct {
	client                  *asynq.Client
	queue, videoReviewQueue string
}

func NewClient(cfg Config) (*Client, error) {
	if cfg.RedisAddr == "" {
		return nil, errors.New("redis address is required")
	}
	if cfg.QueueName == "" {
		cfg.QueueName = "default"
	}
	if cfg.VideoReviewQueueName == "" {
		cfg.VideoReviewQueueName = cfg.QueueName + "-video-review"
	}
	return &Client{client: asynq.NewClient(asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB}), queue: cfg.QueueName, videoReviewQueue: cfg.VideoReviewQueueName}, nil
}
func (c *Client) Close() error { return c.client.Close() }
func (c *Client) EnqueueWebhook(ctx context.Context, event service.WebhookEvent, delay time.Duration) (*asynq.TaskInfo, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	task := asynq.NewTask(TaskWebhook, data, asynq.MaxRetry(5), asynq.Timeout(2*time.Minute), asynq.Retention(24*time.Hour))
	if delay > 0 {
		return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue), asynq.ProcessIn(delay))
	}
	return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue))
}
func (c *Client) EnqueueAsset(ctx context.Context, taskType string, payload AssetPayload, delay time.Duration) (*asynq.TaskInfo, error) { // EnqueueAsset enqueues an asset-processing task.
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	retry := 5
	if taskType == TaskImageProcess || taskType == TaskVideoProcess {
		retry = 3
	}
	task := asynq.NewTask(taskType, data, asynq.MaxRetry(retry), asynq.Timeout(15*time.Minute), asynq.Retention(24*time.Hour))
	queueName := c.queue
	if taskType == TaskVideoReview {
		queueName = c.videoReviewQueue
	}
	if delay > 0 {
		return c.client.EnqueueContext(ctx, task, asynq.Queue(queueName), asynq.ProcessIn(delay))
	}
	return c.client.EnqueueContext(ctx, task, asynq.Queue(queueName))
}
func DecodeAssetPayload(task *asynq.Task) (AssetPayload, error) {
	var payload AssetPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return AssetPayload{}, err
	}
	return payload, nil
}

// EnqueueLogExport 把一次异步日志导出交给 worker 执行（Spec 17-2）。
// 载荷里只有任务 ID：筛选条件与「是否明文」都以台账行为准，避免同一任务在
// API 与 worker 两侧拿到不同参数——那会让审计记的条件和实际导出的内容不一致。
// 超时给到 30 分钟：20 万行的 xlsx 渲染在低配机上是分钟级，15 分钟会被 asynq 中途砍掉
// 并把任务永久留在 running。
func (c *Client) EnqueueLogExport(ctx context.Context, taskID string) (*asynq.TaskInfo, error) {
	data, err := json.Marshal(map[string]string{"task_id": taskID})
	if err != nil {
		return nil, err
	}
	task := asynq.NewTask(TaskLogExportRun, data, asynq.MaxRetry(0), asynq.Timeout(30*time.Minute), asynq.Retention(24*time.Hour))
	return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue))
}

type Worker struct {
	server *asynq.Server
	mux    *asynq.ServeMux
}

func (c *Client) EnqueueQuotaReset(ctx context.Context, delay time.Duration) (*asynq.TaskInfo, error) {
	task := asynq.NewTask(TaskQuotaReset, nil, asynq.MaxRetry(5), asynq.Timeout(5*time.Minute), asynq.Retention(24*time.Hour))
	if delay > 0 {
		return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue), asynq.ProcessIn(delay))
	}
	return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue))
}

func NewWorker(cfg Config, mux *asynq.ServeMux) (*Worker, error) {
	if cfg.RedisAddr == "" || mux == nil {
		return nil, errors.New("worker configuration is required")
	}
	if cfg.QueueName == "" {
		cfg.QueueName = "default"
	}
	if cfg.VideoReviewQueueName == "" {
		cfg.VideoReviewQueueName = cfg.QueueName + "-video-review"
	}
	if cfg.VideoReviewConcurrency <= 0 {
		cfg.VideoReviewConcurrency = 2
	}
	server := asynq.NewServer(asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB}, asynq.Config{Concurrency: 10, Queues: map[string]int{"critical": 6, cfg.QueueName: 3, cfg.VideoReviewQueueName: cfg.VideoReviewConcurrency, "default": 1}})
	return &Worker{server: server, mux: mux}, nil
}

func (w *Worker) Run() error { return w.server.Run(w.mux) }
func (w *Worker) Shutdown()  { w.server.Shutdown() }
