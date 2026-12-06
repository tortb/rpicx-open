package admin

import (
	"context"
	"errors"
	"testing"
)

// fakeRuntimeSource 只实现 Runtime，用来覆盖「DB 有/无启用配置」两条分支。
type fakeRuntimeSource struct {
	rt  *ModerationRuntime
	err error
}

func (f fakeRuntimeSource) Runtime(context.Context) (*ModerationRuntime, error) { return f.rt, f.err }

func envLookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestMachineReviewEnabled(t *testing.T) {
	complete := &ModerationRuntime{AccessKeyID: "ak", AccessKeySecret: "sk", ReviewImage: true, ReviewVideo: false}
	empty := map[string]string{}
	keyed := map[string]string{"MODERATION_ACCESS_KEY_ID": "ak", "MODERATION_ACCESS_KEY_SECRET": "sk"}
	onnx := map[string]string{"ONNX_MODEL_PATH": "/models/nsfw.onnx"}

	cases := []struct {
		name      string
		src       RuntimeSource
		env       map[string]string
		mediaType string
		want      bool
	}{
		{
			name:      "后台启用配置按 review_image 放行图片",
			src:       fakeRuntimeSource{rt: complete},
			mediaType: "image",
			want:      true,
		},
		{
			name:      "后台启用配置里 review_video 关闭则视频不入队",
			src:       fakeRuntimeSource{rt: complete},
			mediaType: "video",
			want:      false,
		},
		{
			// 与 worker 一致：AccessKey 不全的启用配置不会建 provider，于是继续往下回退。
			name:      "配置缺 AccessKey 时回退环境变量",
			src:       fakeRuntimeSource{rt: &ModerationRuntime{ReviewImage: true}},
			env:       keyed,
			mediaType: "image",
			want:      true,
		},
		{
			// 这条正是原实现的缺口：后台没配置、只配了环境变量时，worker 有 provider
			// 但 API 从不入队，资产永远停在 pending-review。
			name:      "无任何后台配置时环境变量仍然启用",
			src:       fakeRuntimeSource{err: errors.New("no enabled moderation config")},
			env:       keyed,
			mediaType: "video",
			want:      true,
		},
		{
			name:      "只有本地 ONNX provider 时也启用",
			src:       nil,
			env:       onnx,
			mediaType: "image",
			want:      true,
		},
		{
			name:      "什么都没配置时不启用",
			src:       nil,
			env:       empty,
			mediaType: "image",
			want:      false,
		},
		{
			// 只有一把 key 不算配置好，worker 同样不会建 provider。
			name:      "环境变量只给 AccessKeyID 不算启用",
			src:       nil,
			env:       map[string]string{"MODERATION_ACCESS_KEY_ID": "ak"},
			mediaType: "image",
			want:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MachineReviewEnabled(context.Background(), tc.src, tc.mediaType, envLookup(tc.env))
			if got != tc.want {
				t.Fatalf("MachineReviewEnabled(%s)=%v want %v", tc.mediaType, got, tc.want)
			}
		})
	}
}
