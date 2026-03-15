package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func useBenchmarkBackend(b *testing.B, name string) {
	b.Helper()

	previous := CurrentBackendName()
	if err := SetBackend(name); err != nil {
		b.Fatalf("SetBackend(%q) failed: %v", name, err)
	}

	b.Cleanup(func() {
		if err := SetBackend(previous); err != nil {
			b.Fatalf("failed to restore backend %q: %v", previous, err)
		}
	})
}

func BenchmarkBackendSaveRecord(b *testing.B) {
	backends := []string{"json", "journal", "memory"}

	for _, backend := range backends {
		b.Run(backend, func(b *testing.B) {
			useBenchmarkBackend(b, backend)

			dataFile := filepath.Join(b.TempDir(), "traffic.json")
			start := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)

			if err := SaveBaseline(dataFile, 1000, start); err != nil {
				b.Fatalf("SaveBaseline failed: %v", err)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				endTime := start.Add(time.Duration(i+1) * time.Minute)
				record := TrafficRecord{
					StartTime: endTime.Add(-time.Minute),
					EndTime:   endTime,
					BytesSent: uint64(1024 + i),
					Interface: "eth0",
				}
				if err := SaveRecord(dataFile, record, 1000+uint64(i+1), endTime); err != nil {
					b.Fatalf("SaveRecord failed: %v", err)
				}
			}
		})
	}
}

func BenchmarkBackendLoadDataWarmCache(b *testing.B) {
	backends := []string{"json", "journal", "memory"}

	for _, backend := range backends {
		b.Run(backend, func(b *testing.B) {
			useBenchmarkBackend(b, backend)

			dataFile := filepath.Join(b.TempDir(), "traffic.json")
			start := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)

			if err := SaveBaseline(dataFile, 1000, start); err != nil {
				b.Fatalf("SaveBaseline failed: %v", err)
			}

			for i := 0; i < 1000; i++ {
				endTime := start.Add(time.Duration(i+1) * time.Minute)
				record := TrafficRecord{
					StartTime: endTime.Add(-time.Minute),
					EndTime:   endTime,
					BytesSent: uint64(1024 + i),
					Interface: "eth0",
				}
				if err := SaveRecord(dataFile, record, 1000+uint64(i+1), endTime); err != nil {
					b.Fatalf("SaveRecord failed during setup: %v", err)
				}
			}

			if _, err := LoadData(dataFile); err != nil {
				b.Fatalf("warmup LoadData failed: %v", err)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				data, err := LoadData(dataFile)
				if err != nil {
					b.Fatalf("LoadData failed: %v", err)
				}
				if len(data.Records) == 0 {
					b.Fatal("LoadData returned no records")
				}
			}
		})
	}
}
