package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSaveRecordSetsCompactionDayToLocalMidnight(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	loc := time.FixedZone("UTC+9", 9*60*60)

	baselineTime := time.Date(2026, time.January, 31, 23, 59, 0, 0, loc)
	if err := SaveBaseline(dataFile, 1000, baselineTime); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	measuredTime := time.Date(2026, time.February, 1, 1, 2, 3, 0, loc)
	record := TrafficRecord{
		StartTime: baselineTime,
		EndTime:   measuredTime,
		BytesSent: 100,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1100, measuredTime); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}

	want := time.Date(2026, time.February, 1, 0, 0, 0, 0, loc)
	if !data.LastCompactionDay.Equal(want) {
		t.Fatalf("LastCompactionDay = %v, want %v", data.LastCompactionDay, want)
	}
}

func TestSaveAndLoadConcurrentAccess(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	start := time.Now().Add(-time.Hour)

	if err := SaveBaseline(dataFile, 1000, start); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 1)

	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 1; i <= 100; i++ {
			ts := start.Add(time.Duration(i) * time.Minute)
			record := TrafficRecord{
				StartTime: ts.Add(-time.Minute),
				EndTime:   ts,
				BytesSent: uint64(i),
				Interface: "eth0",
			}
			if err := SaveRecord(dataFile, record, 1000+uint64(i), ts); err != nil {
				errCh <- err
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			if _, err := LoadData(dataFile); err != nil {
				errCh <- err
				return
			}
		}
	}()

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent Save/Load failed: %v", err)
	}
}

func TestLoadDataReturnsCloneOfCachedData(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Now()

	if err := SaveBaseline(dataFile, 1000, now); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	record := TrafficRecord{
		StartTime: now.Add(-time.Minute),
		EndTime:   now,
		BytesSent: 123,
		Interface: "eth0",
	}
	if err := SaveRecord(dataFile, record, 1123, now); err != nil {
		t.Fatalf("SaveRecord failed: %v", err)
	}

	first, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	first.Records[0].BytesSent = 999999

	second, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if second.Records[0].BytesSent != 123 {
		t.Fatalf("cached data was mutated through caller copy: got %d want 123", second.Records[0].BytesSent)
	}
}

func TestLoadDataRefreshesCacheAfterExternalFileChange(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Now()

	if err := SaveBaseline(dataFile, 1000, now); err != nil {
		t.Fatalf("SaveBaseline failed: %v", err)
	}

	initial, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("initial LoadData failed: %v", err)
	}
	if initial.LastSystemBytes != 1000 {
		t.Fatalf("LastSystemBytes = %d, want 1000", initial.LastSystemBytes)
	}

	replacement := `{"records":[],"last_system_bytes":4242,"last_measured_time":"2026-03-14T00:00:00Z"}`
	if err := os.WriteFile(dataFile, []byte(replacement), 0644); err != nil {
		t.Fatalf("failed to rewrite data file: %v", err)
	}

	updated, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("updated LoadData failed: %v", err)
	}
	if updated.LastSystemBytes != 4242 {
		t.Fatalf("LastSystemBytes after external change = %d, want 4242", updated.LastSystemBytes)
	}
}

func TestSaveDataPersistsAndReloadsTrafficData(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "save-data.json")
	now := time.Now().Truncate(time.Second).UTC()
	expected := &TrafficData{
		Records: []TrafficRecord{
			{
				StartTime: now.Add(-time.Minute),
				EndTime:   now,
				BytesSent: 77,
				Interface: "eth0",
			},
		},
		LastSystemBytes:  123,
		LastMeasuredTime: now,
	}

	if err := SaveData(dataFile, expected); err != nil {
		t.Fatalf("SaveData failed: %v", err)
	}

	actual, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if actual.LastSystemBytes != 123 {
		t.Fatalf("LastSystemBytes = %d, want 123", actual.LastSystemBytes)
	}
	if len(actual.Records) != 1 {
		t.Fatalf("len(Records) = %d, want 1", len(actual.Records))
	}
}

func TestSaveDataNormalizesNilRecordsAndDefaultsOnNilInput(t *testing.T) {
	useTestBackend(t, "json")

	dataFile := filepath.Join(t.TempDir(), "save-data-nil.json")
	if err := SaveData(dataFile, nil); err != nil {
		t.Fatalf("SaveData(nil) failed: %v", err)
	}

	data, err := LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(data.Records) != 0 {
		t.Fatalf("len(data.Records) = %d, want 0", len(data.Records))
	}
}

func TestAppendRecordAndCompactTriggersDailyCompaction(t *testing.T) {
	data := &TrafficData{
		LastSystemBytes:   0,
		LastMeasuredTime:  time.Time{},
		LastCompactionDay: time.Time{},
	}
	dayOne := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	dayTwo := dayOne.Add(24 * time.Hour)

	appendRecordAndCompact(data, TrafficRecord{
		StartTime: dayOne.Add(-time.Minute),
		EndTime:   dayOne,
		BytesSent: 10,
		Interface: "eth0",
	}, 10, dayOne)
	if data.LastCompactionDay.IsZero() {
		t.Fatal("LastCompactionDay should be set on first append")
	}

	appendRecordAndCompact(data, TrafficRecord{
		StartTime: dayTwo.Add(-time.Minute),
		EndTime:   dayTwo,
		BytesSent: 20,
		Interface: "eth0",
	}, 20, dayTwo)
	if data.LastCompactionDay != dayTwo.Truncate(24*time.Hour) {
		t.Fatalf("LastCompactionDay = %v, want %v", data.LastCompactionDay, dayTwo)
	}
	if len(data.Records) != 2 {
		t.Fatalf("len(Records) = %d, want 2", len(data.Records))
	}
}
