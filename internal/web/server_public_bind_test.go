package web

import "testing"

func TestIsPublicBindAddress(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{addr: "127.0.0.1:8080", want: false},
		{addr: "localhost:8080", want: false},
		{addr: "[::1]:8080", want: false},
		{addr: "0.0.0.0:8080", want: true},
		{addr: ":8080", want: true},
		{addr: "[::]:8080", want: true},
	}

	for _, tt := range tests {
		if got := isPublicBindAddress(tt.addr); got != tt.want {
			t.Fatalf("isPublicBindAddress(%q) = %v, want %v", tt.addr, got, tt.want)
		}
	}
}
