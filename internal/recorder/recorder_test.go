package recorder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/monitor"
)

type fakeTrafficReader struct {
	mu     sync.Mutex
	values []uint64
	idx    int
	failed bool
}

func (r *fakeTrafficReader) ReadTxBytes(iface string) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed {
		return 0, fmt.Errorf("read failure")
	}
	if r.idx >= len(r.values) {
		return r.values[len(r.values)-1], nil
	}
	value := r.values[r.idx]
	r.idx++
	return value, nil
}

func TestNewPlaybackStatsReaderRequiresEntries(t *testing.T) {
	tmp := t.TempDir()
	filename := filepath.Join(tmp, "record.json")

	if err := os.WriteFile(filename, []byte(`{"start_time":"2026-01-01T00:00:00Z","end_time":"2026-01-01T00:00:00Z","interface":"eth0","interval":0,"time_multiplier":1,"data_multiplier":1,"total_duration":0,"entries":[]}`), 0o644); err != nil {
		t.Fatalf("failed to write empty record file: %v", err)
	}

	if _, err := NewPlaybackStatsReader(filename); err == nil {
		t.Fatal("expected error for empty entries")
	}
}

func TestPlaybackReaderReadsAndMovesThroughEntries(t *testing.T) {
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	data := &RecordData{
		StartTime: now.Add(-2 * time.Minute),
		EndTime:   now,
		Interface: "eth0",
		Entries: []RecordEntry{
			{LogicalTime: now, TxBytes: 10, Interface: "eth0"},
			{LogicalTime: now.Add(time.Minute), TxBytes: 20, Interface: "eth0"},
			{LogicalTime: now.Add(2 * time.Minute), TxBytes: 30, Interface: "eth0"},
		},
	}
	tmp := t.TempDir()
	filename := filepath.Join(tmp, "record.json")

	serialized, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("failed to marshal test record: %v", err)
	}
	if err := os.WriteFile(filename, serialized, 0o644); err != nil {
		t.Fatalf("failed to write record file: %v", err)
	}

	playback, err := NewPlaybackStatsReader(filename)
	if err != nil {
		t.Fatalf("NewPlaybackStatsReader failed: %v", err)
	}

	value, err := playback.ReadTxBytes("eth0")
	if err != nil {
		t.Fatalf("ReadTxBytes failed: %v", err)
	}
	if value != 10 {
		t.Fatalf("ReadTxBytes() = %d, want 10", value)
	}

	playback.AdvanceTime(90 * time.Second)
	entry := playback.GetCurrentEntry()
	if entry.TxBytes != 20 {
		t.Fatalf("GetCurrentEntry after advance = %d, want 20", entry.TxBytes)
	}

	playback.SetTime(now.Add(3 * time.Minute))
	entry = playback.GetCurrentEntry()
	if entry.TxBytes != 30 {
		t.Fatalf("GetCurrentEntry after set time = %d, want 30", entry.TxBytes)
	}

	playback.index = len(playback.entries)
	value, err = playback.ReadTxBytes("eth0")
	if err != nil {
		t.Fatalf("ReadTxBytes after overflow failed: %v", err)
	}
	if value != 30 {
		t.Fatalf("ReadTxBytes overflow branch returned %d, want last value 30", value)
	}

	stats := playback.GetStats()
	if got := stats["total_entries"].(int); got != 3 {
		t.Fatalf("total_entries = %v, want 3", got)
	}
	if got := stats["current_index"].(int); got != len(playback.entries) {
		t.Fatalf("current_index = %v, want %d", got, len(playback.entries))
	}
}

func TestLoadRecordDataRequiresValidJSON(t *testing.T) {
	tmp := t.TempDir()
	filename := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(filename, []byte(`{bad json}`), 0o644); err != nil {
		t.Fatalf("failed to write malformed json: %v", err)
	}

	if _, err := LoadRecordData(filename); err == nil {
		t.Fatalf("expected parse error for malformed record file")
	}
}

