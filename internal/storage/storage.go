package storage

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var dataMu sync.RWMutex

// ensureDataDir creates the directory for the data file if it doesn't exist
func ensureDataDir(dataFile string) error {
	dir := filepath.Dir(dataFile)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0755)
}

type TrafficRecord struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	BytesSent uint64    `json:"bytes_sent"`
	Interface string    `json:"interface"`
}

type TrafficData struct {
	Records           []TrafficRecord `json:"records"`
	LastSystemBytes   uint64          `json:"last_system_bytes"`
	LastMeasuredTime  time.Time       `json:"last_measured_time"`
	LastCompactionDay time.Time       `json:"last_compaction_day,omitempty"`
}

func LoadData(dataFile string) (*TrafficData, error) {
	dataMu.RLock()
	defer dataMu.RUnlock()

	return loadDataNoLock(dataFile)
}

func loadDataNoLock(dataFile string) (*TrafficData, error) {
	file, err := os.ReadFile(dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			return &TrafficData{Records: []TrafficRecord{}}, nil
		}
		return nil, err
	}

	// Handle empty file
	if len(file) == 0 {
		return &TrafficData{Records: []TrafficRecord{}}, nil
	}

	var data TrafficData
	if err := json.Unmarshal(file, &data); err != nil {
		return nil, err
	}

	return &data, nil
}

func writeDataAtomic(dataFile string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(dataFile)
	if dir == "" {
		dir = "."
	}

	tmpFile, err := os.CreateTemp(dir, filepath.Base(dataFile)+".tmp-*")
	if err != nil {
		return err
	}

	tmpName := tmpFile.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(content); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dataFile); err != nil {
		return err
	}

	removeTmp = false
	return nil
}

func SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	// Ensure data directory exists
	if err := ensureDataDir(dataFile); err != nil {
		return err
	}

	dataMu.Lock()
	defer dataMu.Unlock()

	data, err := loadDataNoLock(dataFile)
	if err != nil {
		return err
	}

	data.Records = append(data.Records, record)
	data.LastSystemBytes = systemBytes
	data.LastMeasuredTime = measuredTime

	// Check if we need to compact (day or month changed)
	shouldCompact := false
	currentDay := time.Date(
		measuredTime.Year(),
		measuredTime.Month(),
		measuredTime.Day(),
		0, 0, 0, 0,
		measuredTime.Location(),
	)

	if data.LastCompactionDay.IsZero() {
		// First time - set initial compaction day
		data.LastCompactionDay = currentDay
	} else if !currentDay.Equal(data.LastCompactionDay) {
		// Day has changed - time to compact
		shouldCompact = true
	}

	if shouldCompact {
		recordsBefore := len(data.Records)
		data.Records = CompactRecords(data.Records)
		recordsAfter := len(data.Records)
		data.LastCompactionDay = currentDay

		// Log compaction results
		if recordsBefore != recordsAfter {
			log.Printf("📦 Data compaction performed:")
			log.Printf("   Records before: %d", recordsBefore)
			log.Printf("   Records after: %d", recordsAfter)
			log.Printf("   Reduction: %d records (%.1f%%)",
				recordsBefore-recordsAfter,
				float64(recordsBefore-recordsAfter)/float64(recordsBefore)*100)
		}
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return writeDataAtomic(dataFile, jsonData, 0644)
}

func SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	// Ensure data directory exists
	if err := ensureDataDir(dataFile); err != nil {
		return err
	}

	dataMu.Lock()
	defer dataMu.Unlock()

	data := &TrafficData{
		Records:           []TrafficRecord{},
		LastSystemBytes:   systemBytes,
		LastMeasuredTime:  measuredTime,
		LastCompactionDay: time.Time{},
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return writeDataAtomic(dataFile, jsonData, 0644)
}

