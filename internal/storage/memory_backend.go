package storage

import (
	"fmt"
	"sync"
	"time"
)

type memoryBackend struct {
	mu   sync.RWMutex
	data map[string]*TrafficData
}

var _ Backend = (*memoryBackend)(nil)

func init() {
	RegisterBackend("memory", "Process-local in-memory backend for tests and ephemeral runs", func() Backend {
		return &memoryBackend{
			data: make(map[string]*TrafficData),
		}
	})
}

func (b *memoryBackend) LoadData(dataFile string) (*TrafficData, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	data, ok := b.data[dataFile]
	if !ok {
		return newBaselineData(0, time.Time{}), nil
	}

	return cloneTrafficData(data), nil
}

func (b *memoryBackend) SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, ok := b.data[dataFile]
	if !ok {
		data = newBaselineData(0, time.Time{})
		b.data[dataFile] = data
	}

	appendRecordAndCompact(data, record, systemBytes, measuredTime)
	return nil
}

func (b *memoryBackend) SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.data[dataFile] = newBaselineData(systemBytes, measuredTime)
	return nil
}

func (b *memoryBackend) SaveData(dataFile string, data *TrafficData) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	normalized := cloneTrafficData(data)
	if normalized == nil {
		normalized = newBaselineData(0, time.Time{})
	}
	b.data[dataFile] = normalized
	return nil
}

func (b *memoryBackend) Validate(dataFile string) ValidationReport {
	report := newValidationReport("memory", dataFile)
	report.addCheck("storage mode", ValidationStatusInfo, "ephemeral backend; state is lost on process restart")

	b.mu.RLock()
	data, ok := b.data[dataFile]
	b.mu.RUnlock()

	if !ok {
		report.addCheck("in-memory key", ValidationStatusInfo, fmt.Sprintf("no data stored for key %q", dataFile))
		return report
	}

	report.addCheck("in-memory key", ValidationStatusPass, fmt.Sprintf("%d records stored for key %q", len(data.Records), dataFile))
	return report
}