func TestSimulateTrafficWithRecordCallsCallbacksInOrder(t *testing.T) {
	tmp := t.TempDir()
	filename := filepath.Join(tmp, "record.json")

	data := &RecordData{
		Entries: []RecordEntry{
			{Timestamp: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), TxBytes: 5},
			{Timestamp: time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC), TxBytes: 8},
		},
	}

	serialized, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("failed to marshal test record: %v", err)
	}
	if err := os.WriteFile(filename, serialized, 0o644); err != nil {
		t.Fatalf("failed to write record file: %v", err)
	}

	got := make([]uint64, 0, len(data.Entries))
	err = SimulateTrafficWithRecord(filename, func(entry RecordEntry) error {
		got = append(got, entry.TxBytes)
		return nil
	})
	if err != nil {
		t.Fatalf("SimulateTrafficWithRecord failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("callback calls = %d, want 2", len(got))
	}
	if got[0] != 5 || got[1] != 8 {
		t.Fatalf("callback order mismatch: %v", got)
	}

	err = SimulateTrafficWithRecord(filename, func(entry RecordEntry) error {
		return fmt.Errorf("callback failed for tx=%d", entry.TxBytes)
	})
	if err == nil {
		t.Fatal("expected callback error to propagate")
	}
}

func TestRecordTrafficWritesOutputWithConfiguredMultipliers(t *testing.T) {
	reader := &fakeTrafficReader{values: []uint64{10, 20, 30, 40}}
	monitor.SetStatsReader(reader)
	t.Cleanup(func() {
		monitor.SetStatsReader(&monitor.FileStatsReader{})
	})

	output := filepath.Join(t.TempDir(), "traffic_record.json")
	config := RecordConfig{
		OutputFile:     output,
		Duration:       35 * time.Millisecond,
		Interval:       10 * time.Millisecond,
		TimeMultiplier: 2.5,
		DataMultiplier: 2.0,
		Interface:      "eth0",
	}

	if err := RecordTraffic(config); err != nil {
		t.Fatalf("RecordTraffic failed: %v", err)
	}

	data, err := LoadRecordData(output)
	if err != nil {
		t.Fatalf("LoadRecordData failed: %v", err)
	}
	if len(data.Entries) == 0 {
		t.Fatal("recorded no entries")
	}
	if data.DataMultiplier != 2.0 {
		t.Fatalf("DataMultiplier = %.1f, want 2.0", data.DataMultiplier)
	}
	if data.TimeMultiplier != 2.5 {
		t.Fatalf("TimeMultiplier = %.1f, want 2.5", data.TimeMultiplier)
	}
	if data.Entries[0].TxBytes == 0 {
		t.Fatal("first entry was not recorded")
	}
}

func TestRecordSampleReturnsErrorOnReaderFailure(t *testing.T) {
	reader := &fakeTrafficReader{failed: true}
	monitor.SetStatsReader(reader)
	t.Cleanup(func() {
		monitor.SetStatsReader(&monitor.FileStatsReader{})
	})

	data := &RecordData{}
	if err := recordSample(data, time.Now(), "eth0", 1.0); err == nil {
		t.Fatal("expected error from recordSample")
	}
}

func TestSaveRecordDataHandlesPathErrorsAndWritesValidFile(t *testing.T) {
	data := &RecordData{
		StartTime:      time.Now().Add(-time.Minute),
		EndTime:        time.Now(),
		Interface:      "eth0",
		Interval:       time.Second,
		TimeMultiplier: 1.0,
		DataMultiplier: 1.0,
		Entries: []RecordEntry{
			{
				Timestamp:   time.Now().Add(-time.Minute),
				LogicalTime: time.Now().Add(-time.Minute),
				TxBytes:     100,
				Interface:   "eth0",
			},
			{
				Timestamp:   time.Now(),
				LogicalTime: time.Now(),
				TxBytes:     10,
				Interface:   "eth0",
			},
		},
	}

	if err := saveRecordData(data, filepath.Join(t.TempDir(), "missing", "out.json")); err == nil {
		t.Fatal("expected error for missing parent directory")
	}

	output := filepath.Join(t.TempDir(), "records.json")
	if err := saveRecordData(data, output); err != nil {
		t.Fatalf("saveRecordData failed: %v", err)
	}

	loaded, err := LoadRecordData(output)
	if err != nil {
		t.Fatalf("LoadRecordData failed: %v", err)
	}
	if len(loaded.Entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(loaded.Entries))
	}
}
