package units

import "testing"

func TestParseVolume(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantBytes uint64
		wantErr   bool
	}{
		{name: "gigabytes", input: "1G", wantBytes: 1024 * 1024 * 1024},
		{name: "terabytes", input: "2TB", wantBytes: 2 * 1024 * 1024 * 1024 * 1024},
		{name: "megabytes", input: "500M", wantBytes: 500 * 1024 * 1024},
		{name: "whitespace", input: " 10G ", wantBytes: 10 * 1024 * 1024 * 1024},
		{name: "invalid", input: "bad", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseVolume(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseVolume(%q) expected error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVolume(%q) = %v", tt.input, err)
			}
			if got != tt.wantBytes {
				t.Fatalf("ParseVolume(%q) = %d, want %d", tt.input, got, tt.wantBytes)
			}
		})
	}
}

func TestFormatVolume(t *testing.T) {
	tests := []struct {
		name  string
		input uint64
		want  string
	}{
		{name: "bytes", input: 500, want: "500"},
		{name: "megabytes", input: 1024 * 1024 * 2, want: "2M"},
		{name: "gigabytes", input: 1024 * 1024 * 1024 * 3, want: "3G"},
		{name: "terabytes", input: 1024 * 1024 * 1024 * 1024 * 2, want: "2T"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatVolume(tt.input); got != tt.want {
				t.Fatalf("FormatVolume(%d) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
