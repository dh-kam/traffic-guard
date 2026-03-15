package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// MigrationReport summarizes one backend-to-backend migration run.
type MigrationReport struct {
	SourceBackend    string
	SourceFile       string
	TargetBackend    string
	TargetFile       string
	AppVersion       string
	DryRun           bool
	BackupManifest   string
	BackupFiles      []string
	RecordsMigrated  int
	BytesMigrated    uint64
	SourceValidation ValidationReport
	TargetValidation ValidationReport
}

type MigrationOptions struct {
	AppVersion string
	DryRun     bool
	Backup     bool
}

type BackupManifest struct {
	CreatedAt     time.Time              `json:"created_at"`
	AppVersion    string                 `json:"app_version,omitempty"`
	SourceBackend string                 `json:"source_backend"`
	SourceFile    string                 `json:"source_file"`
	SourceOptions BackendOptionsSnapshot `json:"source_options"`
	TargetBackend string                 `json:"target_backend"`
	TargetFile    string                 `json:"target_file"`
	TargetOptions BackendOptionsSnapshot `json:"target_options"`
	RecordCount   int                    `json:"record_count"`
	ByteTotal     uint64                 `json:"byte_total"`
	SourceSize    int64                  `json:"source_artifact_size"`
	TargetSize    int64                  `json:"target_artifact_size"`
	Entries       []BackupEntry          `json:"entries"`
}

type BackupEntry struct {
	OriginalPath   string `json:"original_path"`
	Existed        bool   `json:"existed"`
	BackupPath     string `json:"backup_path,omitempty"`
	BackupChecksum string `json:"backup_checksum,omitempty"`
	BackupSize     int64  `json:"backup_size,omitempty"`
	SourceSize     int64  `json:"source_size,omitempty"`
}

type RollbackReport struct {
	ManifestPath    string
	AppVersion      string
	SourceBackend   string
	SourceFile      string
	SourceOptions   BackendOptionsSnapshot
	TargetBackend   string
	TargetFile      string
	TargetOptions   BackendOptionsSnapshot
	SourceSize      int64
	TargetSize      int64
	RecordCount     int
	ByteTotal       uint64
	RestoredFiles   []string
	RemovedFiles    []string
	ChecksumOK      bool
	ChecksumError   string
	ChecksumWarning string
}

type BackendOptionsSnapshot struct {
	JournalSnapshotThreshold int `json:"journal_snapshot_threshold"`
}

func NewBackend(name string) (Backend, error) {
	key := normalizeBackendName(name)

	backendRegistry.mu.RLock()
	defer backendRegistry.mu.RUnlock()

	backend, ok := backendRegistry.backends[key]
	if !ok {
		return nil, fmt.Errorf("unsupported storage backend %q (available: %s)", name, joinBackendNamesLocked())
	}

	return backend.factory(), nil
}

func MigrateData(sourceBackendName, sourceFile, targetBackendName, targetFile string) (MigrationReport, error) {
	return MigrateDataWithOptions(sourceBackendName, sourceFile, targetBackendName, targetFile, MigrationOptions{})
}

func MigrateDataWithOptions(sourceBackendName, sourceFile, targetBackendName, targetFile string, options MigrationOptions) (MigrationReport, error) {
	report := MigrationReport{
		SourceBackend: normalizeBackendName(sourceBackendName),
		SourceFile:    sourceFile,
		TargetBackend: normalizeBackendName(targetBackendName),
		TargetFile:    targetFile,
		AppVersion:    options.AppVersion,
		DryRun:        options.DryRun,
	}

	if report.SourceBackend == "" {
		return report, fmt.Errorf("source backend must not be empty")
	}
	if report.TargetBackend == "" {
		return report, fmt.Errorf("target backend must not be empty")
	}
	if report.SourceFile == "" {
		return report, fmt.Errorf("source file must not be empty")
	}
	if report.TargetFile == "" {
		return report, fmt.Errorf("target file must not be empty")
	}
	if report.SourceBackend == report.TargetBackend && report.SourceFile == report.TargetFile {
		return report, fmt.Errorf("source and target storage are identical")
	}

	sourceBackend, err := NewBackend(report.SourceBackend)
	if err != nil {
		return report, err
	}

	targetBackend, err := NewBackend(report.TargetBackend)
	if err != nil {
		return report, err
	}

	report.SourceValidation = sourceBackend.Validate(report.SourceFile)
	if !report.SourceValidation.Valid {
		return report, fmt.Errorf("source validation failed")
	}

	data, err := sourceBackend.LoadData(report.SourceFile)
	if err != nil {
		return report, err
	}
	report.RecordsMigrated = len(data.Records)
	for _, record := range data.Records {
		report.BytesMigrated += record.BytesSent
	}

	if options.DryRun {
		report.TargetValidation = newValidationReport(report.TargetBackend, report.TargetFile)
		report.TargetValidation.addCheck("migration mode", ValidationStatusInfo, "dry-run; target storage was not modified")
		report.TargetValidation.addCheck("target backend", ValidationStatusInfo, "write path skipped")
		return report, nil
	}

	if options.Backup {
		manifestPath, backupFiles, err := backupMigrationArtifacts(report, sourceBackend, targetBackend, CurrentBackendOptions())
		if err != nil {
			return report, err
		}
		report.BackupManifest = manifestPath
		report.BackupFiles = backupFiles
	}

	if err := targetBackend.SaveData(report.TargetFile, data); err != nil {
		return report, err
	}

	if report.SourceFile == report.TargetFile && report.SourceBackend != report.TargetBackend {
		if err := cleanupSourceArtifacts(sourceBackend, report.SourceFile); err != nil {
			return report, err
		}
	}

	report.TargetValidation = targetBackend.Validate(report.TargetFile)
	if !report.TargetValidation.Valid {
		return report, fmt.Errorf("target validation failed")
	}

	return report, nil
}

