package storage

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Data compaction constants
const (
	compactionRecentDays    = 2  // Days to keep records at full resolution
	compactionOldMonths     = 2  // Months after which to aggregate to monthly
	compactionMidtermMins   = 30 // Minutes for midterm aggregation intervals
)

// ensureDataDir creates the directory for the data file if it doesn't exist.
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
	return currentBackend().LoadData(dataFile)
}

func SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	return currentBackend().SaveRecord(dataFile, record, systemBytes, measuredTime)
}

func SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	return currentBackend().SaveBaseline(dataFile, systemBytes, measuredTime)
}

func SaveData(dataFile string, data *TrafficData) error {
	return currentBackend().SaveData(dataFile, data)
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
		if closeErr := tmpFile.Close(); closeErr != nil {
			log.Printf("Warning: failed to close temp file after write error: %v", closeErr)
		}
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		if closeErr := tmpFile.Close(); closeErr != nil {
			log.Printf("Warning: failed to close temp file after sync error: %v", closeErr)
		}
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

func cloneTrafficData(data *TrafficData) *TrafficData {
	if data == nil {
		return nil
	}

	cloned := *data
	if len(data.Records) == 0 {
		cloned.Records = []TrafficRecord{}
		return &cloned
	}

	cloned.Records = append([]TrafficRecord(nil), data.Records...)
	return &cloned
}

func newBaselineData(systemBytes uint64, measuredTime time.Time) *TrafficData {
	return &TrafficData{
		Records:           []TrafficRecord{},
		LastSystemBytes:   systemBytes,
		LastMeasuredTime:  measuredTime,
		LastCompactionDay: time.Time{},
	}
}

func appendRecordAndCompact(data *TrafficData, record TrafficRecord, systemBytes uint64, measuredTime time.Time) {
	data.Records = append(data.Records, record)
	data.LastSystemBytes = systemBytes
	data.LastMeasuredTime = measuredTime

	shouldCompact := false
	currentDay := time.Date(
		measuredTime.Year(),
		measuredTime.Month(),
		measuredTime.Day(),
		0, 0, 0, 0,
		measuredTime.Location(),
	)

	if data.LastCompactionDay.IsZero() {
		data.LastCompactionDay = currentDay
	} else if !currentDay.Equal(data.LastCompactionDay) {
		shouldCompact = true
	}

	if shouldCompact {
		recordsBefore := len(data.Records)
		data.Records = CompactRecords(data.Records)
		recordsAfter := len(data.Records)
		data.LastCompactionDay = currentDay

		if recordsBefore != recordsAfter {
			log.Printf("📦 Data compaction performed:")
			log.Printf("   Records before: %d", recordsBefore)
			log.Printf("   Records after: %d", recordsAfter)
			log.Printf("   Reduction: %d records (%.1f%%)",
				recordsBefore-recordsAfter,
				float64(recordsBefore-recordsAfter)/float64(recordsBefore)*100)
		}
	}
}

// CompactRecords aggregates old records to reduce data size.
// - Records older than compactionRecentDays: aggregate to compactionMidtermMins intervals
// - Records from compactionOldMonths ago: aggregate entire month to 1 record
func CompactRecords(records []TrafficRecord) []TrafficRecord {
	if len(records) == 0 {
		return records
	}

	now := time.Now()
	recentThreshold := now.AddDate(0, 0, -compactionRecentDays)
	oldThreshold := now.AddDate(0, -compactionOldMonths, 0)

	var recent []TrafficRecord
	var midterm []TrafficRecord
	var oldMonthlyMap = make(map[string][]TrafficRecord)

	sort.Slice(records, func(i, j int) bool {
		return records[i].StartTime.Before(records[j].StartTime)
	})

	for _, record := range records {
		if record.StartTime.After(recentThreshold) {
			recent = append(recent, record)
		} else if record.StartTime.After(oldThreshold) {
			midterm = append(midterm, record)
		} else {
			monthKey := record.StartTime.Format("2006-01")
			oldMonthlyMap[monthKey] = append(oldMonthlyMap[monthKey], record)
		}
	}

	midtermBefore := len(midterm)
	aggregated30min := aggregate30MinuteIntervals(midterm)

	oldBefore := 0
	for _, records := range oldMonthlyMap {
		oldBefore += len(records)
	}
	aggregatedMonthly := aggregateMonthly(oldMonthlyMap)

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

	result := make([]TrafficRecord, 0, len(aggregatedMonthly)+len(aggregated30min)+len(recent))
	result = append(result, aggregatedMonthly...)
	result = append(result, aggregated30min...)
	result = append(result, recent...)

	return result
}

func aggregate30MinuteIntervals(records []TrafficRecord) []TrafficRecord {
	if len(records) == 0 {
		return records
	}

	buckets := make(map[string][]TrafficRecord)

	for _, record := range records {
		year, month, day := record.StartTime.Date()
		hour := record.StartTime.Hour()
		minute := record.StartTime.Minute()
		bucketMinute := (minute / compactionMidtermMins) * compactionMidtermMins

		bucketTime := time.Date(year, month, day, hour, bucketMinute, 0, 0, record.StartTime.Location())
		bucketKey := bucketTime.Format("2006-01-02T15:04") + "|" + record.Interface

		buckets[bucketKey] = append(buckets[bucketKey], record)
	}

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

	sort.Slice(result, func(i, j int) bool {
		return result[i].StartTime.Before(result[j].StartTime)
	})

	return result
}

func aggregateMonthly(monthlyMap map[string][]TrafficRecord) []TrafficRecord {
	groupedByMonthAndInterface := make(map[string][]TrafficRecord)
	for monthKey, records := range monthlyMap {
		for _, record := range records {
			key := monthKey + "|" + record.Interface
			groupedByMonthAndInterface[key] = append(groupedByMonthAndInterface[key], record)
		}
	}

	var result []TrafficRecord

	for _, monthRecords := range groupedByMonthAndInterface {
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

	sort.Slice(result, func(i, j int) bool {
		return result[i].StartTime.Before(result[j].StartTime)
	})

	return result
}
