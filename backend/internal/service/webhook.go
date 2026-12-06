package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/rpicx-open/backend/internal/security"
)

type WebhookEvent struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	AssetID   string                 `json:"asset_id"`
	UserID    string                 `json:"user_id"`
	Timestamp int64                  `json:"timestamp"`
	Data      map[string]interface{} `json:"data,omitempty"`
}
type Webhook struct {
	URL     string
	Secret  string
	Enabled bool
}
type WebhookSender struct {
	client            *http.Client
	maxAttempts       int
	backoff           time.Duration
	skipURLValidation bool
}

func NewWebhookSender(client *http.Client, maxAttempts int, backoff time.Duration) *WebhookSender {
	return newWebhookSender(client, maxAttempts, backoff, false)
}

func NewWebhookSenderSkipValidation(client *http.Client, maxAttempts int, backoff time.Duration) *WebhookSender {
	return newWebhookSender(client, maxAttempts, backoff, true)
}

func newWebhookSender(client *http.Client, maxAttempts int, backoff time.Duration, skipValidation bool) *WebhookSender {
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		transport.DialContext = safeWebhookDialContext
		client = &http.Client{
			Transport: transport,
			Timeout:   15 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	if backoff <= 0 {
		backoff = 100 * time.Millisecond
	}
	return &WebhookSender{client: client, maxAttempts: maxAttempts, backoff: backoff, skipURLValidation: skipValidation}
}

func safeWebhookDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, resolved := range addresses {
		ip := resolved.Unmap()
		if security.BlockedAddress(ip) {
			continue
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}
	return nil, errors.New("webhook destination has no allowed address")
}
func (s *WebhookSender) Send(ctx context.Context, hook Webhook, event WebhookEvent) error {
	if hook.URL == "" || hook.Secret == "" {
		return errors.New("webhook URL and secret are required")
	}
	if !s.skipURLValidation {
		if err := security.ValidateWebhookURL(ctx, hook.URL); err != nil {
			return err
		}
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	signature := signWebhook(hook.Secret, event.Timestamp, body)
	var last error
	for attempt := 0; attempt < s.maxAttempts; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Webhook-Signature", signature)
		request.Header.Set("X-Webhook-Event", event.Type)
		request.Header.Set("X-Webhook-Timestamp", strconv.FormatInt(event.Timestamp, 10))
		response, err := s.client.Do(request)
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return nil
			}
			err = fmt.Errorf("webhook status %d", response.StatusCode)
		}
		last = err
		if attempt+1 < s.maxAttempts {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.backoff * time.Duration(1<<attempt)):
			}
		}
	}
	return last
}
func signWebhook(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
func VerifyWebhookSignature(secret string, body []byte, signature string) bool {
	var event WebhookEvent
	if json.Unmarshal(body, &event) != nil || event.Timestamp == 0 {
		return false
	}
	// 新鲜度窗口：拒绝 ±5 分钟之外的时间戳，避免签名被重放
	if diff := time.Since(time.Unix(event.Timestamp, 0)); diff > 5*time.Minute || diff < -5*time.Minute {
		return false
	}
	expected := signWebhook(secret, event.Timestamp, body)
	return hmac.Equal([]byte(expected), []byte(signature))
}
