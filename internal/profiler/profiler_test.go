package profiler

import (
	"strings"
	"sync"
	"testing"
)

func resetProfilerState() {
	started = sync.Once{}
	startedErr.Store((*error)(nil))
}

func TestStartNoopWhenAddressIsEmpty(t *testing.T) {
	resetProfilerState()
	if err := Start(""); err != nil {
		t.Fatalf("Start(\"\") returned error: %v", err)
	}
}

func TestStartWithInvalidAddressReturnsError(t *testing.T) {
	resetProfilerState()
	err := Start("!!!")
	if err == nil {
		t.Fatal("expected error for invalid address")
	}
}

func TestStartWithDynamicPort(t *testing.T) {
	resetProfilerState()
	err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Start(\"127.0.0.1:0\") failed: %v", err)
	}

	if loaded := startedErr.Load(); loaded != nil {
		t.Fatalf("unexpected start error: %v", *loaded)
	}
}

func TestStartAfterFailureKeepsError(t *testing.T) {
	resetProfilerState()
	first := Start("!!!")
	if first == nil {
		t.Fatal("expected first call to fail")
	}

	second := Start("127.0.0.1:0")
	if second == nil {
		t.Fatalf("expected second Start after failure to return same error")
	}

	const marker = "address !!!: missing port in address"
	if !strings.Contains(first.Error(), marker) || !strings.Contains(second.Error(), marker) {
		t.Fatalf("expected shared underlying cause in both errors, got first=%v second=%v", first, second)
	}

	if !strings.Contains(second.Error(), "missing port in address") {
		t.Fatalf("expected profiler error to preserve original root cause, got %v", second)
	}
}
