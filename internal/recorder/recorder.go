package recorder

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/dh-kam/traffic-guard/internal/monitor"
)

// RecordEntry records the tx_bytes value at a specific point in time
type RecordEntry struct {
	Timestamp   time.Time `json:"timestamp"`    // Actual measurement time
	LogicalTime time.Time `json:"logical_time"` // Logical time with multiplier applied
	TxBytes     uint64    `json:"tx_bytes"`     // Measured tx_bytes value
	Interface   string    `json:"interface"`    // Network interface
}

// RecordData contains the entire data of a recording session
type RecordData struct {
	StartTime      time.Time     `json:"start_time"`      // Recording start time
	EndTime        time.Time     `json:"end_time"`        // Recording end time
	Interface      string        `json:"interface"`       // Network interface
	Interval       time.Duration `json:"interval"`        // Measurement interval
	TimeMultiplier float64       `json:"time_multiplier"` // Time multiplier
	DataMultiplier float64       `json:"data_multiplier"` // Data multiplier
	TotalDuration  time.Duration `json:"total_duration"`  // Actual measurement duration
	Entries        []RecordEntry `json:"entries"`         // Recorded data
}

// RecordConfig holds the recording configuration
type RecordConfig struct {
	OutputFile     string        // Output file path
	Duration       time.Duration // Recording duration
	Interval       time.Duration // Measurement interval
	TimeMultiplier float64       // Time multiplier
	DataMultiplier float64       // Data multiplier
	Interface      string        // Network interface
}

// RecordTraffic records traffic for a specified duration
func RecordTraffic(config RecordConfig) error {
	log.Printf("Starting traffic recording...")
	log.Printf("  Interface: %s", config.Interface)
	log.Printf("  Duration: %v", config.Duration)
	log.Printf("  Interval: %v", config.Interval)
	log.Printf("  Time Multiplier: %.1fx", config.TimeMultiplier)
	log.Printf("  Data Multiplier: %.1fx", config.DataMultiplier)
	log.Printf("  Output: %s", config.OutputFile)

	startTime := time.Now()
	logicalStartTime := startTime

	recordData := &RecordData{
		StartTime:      startTime,
		Interface:      config.Interface,
		Interval:       config.Interval,
		TimeMultiplier: config.TimeMultiplier,
		DataMultiplier: config.DataMultiplier,
		TotalDuration:  config.Duration,
		Entries:        []RecordEntry{},
	}

	ticker := time.NewTicker(config.Interval)
	defer ticker.Stop()

	timeout := time.After(config.Duration)
	count := 0

	// Initial measurement
	if err := recordSample(recordData, logicalStartTime, config.Interface, config.DataMultiplier); err != nil {
		return fmt.Errorf("initial recording failed: %w", err)
	}
	count++
	log.Printf("[%d] Recorded: %d bytes at %s (logical: %s)",
		count,
		recordData.Entries[0].TxBytes,
		recordData.Entries[0].Timestamp.Format("15:04:05"),
		recordData.Entries[0].LogicalTime.Format("15:04:05"))

	for {
		select {
		case <-timeout:
			recordData.EndTime = time.Now()
			log.Printf("Recording completed: %d samples in %v", len(recordData.Entries), recordData.EndTime.Sub(startTime))
			return saveRecordData(recordData, config.OutputFile)

		case currentTime := <-ticker.C:
			// Calculate logical time (apply multiplier)
			elapsed := currentTime.Sub(startTime)
			logicalElapsed := time.Duration(float64(elapsed) * config.TimeMultiplier)
			logicalTime := logicalStartTime.Add(logicalElapsed)

			if err := recordSample(recordData, logicalTime, config.Interface, config.DataMultiplier); err != nil {
				log.Printf("Warning: failed to record sample: %v", err)
				continue
			}

			count++
			lastEntry := recordData.Entries[len(recordData.Entries)-1]

			// Calculate delta from previous entry
			var delta uint64
			if len(recordData.Entries) > 1 {
				prevEntry := recordData.Entries[len(recordData.Entries)-2]
				if lastEntry.TxBytes >= prevEntry.TxBytes {
					delta = lastEntry.TxBytes - prevEntry.TxBytes
				} else {
					delta = lastEntry.TxBytes // Reboot detected
					log.Printf("[%d] ⚠️  Counter reset detected!", count)
				}
			}

			log.Printf("[%d] Recorded: %d bytes (+%d) at %s (logical: %s)",
				count,
				lastEntry.TxBytes,
				delta,
				lastEntry.Timestamp.Format("15:04:05"),
				lastEntry.LogicalTime.Format("15:04:05"))
		}
	}
}

func recordSample(data *RecordData, logicalTime time.Time, iface string, dataMultiplier float64) error {
	bytes, err := monitor.GetInterfaceBytesSent(iface)
	if err != nil {
		return err
	}

	// Apply data multiplier
	scaledBytes := uint64(float64(bytes) * dataMultiplier)

	entry := RecordEntry{
		Timestamp:   time.Now(),
		LogicalTime: logicalTime,
		TxBytes:     scaledBytes,
		Interface:   iface,
	}

	data.Entries = append(data.Entries, entry)
	return nil
}

func saveRecordData(data *RecordData, outputFile string) error {
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal data: %w", err)
	}

	if err := os.WriteFile(outputFile, jsonData, 0644); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	log.Printf("✓ Saved %d entries to %s", len(data.Entries), outputFile)

	// Print statistics
	if len(data.Entries) > 1 {
		firstEntry := data.Entries[0]
		lastEntry := data.Entries[len(data.Entries)-1]

		var totalBytes uint64
		if lastEntry.TxBytes >= firstEntry.TxBytes {
			totalBytes = lastEntry.TxBytes - firstEntry.TxBytes
		} else {
			// Case where reboot occurred
			log.Printf("⚠️  Counter reset detected during recording")
			totalBytes = lastEntry.TxBytes
		}

		actualDuration := lastEntry.Timestamp.Sub(firstEntry.Timestamp)
		logicalDuration := lastEntry.LogicalTime.Sub(firstEntry.LogicalTime)

		log.Printf("Statistics:")
		log.Printf("  Samples: %d", len(data.Entries))
		log.Printf("  Actual duration: %v", actualDuration)
		log.Printf("  Logical duration: %v (time: %.1fx)", logicalDuration, data.TimeMultiplier)
		log.Printf("  Total traffic: %.2f MB (%d bytes, data: %.1fx)",
			float64(totalBytes)/(1024*1024), totalBytes, data.DataMultiplier)
		if actualDuration.Seconds() > 0 {
			log.Printf("  Avg rate: %.2f KB/s (actual time)", float64(totalBytes)/(1024*actualDuration.Seconds()))
		}
		if logicalDuration.Seconds() > 0 {
			log.Printf("  Avg rate: %.2f KB/s (logical time)", float64(totalBytes)/(1024*logicalDuration.Seconds()))
		}
	}

	return nil
}
