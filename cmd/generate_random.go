package cmd

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"

	"github.com/spf13/cobra"
)

var generateRandomCmd = &cobra.Command{
	Use:   "generate-random",
	Short: "Generate random traffic data for testing",
	Long:  `Generate realistic random traffic data for the last 2 months with patterns that exceed TRAFFIC_VOLUME near month end`,
	Run:   runGenerateRandom,
}

func init() {
	rootCmd.AddCommand(generateRandomCmd)
}

func runGenerateRandom(cmd *cobra.Command, args []string) {
	cfg := GetConfig()

	log.Println("Starting random traffic data generation...")
	log.Printf("Interface: %s", cfg.NetworkInterface)
	log.Printf("Data file: %s", cfg.DataFile)

	// Parse volume string to bytes
	volumeBytes, err := parseVolumeString(cfg.Volume)
	if err != nil || volumeBytes == 0 {
		log.Fatal("TRAFFIC_VOLUME must be set for realistic data generation (e.g., --volume 500G)")
	}

	log.Printf("Target volume: %d bytes (%.2f GB)", volumeBytes, float64(volumeBytes)/(1024*1024*1024))

	// Generate data for last 2 months
	now := time.Now()
	startTime := now.AddDate(0, -2, 0)

	// Calculate target bytes per month (slightly over volume to trigger threshold)
	monthlyTarget := uint64(float64(volumeBytes) * 1.05) // 105% of volume to exceed threshold

	records := generateRealisticTraffic(cfg.NetworkInterface, startTime, now, monthlyTarget)

	log.Printf("Generated %d records", len(records))

	// Calculate total traffic
	var totalBytes uint64
	for _, record := range records {
		totalBytes += record.BytesSent
	}
	log.Printf("Total traffic: %.2f GB", float64(totalBytes)/(1024*1024*1024))

	// Save to file
	data := storage.TrafficData{
		Records:           records,
		LastSystemBytes:   totalBytes,
		LastMeasuredTime:  now,
		LastCompactionDay: now,
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal data: %v", err)
	}

	if err := os.WriteFile(cfg.DataFile, jsonData, 0644); err != nil {
		log.Fatalf("Failed to write file: %v", err)
	}

	log.Printf("Successfully generated data to %s", cfg.DataFile)

	// Print statistics
	printStatistics(records, now)
}

func generateRealisticTraffic(iface string, startTime, endTime time.Time, monthlyTarget uint64) []storage.TrafficRecord {
	records := make([]storage.TrafficRecord, 0)

	// First pass: generate base traffic with realistic patterns
	currentTime := startTime
	tempRecords := make([]storage.TrafficRecord, 0)

	for currentTime.Before(endTime) {
		// Calculate relative traffic for this time (0.0 to 2.0)
		trafficWeight := calculateTrafficWeight(currentTime)

		// Convert to bytes (will be normalized later)
		traffic := uint64(trafficWeight * 1024 * 1024) // Base: 1MB scaled by weight

		if traffic > 0 {
			endRecordTime := currentTime.Add(time.Minute)
			record := storage.TrafficRecord{
				Interface: iface,
				BytesSent: traffic,
				StartTime: currentTime,
				EndTime:   endRecordTime,
			}
			tempRecords = append(tempRecords, record)
		}

		currentTime = currentTime.Add(time.Minute)
	}

	// Second pass: normalize to hit monthly targets
	records = normalizeToMonthlyTargets(tempRecords, monthlyTarget)

	return records
}

