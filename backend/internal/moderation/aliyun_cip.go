package moderation

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// ─── 阿里云内容安全增强版（green-cip）HTTP 客户端 ───
// 文档：https://help.aliyun.com/zh/document_detail/2638108.html (图片异步)
//       https://help.aliyun.com/zh/document_detail/2505810.html (视频异步)
// 使用 ACS3-HMAC-SHA256 签名算法，不依赖第三方 SDK。

const cipAPIVersion = "2022-03-02"

// AliyunCIPClient 阿里云内容安全增强版客户端。
type AliyunCIPClient struct {
	accessKeyID     string
	accessKeySecret string
	endpoint        string // e.g. "green-cip.cn-shanghai.aliyuncs.com"
	httpClient      *http.Client
}

// NewAliyunCIPClient 创建 green-cip 客户端。
// endpointType: "external"（外网）或 "vpc"（内网/VPC）。
func NewAliyunCIPClient(accessKeyID, accessKeySecret, region, endpointType string) *AliyunCIPClient {
	if region == "" {
		region = "cn-shanghai"
	}
	prefix := "green-cip"
	if endpointType == "vpc" {
		prefix = "green-cip-vpc"
	}
	return &AliyunCIPClient{
		accessKeyID:     accessKeyID,
		accessKeySecret: accessKeySecret,
		endpoint:        fmt.Sprintf("%s.%s.aliyuncs.com", prefix, region),
		httpClient:      &http.Client{Timeout: 30 * time.Second},
	}
}

// ─── ACS3-HMAC-SHA256 签名 ───

func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key, data []byte) string {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func randomNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func canonicalQueryString(params url.Values) string {
	if len(params) == 0 {
		return ""
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		for _, v := range params[k] {
			sb.WriteString(url.QueryEscape(k))
			sb.WriteByte('=')
			sb.WriteString(url.QueryEscape(v))
		}
	}
	return sb.String()
}

// sign 对请求进行 ACS3-HMAC-SHA256 签名并返回完整 Authorization 头。
func (c *AliyunCIPClient) sign(method, uri string, query url.Values, headers map[string]string, payload []byte) string {
	// 1. 规范化请求
	sortedHeaderKeys := make([]string, 0, len(headers))
	for k := range headers {
		sortedHeaderKeys = append(sortedHeaderKeys, strings.ToLower(k))
	}
	sort.Strings(sortedHeaderKeys)

	var canonicalHeaders strings.Builder
	var signedHeaders strings.Builder
	for i, k := range sortedHeaderKeys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(strings.TrimSpace(headers[strings.ToLower(k)]))
		canonicalHeaders.WriteByte('\n')
		if i > 0 {
			signedHeaders.WriteByte(';')
		}
		signedHeaders.WriteString(k)
	}

	payloadHash := sha256Hex(payload)
	canonQuery := canonicalQueryString(query)

	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		method, uri, canonQuery, canonicalHeaders.String(), signedHeaders.String(), payloadHash)

	// 2. 待签名字符串
	stringToSign := "ACS3-HMAC-SHA256\n" + sha256Hex([]byte(canonicalRequest))

	// 3. 计算签名
	signature := hmacSHA256([]byte(c.accessKeySecret), []byte(stringToSign))

	// 4. Authorization 头
	return fmt.Sprintf("ACS3-HMAC-SHA256 Credential=%s,SignedHeaders=%s,Signature=%s",
		c.accessKeyID, signedHeaders.String(), signature)
}

// call 调用 green-cip RPC 风格 API。
func (c *AliyunCIPClient) call(ctx context.Context, action string, body interface{}) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request body: %w", err)
	}

	query := url.Values{}
	query.Set("Action", action)
	query.Set("Version", cipAPIVersion)
	query.Set("Format", "json")

	nonce := randomNonce()
	ts := time.Now().UTC().Format("2006-01-02T15:04:05Z")

	headers := map[string]string{
		"host":                  c.endpoint,
		"x-acs-action":          action,
		"x-acs-version":         cipAPIVersion,
		"x-acs-date":            ts,
		"x-acs-signature-nonce": nonce,
		"content-type":          "application/json",
		"accept":                "application/json",
	}

	auth := c.sign("POST", "/", query, headers, payload)

	reqURL := fmt.Sprintf("https://%s/?%s", c.endpoint, canonicalQueryString(query))
	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", auth)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call %s: %w", action, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s response: %w", action, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s http %d: %s", action, resp.StatusCode, string(data))
	}
	return data, nil
}

