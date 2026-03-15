package cmd

import (
	"time"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/recorder"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var recordCmd = &cobra.Command{
	Use:   "record",
	Short: "Record traffic data for testing",
	Run: func(cmd *cobra.Command, args []string) {
		output, _ := cmd.Flags().GetString("output")
		durationStr, _ := cmd.Flags().GetString("duration")
		intervalStr, _ := cmd.Flags().GetString("interval")
		timeMult, _ := cmd.Flags().GetFloat64("time-multiplier")
		dataMult, _ := cmd.Flags().GetFloat64("data-multiplier")

		duration, err := time.ParseDuration(durationStr)
		if err != nil {
			fatalf(i18n.T("cmd.record.invalid_duration"), err)
		}

		interval, err := time.ParseDuration(intervalStr)
		if err != nil {
			fatalf(i18n.T("cmd.record.invalid_interval"), err)
		}

		// Use viper to get global flags/config
		iface := viper.GetString("interface")

		config := recorder.RecordConfig{
			OutputFile:     output,
			Duration:       duration,
			Interval:       interval,
			TimeMultiplier: timeMult,
			DataMultiplier: dataMult,
			Interface:      iface,
		}

		if err := recordTraffic(config); err != nil {
			fatalf(i18n.T("cmd.record.recording_failed"), err)
		}
	},
}

func init() {
	rootCmd.AddCommand(recordCmd)

	recordCmd.Flags().StringP("output", "o", "traffic_record.json", "output file for recorded data")
	recordCmd.Flags().StringP("duration", "d", "5m", "recording duration")
	recordCmd.Flags().String("interval", "10s", "recording interval")
	recordCmd.Flags().Float64P("time-multiplier", "x", 1.0, "time multiplier for logical time")
	recordCmd.Flags().Float64("data-multiplier", 1.0, "data multiplier for traffic volume")
}
