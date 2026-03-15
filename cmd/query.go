package cmd

import (
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/dh-kam/traffic-guard/internal/i18n"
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
			fmt.Println(i18n.T("cmd.query.no_records"))
			return
		}

		now := time.Now()
		summary := storage.SummarizeRecordsForInterface(data.Records, cfg.NetworkInterface, now)
		filteredRecords := storage.FilterRecordsByInterface(data.Records, cfg.NetworkInterface)

		fmt.Println(i18n.T("cmd.query.header"))
		fmt.Printf(i18n.T("cmd.query.data_file")+"\n", cfg.DataFile)
		fmt.Printf(i18n.T("cmd.query.interface")+"\n", cfg.NetworkInterface)
		fmt.Printf(i18n.T("cmd.query.total_records")+"\n\n", summary.TotalRecords)

		for _, record := range filteredRecords {
			if !monthOnly {
				fmt.Printf(i18n.T("cmd.query.record_row")+"\n",
					record.StartTime.Format("2006-01-02 15:04"),
					record.EndTime.Format("2006-01-02 15:04"),
					record.Interface,
					float64(record.BytesSent)/(1024*1024))
			}
		}

		if !monthOnly {
			fmt.Println()
		}

		fmt.Printf(i18n.T("cmd.query.total_traffic_all")+"\n",
			float64(summary.TotalBytes)/(1024*1024*1024), summary.TotalBytes)
		fmt.Printf(i18n.T("cmd.query.current_month")+"\n",
			now.Format("2006-01"),
			float64(summary.MonthBytes)/(1024*1024*1024),
			summary.MonthBytes,
			storage.CountRecordsForInterfaceSince(data.Records, cfg.NetworkInterface, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())))

		if len(filteredRecords) > 0 {
			// Sort records by start time to find true first/last
			sortedRecords := make([]storage.TrafficRecord, len(filteredRecords))
			copy(sortedRecords, filteredRecords)
			sort.Slice(sortedRecords, func(i, j int) bool {
				return sortedRecords[i].StartTime.Before(sortedRecords[j].StartTime)
			})

			firstRecord := sortedRecords[0]
			lastRecord := sortedRecords[len(sortedRecords)-1]
			fmt.Printf(i18n.T("cmd.query.monitoring_period")+"\n",
				firstRecord.StartTime.Format("2006-01-02 15:04"),
				lastRecord.EndTime.Format("2006-01-02 15:04"))
		}
	},
}

func init() {
	queryCmd.Flags().BoolVarP(&monthOnly, "month", "m", false, "Show only current month's total")
	rootCmd.AddCommand(queryCmd)
}
