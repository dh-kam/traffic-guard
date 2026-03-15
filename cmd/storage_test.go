package cmd

import (
	"bytes"
	"github.com/dh-kam/traffic-guard/internal/i18n"
	"strings"
	"testing"

	"github.com/dh-kam/traffic-guard/internal/storage"
)

func withEnglishStorage(t *testing.T) {
	t.Helper()
	old := i18n.CurrentLanguage()
	t.Cleanup(func() {
		_ = i18n.SetLanguage(old)
	})
	if err := i18n.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage(en) failed: %v", err)
	}
}

func TestWriteStorageInfoIncludesActiveBackendAndRegistryDetails(t *testing.T) {
	withEnglishStorage(t)
	if err := storage.SetBackendOptions(storage.BackendOptions{JournalSnapshotThreshold: 12}); err != nil {
		t.Fatalf("SetBackendOptions failed: %v", err)
	}
	t.Cleanup(func() {
		if err := storage.SetBackendOptions(storage.DefaultBackendOptions()); err != nil {
			t.Fatalf("failed to restore backend options: %v", err)
		}
	})

	if err := storage.SetBackend("journal"); err != nil {
		t.Fatalf("SetBackend failed: %v", err)
	}
	t.Cleanup(func() {
		if err := storage.SetBackend("json"); err != nil {
			t.Fatalf("failed to restore backend: %v", err)
		}
	})

	var out bytes.Buffer
	writeStorageInfo(&out, Config{
		DataFile:                 "/tmp/traffic.json",
		StorageBackend:           "journal",
		JournalSnapshotThreshold: 12,
	})

	output := out.String()
	for _, want := range []string{
		"Data file: /tmp/traffic.json",
		"Active backend: journal",
		"Configured backend: journal",
		"Journal snapshot threshold: 12",
		"- json: JSON snapshot file with in-memory cache",
		"- journal: Snapshot file plus append-only sidecar journal",
		"- memory: Process-local in-memory backend for tests and ephemeral runs",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q:\n%s", want, output)
		}
	}
}

func TestWriteStorageValidationIncludesFailures(t *testing.T) {
	withEnglishStorage(t)
	var out bytes.Buffer
	writeStorageValidation(&out, storage.ValidationReport{
		Backend:  "journal",
		DataFile: "/tmp/traffic.json",
		Valid:    false,
		Checks: []storage.ValidationCheck{
			{Name: "snapshot file", Status: storage.ValidationStatusPass, Detail: "readable"},
			{Name: "journal file", Status: storage.ValidationStatusFail, Detail: "unexpected EOF"},
		},
	})

	output := out.String()
	for _, want := range []string{
		"=== Storage Validation ===",
		"Backend: journal",
		"Valid: false",
		"- [pass] snapshot file: readable",
		"- [fail] journal file: unexpected EOF",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q:\n%s", want, output)
		}
	}
}

func TestWriteStorageMigrationIncludesSummaryAndValidations(t *testing.T) {
	withEnglishStorage(t)
	var out bytes.Buffer
	writeStorageMigration(&out, storage.MigrationReport{
		SourceBackend:   "json",
		SourceFile:      "/tmp/source.json",
		TargetBackend:   "journal",
		TargetFile:      "/tmp/target.json",
		AppVersion:      "test-version",
		DryRun:          true,
		BackupManifest:  "/tmp/backup.manifest.json",
		BackupFiles:     []string{"/tmp/source.json.bak"},
		RecordsMigrated: 3,
		BytesMigrated:   1234,
		SourceValidation: storage.ValidationReport{
			Backend:  "json",
			DataFile: "/tmp/source.json",
			Valid:    true,
			Checks: []storage.ValidationCheck{
				{Name: "data file", Status: storage.ValidationStatusPass, Detail: "readable"},
			},
		},
		TargetValidation: storage.ValidationReport{
			Backend:  "journal",
			DataFile: "/tmp/target.json",
			Valid:    true,
			Checks: []storage.ValidationCheck{
				{Name: "journal file", Status: storage.ValidationStatusInfo, Detail: "missing"},
			},
		},
	})

	output := out.String()
	for _, want := range []string{
		"=== Storage Migration ===",
		"Source: json (/tmp/source.json)",
		"Target: journal (/tmp/target.json)",
		"App version: test-version",
		"Dry run: true",
		"Backup manifest: /tmp/backup.manifest.json",
		"Records migrated: 3",
		"Bytes migrated: 1234",
		"Backups created: 1",
		"Backup files:",
		"- /tmp/source.json.bak",
		"Source validation:",
		"Target validation:",
		"- [pass] data file: readable",
		"- [info] journal file: missing",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q:\n%s", want, output)
		}
	}
}

