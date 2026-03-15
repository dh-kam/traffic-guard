package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type stubMigrationBackend struct {
	data        *TrafficData
	loadErr     error
	saveErr     error
	validate    ValidationReport
	validateSet bool
}

func (s *stubMigrationBackend) LoadData(string) (*TrafficData, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	if s.data == nil {
		return newBaselineData(0, time.Time{}), nil
	}
	return cloneTrafficData(s.data), nil
}

func (s *stubMigrationBackend) SaveRecord(string, TrafficRecord, uint64, time.Time) error {
	return nil
}

func (s *stubMigrationBackend) SaveBaseline(string, uint64, time.Time) error {
	return nil
}

func (s *stubMigrationBackend) SaveData(string, *TrafficData) error {
	return s.saveErr
}

func (s *stubMigrationBackend) Validate(dataFile string) ValidationReport {
	if s.validateSet {
		return s.validate
	}
	report := newValidationReport("stub", dataFile)
	report.addCheck("stub", ValidationStatusPass, "ok")
	return report
}

func registerStubBackend(t *testing.T, prefix string, backend *stubMigrationBackend) string {
	t.Helper()

	name := normalizeBackendName(prefix + "-" + strings.ReplaceAll(t.Name(), "/", "-") + "-" + time.Now().UTC().Format("150405.000000000"))
	RegisterBackend(name, "test stub backend", func() Backend {
		return backend
	})
	return name
}

func TestEnsureDataDirAllowsCurrentDirectory(t *testing.T) {
	if err := ensureDataDir("traffic.json"); err != nil {
		t.Fatalf("ensureDataDir failed: %v", err)
	}
}

func TestWriteDataAtomicPersistsContent(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "nested", "traffic.json")
	if err := ensureDataDir(dataFile); err != nil {
		t.Fatalf("ensureDataDir failed: %v", err)
	}

	if err := writeDataAtomic(dataFile, []byte("first"), 0o644); err != nil {
		t.Fatalf("writeDataAtomic(first) failed: %v", err)
	}
	if err := writeDataAtomic(dataFile, []byte("second"), 0o600); err != nil {
		t.Fatalf("writeDataAtomic(second) failed: %v", err)
	}

	raw, err := os.ReadFile(dataFile)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(raw) != "second" {
		t.Fatalf("file content = %q, want %q", string(raw), "second")
	}
}

func TestWriteDataAtomicFailsWhenParentDirectoryMissing(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "missing", "traffic.json")
	if err := writeDataAtomic(dataFile, []byte("payload"), 0o644); err == nil {
		t.Fatal("expected writeDataAtomic to fail when parent directory does not exist")
	}
}

