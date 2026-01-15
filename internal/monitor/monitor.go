package monitor

import (
	"fmt"
	"os"
)

func GetInterfaceBytesSent(iface string) (uint64, error) {
	path := fmt.Sprintf("/sys/class/net/%s/statistics/tx_bytes", iface)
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
