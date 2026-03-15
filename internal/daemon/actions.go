package daemon

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dh-kam/traffic-guard/internal/units"
)

// Default timeout for action script execution
const defaultActionTimeout = 5 * time.Minute

// Shell executable for action scripts
// Use /bin/sh for POSIX compatibility (available on all Unix-like systems)
const defaultShellPath = "/bin/sh"

// shellActionExecutor executes shell scripts in actionsDir when thresholds are hit.
type shellActionExecutor struct{}

func (e *shellActionExecutor) ExecuteActions(dataFile, actionsDir, iface string, currentTxBytes uint64, threshold float64, volume uint64) error {
	// Keep behavior aligned with the previous direct daemon implementation.
	if actionsDir == "" {
		log.Printf("Actions directory not configured (skipping actions)")
		return nil
	}
	if _, err := os.Stat(actionsDir); os.IsNotExist(err) {
		log.Printf("Actions directory not found: %s (skipping actions)", actionsDir)
		return nil
	}

	pattern := filepath.Join(actionsDir, "*.sh")
	scripts, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	if len(scripts) == 0 {
		log.Printf("No action scripts found in %s", actionsDir)
		return nil
	}

	dataDir := filepath.Dir(dataFile)
	if dataDir == "." || dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Printf("Warning: Failed to ensure data directory: %v", err)
	}
	logFile := filepath.Join(dataDir, "actions.log")

	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("Warning: Failed to open action log file: %v", err)
		// Continue without logging to file
		f = nil
	} else {
		defer f.Close()
	}

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	separator := strings.Repeat("=", 80)
	logMsg := fmt.Sprintf("\n%s\n[%s] Threshold exceeded - Executing %d action script(s)\n%s\n",
		separator, timestamp, len(scripts), separator)

	log.Print(logMsg)
	if f != nil {
		_, _ = f.WriteString(logMsg)
	}

	// Execute each script
	for _, script := range scripts {
		scriptName := filepath.Base(script)
		startMsg := fmt.Sprintf("\n[%s] >>> Running: %s\n", time.Now().Format("2006-01-02 15:04:05"), scriptName)
		outputStartMsg := "--- Script Output Start ---\n"

		log.Print(startMsg)
		log.Print(outputStartMsg)
		if f != nil {
			_, _ = f.WriteString(startMsg)
			_, _ = f.WriteString(outputStartMsg)
		}

		// Create context with timeout to prevent hung scripts
		ctx, cancel := context.WithTimeout(context.Background(), defaultActionTimeout)
		defer cancel()

		cmd := exec.CommandContext(ctx, defaultShellPath, script)

		// Set environment variables for the script.
		cmd.Env = os.Environ()
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_INTERFACE=%s", iface))
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_THRESHOLD=%f", threshold))
		cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_GUARD_CURRENT_TX=%d", currentTxBytes))
		if volume > 0 {
			volumeStr := units.FormatVolume(volume)
			cmd.Env = append(cmd.Env, fmt.Sprintf("TRAFFIC_VOLUME=%s", volumeStr))
		}

		output, err := cmd.CombinedOutput()
		if len(output) > 0 {
			log.Printf("%s", string(output))
			if f != nil {
				_, _ = f.WriteString(string(output))
				if !strings.HasSuffix(string(output), "\n") {
					_, _ = f.WriteString("\n")
				}
			}
		}

		outputEndMsg := "--- Script Output End ---\n"
		log.Print(outputEndMsg)
		if f != nil {
			_, _ = f.WriteString(outputEndMsg)
		}

		if err != nil {
			errMsg := fmt.Sprintf("[%s] ❌ Error executing %s: %v\n\n",
				time.Now().Format("2006-01-02 15:04:05"), scriptName, err)
			log.Print(errMsg)
			if f != nil {
				_, _ = f.WriteString(errMsg)
			}
			continue
		}

		successMsg := fmt.Sprintf("[%s] ✓ Successfully executed: %s\n\n",
			time.Now().Format("2006-01-02 15:04:05"), scriptName)
		log.Print(successMsg)
		if f != nil {
			_, _ = f.WriteString(successMsg)
		}
	}

	completionMsg := fmt.Sprintf("\n%s\n[%s] All action scripts completed\n%s\n\n",
		separator, time.Now().Format("2006-01-02 15:04:05"), separator)
	log.Print(completionMsg)
	if f != nil {
		_, _ = f.WriteString(completionMsg)
	}

	return nil
}
