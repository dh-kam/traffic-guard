package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/monitor"
	"github.com/dh-kam/traffic-guard/internal/storage"
)

type sequenceStatsReader struct {
	mu     sync.Mutex
	values []uint64
	index  int
	lastIf string
}

func (s *sequenceStatsReader) ReadTxBytes(iface string) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.lastIf = iface

	if len(s.values) == 0 {
		return 0, fmt.Errorf("no values configured for %s", iface)
	}
	if s.index >= len(s.values) {
		return s.values[len(s.values)-1], nil
	}

	value := s.values[s.index]
	s.index++
	return value, nil
}

type fakeActionExecutor struct {
	mu      sync.Mutex
	calls   int
	payload []uint64
}

func (f *fakeActionExecutor) ExecuteActions(dataFile, actionsDir, iface string, currentTxBytes uint64, threshold float64, volume uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++
	f.payload = append(f.payload, currentTxBytes)
	return nil
}

func (f *fakeActionExecutor) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type stubRepository struct {
	data            *storage.TrafficData
	loadErr         error
	saveRecordErr   error
	saveBaselineErr error
	saveRecordCalls int
	saveBaseCalls   int
}

func (s *stubRepository) LoadData(string) (*storage.TrafficData, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	if s.data == nil {
		return &storage.TrafficData{Records: []storage.TrafficRecord{}}, nil
	}
	cloned := *s.data
	cloned.Records = append([]storage.TrafficRecord(nil), s.data.Records...)
	return &cloned, nil
}

func (s *stubRepository) SaveRecord(string, storage.TrafficRecord, uint64, time.Time) error {
	s.saveRecordCalls++
	return s.saveRecordErr
}

func (s *stubRepository) SaveBaseline(string, uint64, time.Time) error {
	s.saveBaseCalls++
	return s.saveBaselineErr
}

type errorStatsReader struct {
	err error
}

func (e errorStatsReader) ReadTxBytes(string) (uint64, error) {
	return 0, e.err
}

type fixedStatsReader struct {
	value    uint64
	lastPath string
}

func (f *fixedStatsReader) ReadTxBytes(path string) (uint64, error) {
	f.lastPath = path
	return f.value, nil
}

func TestMonthlyActionReset(t *testing.T) {
	tmpDir := t.TempDir()
	dataFile := filepath.Join(tmpDir, "traffic.json")

	volume := uint64(1) // MB
	threshold := 0.5

	executor := &fakeActionExecutor{}
	d, err := NewWithDependencies(
		"eth0",
		"1s",
		dataFile,
		filepath.Join(tmpDir, "actions.d"),
		threshold,
		fmt.Sprintf("%dM", volume),
		nil,
		nil,
		executor,
	)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}
	d.actionsExecuted = true // Simulate already executed
	d.lastActionMonth = time.Month(time.Now().Month() - 1)
	if d.lastActionMonth == 0 {
		d.lastActionMonth = 12 // Handle January case
	}

	record := storage.TrafficRecord{
		StartTime: time.Now(),
		EndTime:   time.Now(),
		BytesSent: 700000, // 700000 > 0.5 * 1MB
		Interface: "eth0",
	}
	if err := storage.SaveRecord(dataFile, record, 1000, time.Now()); err != nil {
		t.Fatalf("failed to save seed record: %v", err)
	}

	if err := d.checkThreshold(); err != nil {
		t.Fatalf("checkThreshold failed: %v", err)
	}

	if !d.actionsExecuted {
		t.Error("actionsExecuted should be true after re-execution")
	}
	if d.lastActionMonth != time.Now().Month() {
		t.Errorf("lastActionMonth should be updated to %s, got %s", time.Now().Month(), d.lastActionMonth)
	}
	if executor.Calls() != 1 {
		t.Fatalf("action executor should be called once, got %d", executor.Calls())
	}
}

func TestNewWithDependenciesRejectsInvalidInterval(t *testing.T) {
	if _, err := NewWithDependencies("eth0", "invalid", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", nil, nil, nil); err == nil {
		t.Fatal("expected error for invalid interval")
	}
}

func TestNewWithDependenciesRejectsInvalidVolume(t *testing.T) {
	if _, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "bad", nil, nil, nil); err == nil {
		t.Fatal("expected error for invalid volume")
	}
}

