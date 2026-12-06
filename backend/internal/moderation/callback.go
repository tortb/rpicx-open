package moderation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// ─── 阿里云内容安全异步审核回调解析 ───
// 文档：https://help.aliyun.com/zh/document_detail/2505810.html
// 回调参数：表单 checksum + content。
//   - content：JSON 字符串，结构与"查询审核结果"接口的返回一致
//   - checksum：hex(SHA256(阿里云账号UID + seed + content))，用于防伪验签

// CallbackContent 解析后的回调内容（图片/视频通用的核心字段）。
type CallbackContent struct {
	Data CallbackData `json:"Data"`
}

type CallbackData struct {
	DataId    string          `json:"DataId"`
	TaskId    string          `json:"TaskId"`
	RiskLevel string          `json:"RiskLevel"`
	Result    []cipResultItem `json:"Result"`
	// 视频截帧标签汇总
	FrameResult *cipFrameResult `json:"FrameResult,omitempty"`
}

// ParseCallbackContent 解析阿里云回调的 content JSON 字符串。
func ParseCallbackContent(content string) (*CallbackContent, error) {
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("empty callback content")
	}
	var c CallbackContent
	if err := json.Unmarshal([]byte(content), &c); err != nil {
		return nil, err
	}
	if c.Data.DataId == "" {
		return nil, errors.New("callback content missing data id")
	}
	return &c, nil
}

// VerifyCallbackSignature 校验回调 checksum。
// checksum = hex(SHA256(阿里云账号UID + seed + content))。
// 当 uid 或 seed 为空时返回 false（无法验签）。
func VerifyCallbackSignature(uid, seed, checksum, content string) bool {
	if uid == "" || seed == "" || checksum == "" {
		return false
	}
	raw := uid + seed + content
	sum := sha256.Sum256([]byte(raw))
	// 恒定时间比较，避免通过响应时间侧信道逐字节爆破 checksum
	return hmac.Equal([]byte(hex.EncodeToString(sum[:])), []byte(checksum))
}

// CallbackLabels 提取回调结果中的风险标签（图片取 Result，视频取 FrameResult）。
func (c *CallbackContent) Labels() []string {
	var labels []string
	if c.Data.Result != nil {
		for _, r := range c.Data.Result {
			if r.Label != "" && r.Label != "nonLabel" {
				labels = append(labels, r.Label)
			}
		}
	}
	if c.Data.FrameResult != nil {
		for _, fs := range c.Data.FrameResult.FrameSummarys {
			if fs.Label != "" {
				labels = append(labels, fs.Label)
			}
		}
	}
	return labels
}
