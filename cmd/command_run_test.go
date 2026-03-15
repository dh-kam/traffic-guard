package cmd

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/dh-kam/traffic-guard/internal/recorder"
)

type stubDaemonRunner struct {
	runCalled         bool
	notifierSet       bool
	notifierTriggered bool
}

func (s *stubDaemonRunner) Run() {
	s.runCalled = true
	if s.notifierSet {
		s.notifierTriggered = true
	}
}

func (s *stubDaemonRunner) SetUpdateNotifier(fn func()) {
	s.notifierSet = fn != nil
	if fn != nil {
		fn()
	}
}

type stubWebServer struct {
	runCalled       bool
	lastAddr        string
	notifyTriggered bool
	runErr          error
}

func (s *stubWebServer) Run(addr string) error {
	s.runCalled = true
	s.lastAddr = addr
	return s.runErr
}

func (s *stubWebServer) NotifyDataUpdate() {
	s.notifyTriggered = true
}

type fatalSignal struct {
	message string
}

func withFatalTrap(t *testing.T) {
	t.Helper()

	previous := fatalf
	fatalf = func(format string, args ...any) {
		panic(fatalSignal{message: fmt.Sprintf(format, args...)})
	}
	t.Cleanup(func() {
		fatalf = previous
	})
}

func captureFatalMessage(t *testing.T, fn func()) string {
	t.Helper()

	defer func() {
		if recovered := recover(); recovered != nil {
			if _, ok := recovered.(fatalSignal); !ok {
				panic(recovered)
			}
		}
	}()

	var message string
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				signal, ok := recovered.(fatalSignal)
				if !ok {
					panic(recovered)
				}
				message = signal.message
			}
		}()
		fn()
	}()

	return message
}

func withEnglishCommands(t *testing.T) {
	t.Helper()

	previous := i18n.CurrentLanguage()
	t.Cleanup(func() {
		_ = i18n.SetLanguage(previous)
	})
	if err := i18n.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage(en) failed: %v", err)
	}
}

func setCommandFlagForTest(t *testing.T, cmdName string, value string) {
	t.Helper()

	flag := recordCmd.Flags().Lookup(cmdName)
	if flag == nil {
		t.Fatalf("flag %q not found", cmdName)
	}
	previous := flag.Value.String()
	if err := flag.Value.Set(value); err != nil {
		t.Fatalf("failed to set flag %q: %v", cmdName, err)
	}
	t.Cleanup(func() {
		if err := flag.Value.Set(previous); err != nil {
			t.Fatalf("failed to restore flag %q: %v", cmdName, err)
		}
	})
}

func TestRecordCommandPassesParsedConfigToRecorder(t *testing.T) {
	withEnglishCommands(t)
	setRootFlagForTest(t, "interface", "wlan0")
	setCommandFlagForTest(t, "output", "capture.json")
	setCommandFlagForTest(t, "duration", "2m")
	setCommandFlagForTest(t, "interval", "15s")
	setCommandFlagForTest(t, "time-multiplier", "3.5")
	setCommandFlagForTest(t, "data-multiplier", "1.5")

	previous := recordTraffic
	var captured recorder.RecordConfig
	recordTraffic = func(cfg recorder.RecordConfig) error {
		captured = cfg
		return nil
	}
	t.Cleanup(func() {
		recordTraffic = previous
	})

	recordCmd.Run(recordCmd, nil)

	if captured.OutputFile != "capture.json" {
		t.Fatalf("OutputFile = %q, want %q", captured.OutputFile, "capture.json")
	}
	if captured.Duration.String() != "2m0s" {
		t.Fatalf("Duration = %v, want 2m0s", captured.Duration)
	}
	if captured.Interval.String() != "15s" {
		t.Fatalf("Interval = %v, want 15s", captured.Interval)
	}
	if captured.TimeMultiplier != 3.5 || captured.DataMultiplier != 1.5 {
		t.Fatalf("unexpected multipliers: %#v", captured)
	}
	if captured.Interface != "wlan0" {
		t.Fatalf("Interface = %q, want %q", captured.Interface, "wlan0")
	}
}

func TestRecordCommandFailsForInvalidDuration(t *testing.T) {
	withEnglishCommands(t)
	setCommandFlagForTest(t, "duration", "not-a-duration")

	withFatalTrap(t)
	if message := captureFatalMessage(t, func() {
		recordCmd.Run(recordCmd, nil)
	}); message == "" {
		t.Fatal("expected fatal for invalid duration")
	}
}

func TestRecordCommandFailsWhenRecorderReturnsError(t *testing.T) {
	withEnglishCommands(t)
	setCommandFlagForTest(t, "duration", "1m")
	setCommandFlagForTest(t, "interval", "10s")

	previous := recordTraffic
	recordTraffic = func(cfg recorder.RecordConfig) error {
		return errors.New("record failed")
	}
	t.Cleanup(func() {
		recordTraffic = previous
	})

	withFatalTrap(t)
	if message := captureFatalMessage(t, func() {
		recordCmd.Run(recordCmd, nil)
	}); message == "" {
		t.Fatal("expected fatal for recorder failure")
	}
}

