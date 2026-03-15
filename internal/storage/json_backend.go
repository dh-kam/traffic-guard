package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

type jsonBackend struct {
	mu    sync.Mutex
	cache map[string]jsonCacheEntry
}

var _ Backend = (*jsonBackend)(nil)

type jsonCacheEntry struct {
	data    *TrafficData
	modTime time.Time
	size    int64
}

func init() {
	RegisterBackend("json", "JSON snapshot file with in-memory cache", func() Backend {
		return &jsonBackend{
			cache: make(map[string]jsonCacheEntry),
		}
	})
}

func (b *jsonBackend) LoadData(dataFile string) (*TrafficData, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.loadDataLocked(dataFile)
}

func (b *jsonBackend) SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, err := b.loadDataLocked(dataFile)
	if err != nil {
		return err
	}

	appendRecordAndCompact(data, record, systemBytes, measuredTime)
	return b.saveDataLocked(dataFile, data)
}

func (b *jsonBackend) SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.saveDataLocked(dataFile, newBaselineData(systemBytes, measuredTime))
}

func (b *jsonBackend) SaveData(dataFile string, data *TrafficData) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.saveDataLocked(dataFile, data)
}

func (b *jsonBackend) loadDataLocked(dataFile string) (*TrafficData, error) {
	stat, err := os.Stat(dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			return newBaselineData(0, time.Time{}), nil
		}
		return nil, err
	}

	if entry, ok := b.cache[dataFile]; ok && entryMatchesStat(entry, stat) {
		return cloneTrafficData(entry.data), nil
	}

	raw, err := os.ReadFile(dataFile)
	if err != nil {
		return nil, err
	}

	if len(raw) == 0 {
		data := newBaselineData(0, time.Time{})
		b.cache[dataFile] = newJSONCacheEntry(data, stat)
		return cloneTrafficData(data), nil
	}

	var data TrafficData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Records == nil {
		data.Records = []TrafficRecord{}
	}

	b.cache[dataFile] = newJSONCacheEntry(&data, stat)
	return cloneTrafficData(&data), nil
}

func (b *jsonBackend) saveDataLocked(dataFile string, data *TrafficData) error {
	normalized := cloneTrafficData(data)
	if normalized == nil {
		normalized = newBaselineData(0, time.Time{})
	}
	if normalized.Records == nil {
		normalized.Records = []TrafficRecord{}
	}

	if err := ensureDataDir(dataFile); err != nil {
		return err
	}

	content, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}

	if err := writeDataAtomic(dataFile, content, 0644); err != nil {
		return err
	}

	stat, err := os.Stat(dataFile)
	if err != nil {
		delete(b.cache, dataFile)
		return nil
	}

	b.cache[dataFile] = newJSONCacheEntry(normalized, stat)
	return nil
}

func newJSONCacheEntry(data *TrafficData, stat os.FileInfo) jsonCacheEntry {
	return jsonCacheEntry{
		data:    cloneTrafficData(data),
		modTime: stat.ModTime(),
		size:    stat.Size(),
	}
}

func entryMatchesStat(entry jsonCacheEntry, stat os.FileInfo) bool {
	return entry.size == stat.Size() && entry.modTime.Equal(stat.ModTime())
}

func (b *jsonBackend) Validate(dataFile string) ValidationReport {
	report := newValidationReport("json", dataFile)

	info, err := os.Stat(dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			report.addCheck("data file", ValidationStatusInfo, "missing; backend will create it on first write")
			return report
		}

		report.addCheck("data file", ValidationStatusFail, err.Error())
		return report
	}

	data, err := readTrafficDataFile(dataFile)
	if err != nil {
		report.addCheck("data file", ValidationStatusFail, err.Error())
		return report
	}

	report.addCheck("data file", ValidationStatusPass, fmt.Sprintf("readable JSON snapshot (%d bytes)", info.Size()))
	report.addCheck("records", ValidationStatusPass, fmt.Sprintf("%d records loaded", len(data.Records)))
	report.addCheck("last measured time", ValidationStatusInfo, data.LastMeasuredTime.Format(time.RFC3339))
	return report
}
