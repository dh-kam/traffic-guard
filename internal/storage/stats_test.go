package storage

import (
	"testing"
	"time"
)

func TestSummarizeRecordsForInterfaceUsesEndTimeBoundaries(t *testing.T) {
	loc := time.FixedZone("UTC+9", 9*60*60)
	now := time.Date(2026, time.March, 14, 10, 0, 0, 0, loc)

	records := []TrafficRecord{
		{
			StartTime: time.Date(2026, time.February, 28, 23, 59, 0, 0, loc),
			EndTime:   time.Date(2026, time.March, 1, 0, 0, 0, 0, loc),
			BytesSent: 100,
			Interface: "eth0",
		},
		{
			StartTime: time.Date(2026, time.March, 13, 23, 59, 0, 0, loc),
			EndTime:   time.Date(2026, time.March, 14, 0, 0, 0, 0, loc),
			BytesSent: 200,
			Interface: "eth0",
		},
		{
			StartTime: time.Date(2026, time.March, 14, 0, 0, 0, 0, loc),
			EndTime:   time.Date(2026, time.March, 14, 0, 1, 0, 0, loc),
			BytesSent: 300,
			Interface: "eth0",
		},
		{
			StartTime: time.Date(2026, time.March, 14, 0, 0, 0, 0, loc),
			EndTime:   time.Date(2026, time.March, 14, 0, 1, 0, 0, loc),
			BytesSent: 999,
			Interface: "wlan0",
		},
	}

	summary := SummarizeRecordsForInterface(records, "eth0", now)
	if summary.TotalBytes != 600 {
		t.Fatalf("TotalBytes = %d, want 600", summary.TotalBytes)
	}
	if summary.MonthBytes != 600 {
		t.Fatalf("MonthBytes = %d, want 600", summary.MonthBytes)
	}
	if summary.TodayBytes != 500 {
		t.Fatalf("TodayBytes = %d, want 500", summary.TodayBytes)
	}
	if summary.TotalRecords != 3 {
		t.Fatalf("TotalRecords = %d, want 3", summary.TotalRecords)
	}
}

func TestFilterRecordsByInterfaceSinceFiltersByInterfaceAndStart(t *testing.T) {
	cutoff := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)

	records := []TrafficRecord{
		{
			StartTime: time.Date(2026, time.March, 1, 1, 0, 0, 0, time.UTC),
			EndTime:   time.Date(2026, time.March, 1, 1, 1, 0, 0, time.UTC),
			Interface: "eth0",
			BytesSent: 10,
		},
		{
			StartTime: time.Date(2026, time.March, 2, 1, 0, 0, 0, time.UTC),
			EndTime:   time.Date(2026, time.March, 2, 1, 1, 0, 0, time.UTC),
			Interface: "eth0",
			BytesSent: 20,
		},
		{
			StartTime: time.Date(2026, time.February, 28, 23, 59, 0, 0, time.UTC),
			EndTime:   time.Date(2026, time.February, 28, 23, 59, 30, 0, time.UTC),
			Interface: "eth0",
			BytesSent: 30,
		},
		{
			StartTime: time.Date(2026, time.March, 2, 2, 0, 0, 0, time.UTC),
			EndTime:   time.Date(2026, time.March, 2, 2, 1, 0, 0, time.UTC),
			Interface: "wlan0",
			BytesSent: 40,
		},
	}

	filtered := FilterRecordsByInterfaceSince(records, "eth0", cutoff)
	if len(filtered) != 2 {
		t.Fatalf("len(filtered) = %d, want 2", len(filtered))
	}
	if filtered[0].BytesSent != 10 || filtered[1].BytesSent != 20 {
		t.Fatalf("unexpected bytes in order: %+v", filtered)
	}
}

func TestCountRecordsForInterfaceSince(t *testing.T) {
	cutoff := time.Date(2026, time.March, 14, 0, 0, 0, 0, time.UTC)
	records := []TrafficRecord{
		{
			EndTime:   time.Date(2026, time.March, 13, 23, 59, 0, 0, time.UTC),
			Interface: "eth0",
		},
		{
			EndTime:   time.Date(2026, time.March, 14, 0, 1, 0, 0, time.UTC),
			Interface: "eth0",
		},
		{
			EndTime:   time.Date(2026, time.March, 14, 0, 2, 0, 0, time.UTC),
			Interface: "wlan0",
		},
		{
			EndTime:   time.Date(2026, time.March, 14, 0, 3, 0, 0, time.UTC),
			Interface: "eth0",
		},
	}

	if got := CountRecordsForInterfaceSince(records, "eth0", cutoff); got != 2 {
		t.Fatalf("CountRecordsForInterfaceSince = %d, want 2", got)
	}
}

func TestFilterRecordsByInterfaceReturnsOnlyRequestedInterface(t *testing.T) {
	records := []TrafficRecord{
		{Interface: "eth0", BytesSent: 1},
		{Interface: "wlan0", BytesSent: 2},
		{Interface: "eth0", BytesSent: 3},
	}

	filtered := FilterRecordsByInterface(records, "eth0")
	if len(filtered) != 2 {
		t.Fatalf("len(filtered) = %d, want 2", len(filtered))
	}

	filtered = FilterRecordsByInterface(nil, "eth0")
	if filtered != nil {
		t.Fatalf("FilterRecordsByInterface(nil) = %#v, want nil", filtered)
	}
}

func TestSumBytesForInterfaceSinceFiltersByInterfaceAndDate(t *testing.T) {
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	records := []TrafficRecord{
		{
			Interface: "eth0",
			BytesSent: 5,
			EndTime:   now.Add(-time.Minute),
		},
		{
			Interface: "eth0",
			BytesSent: 7,
			EndTime:   now.Add(-24 * time.Hour),
		},
		{
			Interface: "wlan0",
			BytesSent: 100,
			EndTime:   now,
		},
	}

	if got := SumBytesForInterfaceSince(records, "eth0", now.Add(-time.Hour)); got != 5 {
		t.Fatalf("SumBytesForInterfaceSince = %d, want 5", got)
	}
}

func TestCompactRecordsPreservesInterfaceSeparation(t *testing.T) {
	now := time.Now()
	oldTime := now.AddDate(0, -3, 0)
	midTime := now.AddDate(0, 0, -10)

	records := []TrafficRecord{
		{
			StartTime: oldTime,
			EndTime:   oldTime.Add(time.Minute),
			BytesSent: 100,
			Interface: "eth0",
		},
		{
			StartTime: oldTime.Add(2 * time.Minute),
			EndTime:   oldTime.Add(3 * time.Minute),
			BytesSent: 200,
			Interface: "wlan0",
		},
		{
			StartTime: midTime,
			EndTime:   midTime.Add(time.Minute),
			BytesSent: 300,
			Interface: "eth0",
		},
		{
			StartTime: midTime.Add(5 * time.Minute),
			EndTime:   midTime.Add(6 * time.Minute),
			BytesSent: 400,
			Interface: "wlan0",
		},
	}

	compacted := CompactRecords(records)
	if len(compacted) != 4 {
		t.Fatalf("len(compacted) = %d, want 4", len(compacted))
	}

	perInterfaceTotals := map[string]uint64{}
	for _, record := range compacted {
		perInterfaceTotals[record.Interface] += record.BytesSent
	}

	if perInterfaceTotals["eth0"] != 400 {
		t.Fatalf("eth0 total = %d, want 400", perInterfaceTotals["eth0"])
	}
	if perInterfaceTotals["wlan0"] != 600 {
		t.Fatalf("wlan0 total = %d, want 600", perInterfaceTotals["wlan0"])
	}
}
