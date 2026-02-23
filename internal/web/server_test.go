package web

import (
	"net/http/httptest"
	"testing"
)

func TestIsAllowedWebSocketOrigin(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{
			name: "missing origin header",
			host: "localhost:8080",
			want: true,
		},
		{
			name:   "same host with http origin",
			host:   "localhost:8080",
			origin: "http://localhost:8080",
			want:   true,
		},
		{
			name:   "same host with https origin",
			host:   "dashboard.example.com",
			origin: "https://dashboard.example.com",
			want:   true,
		},
		{
			name:   "different host origin",
			host:   "localhost:8080",
			origin: "http://evil.example.com",
			want:   false,
		},
		{
			name:   "malformed origin",
			host:   "localhost:8080",
			origin: "://bad-origin",
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://"+tt.host+"/ws", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}

			got := isAllowedWebSocketOrigin(req)
			if got != tt.want {
				t.Fatalf("isAllowedWebSocketOrigin() = %v, want %v", got, tt.want)
			}
		})
	}
}
