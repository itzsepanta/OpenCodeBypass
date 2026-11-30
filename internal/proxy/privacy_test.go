package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestHandlerRedactsStreamingErrorsAndAbortsResponse(t *testing.T) {
	const sensitiveError = "private-stream-body-and-credential"
	const prefix = "data: first\n\n"
	var defaultLogs, gatewayLogs bytes.Buffer
	originalOutput := log.Writer()
	log.SetOutput(&defaultLogs)
	t.Cleanup(func() { log.SetOutput(originalOutput) })

	manager := keys.NewMemoryManager()
	if _, err := manager.Add("private-upstream-key"); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse("https://upstream.test")
	if err != nil {
		t.Fatal(err)
	}
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(io.MultiReader(strings.NewReader(prefix), iotest.ErrReader(errors.New(sensitiveError)))),
			Request:    req,
		}, nil
	})
	handler := NewHandler(target, manager, transport, testLogger(&gatewayLogs))
	req := httptest.NewRequest(http.MethodGet, "http://localhost/v1/chat/completions", nil)
	req = req.WithContext(context.WithValue(req.Context(), http.ServerContextKey, &http.Server{}))
	response := httptest.NewRecorder()
	var aborted any
	func() {
		defer func() { aborted = recover() }()
		handler.ServeHTTP(response, req)
	}()
	if aborted != http.ErrAbortHandler {
		t.Fatalf("stream failure did not abort the HTTP response: %v", aborted)
	}
	if response.Body.String() != prefix {
		t.Fatalf("streamed prefix = %q, want %q", response.Body.String(), prefix)
	}
	if strings.Contains(defaultLogs.String()+gatewayLogs.String(), sensitiveError) {
		t.Fatal("streaming error leaked sensitive data into logs")
	}
	if defaultLogs.Len() != 0 || !strings.Contains(gatewayLogs.String(), "proxy transport error") {
		t.Fatalf("sanitized error missing or default logger used: gateway=%q default=%q", gatewayLogs.String(), defaultLogs.String())
	}
}
