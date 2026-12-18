package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestCertMenuRejectsEmptyAndPartialDomains(t *testing.T) {
	data, err := os.ReadFile("x-ui.sh")
	if err != nil {
		t.Fatalf("read x-ui.sh: %v", err)
	}
	src := string(data)
	if strings.Contains(src, `echo "$domains" | grep -qw "$domain"`) {
		t.Fatal("x-ui.sh still uses unsafe grep -qw on cert domains (empty input wipes /root/cert/)")
	}
	if strings.Count(src, `[[ -n "$domain" ]] && printf '%s\n' "$domains" | grep -Fxq -- "$domain"`) < 3 {
		t.Fatal("x-ui.sh cert revoke, force-renew, and panel-path flows must all use exact fixed-string matching")
	}

	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("requires bash")
	}
	for _, tc := range []struct {
		domain string
		want   bool
	}{
		{"example.com", true},
		{"sub.example.com", true},
		{"", false},
		{"com", false},
		{"example", false},
		{".*", false},
		{"../etc", false},
		{"example.com extra", false},
	} {
		script := `domains=$(printf 'example.com\nsub.example.com\n'); domain="$1"; [[ -n "$domain" ]] && printf '%s\n' "$domains" | grep -Fxq -- "$domain"`
		err := exec.CommandContext(t.Context(), bash, "-c", script, "test", tc.domain).Run()
		got := err == nil
		if got != tc.want {
			t.Errorf("domain match(%q) = %v, want %v", tc.domain, got, tc.want)
		}
	}
}

func TestUpdateAndInstallScriptHardening(t *testing.T) {
	updBytes, err := os.ReadFile("update.sh")
	if err != nil {
		t.Fatalf("read update.sh: %v", err)
	}
	upd := string(updBytes)
	if strings.Contains(upd, "raw.githubusercontent.com/MHSanaei/3x-ui/${script_ref}/x-ui.rc") {
		t.Fatal("update.sh still downloads Alpine x-ui.rc from upstream MHSanaei/3x-ui instead of AlexeyLCP/lucx-ui")
	}
	if !strings.Contains(upd, "raw.githubusercontent.com/AlexeyLCP/lucx-ui/${script_ref}/x-ui.rc") {
		t.Fatal("update.sh missing AlexeyLCP/lucx-ui URL for Alpine x-ui.rc")
	}
	if strings.Contains(upd, "${curl_bin} ") {
		t.Fatal("update.sh still expands unquoted ${curl_bin} instead of array \"${curl_cmd[@]}\"")
	}
	if !strings.Contains(upd, `XUI_ALLOW_UNVERIFIED_UPDATE`) {
		t.Fatal("update.sh must fail closed on missing .sha256 unless XUI_ALLOW_UNVERIFIED_UPDATE=true")
	}
	stageIdx := strings.Index(upd, `tar -xzf "${archive}" -C "${stage_dir}"`)
	stopIdx := strings.Index(upd, `Stopping x-ui...`)
	if stageIdx < 0 || stopIdx < 0 || stageIdx > stopIdx {
		t.Fatalf("update.sh must extract and verify archive in staging before stopping x-ui (stageIdx=%d, stopIdx=%d)", stageIdx, stopIdx)
	}

	instBytes, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	inst := string(instBytes)
	instStageIdx := strings.Index(inst, `tar -xzf "x-ui-linux-$(arch).tar.gz" -C "${install_stage}"`)
	instRmIdx := strings.Index(inst, `rm -rf "${xui_folder}"`)
	if instStageIdx < 0 || instRmIdx < 0 || instStageIdx > instRmIdx {
		t.Fatalf("install.sh must extract and verify archive in staging before removing existing xui_folder (stageIdx=%d, rmIdx=%d)", instStageIdx, instRmIdx)
	}
}
