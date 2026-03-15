package daemon

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/dh-kam/traffic-guard/internal/units"
)

type Daemon struct {
	networkIface    string
	checkInterval   time.Duration
	dataFile        string
	actionsDir      string
	threshold       float64
	volume          uint64
	statsReader     TrafficMetricsReader
	repository      TrafficRepository
	actionExecutor  ActionExecutor
	actionsExecuted bool
	lastActionMonth time.Month
	updateNotifier  func()
}

func New(iface, interval, dataFile, actionsDir string, threshold float64, volumeStr string) *Daemon {
	d, err := NewWithDependencies(iface, interval, dataFile, actionsDir, threshold, volumeStr, nil, nil, nil)
	if err != nil {
		log.Fatalf("%v", err)
	}
	return d
}

func NewWithDependencies(iface, interval, dataFile, actionsDir string, threshold float64, volumeStr string, reader TrafficMetricsReader, repository TrafficRepository, actionExecutor ActionExecutor) (*Daemon, error) {
	duration, err := time.ParseDuration(interval)
	if err != nil {
		return nil, fmt.Errorf("invalid interval format: %w", err)
	}

	var volume uint64
	if volumeStr != "" {
		volume, err = units.ParseVolume(volumeStr)
		if err != nil {
			return nil, fmt.Errorf("invalid volume format: %w", err)
		}
	}

	if reader == nil {
		reader = newTrafficMetricsReader()
	}
	if repository == nil {
		repository = newTrafficRepository()
	}
	if actionExecutor == nil {
		actionExecutor = newActionExecutor()
	}

	return &Daemon{
		networkIface:    iface,
		checkInterval:   duration,
		dataFile:        dataFile,
		actionsDir:      actionsDir,
		threshold:       threshold,
		volume:          volume,
		statsReader:     reader,
		repository:      repository,
		actionExecutor:  actionExecutor,
		actionsExecuted: false,
	}, nil
}

func (d *Daemon) GetVolume() uint64 {
	return d.volume
}

func (d *Daemon) SetUpdateNotifier(notify func()) {
	d.updateNotifier = notify
}

func (d *Daemon) Run() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	ticker := time.NewTicker(d.checkInterval)
	defer ticker.Stop()

	if err := d.recordTraffic(); err != nil {
		log.Printf("Error recording traffic: %v", err)
	}

	for {
		select {
		case <-ticker.C:
			if err := d.recordTraffic(); err != nil {
				log.Printf("Error recording traffic: %v", err)
			}
		case sig := <-sigChan:
			log.Printf("Received signal %v, shutting down...", sig)
			return
		}
	}
}

func (d *Daemon) recordTraffic() error {
	endTime := time.Now()

	currentSystemBytes, err := d.getTrafficReader().ReadTxBytes(d.networkIface)
	if err != nil {
		return fmt.Errorf("failed to get bytes sent: %w", err)
	}

	data, err := d.getRepository().LoadData(d.dataFile)
	if err != nil {
		return fmt.Errorf("failed to load data: %w", err)
	}

	if data.LastSystemBytes == 0 {
		log.Printf("[%s] First measurement: initializing baseline (tx_bytes: %d)", d.networkIface, currentSystemBytes)
		return d.getRepository().SaveBaseline(d.dataFile, currentSystemBytes, endTime)
	}

	var delta uint64
	startTime := data.LastMeasuredTime

	if currentSystemBytes >= data.LastSystemBytes {
		delta = currentSystemBytes - data.LastSystemBytes
	} else {
		log.Printf("[%s] Counter reset detected, using current value as delta", d.networkIface)
		delta = currentSystemBytes
	}

	record := storage.TrafficRecord{
		StartTime: startTime,
		EndTime:   endTime,
		BytesSent: delta,
		Interface: d.networkIface,
	}

	if err := d.getRepository().SaveRecord(d.dataFile, record, currentSystemBytes, endTime); err != nil {
		return fmt.Errorf("failed to save record: %w", err)
	}

	log.Printf("[%s] Recorded: %d bytes from %s to %s (%.2f MB, Total system: %d bytes)",
		d.networkIface,
		delta,
		record.StartTime.Format("2006-01-02 15:04:05"),
		record.EndTime.Format("2006-01-02 15:04:05"),
		float64(delta)/(1024*1024),
		currentSystemBytes)

	if d.updateNotifier != nil {
		d.updateNotifier()
	}

	if err := d.checkThresholdUsingData(data, record, delta); err != nil {
		// Action execution failure should be propagated
		return fmt.Errorf("threshold check failed: %w", err)
	}

	return nil
}

