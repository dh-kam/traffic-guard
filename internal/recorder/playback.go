package recorder

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// PlaybackStatsReader plays back recorded data
type PlaybackStatsReader struct {
	mu          sync.RWMutex
	data        *RecordData
	currentTime time.Time
	entries     []RecordEntry
	index       int
}

// NewPlaybackStatsReader creates a PlaybackStatsReader from a record file
func NewPlaybackStatsReader(recordFile string) (*PlaybackStatsReader, error) {
	data, err := LoadRecordData(recordFile)
	if err != nil {
		return nil, err
	}

	if len(data.Entries) == 0 {
		return nil, fmt.Errorf("no entries in record file")
	}

	return &PlaybackStatsReader{
		data:        data,
		currentTime: data.Entries[0].LogicalTime,
		entries:     data.Entries,
		index:       0,
	}, nil
}

// ReadTxBytes returns the tx_bytes value for the current time
func (p *PlaybackStatsReader) ReadTxBytes(path string) (uint64, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.index >= len(p.entries) {
		// Return last value
		return p.entries[len(p.entries)-1].TxBytes, nil
	}

	return p.entries[p.index].TxBytes, nil
}

// AdvanceTime advances the time and moves to the appropriate entry
func (p *PlaybackStatsReader) AdvanceTime(duration time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.currentTime = p.currentTime.Add(duration)

	// Find entry matching current time
	for i := p.index; i < len(p.entries); i++ {
		if p.entries[i].LogicalTime.After(p.currentTime) {
			break
		}
		p.index = i
	}
}

// SetTime jumps to a specific time
func (p *PlaybackStatsReader) SetTime(t time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.currentTime = t

	// Find entry closest to the time
	for i := 0; i < len(p.entries); i++ {
		if p.entries[i].LogicalTime.After(t) {
			if i > 0 {
				p.index = i - 1
			}
			return
		}
		p.index = i
	}
}

// GetCurrentEntry returns the current entry
func (p *PlaybackStatsReader) GetCurrentEntry() RecordEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.index >= len(p.entries) {
		return p.entries[len(p.entries)-1]
	}
	return p.entries[p.index]
}

// GetStats returns playback statistics
func (p *PlaybackStatsReader) GetStats() map[string]interface{} {
	p.mu.RLock()
	defer p.mu.RUnlock()

	stats := map[string]interface{}{
		"total_entries":   len(p.entries),
		"current_index":   p.index,
		"current_time":    p.currentTime,
		"start_time":      p.data.StartTime,
		"end_time":        p.data.EndTime,
		"time_multiplier": p.data.TimeMultiplier,
		"data_multiplier": p.data.DataMultiplier,
		"interface":       p.data.Interface,
		"total_duration":  p.data.TotalDuration,
	}

	if p.index < len(p.entries) {
		stats["current_tx_bytes"] = p.entries[p.index].TxBytes
	}

	return stats
}

// LoadRecordData loads a record file
func LoadRecordData(filename string) (*RecordData, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read record file: %w", err)
	}

	var recordData RecordData
	if err := json.Unmarshal(data, &recordData); err != nil {
		return nil, fmt.Errorf("failed to parse record file: %w", err)
	}

	return &recordData, nil
}

// SimulateTrafficWithRecord simulates traffic using recorded data
func SimulateTrafficWithRecord(recordFile string, callback func(entry RecordEntry) error) error {
	playback, err := NewPlaybackStatsReader(recordFile)
	if err != nil {
		return err
	}

	for i, entry := range playback.entries {
		playback.index = i
		playback.currentTime = entry.LogicalTime

		if err := callback(entry); err != nil {
			return fmt.Errorf("callback failed at entry %d: %w", i, err)
		}
	}

	return nil
}
