package cmd

import (
	"log"
	"os"

	"github.com/dh-kam/traffic-guard/internal/i18n"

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
		log.Println(i18n.T("cmd.web.starting"))
		log.Printf(i18n.T("cmd.web.monitoring_interface"), cfg.NetworkInterface)
		log.Printf(i18n.T("cmd.web.check_interval"), cfg.CheckInterval)
		log.Printf(i18n.T("cmd.web.web_server_address"), webAddr)

		volume, err := parseThresholdVolume(cfg)
		if err != nil {
			fatalf("%v", err)
		}

		printThresholdConfiguration(cfg, volume)

		// Check and log Slack integration status
		slackWebhook := os.Getenv("SLACK_WEBHOOK_URL")
		if slackWebhook != "" {
			log.Println(i18n.T("cmd.web.slack_enabled"))
			log.Printf(i18n.T("cmd.web.slack_enabled_with_length"), len(slackWebhook))
		} else {
			log.Println(i18n.T("cmd.web.slack_disabled"))
		}

		server := newWebServer(cfg, volume, slackWebhook != "")

		// Start web server in goroutine
		go func() {
			if err := server.Run(webAddr); err != nil {
				fatalf(i18n.T("cmd.web.failed"), err)
			}
		}()

		// Run daemon in main goroutine
		d := newDaemonRunner(cfg)
		d.SetUpdateNotifier(server.NotifyDataUpdate)
		d.Run()
	},
}

func init() {
	webCmd.Flags().StringVarP(&webAddr, "addr", "a", "127.0.0.1:8080", "Web server address (use 0.0.0.0:8080 to expose remotely)")
	rootCmd.AddCommand(webCmd)
}
