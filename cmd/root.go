package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/profiler"
	"github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	// Version information (set by ldflags during build)
	Version   = "dev"
	BuildTime = "unknown"

	// Flags
	networkIface             string
	checkInterval            string
	dataFile                 string
	actionsDir               string
	trafficThreshold         float64
	trafficVolume            string
	storageBackend           string
	journalSnapshotThreshold int
	lang                     string
	pprofAddr                string
	exitFn                             = os.Exit
	errorOutput              io.Writer = os.Stderr
)

var rootCmd = &cobra.Command{
	Use:   "traffic-guard",
	Short: "Network traffic monitoring daemon",
	Long: `Traffic Guard monitors network interface traffic and provides
real-time statistics through a web dashboard.

	It measures tx_bytes every minute and accumulates traffic data
	for daily and monthly reporting.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if err := i18n.SetLanguage(viper.GetString("lang")); err != nil {
			return err
		}
		if err := profiler.Start(viper.GetString("pprof")); err != nil {
			return err
		}
		if err := storage.SetBackendOptions(storage.BackendOptions{
			JournalSnapshotThreshold: viper.GetInt("journal-snapshot-threshold"),
		}); err != nil {
			return err
		}
		return storage.SetBackend(viper.GetString("storage-backend"))
	},
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(errorOutput, err)
		exitFn(1)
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
	rootCmd.PersistentFlags().StringVar(&storageBackend, "storage-backend", "json", "Storage backend to use")
	rootCmd.PersistentFlags().StringVar(&lang, "lang", "en", fmt.Sprintf("Display language (default: en; supported: %s)", strings.Join(i18n.SupportedLanguages(), ", ")))
	rootCmd.PersistentFlags().IntVar(&journalSnapshotThreshold, "journal-snapshot-threshold", 256, "Journal backend snapshot threshold")
	rootCmd.PersistentFlags().StringVar(&pprofAddr, "pprof", "", "Enable runtime profiler on 0.0.0.0:6060/pprof (disable: empty)")

	// Bind flags to viper
	viper.BindPFlag("interface", rootCmd.PersistentFlags().Lookup("interface"))
	viper.BindPFlag("interval", rootCmd.PersistentFlags().Lookup("interval"))
	viper.BindPFlag("data-file", rootCmd.PersistentFlags().Lookup("data-file"))
	viper.BindPFlag("actions-dir", rootCmd.PersistentFlags().Lookup("actions-dir"))
	viper.BindPFlag("threshold", rootCmd.PersistentFlags().Lookup("threshold"))
	viper.BindPFlag("volume", rootCmd.PersistentFlags().Lookup("volume"))
	viper.BindPFlag("storage-backend", rootCmd.PersistentFlags().Lookup("storage-backend"))
	viper.BindPFlag("journal-snapshot-threshold", rootCmd.PersistentFlags().Lookup("journal-snapshot-threshold"))
	viper.BindPFlag("lang", rootCmd.PersistentFlags().Lookup("lang"))
	viper.BindPFlag("pprof", rootCmd.PersistentFlags().Lookup("pprof"))

	// Bind environment variables
	viper.BindEnv("threshold", "TRAFFIC_THRESHOLD")
	viper.BindEnv("volume", "TRAFFIC_VOLUME")
	viper.BindEnv("storage-backend", "TRAFFIC_STORAGE_BACKEND")
	viper.BindEnv("journal-snapshot-threshold", "TRAFFIC_JOURNAL_SNAPSHOT_THRESHOLD")
	viper.BindEnv("lang", "TRAFFIC_LANG")
	viper.BindEnv("pprof", "TRAFFIC_PPROF")
}

func initConfig() {
	viper.AutomaticEnv()
}

// GetConfig returns the current configuration
func GetConfig() Config {
	return Config{
		NetworkInterface:         viper.GetString("interface"),
		CheckInterval:            viper.GetString("interval"),
		DataFile:                 viper.GetString("data-file"),
		ActionsDir:               viper.GetString("actions-dir"),
		Threshold:                viper.GetFloat64("threshold"),
		Volume:                   viper.GetString("volume"),
		StorageBackend:           viper.GetString("storage-backend"),
		JournalSnapshotThreshold: viper.GetInt("journal-snapshot-threshold"),
	}
}

type Config struct {
	NetworkInterface         string
	CheckInterval            string
	DataFile                 string
	ActionsDir               string
	Threshold                float64
	Volume                   string
	StorageBackend           string
	JournalSnapshotThreshold int
}