func cleanupSourceArtifacts(backend Backend, dataFile string) error {
	cleaner, ok := backend.(ArtifactCleanup)
	if !ok {
		return nil
	}

	if err := cleaner.CleanupArtifacts(dataFile); err != nil {
		return err
	}

	return nil
}

func backupMigrationArtifacts(report MigrationReport, sourceBackend, targetBackend Backend, options BackendOptions) (string, []string, error) {

	type candidateArtifact struct {
		path   string
		source bool
		target bool
	}
	seen := make(map[string]int)
	candidates := make([]candidateArtifact, 0)

	for _, path := range backendArtifactPathsFromBackend(sourceBackend, report.SourceFile) {
		if idx, ok := seen[path]; ok {
			candidates[idx].source = true
			continue
		}
		seen[path] = len(candidates)
		candidates = append(candidates, candidateArtifact{
			path:   path,
			source: true,
			target: false,
		})
	}

	for _, path := range backendArtifactPathsFromBackend(targetBackend, report.TargetFile) {
		if idx, ok := seen[path]; ok {
			candidates[idx].target = true
			continue
		}
		seen[path] = len(candidates)
		candidates = append(candidates, candidateArtifact{
			path:   path,
			source: false,
			target: true,
		})
	}

	backupID := time.Now().UTC().Format("20060102T150405.000000000Z0700")
	manifest := BackupManifest{
		CreatedAt:     time.Now().UTC(),
		AppVersion:    report.AppVersion,
		SourceBackend: report.SourceBackend,
		SourceFile:    report.SourceFile,
		SourceOptions: newBackendOptionsSnapshot(options),
		TargetBackend: report.TargetBackend,
		TargetFile:    report.TargetFile,
		TargetOptions: newBackendOptionsSnapshot(options),
		RecordCount:   report.RecordsMigrated,
		ByteTotal:     report.BytesMigrated,
		Entries:       make([]BackupEntry, 0, len(candidates)),
	}
	backups := make([]string, 0, len(candidates))
	for _, c := range candidates {
		entry, err := createBackupEntry(c.path, backupID)
		if err != nil {
			return "", nil, err
		}
		manifest.Entries = append(manifest.Entries, entry)
		if c.source {
			manifest.SourceSize += entry.SourceSize
		}
		if c.target {
			manifest.TargetSize += entry.SourceSize
		}
		if entry.BackupPath != "" {
			backups = append(backups, entry.BackupPath)
		}
	}

	sort.Slice(manifest.Entries, func(i, j int) bool {
		return manifest.Entries[i].OriginalPath < manifest.Entries[j].OriginalPath
	})

	manifestPath, err := writeBackupManifest(report.SourceFile, report.TargetFile, backupID, manifest)
	if err != nil {
		return "", nil, err
	}

	return manifestPath, backups, nil
}

func backendArtifactPathsFromBackend(backend Backend, dataFile string) []string {
	provider, ok := backend.(ArtifactPathsProvider)
	if !ok {
		return []string{dataFile}
	}

	return provider.ArtifactPaths(dataFile)
}