// ─── 响应类型 ───

type cipBaseResponse struct {
	Code      int             `json:"Code"`
	Msg       string          `json:"Msg"`
	RequestId string          `json:"RequestId"`
	Data      json.RawMessage `json:"Data"`
}

type cipImageSubmitData struct {
	ReqId  string `json:"ReqId"`
	DataId string `json:"DataId"`
}

type cipVideoSubmitData struct {
	TaskId string `json:"TaskId"`
	DataId string `json:"DataId"`
}

type cipImageResultData struct {
	DataId    string          `json:"DataId"`
	RiskLevel string          `json:"RiskLevel"`
	Result    []cipResultItem `json:"Result"`
}

type cipVideoResultData struct {
	DataId      string          `json:"DataId"`
	TaskId      string          `json:"TaskId"`
	RiskLevel   string          `json:"RiskLevel"`
	Code        string          `json:"Code"` // "200" = done, "280" = in progress
	FrameResult *cipFrameResult `json:"FrameResult,omitempty"`
}

type cipResultItem struct {
	Label       string  `json:"Label"`
	Confidence  float64 `json:"Confidence"`
	Description string  `json:"Description"`
}

type cipFrameResult struct {
	FrameNum      int               `json:"FrameNum"`
	RiskLevel     string            `json:"RiskLevel"`
	FrameSummarys []cipFrameSummary `json:"FrameSummarys,omitempty"`
}

type cipFrameSummary struct {
	Label    string `json:"Label"`
	LabelSum int    `json:"LabelSum"`
}

// ─── 图片异步审核 ───

// ImageAsyncSubmit 提交图片异步审核任务，返回 ReqId（用于查询结果）。
func (c *AliyunCIPClient) ImageAsyncSubmit(ctx context.Context, service, imageURL, dataID string, maxFrames, interval int, callbackURL, seed string) (reqID string, err error) {
	sp := map[string]interface{}{
		"imageUrl": imageURL,
	}
	if dataID != "" {
		sp["dataId"] = dataID
	}
	if maxFrames > 0 {
		sp["maxFrameNum"] = maxFrames
	}
	if interval > 0 {
		sp["interval"] = interval
	}
	if callbackURL != "" {
		sp["callback"] = callbackURL
	}
	if seed != "" {
		sp["seed"] = seed
	}
	spJSON, _ := json.Marshal(sp)

	body := map[string]interface{}{
		"Service":           service,
		"ServiceParameters": string(spJSON),
	}

	data, err := c.call(ctx, "ImageAsyncModeration", body)
	if err != nil {
		return "", err
	}
	var resp cipBaseResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse image async submit response: %w", err)
	}
	if resp.Code != 200 {
		return "", fmt.Errorf("image async submit failed: code=%d msg=%s (service=%s)", resp.Code, resp.Msg, service)
	}
	var d cipImageSubmitData
	if err := json.Unmarshal(resp.Data, &d); err != nil {
		return "", fmt.Errorf("parse image async submit data: %w", err)
	}
	return d.ReqId, nil
}

// ImageAsyncResult 查询图片异步审核结果。返回 RiskLevel 和标签列表。
// code=280 表示检测中，code=200 表示检测完成。
func (c *AliyunCIPClient) ImageAsyncResult(ctx context.Context, reqID string) (done bool, riskLevel string, labels []string, confidence float64, err error) {
	body := map[string]interface{}{
		"ReqId": reqID,
	}
	data, err := c.call(ctx, "DescribeImageModerationResult", body)
	if err != nil {
		return false, "", nil, 0, err
	}
	var resp cipBaseResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return false, "", nil, 0, fmt.Errorf("parse image result response: %w", err)
	}
	if resp.Code != 200 {
		return false, "", nil, 0, fmt.Errorf("image result query failed: code=%d msg=%s", resp.Code, resp.Msg)
	}
	var d cipImageResultData
	if err := json.Unmarshal(resp.Data, &d); err != nil {
		return false, "", nil, 0, fmt.Errorf("parse image result data: %w", err)
	}
	for _, r := range d.Result {
		if r.Label != "" && r.Label != "nonLabel" {
			labels = append(labels, r.Label)
		}
		if r.Confidence > confidence {
			confidence = r.Confidence
		}
	}
	return true, d.RiskLevel, labels, confidence, nil
}

// ─── 视频异步审核 ───

