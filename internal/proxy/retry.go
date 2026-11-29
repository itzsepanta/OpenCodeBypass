package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const retryBackoff = 20 * time.Millisecond

type retryingTransport struct {
	base     http.RoundTripper
	attempts int
	maxBody  int64
	logger   *slog.Logger
}

// NewRetryingTransport retries only positively identified connection-dial
// failures. Request bodies are replayed only when their size is known and
// within maxReplayBodyBytes.
func NewRetryingTransport(base http.RoundTripper, attempts int, maxReplayBodyBytes int64, logger *slog.Logger) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if attempts < 1 {
		attempts = 1
	}
	if maxReplayBodyBytes < 0 {
		maxReplayBodyBytes = 0
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &retryingTransport{base: base, attempts: attempts, maxBody: maxReplayBodyBytes, logger: logger}
}

func (t *retryingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	replayable, err := prepareReplayableBody(req, t.maxBody)
	if err != nil {
		return nil, err
	}

	for attempt := 1; attempt <= t.attempts; attempt++ {
		attemptRequest := req
		if attempt > 1 {
			if !replayable || req.GetBody == nil {
				return nil, errors.New("request body cannot be replayed")
			}
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			attemptRequest = req.Clone(req.Context())
			attemptRequest.Body = body
		}

		response, roundTripErr := t.base.RoundTrip(attemptRequest)
		if roundTripErr == nil {
			return response, nil
		}
		if attemptRequest.Body != nil {
			_ = attemptRequest.Body.Close()
		}
		if attempt >= t.attempts || !replayable || !isDialFailure(roundTripErr) ||
			req.Context().Err() != nil || errors.Is(roundTripErr, context.Canceled) || errors.Is(roundTripErr, context.DeadlineExceeded) {
			return nil, roundTripErr
		}

		state, hasState := requestStateFrom(req.Context())
		attrs := []any{"attempt", attempt + 1}
		if hasState {
			attrs = append(attrs, "request_id", state.requestID, "key_id", state.key.ID)
		}
		t.logger.Warn("upstream dial failed; retrying same request", attrs...)

		timer := time.NewTimer(retryBackoff)
		select {
		case <-req.Context().Done():
			if !timer.Stop() {
				<-timer.C
			}
			return nil, req.Context().Err()
		case <-timer.C:
			if hasState {
				state.retryAttempts.Add(1)
			}
		}
	}
	return nil, errors.New("upstream retry limit reached")
}

func prepareReplayableBody(req *http.Request, maxBytes int64) (bool, error) {
	if req == nil {
		return false, errors.New("request is required")
	}
	if req.Body == nil || req.Body == http.NoBody {
		req.GetBody = func() (io.ReadCloser, error) { return http.NoBody, nil }
		return true, nil
	}
	if req.ContentLength < 0 || req.ContentLength > maxBytes {
		return false, nil
	}
	if maxBytes == int64(^uint64(0)>>1) {
		return false, errors.New("replay body limit is too large")
	}

	buffered, err := io.ReadAll(io.LimitReader(req.Body, maxBytes+1))
	if err != nil {
		req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buffered), req.Body))
		return false, err
	}
	if int64(len(buffered)) > maxBytes || int64(len(buffered)) != req.ContentLength {
		req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buffered), req.Body))
		return false, nil
	}
	_ = req.Body.Close()
	body := buffered
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	return true, nil
}

func isDialFailure(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}
