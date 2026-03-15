package storage

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func useTestBackend(t *testing.T, name string) {
	t.Helper()

	previous := CurrentBackendName()
	if err := SetBackend(name); err != nil {
		t.Fatalf("SetBackend(%q) failed: %v", name, err)
	}

	t.Cleanup(func() {
		if err := SetBackend(previous); err != nil {
			t.Fatalf("failed to restore backend %q: %v", previous, err)
		}
	})
}

func useTestBackendOptions(t *testing.T, options BackendOptions) {
	t.Helper()

	previous := CurrentBackendOptions()
	if err := SetBackendOptions(options); err != nil {
		t.Fatalf("SetBackendOptions failed: %v", err)
	}

	t.Cleanup(func() {
		if err := SetBackendOptions(previous); err != nil {
			t.Fatalf("failed to restore backend options: %v", err)
		}
	})
}

func TestAvailableBackendsIncludesRegisteredImplementations(t *testing.T) {
	backends := AvailableBackends()
	if !slices.Contains(backends, "json") {
		t.Fatalf("available backends missing json: %v", backends)
	}
	if !slices.Contains(backends, "journal") {
		t.Fatalf("available backends missing journal: %v", backends)
	}
	if !slices.Contains(backends, "memory") {
		t.Fatalf("available backends missing memory: %v", backends)
	}
}

func TestSetBackendRejectsUnknownImplementation(t *testing.T) {
	useTestBackend(t, "json")

	if err := SetBackend("unknown"); err == nil {
		t.Fatal("SetBackend should fail for unknown backend")
	}

	if got := CurrentBackendName(); got != "json" {
		t.Fatalf("current backend changed after invalid SetBackend: got %q want %q", got, "json")
	}
}

func TestSetBackendRejectsWhitespaceName(t *testing.T) {
	useTestBackend(t, "json")

	if err := SetBackend("   "); err == nil {
		t.Fatal("SetBackend should reject blank/whitespace backend names")
	}
}

func TestSetBackendNormalizesName(t *testing.T) {
	useTestBackend(t, "json")

	if err := SetBackend("  JOURNAL  "); err != nil {
		t.Fatalf("SetBackend should normalize and accept uppercase backend names: %v", err)
	}

	if got := CurrentBackendName(); got != "journal" {
		t.Fatalf("CurrentBackendName() = %q, want %q", got, "journal")
	}

	if err := SetBackend(" MeMoRy "); err != nil {
		t.Fatalf("SetBackend should normalize and accept mixed case backend names: %v", err)
	}

	if got := CurrentBackendName(); got != "memory" {
		t.Fatalf("CurrentBackendName() = %q, want %q", got, "memory")
	}
}

func TestSetBackendOptionsRejectsInvalidJournalThreshold(t *testing.T) {
	if err := SetBackendOptions(BackendOptions{JournalSnapshotThreshold: -1}); err == nil {
		t.Fatal("SetBackendOptions should reject negative threshold")
	}
}

func TestSetBackendOptionsAppliesDefaultThresholdWhenZero(t *testing.T) {
	if err := SetBackendOptions(BackendOptions{}); err != nil {
		t.Fatalf("SetBackendOptions failed: %v", err)
	}
	t.Cleanup(func() {
		if err := SetBackendOptions(DefaultBackendOptions()); err != nil {
			t.Fatalf("failed to restore backend options: %v", err)
		}
	})

	if got := CurrentBackendOptions().JournalSnapshotThreshold; got != defaultJournalSnapshotThreshold {
		t.Fatalf("JournalSnapshotThreshold = %d, want %d", got, defaultJournalSnapshotThreshold)
	}
}

func TestMemoryBackendStoresDataByKey(t *testing.T) {
	useTestBackend(t, "memory")

	now := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 500, now); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 123,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 623, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}

	if len(data.Records) != 1 {
		t.Fatalf("len(data.Records) = %d, want 1", len(data.Records))
	}
	if data.LastSystemBytes != 623 {
		t.Fatalf("LastSystemBytes = %d, want 623", data.LastSystemBytes)
	}
	if data.Records[0].BytesSent != 123 {
		t.Fatalf("BytesSent = %d, want 123", data.Records[0].BytesSent)
	}
}

