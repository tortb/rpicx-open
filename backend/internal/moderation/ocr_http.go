package moderation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type HTTPTextOCR struct {
	endpoint, token string
	client          *http.Client
}

func NewHTTPTextOCR(endpoint, token string, client *http.Client) (*HTTPTextOCR, error) {
	if endpoint == "" || token == "" {
		return nil, errors.New("OCR endpoint and token are required")
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &HTTPTextOCR{endpoint: endpoint, token: token, client: client}, nil
}
func (o *HTTPTextOCR) ExtractText(image []byte) (string, error) {
	request, err := http.NewRequest(http.MethodPost, o.endpoint, bytes.NewReader(image))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+o.token)
	request.Header.Set("Content-Type", "image/jpeg")
	response, err := o.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return "", fmt.Errorf("OCR status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	return parsed.Text, nil
}

var _ OCRProvider = (*HTTPTextOCR)(nil)
