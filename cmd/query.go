package cmd

import (
	"fmt"
	"log"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"

	"github.com/spf13/cobra"
)

var (
	monthOnly bool
)

var queryCmd = &cobra.Command{
	Use:   "query",
	Short: "Query traffic statistics",
	Long:  `Display traffic statistics from recorded data.`,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := GetConfig()

		data, err := storage.LoadData(cfg.DataFile)
		if err != nil {
			log.Fatalf("Query failed: %v", err)
		}

		if len(data.Records) == 0 {
			fmt.Println("No traffic records found")
			return
		}

		now := time.Now()
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

		var totalBytes uint64
		var monthBytes uint64
		var monthRecords int

		fmt.Println("=== Traffic Statistics ===")
		fmt.Printf("Data file: %s\n", cfg.DataFile)
		fmt.Printf("Total records: %d\n\n", len(data.Records))

		for _, record := range data.Records {
			totalBytes += record.BytesSent

			if record.StartTime.After(monthStart) || record.StartTime.Equal(monthStart) {
				monthBytes += record.BytesSent
				monthRecords++
			}

			if !monthOnly {
				fmt.Printf("[%s ~ %s] %s: %.2f MB\n",
					record.StartTime.Format("2006-01-02 15:04"),
					record.EndTime.Format("2006-01-02 15:04"),
					record.Interface,
					float64(record.BytesSent)/(1024*1024))
			}
		}

		if !monthOnly {
			fmt.Println()
		}

		fmt.Printf("Total traffic (all time): %.2f GB (%d bytes)\n",
			float64(totalBytes)/(1024*1024*1024), totalBytes)
		fmt.Printf("Current month (%s): %.2f GB (%d bytes, %d records)\n",
			now.Format("2006-01"),
			float64(monthBytes)/(1024*1024*1024),
			monthBytes,
			monthRecords)

		firstRecord := data.Records[0]
		lastRecord := data.Records[len(data.Records)-1]
		fmt.Printf("Monitoring period: %s ~ %s\n",
			firstRecord.StartTime.Format("2006-01-02 15:04"),
			lastRecord.EndTime.Format("2006-01-02 15:04"))
	},
}

func init() {
	queryCmd.Flags().BoolVarP(&monthOnly, "month", "m", false, "Show only current month's total")
	rootCmd.AddCommand(queryCmd)
}