func TestMemoryBackendSaveDataAndValidate(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "memory.json")
	data := &TrafficData{
		Records: []TrafficRecord{
			{
				StartTime: time.Date(2026, time.March, 14, 10, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2026, time.March, 14, 10, 5, 0, 0, time.UTC),
				BytesSent: 12,
				Interface: "eth0",
			},
		},
		LastSystemBytes:  100,
		LastMeasuredTime: time.Date(2026, time.March, 14, 10, 5, 0, 0, time.UTC),
	}
	backend := &memoryBackend{data: map[string]*TrafficData{}}
	if err := backend.SaveData(dataFile, data); err != nil {
		t.Fatalf("SaveData failed: %v", err)
	}

	report := backend.Validate(dataFile)
	if !report.Valid {
		t.Fatalf("memory validate report not valid: %+v", report)
	}
	if len(report.Checks) != 2 {
		t.Fatalf("len(checks) = %d, want 2", len(report.Checks))
	}
	if got := report.Checks[1].Status; got != ValidationStatusPass {
		t.Fatalf("validate status = %q, want %q", got, ValidationStatusPass)
	}

	loaded := cloneTrafficData(backend.data[dataFile])
	if loaded == nil {
		t.Fatal("cloneTrafficData returned nil")
	}
	if loaded.LastSystemBytes != 100 {
		t.Fatalf("LastSystemBytes = %d, want 100", loaded.LastSystemBytes)
	}
	if len(loaded.Records) != 1 {
		t.Fatalf("len(loaded.Records) = %d, want 1", len(loaded.Records))
	}
}

func TestMemoryBackendValidateReportsMissingKey(t *testing.T) {
	useTestBackend(t, "memory")
	dataFile := filepath.Join(t.TempDir(), "missing.json")

	report := ValidateDataFile(dataFile)
	if !report.Valid {
		t.Fatalf("memory backend report should remain valid for missing key")
	}
	if len(report.Checks) == 0 {
		t.Fatal("expected at least one validation check for missing key")
	}
	if report.Checks[0].Status != ValidationStatusInfo {
		t.Fatalf("first check status = %q, want %q", report.Checks[0].Status, ValidationStatusInfo)
	}
}

func TestJSONBackendLoadDataHandlesEmptyFile(t *testing.T) {
	backend := &jsonBackend{cache: make(map[string]jsonCacheEntry)}
	dataFile := filepath.Join(t.TempDir(), "empty.json")

	if err := os.WriteFile(dataFile, nil, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	data, err := backend.LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if data == nil || len(data.Records) != 0 {
		t.Fatalf("unexpected data from empty file: %#v", data)
	}
}

func TestJSONBackendPersistsDataToDisk(t *testing.T) {
	useTestBackend(t, "json")

	now := time.Date(2026, time.March, 14, 10, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 1000, now); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 77,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1077, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}

	if len(data.Records) != 1 {
		t.Fatalf("len(data.Records) = %d, want 1", len(data.Records))
	}
	if data.LastSystemBytes != 1077 {
		t.Fatalf("LastSystemBytes = %d, want 1077", data.LastSystemBytes)
	}
}

