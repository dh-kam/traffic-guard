package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellActionExecutorSkipsWhenActionsDirIsEmpty(t *testing.T) {
	executor := &shellActionExecutor{}
	if err := executor.ExecuteActions(filepath.Join(t.TempDir(), "traffic.json"), "", "eth0", 1234, 0.8, 1024); err != nil {
		t.Fatalf("ExecuteActions() should skip when actions dir is empty: %v", err)
	}
}

func TestShellActionExecutorSkipsWhenActionsDirMissing(t *testing.T) {
	executor := &shellActionExecutor{}
	if err := executor.ExecuteActions(filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "missing"), "eth0", 1234, 0.8, 1024); err != nil {
		t.Fatalf("ExecuteActions() should skip when actions dir is missing: %v", err)
	}
}

func TestShellActionExecutorSkipsWhenNoScripts(t *testing.T) {
	executor := &shellActionExecutor{}
	tempDir := t.TempDir()
	if err := executor.ExecuteActions(filepath.Join(tempDir, "traffic.json"), tempDir, "eth0", 1234, 0.8, 1024); err != nil {
		t.Fatalf("ExecuteActions() should skip when no scripts found: %v", err)
	}
}

func TestShellActionExecutorRunsScriptsAndLogsOutput(t *testing.T) {
	executor := &shellActionExecutor{}
	tempDir := t.TempDir()
	if err := writeShellScript(tempDir, "action.sh", "#!/bin/bash\necho "+
		"\"TRAFFIC_INTERFACE=$TRAFFIC_INTERFACE\"\necho \"TRAFFIC_THRESHOLD=$TRAFFIC_THRESHOLD\"\necho \"TRAFFIC_CURRENT_TX=$TRAFFIC_GUARD_CURRENT_TX\"\n"+
		"if [ -n \"$TRAFFIC_VOLUME\" ]; then echo \"TRAFFIC_VOLUME=$TRAFFIC_VOLUME\"; fi\n"); err != nil {
		t.Fatalf("failed to write script: %v", err)
	}

	dataFile := filepath.Join(tempDir, "traffic.json")
	if err := executor.ExecuteActions(dataFile, tempDir, "eth0", 2048, 0.8, 10*1024*1024); err != nil {
		t.Fatalf("ExecuteActions() failed: %v", err)
	}

	logData, err := os.ReadFile(filepath.Join(tempDir, "actions.log"))
	if err != nil {
		t.Fatalf("failed to read actions log: %v", err)
	}
	logText := string(logData)
	for _, want := range []string{
		"Threshold exceeded",
		"Executing 1 action script(s)",
		"TRAFFIC_INTERFACE=eth0",
		"TRAFFIC_THRESHOLD=0.800000",
		"TRAFFIC_CURRENT_TX=2048",
		"TRAFFIC_VOLUME=10M",
		"Successfully executed",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("actions log missing %q\n%s", want, logText)
		}
	}
}

func TestShellActionExecutorContinuesAfterScriptFailure(t *testing.T) {
	executor := &shellActionExecutor{}
	tempDir := t.TempDir()
	if err := writeShellScript(tempDir, "fail.sh", "#!/bin/bash\necho failing\nexit 7\n"); err != nil {
		t.Fatalf("failed to write fail script: %v", err)
	}
	if err := writeShellScript(tempDir, "ok.sh", "#!/bin/bash\necho ok-script\n"); err != nil {
		t.Fatalf("failed to write ok script: %v", err)
	}

	if err := executor.ExecuteActions(filepath.Join(tempDir, "traffic.json"), tempDir, "wlp3s0", 512, 0.9, 0); err != nil {
		t.Fatalf("ExecuteActions() should continue through failures: %v", err)
	}

	logData, err := os.ReadFile(filepath.Join(tempDir, "actions.log"))
	if err != nil {
		t.Fatalf("failed to read actions log: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "❌ Error executing") {
		t.Fatalf("log should contain failed execution marker: %s", logText)
	}
	if !strings.Contains(logText, "✓ Successfully executed") {
		t.Fatalf("log should contain successful execution marker: %s", logText)
	}
	if !strings.Contains(logText, "ok-script") {
		t.Fatalf("successful script output missing: %s", logText)
	}
	if !strings.Contains(logText, "failing") {
		t.Fatalf("failed script output missing: %s", logText)
	}
}

func writeShellScript(dir, name, content string) error {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}