func TestNoResetSameMonth(t *testing.T) {
	tmpDir := t.TempDir()
	dataFile := filepath.Join(tmpDir, "traffic.json")

	volume := uint64(1) // MB
	threshold := 0.5

	executor := &fakeActionExecutor{}
	d, err := NewWithDependencies(
		"eth0",
		"1s",
		dataFile,
		filepath.Join(tmpDir, "actions.d"),
		threshold,
		fmt.Sprintf("%dM", volume),
		nil,
		nil,
		executor,
	)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}
	d.actionsExecuted = true // Already executed
	d.lastActionMonth = time.Now().Month()

	record := storage.TrafficRecord{
		StartTime: time.Now(),
		EndTime:   time.Now(),
		BytesSent: 700000, // 700000 > 0.5 * 1MB
		Interface: "eth0",
	}
	if err := storage.SaveRecord(dataFile, record, 1000, time.Now()); err != nil {
		t.Fatalf("failed to save seed record: %v", err)
	}

	if err := d.checkThreshold(); err != nil {
		t.Fatalf("checkThreshold failed: %v", err)
	}
	if executor.Calls() != 0 {
		t.Fatalf("action executor should not be called, got %d", executor.Calls())
	}
}

func TestRecordTrafficInvokesUpdateNotifier(t *testing.T) {
	reader := &sequenceStatsReader{values: []uint64{1000, 1250}}
	dataFile := filepath.Join(t.TempDir(), "traffic.json")

	d, err := NewWithDependencies("eth0", "1s", dataFile, filepath.Join(t.TempDir(), "actions.d"), 0, "", reader, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	var notified atomic.Int32
	d.SetUpdateNotifier(func() {
		notified.Add(1)
	})

	if err := d.recordTraffic(); err != nil {
		t.Fatalf("first recordTraffic failed: %v", err)
	}
	if notified.Load() != 0 {
		t.Fatalf("notifier should not run on baseline initialization")
	}

	if err := d.recordTraffic(); err != nil {
		t.Fatalf("second recordTraffic failed: %v", err)
	}
	if notified.Load() != 1 {
		t.Fatalf("notifier called %d times, want 1", notified.Load())
	}

	data, err := storage.LoadData(dataFile)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(data.Records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(data.Records))
	}
	if data.Records[0].BytesSent != 250 {
		t.Fatalf("BytesSent = %d, want 250", data.Records[0].BytesSent)
	}
}

func TestRecordTrafficReturnsReaderError(t *testing.T) {
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", errorStatsReader{err: errors.New("reader failed")}, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.recordTraffic(); err == nil {
		t.Fatal("expected recordTraffic to fail when reader fails")
	}
}

func TestRecordTrafficReturnsLoadError(t *testing.T) {
	repo := &stubRepository{loadErr: errors.New("load failed")}
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", &sequenceStatsReader{values: []uint64{100}}, repo, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.recordTraffic(); err == nil {
		t.Fatal("expected recordTraffic to fail when repository load fails")
	}
}

func TestRecordTrafficReturnsBaselineSaveError(t *testing.T) {
	repo := &stubRepository{
		data:            &storage.TrafficData{Records: []storage.TrafficRecord{}},
		saveBaselineErr: errors.New("baseline failed"),
	}
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", &sequenceStatsReader{values: []uint64{100}}, repo, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.recordTraffic(); err == nil {
		t.Fatal("expected recordTraffic to fail when baseline save fails")
	}
	if repo.saveBaseCalls != 1 {
		t.Fatalf("SaveBaseline calls = %d, want 1", repo.saveBaseCalls)
	}
}

func TestRecordTrafficReturnsSaveRecordError(t *testing.T) {
	now := time.Now()
	repo := &stubRepository{
		data: &storage.TrafficData{
			LastSystemBytes:  100,
			LastMeasuredTime: now.Add(-time.Minute),
		},
		saveRecordErr: errors.New("save record failed"),
	}
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", &sequenceStatsReader{values: []uint64{150}}, repo, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.recordTraffic(); err == nil {
		t.Fatal("expected recordTraffic to fail when record save fails")
	}
	if repo.saveRecordCalls != 1 {
		t.Fatalf("SaveRecord calls = %d, want 1", repo.saveRecordCalls)
	}
}

func TestNewReturnsDaemonInstanceForValidInputs(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	d := New("eth0", "1s", dataFile, filepath.Join(t.TempDir(), "actions.d"), 0, "")
	if d == nil {
		t.Fatal("New returned nil")
	}

	if d.GetVolume() != 0 {
		t.Fatalf("GetVolume() = %d, want 0", d.GetVolume())
	}
}

func TestCheckThresholdSkipsWhenDisabled(t *testing.T) {
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.checkThreshold(); err != nil {
		t.Fatalf("checkThreshold returned error: %v", err)
	}
}