func TestWriteDataAtomicFailsWhenParentPathIsFile(t *testing.T) {
	tempDir := t.TempDir()
	parentFile := filepath.Join(tempDir, "parent")
	if err := os.WriteFile(parentFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	if err := writeDataAtomic(filepath.Join(parentFile, "traffic.json"), []byte("payload"), 0o644); err == nil {
		t.Fatal("expected writeDataAtomic to fail when parent path is a file")
	}
}

func TestCreateBackupEntryHandlesMissingAndExistingFiles(t *testing.T) {
	missing, err := createBackupEntry(filepath.Join(t.TempDir(), "missing.json"), "backup-id")
	if err != nil {
		t.Fatalf("createBackupEntry(missing) failed: %v", err)
	}
	if missing.Existed {
		t.Fatalf("missing entry should not be marked as existing: %#v", missing)
	}

	source := filepath.Join(t.TempDir(), "traffic.json")
	if err := os.WriteFile(source, []byte(`{"records":[]}`), 0o640); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	entry, err := createBackupEntry(source, "backup-id")
	if err != nil {
		t.Fatalf("createBackupEntry(existing) failed: %v", err)
	}
	if !entry.Existed || entry.BackupPath == "" || entry.BackupChecksum == "" {
		t.Fatalf("unexpected backup entry: %#v", entry)
	}
	if err := verifyBackupChecksum(entry); err != nil {
		t.Fatalf("verifyBackupChecksum failed: %v", err)
	}
}

func TestVerifyBackupChecksumDetectsSizeMismatch(t *testing.T) {
	source := filepath.Join(t.TempDir(), "traffic.json")
	if err := os.WriteFile(source, []byte("payload"), 0o640); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	entry, err := createBackupEntry(source, "backup-id")
	if err != nil {
		t.Fatalf("createBackupEntry failed: %v", err)
	}
	entry.BackupSize++

	if err := verifyBackupChecksum(entry); err == nil || !strings.Contains(err.Error(), "size mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyBackupChecksumRejectsMissingBackupPath(t *testing.T) {
	err := verifyBackupChecksum(BackupEntry{
		OriginalPath: "traffic.json",
		Existed:      true,
	})
	if err == nil || !strings.Contains(err.Error(), "missing backup path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRestoreBackupFileCreatesParentDirectories(t *testing.T) {
	tempDir := t.TempDir()
	backupPath := filepath.Join(tempDir, "backup.json")
	originalPath := filepath.Join(tempDir, "nested", "restored.json")

	if err := os.WriteFile(backupPath, []byte("payload"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if err := restoreBackupFile(backupPath, originalPath); err != nil {
		t.Fatalf("restoreBackupFile failed: %v", err)
	}

	raw, err := os.ReadFile(originalPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(raw) != "payload" {
		t.Fatalf("restored content = %q, want %q", string(raw), "payload")
	}
}

func TestRestoreBackupFileFailsForMissingBackup(t *testing.T) {
	if err := restoreBackupFile(filepath.Join(t.TempDir(), "missing.json"), filepath.Join(t.TempDir(), "target.json")); err == nil {
		t.Fatal("expected restoreBackupFile to fail for missing backup")
	}
}

func TestWriteBackupManifestWritesReadableManifest(t *testing.T) {
	manifest := BackupManifest{
		AppVersion:    "test-version",
		SourceBackend: "json",
		SourceFile:    "source.json",
		TargetBackend: "journal",
		TargetFile:    "target.json",
		Entries: []BackupEntry{
			{OriginalPath: "source.json"},
		},
	}

	path, err := writeBackupManifest(
		filepath.Join(t.TempDir(), "source.json"),
		filepath.Join(t.TempDir(), "target.json"),
		"backup-id",
		manifest,
	)
	if err != nil {
		t.Fatalf("writeBackupManifest failed: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	var decoded BackupManifest
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if decoded.AppVersion != "test-version" {
		t.Fatalf("decoded manifest = %#v", decoded)
	}
}

func TestWriteBackupManifestFallsBackToSourcePathWhenTargetEmpty(t *testing.T) {
	sourceFile := filepath.Join(t.TempDir(), "source.json")
	path, err := writeBackupManifest(sourceFile, "", "backup-id", BackupManifest{AppVersion: "fallback"})
	if err != nil {
		t.Fatalf("writeBackupManifest failed: %v", err)
	}
	if !strings.HasPrefix(path, sourceFile+".migration-") {
		t.Fatalf("manifest path = %q, want prefix %q", path, sourceFile+".migration-")
	}
}

func TestNewBackendRejectsUnknownName(t *testing.T) {
	if _, err := NewBackend("unknown-backend"); err == nil {
		t.Fatal("expected NewBackend to reject unknown backend")
	}
}

func TestMigrateDataWithOptionsRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name          string
		sourceBackend string
		sourceFile    string
		targetBackend string
		targetFile    string
	}{
		{name: "missing source backend", sourceFile: "a.json", targetBackend: "json", targetFile: "b.json"},
		{name: "missing target backend", sourceBackend: "json", sourceFile: "a.json", targetFile: "b.json"},
		{name: "missing source file", sourceBackend: "json", targetBackend: "journal", targetFile: "b.json"},
		{name: "missing target file", sourceBackend: "json", sourceFile: "a.json", targetBackend: "journal"},
		{name: "identical storage", sourceBackend: "json", sourceFile: "a.json", targetBackend: "json", targetFile: "a.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := MigrateDataWithOptions(tt.sourceBackend, tt.sourceFile, tt.targetBackend, tt.targetFile, MigrationOptions{}); err == nil {
				t.Fatal("expected migration validation error")
			}
		})
	}
}

func TestMigrateDataWithOptionsFailsWhenSourceValidationFails(t *testing.T) {
	sourceName := registerStubBackend(t, "source-invalid", &stubMigrationBackend{
		validateSet: true,
		validate: ValidationReport{
			Backend:  "stub",
			DataFile: "source.json",
			Valid:    false,
			Checks:   []ValidationCheck{{Name: "stub", Status: ValidationStatusFail, Detail: "invalid"}},
		},
	})
	targetName := registerStubBackend(t, "target-valid", &stubMigrationBackend{})

	if _, err := MigrateDataWithOptions(sourceName, "source.json", targetName, "target.json", MigrationOptions{}); err == nil {
		t.Fatal("expected source validation failure")
	}
}

func TestMigrateDataWithOptionsFailsWhenTargetSaveFails(t *testing.T) {
	sourceName := registerStubBackend(t, "source-valid", &stubMigrationBackend{
		data: &TrafficData{
			Records: []TrafficRecord{{BytesSent: 12, Interface: "eth0"}},
		},
	})
	targetName := registerStubBackend(t, "target-save-fail", &stubMigrationBackend{
		saveErr: os.ErrPermission,
	})

	if _, err := MigrateDataWithOptions(sourceName, "source.json", targetName, "target.json", MigrationOptions{}); err == nil {
		t.Fatal("expected target save failure")
	}
}

func TestMigrateDataWithOptionsFailsWhenTargetValidationFails(t *testing.T) {
	sourceName := registerStubBackend(t, "source-valid", &stubMigrationBackend{
		data: &TrafficData{
			Records: []TrafficRecord{{BytesSent: 12, Interface: "eth0"}},
		},
	})
	targetName := registerStubBackend(t, "target-invalid", &stubMigrationBackend{
		validateSet: true,
		validate: ValidationReport{
			Backend:  "stub",
			DataFile: "target.json",
			Valid:    false,
			Checks:   []ValidationCheck{{Name: "stub", Status: ValidationStatusFail, Detail: "invalid"}},
		},
	})

	if _, err := MigrateDataWithOptions(sourceName, "source.json", targetName, "target.json", MigrationOptions{}); err == nil {
		t.Fatal("expected target validation failure")
	}
}

func TestReadTrafficDataFileHandlesEmptyFile(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(dataFile, nil, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	data, err := readTrafficDataFile(dataFile)
	if err != nil {
		t.Fatalf("readTrafficDataFile failed: %v", err)
	}
	if data == nil || len(data.Records) != 0 {
		t.Fatalf("unexpected data from empty file: %#v", data)
	}
}

func TestJSONBackendValidatePassesForExistingSnapshot(t *testing.T) {
	backend := &jsonBackend{cache: make(map[string]jsonCacheEntry)}
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	if err := backend.SaveData(dataFile, &TrafficData{
		Records: []TrafficRecord{{BytesSent: 1, Interface: "eth0"}},
	}); err != nil {
		t.Fatalf("SaveData failed: %v", err)
	}

	report := backend.Validate(dataFile)
	if !report.Valid {
		t.Fatalf("Validate report should be valid: %#v", report)
	}
	if len(report.Checks) < 2 || report.Checks[0].Status != ValidationStatusPass {
		t.Fatalf("unexpected validation checks: %#v", report.Checks)
	}
}

func TestAppendJournalEntryAndReplayJournalFile(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "traffic.json.journal")
	entries := []journalRecordEntry{
		{
			Record: TrafficRecord{
				StartTime: time.Date(2026, time.March, 14, 10, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2026, time.March, 14, 10, 1, 0, 0, time.UTC),
				BytesSent: 10,
				Interface: "eth0",
			},
			SystemBytes:  10,
			MeasuredTime: time.Date(2026, time.March, 14, 10, 1, 0, 0, time.UTC),
		},
		{
			Record: TrafficRecord{
				StartTime: time.Date(2026, time.March, 14, 10, 1, 0, 0, time.UTC),
				EndTime:   time.Date(2026, time.March, 14, 10, 2, 0, 0, time.UTC),
				BytesSent: 20,
				Interface: "eth0",
			},
			SystemBytes:  30,
			MeasuredTime: time.Date(2026, time.March, 14, 10, 2, 0, 0, time.UTC),
		},
	}

	for _, entry := range entries {
		if err := appendJournalEntry(journalPath, entry); err != nil {
			t.Fatalf("appendJournalEntry failed: %v", err)
		}
	}

	data := newBaselineData(0, time.Time{})
	count, err := replayJournalFile(journalPath, data)
	if err != nil {
		t.Fatalf("replayJournalFile failed: %v", err)
	}
	if count != 2 || len(data.Records) != 2 || data.LastSystemBytes != 30 {
		t.Fatalf("unexpected replay result: count=%d data=%#v", count, data)
	}
}

func TestAppendJournalEntryFailsForInvalidPath(t *testing.T) {
	tempDir := t.TempDir()
	parentFile := filepath.Join(tempDir, "parent")
	if err := os.WriteFile(parentFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	err := appendJournalEntry(filepath.Join(parentFile, "traffic.json.journal"), journalRecordEntry{})
	if err == nil {
		t.Fatal("expected appendJournalEntry to fail for invalid path")
	}
}

func TestReplayJournalFileReturnsDecodeError(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "traffic.json.journal")
	if err := os.WriteFile(journalPath, []byte("{invalid\n"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	if _, err := replayJournalFile(journalPath, newBaselineData(0, time.Time{})); err == nil {
		t.Fatal("expected replayJournalFile to fail for invalid JSON")
	}
}

func TestJournalBackendWriteSnapshotLockedClearsJournal(t *testing.T) {
	backend := &journalBackend{cache: make(map[string]journalCacheEntry), snapshotThreshold: 4}
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	if err := os.WriteFile(journalFilePath(dataFile), []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	if err := backend.writeSnapshotLocked(dataFile, nil); err != nil {
		t.Fatalf("writeSnapshotLocked failed: %v", err)
	}
	if _, err := os.Stat(journalFilePath(dataFile)); !os.IsNotExist(err) {
		t.Fatalf("journal sidecar should be removed, stat err = %v", err)
	}

	loaded, err := backend.LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if loaded == nil || len(loaded.Records) != 0 {
		t.Fatalf("unexpected loaded data: %#v", loaded)
	}
}

func TestJournalBackendWriteSnapshotLockedFailsWhenPathIsInvalid(t *testing.T) {
	backend := &journalBackend{cache: make(map[string]journalCacheEntry), snapshotThreshold: 4}
	tempDir := t.TempDir()
	parentFile := filepath.Join(tempDir, "parent")
	if err := os.WriteFile(parentFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	if err := backend.writeSnapshotLocked(filepath.Join(parentFile, "traffic.json"), newBaselineData(0, time.Time{})); err == nil {
		t.Fatal("expected writeSnapshotLocked to fail for invalid path")
	}
}

func TestReadFileStampDetectsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.json")
	if err := os.WriteFile(path, []byte("payload"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	stamp, err := readFileStamp(path)
	if err != nil {
		t.Fatalf("readFileStamp failed: %v", err)
	}
	if !stamp.exists || stamp.size == 0 {
		t.Fatalf("unexpected stamp: %#v", stamp)
	}
}

func TestJournalBackendValidateReportsHealthySnapshotAndJournal(t *testing.T) {
	backend := &journalBackend{cache: make(map[string]journalCacheEntry), snapshotThreshold: 4}
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 14, 12, 0, 0, 0, time.UTC)

	if err := backend.SaveBaseline(dataFile, 1000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	if err := backend.SaveRecord(dataFile, TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 42,
		Interface: "eth0",
	}, 1042, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	report := backend.Validate(dataFile)
	if !report.Valid {
		t.Fatalf("Validate report should be valid: %#v", report)
	}

	var foundSnapshotPass, foundJournalPass bool
	for _, check := range report.Checks {
		if check.Name == "snapshot file" && check.Status == ValidationStatusPass {
			foundSnapshotPass = true
		}
		if check.Name == "journal file" && check.Status == ValidationStatusPass {
			foundJournalPass = true
		}
	}
	if !foundSnapshotPass || !foundJournalPass {
		t.Fatalf("expected snapshot and journal pass checks, got %#v", report.Checks)
	}
}

func TestJournalBackendValidateReportsMissingFilesAsInformational(t *testing.T) {
	backend := &journalBackend{cache: make(map[string]journalCacheEntry), snapshotThreshold: 4}
	report := backend.Validate(filepath.Join(t.TempDir(), "missing.json"))

	if !report.Valid {
		t.Fatalf("Validate report should be valid for missing files: %#v", report)
	}

	var foundSnapshotInfo, foundJournalInfo bool
	for _, check := range report.Checks {
		if check.Name == "snapshot file" && check.Status == ValidationStatusInfo {
			foundSnapshotInfo = true
		}
		if check.Name == "journal file" && check.Status == ValidationStatusInfo {
			foundJournalInfo = true
		}
	}
	if !foundSnapshotInfo || !foundJournalInfo {
		t.Fatalf("expected missing-file info checks, got %#v", report.Checks)
	}
}
