package cmd

import (
	"fmt"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("%s %s\n", i18n.T("app.name"), Version)
		fmt.Printf("%s: %s\n", i18n.T("cmd.version.build_time"), BuildTime)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