func TestDaemonCommandBuildsRunnerAndExecutesIt(t *testing.T) {
	withEnglishCommands(t)
	setRootFlagForTest(t, "interface", "eth1")
	setRootFlagForTest(t, "interval", "30s")
	setRootFlagForTest(t, "data-file", "daemon.json")
	setRootFlagForTest(t, "actions-dir", "actions")
	setRootFlagForTest(t, "threshold", "0.5")
	setRootFlagForTest(t, "volume", "2G")
	t.Setenv("SLACK_WEBHOOK_URL", "https://hooks.slack.test/123")

	previous := newDaemonRunner
	stub := &stubDaemonRunner{}
	var captured Config
	newDaemonRunner = func(cfg Config) daemonRunner {
		captured = cfg
		return stub
	}
	t.Cleanup(func() {
		newDaemonRunner = previous
	})

	daemonCmd.Run(daemonCmd, nil)

	if !stub.runCalled {
		t.Fatal("daemon runner Run was not called")
	}
	if captured.NetworkInterface != "eth1" || captured.Volume != "2G" {
		t.Fatalf("unexpected daemon config: %#v", captured)
	}
}

func TestDaemonCommandFailsForInvalidVolume(t *testing.T) {
	withEnglishCommands(t)
	setRootFlagForTest(t, "volume", "invalid")

	withFatalTrap(t)
	if message := captureFatalMessage(t, func() {
		daemonCmd.Run(daemonCmd, nil)
	}); message == "" {
		t.Fatal("expected fatal for invalid volume")
	}
}

func TestWebCommandBuildsServerAndDaemonAndWiresNotifier(t *testing.T) {
	withEnglishCommands(t)
	setRootFlagForTest(t, "interface", "eth2")
	setRootFlagForTest(t, "interval", "45s")
	setRootFlagForTest(t, "data-file", "web.json")
	setRootFlagForTest(t, "actions-dir", "actions-web")
	setRootFlagForTest(t, "threshold", "0.75")
	setRootFlagForTest(t, "volume", "3G")
	previousAddr := webAddr
	webAddr = "127.0.0.1:18080"
	t.Cleanup(func() {
		webAddr = previousAddr
	})
	t.Setenv("SLACK_WEBHOOK_URL", "https://hooks.slack.test/456")

	previousDaemonRunner := newDaemonRunner
	previousWebServer := newWebServer
	stubDaemon := &stubDaemonRunner{}
	stubServer := &stubWebServer{}
	var daemonCfg Config
	var serverCfg Config
	var serverVolume uint64
	var serverSlack bool

	newDaemonRunner = func(cfg Config) daemonRunner {
		daemonCfg = cfg
		return stubDaemon
	}
	newWebServer = func(cfg Config, volume uint64, slackEnabled bool) webServer {
		serverCfg = cfg
		serverVolume = volume
		serverSlack = slackEnabled
		return stubServer
	}
	t.Cleanup(func() {
		newDaemonRunner = previousDaemonRunner
		newWebServer = previousWebServer
	})

	webCmd.Run(webCmd, nil)

	deadline := time.Now().Add(time.Second)
	for !stubServer.runCalled && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if !stubDaemon.runCalled {
		t.Fatal("daemon runner Run was not called")
	}
	if !stubDaemon.notifierSet || !stubServer.notifyTriggered {
		t.Fatal("web notifier was not wired to daemon")
	}
	if !stubServer.runCalled || stubServer.lastAddr != "127.0.0.1:18080" {
		t.Fatalf("unexpected web server run state: %#v", stubServer)
	}
	if daemonCfg.NetworkInterface != "eth2" || serverCfg.DataFile != "web.json" {
		t.Fatalf("unexpected configs: daemon=%#v server=%#v", daemonCfg, serverCfg)
	}
	if serverVolume == 0 || !serverSlack {
		t.Fatalf("unexpected server wiring: volume=%d slack=%v", serverVolume, serverSlack)
	}
}

func TestWebCommandFailsWhenServerRunReturnsError(t *testing.T) {
	withEnglishCommands(t)
	setRootFlagForTest(t, "volume", "1G")

	previousDaemonRunner := newDaemonRunner
	previousWebServer := newWebServer
	newDaemonRunner = func(cfg Config) daemonRunner {
		return &stubDaemonRunner{}
	}
	newWebServer = func(cfg Config, volume uint64, slackEnabled bool) webServer {
		return &stubWebServer{runErr: errors.New("listen failed")}
	}
	t.Cleanup(func() {
		newDaemonRunner = previousDaemonRunner
		newWebServer = previousWebServer
	})

	done := make(chan string, 1)
	previousFatal := fatalf
	fatalf = func(format string, args ...any) {
		done <- fmt.Sprintf(format, args...)
	}
	t.Cleanup(func() {
		fatalf = previousFatal
	})

	webCmd.Run(webCmd, nil)

	select {
	case message := <-done:
		if message == "" {
			t.Fatal("expected fatal message from web server failure")
		}
	case <-time.After(time.Second):
		t.Fatal("expected web command to report server startup failure")
	}
}
