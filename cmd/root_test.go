package cmd

import (
	"bytes"
	"testing"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/storage"
)

func TestStorageBackendFlagDefaultIsJSON(t *testing.T) {
	flag := rootCmd.PersistentFlags().Lookup("storage-backend")
	if flag == nil {
		t.Fatal("storage-backend flag not found")
	}

	if flag.DefValue != "json" {
		t.Fatalf("storage-backend default = %q, want %q", flag.DefValue, "json")
	}
}

func TestJournalSnapshotThresholdFlagDefault(t *testing.T) {
	flag := rootCmd.PersistentFlags().Lookup("journal-snapshot-threshold")
	if flag == nil {
		t.Fatal("journal-snapshot-threshold flag not found")
	}

	if flag.DefValue != "256" {
		t.Fatalf("journal-snapshot-threshold default = %q, want %q", flag.DefValue, "256")
	}
}

func TestPprofFlagDefaultIsEmpty(t *testing.T) {
	flag := rootCmd.PersistentFlags().Lookup("pprof")
	if flag == nil {
		t.Fatal("pprof flag not found")
	}
	if flag.DefValue != "" {
		t.Fatalf("pprof default = %q, want %q", flag.DefValue, "")
	}
}

func TestStorageBackendCanBeSelectedThroughPreRun(t *testing.T) {
	defer func() {
		_ = i18n.SetLanguage("en")
	}()

	t.Setenv("TRAFFIC_LANG", "en")
	t.Setenv("LANG", "en")
	if err := storage.SetBackend("json"); err != nil {
		t.Fatalf("failed to set json backend: %v", err)
	}

	t.Setenv("TRAFFIC_STORAGE_BACKEND", "memory")
	t.Setenv("TRAFFIC_JOURNAL_SNAPSHOT_THRESHOLD", "12")
	initConfig()

	if err := rootCmd.PersistentPreRunE(rootCmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE failed: %v", err)
	}

	if got := storage.CurrentBackendName(); got != "memory" {
		t.Fatalf("current backend = %q, want %q", got, "memory")
	}
	if got := storage.CurrentBackendOptions().JournalSnapshotThreshold; got != 12 {
		t.Fatalf("journal snapshot threshold = %d, want %d", got, 12)
	}

	if err := storage.SetBackend("json"); err != nil {
		t.Fatalf("failed to restore json backend: %v", err)
	}
	if err := storage.SetBackendOptions(storage.DefaultBackendOptions()); err != nil {
		t.Fatalf("failed to restore backend options: %v", err)
	}
}

func TestLanguageCanBeSelectedThroughPreRun(t *testing.T) {
	defer func() {
		_ = i18n.SetLanguage("en")
	}()

	t.Setenv("TRAFFIC_LANG", "ko")
	if err := rootCmd.PersistentFlags().Set("lang", "ko"); err != nil {
		t.Fatalf("failed to set lang flag: %v", err)
	}
	if err := storage.SetBackend("json"); err != nil {
		t.Fatalf("failed to set json backend: %v", err)
	}
	initConfig()

	if err := rootCmd.PersistentPreRunE(rootCmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE failed: %v", err)
	}

	if got := i18n.CurrentLanguage(); got != "ko" {
		t.Fatalf("current language = %q, want %q", got, "ko")
	}

	if err := storage.SetBackend("json"); err != nil {
		t.Fatalf("failed to restore json backend: %v", err)
	}
	if err := storage.SetBackendOptions(storage.DefaultBackendOptions()); err != nil {
		t.Fatalf("failed to restore backend options: %v", err)
	}
}

func TestGetConfigReturnsExpectedValues(t *testing.T) {
	if err := storage.SetBackend("json"); err != nil {
		t.Fatalf("failed to set json backend: %v", err)
	}

	if err := rootCmd.PersistentFlags().Set("interface", "wlp3s0"); err != nil {
		t.Fatalf("failed to set interface flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("interval", "30s"); err != nil {
		t.Fatalf("failed to set interval flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("data-file", "tmp.json"); err != nil {
		t.Fatalf("failed to set data-file flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("actions-dir", "tmp-actions"); err != nil {
		t.Fatalf("failed to set actions-dir flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("threshold", "0.42"); err != nil {
		t.Fatalf("failed to set threshold flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("volume", "7G"); err != nil {
		t.Fatalf("failed to set volume flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("storage-backend", "memory"); err != nil {
		t.Fatalf("failed to set storage-backend flag: %v", err)
	}
	if err := rootCmd.PersistentFlags().Set("journal-snapshot-threshold", "99"); err != nil {
		t.Fatalf("failed to set journal-snapshot-threshold flag: %v", err)
	}

	cfg := GetConfig()

	if got := cfg.NetworkInterface; got != "wlp3s0" {
		t.Fatalf("network interface = %q, want %q", got, "wlp3s0")
	}
	if got := cfg.CheckInterval; got != "30s" {
		t.Fatalf("check interval = %q, want %q", got, "30s")
	}
	if got := cfg.DataFile; got != "tmp.json" {
		t.Fatalf("data file = %q, want %q", got, "tmp.json")
	}
	if got := cfg.ActionsDir; got != "tmp-actions" {
		t.Fatalf("actions-dir = %q, want %q", got, "tmp-actions")
	}
	if got := cfg.Threshold; got != 0.42 {
		t.Fatalf("threshold = %v, want %v", got, 0.42)
	}
	if got := cfg.Volume; got != "7G" {
		t.Fatalf("volume = %q, want %q", got, "7G")
	}
	if got := cfg.StorageBackend; got != "memory" {
		t.Fatalf("storage-backend = %q, want %q", got, "memory")
	}
	if got := cfg.JournalSnapshotThreshold; got != 99 {
		t.Fatalf("journal snapshot threshold = %d, want %d", got, 99)
	}
}

func TestRootCommandExecuteCanRunRoot(t *testing.T) {
	oldArgs := rootCmd.ArgsLenAtDash()
	rootCmd.SetArgs([]string{})
	t.Cleanup(func() {
		if oldArgs > 0 {
			rootCmd.SetArgs([]string{"--help"})
		} else {
			rootCmd.SetArgs([]string{})
		}
	})

	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetErr(&bytes.Buffer{})
	rootCmd.SetArgs([]string{})
	initConfig()

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("rootCmd.Execute() failed: %v", err)
	}
}
