package queue

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hibiken/asynq"
)

// 项目域异步任务类型。
const (
	TaskProjectModeration  = "project:moderation"   // 项目直传文件内容审核
)

// ProjectTaskPayload 项目域任务载荷。
type ProjectTaskPayload struct {
	ProjectID string   `json:"project_id,omitempty"`
	DomainID  string   `json:"domain_id,omitempty"`
	StorageID string   `json:"storage_id,omitempty"`
	SessionID string   `json:"session_id,omitempty"`
	Keys      []string `json:"keys,omitempty"`
}

// EncodeProjectPayload 编码项目域任务载荷。
func EncodeProjectPayload(payload ProjectTaskPayload) ([]byte, error) {
	return json.Marshal(payload)
}

// DecodeProjectPayload 解码项目域任务载荷。
func DecodeProjectPayload(task *asynq.Task) (ProjectTaskPayload, error) {
	var payload ProjectTaskPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return ProjectTaskPayload{}, err
	}
	return payload, nil
}

// EnqueueProjectTask 入队项目域任务：支持 retry / timeout / retention / 延迟执行。
func (c *Client) EnqueueProjectTask(ctx context.Context, taskType string, payload []byte, delay time.Duration) (*asynq.TaskInfo, error) {
	task := asynq.NewTask(taskType, payload, asynq.MaxRetry(5), asynq.Timeout(2*time.Minute), asynq.Retention(24*time.Hour))
	if delay > 0 {
		return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue), asynq.ProcessIn(delay))
	}
	return c.client.EnqueueContext(ctx, task, asynq.Queue(c.queue))
}
