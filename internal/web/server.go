package web

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var (
	wsClients   = make(map[*websocket.Conn]bool)
	wsClientsMu sync.Mutex
	wsBroadcast = make(chan interface{})
	wsUpgrader  = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return isAllowedWebSocketOrigin(r)
		},
	}
	globalDataFile       string
	globalInterface      string
	globalThreshold      float64
	globalVolume         uint64
	globalActionsLogFile string
	globalThresholdOnce  bool
	globalSlackEnabled   bool
)

type ChartDataPoint struct {
	Timestamp string  `json:"x"`
	Bytes     uint64  `json:"y"`
	MB        float64 `json:"mb"`
}

func StartServer(addr, dataFile, iface string, threshold float64, volume uint64, slackEnabled bool) error {
	globalDataFile = dataFile
	globalInterface = iface
	globalThreshold = threshold
	globalVolume = volume
	dataDir := filepath.Dir(dataFile)
	if dataDir == "." || dataDir == "" {
		dataDir = "data"
	}
	globalActionsLogFile = filepath.Join(dataDir, "actions.log")
	globalThresholdOnce = false
	globalSlackEnabled = slackEnabled
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// Initialize Authentication
	InitAuth()
	RegisterAuthRoutes(r)

	// Protected routes
	protected := r.Group("/")
	protected.Use(AuthMiddleware())
	{
		protected.GET("/", serveIndex)
		protected.GET("/api/traffic", getTrafficData)
		protected.GET("/api/daily", getDailyTrafficData)
		protected.GET("/api/stats", getStats)
		protected.GET("/api/recent", getRecentRecords)
		protected.GET("/api/actions-log", getActionsLog)
		protected.GET("/ws", handleWebSocket)

		// Serve static files from resources directory
		protected.Static("/resources", "./resources")
	}

	// Start WebSocket broadcast goroutine
	go handleBroadcast()

	log.Printf("Starting web server on %s", addr)
	if AuthEnabled {
		log.Println("🔒 Authentication is ENABLED")
	} else {
		log.Println("⚠️  Authentication is DISABLED - dashboard is publicly accessible")
	}
	return r.Run(addr)
}