func TestJournalBackendStoresRecordsInSidecarLog(t *testing.T) {
	useTestBackend(t, "journal")

	now := time.Date(2026, time.March, 14, 11, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 1000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 55,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1055, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	snapshot, err := readTrafficDataFile(dataFile)
	if err != nil {
		t.Fatalf("readTrafficDataFile failed: %v", err)
	}
	if len(snapshot.Records) != 0 {
		t.Fatalf("snapshot should not contain journaled records yet: got %d", len(snapshot.Records))
	}

	if info, err := os.Stat(journalFilePath(dataFile)); err != nil {
		t.Fatalf("journal file missing: %v", err)
	} else if info.Size() == 0 {
		t.Fatal("journal file is empty")
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(data.Records) != 1 {
		t.Fatalf("len(data.Records) = %d, want 1", len(data.Records))
	}
	if data.LastSystemBytes != 1055 {
		t.Fatalf("LastSystemBytes = %d, want 1055", data.LastSystemBytes)
	}
}

func TestJournalBackendRefreshesAfterExternalJournalChange(t *testing.T) {
	useTestBackend(t, "journal")

	now := time.Date(2026, time.March, 14, 12, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 2000, now.Add(-2*time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	if _, err := LoadData(dataFile); err != nil {
		t.Fatalf("initial LoadData failed: %v", err)
	}

	entry := journalRecordEntry{
		Record: TrafficRecord{
			StartTime: now.Add(-time.Minute),
			EndTime:   now,
			BytesSent: 88,
			Interface: "eth0",
		},
		SystemBytes:  2088,
		MeasuredTime: now,
	}
	if err := appendJournalEntry(journalFilePath(dataFile), entry); err != nil {
		t.Fatalf("appendJournalEntry failed: %v", err)
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(data.Records) != 1 {
		t.Fatalf("len(data.Records) = %d, want 1", len(data.Records))
	}
	if data.LastSystemBytes != 2088 {
		t.Fatalf("LastSystemBytes = %d, want 2088", data.LastSystemBytes)
	}
}

func TestBackendArtifactPathsDefaultToDataFileForNonCapableBackends(t *testing.T) {
	useTestBackend(t, "json")

	backend, err := NewBackend("json")
	if err != nil {
		t.Fatalf("NewBackend(json) failed: %v", err)
	}

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	paths := backendArtifactPathsFromBackend(backend, dataFile)
	if len(paths) != 1 {
		t.Fatalf("expected single artifact path for non-capable backend, got %d", len(paths))
	}
	if paths[0] != dataFile {
		t.Fatalf("artifact path = %q, want %q", paths[0], dataFile)
	}
}

func TestBackendArtifactPathsIncludesJournalSidecarWhenCapable(t *testing.T) {
	useTestBackend(t, "journal")

	backend, err := NewBackend("journal")
	if err != nil {
		t.Fatalf("NewBackend(journal) failed: %v", err)
	}

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	paths := backendArtifactPathsFromBackend(backend, dataFile)

	if len(paths) != 2 {
		t.Fatalf("expected journal artifact paths (data + sidecar), got %d", len(paths))
	}

	if paths[0] != dataFile && paths[1] != dataFile {
		t.Fatalf("artifact paths missing data file: %v", paths)
	}
	if paths[0] != journalFilePath(dataFile) && paths[1] != journalFilePath(dataFile) {
		t.Fatalf("artifact paths missing journal file: %v", paths)
	}
}

func TestCleanupArtifactsNoErrorForUnsupportedBackends(t *testing.T) {
	useTestBackend(t, "json")

	backend, err := NewBackend("json")
	if err != nil {
		t.Fatalf("NewBackend(json) failed: %v", err)
	}

	if err := cleanupSourceArtifacts(backend, filepath.Join(t.TempDir(), "traffic.json")); err != nil {
		t.Fatalf("cleanupSourceArtifacts should be no-op for non-cleanup-capable backends: %v", err)
	}
}

func TestCleanupArtifactsRemovesJournalSidecar(t *testing.T) {
	useTestBackend(t, "journal")

	backend, err := NewBackend("journal")
	if err != nil {
		t.Fatalf("NewBackend(journal) failed: %v", err)
	}

	tmpDir := t.TempDir()
	dataFile := filepath.Join(tmpDir, "traffic.json")
	if err := SaveBaseline(dataFile, 1000, time.Now()); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{StartTime: time.Now(), EndTime: time.Now(), BytesSent: 1, Interface: "eth0"}
	if err := SaveRecord(dataFile, record, 1001, time.Now()); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	if _, err := os.Stat(journalFilePath(dataFile)); err != nil {
		t.Fatalf("expected journal file before cleanup: %v", err)
	}

	if err := cleanupSourceArtifacts(backend, dataFile); err != nil {
		t.Fatalf("cleanupSourceArtifacts failed: %v", err)
	}

	if _, err := os.Stat(journalFilePath(dataFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file should be removed by cleanup: %v", err)
	}
}

func TestJournalBackendSnapshotsWhenThresholdIsReached(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 2})
	useTestBackend(t, "journal")

	now := time.Date(2026, time.March, 14, 13, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 3000, now.Add(-2*time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	for i := 0; i < 2; i++ {
		endTime := now.Add(time.Duration(i) * time.Minute)
		record := TrafficRecord{
			StartTime: endTime.Add(-time.Minute),
			EndTime:   endTime,
			BytesSent: uint64(10 + i),
			Interface: "eth0",
		}
		if err := SaveRecord(dataFile, record, 3001+uint64(i), endTime); err != nil {
			t.Fatalf("SaveRecord failed: %v", err)
		}
	}

	if _, err := os.Stat(journalFilePath(dataFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file should have been compacted into snapshot, stat err = %v", err)
	}

	data, err := readTrafficDataFile(dataFile)
	if err != nil {
		t.Fatalf("readTrafficDataFile failed: %v", err)
	}
	if len(data.Records) != 2 {
		t.Fatalf("len(data.Records) = %d, want 2", len(data.Records))
	}
}
