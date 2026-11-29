package keys

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"unicode"
)

var (
	ErrInvalidKey   = errors.New("invalid API key")
	ErrDuplicateKey = errors.New("API key already exists")
	ErrKeyNotFound  = errors.New("API key not found")
	ErrNoActiveKeys = errors.New("no active API keys")
)

type Status string

const (
	StatusActive  Status = "active"
	StatusInvalid Status = "invalid"
)

// Key is an internal credential record. Never serialize or log its Secret.
type Key struct {
	ID     string
	Secret string
}

// KeyInfo is safe to expose in snapshots and UI-facing APIs.
type KeyInfo struct {
	ID     string
	Masked string
	Status Status
}

// KeyManager isolates credential selection and upstream-result observation.
type KeyManager interface {
	Add(secret string) (KeyInfo, error)
	Remove(id string) error
	Next() (Key, error)
	ObserveResult(keyID string, statusCode int)
	Snapshot() []KeyInfo
}

type entry struct {
	key    Key
	status Status
}

// MemoryManager keeps credentials in memory and selects active keys round-robin.
type MemoryManager struct {
	mu      sync.RWMutex
	entries map[string]*entry
	order   []string
	cursor  int
}

func NewMemoryManager() *MemoryManager {
	return &MemoryManager{entries: make(map[string]*entry)}
}

func (m *MemoryManager) Add(secret string) (KeyInfo, error) {
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(secret) != secret {
		return KeyInfo{}, ErrInvalidKey
	}
	for _, r := range secret {
		if unicode.IsControl(r) {
			return KeyInfo{}, ErrInvalidKey
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, current := range m.entries {
		if current.key.Secret == secret {
			return KeyInfo{}, ErrDuplicateKey
		}
	}

	id, err := newID()
	if err != nil {
		return KeyInfo{}, fmt.Errorf("generate API key ID: %w", err)
	}
	key := Key{ID: id, Secret: secret}
	m.entries[id] = &entry{key: key, status: StatusActive}
	m.order = append(m.order, id)
	return KeyInfo{ID: id, Masked: mask(secret), Status: StatusActive}, nil
}

func (m *MemoryManager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[id]; !ok {
		return ErrKeyNotFound
	}
	delete(m.entries, id)
	for index, currentID := range m.order {
		if currentID != id {
			continue
		}
		m.order = append(m.order[:index], m.order[index+1:]...)
		if index < m.cursor {
			m.cursor--
		}
		break
	}
	if len(m.order) == 0 {
		m.cursor = 0
	} else {
		m.cursor %= len(m.order)
	}
	return nil
}

func (m *MemoryManager) Next() (Key, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.order) == 0 {
		return Key{}, ErrNoActiveKeys
	}
	for checked := 0; checked < len(m.order); checked++ {
		index := (m.cursor + checked) % len(m.order)
		current := m.entries[m.order[index]]
		if current == nil || current.status != StatusActive {
			continue
		}
		m.cursor = (index + 1) % len(m.order)
		return current.key, nil
	}
	return Key{}, ErrNoActiveKeys
}

func (m *MemoryManager) ObserveResult(keyID string, statusCode int) {
	if statusCode != http.StatusUnauthorized {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.entries[keyID]; current != nil {
		current.status = StatusInvalid
	}
}

func (m *MemoryManager) Snapshot() []KeyInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snapshot := make([]KeyInfo, 0, len(m.order))
	for _, id := range m.order {
		if current := m.entries[id]; current != nil {
			snapshot = append(snapshot, KeyInfo{ID: id, Masked: mask(current.key.Secret), Status: current.status})
		}
	}
	return snapshot
}

func newID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]), nil
}

func mask(secret string) string {
	runes := []rune(secret)
	if len(runes) <= 4 {
		return "****"
	}
	return "****" + string(runes[len(runes)-4:])
}
