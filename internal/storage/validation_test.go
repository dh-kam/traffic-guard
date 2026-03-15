package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateDataFileReportsMissingJSONFileAsInfo(t *testing.T) {
	useTestBackend(t, "json")

	report := ValidateDataFile(filepath.Join(t.TempDir(), "traffic.json"))
	if !report.Valid {
		t.Fatalf("report should be valid: %#v", report)
	}
	if len(report.Checks) == 0 || report.Checks[0].Status != ValidationStatusInfo {
		t.Fatalf("unexpected checks: %#v", report.Checks)
	}
}

func TestValidateDataFileFailsForInvalidJSONSnapshot(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	if err := os.WriteFile(dataFile, []byte("{"), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	report := ValidateDataFile(dataFile)
	if report.Valid {
		t.Fatalf("report should be invalid: %#v", report)
	}
	if len(report.Checks) == 0 || report.Checks[0].Status != ValidationStatusFail {
		t.Fatalf("unexpected checks: %#v", report.Checks)
	}
}

func TestValidateDataFileFailsForInvalidJournalFile(t *testing.T) {
	useTestBackendOptions(t, BackendOptions{JournalSnapshotThreshold: 32})
	useTestBackend(t, "journal")

	now := time.Date(2026, time.March, 14, 15, 0, 0, 0, time.UTC)
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	if err := SaveBaseline(dataFile, 1000, now); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}
	if err := os.WriteFile(journalFilePath(dataFile), []byte("{invalid\n"), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	report := ValidateDataFile(dataFile)
	if report.Valid {
		t.Fatalf("report should be invalid: %#v", report)
	}

	foundFail := false
	for _, check := range report.Checks {
		if check.Name == "journal file" && check.Status == ValidationStatusFail && strings.Contains(check.Detail, "invalid") {
			foundFail = true
		}
	}
	if !foundFail {
		t.Fatalf("journal failure not reported: %#v", report.Checks)
	}
}
