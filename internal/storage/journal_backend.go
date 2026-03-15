package storage

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

type journalBackend struct {
	mu                sync.Mutex
	cache             map[string]journalCacheEntry
	snapshotThreshold int
}

var _ Backend = (*journalBackend)(nil)
var _ ArtifactPathsProvider = (*journalBackend)(nil)
var _ ArtifactCleanup = (*journalBackend)(nil)

type journalCacheEntry struct {
	data           *TrafficData
	snapshotStamp  fileStamp
	journalStamp   fileStamp
	journalEntries int
}

type journalRecordEntry struct {
	Record       TrafficRecord `json:"record"`
	SystemBytes  uint64        `json:"system_bytes"`
	MeasuredTime time.Time     `json:"measured_time"`
}

type fileStamp struct {
	exists  bool
	modTime time.Time
	size    int64
}

func init() {
	RegisterBackend("journal", "Snapshot file plus append-only sidecar journal", func() Backend {
		options := CurrentBackendOptions()
		return &journalBackend{
			cache:             make(map[string]journalCacheEntry),
			snapshotThreshold: options.JournalSnapshotThreshold,
		}
	})
}

func (b *journalBackend) LoadData(dataFile string) (*TrafficData, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.loadDataLocked(dataFile)
}

func (b *journalBackend) SaveRecord(dataFile string, record TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, cacheEntry, err := b.loadDataWithCacheLocked(dataFile)
	if err != nil {
		return err
	}

	appendRecordAndCompact(data, record, systemBytes, measuredTime)

	journalPath := journalFilePath(dataFile)
	if err := ensureDataDir(journalPath); err != nil {
		return err
	}

	entry := journalRecordEntry{
		Record:       record,
		SystemBytes:  systemBytes,
		MeasuredTime: measuredTime,
	}
	if err := appendJournalEntry(journalPath, entry); err != nil {
		return err
	}

	journalStamp, err := readFileStamp(journalPath)
	if err != nil {
		return err
	}

	cacheEntry.data = cloneTrafficData(data)
	cacheEntry.journalStamp = journalStamp
	cacheEntry.journalEntries++

	if cacheEntry.journalEntries >= b.snapshotThreshold {
		if err := b.writeSnapshotLocked(dataFile, data); err != nil {
			return err
		}
		return nil
	}

	b.cache[dataFile] = cacheEntry
	return nil
}

func (b *journalBackend) SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.writeSnapshotLocked(dataFile, newBaselineData(systemBytes, measuredTime))
}

func (b *journalBackend) SaveData(dataFile string, data *TrafficData) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.writeSnapshotLocked(dataFile, data)
}

func (b *journalBackend) loadDataLocked(dataFile string) (*TrafficData, error) {
	data, _, err := b.loadDataWithCacheLocked(dataFile)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (b *journalBackend) loadDataWithCacheLocked(dataFile string) (*TrafficData, journalCacheEntry, error) {
	snapshotStamp, err := readFileStamp(dataFile)
	if err != nil {
		return nil, journalCacheEntry{}, err
	}

	journalPath := journalFilePath(dataFile)
	journalStamp, err := readFileStamp(journalPath)
	if err != nil {
		return nil, journalCacheEntry{}, err
	}

	if entry, ok := b.cache[dataFile]; ok &&
		stampsEqual(entry.snapshotStamp, snapshotStamp) &&
		stampsEqual(entry.journalStamp, journalStamp) {
		return cloneTrafficData(entry.data), entry, nil
	}

	data := newBaselineData(0, time.Time{})
	if snapshotStamp.exists {
		snapshotData, err := readTrafficDataFile(dataFile)
		if err != nil {
			return nil, journalCacheEntry{}, err
		}
		data = snapshotData
	}

	journalEntries := 0
	if journalStamp.exists {
		journalEntries, err = replayJournalFile(journalPath, data)
		if err != nil {
			return nil, journalCacheEntry{}, err
		}
	}

	entry := journalCacheEntry{
		data:           cloneTrafficData(data),
		snapshotStamp:  snapshotStamp,
		journalStamp:   journalStamp,
		journalEntries: journalEntries,
	}
	b.cache[dataFile] = entry
	return cloneTrafficData(data), entry, nil
}

func (b *journalBackend) writeSnapshotLocked(dataFile string, data *TrafficData) error {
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

	journalPath := journalFilePath(dataFile)
	if err := os.Remove(journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	snapshotStamp, err := readFileStamp(dataFile)
	if err != nil {
		return err
	}

	b.cache[dataFile] = journalCacheEntry{
		data:           cloneTrafficData(normalized),
		snapshotStamp:  snapshotStamp,
		journalStamp:   fileStamp{},
		journalEntries: 0,
	}
	return nil
}

func journalFilePath(dataFile string) string {
	return dataFile + ".journal"
}

func appendJournalEntry(path string, entry journalRecordEntry) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := json.NewEncoder(f).Encode(entry); err != nil {
		return err
	}

	return f.Sync()
}

func replayJournalFile(path string, data *TrafficData) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var count int
	for scanner.Scan() {
		var entry journalRecordEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return 0, err
		}
		appendRecordAndCompact(data, entry.Record, entry.SystemBytes, entry.MeasuredTime)
		count++
	}

	if err := scanner.Err(); err != nil {
		return 0, err
	}

	return count, nil
}

