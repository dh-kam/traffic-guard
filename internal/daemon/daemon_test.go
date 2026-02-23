package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"
)

func TestMonthlyActionReset(t *testing.T) {
	// Create temp directory for data
	tmpDir := t.TempDir()
	dataFile := filepath.Join(tmpDir, "traffic.json")
	actionsDir := filepath.Join(tmpDir, "actions.d")
	os.MkdirAll(actionsDir, 0755)

	// Create a dummy action script
	scriptPath := filepath.Join(actionsDir, "test.sh")
	os.WriteFile(scriptPath, []byte("#!/bin/bash\necho 'Action executed'"), 0755)

	// Create dummy traffic data (enough to exceed threshold)
	// We want volume to be low so even small traffic triggers it
	volume := uint64(1000)
	threshold := 0.5 // 50%

	// Initialize Daemon
	d := &Daemon{
		networkIface:    "eth0",
		checkInterval:   1 * time.Second,
		dataFile:        dataFile,
		actionsDir:      actionsDir,
		threshold:       threshold,
		volume:          volume,
		actionsExecuted: true, // Simulate already executed
		lastActionMonth: time.Month(time.Now().Month() - 1), // Previous month
	}
	if d.lastActionMonth == 0 {
		d.lastActionMonth = 12 // Handle January case
	}

	// Create data file with current month record
	record := storage.TrafficRecord{
		StartTime: time.Now(),
		EndTime:   time.Now(),
		BytesSent: 600, // 600 > 500 (50% of 1000), so threshold exceeded
		Interface: "eth0",
	}
	// Manually save record to bypass daemon logic and ensure file exists
	storage.SaveRecord(dataFile, record, 1000, time.Now())

	// Run checkThreshold
	// It should detect month change, reset flag, and execute action again
	if err := d.checkThreshold(); err != nil {
		t.Fatalf("checkThreshold failed: %v", err)
	}

	// Check if actionsExecuted is true (it should be set to true again after execution)
	if !d.actionsExecuted {
		t.Error("actionsExecuted should be true after re-execution")
	}

	// Check if lastActionMonth is updated to current month
	if d.lastActionMonth != time.Now().Month() {
		t.Errorf("lastActionMonth should be updated to %s, got %s", time.Now().Month(), d.lastActionMonth)
	}

	// Verify action log exists (proof of execution)
	logFile := filepath.Join(tmpDir, "actions.log")
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		t.Error("actions.log should exist after execution")
	}
}

func TestNoResetSameMonth(t *testing.T) {
	// Create temp directory for data
	tmpDir := t.TempDir()
	dataFile := filepath.Join(tmpDir, "traffic.json")
	actionsDir := filepath.Join(tmpDir, "actions.d")
	os.MkdirAll(actionsDir, 0755)

	scriptPath := filepath.Join(actionsDir, "test.sh")
	os.WriteFile(scriptPath, []byte("#!/bin/bash\necho 'Action executed'"), 0755)

	volume := uint64(1000)
	threshold := 0.5

	// Initialize Daemon
	d := &Daemon{
		networkIface:    "eth0",
		checkInterval:   1 * time.Second,
		dataFile:        dataFile,
		actionsDir:      actionsDir,
		threshold:       threshold,
		volume:          volume,
		actionsExecuted: true,               // Already executed
		lastActionMonth: time.Now().Month(), // Same month
	}

	// Create data exceeding threshold
	record := storage.TrafficRecord{
		StartTime: time.Now(),
		EndTime:   time.Now(),
		BytesSent: 600,
		Interface: "eth0",
	}
	storage.SaveRecord(dataFile, record, 1000, time.Now())

	// Run checkThreshold
	if err := d.checkThreshold(); err != nil {
		t.Fatalf("checkThreshold failed: %v", err)
	}

	// Action should NOT execute again, so log file should NOT exist
	logFile := filepath.Join(tmpDir, "actions.log")
	if _, err := os.Stat(logFile); !os.IsNotExist(err) {
		t.Error("actions.log should NOT exist (action shouldn't run)")
	}
}
