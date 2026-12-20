package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLucxAcmeValidPortRejectsOctalAndInvalidPorts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("requires bash")
	}

	scriptPath, err := filepath.Abs(filepath.Join("bin", "lucx-acme.sh"))
	if err != nil {
		t.Fatalf("resolve script path: %v", err)
	}

	cases := []struct {
		port string
		want bool
	}{
		{"1", true},
		{"443", true},
		{"29380", true},
		{"65535", true},
		{"80", false},
		{"0", false},
		{"080", false},
		{"0100", false},
		{"00443", false},
		{"65536", false},
		{"-1", false},
		{"abc", false},
		{"", false},
	}

	for _, tc := range cases {
		t.Run("port_"+tc.port, func(t *testing.T) {
			cmd := exec.Command(bash, "-c", `source "$1" && lucx_acme_valid_port "$2"`, "_", scriptPath, tc.port)
			out, runErr := cmd.CombinedOutput()
			if len(strings.TrimSpace(string(out))) > 0 {
				t.Fatalf("port %q produced unexpected output/stderr: %q", tc.port, string(out))
			}
			got := runErr == nil
			if got != tc.want {
				t.Fatalf("lucx_acme_valid_port(%q) = %v, want %v", tc.port, got, tc.want)
			}
		})
	}
}
