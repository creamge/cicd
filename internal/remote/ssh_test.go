package remote

import (
	"os"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	tests := []struct {
		input string
		want  string
	}{
		{"~/.ssh/id_rsa", home + "/.ssh/id_rsa"},
		{"/absolute/path", "/absolute/path"},
		{"", ""},
		{"relative/path", "relative/path"},
	}
	for _, tt := range tests {
		got := expandHome(tt.input)
		if got != tt.want {
			t.Errorf("expandHome(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestShellSingleQuote(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"simple", "'simple'"},
		{"it's", "'it'\\''s'"},
		{"a'b'c", "'a'\\''b'\\''c'"},
	}
	for _, tt := range tests {
		got := shellSingleQuote(tt.input)
		if got != tt.want {
			t.Errorf("shellSingleQuote(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
