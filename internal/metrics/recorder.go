package metrics

import (
	"sort"
	"sync"
	"time"
)

const defaultHistoryLimit = 500

// Request contains privacy-safe metadata from one gateway request.
type Request struct {
	ID            string    `json:"id"`
	Method        string    `json:"method"`
	Path          string    `json:"path"`
	KeyID         string    `json:"keyId"`
	Status        int       `json:"status"`
	DurationMS    int64     `json:"durationMs"`
	RetryAttempts int32     `json:"retryAttempts"`
	At            time.Time `json:"at"`
}

type Snapshot struct {
	TotalRequests     uint64    `json:"totalRequests"`
	RequestsPerSecond float64   `json:"requestsPerSecond"`
	Recent            []Request `json:"recent"`
}

type Recorder struct {
	mu      sync.RWMutex
	limit   int
	total   uint64
	recent  []Request
	buckets [60]rateBucket
	now     func() time.Time
}

type rateBucket struct {
	second int64
	count  uint64
}

func NewRecorder(limit int) *Recorder {
	if limit < 1 {
		limit = defaultHistoryLimit
	}
	return &Recorder{limit: limit, now: time.Now}
}

func (r *Recorder) Record(request Request) {
	if request.At.IsZero() {
		request.At = r.now()
	}
	// Paths are supplied by the proxy as URL.Path, never RequestURI or RawQuery.
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total++
	second := request.At.Unix()
	bucketIndex := second % int64(len(r.buckets))
	if bucketIndex < 0 {
		bucketIndex += int64(len(r.buckets))
	}
	bucket := &r.buckets[bucketIndex]
	if bucket.second != second {
		bucket.second, bucket.count = second, 0
	}
	bucket.count++
	r.recent = append(r.recent, request)
	if overflow := len(r.recent) - r.limit; overflow > 0 {
		copy(r.recent, r.recent[overflow:])
		r.recent = r.recent[:r.limit]
	}
}

func (r *Recorder) Snapshot() Snapshot {
	now := r.now()
	r.mu.RLock()
	defer r.mu.RUnlock()
	recent := append([]Request{}, r.recent...)
	requestsLastMinute := uint64(0)
	for _, bucket := range r.buckets {
		age := now.Unix() - bucket.second
		if bucket.count > 0 && age >= 0 && age < int64(len(r.buckets)) {
			requestsLastMinute += bucket.count
		}
	}
	sort.Slice(recent, func(i, j int) bool { return recent[i].At.After(recent[j].At) })
	return Snapshot{
		TotalRequests:     r.total,
		RequestsPerSecond: float64(requestsLastMinute) / float64(len(r.buckets)),
		Recent:            recent,
	}
}
