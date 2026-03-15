package cmd

import (
	"fmt"
	"log"
	"os"

	"github.com/dh-kam/traffic-guard/internal/i18n"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Start traffic monitoring daemon",
	Long:  `Start the background daemon that monitors network traffic every minute.`,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := GetConfig()
		log.Println(i18n.T("cmd.daemon.starting"))
		log.Printf(i18n.T("cmd.daemon.monitoring_interface"), cfg.NetworkInterface)
		log.Printf(i18n.T("cmd.daemon.check_interval"), cfg.CheckInterval)

		volume, err := parseThresholdVolume(cfg)
		if err != nil {
			fatalf("%v", err)
		}

		printThresholdConfiguration(cfg, volume)

		// Check and log Slack integration status
		slackWebhook := os.Getenv("SLACK_WEBHOOK_URL")
		if slackWebhook != "" {
			log.Println(i18n.T("cmd.daemon.slack_enabled"))
			log.Printf("%s", fmt.Sprintf(i18n.T("cmd.daemon.slack_enabled_with_length"), len(slackWebhook)))
		} else {
			log.Println(i18n.T("cmd.daemon.slack_disabled"))
		}

		d := newDaemonRunner(cfg)
		d.Run()
	},
}

func init() {
	rootCmd.AddCommand(daemonCmd)
}
