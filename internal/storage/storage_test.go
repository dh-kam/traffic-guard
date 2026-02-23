package storage

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSaveRecordSetsCompactionDayToLocalMidnight(t *testing.T) {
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