func createBackupEntry(path, backupID string) (BackupEntry, error) {
	entry := BackupEntry{
		OriginalPath: path,
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return entry, nil
		}
		return BackupEntry{}, err
	}
	entry.Existed = true
	entry.SourceSize = info.Size()

	src, err := os.Open(path)
	if err != nil {
		return BackupEntry{}, err
	}
	defer src.Close()

	backupPath := filepath.Clean(path) + ".bak-" + backupID

	dst, err := os.OpenFile(backupPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode())
	if err != nil {
		return BackupEntry{}, err
	}

	hasher := sha256.New()
	n, err := io.Copy(dst, io.TeeReader(src, hasher))
	if err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Printf("Warning: failed to close backup file after copy error: %v", closeErr)
		}
		return BackupEntry{}, err
	}
	entry.BackupChecksum = hex.EncodeToString(hasher.Sum(nil))
	entry.BackupSize = n
	if err := dst.Sync(); err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Printf("Warning: failed to close backup file after sync error: %v", closeErr)
		}
		return BackupEntry{}, err
	}
	if err := dst.Close(); err != nil {
		return BackupEntry{}, err
	}

	entry.BackupPath = backupPath
	return entry, nil
}

func writeBackupManifest(sourceFile, targetFile, backupID string, manifest BackupManifest) (string, error) {
	manifestBase := filepath.Clean(targetFile)
	if manifestBase == "." || manifestBase == "" {
		manifestBase = filepath.Clean(sourceFile)
	}
	manifestPath := manifestBase + ".migration-" + backupID + ".manifest.json"

	if err := ensureDataDir(manifestPath); err != nil {
		return "", err
	}

	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}

	if err := writeDataAtomic(manifestPath, content, 0644); err != nil {
		return "", err
	}

	return manifestPath, nil
}

func RollbackMigration(manifestPath string) (RollbackReport, error) {
	report := RollbackReport{
		ManifestPath: manifestPath,
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return report, err
	}

	var manifest BackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return report, err
	}

	report.SourceBackend = manifest.SourceBackend
	report.SourceFile = manifest.SourceFile
	report.SourceOptions = manifest.SourceOptions
	report.AppVersion = manifest.AppVersion
	report.TargetBackend = manifest.TargetBackend
	report.TargetFile = manifest.TargetFile
	report.SourceSize = manifest.SourceSize
	report.TargetSize = manifest.TargetSize
	report.TargetOptions = manifest.TargetOptions
	report.RecordCount = manifest.RecordCount
	report.ByteTotal = manifest.ByteTotal
	report.ChecksumOK = true

	for _, entry := range manifest.Entries {
		if entry.Existed {
			if entry.BackupChecksum == "" {
				report.ChecksumWarning = "backup checksum missing; verification skipped (legacy manifest)"
				continue
			}
			if err := verifyBackupChecksum(entry); err != nil {
				report.ChecksumOK = false
				report.ChecksumError = err.Error()
				return report, err
			}
		}
	}

	for _, entry := range manifest.Entries {
		if entry.Existed {
			if entry.BackupPath == "" {
				return report, fmt.Errorf("backup entry for %q is missing backup path", entry.OriginalPath)
			}
			if err := restoreBackupFile(entry.BackupPath, entry.OriginalPath); err != nil {
				return report, err
			}
			report.RestoredFiles = append(report.RestoredFiles, entry.OriginalPath)
			continue
		}

		if err := os.Remove(entry.OriginalPath); err != nil && !os.IsNotExist(err) {
			return report, err
		}
		report.RemovedFiles = append(report.RemovedFiles, entry.OriginalPath)
	}

	return report, nil
}

func newBackendOptionsSnapshot(options BackendOptions) BackendOptionsSnapshot {
	return BackendOptionsSnapshot{
		JournalSnapshotThreshold: options.JournalSnapshotThreshold,
	}
}

func restoreBackupFile(backupPath, originalPath string) error {
	info, err := os.Stat(backupPath)
	if err != nil {
		return err
	}

	src, err := os.Open(backupPath)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := ensureDataDir(originalPath); err != nil {
		return err
	}

	dst, err := os.OpenFile(originalPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Printf("Warning: failed to close restored file after copy error: %v", closeErr)
		}
		return err
	}
	if err := dst.Sync(); err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Printf("Warning: failed to close restored file after sync error: %v", closeErr)
		}
		return err
	}
	return dst.Close()
}

func verifyBackupChecksum(entry BackupEntry) error {
	if !entry.Existed {
		return nil
	}

	if entry.BackupPath == "" {
		return fmt.Errorf("backup entry for %q is missing backup path", entry.OriginalPath)
	}

	sum, err := calculateSHA256(entry.BackupPath)
	if err != nil {
		return fmt.Errorf("failed to compute checksum for %q: %w", entry.BackupPath, err)
	}
	if sum != entry.BackupChecksum {
		return fmt.Errorf("checksum mismatch for %q", entry.OriginalPath)
	}
	info, err := os.Stat(entry.BackupPath)
	if err != nil {
		return err
	}
	if info.Size() != entry.BackupSize {
		return fmt.Errorf("checksum validated but backup size mismatch for %q", entry.OriginalPath)
	}

	return nil
}

func calculateSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}
