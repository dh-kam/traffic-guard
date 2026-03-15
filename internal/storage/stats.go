package storage

import "time"

// TrafficSummary contains interface-scoped aggregate statistics.
type TrafficSummary struct {
	TotalBytes    uint64
	MonthBytes    uint64
	TodayBytes    uint64
	TotalRecords  int
	LastRecordEnd time.Time
}

// FilterRecordsByInterface returns only records for the requested interface.
func FilterRecordsByInterface(records []TrafficRecord, iface string) []TrafficRecord {
	if len(records) == 0 {
		return nil
	}

	filtered := make([]TrafficRecord, 0, len(records))
	for _, record := range records {
		if record.Interface == iface {
			filtered = append(filtered, record)
		}
	}

	return filtered
}

// FilterRecordsByInterfaceSince returns records for an interface from the start time.
func FilterRecordsByInterfaceSince(records []TrafficRecord, iface string, start time.Time) []TrafficRecord {
	if len(records) == 0 {
		return nil
	}

	filtered := make([]TrafficRecord, 0, len(records))
	for _, record := range records {
		if record.Interface != iface {
			continue
		}
		if RecordEndsOnOrAfter(record, start) {
			filtered = append(filtered, record)
		}
	}

	return filtered
}

// CountRecordsForInterfaceSince counts records for an interface from the given start time.
func CountRecordsForInterfaceSince(records []TrafficRecord, iface string, start time.Time) int {
	count := 0
	for _, record := range records {
		if record.Interface != iface {
			continue
		}
		if RecordEndsOnOrAfter(record, start) {
			count++
		}
	}

	return count
}

// RecordEndsOnOrAfter reports whether a record belongs to a time window.
// EndTime is used consistently across the app so charts, stats, and alerts match.
func RecordEndsOnOrAfter(record TrafficRecord, start time.Time) bool {
	return !record.EndTime.Before(start)
}

// SumBytesForInterfaceSince sums bytes for an interface from the given window start.
func SumBytesForInterfaceSince(records []TrafficRecord, iface string, start time.Time) uint64 {
	var total uint64
	for _, record := range records {
		if record.Interface != iface {
			continue
		}
		if RecordEndsOnOrAfter(record, start) {
			total += record.BytesSent
		}
	}

	return total
}

// SummarizeRecordsForInterface calculates dashboard/query aggregates for one interface.
func SummarizeRecordsForInterface(records []TrafficRecord, iface string, now time.Time) TrafficSummary {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var summary TrafficSummary
	for _, record := range records {
		if record.Interface != iface {
			continue
		}

		summary.TotalRecords++
		summary.TotalBytes += record.BytesSent
		if RecordEndsOnOrAfter(record, monthStart) {
			summary.MonthBytes += record.BytesSent
		}
		if RecordEndsOnOrAfter(record, todayStart) {
			summary.TodayBytes += record.BytesSent
		}
		if record.EndTime.After(summary.LastRecordEnd) {
			summary.LastRecordEnd = record.EndTime
		}
	}

	return summary
}
