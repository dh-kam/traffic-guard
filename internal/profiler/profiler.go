package profiler

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"

	_ "net/http/pprof"
)

var (
	started    sync.Once
	startedErr atomic.Pointer[error]
)

// Start starts a local pprof endpoint on the requested address.
//
// If addr is empty, profiling is not started.
func Start(addr string) error {
	if addr == "" {
		return nil
	}

	started.Do(func() {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			startedErr.Store(&err)
			return
		}

		var mux http.ServeMux
		mux.Handle("/debug/pprof/", http.DefaultServeMux)

		server := &http.Server{
			Handler: &mux,
		}

		go func() {
			_ = server.Serve(ln)
		}()
	})

	if errPtr := startedErr.Load(); errPtr != nil {
		err := *errPtr
		return fmt.Errorf("failed to start profiler on %q: %w", addr, err)
	}

	return nil
}
