package storage

import (
	"strings"
	"testing"
)

func TestRegisteredBackendsListsDescriptions(t *testing.T) {
	backends := RegisteredBackends()
	if len(backends) < 3 {
		t.Fatalf("RegisteredBackends length = %d, want >=3", len(backends))
	}

	for _, backend := range backends {
		if backend.Name == "" || backend.Description == "" {
			t.Fatalf("backend missing metadata: %#v", backend)
		}
	}
}

func TestBackendRegistrySortsNamesInRegisteredOrder(t *testing.T) {
	backendRegistry.mu.Lock()
	defer backendRegistry.mu.Unlock()

	names := availableBackendNamesLocked()
	if len(names) == 0 {
		t.Fatal("availableBackendNamesLocked returned no names")
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("names are not sorted: %v", names)
		}
	}

	joined := joinBackendNamesLocked()
	if len(strings.FieldsFunc(joined, func(r rune) bool { return r == ',' || r == ' ' })) < len(names) {
		t.Fatalf("joinBackendNamesLocked output looks short: %q", joined)
	}
}

func TestNormalizeBackendNameTrimsCase(t *testing.T) {
	if got := normalizeBackendName("  JSON "); got != "json" {
		t.Fatalf("normalizeBackendName = %q, want json", got)
	}
}

func TestCurrentBackendFallsBackToJsonWhenUnset(t *testing.T) {
	backendRegistry.mu.Lock()
	previousKey := backendRegistry.currentKey
	previousBackend := backendRegistry.current
	backendRegistry.currentKey = ""
	backendRegistry.current = nil
	backendRegistry.mu.Unlock()

	defer func() {
		backendRegistry.mu.Lock()
		backendRegistry.currentKey = previousKey
		backendRegistry.current = previousBackend
		backendRegistry.mu.Unlock()
	}()

	backend := currentBackend()
	if backend == nil {
		t.Fatal("currentBackend returned nil")
	}

	if got := CurrentBackendName(); got != "json" {
		t.Fatalf("CurrentBackendName = %q, want json", got)
	}
}

func TestRegisterBackendPanicsForInvalidDefinitions(t *testing.T) {
	t.Run("empty name", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic for empty backend name")
			}
		}()
		RegisterBackend("   ", "invalid", func() Backend { return &memoryBackend{data: map[string]*TrafficData{}} })
	})

	t.Run("nil factory", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic for nil factory")
			}
		}()
		RegisterBackend("test-invalid-factory", "invalid", nil)
	})
}

func TestRegisterBackendPanicsForDuplicateName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for duplicate backend registration")
		}
	}()

	RegisterBackend("json", "duplicate", func() Backend { return &memoryBackend{data: map[string]*TrafficData{}} })
}
