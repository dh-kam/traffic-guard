package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrateDataMovesRecordsBetweenBackends(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 1000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 321,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1321, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	targetFile := filepath.Join(t.TempDir(), "traffic-journal.json")
	report, err := MigrateData("json", dataFile, "journal", targetFile)
	if err != nil {
		t.Fatalf("MigrateData failed: %v", err)
	}

	if report.RecordsMigrated != 1 {
		t.Fatalf("RecordsMigrated = %d, want 1", report.RecordsMigrated)
	}
	if report.BytesMigrated != 321 {
		t.Fatalf("BytesMigrated = %d, want 321", report.BytesMigrated)
	}
	if !report.SourceValidation.Valid || !report.TargetValidation.Valid {
		t.Fatalf("validation failed: %#v", report)
	}

	targetBackend, err := NewBackend("journal")
	if err != nil {
		t.Fatalf("NewBackend failed: %v", err)
	}

	data, err := targetBackend.LoadData(targetFile)
	if err != nil {
		t.Fatalf("target LoadData failed: %v", err)
	}
	if len(data.Records) != 1 {
		t.Fatalf("len(data.Records) = %d, want 1", len(data.Records))
	}
}

func TestMigrateDataCleansJournalSidecarWhenLeavingJournal(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 128})
	useTestBackend(t, "journal")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 11, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 2000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 45,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 2045, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	if _, err := os.Stat(journalFilePath(dataFile)); err != nil {
		t.Fatalf("expected journal sidecar before migration: %v", err)
	}

	report, err := MigrateData("journal", dataFile, "json", dataFile)
	if err != nil {
		t.Fatalf("MigrateData failed: %v", err)
	}
	if !report.TargetValidation.Valid {
		t.Fatalf("target validation failed: %#v", report.TargetValidation)
	}
	if _, err := os.Stat(journalFilePath(dataFile)); !os.IsNotExist(err) {
		t.Fatalf("journal sidecar still present after migration: %v", err)
	}
}

func TestMigrateDataDryRunDoesNotModifyTarget(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 12, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 1000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 99,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1099, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	targetFile := filepath.Join(t.TempDir(), "traffic-target.json")
	report, err := MigrateDataWithOptions("json", dataFile, "journal", targetFile, MigrationOptions{DryRun: true})
	if err != nil {
		t.Fatalf("MigrateDataWithOptions failed: %v", err)
	}

	if !report.DryRun {
		t.Fatal("report should indicate dry-run")
	}
	if report.RecordsMigrated != 1 || report.BytesMigrated != 99 {
		t.Fatalf("unexpected migration preview: %#v", report)
	}
	if report.TargetValidation.Valid != true {
		t.Fatalf("dry-run target validation should remain informational: %#v", report.TargetValidation)
	}
	if _, err := os.Stat(targetFile); !os.IsNotExist(err) {
		t.Fatalf("target file should not exist after dry-run: %v", err)
	}
	if _, err := os.Stat(journalFilePath(targetFile)); !os.IsNotExist(err) {
		t.Fatalf("target journal should not exist after dry-run: %v", err)
	}
}

func TestMigrateDataBackupCreatesCopiesBeforeRewrite(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 128})
	useTestBackend(t, "journal")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 13, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 3000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 111,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 3111, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	report, err := MigrateDataWithOptions("journal", dataFile, "json", dataFile, MigrationOptions{Backup: true, AppVersion: "test-version"})
	if err != nil {
		t.Fatalf("MigrateDataWithOptions failed: %v", err)
	}
	if report.BackupManifest == "" {
		t.Fatal("expected backup manifest path")
	}
	if len(report.BackupFiles) < 2 {
		t.Fatalf("expected snapshot and journal backups, got %#v", report.BackupFiles)
	}

	for _, backupPath := range report.BackupFiles {
		if _, err := os.Stat(backupPath); err != nil {
			t.Fatalf("backup file missing %q: %v", backupPath, err)
		}
	}
	if _, err := os.Stat(report.BackupManifest); err != nil {
		t.Fatalf("backup manifest missing %q: %v", report.BackupManifest, err)
	}

	raw, err := os.ReadFile(report.BackupManifest)
	if err != nil {
		t.Fatalf("failed to read backup manifest: %v", err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("failed to unmarshal backup manifest: %v", err)
	}
	if manifest.AppVersion != "test-version" {
		t.Fatalf("unexpected app version in manifest: %#v", manifest)
	}
	if len(manifest.Entries) != 2 {
		t.Fatalf("unexpected manifest entry count: %d", len(manifest.Entries))
	}
	for _, entry := range manifest.Entries {
		if !entry.Existed {
			continue
		}
		if entry.BackupChecksum == "" {
			t.Fatalf("missing backup checksum for %q: %#v", entry.OriginalPath, entry)
		}
	}
	if manifest.RecordCount != 1 || manifest.ByteTotal != 111 {
		t.Fatalf("unexpected migration totals in manifest: %#v", manifest)
	}
	if manifest.SourceOptions.JournalSnapshotThreshold != 128 || manifest.TargetOptions.JournalSnapshotThreshold != 128 {
		t.Fatalf("unexpected options in manifest: %#v", manifest)
	}
	if manifest.SourceSize <= 0 {
		t.Fatalf("expected source artifact size to be positive: %#v", manifest)
	}
	if manifest.SourceSize < manifest.TargetSize {
		t.Fatalf("expected source artifact size to be >= target artifact size: %#v", manifest)
	}
}

