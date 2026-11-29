package proxy

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
)

func newHandlerFixture(t *testing.T, target string, secrets ...string) (http.Handler, *keys.MemoryManager, *bytes.Buffer) {
	t.Helper()
	targetURL, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	manager := keys.NewMemoryManager()
	for _, secret := range secrets {
		if _, err := manager.Add(secret); err != nil {
			t.Fatal(err)
		}
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return NewHandler(targetURL, manager, http.DefaultTransport, logger), manager, &logs
}

func TestHandlerRewritesAuthorizationAndPreservesRequest(t *testing.T) {
	const upstreamKey = "upstream-secret"
	expectedHost := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+upstreamKey {
			t.Errorf("upstream authorization = %q", got)
		}
		if r.URL.Path != "/prefix/v1/models" || r.URL.RawQuery != "limit=2" {
			t.Errorf("upstream URL = %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if want := <-expectedHost; r.Host != want {
			t.Errorf("upstream Host = %q, want %q", r.Host, want)
		}
		if got := r.Header.Get("X-Client-Test"); got != "preserved" {
			t.Errorf("ordinary header = %q", got)
		}
		w.Header().Set("X-Upstream-Test", "preserved-response")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()
	upstreamURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	expectedHost <- upstreamURL.Host
	handler, _, _ := newHandlerFixture(t, upstream.URL+"/prefix", upstreamKey)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/v1/models?limit=2", nil)
	req.Header.Set("Authorization", "Bearer client-side-value")
	req.Header.Set("X-Client-Test", "preserved")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusCreated || recorder.Body.String() != `{"ok":true}` || recorder.Header().Get("X-Upstream-Test") != "preserved-response" {
		t.Fatalf("response = %d headers=%v body=%q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestHandlerConnectionHeaderCannotStripUpstreamAuthorization(t *testing.T) {
	const upstreamKey = "configured-upstream-key"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+upstreamKey {
			t.Errorf("upstream authorization = %q, want configured bearer", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL, upstreamKey)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/v1/models", nil)
	req.Header.Set("Connection", "Authorization")
	req.Header.Set("Authorization", "Bearer caller-value")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
}

func TestHandlerRemovesUntrustedForwardedHeaders(t *testing.T) {
	forwardedHeaders := []string{
		"Forwarded",
		"X-Forwarded-For",
		"X-Forwarded-Host",
		"X-Forwarded-Proto",
		"X-Forwarded-Custom",
		"X-Real-IP",
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, name := range forwardedHeaders {
			if got := r.Header.Get(name); got != "" {
				t.Errorf("untrusted %s reached upstream: %q", name, got)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL, "test-upstream-key")
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/v1/models", nil)
	for _, name := range forwardedHeaders {
		req.Header.Set(name, "forged-value")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
}

func TestHandlerRemovesHopByHopHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Connection") != "" || r.Header.Get("X-Remove") != "" {
			t.Errorf("hop-by-hop headers reached upstream: %v", r.Header)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL, "test-upstream-key")
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/v1/models", nil)
	req.Header.Set("Connection", "X-Remove")
	req.Header.Set("X-Remove", "should-not-forward")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
}

func TestHandlerReturns401UnchangedAndInvalidatesProducingKey(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls++
		w.Header().Set("Content-Type", "application/problem+json")
		w.Header().Set("X-Upstream-Error", "invalid-key")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"invalid key"}`)
	}))
	defer upstream.Close()
	handler, manager, logs := newHandlerFixture(t, upstream.URL, "only-upstream-key")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", strings.NewReader(`{"model":"demo"}`)))
	if recorder.Code != http.StatusUnauthorized || recorder.Body.String() != `{"error":"invalid key"}` || recorder.Header().Get("X-Upstream-Error") != "invalid-key" {
		t.Fatalf("upstream response was not preserved: status=%d headers=%v body=%q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if _, err := manager.Next(); err != keys.ErrNoActiveKeys {
		t.Fatalf("key remained eligible after 401: %v", err)
	}
	if upstreamCalls != 1 {
		t.Fatalf("upstream calls = %d, want 1", upstreamCalls)
	}
	if !strings.Contains(logs.String(), "API key marked invalid") || strings.Contains(logs.String(), "only-upstream-key") {
		t.Fatalf("key-state log missing or leaked secret: %s", logs.String())
	}
}

func TestHandlerReturns429UnchangedWithoutRetry(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls++
		w.Header().Set("Retry-After", "17")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":"slow down"}`)
	}))
	defer upstream.Close()
	handler, manager, _ := newHandlerFixture(t, upstream.URL, "only-upstream-key")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://localhost/v1/models", nil))
	if recorder.Code != http.StatusTooManyRequests || recorder.Body.String() != `{"error":"slow down"}` || recorder.Header().Get("Retry-After") != "17" {
		t.Fatalf("429 was changed: status=%d headers=%v body=%q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if upstreamCalls != 1 {
		t.Fatalf("upstream calls = %d, want 1", upstreamCalls)
	}
	if _, err := manager.Next(); err != nil {
		t.Fatalf("429 unexpectedly invalidated the key: %v", err)
	}
}

func TestHandlerReturnsLocal503WithoutActiveKeys(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { upstreamCalls++ }))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://localhost/v1/models", nil))
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "no active API keys") || upstreamCalls != 0 {
		t.Fatalf("empty-key response = status %d body %q upstream calls %d", recorder.Code, recorder.Body.String(), upstreamCalls)
	}
}

