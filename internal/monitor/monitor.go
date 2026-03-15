package monitor

import (
	"fmt"
	"os"
	"sync"
)

// TxBytesPathTemplate is the file path template for network interface statistics
const (
	TxBytesPathTemplate = "/sys/class/net/%s/statistics/tx_bytes"
)

// StatsReader is an interface for reading statistics from a file
type StatsReader interface {
	ReadTxBytes(path string) (uint64, error)
}

// FileStatsReader reads statistics from the actual file system
type FileStatsReader struct{}

func (f *FileStatsReader) ReadTxBytes(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}

	var bytes uint64
	_, err = fmt.Sscanf(string(data), "%d", &bytes)
	if err != nil {
		return 0, err
	}

	return bytes, nil
}

// InterfaceStatsReader abstracts reading tx_bytes from an interface name.
type InterfaceStatsReader interface {
	ReadInterfaceTxBytes(iface string) (uint64, error)
}

type interfaceStatsReader struct {
	statsReader StatsReader
}

func (r *interfaceStatsReader) ReadInterfaceTxBytes(iface string) (uint64, error) {
	path := GetTxBytesPath(iface)
	return r.statsReader.ReadTxBytes(path)
}

// NewInterfaceStatsReader creates an InterfaceStatsReader from a path-oriented reader.
func NewInterfaceStatsReader(reader StatsReader) InterfaceStatsReader {
	if reader == nil {
		return &interfaceStatsReader{statsReader: &FileStatsReader{}}
	}
	return &interfaceStatsReader{statsReader: reader}
}

// GetTxBytesPath returns the tx_bytes file path for a given interface
func GetTxBytesPath(iface string) string {
	return fmt.Sprintf(TxBytesPathTemplate, iface)
}

var (
	// statsReaderMu protects concurrent access to statsReader and interfaceStatsRead
	statsReaderMu sync.RWMutex
	// statsReader is the global stats reader (for testing)
	statsReader StatsReader = &FileStatsReader{}
	// interfaceStatsRead wraps statsReader for interface-specific reads
	interfaceStatsRead = NewInterfaceStatsReader(statsReader)
)

// SetStatsReader sets the global StatsReader. Use this for testing.
// This is safe to call concurrently with GetInterfaceBytesSent().
func SetStatsReader(reader StatsReader) {
	if reader == nil {
		reader = &FileStatsReader{}
	}

	statsReaderMu.Lock()
	defer statsReaderMu.Unlock()

	statsReader = reader
	interfaceStatsRead = &interfaceStatsReader{statsReader: reader}
}

// GetInterfaceBytesSent reads the bytes sent for the given interface using the global reader.
// This is thread-safe and can be called concurrently with SetStatsReader().
func GetInterfaceBytesSent(iface string) (uint64, error) {
	statsReaderMu.RLock()
	reader := interfaceStatsRead
	statsReaderMu.RUnlock()
	return reader.ReadInterfaceTxBytes(iface)
}

// CurrentInterfaceStatsReader returns the effective interface reader used by GetInterfaceBytesSent.
// This is thread-safe and returns a snapshot that remains valid even if the global reader changes.
func CurrentInterfaceStatsReader() InterfaceStatsReader {
	statsReaderMu.RLock()
	reader := interfaceStatsRead
	statsReaderMu.RUnlock()
	return reader
}