func TestCheckThresholdReturnsRepositoryError(t *testing.T) {
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0.5, "1M", nil, &stubRepository{loadErr: errors.New("load failed")}, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	if err := d.checkThreshold(); err == nil {
		t.Fatal("expected checkThreshold to fail on repository load error")
	}
}

func TestGetVolumeReturnsParsedValue(t *testing.T) {
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0, "5M", nil, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}
	if d.GetVolume() != 5*1024*1024 {
		t.Fatalf("GetVolume() = %d, want %d", d.GetVolume(), 5*1024*1024)
	}
}

func TestRunStopsOnTerminationSignal(t *testing.T) {
	reader := &sequenceStatsReader{values: []uint64{100, 150, 200}}
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	d, err := NewWithDependencies("eth0", "10ms", dataFile, filepath.Join(t.TempDir(), "actions.d"), 0, "", reader, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	done := make(chan struct{})
	go func() {
		d.Run()
		close(done)
	}()

	time.Sleep(20 * time.Millisecond)

	proc, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatalf("failed to find process: %v", err)
	}
	_ = proc.Signal(syscall.SIGINT)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit after SIGINT")
	}
}

func TestCheckThresholdUsingDataSkipsWhenNoData(t *testing.T) {
	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0.5, "4M", nil, nil, nil)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}
	if err := d.checkThresholdUsingData(nil, storage.TrafficRecord{Interface: "eth0"}, 10); err != nil {
		t.Fatalf("checkThresholdUsingData(nil...) returned error: %v", err)
	}
}

func TestCheckThresholdUsingDataResetsActionStateOnMonthChange(t *testing.T) {
	executor := &fakeActionExecutor{}
	prevMonth := time.Now().Month() - 1
	if prevMonth < 1 {
		prevMonth = time.December
	}

	d, err := NewWithDependencies("eth0", "1s", filepath.Join(t.TempDir(), "traffic.json"), filepath.Join(t.TempDir(), "actions.d"), 0.2, "1M", nil, nil, executor)
	if err != nil {
		t.Fatalf("NewWithDependencies failed: %v", err)
	}

	now := time.Now()
	record := storage.TrafficRecord{
		Interface: "eth0",
		BytesSent: 250000,
		EndTime:   now,
	}
	trafficData := &storage.TrafficData{
		Records: []storage.TrafficRecord{
			{
				Interface: "eth0",
				BytesSent: 250000,
				EndTime:   now,
			},
		},
	}
	d.actionsExecuted = true
	d.lastActionMonth = prevMonth

	if err := d.checkThresholdUsingData(trafficData, record, 1); err != nil {
		t.Fatalf("checkThresholdUsingData failed: %v", err)
	}
	if executor.Calls() != 1 {
		t.Fatalf("executor called %d times, want 1", executor.Calls())
	}
	if d.lastActionMonth != now.Month() {
		t.Fatalf("lastActionMonth = %s, want %s", d.lastActionMonth, now.Month())
	}
}

func TestGetDependencyFallbacksReturnConcreteDefaults(t *testing.T) {
	d := &Daemon{}

	if _, ok := d.getRepository().(*storageTrafficRepository); !ok {
		t.Fatalf("getRepository returned %T, want *storageTrafficRepository", d.getRepository())
	}
	if _, ok := d.getTrafficReader().(monitorTrafficReader); !ok {
		t.Fatalf("getTrafficReader returned %T, want monitorTrafficReader", d.getTrafficReader())
	}
	if _, ok := d.getActionExecutor().(*shellActionExecutor); !ok {
		t.Fatalf("getActionExecutor returned %T, want *shellActionExecutor", d.getActionExecutor())
	}
}

func TestMonitorTrafficReaderUsesConfiguredMonitorReader(t *testing.T) {
	reader := &fixedStatsReader{value: 123}
	monitor.SetStatsReader(reader)
	t.Cleanup(func() {
		monitor.SetStatsReader(nil)
	})

	value, err := newTrafficMetricsReader().ReadTxBytes("eth-test")
	if err != nil {
		t.Fatalf("ReadTxBytes failed: %v", err)
	}
	if value != 123 {
		t.Fatalf("ReadTxBytes = %d, want 123", value)
	}
	if got := reader.lastPath; got != monitor.GetTxBytesPath("eth-test") {
		t.Fatalf("reader path = %q, want %q", got, monitor.GetTxBytesPath("eth-test"))
	}
}
