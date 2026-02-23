package daemon

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dh-kam/traffic-guard/internal/monitor"
	"github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/dh-kam/traffic-guard/internal/web"
)

type Daemon struct {
	networkIface    string
	checkInterval   time.Duration
	dataFile        string
	actionsDir      string
	threshold       float64
	volume          uint64
	actionsExecuted bool
	lastActionMonth time.Month
}

func New(iface, interval, dataFile, actionsDir string, threshold float64, volumeStr string) *Daemon {
	duration, err := time.ParseDuration(interval)
	if err != nil {
		log.Fatalf("Invalid interval format: %v", err)
	}

	var volume uint64
	if volumeStr != "" {
		volume, err = parseVolume(volumeStr)
		if err != nil {
			log.Fatalf("Invalid volume format: %v", err)
		}
	}

	return &Daemon{
		networkIface:    iface,
		checkInterval:   duration,
		dataFile:        dataFile,
		actionsDir:      actionsDir,
		threshold:       threshold,
		volume:          volume,
		actionsExecuted: false,
	}
}

func (d *Daemon) GetVolume() uint64 {
	return d.volume
}

func (d *Daemon) Run() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	ticker := time.NewTicker(d.checkInterval)
	defer ticker.Stop()

	if err := d.recordTraffic(); err != nil {
		log.Printf("Error recording traffic: %v", err)
	}

	for {
		select {
		case <-ticker.C:
			if err := d.recordTraffic(); err != nil {
				log.Printf("Error recording traffic: %v", err)
			}
		case sig := <-sigChan:
			log.Printf("Received signal %v, shutting down...", sig)
			return
		}
	}
}

func (d *Daemon) recordTraffic() error {
	endTime := time.Now()

	currentSystemBytes, err := monitor.GetInterfaceBytesSent(d.networkIface)
	if err != nil {
		return fmt.Errorf("failed to get bytes sent: %w", err)
	}

	data, err := storage.LoadData(d.dataFile)
	if err != nil {
		return fmt.Errorf("failed to load data: %w", err)
	}

	if data.LastSystemBytes == 0 {
		log.Printf("[%s] First measurement: initializing baseline (tx_bytes: %d)", d.networkIface, currentSystemBytes)
		return storage.SaveBaseline(d.dataFile, currentSystemBytes, endTime)
	}

	var delta uint64
	startTime := data.LastMeasuredTime

	if currentSystemBytes >= data.LastSystemBytes {
		delta = currentSystemBytes - data.LastSystemBytes
	} else {
		log.Printf("[%s] Counter reset detected, using current value as delta", d.networkIface)
		delta = currentSystemBytes
	}

	record := storage.TrafficRecord{
		StartTime: startTime,
		EndTime:   endTime,
		BytesSent: delta,
		Interface: d.networkIface,
	}

	if err := storage.SaveRecord(d.dataFile, record, currentSystemBytes, endTime); err != nil {
		return fmt.Errorf("failed to save record: %w", err)
	}

	log.Printf("[%s] Recorded: %d bytes from %s to %s (%.2f MB, Total system: %d bytes)",
		d.networkIface,
		delta,
		record.StartTime.Format("2006-01-02 15:04:05"),
		record.EndTime.Format("2006-01-02 15:04:05"),
		float64(delta)/(1024*1024),
		currentSystemBytes)

	web.NotifyDataUpdate()

	if err := d.checkThreshold(); err != nil {
		log.Printf("Threshold check error: %v", err)
	}

	return nil
}

func (d *Daemon) checkThreshold() error {
	if d.threshold == 0 || d.volume == 0 {
		return nil
	}

	// Calculate current month traffic
	data, err := storage.LoadData(d.dataFile)
	if err != nil {
		return err
	}

	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	var monthBytes uint64
	for _, record := range data.Records {
		// Only count records for the monitored interface
		if record.Interface != d.networkIface {
			continue
		}

		if record.StartTime.After(monthStart) || record.StartTime.Equal(monthStart) {
			monthBytes += record.BytesSent
		}
	}

	currentRatio := float64(monthBytes) / float64(d.volume)

	log.Printf("Traffic check: %.2f%% of limit (%.2f GB / %.2f GB)",
		currentRatio*100,
		float64(monthBytes)/(1024*1024*1024),
		float64(d.volume)/(1024*1024*1024))

	// Reset actionsExecuted if month has changed since last action
	currentMonth := now.Month()
	if d.actionsExecuted && d.lastActionMonth != currentMonth {
		d.actionsExecuted = false
		log.Printf("Month changed (%s -> %s), resetting action execution flag", d.lastActionMonth, currentMonth)
	}

	// Execute actions if threshold exceeded
	if currentRatio >= d.threshold {
		log.Printf("⚠️  THRESHOLD EXCEEDED: %.2f%% >= %.2f%%", currentRatio*100, d.threshold*100)

		// Execute actions only once
		if !d.actionsExecuted {
			if err := d.executeActions(monthBytes); err != nil {
				return fmt.Errorf("failed to execute actions: %w", err)
			}
			d.actionsExecuted = true
			d.lastActionMonth = currentMonth
			log.Printf("✓ Actions executed. Will not execute again until program restart or next month.")
		} else {
			log.Printf("Actions already executed, skipping.")
		}
	}

	return nil
}