func serveIndex(c *gin.Context) {
	// Get user info if auth is enabled
	var userInfoHTML string
	if AuthEnabled {
		user := GetCurrentUser(c)
		if user != nil {
			safeUserName := html.EscapeString(user.Name)
			providerIcon := "🔑"
			if user.Provider == "github" {
				providerIcon = "🐙"
			} else if user.Provider == "google" {
				providerIcon = "🔵"
			}
			userInfoHTML = fmt.Sprintf(`
            <div style="position: fixed; top: 20px; right: 20px; background: rgba(255, 255, 255, 0.95); padding: 12px 20px; border-radius: 30px; box-shadow: 0 4px 12px rgba(0,0,0,0.15); display: flex; align-items: center; gap: 12px; font-size: 14px; z-index: 1000;">
                    <span>%s %s</span>
                    <a href="/logout" style="background: #e53e3e; color: white; padding: 6px 16px; border-radius: 20px; text-decoration: none; font-size: 13px; font-weight: 600; transition: all 0.2s;">Logout</a>
            </div>`, providerIcon, safeUserName)
		}
	}

	html := `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Traffic Guard Dashboard</title>
    <link rel="icon" type="image/x-icon" href="/resources/favicon.ico">
    <link rel="icon" type="image/png" sizes="32x32" href="/resources/favicon-32x32.png">
    <link rel="icon" type="image/png" sizes="16x16" href="/resources/favicon-16x16.png">
    <link rel="apple-touch-icon" sizes="180x180" href="/resources/apple-touch-icon.png">
    <link rel="manifest" href="/resources/site.webmanifest">
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link href="https://fonts.googleapis.com/css2?family=Roboto:wght@500&display=swap" rel="stylesheet">
    <link href="https://fonts.googleapis.com/css2?family=Fira+Code:wght@400;500&display=swap" rel="stylesheet">
    <script src="https://cdn.jsdelivr.net/npm/apexcharts"></script>
    <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/xterm@5.3.0/css/xterm.min.css">
    <script src="https://cdn.jsdelivr.net/npm/xterm@5.3.0/lib/xterm.min.js"></script>
    <style>
        * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
        }
        body {
            font-family: 'Roboto', sans-serif;
            font-weight: 500;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            padding: 20px;
        }
        .container {
            max-width: 1400px;
            margin: 0 auto;
        }
        .header {
            text-align: center;
            color: white;
            margin-bottom: 30px;
        }
        .header h1 {
            font-size: 2.5em;
            margin-bottom: 10px;
            text-shadow: 2px 2px 4px rgba(0,0,0,0.2);
        }
        .header p {
            font-size: 1.1em;
            opacity: 0.9;
        }
        .stats {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
            gap: 20px;
            margin-bottom: 30px;
        }
        .stat-card {
            background: white;
            border-radius: 10px;
            padding: 15px 20px;
            box-shadow: 0 4px 6px rgba(0,0,0,0.1);
            transition: transform 0.2s;
        }
        .stat-card:hover {
            transform: translateY(-5px);
            box-shadow: 0 6px 12px rgba(0,0,0,0.15);
        }
        .stat-label {
            color: #666;
            font-size: 0.85em;
            text-transform: uppercase;
            letter-spacing: 1px;
            margin-bottom: 8px;
        }
        .stat-value {
            color: #333;
            font-size: 1.6em;
            font-weight: bold;
        }
        .stat-unit {
            color: #999;
            font-size: 0.6em;
            font-weight: normal;
        }
        .chart-card {
            background: white;
            border-radius: 10px;
            padding: 25px;
            box-shadow: 0 4px 6px rgba(0,0,0,0.1);
            margin-bottom: 20px;
        }
        .chart-title {
            font-size: 1.3em;
            color: #333;
            margin-bottom: 20px;
            font-weight: 600;
        }
        .loading {
            text-align: center;
            color: white;
            font-size: 1.2em;
            padding: 40px;
        }
        .refresh-btn {
            position: fixed;
            bottom: 30px;
            right: 30px;
            background: white;
            border: none;
            border-radius: 50%;
            width: 60px;
            height: 60px;
            font-size: 24px;
            cursor: pointer;
            box-shadow: 0 4px 12px rgba(0,0,0,0.2);
            transition: all 0.3s;
        }
        .refresh-btn:hover {
            transform: scale(1.1);
            box-shadow: 0 6px 16px rgba(0,0,0,0.3);
        }
        .refresh-btn:active {
            transform: scale(0.95);
        }
        @keyframes blink-red {
            0%, 49% {
                color: white;
            }
            50%, 100% {
                color: #ff3333;
            }
        }
        .header h1.threshold-exceeded {
            animation: blink-red 1s infinite;
        }
        #actions-log-container {
            display: none;
            background: white;
            border-radius: 10px;
            padding: 25px;
            box-shadow: 0 4px 6px rgba(0,0,0,0.1);
            margin-top: 20px;
        }
        #actions-log-container.show {
            display: block;
        }
        .log-title {
            font-size: 1.3em;
            color: #333;
            margin-bottom: 15px;
            font-weight: 600;
        }
        #terminal {
            height: 400px;
            background: #000;
            border-radius: 5px;
            overflow: hidden;
            padding: 0 10px;
        }
        .xterm {
            padding: 5px 0;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <img src="/resources/traffic_guard.png" alt="Traffic Guard Logo" style="width: 80px; height: 80px; margin-bottom: 10px;">
            <h1 id="dashboard-title">Traffic Guard Dashboard</h1>
            <p>Network Traffic Monitoring</p>
            <div id="slack-badge" style="display: none; margin-top: 10px;">
                <span style="display: inline-block; background: linear-gradient(135deg, #4A154B 0%, #611f69 100%); color: white; padding: 5px 12px; border-radius: 15px; font-size: 0.85em; font-weight: 600; box-shadow: 0 2px 4px rgba(0,0,0,0.2);">
                    <svg style="width: 14px; height: 14px; vertical-align: middle; margin-right: 5px;" viewBox="0 0 24 24" fill="white">
                        <path d="M5.042 15.165a2.528 2.528 0 0 1-2.52 2.523A2.528 2.528 0 0 1 0 15.165a2.527 2.527 0 0 1 2.522-2.52h2.52v2.52zM6.313 15.165a2.527 2.527 0 0 1 2.521-2.52 2.527 2.527 0 0 1 2.521 2.52v6.313A2.528 2.528 0 0 1 8.834 24a2.528 2.528 0 0 1-2.521-2.522v-6.313zM8.834 5.042a2.528 2.528 0 0 1-2.521-2.52A2.528 2.528 0 0 1 8.834 0a2.528 2.528 0 0 1 2.521 2.522v2.52H8.834zM8.834 6.313a2.528 2.528 0 0 1 2.521 2.521 2.528 2.528 0 0 1-2.521 2.521H2.522A2.528 2.528 0 0 1 0 8.834a2.528 2.528 0 0 1 2.522-2.521h6.312zM18.956 8.834a2.528 2.528 0 0 1 2.522-2.521A2.528 2.528 0 0 1 24 8.834a2.528 2.528 0 0 1-2.522 2.521h-2.522V8.834zM17.688 8.834a2.528 2.528 0 0 1-2.523 2.521 2.527 2.527 0 0 1-2.52-2.521V2.522A2.527 2.527 0 0 1 15.165 0a2.528 2.528 0 0 1 2.523 2.522v6.312zM15.165 18.956a2.528 2.528 0 0 1 2.523 2.522A2.528 2.528 0 0 1 15.165 24a2.527 2.527 0 0 1-2.52-2.522v-2.522h2.52zM15.165 17.688a2.527 2.527 0 0 1-2.52-2.523 2.526 2.526 0 0 1 2.52-2.52h6.313A2.527 2.527 0 0 1 24 15.165a2.528 2.528 0 0 1-2.522 2.523h-6.313z"/>
                    </svg>
                    Slack Enabled
                </span>
            </div>
        </div>

        <div class="stats" id="stats">
            <div class="stat-card">
                <div class="stat-label">Today</div>
                <div class="stat-value">--</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Current Month</div>
                <div class="stat-value">--</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Total Traffic</div>
                <div class="stat-value">--</div>
            </div>
            <div class="stat-card" id="total-records-card" style="position: relative; cursor: help;">
                <div class="stat-label">Total Records</div>
                <div class="stat-value">--</div>
                <div id="recent-popup" style="display: none; position: absolute; top: 100%; left: 50%; transform: translateX(-50%); margin-top: 10px; background: white; border: 1px solid #ddd; border-radius: 8px; padding: 15px; box-shadow: 0 4px 12px rgba(0,0,0,0.2); z-index: 1000; min-width: 300px; max-width: 400px;">
                    <div style="font-weight: 600; margin-bottom: 10px; color: #333; font-size: 0.9em;">Recent 5 Measurements</div>
                    <div id="recent-list" style="font-size: 0.85em; color: #555;"></div>
                </div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Last Update</div>
                <div class="stat-value" style="font-size: 1.2em;">--</div>
            </div>
        </div>

        <div class="chart-card">
            <div class="chart-title">Monthly Cumulative Traffic</div>
            <div id="timeSeriesChart"></div>
        </div>

        <div class="chart-card">
            <div class="chart-title">Daily Traffic</div>
            <div id="dailyChart"></div>
        </div>

        <div id="actions-log-container">
            <div class="log-title">🚨 Action Execution Log</div>
            <div id="terminal"></div>
        </div>
    </div>

    <button class="refresh-btn" onclick="loadData()" title="Refresh">🔄</button>

    <script>
        let timeSeriesChart;
        let dailyChart;
        let recentRecords = [];
        let terminal;

        async function loadData() {
            try {
                const [trafficRes, dailyRes, statsRes, recentRes, logRes] = await Promise.all([
                    fetch('/api/traffic'),
                    fetch('/api/daily'),
                    fetch('/api/stats'),
                    fetch('/api/recent'),
                    fetch('/api/actions-log')
                ]);
                
                const traffic = await trafficRes.json();
                const daily = await dailyRes.json();
                const stats = await statsRes.json();
                recentRecords = await recentRes.json();
                const actionsLog = await logRes.json();

                updateStats(stats);
                updateCharts(traffic, daily);
                updateActionsLog(actionsLog, stats);
            } catch (error) {
                console.error('Error loading data:', error);
            }
        }

        // Popup event handlers
        const totalRecordsCard = document.getElementById('total-records-card');
        const recentPopup = document.getElementById('recent-popup');
        
        totalRecordsCard.addEventListener('mouseenter', function() {
            updateRecentPopup();
            recentPopup.style.display = 'block';
        });
        
        totalRecordsCard.addEventListener('mouseleave', function() {
            recentPopup.style.display = 'none';
        });

        function updateRecentPopup() {
            const recentList = document.getElementById('recent-list');
            if (!recentRecords || recentRecords.length === 0) {
                recentList.innerHTML = '<div style="color: #999;">No records yet</div>';
                return;
            }
            
            let html = '';
            recentRecords.forEach((record, index) => {
                const time = new Date(record.end_time).toLocaleString('en-US', {
                    month: '2-digit',
                    day: '2-digit',
                    hour: '2-digit',
                    minute: '2-digit'
                });
                const size = formatBytesPlain(record.bytes_sent);
                html += '<div style="padding: 5px 0; border-bottom: ' + (index < recentRecords.length - 1 ? '1px solid #eee' : 'none') + ';">' +
                    '<span style="color: #667eea; font-weight: 500;">' + time + '</span>' +
                    '<span style="float: right; color: #333;">' + size + '</span>' +
                    '</div>';
            });
            recentList.innerHTML = html;
        }

        function formatBytes(bytes) {
            if (bytes === 0) return '0 B';
            const k = 1024;
            const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
            const i = Math.floor(Math.log(bytes) / Math.log(k));
            const value = bytes / Math.pow(k, i);
            return value.toFixed(2) + ' <span class="stat-unit">' + sizes[i] + '</span>';
        }

        function formatBytesPlain(bytes) {
            if (bytes === 0) return '0 B';
            const k = 1024;
            const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
            const i = Math.floor(Math.log(bytes) / Math.log(k));
            const value = bytes / Math.pow(k, i);
            return value.toFixed(2) + ' ' + sizes[i];
        }

        function updateStats(stats) {
            const statCards = document.querySelectorAll('.stat-card .stat-value');
            statCards[0].innerHTML = formatBytes(stats.today_bytes);
            statCards[1].innerHTML = formatBytes(stats.month_bytes);
            statCards[2].innerHTML = formatBytes(stats.total_bytes);
            statCards[3].textContent = stats.total_records.toLocaleString();
            statCards[4].innerHTML = '<span style="font-size: 0.8em;">' + stats.last_update + '</span>';
            
            // Store threshold and volume globally for chart updates
            window.thresholdValue = stats.threshold;
            window.volumeValue = stats.volume;
            
            // Show Slack badge if enabled
            const slackBadge = document.getElementById('slack-badge');
            if (stats.slack_enabled) {
                slackBadge.style.display = 'block';
            } else {
                slackBadge.style.display = 'none';
            }
            
            // Check if threshold exceeded for current month
            const dashboardTitle = document.getElementById('dashboard-title');
            if (stats.threshold > 0 && stats.volume > 0) {
                const thresholdBytes = stats.volume * stats.threshold;
                const isExceeded = stats.month_bytes >= thresholdBytes;
                
                if (isExceeded) {
                    dashboardTitle.classList.add('threshold-exceeded');
                } else {
                    dashboardTitle.classList.remove('threshold-exceeded');
                }
            } else {
                dashboardTitle.classList.remove('threshold-exceeded');
            }
            
            // Display threshold info if configured
            updateThresholdDisplay(stats);
        }

        function updateActionsLog(logData, stats) {
            const logContainer = document.getElementById('actions-log-container');
            
            // Check if threshold is exceeded
            const isExceeded = stats.threshold > 0 && stats.volume > 0 && 
                              stats.month_bytes >= (stats.volume * stats.threshold);
            
            // Only show log if threshold exceeded and log exists
            if (isExceeded && logData.exists) {
                logContainer.classList.add('show');
                
                // Initialize terminal if not already done
                if (!terminal) {
                    terminal = new Terminal({
                        cols: 120,
                        rows: 24,
                        theme: {
                            background: '#000000',
                            foreground: '#ffffff',
                            cursor: '#00ff00',
                            selection: '#ffffff40'
                        },
                        fontSize: 13,
                        fontFamily: '"Fira Code", monospace',
                        cursorBlink: false,
                        disableStdin: true,
                        convertEol: true
                    });
                    terminal.open(document.getElementById('terminal'));
                }
                
                // Clear and write log content
                terminal.clear();
                terminal.write(logData.content);
            } else {
                logContainer.classList.remove('show');
            }
        }

        function updateThresholdDisplay(stats) {
            let thresholdContainer = document.getElementById('threshold-info');
            if (!thresholdContainer) {
                // Create threshold info container
                thresholdContainer = document.createElement('div');
                thresholdContainer.id = 'threshold-info';
                thresholdContainer.style.cssText = 'margin: 20px 0; padding: 15px; background: #f8f9fa; border-radius: 8px; border-left: 4px solid #667eea;';
                document.querySelector('.container').insertBefore(thresholdContainer, document.querySelector('.charts-container'));
            }
            
            if (stats.threshold > 0 && stats.volume > 0) {
                const thresholdBytes = stats.volume * stats.threshold;
                const currentRatio = (stats.month_bytes / stats.volume) * 100;
                const thresholdPercentage = stats.threshold * 100;
                
                let statusColor = '#28a745'; // Green
                let statusText = 'Normal';
                if (currentRatio >= thresholdPercentage) {
                    statusColor = '#dc3545'; // Red
                    statusText = 'Threshold Exceeded';
                } else if (currentRatio >= thresholdPercentage * 0.9) {
                    statusColor = '#ffc107'; // Yellow
                    statusText = 'Warning';
                }
                
                thresholdContainer.innerHTML = 
                    '<div style="font-size: 1.1em; font-weight: 600; margin-bottom: 10px; color: #333;">' +
                        '📊 Traffic Threshold Configuration' +
                    '</div>' +
                    '<div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 15px;">' +
                        '<div>' +
                            '<div style="font-size: 0.9em; color: #666;">Monthly Limit</div>' +
                            '<div style="font-size: 1.2em; font-weight: 600; color: #667eea;">' + formatBytesPlain(stats.volume) + '</div>' +
                        '</div>' +
                        '<div>' +
                            '<div style="font-size: 0.9em; color: #666;">Threshold</div>' +
                            '<div style="font-size: 1.2em; font-weight: 600; color: #764ba2;">' + thresholdPercentage.toFixed(0) + '% (' + formatBytesPlain(thresholdBytes) + ')</div>' +
                        '</div>' +
                        '<div>' +
                            '<div style="font-size: 0.9em; color: #666;">Current Usage</div>' +
                            '<div style="font-size: 1.2em; font-weight: 600; color: ' + statusColor + ';">' + currentRatio.toFixed(2) + '% (' + formatBytesPlain(stats.month_bytes) + ')</div>' +
                        '</div>' +
                        '<div>' +
                            '<div style="font-size: 0.9em; color: #666;">Status</div>' +
                            '<div style="font-size: 1.2em; font-weight: 600; color: ' + statusColor + ';">' + statusText + '</div>' +
                        '</div>' +
                    '</div>';
                thresholdContainer.style.display = 'block';
            } else {
                thresholdContainer.style.display = 'none';
            }
        }

        function updateCharts(data, dailyData) {
            // Time series chart
            const timeSeriesData = data.map(d => ({
                x: new Date(d.x).getTime(),
                y: d.mb
            }));

            if (timeSeriesChart) {
                timeSeriesChart.updateSeries([{
                    name: 'Traffic',
                    data: timeSeriesData
                }]);
            } else {
                const timeSeriesOptions = {
                    series: [{
                        name: 'Traffic',
                        data: timeSeriesData
                    }],
                    chart: {
                        type: 'area',
                        height: 350,
                        zoom: {
                            enabled: true
                        },
                        toolbar: {
                            show: true
                        }
                    },
                    dataLabels: {
                        enabled: false
                    },
                    stroke: {
                        curve: 'smooth',
                        width: 2
                    },
                    fill: {
                        type: 'gradient',
                        gradient: {
                            shadeIntensity: 1,
                            opacityFrom: 0.7,
                            opacityTo: 0.3,
                        }
                    },
                    colors: ['#667eea'],
                    xaxis: {
                        type: 'datetime',
                        labels: {
                            datetimeUTC: false
                        }
                    },
                    yaxis: {
                        title: {
                            text: 'Cumulative Traffic (MB)'
                        },
                        labels: {
                            formatter: function(val) {
                                return val.toFixed(2) + ' MB';
                            }
                        }
                    },
                    tooltip: {
                        x: {
                            format: 'yyyy-MM-dd HH:mm'
                        },
                        y: {
                            formatter: function(val) {
                                return val.toFixed(2) + ' MB';
                            }
                        }
                    }
                };
                timeSeriesChart = new ApexCharts(document.querySelector("#timeSeriesChart"), timeSeriesOptions);
                timeSeriesChart.render();
            }

            // Daily summary chart - use pre-aggregated data from server
            const dates = dailyData.map(d => d.date);
            const values = dailyData.map(d => d.bytes);
            
            // Calculate threshold line value if configured
            const thresholdLineValue = (window.thresholdValue && window.volumeValue) 
                ? window.volumeValue * window.thresholdValue 
                : null;
            
            if (dailyChart) {
                dailyChart.updateSeries([{
                    name: 'Daily Traffic',
                    data: values
                }]);
                dailyChart.updateOptions({
                    xaxis: {
                        categories: dates
                    },
                    annotations: thresholdLineValue ? {
                        yaxis: [{
                            y: thresholdLineValue,
                            borderColor: '#FF0000',
                            strokeDashArray: 5,
                            label: {
                                borderColor: '#FF0000',
                                style: {
                                    color: '#fff',
                                    background: '#FF0000',
                                },
                                text: 'Threshold: ' + formatBytesPlain(thresholdLineValue)
                            }
                        }]
                    } : {}
                });
            } else {
                const dailyOptions = {
                    series: [{
                        name: 'Daily Traffic',
                        data: values
                    }],
                    chart: {
                        type: 'bar',
                        height: 350
                    },
                    plotOptions: {
                        bar: {
                            borderRadius: 8,
                            dataLabels: {
                                position: 'top',
                            },
                        }
                    },
                    dataLabels: {
                        enabled: true,
                        formatter: function (val) {
                            return formatBytesPlain(val);
                        },
                        offsetY: -20,
                        style: {
                            fontSize: '12px',
                            colors: ["#304758"]
                        }
                    },
                    colors: ['#764ba2'],
                    xaxis: {
                        categories: dates,
                        position: 'bottom',
                    },
                    yaxis: {
                        title: {
                            text: 'Traffic'
                        },
                        labels: {
                            formatter: function(val) {
                                return formatBytesPlain(val);
                            }
                        }
                    },
                    annotations: thresholdLineValue ? {
                        yaxis: [{
                            y: thresholdLineValue,
                            borderColor: '#FF0000',
                            strokeDashArray: 5,
                            label: {
                                borderColor: '#FF0000',
                                style: {
                                    color: '#fff',
                                    background: '#FF0000',
                                },
                                text: 'Threshold: ' + formatBytesPlain(thresholdLineValue)
                            }
                        }]
                    } : {}
                };
                dailyChart = new ApexCharts(document.querySelector("#dailyChart"), dailyOptions);
                dailyChart.render();
            }
        }

        // Auto refresh every 60 seconds
        setInterval(loadData, 60000);
        
        // WebSocket connection for real-time updates
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        const ws = new WebSocket(protocol + '//' + window.location.host + '/ws');
        
        ws.onmessage = function(event) {
            console.log('Received update notification:', event.data);
            loadData(); // Reload data immediately on update notification
        };
        
        ws.onclose = function() {
            console.log('WebSocket disconnected, falling back to polling');
        };
        
        ws.onerror = function(error) {
            console.error('WebSocket error:', error);
        };
        
        // Initial load
        loadData();
    </script>
</body>
</html>`

	if userInfoHTML != "" {
		html = strings.Replace(html, "<body>", "<body>"+userInfoHTML, 1)
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

func getTrafficData(c *gin.Context) {
	data, err := storage.LoadData(globalDataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Calculate cumulative traffic for current month only
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	var cumulative uint64
	chartData := make([]ChartDataPoint, 0, len(data.Records))

	for _, record := range data.Records {
		// Only include records for the monitored interface
		if record.Interface != globalInterface {
			continue
		}

		// Only include records from current month
		if record.EndTime.Before(monthStart) {
			continue
		}

		if record.BytesSent > 0 {
			cumulative += record.BytesSent
			chartData = append(chartData, ChartDataPoint{
				Timestamp: record.EndTime.Format(time.RFC3339),
				Bytes:     cumulative, // Use cumulative value instead of delta
				MB:        float64(cumulative) / (1024 * 1024),
			})
		}
	}

	c.JSON(http.StatusOK, chartData)
}

type DailyDataPoint struct {
	Date  string  `json:"date"`
	Bytes uint64  `json:"bytes"`
	MB    float64 `json:"mb"`
}

func getDailyTrafficData(c *gin.Context) {
	data, err := storage.LoadData(globalDataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Calculate date range: last month's 1st day to today
	now := time.Now()
	lastMonth := now.AddDate(0, -1, 0)
	startDate := time.Date(lastMonth.Year(), lastMonth.Month(), 1, 0, 0, 0, 0, now.Location())

	// Aggregate delta values by day
	dailyMap := make(map[string]uint64)

	for _, record := range data.Records {
		// Only include records for the monitored interface
		if record.Interface != globalInterface {
			continue
		}

		// Only include records from last month's 1st day onwards
		if record.EndTime.Before(startDate) {
			continue
		}

		if record.BytesSent > 0 {
			// Use local date components
			dateKey := record.EndTime.Format("2006-01-02")
			dailyMap[dateKey] += record.BytesSent
		}
	}

	// Convert map to sorted array
	dates := make([]string, 0, len(dailyMap))
	for date := range dailyMap {
		dates = append(dates, date)
	}

	// Sort dates
	for i := 0; i < len(dates); i++ {
		for j := i + 1; j < len(dates); j++ {
			if dates[i] > dates[j] {
				dates[i], dates[j] = dates[j], dates[i]
			}
		}
	}

	// Build result array
	result := make([]DailyDataPoint, 0, len(dates))
	for _, date := range dates {
		bytes := dailyMap[date]
		result = append(result, DailyDataPoint{
			Date:  date,
			Bytes: bytes,
			MB:    float64(bytes) / (1024 * 1024),
		})
	}

	c.JSON(http.StatusOK, result)
}

func getStats(c *gin.Context) {
	data, err := storage.LoadData(globalDataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var totalBytes uint64
	var monthBytes uint64
	var todayBytes uint64
	var totalRecords int
	var lastUpdate string
	var lastRecordEnd time.Time

	for _, record := range data.Records {
		// Only count records for the monitored interface
		if record.Interface != globalInterface {
			continue
		}

		totalRecords++
		totalBytes += record.BytesSent
		if record.StartTime.After(monthStart) || record.StartTime.Equal(monthStart) {
			monthBytes += record.BytesSent
		}
		if record.StartTime.After(todayStart) || record.StartTime.Equal(todayStart) {
			todayBytes += record.BytesSent
		}
		if record.EndTime.After(lastRecordEnd) {
			lastRecordEnd = record.EndTime
		}
	}

	if !lastRecordEnd.IsZero() {
		lastUpdate = lastRecordEnd.Format("01/02 15:04")
	} else {
		lastUpdate = "N/A"
	}

	c.JSON(http.StatusOK, gin.H{
		"total_records": totalRecords,
		"total_bytes":   totalBytes,
		"month_bytes":   monthBytes,
		"today_bytes":   todayBytes,
		"last_update":   lastUpdate,
		"threshold":     globalThreshold,
		"volume":        globalVolume,
		"slack_enabled": globalSlackEnabled,
	})
}

func getRecentRecords(c *gin.Context) {
	data, err := storage.LoadData(globalDataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Filter by monitored interface for consistency with dashboard stats.
	filteredRecords := make([]storage.TrafficRecord, 0, len(data.Records))
	for _, record := range data.Records {
		if record.Interface == globalInterface {
			filteredRecords = append(filteredRecords, record)
		}
	}

	// Get last 5 records
	start := len(filteredRecords) - 5
	if start < 0 {
		start = 0
	}

	recentRecords := append([]storage.TrafficRecord(nil), filteredRecords[start:]...)

	// Reverse to show most recent first
	for i, j := 0, len(recentRecords)-1; i < j; i, j = i+1, j-1 {
		recentRecords[i], recentRecords[j] = recentRecords[j], recentRecords[i]
	}

	c.JSON(http.StatusOK, recentRecords)
}

func handleWebSocket(c *gin.Context) {
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// Register client
	wsClientsMu.Lock()
	wsClients[conn] = true
	wsClientsMu.Unlock()

	log.Printf("WebSocket client connected (total: %d)", len(wsClients))

	// Keep connection alive with ping/pong
	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	// Read messages from client (for connection keepalive)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}

	// Unregister client
	wsClientsMu.Lock()
	delete(wsClients, conn)
	wsClientsMu.Unlock()

	log.Printf("WebSocket client disconnected (total: %d)", len(wsClients))
}

func handleBroadcast() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-wsBroadcast:
			// Traffic update notification
			notifyClients()
		case <-ticker.C:
			// Send ping every 30 seconds (keepalive)
			sendPing()
		}
	}
}

func notifyClients() {
	wsClientsMu.Lock()
	defer wsClientsMu.Unlock()

	message := map[string]interface{}{
		"type":      "update",
		"timestamp": time.Now().Format(time.RFC3339),
	}

	for client := range wsClients {
		err := client.WriteJSON(message)
		if err != nil {
			log.Printf("WebSocket write error: %v", err)
			client.Close()
			delete(wsClients, client)
		}
	}

	if len(wsClients) > 0 {
		log.Printf("Notified %d WebSocket client(s) of data update", len(wsClients))
	}
}

func sendPing() {
	wsClientsMu.Lock()
	defer wsClientsMu.Unlock()

	for client := range wsClients {
		err := client.WriteMessage(websocket.PingMessage, []byte{})
		if err != nil {
			client.Close()
			delete(wsClients, client)
		}
	}
}

// NotifyDataUpdate is called when traffic data is updated
func NotifyDataUpdate() {
	select {
	case wsBroadcast <- true:
	default:
	}
}

func getActionsLog(c *gin.Context) {
	logFile := globalActionsLogFile
	if logFile == "" {
		logFile = filepath.Join("data", "actions.log")
	}

	// Check if log file exists
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		c.JSON(http.StatusOK, gin.H{
			"exists":  false,
			"content": "",
		})
		return
	}

	// Read log file
	content, err := os.ReadFile(logFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to read actions log",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"exists":  true,
		"content": string(content),
	})
}

func isAllowedWebSocketOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Allow non-browser clients that do not send Origin.
		return true
	}

	originURL, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if originURL.Scheme != "http" && originURL.Scheme != "https" {
		return false
	}

	return strings.EqualFold(originURL.Host, r.Host)
}
