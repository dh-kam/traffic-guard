package units

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	Terabyte = 1024 * 1024 * 1024 * 1024
	Gigabyte = 1024 * 1024 * 1024
	Megabyte = 1024 * 1024
)

func ParseVolume(volumeStr string) (uint64, error) {
	volumeStr = strings.ToUpper(strings.TrimSpace(volumeStr))

	var multiplier uint64
	var numStr string

	switch {
	case strings.HasSuffix(volumeStr, "T") || strings.HasSuffix(volumeStr, "TB"):
		multiplier = Terabyte
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "TB"), "T")
	case strings.HasSuffix(volumeStr, "G") || strings.HasSuffix(volumeStr, "GB"):
		multiplier = Gigabyte
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "GB"), "G")
	case strings.HasSuffix(volumeStr, "M") || strings.HasSuffix(volumeStr, "MB"):
		multiplier = Megabyte
		numStr = strings.TrimSuffix(strings.TrimSuffix(volumeStr, "MB"), "M")
	default:
		return 0, fmt.Errorf("invalid volume format (use T, TB, G, GB, M, MB): %s", volumeStr)
	}

	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number in volume: %w", err)
	}

	return uint64(num * float64(multiplier)), nil
}

func FormatVolume(bytes uint64) string {
	switch {
	case bytes >= Terabyte:
		return fmt.Sprintf("%.0fT", float64(bytes)/float64(Terabyte))
	case bytes >= Gigabyte:
		return fmt.Sprintf("%.0fG", float64(bytes)/float64(Gigabyte))
	case bytes >= Megabyte:
		return fmt.Sprintf("%.0fM", float64(bytes)/float64(Megabyte))
	default:
		return fmt.Sprintf("%d", bytes)
	}
}
