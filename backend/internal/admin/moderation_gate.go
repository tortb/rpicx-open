package admin

import (
	"context"
	"os"
)

// RuntimeSource 是 MachineReviewEnabled 需要的最小依赖：读取启用中的审核配置。
// *ModerationConfigService 实现它；测试用假实现覆盖「DB 有/无启用配置」两条分支。
type RuntimeSource interface {
	Runtime(ctx context.Context) (*ModerationRuntime, error)
}

// MachineReviewEnabled 判定当前部署对指定媒体类型（image / video）是否真的有机器审核提供方。
//
// 判定顺序必须与 cmd/worker 构建 provider 的顺序完全一致：
//  1. 后台启用中的 moderation_configs（AccessKey 齐全），并按 review_image / review_video 分媒体类型；
//  2. 回退到 MODERATION_ACCESS_KEY_ID + MODERATION_ACCESS_KEY_SECRET 环境变量（worker 据此建 provider，
//     但环境变量里没有分媒体类型的开关，故两类都算启用）；
//  3. 再回退到本地 ONNX_RUNTIME_BIN / ONNX_MODEL_PATH。
//
// 为什么必须共用：API 的入队门原先只认第 1 条，而 worker 还认第 2、3 条。只配环境变量的部署
// 会出现「worker 有 provider 但 API 从不入队审核任务」，资产永远停在 pending-review（Spec 17 实测）。
// getenv 传 nil 时用 os.Getenv，便于测试注入。
func MachineReviewEnabled(ctx context.Context, src RuntimeSource, mediaType string, getenv func(string) string) bool {
	if getenv == nil {
		getenv = os.Getenv
	}
	if src != nil {
		if rt, err := src.Runtime(ctx); err == nil && rt != nil && rt.AccessKeyID != "" && rt.AccessKeySecret != "" {
			if mediaType == "video" {
				return rt.ReviewVideo
			}
			return rt.ReviewImage
		}
	}
	if getenv("MODERATION_ACCESS_KEY_ID") != "" && getenv("MODERATION_ACCESS_KEY_SECRET") != "" {
		return true
	}
	return getenv("ONNX_RUNTIME_BIN") != "" || getenv("ONNX_MODEL_PATH") != ""
}
