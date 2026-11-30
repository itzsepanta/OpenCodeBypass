package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
)

func TestHandlerObserverReportsSanitizedRequest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "limited")
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	manager := keys.NewMemoryManager()
	key, err := manager.Add("private-upstream-secret")
	if err != nil {
		t.Fatal(err)
	}
	var event RequestEvent
	handler := NewHandlerWithObserver(target, manager, http.DefaultTransport, nil, func(got RequestEvent) { event = got })
	req := httptest.NewRequest(http.MethodGet, "http://localhost/v1/models?token=do-not-record", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusTooManyRequests || event.Status != http.StatusTooManyRequests {
		t.Fatalf("response/event status = %d/%d", response.Code, event.Status)
	}
	if event.KeyID != key.ID || event.Method != http.MethodGet || event.Path != "/v1/models" || event.RequestID == "" {
		t.Fatalf("unexpected observed request: %+v", event)
	}
	if event.Duration < 0 || event.RetryAttempts != 0 {
		t.Fatalf("invalid timing/retries: %+v", event)
	}
}
