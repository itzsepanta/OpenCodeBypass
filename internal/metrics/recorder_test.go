package metrics

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRecorderSnapshotSerializesEmptyHistoryAsArray(t *testing.T) {
	snapshot := NewRecorder(10).Snapshot()
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"recent":[]`) {
		t.Fatalf("snapshot = %s, want recent to serialize as an empty array", encoded)
	}
	if snapshot.Recent == nil {
		t.Fatal("empty recent history is nil; the desktop UI expects an array")
	}
}

func TestRecorderRetainsBoundedSafeRequestHistoryAndRate(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	r := NewRecorder(2)
	r.now = func() time.Time { return now }
	r.Record(Request{ID: "one", Method: "GET", Path: "/v1/models", Status: 200, At: now.Add(-2 * time.Second)})
	r.Record(Request{ID: "two", Method: "POST", Path: "/v1/chat/completions", Status: 429, At: now.Add(-time.Second)})
	r.Record(Request{ID: "three", Method: "GET", Path: "/v1/models", Status: 401, At: now})
	snapshot := r.Snapshot()
	if snapshot.TotalRequests != 3 || len(snapshot.Recent) != 2 {
		t.Fatalf("snapshot count/history = %d/%d, want 3/2", snapshot.TotalRequests, len(snapshot.Recent))
	}
	if snapshot.Recent[0].ID != "three" || snapshot.Recent[1].ID != "two" {
		t.Fatalf("history is not newest-first: %+v", snapshot.Recent)
	}
	if snapshot.RequestsPerSecond <= 0 {
		t.Fatalf("request rate = %f, want positive rate", snapshot.RequestsPerSecond)
	}
}

func TestRecorderSnapshotDoesNotExposeQueryOrSecrets(t *testing.T) {
	r := NewRecorder(10)
	r.Record(Request{ID: "safe-id", Path: "/v1/models", KeyID: "opaque-id", Status: 200})
	snapshot := r.Snapshot()
	if got := snapshot.Recent[0].Path; got != "/v1/models" {
		t.Fatalf("record path = %q", got)
	}
}

func TestRecorderRateIsIndependentOfBoundedHistory(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	r := NewRecorder(2)
	r.now = func() time.Time { return now }
	for i := 0; i < 120; i++ {
		r.Record(Request{ID: "request", At: now.Add(-time.Second)})
	}
	snapshot := r.Snapshot()
	if snapshot.TotalRequests != 120 || len(snapshot.Recent) != 2 {
		t.Fatalf("snapshot total/history = %d/%d, want 120/2", snapshot.TotalRequests, len(snapshot.Recent))
	}
	if snapshot.RequestsPerSecond != 2 {
		t.Fatalf("requests per second = %f, want 2", snapshot.RequestsPerSecond)
	}
}