func TestWriteStorageRollbackIncludesRestoredAndRemovedFiles(t *testing.T) {
	withEnglishStorage(t)
	var out bytes.Buffer
	writeStorageRollback(&out, storage.RollbackReport{
		ManifestPath:  "/tmp/backup.manifest.json",
		AppVersion:    "test-version",
		SourceBackend: "journal",
		SourceFile:    "/tmp/source.json",
		SourceOptions: storage.BackendOptionsSnapshot{JournalSnapshotThreshold: 128},
		TargetBackend: "json",
		TargetFile:    "/tmp/target.json",
		TargetOptions: storage.BackendOptionsSnapshot{JournalSnapshotThreshold: 128},
		ChecksumOK:    true,
		RecordCount:   7,
		ByteTotal:     4096,
		RestoredFiles: []string{"/tmp/source.json"},
		RemovedFiles:  []string{"/tmp/target.journal"},
	})

	output := out.String()
	for _, want := range []string{
		"=== Storage Rollback ===",
		"Manifest: /tmp/backup.manifest.json",
		"App version: test-version",
		"Source: journal (/tmp/source.json)",
		"Target: json (/tmp/target.json)",
		"Source journal snapshot threshold: 128",
		"Target journal snapshot threshold: 128",
		"Source artifact size: 0",
		"Target artifact size: 0",
		"Backup checksum verified: true",
		"Manifest record count: 7",
		"Manifest byte total: 4096",
		"Restored files: 1",
		"Removed files: 1",
		"Restored:",
		"- /tmp/source.json",
		"Removed:",
		"- /tmp/target.journal",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q:\n%s", want, output)
		}
	}
}

func TestResolveStorageMigrationDefaultsToConfiguredStorage(t *testing.T) {
	storageMigrateFromBackend = ""
	storageMigrateFromFile = ""
	storageMigrateTo = "journal"
	storageMigrateToFile = ""
	storageMigrateBackup = false
	storageMigrateDryRun = false

	sourceBackend, sourceFile, targetBackend, targetFile := resolveStorageMigration(Config{
		DataFile:       "/var/lib/traffic.json",
		StorageBackend: "json",
	})

	if sourceBackend != "json" || sourceFile != "/var/lib/traffic.json" || targetBackend != "journal" || targetFile != "/var/lib/traffic.json" {
		t.Fatalf("unexpected migration resolution: %q %q %q %q", sourceBackend, sourceFile, targetBackend, targetFile)
	}
}

func TestResolveStorageMigrationAllowsExplicitSourceOverrides(t *testing.T) {
	storageMigrateFromBackend = "memory"
	storageMigrateFromFile = "/tmp/source.json"
	storageMigrateTo = "json"
	storageMigrateToFile = "/tmp/target.json"
	storageMigrateBackup = true
	storageMigrateDryRun = true

	sourceBackend, sourceFile, targetBackend, targetFile := resolveStorageMigration(Config{
		DataFile:       "/var/lib/traffic.json",
		StorageBackend: "journal",
	})

	if sourceBackend != "memory" || sourceFile != "/tmp/source.json" || targetBackend != "json" || targetFile != "/tmp/target.json" {
		t.Fatalf("unexpected migration resolution: %q %q %q %q", sourceBackend, sourceFile, targetBackend, targetFile)
	}
}
