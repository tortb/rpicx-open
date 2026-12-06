package audit

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rpicx-open/backend/internal/security"
)

// Sink 是日志二次分流的扩展点：后续接入独立日志服务器时只需再实现一个 Sink，
// 业务代码与日志表结构都不用改。
type Sink interface {
	Name() string
	Write(ctx context.Context, batch []SunkRow) error
}

type SunkRow struct {
	Table string
	Row   interface{}
}

// HTTPForwarder 以 gzip JSONL 批量推送到外部日志服务；失败只计数并记录，不影响主流程。
type HTTPForwarder struct {
	endpoint string
	token    string
	client   *http.Client
	sent     atomic.Int64
	failed   atomic.Int64
}

func NewHTTPForwarder(endpoint, token string) *HTTPForwarder {
	endpoint = strings.TrimSpace(endpoint)
	// 出口加固（审查 L10）：目标必须是 https（http 仅放行回环，供本机调试），
	// 走带私网拦截的拨号层，且不跟随任何跳转。
	if endpoint != "" && !forwardEndpointAllowed(endpoint) {
		log.Printf("LOG_FORWARD_URL rejected: endpoint must be https (http only allowed for loopback)")
		endpoint = ""
	}
	client := security.GuardedHTTPClient(10 * time.Second)
	client.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		return fmt.Errorf("log forward must not follow redirects (to %s)", req.URL.Redacted())
	}
	return &HTTPForwarder{
		endpoint: endpoint,
		token:    token,
		client:   client,
	}
}

// forwardEndpointAllowed 校验外发日志地址：https 一律允许；http 只允许回环主机。
func forwardEndpointAllowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" {
		return false
	}
	if strings.EqualFold(u.Scheme, "https") {
		return true
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func (f *HTTPForwarder) Name() string { return "http-forwarder" }

func (f *HTTPForwarder) Stats() (int64, int64) { return f.sent.Load(), f.failed.Load() }

// Enabled 报告是否配置了外部日志服务（LOG_FORWARD_URL）。
func (f *HTTPForwarder) Enabled() bool { return f != nil && f.endpoint != "" }

func (f *HTTPForwarder) Write(ctx context.Context, batch []SunkRow) error {
	if !f.Enabled() || len(batch) == 0 {
		return nil
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	enc := json.NewEncoder(gz)
	for _, item := range batch {
		payload, err := marshalSunkRow(item)
		if err != nil {
			f.failed.Add(1)
			continue
		}
		if err := enc.Encode(payload); err != nil {
			f.failed.Add(1)
			return err
		}
	}
	if err := gz.Close(); err != nil {
		f.failed.Add(1)
		return err
	}
	if buf.Len() == 0 {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpoint, bytes.NewReader(buf.Bytes()))
	if err != nil {
		f.failed.Add(1)
		return err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("X-Rpicx-Log-Count", fmt.Sprint(len(batch)))
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		f.failed.Add(1)
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		f.failed.Add(1)
		return fmt.Errorf("log forward to %s returned %d", f.endpoint, resp.StatusCode)
	}
	f.sent.Add(int64(len(batch)))
	return nil
}

type sunkPayload struct {
	Table string      `json:"table"`
	Row   interface{} `json:"row"`
}

func marshalSunkRow(item SunkRow) (sunkPayload, error) {
	raw, err := json.Marshal(item.Row)
	if err != nil {
		return sunkPayload{}, err
	}
	var generic interface{}
	if err := json.Unmarshal(raw, &generic); err != nil {
		return sunkPayload{}, err
	}
	// 出口再脱敏一次：外部日志服务不在我们的保留策略管辖范围内
	return sunkPayload{Table: item.Table, Row: Sanitize(generic)}, nil
}
