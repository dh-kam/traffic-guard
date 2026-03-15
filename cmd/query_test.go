package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/storage"
)

func withEnglishQuery(t *testing.T) {
	t.Helper()

	previous := i18n.CurrentLanguage()
	t.Cleanup(func() {
		_ = i18n.SetLanguage(previous)
	})

	if err := i18n.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage(en) failed: %v", err)
	}
}

func withMemoryBackend(t *testing.T) {
	t.Helper()

	previous := storage.CurrentBackendName()
	if err := storage.SetBackend("memory"); err != nil {
		t.Fatalf("SetBackend(memory) failed: %v", err)
	}

	t.Cleanup(func() {
		if err := storage.SetBackend(previous); err != nil {
			t.Fatalf("failed to restore backend %q: %v", previous, err)
		}
	})
}

func TestQueryCommandPrintsInterfaceSummaryAndRows(t *testing.T) {
	withEnglishQuery(t)
	withMemoryBackend(t)

	dataFile := "query-memory"
	setRootFlagForTest(t, "data-file", dataFile)
	setRootFlagForTest(t, "interface", "eth0")

	now := time.Date(2026, time.March, 14, 12, 0, 0, 0, time.UTC)
	if err := storage.SaveData(dataFile, &storage.TrafficData{
		Records: []storage.TrafficRecord{
			{
				StartTime: now.Add(-2 * time.Hour),
				EndTime:   now.Add(-time.Hour),
				BytesSent: 1024 * 1024,
				Interface: "eth0",
			},
			{
				StartTime: now.Add(-time.Hour),
				EndTime:   now,
				BytesSent: 2 * 1024 * 1024,
				Interface: "eth0",
			},
			{
				StartTime: now.Add(-30 * time.Minute),
				EndTime:   now,
				BytesSent: 9 * 1024 * 1024,
				Interface: "wlan0",
			},
		},
		LastSystemBytes:  12345,
		LastMeasuredTime: now,
	}); err != nil {
		t.Fatalf("SaveData failed: %v", err)
	}

	monthOnly = false
	t.Cleanup(func() {
		monthOnly = false
	})

	output := captureStdout(t, func() {
		queryCmd.Run(queryCmd, nil)
	})

	for _, want := range []string{
		"Traffic Statistics",
		"Interface: eth0",
		"Total records: 2",
		"eth0",
		"Monitoring period:",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("query output missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "wlan0") {
		t.Fatalf("query output should exclude non-target interface records:\n%s", output)
	}
}

func TestQueryCommandMonthOnlySuppressesRecordRows(t *testing.T) {
	withEnglishQuery(t)
	withMemoryBackend(t)

	dataFile := "query-month-only"
	setRootFlagForTest(t, "data-file", dataFile)
	setRootFlagForTest(t, "interface", "eth0")

	now := time.Date(2026, time.March, 14, 12, 0, 0, 0, time.UTC)
	if err := storage.SaveData(dataFile, &storage.TrafficData{
		Records: []storage.TrafficRecord{
			{
				StartTime: now.Add(-time.Hour),
				EndTime:   now,
				BytesSent: 1024,
				Interface: "eth0",
			},
		},
	}); err != nil {
		t.Fatalf("SaveData failed: %v", err)
	}

	monthOnly = true
	t.Cleanup(func() {
		monthOnly = false
	})

	output := captureStdout(t, func() {
		queryCmd.Run(queryCmd, nil)
	})

	if !strings.Contains(output, "Current month") {
		t.Fatalf("query output missing month summary:\n%s", output)
	}
	if strings.Contains(output, "[2026-03-14") {
		t.Fatalf("month-only output should not include per-record rows:\n%s", output)
	}
}

func TestQueryCommandPrintsNoRecordsMessage(t *testing.T) {
	withEnglishQuery(t)
	withMemoryBackend(t)

	dataFile := "query-empty"
	setRootFlagForTest(t, "data-file", dataFile)
	setRootFlagForTest(t, "interface", "eth0")

	output := captureStdout(t, func() {
		queryCmd.Run(queryCmd, nil)
	})

	if !strings.Contains(output, "No traffic records found") {
		t.Fatalf("query output missing empty-state message:\n%s", output)
	}
}

func TestVersionCommandPrintsBuildMetadata(t *testing.T) {
	withEnglishQuery(t)

	previousVersion := Version
	previousBuildTime := BuildTime
	Version = "1.2.3"
	BuildTime = "2026-03-14T09:00:00Z"
	t.Cleanup(func() {
		Version = previousVersion
		BuildTime = previousBuildTime
	})

	output := captureStdout(t, func() {
		versionCmd.Run(versionCmd, nil)
	})

	if !strings.Contains(output, "Traffic Guard 1.2.3") {
		t.Fatalf("version output missing version string:\n%s", output)
	}
	if !strings.Contains(output, "Build Time: 2026-03-14T09:00:00Z") {
		t.Fatalf("version output missing build time:\n%s", output)
	}
}
