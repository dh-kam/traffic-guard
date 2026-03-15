package cmd

import "testing"

func TestWebAddrDefaultIsLocalhostOnly(t *testing.T) {
	flag := webCmd.Flags().Lookup("addr")
	if flag == nil {
		t.Fatal("addr flag not found")
	}

	if flag.DefValue != "127.0.0.1:8080" {
		t.Fatalf("addr default = %q, want %q", flag.DefValue, "127.0.0.1:8080")
	}
}
