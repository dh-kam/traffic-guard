package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// MockStatsReader is a StatsReader implementation for testing
type MockStatsReader struct {
	mu    sync.RWMutex
	files map[string]uint64
}

func (m *MockStatsReader) ReadTxBytes(path string) (uint64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if bytes, ok := m.files[path]; ok {
		return bytes, nil
	}
	return 0, fmt.Errorf("file not found: %s", path)
}

func (m *MockStatsReader) SetValue(path string, value uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files == nil {
		m.files = make(map[string]uint64)
	}
	m.files[path] = value
}

func TestGetTxBytesPath(t *testing.T) {
	tests := []struct {
		iface    string
		expected string
	}{
		{"eth0", "/sys/class/net/eth0/statistics/tx_bytes"},
		{"wlan0", "/sys/class/net/wlan0/statistics/tx_bytes"},
	}

	for _, tt := range tests {
		t.Run(tt.iface, func(t *testing.T) {
			result := GetTxBytesPath(tt.iface)
			if result != tt.expected {
				t.Errorf("GetTxBytesPath(%s) = %s; want %s", tt.iface, result, tt.expected)
			}
		})
	}
}

func TestFileStatsReader(t *testing.T) {
	// Create temporary directory
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "tx_bytes")

	// Write test data
	testData := "1234567890"
	if err := os.WriteFile(testFile, []byte(testData), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	reader := &FileStatsReader{}
	bytes, err := reader.ReadTxBytes(testFile)
	if err != nil {
		t.Fatalf("ReadTxBytes failed: %v", err)
	}

	if bytes != 1234567890 {
		t.Errorf("ReadTxBytes = %d; want 1234567890", bytes)
	}
}

func TestMockStatsReader_Integration(t *testing.T) {
	// Save original reader and restore after test
	originalReader := statsReader
	defer SetStatsReader(originalReader)

	mock := &MockStatsReader{
		files: map[string]uint64{
			"/sys/class/net/eth0/statistics/tx_bytes": 1000000,
		},
	}
	SetStatsReader(mock)

	bytes, err := GetInterfaceBytesSent("eth0")
	if err != nil {
		t.Fatalf("GetInterfaceBytesSent failed: %v", err)
	}

	if bytes != 1000000 {
		t.Errorf("GetInterfaceBytesSent = %d; want 1000000", bytes)
	}
}
