package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	// Version information (set by ldflags during build)
	Version   = "dev"
	BuildTime = "unknown"

	// Flags
	networkIface     string
	checkInterval    string
	dataFile         string
	actionsDir       string
	trafficThreshold float64
	trafficVolume    string
)

var rootCmd = &cobra.Command{
	Use:   "traffic-guard",
	Short: "Network traffic monitoring daemon",
	Long: `Traffic Guard monitors network interface traffic and provides
real-time statistics through a web dashboard.

It measures tx_bytes every minute and accumulates traffic data
for daily and monthly reporting.`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	// Global flags
	rootCmd.PersistentFlags().StringVar(&networkIface, "interface", "eth0", "Network interface to monitor")
	rootCmd.PersistentFlags().StringVar(&checkInterval, "interval", "1m", "Check interval (e.g., 1m, 5m)")
	rootCmd.PersistentFlags().StringVar(&dataFile, "data-file", "data/traffic.json", "Data file path")
	rootCmd.PersistentFlags().StringVar(&actionsDir, "actions-dir", "actions.d", "Actions directory path")
	rootCmd.PersistentFlags().Float64Var(&trafficThreshold, "threshold", 0, "Traffic threshold (0.0-1.0)")
	rootCmd.PersistentFlags().StringVar(&trafficVolume, "volume", "", "Max traffic volume (e.g., 5T, 500G)")

	// Bind flags to viper
	viper.BindPFlag("interface", rootCmd.PersistentFlags().Lookup("interface"))
	viper.BindPFlag("interval", rootCmd.PersistentFlags().Lookup("interval"))
	viper.BindPFlag("data-file", rootCmd.PersistentFlags().Lookup("data-file"))
	viper.BindPFlag("actions-dir", rootCmd.PersistentFlags().Lookup("actions-dir"))
	viper.BindPFlag("threshold", rootCmd.PersistentFlags().Lookup("threshold"))
	viper.BindPFlag("volume", rootCmd.PersistentFlags().Lookup("volume"))

	// Bind environment variables
	viper.BindEnv("threshold", "TRAFFIC_THRESHOLD")
	viper.BindEnv("volume", "TRAFFIC_VOLUME")
}

func initConfig() {
	viper.AutomaticEnv()
}

// GetConfig returns the current configuration
func GetConfig() Config {
	return Config{
		NetworkInterface: viper.GetString("interface"),
		CheckInterval:    viper.GetString("interval"),
		DataFile:         viper.GetString("data-file"),
		ActionsDir:       viper.GetString("actions-dir"),
		Threshold:        viper.GetFloat64("threshold"),
		Volume:           viper.GetString("volume"),
	}
}

type Config struct {
	NetworkInterface string
	CheckInterval    string
	DataFile         string
	ActionsDir       string
	Threshold        float64
	Volume           string
}
