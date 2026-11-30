package proxy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
)

type requestState struct {
	key           keys.Key
	requestID     string
	started       time.Time
	retryAttempts atomic.Int32
}

// RequestEvent contains sanitized metadata emitted after a gateway request.
// It intentionally excludes headers, query strings, and request/response bodies.
type RequestEvent struct {
	RequestID     string
	Method        string
	Path          string
	KeyID         string
	Status        int
	Duration      time.Duration
	RetryAttempts int32
}

type requestStateContextKey struct{}

func requestStateFrom(ctx context.Context) (*requestState, bool) {
	state, ok := ctx.Value(requestStateContextKey{}).(*requestState)
	return state, ok
}

// NewHandler creates a reverse proxy that selects one active key per request,
// replaces the caller's Authorization header, and records the producing key's
// upstream status.
func NewHandler(target *url.URL, manager keys.KeyManager, transport http.RoundTripper, logger *slog.Logger) http.Handler {
	return NewHandlerWithObserver(target, manager, transport, logger, nil)
}

// NewHandlerWithObserver creates a proxy and optionally reports privacy-safe
// request metadata to observer.
func NewHandlerWithObserver(target *url.URL, manager keys.KeyManager, transport http.RoundTripper, logger *slog.Logger, observer func(RequestEvent)) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if target == nil || manager == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeGatewayError(w, http.StatusInternalServerError, "proxy is not configured")
		})
	}

	reverseProxy := &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		ErrorLog:      log.New(proxyErrorWriter{logger: logger}, "", 0),
		Rewrite: func(proxyReq *httputil.ProxyRequest) {
			proxyReq.SetURL(target)
			proxyReq.Out.Host = target.Host
			removeUntrustedForwardedHeaders(proxyReq.Out.Header)
			if state, ok := requestStateFrom(proxyReq.Out.Context()); ok {
				proxyReq.Out.Header.Set("Authorization", "Bearer "+state.key.Secret)
			}
		},
	}
	reverseProxy.ModifyResponse = func(resp *http.Response) error {
		state, ok := requestStateFrom(resp.Request.Context())
		if !ok {
			return errors.New("request state missing from proxy context")
		}
		manager.ObserveResult(state.key.ID, resp.StatusCode)
		if resp.StatusCode == http.StatusUnauthorized {
			logger.Warn("API key marked invalid", "request_id", state.requestID, "key_id", state.key.ID)
		}
		attrs := []any{
			"request_id", state.requestID,
			"method", resp.Request.Method,
			"path", resp.Request.URL.Path,
			"key_id", state.key.ID,
			"status", resp.StatusCode,
			"upstream_headers_ms", time.Since(state.started).Milliseconds(),
			"retry_attempts", state.retryAttempts.Load(),
		}
		if observer != nil {
			observer(RequestEvent{
				RequestID: state.requestID, Method: resp.Request.Method, Path: resp.Request.URL.Path,
				KeyID: state.key.ID, Status: resp.StatusCode, Duration: time.Since(state.started),
				RetryAttempts: state.retryAttempts.Load(),
			})
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			logger.Warn("upstream response", attrs...)
		} else {
			logger.Info("upstream response", attrs...)
		}
		return nil
	}
	reverseProxy.ErrorHandler = func(w http.ResponseWriter, req *http.Request, _ error) {
		state, _ := requestStateFrom(req.Context())
		if state != nil {
			logger.Error("upstream request failed", "request_id", state.requestID, "method", req.Method,
				"path", req.URL.Path, "key_id", state.key.ID, "retry_attempts", state.retryAttempts.Load())
		}
		if observer != nil {
			event := RequestEvent{Method: req.Method, Path: req.URL.Path, Status: http.StatusBadGateway}
			if state != nil {
				event.RequestID, event.KeyID = state.requestID, state.key.ID
				event.Duration, event.RetryAttempts = time.Since(state.started), state.retryAttempts.Load()
			}
			observer(event)
		}
		writeGatewayError(w, http.StatusBadGateway, "upstream request failed")
	}

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requestID, err := newRequestID()
		if err != nil {
			writeGatewayError(w, http.StatusInternalServerError, "could not create request ID")
			return
		}
		key, err := manager.Next()
		if err != nil {
			logger.Warn("request rejected: no active API keys", "request_id", requestID, "method", req.Method, "path", req.URL.Path)
			if observer != nil {
				observer(RequestEvent{RequestID: requestID, Method: req.Method, Path: req.URL.Path, Status: http.StatusServiceUnavailable})
			}
			writeGatewayError(w, http.StatusServiceUnavailable, "no active API keys")
			return
		}
		state := &requestState{key: key, requestID: requestID, started: time.Now()}
		ctx := context.WithValue(req.Context(), requestStateContextKey{}, state)
		reverseProxy.ServeHTTP(w, req.WithContext(ctx))
	})
}

type proxyErrorWriter struct{ logger *slog.Logger }

func (w proxyErrorWriter) Write(message []byte) (int, error) {
	// ReverseProxy diagnostics can contain untrusted transport or body errors.
	// Preserve the signal without forwarding their potentially sensitive text.
	w.logger.Error("proxy transport error")
	return len(message), nil
}

func removeUntrustedForwardedHeaders(header http.Header) {
	for name := range header {
		lowerName := strings.ToLower(name)
		if lowerName == "forwarded" || lowerName == "x-real-ip" || strings.HasPrefix(lowerName, "x-forwarded-") {
			delete(header, name)
		}
	}
}

func newRequestID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func writeGatewayError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: message})
}
