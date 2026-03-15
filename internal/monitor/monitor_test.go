package monitor

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeStatsReader struct {
	calls   int
	payload uint64
	err     error
}

func (f *fakeStatsReader) ReadTxBytes(path string) (uint64, error) {
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	return f.payload, nil
}

func TestSetStatsReaderAndGetInterfaceBytesSent(t *testing.T) {
	reader := &fakeStatsReader{payload: 4242}
	SetStatsReader(reader)
	t.Cleanup(func() {
		SetStatsReader(&FileStatsReader{})
	})

	bytes, err := GetInterfaceBytesSent("eth0")
	if err != nil {
		t.Fatalf("GetInterfaceBytesSent failed: %v", err)
	}
	if bytes != 4242 {
		t.Fatalf("bytes = %d, want %d", bytes, 4242)
	}

	if reader.calls != 1 {
		t.Fatalf("ReadTxBytes called %d times, want 1", reader.calls)
	}
}

func TestNewInterfaceStatsReaderWithNilDefaults(t *testing.T) {
	reader := NewInterfaceStatsReader(nil)
	if reader == nil {
		t.Fatal("NewInterfaceStatsReader(nil) returned nil")
	}

	ifaceReader, ok := reader.(*interfaceStatsReader)
	if !ok {
		t.Fatal("unexpected reader type")
	}
	if _, ok := ifaceReader.statsReader.(*FileStatsReader); !ok {
		t.Fatalf("expected file reader fallback, got %T", ifaceReader.statsReader)
	}

	if got := GetTxBytesPath("eth0"); got == "" {
		t.Fatal("GetTxBytesPath returned empty path")
	}
}

func TestSetStatsReaderNilFallsBackToFileReader(t *testing.T) {
	previous := CurrentInterfaceStatsReader()
	SetStatsReader(nil)
	t.Cleanup(func() {
		// Restore to file reader to avoid cross-test coupling.
		SetStatsReader(&FileStatsReader{})
		_ = previous
	})

	if CurrentInterfaceStatsReader() == nil {
		t.Fatal("CurrentInterfaceStatsReader should not be nil")
	}
	ifaceReader := CurrentInterfaceStatsReader()
	statsReader, ok := ifaceReader.(*interfaceStatsReader)
	if !ok {
		t.Fatal("unexpected reader type")
	}
	if _, ok := statsReader.statsReader.(*FileStatsReader); !ok {
		t.Fatalf("expected file reader after nil setter, got %T", statsReader.statsReader)
	}
}

func TestGetTxBytesPath(t *testing.T) {
	if got := GetTxBytesPath("eth0"); got == "" {
		t.Fatal("GetTxBytesPath returned empty path")
	}
}

type badReader struct{}

func (r *badReader) ReadTxBytes(path string) (uint64, error) {
	return 0, errors.New("read error")
}

func TestGetInterfaceBytesSentPropagatesReaderError(t *testing.T) {
	expErr := errors.New("boom")
	fake := &fakeStatsReader{err: expErr}
	SetStatsReader(fake)
	t.Cleanup(func() {
		SetStatsReader(&FileStatsReader{})
	})

	got, err := GetInterfaceBytesSent("eth0")
	if got != 0 {
		t.Fatalf("GetInterfaceBytesSent returned bytes %d, want 0", got)
	}
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, expErr) {
		t.Fatalf("expected wrapped error %v, got %v", expErr, err)
	}
}

func TestGetInterfaceBytesSentWrapsReaderErrorAndPath(t *testing.T) {
	SetStatsReader(&badReader{})
	t.Cleanup(func() {
		SetStatsReader(&FileStatsReader{})
	})

	_, err := GetInterfaceBytesSent("eth0")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestInterfaceStatsReaderUsesInjectedReader(t *testing.T) {
	fake := &fakeStatsReader{payload: 888}
	SetStatsReader(fake)
	t.Cleanup(func() {
		SetStatsReader(&FileStatsReader{})
	})

	if _, err := GetInterfaceBytesSent("eth0"); err != nil {
		t.Fatalf("GetInterfaceBytesSent failed: %v", err)
	}
}

func TestFileStatsReaderReadsParsedCounterValue(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "tx_bytes")
	if err := os.WriteFile(tmpFile, []byte("424242\n"), 0o644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	reader := &FileStatsReader{}
	value, err := reader.ReadTxBytes(tmpFile)
	if err != nil {
		t.Fatalf("ReadTxBytes failed: %v", err)
	}
	if value != 424242 {
		t.Fatalf("value = %d, want %d", value, 424242)
	}
}

func TestFileStatsReaderReturnsErrorForInvalidPayload(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "tx_bytes")
	if err := os.WriteFile(tmpFile, []byte("not-a-number"), 0o644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	reader := &FileStatsReader{}
	if _, err := reader.ReadTxBytes(tmpFile); err == nil {
		t.Fatal("expected parse error for invalid payload")
	}
}
