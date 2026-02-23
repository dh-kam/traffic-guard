package cmd

import (
	"log"
	"time"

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
			log.Fatalf("Invalid duration: %v", err)
		}

		interval, err := time.ParseDuration(intervalStr)
		if err != nil {
			log.Fatalf("Invalid interval: %v", err)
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

		if err := recorder.RecordTraffic(config); err != nil {
			log.Fatalf("Recording failed: %v", err)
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