// VideoAsyncSubmit 提交视频异步审核任务，返回 TaskId。
func (c *AliyunCIPClient) VideoAsyncSubmit(ctx context.Context, service, videoURL, dataID, callbackURL, seed, offline string) (taskID string, err error) {
	sp := map[string]interface{}{
		"url": videoURL,
	}
	if dataID != "" {
		sp["dataId"] = dataID
	}
	if callbackURL != "" {
		sp["callback"] = callbackURL
	}
	if seed != "" {
		sp["seed"] = seed
	}
	if offline != "" {
		sp["offline"] = offline
	}
	spJSON, _ := json.Marshal(sp)

	body := map[string]interface{}{
		"Service":           service,
		"ServiceParameters": string(spJSON),
	}

	data, err := c.call(ctx, "VideoModeration", body)
	if err != nil {
		return "", err
	}
	var resp cipBaseResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse video submit response: %w", err)
	}
	if resp.Code != 200 {
		return "", fmt.Errorf("video submit failed: code=%d msg=%s (service=%s)", resp.Code, resp.Msg, service)
	}
	var d cipVideoSubmitData
	if err := json.Unmarshal(resp.Data, &d); err != nil {
		return "", fmt.Errorf("parse video submit data: %w", err)
	}
	return d.TaskId, nil
}

// VideoAsyncResult 查询视频异步审核结果。
// code=280 表示检测中，code=200 表示检测完成。
func (c *AliyunCIPClient) VideoAsyncResult(ctx context.Context, service, taskID string) (done bool, riskLevel string, labels []string, confidence float64, err error) {
	spJSON, _ := json.Marshal(map[string]string{"taskId": taskID})
	body := map[string]interface{}{
		"Service":           service,
		"ServiceParameters": string(spJSON),
	}
	data, err := c.call(ctx, "VideoModerationResult", body)
	if err != nil {
		return false, "", nil, 0, err
	}
	var resp cipBaseResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return false, "", nil, 0, fmt.Errorf("parse video result response: %w", err)
	}
	if resp.Code != 200 {
		return false, "", nil, 0, fmt.Errorf("video result query failed: code=%d msg=%s", resp.Code, resp.Msg)
	}
	var d cipVideoResultData
	if err := json.Unmarshal(resp.Data, &d); err != nil {
		return false, "", nil, 0, fmt.Errorf("parse video result data: %w", err)
	}
	// code=280 表示检测中
	if d.Code == "280" {
		return false, "", nil, 0, nil
	}
	riskLevel = d.RiskLevel
	if d.FrameResult != nil {
		for _, fs := range d.FrameResult.FrameSummarys {
			if fs.Label != "" {
				labels = append(labels, fs.Label)
			}
		}
	}
	return true, riskLevel, labels, confidence, nil
}

// ─── 轮询辅助 ───

// PollImageResult 轮询图片审核结果，直到完成或超时。
func (c *AliyunCIPClient) PollImageResult(ctx context.Context, reqID string, interval time.Duration, timeout time.Duration) (riskLevel string, labels []string, confidence float64, err error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", nil, 0, ctx.Err()
		case <-time.After(interval):
		}
		done, rl, lbls, conf, e := c.ImageAsyncResult(ctx, reqID)
		if e != nil {
			return "", nil, 0, e
		}
		if done {
			return rl, lbls, conf, nil
		}
	}
	return "", nil, 0, fmt.Errorf("image moderation polling timeout after %v", timeout)
}

// PollVideoResult 轮询视频审核结果，直到完成或超时。
func (c *AliyunCIPClient) PollVideoResult(ctx context.Context, service, taskID string, interval time.Duration, timeout time.Duration) (riskLevel string, labels []string, confidence float64, err error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", nil, 0, ctx.Err()
		case <-time.After(interval):
		}
		done, rl, lbls, conf, e := c.VideoAsyncResult(ctx, service, taskID)
		if e != nil {
			return "", nil, 0, e
		}
		if done {
			return rl, lbls, conf, nil
		}
	}
	return "", nil, 0, fmt.Errorf("video moderation polling timeout after %v", timeout)
}

// RiskLevelToDecision 将阿里云 RiskLevel 转换为审核 Decision。
func RiskLevelToDecision(riskLevel string) Decision {
	switch riskLevel {
	case "high":
		return DecisionBlocked
	case "medium":
		return DecisionReview
	case "low", "none":
		return DecisionApproved
	default:
		return DecisionReview
	}
}
