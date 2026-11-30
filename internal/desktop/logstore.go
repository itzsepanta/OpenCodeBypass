package desktop

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type logStore struct {
	mu      sync.RWMutex
	limit   int
	entries []LogEntry
}

func newLogStore(limit int) *logStore {
	return &logStore{limit: limit}
}

func (s *logStore) Add(entry LogEntry) {
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.ID != "" {
		for i := len(s.entries) - 1; i >= 0; i-- {
			if s.entries[i].ID == entry.ID && s.entries[i].Message == entry.Message {
				s.entries[i] = entry
				return
			}
		}
	}
	s.entries = append(s.entries, entry)
	if overflow := len(s.entries) - s.limit; overflow > 0 {
		copy(s.entries, s.entries[overflow:])
		s.entries = s.entries[:s.limit]
	}
}

func (s *logStore) Snapshot() []LogEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries := make([]LogEntry, len(s.entries))
	for i := range s.entries {
		entries[len(entries)-1-i] = s.entries[i]
	}
	return entries
}

func (s *logStore) Handler(level slog.Level) slog.Handler {
	return &storeHandler{store: s, level: level}
}

type storeHandler struct {
	store  *logStore
	level  slog.Level
	attrs  []slog.Attr
	groups []string
}

func (h *storeHandler) Enabled(_ context.Context, level slog.Level) bool { return level >= h.level }

func (h *storeHandler) Handle(_ context.Context, record slog.Record) error {
	entry := LogEntry{At: record.Time, Level: record.Level.String(), Message: record.Message}
	attrs := append([]slog.Attr(nil), h.attrs...)
	record.Attrs(func(attr slog.Attr) bool {
		attrs = append(attrs, attr)
		return true
	})
	for _, attr := range attrs {
		switch attr.Key {
		case "request_id":
			entry.RequestID = attr.Value.String()
			entry.ID = entry.RequestID
		case "method":
			entry.Method = attr.Value.String()
		case "path":
			entry.Path = attr.Value.String()
		case "key_id":
			entry.KeyID = attr.Value.String()
		case "status":
			entry.Status = int(attr.Value.Int64())
		case "upstream_headers_ms":
			entry.DurationMS = attr.Value.Int64()
		case "retry_attempts":
			entry.RetryAttempts = int(attr.Value.Int64())
		}
	}
	h.store.Add(entry)
	return nil
}

func (h *storeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &clone
}

func (h *storeHandler) WithGroup(name string) slog.Handler {
	clone := *h
	clone.groups = append(append([]string(nil), h.groups...), name)
	return &clone
}
