package daemon

import (
	"github.com/dh-kam/traffic-guard/internal/monitor"
	"github.com/dh-kam/traffic-guard/internal/storage"
	"time"
)

// TrafficMetricsReader reads network counters for one interface.
type TrafficMetricsReader interface {
	ReadTxBytes(iface string) (uint64, error)
}

// TrafficRepository stores and loads traffic records.
type TrafficRepository interface {
	LoadData(dataFile string) (*storage.TrafficData, error)
	SaveRecord(dataFile string, record storage.TrafficRecord, systemBytes uint64, measuredTime time.Time) error
	SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error
}

// ActionExecutor runs configured actions when thresholds are exceeded.
type ActionExecutor interface {
	ExecuteActions(dataFile, actionsDir, iface string, currentTxBytes uint64, threshold float64, volume uint64) error
}

type storageTrafficRepository struct{}

func (storageTrafficRepository) LoadData(dataFile string) (*storage.TrafficData, error) {
	return storage.LoadData(dataFile)
}

func (storageTrafficRepository) SaveRecord(dataFile string, record storage.TrafficRecord, systemBytes uint64, measuredTime time.Time) error {
	return storage.SaveRecord(dataFile, record, systemBytes, measuredTime)
}

func (storageTrafficRepository) SaveBaseline(dataFile string, systemBytes uint64, measuredTime time.Time) error {
	return storage.SaveBaseline(dataFile, systemBytes, measuredTime)
}

type monitorTrafficReader struct {
	reader monitor.InterfaceStatsReader
}

func (m monitorTrafficReader) ReadTxBytes(iface string) (uint64, error) {
	return m.reader.ReadInterfaceTxBytes(iface)
}

func newTrafficRepository() TrafficRepository {
	return &storageTrafficRepository{}
}

func newTrafficMetricsReader() TrafficMetricsReader {
	return monitorTrafficReader{
		reader: monitor.CurrentInterfaceStatsReader(),
	}
}

func newActionExecutor() ActionExecutor {
	return &shellActionExecutor{}
}
