package web

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/storage"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// WebSocket configuration constants
const (
	wsPingInterval       = 30 * time.Second // Ping interval for keepalive
	wsReadTimeout        = 60 * time.Second // Read timeout for WebSocket connections
)

type Server struct {
	dataFile       string
	iface          string
	threshold      float64
	volume         uint64
	trafficLoader  TrafficDataLoader
	actionsLogFile string
	slackEnabled   bool
	auth           *AuthManager

	wsClients          map[*websocket.Conn]bool
	wsClientsMu        sync.Mutex
	wsBroadcast        chan struct{}
	wsUpgrader         websocket.Upgrader
	broadcastStartOnce sync.Once
	broadcastStopOnce  sync.Once
	broadcastStarted   bool
	broadcastStop      chan struct{}
	broadcastDone      chan struct{}
}

type TrafficDataLoader interface {
	LoadData(dataFile string) (*storage.TrafficData, error)
}

type storageTrafficDataLoader struct{}

func (storageTrafficDataLoader) LoadData(dataFile string) (*storage.TrafficData, error) {
	return storage.LoadData(dataFile)
}

type ChartDataPoint struct {
	Timestamp string  `json:"x"`
	Bytes     uint64  `json:"y"`
	MB        float64 `json:"mb"`
}

func NewServer(dataFile, iface string, threshold float64, volume uint64, slackEnabled bool) *Server {
	return NewServerWithDeps(dataFile, iface, threshold, volume, slackEnabled, NewAuthManagerFromEnv(), storageTrafficDataLoader{})
}

func NewServerWithAuth(dataFile, iface string, threshold float64, volume uint64, slackEnabled bool, auth *AuthManager) *Server {
	return NewServerWithDeps(dataFile, iface, threshold, volume, slackEnabled, auth, storageTrafficDataLoader{})
}

func NewServerWithDeps(dataFile, iface string, threshold float64, volume uint64, slackEnabled bool, auth *AuthManager, loader TrafficDataLoader) *Server {
	dataDir := filepath.Dir(dataFile)
	if dataDir == "." || dataDir == "" {
		dataDir = "data"
	}
	if auth == nil {
		auth = &AuthManager{}
	}
	if loader == nil {
		loader = storageTrafficDataLoader{}
	}

	return &Server{
		dataFile:       dataFile,
		iface:          iface,
		threshold:      threshold,
		volume:         volume,
		trafficLoader:  loader,
		actionsLogFile: filepath.Join(dataDir, "actions.log"),
		slackEnabled:   slackEnabled,
		auth:           auth,
		wsClients:      make(map[*websocket.Conn]bool),
		wsBroadcast:    make(chan struct{}, 1),
		broadcastStop:  make(chan struct{}),
		broadcastDone:  make(chan struct{}),
		wsUpgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return isAllowedWebSocketOrigin(r)
			},
		},
	}
}

func (s *Server) Handler() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	s.auth.RegisterRoutes(r)
	r.StaticFS("/assets", http.FS(staticFS))

	// Protected routes
	protected := r.Group("/")
	protected.Use(s.auth.Middleware())
	{
		protected.GET("/", s.serveIndex)
		protected.GET("/api/traffic", s.getTrafficData)
		protected.GET("/api/daily", s.getDailyTrafficData)
		protected.GET("/api/stats", s.getStats)
		protected.GET("/api/recent", s.getRecentRecords)
		protected.GET("/api/actions-log", s.getActionsLog)
		protected.GET("/ws", s.handleWebSocket)

		// Serve embedded resource files.
		protected.StaticFS("/resources", http.FS(resourcesFS))
	}

	return r
}

func (s *Server) Run(addr string) error {
	s.startBroadcastLoop()
	defer s.Close()

	r := s.Handler()
	log.Printf(i18n.T("cmd.web.log_start"), addr)
	if s.auth.Enabled() {
		log.Println(i18n.T("cmd.web.auth_enabled"))
	} else {
		log.Println(i18n.T("cmd.web.auth_disabled"))
		if isPublicBindAddress(addr) {
			log.Println(i18n.T("cmd.web.public_bind_warning"))
			log.Println(i18n.T("cmd.web.public_bind_hint"))
		}
	}
	return r.Run(addr)
}

func StartServer(addr, dataFile, iface string, threshold float64, volume uint64, slackEnabled bool) error {
	return NewServer(dataFile, iface, threshold, volume, slackEnabled).Run(addr)
}

func (s *Server) serveIndex(c *gin.Context) {
	var data dashboardTemplateData
	if s.auth.Enabled() {
		user := s.auth.GetCurrentUser(c)
		if user != nil {
			providerIcon := "🔑"
			if user.Provider == "github" {
				providerIcon = "🐙"
			} else if user.Provider == "google" {
				providerIcon = "🔵"
			}
			data.User = &dashboardUserView{
				Name:         user.Name,
				ProviderIcon: providerIcon,
			}
		}
	}

	content, err := renderTemplate("dashboard.html", data)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to render dashboard")
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
}