func readTrafficDataFile(path string) (*TrafficData, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	if len(raw) == 0 {
		return newBaselineData(0, time.Time{}), nil
	}

	var data TrafficData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Records == nil {
		data.Records = []TrafficRecord{}
	}

	return &data, nil
}

func readFileStamp(path string) (fileStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fileStamp{}, nil
		}
		return fileStamp{}, err
	}

	return fileStamp{
		exists:  true,
		modTime: info.ModTime(),
		size:    info.Size(),
	}, nil
}

func stampsEqual(a, b fileStamp) bool {
	return a.exists == b.exists && a.size == b.size && a.modTime.Equal(b.modTime)
}

func (b *journalBackend) Validate(dataFile string) ValidationReport {
	report := newValidationReport("journal", dataFile)
	report.addCheck("snapshot threshold", ValidationStatusInfo, fmt.Sprintf("%d writes", b.snapshotThreshold))

	snapshotStamp, err := readFileStamp(dataFile)
	if err != nil {
		report.addCheck("snapshot file", ValidationStatusFail, err.Error())
		return report
	}

	data := newBaselineData(0, time.Time{})
	if snapshotStamp.exists {
		snapshotData, err := readTrafficDataFile(dataFile)
		if err != nil {
			report.addCheck("snapshot file", ValidationStatusFail, err.Error())
			return report
		}

		data = snapshotData
		report.addCheck("snapshot file", ValidationStatusPass, fmt.Sprintf("readable snapshot (%d bytes, %d records)", snapshotStamp.size, len(data.Records)))
	} else {
		report.addCheck("snapshot file", ValidationStatusInfo, "missing; backend can start from empty state")
	}

	journalPath := journalFilePath(dataFile)
	journalStamp, err := readFileStamp(journalPath)
	if err != nil {
		report.addCheck("journal file", ValidationStatusFail, err.Error())
		return report
	}

	if journalStamp.exists {
		journalEntries, err := replayJournalFile(journalPath, data)
		if err != nil {
			report.addCheck("journal file", ValidationStatusFail, err.Error())
			return report
		}

		report.addCheck("journal file", ValidationStatusPass, fmt.Sprintf("replayed %d entries (%d bytes)", journalEntries, journalStamp.size))
	} else {
		report.addCheck("journal file", ValidationStatusInfo, "missing; no pending journal entries")
	}

	report.addCheck("merged records", ValidationStatusPass, fmt.Sprintf("%d records available after replay", len(data.Records)))
	return report
}

func (b *journalBackend) ArtifactPaths(dataFile string) []string {
	return []string{dataFile, journalFilePath(dataFile)}
}

func (b *journalBackend) CleanupArtifacts(dataFile string) error {
	if err := os.Remove(journalFilePath(dataFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
