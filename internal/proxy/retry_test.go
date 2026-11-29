package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
)

type roundTripResult struct {
	status int
	err    error
}

type sequenceTransport struct {
	results     []roundTripResult
	calls       int
	authValues  []string
	requestBody [][]byte
}

func (s *sequenceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if s.calls >= len(s.results) {
		return nil, errors.New("unexpected RoundTrip call")
	}
	s.calls++
	s.authValues = append(s.authValues, req.Header.Get("Authorization"))
	result := s.results[s.calls-1]
	if result.err != nil {
		s.requestBody = append(s.requestBody, nil)
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, result.err
	}
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
	}
	s.requestBody = append(s.requestBody, body)
	return &http.Response{
		StatusCode: result.status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ok")),
		Request:    req,
	}, nil
}

func dialFailure() error {
	return &url.Error{Op: "Post", URL: "https://upstream.test", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("unreachable")}}
}

func testLogger(output io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestRetryingTransportRetriesDialFailureOnly(t *testing.T) {
	base := &sequenceTransport{results: []roundTripResult{{err: dialFailure()}, {status: http.StatusOK}}}
	var logs bytes.Buffer
	transport := NewRetryingTransport(base, 2, 8<<20, testLogger(&logs))
	state := &requestState{key: keys.Key{ID: "opaque-id", Secret: "same-key"}, requestID: "request-test"}
	ctx := context.WithValue(context.Background(), requestStateContextKey{}, state)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://upstream.test/v1/chat/completions", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer same-key")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if base.calls != 2 || string(base.requestBody[1]) != "payload" || base.authValues[0] != base.authValues[1] {
		t.Fatalf("retry mismatch: calls=%d bodies=%q auth=%q", base.calls, base.requestBody, base.authValues)
	}
	if state.retryAttempts.Load() != 1 || !strings.Contains(logs.String(), "request-test") {
		t.Fatalf("retry count/log not recorded: retries=%d logs=%q", state.retryAttempts.Load(), logs.String())
	}
}

func TestRetryingTransportDoesNotReplayUnknownOrOversizedBodies(t *testing.T) {
	for _, tc := range []struct {
		name string
		body io.Reader
	}{
		{name: "unknown length", body: strings.NewReader("payload")},
		{name: "oversized", body: bytes.NewReader(bytes.Repeat([]byte("x"), (8<<20)+1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := &sequenceTransport{results: []roundTripResult{{err: dialFailure()}, {status: http.StatusOK}}}
			transport := NewRetryingTransport(base, 2, 8<<20, testLogger(io.Discard))
			req, err := http.NewRequest(http.MethodPost, "https://upstream.test/v1/chat/completions", tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "unknown length" {
				req.ContentLength = -1
				req.GetBody = nil
			}
			_, err = transport.RoundTrip(req)
			if err == nil || base.calls != 1 {
				t.Fatalf("RoundTrip = (%v, calls %d), want one failed attempt", err, base.calls)
			}
		})
	}
}

func TestRetryingTransportDoesNotRetryNonDialOrCanceledFailures(t *testing.T) {
	readFailure := &url.Error{Op: "Post", URL: "https://upstream.test", Err: &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset")}}
	writeFailure := &url.Error{Op: "Post", URL: "https://upstream.test", Err: &net.OpError{Op: "write", Net: "tcp", Err: errors.New("connection reset")}}
	for _, tc := range []struct {
		name   string
		err    error
		cancel bool
	}{
		{name: "read", err: readFailure},
		{name: "write", err: writeFailure},
		{name: "other", err: errors.New("ambiguous failure")},
		{name: "canceled", err: dialFailure(), cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := &sequenceTransport{results: []roundTripResult{{err: tc.err}, {status: http.StatusOK}}}
			transport := NewRetryingTransport(base, 2, 8<<20, testLogger(io.Discard))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				cancel()
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://upstream.test/v1/models", nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = transport.RoundTrip(req)
			if err == nil || base.calls != 1 {
				t.Fatalf("RoundTrip = (%v, calls %d), want one failed attempt", err, base.calls)
			}
		})
	}
}

func TestRetryingTransportDoesNotRetryUpstreamStatuses(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			base := &sequenceTransport{results: []roundTripResult{{status: status}, {status: http.StatusOK}}}
			transport := NewRetryingTransport(base, 3, 8<<20, testLogger(io.Discard))
			req, err := http.NewRequest(http.MethodGet, "https://upstream.test/v1/models", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := transport.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != status || base.calls != 1 {
				t.Fatalf("status=%d calls=%d, want status %d and one call", resp.StatusCode, base.calls, status)
			}
		})
	}
}

func TestRetryingTransportRespectsAttemptLimit(t *testing.T) {
	base := &sequenceTransport{results: []roundTripResult{{err: dialFailure()}, {err: dialFailure()}, {status: http.StatusOK}}}
	transport := NewRetryingTransport(base, 2, 8<<20, testLogger(io.Discard))
	req, err := http.NewRequest(http.MethodGet, "https://upstream.test/v1/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(req); err == nil || base.calls != 2 {
		t.Fatalf("RoundTrip error=%v calls=%d, want error after two attempts", err, base.calls)
	}
}

func TestPrepareReplayableBodyKnownLength(t *testing.T) {
	req, err := http.NewRequest(http.MethodPost, "https://upstream.test", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	replayable, err := prepareReplayableBody(req, 8<<20)
	if err != nil || !replayable || req.GetBody == nil {
		t.Fatalf("prepareReplayableBody = (%v, %v), want replayable body", replayable, err)
	}
	first, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	secondBody, err := req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	defer secondBody.Close()
	second, err := io.ReadAll(secondBody)
	if err != nil || string(first) != "payload" || string(second) != "payload" {
		t.Fatalf("buffered bodies = %q / %q, err=%v", first, second, err)
	}
}

func TestRetryBackoffObservesContextCancellation(t *testing.T) {
	base := &sequenceTransport{results: []roundTripResult{{err: dialFailure()}, {status: http.StatusOK}}}
	transport := NewRetryingTransport(base, 2, 8<<20, testLogger(io.Discard))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://upstream.test/v1/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(5 * time.Millisecond)
		cancel()
	}()
	started := time.Now()
	if _, err := transport.RoundTrip(req); err == nil || base.calls != 1 || time.Since(started) > time.Second {
		t.Fatalf("RoundTrip error=%v calls=%d elapsed=%s", err, base.calls, time.Since(started))
	}
}