func (s *Server) getTrafficData(c *gin.Context) {
	data, err := s.trafficLoader.LoadData(s.dataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Calculate cumulative traffic for current month only
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	records := storage.FilterRecordsByInterfaceSince(data.Records, s.iface, monthStart)

	var cumulative uint64
	chartData := make([]ChartDataPoint, 0, len(records))

	for _, record := range records {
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

func (s *Server) getDailyTrafficData(c *gin.Context) {
	data, err := s.trafficLoader.LoadData(s.dataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Calculate date range: last month's 1st day to today
	now := time.Now()
	lastMonth := now.AddDate(0, -1, 0)
	startDate := time.Date(lastMonth.Year(), lastMonth.Month(), 1, 0, 0, 0, 0, now.Location())
	filtered := storage.FilterRecordsByInterface(data.Records, s.iface)

	// Aggregate delta values by day
	dailyMap := make(map[string]uint64)

	for _, record := range filtered {
		// Only include records from last month's 1st day onwards
		if !storage.RecordEndsOnOrAfter(record, startDate) {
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

	sort.Strings(dates)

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

func (s *Server) getStats(c *gin.Context) {
	data, err := s.trafficLoader.LoadData(s.dataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	now := time.Now()
	var lastUpdate string
	summary := storage.SummarizeRecordsForInterface(data.Records, s.iface, now)

	if !summary.LastRecordEnd.IsZero() {
		lastUpdate = summary.LastRecordEnd.Format("01/02 15:04")
	} else {
		lastUpdate = "N/A"
	}

	c.JSON(http.StatusOK, gin.H{
		"total_records": summary.TotalRecords,
		"total_bytes":   summary.TotalBytes,
		"month_bytes":   summary.MonthBytes,
		"today_bytes":   summary.TodayBytes,
		"last_update":   lastUpdate,
		"threshold":     s.threshold,
		"volume":        s.volume,
		"slack_enabled": s.slackEnabled,
	})
}

func (s *Server) getRecentRecords(c *gin.Context) {
	data, err := s.trafficLoader.LoadData(s.dataFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Filter by monitored interface for consistency with dashboard stats.
	filteredRecords := storage.FilterRecordsByInterface(data.Records, s.iface)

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

func (s *Server) handleWebSocket(c *gin.Context) {
	conn, err := s.wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// Register client
	s.wsClientsMu.Lock()
	s.wsClients[conn] = true
	clientCount := len(s.wsClients)
	s.wsClientsMu.Unlock()

	log.Printf("WebSocket client connected (total: %d)", clientCount)

	// Keep connection alive with ping/pong
	conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
		return nil
	})

	// Read messages from client (for connection keepalive)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}

	// Unregister client
	s.wsClientsMu.Lock()
	delete(s.wsClients, conn)
	clientCount = len(s.wsClients)
	s.wsClientsMu.Unlock()

	log.Printf("WebSocket client disconnected (total: %d)", clientCount)
}

func (s *Server) handleBroadcast() {
	defer close(s.broadcastDone)

	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.broadcastStop:
			return
		case <-s.wsBroadcast:
			// Traffic update notification
			s.notifyClients()
		case <-ticker.C:
			// Send ping every wsPingInterval (keepalive)
			s.sendPing()
		}
	}
}

func (s *Server) notifyClients() {
	s.wsClientsMu.Lock()
	defer s.wsClientsMu.Unlock()

	message := map[string]interface{}{
		"type":      "update",
		"timestamp": time.Now().Format(time.RFC3339),
	}

	for client := range s.wsClients {
		err := client.WriteJSON(message)
		if err != nil {
			log.Printf("WebSocket write error: %v", err)
			client.Close()
			delete(s.wsClients, client)
		}
	}

	if len(s.wsClients) > 0 {
		log.Printf("Notified %d WebSocket client(s) of data update", len(s.wsClients))
	}
}

func (s *Server) sendPing() {
	s.wsClientsMu.Lock()
	defer s.wsClientsMu.Unlock()

	for client := range s.wsClients {
		err := client.WriteMessage(websocket.PingMessage, []byte{})
		if err != nil {
			client.Close()
			delete(s.wsClients, client)
		}
	}
}

// NotifyDataUpdate is called when traffic data is updated
func (s *Server) NotifyDataUpdate() {
	select {
	case <-s.broadcastStop:
		return
	default:
	}

	select {
	case s.wsBroadcast <- struct{}{}:
	case <-s.broadcastStop:
	default:
	}
}

func (s *Server) startBroadcastLoop() {
	s.broadcastStartOnce.Do(func() {
		s.broadcastStarted = true
		go s.handleBroadcast()
	})
}

func (s *Server) Close() {
	if !s.broadcastStarted {
		return
	}

	s.broadcastStopOnce.Do(func() {
		close(s.broadcastStop)
		<-s.broadcastDone

		s.wsClientsMu.Lock()
		defer s.wsClientsMu.Unlock()
		for client := range s.wsClients {
			client.Close()
			delete(s.wsClients, client)
		}
	})
}

func (s *Server) getActionsLog(c *gin.Context) {
	logFile := s.actionsLogFile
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

func isPublicBindAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return true
	}

	host = strings.TrimSpace(strings.Trim(host, "[]"))
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return false
	case "", "0.0.0.0", "::":
		return true
	default:
		return true
	}
}
