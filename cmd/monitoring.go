package cmd

import (
	"fmt"
	"log"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/units"
)

func parseThresholdVolume(cfg Config) (uint64, error) {
	if cfg.Volume == "" {
		return 0, nil
	}

	volumeBytes, err := units.ParseVolume(cfg.Volume)
	if err != nil {
		return 0, fmt.Errorf("invalid traffic volume %q: %w", cfg.Volume, err)
	}

	return volumeBytes, nil
}

func printThresholdConfiguration(cfg Config, volume uint64) {
	if cfg.Threshold > 0 && volume > 0 {
		log.Println(i18n.T("cmd.monitoring.threshold_enabled"))
		log.Printf(i18n.T("cmd.monitoring.threshold_info"), cfg.Threshold*100)
		log.Printf(i18n.T("cmd.monitoring.monthly_limit"), cfg.Volume)
		thresholdBytes := float64(volume) * cfg.Threshold
		log.Printf(i18n.T("cmd.monitoring.alert_trigger"),
			thresholdBytes/(1024*1024*1024),
			cfg.Threshold*100,
			float64(volume)/(1024*1024*1024))
	} else if cfg.Threshold > 0 {
		log.Printf(i18n.T("cmd.monitoring.threshold_no_volume"), cfg.Threshold*100)
	} else if volume > 0 {
		log.Printf(i18n.T("cmd.monitoring.volume_no_threshold"), cfg.Volume)
	}
}