func TestRollbackMigrationFailsOnBackupChecksumMismatch(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 128})
	useTestBackend(t, "journal")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 15, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 5000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 333,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 5333, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	report, err := MigrateDataWithOptions("journal", dataFile, "json", dataFile, MigrationOptions{Backup: true, AppVersion: "test-version"})
	if err != nil {
		t.Fatalf("MigrateDataWithOptions failed: %v", err)
	}
	if report.BackupManifest == "" {
		t.Fatal("expected backup manifest path")
	}

	raw, err := os.ReadFile(report.BackupManifest)
	if err != nil {
		t.Fatalf("failed to read backup manifest: %v", err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("failed to unmarshal backup manifest: %v", err)
	}
	if len(manifest.Entries) == 0 {
		t.Fatal("expected manifest entries")
	}

	var backupPath string
	for _, entry := range manifest.Entries {
		if entry.BackupPath != "" {
			backupPath = entry.BackupPath
			break
		}
	}
	if backupPath == "" {
		t.Fatal("expected at least one backup path")
	}

	data, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("failed to read backup file: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("unexpected empty backup file")
	}
	data[0] ^= 0xFF
	if err := os.WriteFile(backupPath, data, 0o600); err != nil {
		t.Fatalf("failed to tamper with backup file: %v", err)
	}

	rollback, err := RollbackMigration(report.BackupManifest)
	if err == nil {
		t.Fatal("expected rollback to fail due to checksum mismatch")
	}
	if rollback.ChecksumOK {
		t.Fatalf("expected checksum check to fail: %#v", rollback)
	}
	if rollback.ChecksumError == "" {
		t.Fatal("expected checksum error detail")
	}
}

func TestRollbackMigrationAllowsLegacyManifestsWithoutChecksum(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 128})
	useTestBackend(t, "journal")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 16, 10, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 6000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 444,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 6444, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	report, err := MigrateDataWithOptions("journal", dataFile, "json", dataFile, MigrationOptions{Backup: true, AppVersion: "test-version"})
	if err != nil {
		t.Fatalf("MigrateDataWithOptions failed: %v", err)
	}

	raw, err := os.ReadFile(report.BackupManifest)
	if err != nil {
		t.Fatalf("failed to read backup manifest: %v", err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("failed to unmarshal backup manifest: %v", err)
	}
	for i := range manifest.Entries {
		manifest.Entries[i].BackupChecksum = ""
	}

	legacyManifest := filepath.Join(t.TempDir(), "legacy.manifest.json")
	legacyContent, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal legacy manifest: %v", err)
	}
	if err := os.WriteFile(legacyManifest, legacyContent, 0o644); err != nil {
		t.Fatalf("failed to write legacy manifest: %v", err)
	}

	rollback, err := RollbackMigration(legacyManifest)
	if err != nil {
		t.Fatalf("RollbackMigration failed: %v", err)
	}
	if rollback.ChecksumWarning == "" {
		t.Fatal("expected checksum warning for legacy manifest")
	}
	if rollback.ChecksumError != "" {
		t.Fatalf("expected no checksum error for legacy manifest: %s", rollback.ChecksumError)
	}
	if !rollback.ChecksumOK {
		t.Fatalf("expected checksum check to pass in compatibility mode: %#v", rollback)
	}
}

func TestRollbackMigrationRestoresBackedUpFiles(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 128})
	useTestBackend(t, "journal")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Date(2026, time.March, 15, 14, 0, 0, 0, time.UTC)

	if err := SaveBaseline(dataFile, 4000, now.Add(-time.Minute)); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 222,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 4222, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	report, err := MigrateDataWithOptions("journal", dataFile, "json", dataFile, MigrationOptions{Backup: true, AppVersion: "test-version"})
	if err != nil {
		t.Fatalf("MigrateDataWithOptions failed: %v", err)
	}

	if _, err := os.Stat(journalFilePath(dataFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file should be gone after migration: %v", err)
	}

	rollback, err := RollbackMigration(report.BackupManifest)
	if err != nil {
		t.Fatalf("RollbackMigration failed: %v", err)
	}
	if rollback.SourceSize <= 0 {
		t.Fatalf("expected rollback source size summary: %#v", rollback)
	}
	if rollback.TargetSize <= 0 {
		t.Fatalf("expected rollback target size summary: %#v", rollback)
	}
	if !rollback.ChecksumOK {
		t.Fatalf("expected checksum check to pass: %#v", rollback)
	}
	if len(rollback.RestoredFiles) == 0 {
		t.Fatal("expected restored files")
	}
	if rollback.AppVersion != "test-version" || rollback.RecordCount != 1 || rollback.ByteTotal != 222 {
		t.Fatalf("unexpected rollback metadata: %#v", rollback)
	}
	if rollback.SourceOptions.JournalSnapshotThreshold != 128 || rollback.TargetOptions.JournalSnapshotThreshold != 128 {
		t.Fatalf("unexpected rollback options: %#v", rollback)
	}

	if _, err := os.Stat(journalFilePath(dataFile)); err != nil {
		t.Fatalf("journal file should be restored after rollback: %v", err)
	}

	journalBackend, err := NewBackend("journal")
	if err != nil {
		t.Fatalf("NewBackend failed: %v", err)
	}
	data, err := journalBackend.LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData after rollback failed: %v", err)
	}
	if len(data.Records) != 1 || data.Records[0].BytesSent != 222 {
		t.Fatalf("unexpected restored data: %#v", data.Records)
	}
}
