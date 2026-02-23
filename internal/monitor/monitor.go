package monitor

import (
	"fmt"
	"os"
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

// GetTxBytesPath returns the tx_bytes file path for a given interface
func GetTxBytesPath(iface string) string {
	return fmt.Sprintf(TxBytesPathTemplate, iface)
}

// global StatsReader (can be replaced in tests)
var statsReader StatsReader = &FileStatsReader{}

// SetStatsReader sets the global StatsReader. Use this for testing.
func SetStatsReader(reader StatsReader) {
	statsReader = reader
}

// GetInterfaceBytesSent reads the bytes sent for the given interface using the global reader.
func GetInterfaceBytesSent(iface string) (uint64, error) {
	path := GetTxBytesPath(iface)
	return statsReader.ReadTxBytes(path)
}
