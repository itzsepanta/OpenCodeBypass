package keys

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func addKey(t *testing.T, manager *MemoryManager, secret string) KeyInfo {
	t.Helper()
	info, err := manager.Add(secret)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestManagerRoundRobinOrder(t *testing.T) {
	manager := NewMemoryManager()
	first := addKey(t, manager, "key-one-secret")
	second := addKey(t, manager, "key-two-secret")
	third := addKey(t, manager, "key-three-secret")
	for _, wantID := range []string{first.ID, second.ID, third.ID, first.ID} {
		got, err := manager.Next()
		if err != nil || got.ID != wantID {
			t.Fatalf("Next() = (%q, %v), want key %q", got.ID, err, wantID)
		}
	}
}

func TestManagerRejectsEmptyAndDuplicateKeys(t *testing.T) {
	manager := NewMemoryManager()
	for _, secret := range []string{"", " \t\n", " padded ", "with\nlinebreak"} {
		if _, err := manager.Add(secret); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Add(%q) error = %v, want ErrInvalidKey", secret, err)
		}
	}
	addKey(t, manager, "duplicate-key")
	if _, err := manager.Add("duplicate-key"); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("duplicate Add error = %v, want ErrDuplicateKey", err)
	}
}

func TestManagerRemoveAndInvalidKeyExclusion(t *testing.T) {
	manager := NewMemoryManager()
	first := addKey(t, manager, "first-secret")
	second := addKey(t, manager, "second-secret")
	if err := manager.Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.Remove(first.ID); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("second Remove error = %v, want ErrKeyNotFound", err)
	}
	got, err := manager.Next()
	if err != nil || got.ID != second.ID {
		t.Fatalf("removed key selected: got=%+v err=%v", got, err)
	}
	manager.ObserveResult(second.ID, http.StatusUnauthorized)
	if _, err := manager.Next(); !errors.Is(err, ErrNoActiveKeys) {
		t.Fatalf("Next after 401 error = %v, want ErrNoActiveKeys", err)
	}
	if snapshot := manager.Snapshot(); len(snapshot) != 1 || snapshot[0].Status != StatusInvalid {
		t.Fatalf("snapshot after 401 = %+v", snapshot)
	}
}

func TestObserveResultOnlyInvalidatesMatchingKeyOn401(t *testing.T) {
	manager := NewMemoryManager()
	first := addKey(t, manager, "first-secret")
	second := addKey(t, manager, "second-secret")
	manager.ObserveResult(first.ID, http.StatusTooManyRequests)
	manager.ObserveResult("not-a-key", http.StatusUnauthorized)
	got, err := manager.Next()
	if err != nil || got.ID != first.ID {
		t.Fatalf("429 or unknown ID changed eligibility: got=%+v err=%v", got, err)
	}
	manager.ObserveResult(first.ID, http.StatusUnauthorized)
	got, err = manager.Next()
	if err != nil || got.ID != second.ID {
		t.Fatalf("401 did not exclude its key: got=%+v err=%v", got, err)
	}
}

func TestManagerSnapshotMasksSecrets(t *testing.T) {
	manager := NewMemoryManager()
	secrets := []string{"long-secret-value", "tiny"}
	for _, secret := range secrets {
		addKey(t, manager, secret)
	}
	for _, info := range manager.Snapshot() {
		for _, secret := range secrets {
			if strings.Contains(info.Masked, secret) {
				t.Fatalf("snapshot leaked secret %q in %q", secret, info.Masked)
			}
		}
		if info.Masked == "" || info.Status != StatusActive {
			t.Fatalf("unexpected key info: %+v", info)
		}
	}
}

func TestManagerConcurrentOperations(t *testing.T) {
	manager := NewMemoryManager()
	addKey(t, manager, "permanent-key")
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				info, err := manager.Add("temporary-" + string(rune('A'+worker)) + "-" + string(rune('a'+i%26)) + "-" + strings.Repeat("x", i+1))
				if err == nil {
					manager.ObserveResult(info.ID, http.StatusOK)
					_ = manager.Remove(info.ID)
				}
				_, _ = manager.Next()
				_ = manager.Snapshot()
			}
		}(worker)
	}
	wg.Wait()
	if got := manager.Snapshot(); len(got) != 1 || got[0].Status != StatusActive {
		t.Fatalf("unexpected final state after concurrent operations: %+v", got)
	}
}