func (d *Daemon) checkThreshold() error {
	if d.threshold == 0 || d.volume == 0 {
		return nil
	}

	data, err := d.getRepository().LoadData(d.dataFile)
	if err != nil {
		return err
	}

	now := time.Now()
	monthStart := firstDayOfCurrentMonth(now)
	monthBytes := storage.SumBytesForInterfaceSince(data.Records, d.networkIface, monthStart)
	return d.checkThresholdFromBytes(now, monthBytes)
}

func (d *Daemon) checkThresholdUsingData(data *storage.TrafficData, record storage.TrafficRecord, delta uint64) error {
	if d.threshold == 0 || d.volume == 0 {
		return nil
	}

	if data == nil {
		return nil
	}

	now := time.Now()
	monthStart := firstDayOfCurrentMonth(now)

	monthBytes := storage.SumBytesForInterfaceSince(data.Records, d.networkIface, monthStart)
	if record.Interface == d.networkIface && storage.RecordEndsOnOrAfter(record, monthStart) {
		monthBytes += delta
	}

	return d.checkThresholdFromBytes(now, monthBytes)
}

func (d *Daemon) checkThresholdFromBytes(now time.Time, monthBytes uint64) error {
	if d.threshold == 0 || d.volume == 0 {
		return nil
	}

	currentRatio := float64(monthBytes) / float64(d.volume)

	log.Printf("Traffic check: %.2f%% of limit (%.2f GB / %.2f GB)",
		currentRatio*100,
		float64(monthBytes)/(1024*1024*1024),
		float64(d.volume)/(1024*1024*1024))

	currentMonth := now.Month()
	// Reset actionsExecuted if month has changed since last action
	if d.actionsExecuted && d.lastActionMonth != currentMonth {
		d.actionsExecuted = false
		log.Printf("Month changed (%s -> %s), resetting action execution flag", d.lastActionMonth, currentMonth)
	}

	// Execute actions if threshold exceeded
	if currentRatio >= d.threshold {
		log.Printf("⚠️  THRESHOLD EXCEEDED: %.2f%% >= %.2f%%", currentRatio*100, d.threshold*100)

		// Execute actions only once
		if !d.actionsExecuted {
			if err := d.executeActions(monthBytes); err != nil {
				return fmt.Errorf("failed to execute actions: %w", err)
			}
			d.actionsExecuted = true
			d.lastActionMonth = currentMonth
			log.Printf("✓ Actions executed. Will not execute again until program restart or next month.")
		} else {
			log.Printf("Actions already executed, skipping.")
		}
	}

	return nil
}

func firstDayOfCurrentMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

func (d *Daemon) getRepository() TrafficRepository {
	if d.repository == nil {
		return newTrafficRepository()
	}
	return d.repository
}

func (d *Daemon) getTrafficReader() TrafficMetricsReader {
	if d.statsReader == nil {
		return newTrafficMetricsReader()
	}
	return d.statsReader
}

func (d *Daemon) getActionExecutor() ActionExecutor {
	if d.actionExecutor == nil {
		return newActionExecutor()
	}
	return d.actionExecutor
}

func (d *Daemon) executeActions(currentTxBytes uint64) error {
	return d.getActionExecutor().ExecuteActions(d.dataFile, d.actionsDir, d.networkIface, currentTxBytes, d.threshold, d.volume)
}
