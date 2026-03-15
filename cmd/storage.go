package cmd

import (
	"fmt"
	"io"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	storagepkg "github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/spf13/cobra"
)

var (
	storageMigrateFromBackend string
	storageMigrateFromFile    string
	storageMigrateTo          string
	storageMigrateToFile      string
	storageMigrateBackup      bool
	storageMigrateDryRun      bool
	storageRollbackManifest   string
)

var storageCmd = &cobra.Command{
	Use:   "storage",
	Short: "Show storage backend configuration",
	Long:  `Display the active storage backend, backend-specific options, and registered implementations.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		writeStorageInfo(cmd.OutOrStdout(), GetConfig())
		return nil
	},
}

var storageValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate the active storage backend and data files",
	RunE: func(cmd *cobra.Command, args []string) error {
		report := storagepkg.ValidateDataFile(GetConfig().DataFile)
		writeStorageValidation(cmd.OutOrStdout(), report)
		if !report.Valid {
			return fmt.Errorf("storage validation failed")
		}
		return nil
	},
}

var storageMigrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Migrate traffic data to another storage backend",
	RunE: func(cmd *cobra.Command, args []string) error {
		sourceBackend, sourceFile, targetBackend, targetFile := resolveStorageMigration(GetConfig())
		report, err := storagepkg.MigrateDataWithOptions(sourceBackend, sourceFile, targetBackend, targetFile, storagepkg.MigrationOptions{
			AppVersion: Version,
			Backup:     storageMigrateBackup,
			DryRun:     storageMigrateDryRun,
		})
		writeStorageMigration(cmd.OutOrStdout(), report)
		return err
	},
}

var storageRollbackCmd = &cobra.Command{
	Use:   "rollback",
	Short: "Restore files from a migration backup manifest",
	RunE: func(cmd *cobra.Command, args []string) error {
		report, err := storagepkg.RollbackMigration(storageRollbackManifest)
		writeStorageRollback(cmd.OutOrStdout(), report)
		return err
	},
}

func init() {
	storageMigrateCmd.Flags().StringVar(&storageMigrateFromBackend, "from-backend", "", "Source storage backend (defaults to --storage-backend)")
	storageMigrateCmd.Flags().StringVar(&storageMigrateFromFile, "from-file", "", "Source data file path (defaults to --data-file)")
	storageMigrateCmd.Flags().StringVar(&storageMigrateTo, "to", "", "Target storage backend")
	storageMigrateCmd.Flags().StringVar(&storageMigrateToFile, "to-file", "", "Target data file path (defaults to --data-file)")
	storageMigrateCmd.Flags().BoolVar(&storageMigrateBackup, "backup", false, "Create backup copies of affected storage files before writing")
	storageMigrateCmd.Flags().BoolVar(&storageMigrateDryRun, "dry-run", false, "Preview migration without modifying target storage")
	storageMigrateCmd.MarkFlagRequired("to")
	storageRollbackCmd.Flags().StringVar(&storageRollbackManifest, "manifest", "", "Backup manifest file produced by storage migrate --backup")
	storageRollbackCmd.MarkFlagRequired("manifest")

	storageCmd.AddCommand(storageMigrateCmd)
	storageCmd.AddCommand(storageRollbackCmd)
	storageCmd.AddCommand(storageValidateCmd)
	rootCmd.AddCommand(storageCmd)
}

func writeStorageInfo(out io.Writer, cfg Config) {
	options := storagepkg.CurrentBackendOptions()

	fmt.Fprintln(out, i18n.T("cmd.storage.header_config"))
	fmt.Fprintf(out, i18n.T("cmd.storage.data_file")+"\n", cfg.DataFile)
	fmt.Fprintf(out, i18n.T("cmd.storage.active_backend")+"\n", storagepkg.CurrentBackendName())
	fmt.Fprintf(out, i18n.T("cmd.storage.configured_backend")+"\n", cfg.StorageBackend)
	fmt.Fprintf(out, i18n.T("cmd.storage.journal_snapshot_threshold")+"\n", options.JournalSnapshotThreshold)
	fmt.Fprintln(out)
	fmt.Fprintln(out, i18n.T("cmd.storage.registered_backends"))

	for _, backend := range storagepkg.RegisteredBackends() {
		fmt.Fprintf(out, "- %s: %s\n", backend.Name, backend.Description)
	}
}

func writeStorageValidation(out io.Writer, report storagepkg.ValidationReport) {
	fmt.Fprintln(out, i18n.T("cmd.storage.validation_header"))
	fmt.Fprintf(out, i18n.T("cmd.storage.backend")+"\n", report.Backend)
	fmt.Fprintf(out, i18n.T("cmd.storage.data_file")+"\n", report.DataFile)
	fmt.Fprintf(out, i18n.T("cmd.storage.valid")+"\n", report.Valid)

	for _, check := range report.Checks {
		fmt.Fprintf(out, i18n.T("cmd.storage.validation_line")+"\n", check.Status, check.Name, check.Detail)
	}
}

func writeStorageMigration(out io.Writer, report storagepkg.MigrationReport) {
	fmt.Fprintln(out, i18n.T("cmd.storage.migration_header"))
	fmt.Fprintf(out, i18n.T("cmd.storage.source")+"\n", report.SourceBackend, report.SourceFile)
	fmt.Fprintf(out, i18n.T("cmd.storage.target")+"\n", report.TargetBackend, report.TargetFile)
	if report.AppVersion != "" {
		fmt.Fprintf(out, i18n.T("cmd.storage.app_version")+"\n", report.AppVersion)
	}
	fmt.Fprintf(out, i18n.T("cmd.storage.dry_run")+"\n", report.DryRun)
	if report.BackupManifest != "" {
		fmt.Fprintf(out, i18n.T("cmd.storage.backup_manifest")+"\n", report.BackupManifest)
	}
	fmt.Fprintf(out, i18n.T("cmd.storage.records_migrated")+"\n", report.RecordsMigrated)
	fmt.Fprintf(out, i18n.T("cmd.storage.bytes_migrated")+"\n", report.BytesMigrated)
	fmt.Fprintf(out, i18n.T("cmd.storage.backups_created")+"\n", len(report.BackupFiles))
	fmt.Fprintln(out)
	if len(report.BackupFiles) > 0 {
		fmt.Fprintln(out, i18n.T("cmd.storage.backup_files"))
		for _, path := range report.BackupFiles {
			fmt.Fprintf(out, "- %s\n", path)
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintln(out, i18n.T("cmd.storage.source_validation"))
	writeStorageValidation(out, report.SourceValidation)
	fmt.Fprintln(out)
	fmt.Fprintln(out, i18n.T("cmd.storage.target_validation"))
	writeStorageValidation(out, report.TargetValidation)
}

func writeStorageRollback(out io.Writer, report storagepkg.RollbackReport) {
	fmt.Fprintln(out, i18n.T("cmd.storage.rollback_header"))
	fmt.Fprintf(out, i18n.T("cmd.storage.rollback_file")+"\n", report.ManifestPath)
	if report.AppVersion != "" {
		fmt.Fprintf(out, i18n.T("cmd.storage.app_version")+"\n", report.AppVersion)
	}
	fmt.Fprintf(out, i18n.T("cmd.storage.source")+"\n", report.SourceBackend, report.SourceFile)
	fmt.Fprintf(out, i18n.T("cmd.storage.target")+"\n", report.TargetBackend, report.TargetFile)
	fmt.Fprintf(out, i18n.T("cmd.storage.source_threshold")+"\n", report.SourceOptions.JournalSnapshotThreshold)
	fmt.Fprintf(out, i18n.T("cmd.storage.target_threshold")+"\n", report.TargetOptions.JournalSnapshotThreshold)
	fmt.Fprintf(out, i18n.T("cmd.storage.source_artifact_size")+"\n", report.SourceSize)
	fmt.Fprintf(out, i18n.T("cmd.storage.target_artifact_size")+"\n", report.TargetSize)
	fmt.Fprintf(out, i18n.T("cmd.storage.checksum_verified")+"\n", report.ChecksumOK)
	if report.ChecksumWarning != "" {
		fmt.Fprintf(out, i18n.T("cmd.storage.checksum_warning")+"\n", report.ChecksumWarning)
	}
	if report.ChecksumError != "" {
		fmt.Fprintf(out, i18n.T("cmd.storage.checksum_error")+"\n", report.ChecksumError)
	}
	fmt.Fprintf(out, i18n.T("cmd.storage.manifest_record_count")+"\n", report.RecordCount)
	fmt.Fprintf(out, i18n.T("cmd.storage.manifest_byte_total")+"\n", report.ByteTotal)
	fmt.Fprintf(out, i18n.T("cmd.storage.restored_files")+"\n", len(report.RestoredFiles))
	fmt.Fprintf(out, i18n.T("cmd.storage.removed_files")+"\n", len(report.RemovedFiles))
	if len(report.RestoredFiles) > 0 {
		fmt.Fprintln(out, i18n.T("cmd.storage.restored"))
		for _, path := range report.RestoredFiles {
			fmt.Fprintf(out, "- %s\n", path)
		}
	}
	if len(report.RemovedFiles) > 0 {
		fmt.Fprintln(out, i18n.T("cmd.storage.removed"))
		for _, path := range report.RemovedFiles {
			fmt.Fprintf(out, "- %s\n", path)
		}
	}
}

func resolveStorageMigration(cfg Config) (sourceBackend, sourceFile, targetBackend, targetFile string) {
	sourceBackend = storageMigrateFromBackend
	if sourceBackend == "" {
		sourceBackend = cfg.StorageBackend
	}

	sourceFile = storageMigrateFromFile
	if sourceFile == "" {
		sourceFile = cfg.DataFile
	}

	targetBackend = storageMigrateTo

	targetFile = storageMigrateToFile
	if targetFile == "" {
		targetFile = cfg.DataFile
	}

	return sourceBackend, sourceFile, targetBackend, targetFile
}