func TestHandlerLogsDoNotContainSecrets(t *testing.T) {
	const key = "secret-upstream-key-value"
	const query = "private-query-value"
	const body = "private-request-body-value"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	handler, _, logs := newHandlerFixture(t, upstream.URL, key)
	req := httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions?token="+query, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	for _, sensitive := range []string{key, query, body, "Bearer " + key} {
		if strings.Contains(logs.String(), sensitive) {
			t.Fatalf("log leaked sensitive value %q: %s", sensitive, logs.String())
		}
	}
}

func TestHandlerSSEFlushesBeforeUpstreamCompletes(t *testing.T) {
	firstEventWritten := make(chan struct{})
	releaseUpstream := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("upstream ResponseWriter does not implement http.Flusher")
			return
		}
		_, _ = io.WriteString(w, "data: first\n\n")
		flusher.Flush()
		close(firstEventWritten)
		<-releaseUpstream
		_, _ = io.WriteString(w, "data: second\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL, "test-key")
	gateway := httptest.NewServer(handler)
	defer gateway.Close()
	defer close(releaseUpstream)

	responseChannel := make(chan *http.Response, 1)
	errorChannel := make(chan error, 1)
	go func() {
		resp, err := gateway.Client().Get(gateway.URL + "/v1/chat/completions")
		if err != nil {
			errorChannel <- err
			return
		}
		responseChannel <- resp
	}()

	var resp *http.Response
	select {
	case resp = <-responseChannel:
	case err := <-errorChannel:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SSE response headers")
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("Content-Type = %q", resp.Header.Get("Content-Type"))
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", resp.StatusCode)
	}
	lineChannel := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(resp.Body).ReadString('\n')
		lineChannel <- line
	}()
	select {
	case line := <-lineChannel:
		if line != "data: first\n" {
			t.Fatalf("first SSE line = %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first SSE event was not flushed while upstream remained open")
	}
	select {
	case <-firstEventWritten:
	default:
		t.Fatal("upstream did not emit the first SSE event")
	}
}

func TestHandlerWebSocketUpgradePassesThrough(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			t.Errorf("Upgrade header = %q", r.Header.Get("Upgrade"))
		}
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack upstream connection: %v", err)
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		if err := rw.Flush(); err != nil {
			_ = conn.Close()
			return
		}
		go func() {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}()
	}))
	defer upstream.Close()
	handler, _, _ := newHandlerFixture(t, upstream.URL, "test-key")
	gateway := httptest.NewServer(handler)
	defer gateway.Close()
	gatewayURL, err := url.Parse(gateway.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", gatewayURL.Host, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = fmt.Fprintf(conn, "GET /v1/chat/completions HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n", gatewayURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade status = %d", resp.StatusCode)
	}
	frame := []byte{0x81, 0x04, 'p', 'i', 'n', 'g'}
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, len(frame))
	if _, err := io.ReadFull(reader, echo); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(echo, frame) {
		t.Fatalf("echoed frame = %v, want %v", echo, frame)
	}
}
