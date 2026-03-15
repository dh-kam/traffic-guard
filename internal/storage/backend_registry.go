package storage

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Backend defines the storage operations used across the app.
type Backend interface {
	LoadData(dataFile string) (*TrafficData, error)
	SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error
	SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error
	SaveData(dataFile string, data *TrafficData) error
	Validate(dataFile string) ValidationReport
}

// BackendFactory creates a fresh backend instance.
type BackendFactory func() Backend

// BackendInfo describes a registered backend implementation.
type BackendInfo struct {
	Name        string
	Description string
}

type registeredBackend struct {
	info    BackendInfo
	factory BackendFactory
}

var backendRegistry = struct {
	mu         sync.RWMutex
	backends   map[string]registeredBackend
	current    Backend
	currentKey string
}{
	backends: make(map[string]registeredBackend),
}

func RegisterBackend(name, description string, factory BackendFactory) {
	key := normalizeBackendName(name)
	if key == "" {
		panic("storage backend name must not be empty")
	}
	if factory == nil {
		panic(fmt.Sprintf("storage backend %q factory must not be nil", key))
	}

	backendRegistry.mu.Lock()
	defer backendRegistry.mu.Unlock()

	if _, exists := backendRegistry.backends[key]; exists {
		panic(fmt.Sprintf("storage backend %q already registered", key))
	}

	backendRegistry.backends[key] = registeredBackend{
		info: BackendInfo{
			Name:        key,
			Description: description,
		},
		factory: factory,
	}
}

func SetBackend(name string) error {
	key := normalizeBackendName(name)

	backendRegistry.mu.Lock()
	defer backendRegistry.mu.Unlock()

	backend, ok := backendRegistry.backends[key]
	if !ok {
		return fmt.Errorf("unsupported storage backend %q (available: %s)", name, strings.Join(availableBackendNamesLocked(), ", "))
	}

	backendRegistry.currentKey = key
	backendRegistry.current = backend.factory()
	return nil
}

func CurrentBackendName() string {
	_ = currentBackend()

	backendRegistry.mu.RLock()
	defer backendRegistry.mu.RUnlock()
	return backendRegistry.currentKey
}

func AvailableBackends() []string {
	backendRegistry.mu.RLock()
	defer backendRegistry.mu.RUnlock()
	return availableBackendNamesLocked()
}

func RegisteredBackends() []BackendInfo {
	backendRegistry.mu.RLock()
	defer backendRegistry.mu.RUnlock()

	names := availableBackendNamesLocked()
	backends := make([]BackendInfo, 0, len(names))
	for _, name := range names {
		backends = append(backends, backendRegistry.backends[name].info)
	}

	return backends
}

func joinBackendNamesLocked() string {
	return strings.Join(availableBackendNamesLocked(), ", ")
}

func currentBackend() Backend {
	// Fast path: read lock to check if already initialized
	backendRegistry.mu.RLock()
	if backendRegistry.current != nil {
		current := backendRegistry.current
		backendRegistry.mu.RUnlock()
		return current
	}
	backendRegistry.mu.RUnlock()

	// Slow path: write lock for initialization
	backendRegistry.mu.Lock()
	defer backendRegistry.mu.Unlock()

	// Double-check after acquiring write lock
	if backendRegistry.current != nil {
		return backendRegistry.current
	}

	// Default to json backend
	backend, ok := backendRegistry.backends["json"]
	if !ok {
		panic(`storage backend "json" is not registered`)
	}

	backendRegistry.currentKey = "json"
	backendRegistry.current = backend.factory()
	return backendRegistry.current
}

func normalizeBackendName(name string) string {
	return strings.TrimSpace(strings.ToLower(name))
}

func availableBackendNamesLocked() []string {
	names := make([]string, 0, len(backendRegistry.backends))
	for name := range backendRegistry.backends {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
