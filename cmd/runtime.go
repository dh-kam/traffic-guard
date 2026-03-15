package cmd

import (
	"log"

	"github.com/dh-kam/traffic-guard/internal/daemon"
	"github.com/dh-kam/traffic-guard/internal/recorder"
	"github.com/dh-kam/traffic-guard/internal/web"
)

type daemonRunner interface {
	Run()
	SetUpdateNotifier(func())
}

type webServer interface {
	Run(addr string) error
	NotifyDataUpdate()
}

var (
	fatalf = func(format string, args ...any) {
		log.Fatalf(format, args...)
	}

	newDaemonRunner = func(cfg Config) daemonRunner {
		return daemon.New(cfg.NetworkInterface, cfg.CheckInterval, cfg.DataFile, cfg.ActionsDir, cfg.Threshold, cfg.Volume)
	}

	newWebServer = func(cfg Config, volume uint64, slackEnabled bool) webServer {
		return web.NewServer(cfg.DataFile, cfg.NetworkInterface, cfg.Threshold, volume, slackEnabled)
	}

	recordTraffic = recorder.RecordTraffic
)
