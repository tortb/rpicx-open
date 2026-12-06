package oauth

import (
	"net/http"
	"testing"
)

type runtimeProvider struct{}

func (runtimeProvider) Begin(StateStore) (Authorization, error) {
	return Authorization{URL: "https://example.test"}, nil
}
func TestRuntimeDisablesProviderImmediately(t *testing.T) {
	runtime := NewRuntime()
	provider := runtimeProvider{}
	runtime.Set(RuntimeConfig{Google: provider})
	got, _ := runtime.Provider("google")
	if got == nil {
		t.Fatal("expected enabled provider")
	}
	runtime.Set(RuntimeConfig{})
	got, _ = runtime.Provider("google")
	if got != nil {
		t.Fatal("expected provider to be disabled")
	}
	_ = http.MethodGet
}
