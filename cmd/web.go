package cmd

import (
	"log"
	"os"

	"github.com/dh-kam/traffic-guard/internal/daemon"
	"github.com/dh-kam/traffic-guard/internal/web"

	"github.com/spf13/cobra"
)

var (
	webAddr string
)

var webCmd = &cobra.Command{
	Use:   "web",
	Short: "Start web dashboard with monitoring daemon",
	Long:  `Start the web server with dashboard and run traffic monitoring daemon in background.`,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := GetConfig()
		log.Println("Starting traffic-guard in web mode...")
		log.Printf("Monitoring interface: %s", cfg.NetworkInterface)
		log.Printf("Check interval: %s", cfg.CheckInterval)
		log.Printf("Web server address: %s", webAddr)

		// Parse volume for web server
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

		// Start web server in goroutine
		go func() {
			if err := web.StartServer(webAddr, cfg.DataFile, cfg.NetworkInterface, cfg.Threshold, volume, slackWebhook != ""); err != nil {
				log.Fatalf("Web server failed: %v", err)
			}
		}()

		// Run daemon in main goroutine
		d := daemon.New(cfg.NetworkInterface, cfg.CheckInterval, cfg.DataFile, cfg.ActionsDir, cfg.Threshold, cfg.Volume)
		d.Run()
	},
}

func init() {
	webCmd.Flags().StringVarP(&webAddr, "addr", "a", ":8080", "Web server address")
	rootCmd.AddCommand(webCmd)
}