func calculateTrafficWeight(t time.Time) float64 {
	hour := t.Hour()
	weekday := t.Weekday()
	dayOfMonth := t.Day()

	var weight float64

	// Time of day pattern
	switch {
	case hour >= 2 && hour < 6: // Late night: very low
		weight = 0.1
	case hour >= 6 && hour < 9: // Morning: ramping up
		weight = 0.5 + float64(hour-6)*0.15
	case hour >= 9 && hour < 12: // Morning work hours: high
		weight = 1.2
	case hour >= 12 && hour < 14: // Lunch: medium
		weight = 0.8
	case hour >= 14 && hour < 18: // Afternoon: high
		weight = 1.3
	case hour >= 18 && hour < 22: // Evening: peak
		weight = 1.5
	case hour >= 22 || hour < 2: // Night: decreasing
		weight = 0.6
	default:
		weight = 1.0
	}

	// Weekend pattern: lower traffic
	if weekday == time.Saturday || weekday == time.Sunday {
		weight *= 0.6
	}

	// Month-end pattern: increasing traffic (last 5 days)
	daysInMonth := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if dayOfMonth > daysInMonth-5 {
		daysLeft := float64(daysInMonth - dayOfMonth + 1)
		surgeMultiplier := 1.0 + (5.0-daysLeft)/5.0*1.5 // Up to 2.5x on last day
		weight *= surgeMultiplier
	}

	// Add randomness (±30%)
	randomFactor := 0.7 + rand.Float64()*0.6 // 0.7 to 1.3
	weight *= randomFactor

	// Occasional spikes (5% chance)
	if rand.Float64() < 0.05 {
		weight *= (2.0 + rand.Float64()*3.0) // 2x to 5x spike
	}

	// Very rare large downloads (1% chance)
	if rand.Float64() < 0.01 {
		weight += 50.0 + rand.Float64()*100.0 // +50MB to +150MB
	}

	return weight
}

func normalizeToMonthlyTargets(records []storage.TrafficRecord, monthlyTarget uint64) []storage.TrafficRecord {
	// Group by month and calculate current totals
	monthlyTotals := make(map[string]uint64)
	monthIndices := make(map[string][]int)

	for i, record := range records {
		monthKey := record.EndTime.Format("2006-01")
		monthlyTotals[monthKey] += record.BytesSent
		monthIndices[monthKey] = append(monthIndices[monthKey], i)
	}

	// Normalize each month to hit target
	for monthKey, currentTotal := range monthlyTotals {
		if currentTotal == 0 {
			continue
		}

		// Calculate scale factor to hit target
		scaleFactor := float64(monthlyTarget) / float64(currentTotal)

		// Apply to all records in this month
		for _, idx := range monthIndices[monthKey] {
			records[idx].BytesSent = uint64(float64(records[idx].BytesSent) * scaleFactor)
		}
	}

	return records
}

func printStatistics(records []storage.TrafficRecord, now time.Time) {
	// Monthly statistics
	monthlyStats := make(map[string]uint64)
	dailyStats := make(map[string]uint64)

	for _, record := range records {
		monthKey := record.EndTime.Format("2006-01")
		dayKey := record.EndTime.Format("2006-01-02")
		monthlyStats[monthKey] += record.BytesSent
		dailyStats[dayKey] += record.BytesSent
	}

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("                    GENERATED DATA STATISTICS")
	fmt.Println(strings.Repeat("=", 70))

	// Monthly totals
	fmt.Println("\nMonthly Totals:")
	for month, total := range monthlyStats {
		fmt.Printf("  %s: %.2f GB (%d records)\n",
			month,
			float64(total)/(1024*1024*1024),
			countRecordsByMonth(records, month))
	}

	// Current month daily breakdown (last 7 days)
	fmt.Println("\nLast 7 Days:")
	for i := 6; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		if total, exists := dailyStats[day]; exists {
			fmt.Printf("  %s: %.2f MB\n", day, float64(total)/(1024*1024))
		}
	}

	// Peak traffic day
	var peakDay string
	var peakTraffic uint64
	for day, total := range dailyStats {
		if total > peakTraffic {
			peakTraffic = total
			peakDay = day
		}
	}
	fmt.Printf("\nPeak Traffic Day: %s (%.2f MB)\n", peakDay, float64(peakTraffic)/(1024*1024))

	fmt.Println(strings.Repeat("=", 70) + "\n")
}

func countRecordsByMonth(records []storage.TrafficRecord, month string) int {
	count := 0
	for _, record := range records {
		if record.EndTime.Format("2006-01") == month {
			count++
		}
	}
	return count
}

func parseVolumeString(volumeStr string) (uint64, error) {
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
