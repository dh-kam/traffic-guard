package cmd

import (
	"bytes"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"
)

func TestRootExecuteSuccessDoesNotCallExitFn(t *testing.T) {
	previousExit := exitFn
	previousOutput := errorOutput
	previousArgs := rootCmd.ArgsLenAtDash()
	var called int32

	exitFn = func(code int) {
		atomic.StoreInt32(&called, 1)
	}
	errorBuffer := &bytes.Buffer{}
	errorOutput = errorBuffer

	t.Cleanup(func() {
		exitFn = previousExit
		errorOutput = previousOutput
		if previousArgs > 0 {
			rootCmd.SetArgs([]string{"--help"})
		} else {
			rootCmd.SetArgs([]string{})
		}
	})

	rootCmd.SetArgs([]string{})
	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetErr(&bytes.Buffer{})
	initConfig()

	Execute()
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("exitFn should not be called for successful Execute")
	}
	if got := strings.TrimSpace(errorBuffer.String()); got != "" {
		t.Fatalf("unexpected error output: %q", got)
	}
}

func TestRootExecuteFailureCallsExitFn(t *testing.T) {
	previousExit := exitFn
	previousOutput := errorOutput
	previousArgs := rootCmd.ArgsLenAtDash()
	var called int32
	var exitCode int

	exitFn = func(code int) {
		atomic.StoreInt32(&called, 1)
		exitCode = code
	}
	errorBuffer := &bytes.Buffer{}
	errorOutput = errorBuffer

	t.Cleanup(func() {
		exitFn = previousExit
		errorOutput = previousOutput
		if previousArgs > 0 {
			rootCmd.SetArgs([]string{"--help"})
		} else {
			rootCmd.SetArgs([]string{})
		}
	})

	rootCmd.SetArgs([]string{"__invalid-command__"})
	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetErr(&bytes.Buffer{})
	initConfig()

	Execute()
	if atomic.LoadInt32(&called) != 1 {
		t.Fatal("exitFn should be called on command execution error")
	}
	if exitCode != 1 {
		t.Fatalf("exitFn called with code %d, want 1", exitCode)
	}
	if !strings.Contains(errorBuffer.String(), "unknown command") {
		t.Fatalf("expected error output to include unknown command, got %q", errorBuffer.String())
	}
}

func TestRunGenerateRandomWritesTrafficDataAndStatisticsOutput(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	setRootFlagForTest(t, "interface", "eth0")
	setRootFlagForTest(t, "volume", "16M")
	setRootFlagForTest(t, "data-file", dataFile)

	rand.Seed(42)
	output := captureStdout(t, func() {
		runGenerateRandom(rootCmd, []string{})
	})

	if !strings.Contains(output, "GENERATED DATA STATISTICS") {
		t.Fatalf("print statistics output missing title: %q", output)
	}

	data, err := storage.LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(data.Records) == 0 {
		t.Fatalf("generated data has no records")
	}
	if data.LastSystemBytes == 0 {
		t.Fatalf("LastSystemBytes should be set after generation")
	}
}

func TestGenerateRandomHelpers(t *testing.T) {
	now := time.Now()
	start := now.Add(-2 * time.Hour)
	end := now

	records := generateRealisticTraffic("eth0", start, end, 1024*1024)
	if len(records) == 0 {
		t.Fatal("generateRealisticTraffic returned no records")
	}

	rand.Seed(13)
	weight := calculateTrafficWeight(time.Date(2026, time.July, 2, 10, 0, 0, 0, time.UTC))
	if weight <= 0 {
		t.Fatalf("calculateTrafficWeight returned non-positive value: %v", weight)
	}

	normalized := normalizeToMonthlyTargets([]storage.TrafficRecord{
		{
			StartTime: start.Add(-2 * time.Minute),
			EndTime:   start.Add(-time.Minute),
			BytesSent: 10,
			Interface: "eth0",
		},
		{
			StartTime: start.Add(-4 * time.Minute),
			EndTime:   start.Add(-2 * time.Minute),
			BytesSent: 10,
			Interface: "eth0",
		},
	}, 20)
	if len(normalized) != 2 {
		t.Fatalf("normalizeToMonthlyTargets changed record count: %d", len(normalized))
	}
	if total := countRecordsByMonth(normalized, start.Format("2006-01")); total != 2 {
		t.Fatalf("countRecordsByMonth = %d, want %d", total, 2)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}

	os.Stdout = w
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(&out, r)
	}()

	fn()

	_ = w.Close()
	os.Stdout = old
	<-done
	_ = r.Close()
	return out.String()
}

func setRootFlagForTest(t *testing.T, name, value string) {
	t.Helper()
	flag := rootCmd.PersistentFlags().Lookup(name)
	if flag == nil {
		t.Fatalf("flag %q not found", name)
	}
	old := flag.Value.String()
	if err := flag.Value.Set(value); err != nil {
		t.Fatalf("failed to set flag %q: %v", name, err)
	}
	t.Cleanup(func() {
		if err := flag.Value.Set(old); err != nil {
			t.Fatalf("failed to restore flag %q: %v", name, err)
		}
	})
}
