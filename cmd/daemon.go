package cmd

import (
	"log"
	"os"

	"github.com/dh-kam/traffic-guard/internal/daemon"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Start traffic monitoring daemon",
	Long:  `Start the background daemon that monitors network traffic every minute.`,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := GetConfig()
		log.Println("Starting traffic-guard daemon...")
		log.Printf("Monitoring interface: %s", cfg.NetworkInterface)
		log.Printf("Check interval: %s", cfg.CheckInterval)

		// Parse volume and log threshold configuration
		var volume uint64
		if cfg.Volume != "" {
			d := daemon.New(cfg.NetworkInterface, cfg.CheckInterval, cfg.DataFile, cfg.ActionsDir, cfg.Threshold, cfg.Volume)
			volume = d.GetVolume()
		}

		// Log threshold and volume if configured
		if cfg.Threshold > 0 && volume > 0 {
			log.Printf("Threshold monitoring enabled:")
			log.Printf("  - Threshold: %.0f%% of monthly limit", cfg.Threshold*100)
			log.Printf("  - Monthly volume limit: %s", cfg.Volume)
			thresholdBytes := float64(volume) * cfg.Threshold
			log.Printf("  - Alert triggers at: %.2f GB (%.0f%% of %.2f GB)",
				thresholdBytes/(1024*1024*1024),
				cfg.Threshold*100,
				float64(volume)/(1024*1024*1024))
		} else if cfg.Threshold > 0 {
			log.Printf("⚠️  Threshold set (%.0f%%) but no volume limit specified - threshold monitoring disabled", cfg.Threshold*100)
		} else if volume > 0 {
			log.Printf("⚠️  Volume limit set (%s) but no threshold specified - threshold monitoring disabled", cfg.Volume)
		}

		// Check and log Slack integration status
		slackWebhook := os.Getenv("SLACK_WEBHOOK_URL")
		if slackWebhook != "" {
			log.Printf("✓ Slack integration: ENABLED")
			log.Printf("  - Webhook configured (length: %d chars)", len(slackWebhook))
		} else {
			log.Printf("  Slack integration: disabled (SLACK_WEBHOOK_URL not set)")
		}

		d := daemon.New(cfg.NetworkInterface, cfg.CheckInterval, cfg.DataFile, cfg.ActionsDir, cfg.Threshold, cfg.Volume)
		d.Run()
	},
}

func init() {
	rootCmd.AddCommand(daemonCmd)
}
