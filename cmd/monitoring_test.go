package cmd

import (
	"bytes"
	"fmt"
	"log"
	"testing"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"strings"
)

func withEnglishMonitoring(t *testing.T) {
	t.Helper()
	old := i18n.CurrentLanguage()
	t.Cleanup(func() {
		_ = i18n.SetLanguage(old)
	})
	if err := i18n.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage(en) failed: %v", err)
	}
}

func TestParseThresholdVolumeWithConfiguredValue(t *testing.T) {
	cfg := Config{
		Volume: "5G",
	}

	volume, err := parseThresholdVolume(cfg)
	if err != nil {
		t.Fatalf("parseThresholdVolume() returned error: %v", err)
	}

	expected := uint64(5 * 1024 * 1024 * 1024)
	if volume != expected {
		t.Fatalf("volume=%d, want=%d", volume, expected)
	}
}

func TestParseThresholdVolumeAllowsEmptyValue(t *testing.T) {
	cfg := Config{}
	volume, err := parseThresholdVolume(cfg)
	if err != nil {
		t.Fatalf("parseThresholdVolume() returned error: %v", err)
	}
	if volume != 0 {
		t.Fatalf("volume=%d, want 0", volume)
	}
}

func TestParseThresholdVolumeRejectsInvalidValue(t *testing.T) {
	cfg := Config{
		Volume: "invalid",
	}

	if _, err := parseThresholdVolume(cfg); err == nil {
		t.Fatal("parseThresholdVolume() expected error for invalid input")
	}
}

func TestPrintThresholdConfigurationLogsExpectedMessages(t *testing.T) {
	withEnglishMonitoring(t)
	oldOut := log.Writer()
	oldFlags := log.Flags()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	}()

	cfg := Config{
		Threshold: 0.8,
		Volume:    "5G",
	}
	printThresholdConfiguration(cfg, 5*1024*1024*1024)
	output := buf.String()
	for _, token := range []string{
		"Threshold monitoring enabled:",
		"Threshold:",
		"Monthly volume limit:",
		"Alert triggers at:",
	} {
		if !strings.Contains(output, token) {
			t.Fatalf("output missing %q: %s", token, output)
		}
	}
}

func TestPrintThresholdConfigurationThresholdWithoutVolume(t *testing.T) {
	withEnglishMonitoring(t)
	oldOut := log.Writer()
	oldFlags := log.Flags()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	}()

	cfg := Config{Threshold: 0.8}
	printThresholdConfiguration(cfg, 0)
	output := buf.String()
	if !strings.Contains(output, "Threshold set") {
		t.Fatalf("output = %q", output)
	}
}

func TestPrintThresholdConfigurationVolumeWithoutThreshold(t *testing.T) {
	withEnglishMonitoring(t)
	oldOut := log.Writer()
	oldFlags := log.Flags()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	}()

	cfg := Config{Volume: "5G"}
	printThresholdConfiguration(cfg, 5*1024*1024*1024)
	output := buf.String()
	expected := fmt.Sprintf("Volume limit set (%s) but no threshold", cfg.Volume)
	if !strings.Contains(output, expected) {
		t.Fatalf("output missing %q: %s", expected, output)
	}
}
