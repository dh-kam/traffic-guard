package storage

import (
	"fmt"
	"sync"
)

const defaultJournalSnapshotThreshold = 256

// BackendOptions contains backend-specific tuning knobs.
type BackendOptions struct {
	JournalSnapshotThreshold int
}

var backendOptionsState = struct {
	mu      sync.RWMutex
	options BackendOptions
}{
	options: DefaultBackendOptions(),
}

func DefaultBackendOptions() BackendOptions {
	return BackendOptions{
		JournalSnapshotThreshold: defaultJournalSnapshotThreshold,
	}
}

func SetBackendOptions(options BackendOptions) error {
	normalized, err := normalizeBackendOptions(options)
	if err != nil {
		return err
	}

	backendOptionsState.mu.Lock()
	defer backendOptionsState.mu.Unlock()
	backendOptionsState.options = normalized
	return nil
}

func CurrentBackendOptions() BackendOptions {
	backendOptionsState.mu.RLock()
	defer backendOptionsState.mu.RUnlock()
	return backendOptionsState.options
}

func normalizeBackendOptions(options BackendOptions) (BackendOptions, error) {
	if options.JournalSnapshotThreshold == 0 {
		options.JournalSnapshotThreshold = defaultJournalSnapshotThreshold
	}
	if options.JournalSnapshotThreshold < 0 {
		return BackendOptions{}, fmt.Errorf("journal snapshot threshold must be >= 0")
	}
	if options.JournalSnapshotThreshold < 1 {
		return BackendOptions{}, fmt.Errorf("journal snapshot threshold must be >= 1")
	}

	return options, nil
}