func (d *Daemon) executeActions(currentTxBytes uint64) error {
	// Check if actions directory exists
	if _, err := os.Stat(d.actionsDir); os.IsNotExist(err) {
		log.Printf("Actions directory not found: %s (skipping actions)", d.actionsDir)
		return nil
	}

	// Find *.sh files
	pattern := filepath.Join(d.actionsDir, "*.sh")
	scripts, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	if len(scripts) == 0 {
		log.Printf("No action scripts found in %s", d.actionsDir)
		return nil
	}

	// Create log file in data directory
	dataDir := filepath.Dir(d.dataFile)
	if dataDir == "." || dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Printf("Warning: Failed to ensure data directory: %v", err)
	}
	logFile := filepath.Join(dataDir, "actions.log")

	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("Warning: Failed to open action log file: %v", err)
		// Continue without logging to file
	} else {
		defer f.Close()
	}

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	separator := strings.Repeat("=", 80)

	logMsg := fmt.Sprintf("\n%s\n[%s] Threshold exceeded - Executing %d action script(s)\n%s\n",
		separator, timestamp, len(scripts), separator)

	log.Print(logMsg)
	if f != nil {
		f.WriteString(logMsg)
	}

	// Execute each script
	for _, script := range scripts {
		scriptName := filepath.Base(script)
		startMsg := fmt.Sprintf("\n[%s] >>> Running: %s\n", time.Now().Format("2006-01-02 15:04:05"), scriptName)
		outputStartMsg := "--- Script Output Start ---\n"

		log.Print(startMsg)
		log.Print(outputStartMsg)
		if f != nil {
			f.WriteString(startMsg)
			f.WriteString(outputStartMsg)
		}

		cmd := exec.Command("/bin/bash", script)

		// Set environment variables for the script
		cmd.Env = os.Environ()
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_INTERFACE=%s", d.networkIface))
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_THRESHOLD=%f", d.threshold))
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_GUARD_CURRENT_TX=%d", currentTxBytes))
		if d.volume > 0 {
			// Convert bytes back to human-readable format
			volumeStr := formatVolume(d.volume)
			cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_VOLUME=%s", volumeStr))
		}

		output, err := cmd.CombinedOutput()

		// Print and save script output
		if len(output) > 0 {
			log.Printf("%s", string(output))
			if f != nil {
				f.WriteString(string(output))
				if !strings.HasSuffix(string(output), "\n") {
					f.WriteString("\n")
				}
			}
		}

		outputEndMsg := "--- Script Output End ---\n"
		log.Print(outputEndMsg)
		if f != nil {
			f.WriteString(outputEndMsg)
		}

		if err != nil {
			errMsg := fmt.Sprintf("[%s] ❌ Error executing %s: %v\n\n",
				time.Now().Format("2006-01-02 15:04:05"), scriptName, err)
			log.Print(errMsg)
			if f != nil {
				f.WriteString(errMsg)
			}
			continue
		}

		successMsg := fmt.Sprintf("[%s] ✓ Successfully executed: %s\n\n",
			time.Now().Format("2006-01-02 15:04:05"), scriptName)
		log.Print(successMsg)
		if f != nil {
			f.WriteString(successMsg)
		}
	}

	completionMsg := fmt.Sprintf("\n%s\n[%s] All action scripts completed\n%s\n\n",
		separator, time.Now().Format("2006-01-02 15:04:05"), separator)
	log.Print(completionMsg)
	if f != nil {
		f.WriteString(completionMsg)
	}

	return nil
}

func formatVolume(bytes uint64) string {
	const (
		TB = 1024 * 1024 * 1024 * 1024
		GB = 1024 * 1024 * 1024
		MB = 1024 * 1024
	)

	if bytes >= TB {
		return fmt.Sprintf("%.0fT", float64(bytes)/float64(TB))
	} else if bytes >= GB {
		return fmt.Sprintf("%.0fG", float64(bytes)/float64(GB))
	} else if bytes >= MB {
		return fmt.Sprintf("%.0fM", float64(bytes)/float64(MB))
	}
	return fmt.Sprintf("%d", bytes)
}

func parseVolume(volumeStr string) (uint64, error) {
	volumeStr = strings.ToUpper(strings.TrimSpace(volumeStr))

	var multiplier uint64
	var numStr string

	if strings.HasSuffix(volumeStr, "T") || strings.HasSuffix(volumeStr, "TB") {
		multiplier = 1024 * 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "TB"), "T")
	} else if strings.HasSuffix(volumeStr, "G") || strings.HasSuffix(volumeStr, "GB") {
		multiplier = 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "GB"), "G")
	} else if strings.HasSuffix(volumeStr, "M") || strings.HasSuffix(volumeStr, "MB") {
		multiplier = 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "MB"), "M")
	} else {
		return 0, fmt.Errorf("invalid volume format (use T, TB, G, GB, M, MB): %s", volumeStr)
	}

	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number in volume: %w", err)
	}

	return uint64(num * float64(multiplier)), nil
}