// CompactRecords aggregates old records to reduce data size
// - Records older than 2 days: aggregate to 30-minute intervals
// - Records from 2 months ago: aggregate entire month to 1 record
func CompactRecords(records []TrafficRecord) []TrafficRecord {
	if len(records) == 0 {
		return records
	}

	now := time.Now()
	twoDaysAgo := now.AddDate(0, 0, -2)
	twoMonthsAgo := now.AddDate(0, -2, 0)

	var recent []TrafficRecord                           // Last 2 days - keep original 1-min intervals
	var midterm []TrafficRecord                          // 2 days ~ 2 months ago - 30-min intervals
	var oldMonthlyMap = make(map[string][]TrafficRecord) // Group by month

	// Sort records by start time
	sort.Slice(records, func(i, j int) bool {
		return records[i].StartTime.Before(records[j].StartTime)
	})

	// Categorize records
	for _, record := range records {
		if record.StartTime.After(twoDaysAgo) {
			// Recent: keep as-is
			recent = append(recent, record)
		} else if record.StartTime.After(twoMonthsAgo) {
			// Midterm: will aggregate to 30-min intervals
			midterm = append(midterm, record)
		} else {
			// Old: will aggregate by month
			monthKey := record.StartTime.Format("2006-01")
			oldMonthlyMap[monthKey] = append(oldMonthlyMap[monthKey], record)
		}
	}

	// Aggregate midterm records to 30-minute intervals
	midtermBefore := len(midterm)
	aggregated30min := aggregate30MinuteIntervals(midterm)

	// Aggregate old records to monthly
	oldBefore := 0
	for _, records := range oldMonthlyMap {
		oldBefore += len(records)
	}
	aggregatedMonthly := aggregateMonthly(oldMonthlyMap)

	// Log compaction details if any aggregation occurred
	if midtermBefore > 0 || oldBefore > 0 {
		log.Printf("   Compaction breakdown:")
		log.Printf("     - Recent (last 2 days): %d records kept as-is", len(recent))
		if midtermBefore > 0 {
			log.Printf("     - Midterm (2 days-2 months): %d → %d records (30-min intervals)",
				midtermBefore, len(aggregated30min))
		}
		if oldBefore > 0 {
			log.Printf("     - Old (>2 months): %d → %d records (monthly aggregates)",
				oldBefore, len(aggregatedMonthly))
		}
	}

	// Combine all: monthly + 30-min + recent
	result := make([]TrafficRecord, 0, len(aggregatedMonthly)+len(aggregated30min)+len(recent))
	result = append(result, aggregatedMonthly...)
	result = append(result, aggregated30min...)
	result = append(result, recent...)

	return result
}

// aggregate30MinuteIntervals combines records into 30-minute buckets
func aggregate30MinuteIntervals(records []TrafficRecord) []TrafficRecord {
	if len(records) == 0 {
		return records
	}

	buckets := make(map[string][]TrafficRecord)

	for _, record := range records {
		// Round down to 30-minute interval
		year, month, day := record.StartTime.Date()
		hour := record.StartTime.Hour()
		minute := record.StartTime.Minute()

		// Calculate 30-minute bucket (0 or 30)
		bucketMinute := (minute / 30) * 30

		bucketTime := time.Date(year, month, day, hour, bucketMinute, 0, 0, record.StartTime.Location())
		bucketKey := bucketTime.Format("2006-01-02T15:04")

		buckets[bucketKey] = append(buckets[bucketKey], record)
	}

	// Create aggregated records
	var result []TrafficRecord
	for _, bucketRecords := range buckets {
		if len(bucketRecords) == 0 {
			continue
		}

		var totalBytes uint64
		startTime := bucketRecords[0].StartTime
		endTime := bucketRecords[len(bucketRecords)-1].EndTime
		iface := bucketRecords[0].Interface

		for _, r := range bucketRecords {
			totalBytes += r.BytesSent
		}

		result = append(result, TrafficRecord{
			StartTime: startTime,
			EndTime:   endTime,
			BytesSent: totalBytes,
			Interface: iface,
		})
	}

	// Sort by start time
	sort.Slice(result, func(i, j int) bool {
		return result[i].StartTime.Before(result[j].StartTime)
	})

	return result
}

// aggregateMonthly combines all records from each month into one record
func aggregateMonthly(monthlyMap map[string][]TrafficRecord) []TrafficRecord {
	var result []TrafficRecord

	for _, monthRecords := range monthlyMap {
		if len(monthRecords) == 0 {
			continue
		}

		var totalBytes uint64
		startTime := monthRecords[0].StartTime
		endTime := monthRecords[len(monthRecords)-1].EndTime
		iface := monthRecords[0].Interface

		for _, r := range monthRecords {
			totalBytes += r.BytesSent
		}

		result = append(result, TrafficRecord{
			StartTime: startTime,
			EndTime:   endTime,
			BytesSent: totalBytes,
			Interface: iface,
		})
	}

	// Sort by start time
	sort.Slice(result, func(i, j int) bool {
		return result[i].StartTime.Before(result[j].StartTime)
	})

	return result
}
