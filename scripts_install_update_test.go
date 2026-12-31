package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestVerifyReleaseChecksumPolicy(t *testing.T) {
	bash := requireBash(t)

	cases := []struct {
		name      string
		tag       string
		httpCode  string
		curlRC    string
		allowEnv  string
		mismatch  bool
		malformed bool
		wantFail  bool
		wantMsg   string
		keepAsset bool
	}{
		{
			name: "v3.8.0 valid checksum passes", tag: "v3.8.0", httpCode: "200",
			wantMsg: "Checksum verified:", keepAsset: true,
		},
		{
			name: "v3.7.0 HTTP 404 warns and continues", tag: "v3.7.0", httpCode: "404",
			wantMsg: "pre-v3.8.0", keepAsset: true,
		},
		{
			name: "v3.4.0 HTTP 404 warns and continues", tag: "v3.4.0", httpCode: "404",
			wantMsg: "pre-v3.8.0", keepAsset: true,
		},
		{
			name: "v2.8.11 HTTP 404 warns and continues", tag: "v2.8.11", httpCode: "404",
			wantMsg: "pre-v3.8.0", keepAsset: true,
		},
		{
			name: "v3.8.0 HTTP 404 fails closed", tag: "v3.8.0", httpCode: "404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true",
		},
		{
			name: "latest HTTP 404 fails closed", tag: "latest", httpCode: "404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true",
		},
		{
			name: "dev-latest HTTP 404 fails closed", tag: "dev-latest", httpCode: "404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true",
		},
		{
			name: "v3.8.0 HTTP 404 with opt-in warns and continues", tag: "v3.8.0", httpCode: "404",
			allowEnv: "true", wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true", keepAsset: true,
		},
		{
			name: "v3.7.0 HTTP 500 fails closed", tag: "v3.7.0", httpCode: "500",
			wantFail: true, wantMsg: "HTTP 500",
		},
		{
			name: "v3.7.0 HTTP 500 with opt-in warns and continues", tag: "v3.7.0", httpCode: "500",
			allowEnv: "true", wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true", keepAsset: true,
		},
		{
			name: "checksum mismatch always fails even with opt-in", tag: "v3.7.0", httpCode: "200",
			allowEnv: "true", mismatch: true, wantFail: true, wantMsg: "Checksum mismatch",
		},
		{
			name: "incomplete 404 cannot use the legacy exception", tag: "v3.7.0", httpCode: "404", curlRC: "28",
			wantFail: true, wantMsg: "curl exit 28",
		},
		{
			name: "incomplete 200 cannot establish verification", tag: "v3.8.0", httpCode: "200", curlRC: "56",
			wantFail: true, wantMsg: "curl exit 56",
		},
		{
			name: "malformed checksum always fails even with opt-in", tag: "v3.8.0", httpCode: "200",
			allowEnv: "true", malformed: true, wantFail: true, wantMsg: "Checksum mismatch",
		},
		{
			name: "interrupted response containing mismatched checksum still fails", tag: "v3.8.0", httpCode: "200",
			allowEnv: "true", mismatch: true, curlRC: "56", wantFail: true, wantMsg: "Checksum mismatch",
		},
		{
			name: "interrupted transfer with opt-in warns", tag: "v3.8.0", httpCode: "200",
			allowEnv: "true", curlRC: "56", wantMsg: "curl exit 56", keepAsset: true,
		},
		{
			name: "overflowing legacy version fails closed", tag: "v18446744073709551616.0.0", httpCode: "404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true",
		},
	}

	for _, script := range []string{"install.sh", "update.sh"} {
		t.Run(script, func(t *testing.T) {
			fn := scriptFunction(t, script, "is_legacy_checksum_tag") + scriptFunction(t, script, "verify_release_checksum")
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					asset := filepath.Join(dir, "x-ui-linux-amd64.tar.gz")
					if err := os.WriteFile(asset, []byte("archive-bytes"), 0o600); err != nil {
						t.Fatal(err)
					}
					driver := `set -u
red= green= yellow= plain=
curl_cmd=(curl)
curl() {
    local out=""
    while [[ $# -gt 0 ]]; do
        if [[ "$1" == "-o" ]]; then out="$2"; shift 2; continue; fi
        shift
    done
    if [[ "$TEST_CODE" == "200" ]]; then
        if [[ "$TEST_MALFORMED" == "1" ]]; then
            printf 'invalid SHA-256\n' > "$out"
        elif [[ "$TEST_MISMATCH" == "1" ]]; then
            printf '%s  x-ui-linux-amd64.tar.gz\n' '0000000000000000000000000000000000000000000000000000000000000000' > "$out"
        else
            sha256sum "$TEST_ASSET" > "$out"
        fi
    fi
    printf '%s' "$TEST_CODE"
    return "${TEST_CURL_RC:-0}"
}
` + fn + `
verify_release_checksum "https://example.invalid/x-ui-linux-amd64.tar.gz" "$TEST_ASSET" "$TEST_TAG"
`
					ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, bash, "-c", driver)
					cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"),
						"TEST_ASSET="+asset, "TEST_TAG="+tc.tag, "TEST_CODE="+tc.httpCode, "TEST_CURL_RC="+tc.curlRC,
					)
					if tc.mismatch {
						cmd.Env = append(cmd.Env, "TEST_MISMATCH=1")
					} else {
						cmd.Env = append(cmd.Env, "TEST_MISMATCH=0")
					}
					if tc.malformed {
						cmd.Env = append(cmd.Env, "TEST_MALFORMED=1")
					} else {
						cmd.Env = append(cmd.Env, "TEST_MALFORMED=0")
					}
					if tc.allowEnv != "" {
						cmd.Env = append(cmd.Env, "XUI_ALLOW_UNVERIFIED_UPDATE="+tc.allowEnv)
					}
					out, err := cmd.CombinedOutput()
					if (err != nil) != tc.wantFail {
						t.Fatalf("exit err = %v, wantFail %t\n%s", err, tc.wantFail, out)
					}
					if !strings.Contains(string(out), tc.wantMsg) {
						t.Errorf("output missing %q:\n%s", tc.wantMsg, out)
					}
					_, statErr := os.Stat(asset)
					if (statErr == nil) != tc.keepAsset {
						t.Errorf("asset present = %t, want %t (stat %v)", statErr == nil, tc.keepAsset, statErr)
					}
				})
			}
		})
	}
}

func TestUpdateStagesArchiveAndEnforcesChecksumPolicy(t *testing.T) {
	bash := requireBash(t)
	updateBody := scriptFunction(t, "update.sh", "_fail") +
		scriptFunction(t, "update.sh", "_install_xui_service_unit") +
		scriptFunction(t, "update.sh", "is_nonempty_regular_file") +
		scriptFunction(t, "update.sh", "is_legacy_checksum_tag") +
		scriptFunction(t, "update.sh", "verify_release_checksum") +
		scriptFunction(t, "update.sh", "_report_update_exit") +
		scriptFunction(t, "update.sh", "_write_update_status") +
		strings.NewReplacer(
			"/etc/init.d/x-ui", "$TEST_ROOT/init.d/x-ui",
			"/.dockerenv", "$TEST_ROOT/.dockerenv",
			"/run/.containerenv", "$TEST_ROOT/.containerenv",
		).Replace(scriptFunction(t, "update.sh", "require_service_unit")) +
		strings.NewReplacer(
			"/etc/init.d/x-ui", "$TEST_ROOT/init.d/x-ui",
			"/usr/bin/x-ui", "$TEST_ROOT/bin/x-ui",
			"/var/log/x-ui", "$TEST_ROOT/log",
		).Replace(scriptFunction(t, "update.sh", "update_x-ui"))

	cases := []struct {
		name        string
		tag         string
		mode        string
		tarImpl     string
		wantFail    bool
		wantMsg     string
		wantOldBin  bool
		wantStopped bool
	}{
		{
			name: "corrupt archive leaves live installation untouched",
			tag:  "v3.8.0", mode: "corrupt",
			wantFail: true, wantMsg: "Failed to extract", wantOldBin: true,
		},
		{
			name: "archive missing binary leaves live installation untouched",
			tag:  "v3.8.0", mode: "missing_bin",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive directory is not a panel binary", tag: "v3.8.0", mode: "directory_bin",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive empty binary leaves live installation untouched", tag: "v3.8.0", mode: "empty_bin",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive symlink is not a panel binary", tag: "v3.8.0", mode: "symlink_bin",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive missing CLI leaves live installation untouched", tag: "v3.8.0", mode: "missing_menu",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive empty CLI leaves live installation untouched", tag: "v3.8.0", mode: "empty_menu",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "archive symlink is not a CLI script", tag: "v3.8.0", mode: "symlink_menu",
			wantFail: true, wantMsg: "nonempty regular x-ui", wantOldBin: true,
		},
		{
			name: "symlinked staging root is rejected", tag: "v3.8.0", mode: "symlink_root",
			wantFail: true, wantMsg: "real x-ui directory", wantOldBin: true,
		},
		{
			name: "stage producer failure prevents restart", tag: "v3.8.0", mode: "producer_failure",
			wantFail: true, wantMsg: "Failed to apply staged", wantStopped: true,
		},
		{
			name: "stage consumer failure prevents restart", tag: "v3.8.0", mode: "consumer_failure",
			wantFail: true, wantMsg: "Failed to apply staged", wantStopped: true,
		},
		{
			name: "interrupted archive download cleans stage", tag: "v3.8.0", mode: "interrupted",
			wantFail: true, wantMsg: "Downloading new x-ui", wantOldBin: true,
		},
		{
			name: "v3.8.0 HTTP 404 checksum fails closed",
			tag:  "v3.8.0", mode: "sha_404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true", wantOldBin: true,
		},
		{
			name: "latest HTTP 404 checksum fails closed",
			tag:  "", mode: "sha_404",
			wantFail: true, wantMsg: "XUI_ALLOW_UNVERIFIED_UPDATE=true", wantOldBin: true,
		},
		{
			name: "latest tag is read from a compact API response (#7755)",
			tag:  "", mode: "compact_tag",
			wantMsg: "Got x-ui latest version: v3.8.0,", wantStopped: true,
		},
		{
			name: "latest tag is read from a pretty API response",
			tag:  "", mode: "pretty_tag",
			wantMsg: "Got x-ui latest version: v3.8.0,", wantStopped: true,
		},
		{
			name: "latest tag that is not a version fails before download",
			tag:  "", mode: "bad_tag",
			wantFail: true, wantMsg: "unexpected x-ui version: ../v3.8.0", wantOldBin: true,
		},
		{
			name: "v3.7.0 HTTP 404 checksum warns and updates",
			tag:  "v3.7.0", mode: "sha_404",
			wantMsg: "pre-v3.8.0", wantStopped: true,
		},
		{
			name: "rolling release with valid checksum updates",
			tag:  "dev-latest", mode: "rolling",
			wantMsg: "Checksum verified:", wantStopped: true,
		},
		{
			name: "staged update replaces a running external executable",
			tag:  "v3.8.0", mode: "running_sidecar",
			wantMsg: "Checksum verified:", wantStopped: true,
		},
		{
			name: "staged update replaces colliding symlink without touching its target",
			tag:  "v3.8.0", mode: "symlink_collision",
			wantMsg: "Checksum verified:", wantStopped: true,
		},
		{
			name: "BusyBox tar replaces a running external executable",
			tag:  "v3.8.0", mode: "running_sidecar", tarImpl: "busybox",
			wantMsg: "Checksum verified:", wantStopped: true,
		},
		{
			name: "BusyBox tar replaces colliding symlink without touching its target",
			tag:  "v3.8.0", mode: "symlink_collision", tarImpl: "busybox",
			wantMsg: "Checksum verified:", wantStopped: true,
		},
		{
			name: "unit removed during staging refuses before stop, sidecar kill, or live replacement",
			tag:  "v3.8.0", mode: "unit_removed_during_staging",
			wantFail: true, wantMsg: "ERROR: x-ui service unit not installed.", wantOldBin: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.tarImpl == "busybox" {
				if _, err := exec.LookPath("busybox"); err != nil {
					t.Skip("BusyBox is required for this tar implementation")
				}
			}
			if tc.mode == "running_sidecar" && runtime.GOOS != "linux" {
				t.Skip("requires Linux executable inode locking")
			}
			dir := t.TempDir()
			for _, sub := range []string{"x-ui/bin", "systemd", "init.d", "release/x-ui/bin", "empty/x-ui", "bin"} {
				if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			const oldBin = "#!/bin/bash\nprintf 'old-version\\n'\n"
			const newBin = "#!/bin/bash\n[[ $1 == migrate ]] && exit 0\nprintf 'new-version\\n'\n"
			for name, content := range map[string]string{
				"systemd/x-ui.service":      "old unit\n",
				"x-ui/x-ui":                 oldBin,
				"release/x-ui/x-ui":         newBin,
				"release/x-ui/x-ui.sh":      "#!/bin/bash\n",
				"release/x-ui/x-ui.service": "new unit\n",
				"empty/x-ui/README.md":      "no binary\n",
				"x-ui/bin/custom.dat":       "custom-geodata",
				"events":                    "",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			switch tc.mode {
			case "directory_bin", "empty_bin", "symlink_bin":
				path := filepath.Join(dir, "release/x-ui/x-ui")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				var err error
				switch tc.mode {
				case "directory_bin":
					err = os.Mkdir(path, 0o700)
				case "empty_bin":
					err = os.WriteFile(path, nil, 0o700)
				case "symlink_bin":
					err = os.Symlink("x-ui.sh", path)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "missing_menu", "empty_menu", "symlink_menu":
				path := filepath.Join(dir, "release/x-ui/x-ui.sh")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				switch tc.mode {
				case "empty_menu":
					if err := os.WriteFile(path, nil, 0o700); err != nil {
						t.Fatal(err)
					}
				case "symlink_menu":
					if err := os.Symlink("x-ui", path); err != nil {
						t.Fatal(err)
					}
				}
			case "symlink_root":
				if err := os.Rename(filepath.Join(dir, "release/x-ui"), filepath.Join(dir, "real-tree")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(dir, "real-tree"), filepath.Join(dir, "release/x-ui")); err != nil {
					t.Fatal(err)
				}
			case "symlink_collision":
				if err := os.WriteFile(filepath.Join(dir, "sentinel.dat"), []byte("sentinel-original"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(dir, "sentinel.dat"), filepath.Join(dir, "x-ui/bin/geoip.dat")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "release/x-ui/bin/geoip.dat"), []byte("release-geoip"), 0o640); err != nil {
					t.Fatal(err)
				}
				if err := os.Link(filepath.Join(dir, "release/x-ui/bin/geoip.dat"), filepath.Join(dir, "release/x-ui/bin/geoip-copy.dat")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.mode == "running_sidecar" {
				// Use a real ELF to exercise ETXTBSY independently of any specific sidecar.
				binary, err := os.ReadFile(bash)
				if err != nil || !bytes.HasPrefix(binary, []byte("\x7fELF")) {
					t.Fatalf("expected a native Bash executable: %v", err)
				}
				for _, sub := range []string{"x-ui/bin", "release/x-ui/bin"} {
					if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				for name, content := range map[string][]byte{
					"x-ui/bin/external-helper":         binary,
					"release/x-ui/bin/external-helper": []byte("#!/bin/bash\nprintf 'new-helper\\n'\n"),
					"x-ui/bin/custom.dat":              []byte("custom-geodata"),
				} {
					if err := os.WriteFile(filepath.Join(dir, name), content, 0o700); err != nil {
						t.Fatal(err)
					}
				}
			}

			driver := `red= green= yellow= blue= plain=
xui_folder="$TEST_ROOT/x-ui"
xui_service="$TEST_ROOT/systemd"
release=ubuntu
curl_cmd=(fake_curl)
xui_update_run_id=17
xui_update_status_file="$TEST_ROOT/status.json"
load_xui_env() { :; }
tar() {
    if [[ "$TEST_MODE" == producer_failure && "$1" == -cf ]]; then
        command tar "$@"
        return 42
    fi
    if [[ "$TEST_MODE" == consumer_failure && "$1" == -xf ]]; then
        cat >/dev/null
        return 42
    fi
    if [[ "$TEST_TAR" == busybox ]]; then
        command busybox tar "$@"
    else
        command tar "$@"
    fi
}
setup_fail2ban() { :; }
config_after_update() { :; }
_xui_service_write_paths_dropin() { :; }
_xui_warn_unsupported_hardening() { :; }
chown() { :; }
pkill() { printf 'pkill %s\n' "$*" >> "$TEST_ROOT/events"; }
systemctl() { printf 'systemctl %s\n' "$*" >> "$TEST_ROOT/events"; }
fake_curl() {
    case "$*" in
        *releases/latest*)
            case "$TEST_MODE" in
                bad_tag) printf '{"tag_name":"../v3.8.0","mentions_count":3}' ;;
                compact_tag) printf '{"url":"x","tag_name":"v3.8.0","body":"y","mentions_count":3}' ;;
                *) printf '{\n  "url": "x",\n  "tag_name": "v3.8.0",\n  "body": "y",\n  "mentions_count": 3\n}\n' ;;
            esac ;;
        *.sha256)
            if [[ "$TEST_MODE" == sha_404 ]]; then
                printf 404
                return 0
            fi
            local out=""
            while [[ $# -gt 0 ]]; do
                if [[ "$1" == "-o" ]]; then out="$2"; shift 2; continue; fi
                shift
            done
            sha256sum "${out%.sha256}" > "$out"
            printf 200 ;;
        *)
            printf 'archive-download %s\n' "$*" >> "$TEST_ROOT/events"
            case "$TEST_MODE" in
                corrupt) printf 'not-a-valid-gzip-archive' > "$2" ;;
                interrupted) printf partial > "$2"; wait_for_interrupt ;;
                missing_bin) tar -czf "$2" -C "$TEST_ROOT/empty" x-ui ;;
                unit_removed_during_staging)
                    rm -f "$TEST_ROOT/systemd/x-ui.service"
                    tar -czf "$2" -C "$TEST_ROOT/release" x-ui ;;
                *) tar -czf "$2" -C "$TEST_ROOT/release" x-ui ;;
            esac ;;
    esac
}
` + waitForStagingInterrupt + updateBody + `
trap _report_update_exit EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
if [[ "$TEST_MODE" == running_sidecar ]]; then
    sidecar="$TEST_ROOT/x-ui/bin/external-helper"
    ready="$TEST_ROOT/sidecar-ready"
    fifo="$TEST_ROOT/sidecar.fifo"
    mkfifo "$fifo" || exit 1
    exec 8<>"$fifo"
    "$sidecar" --noprofile --norc -c '
        printf "ready\n" > "$1"
        read -r -t 15 message <&8 && [[ "$message" == "still running" ]]
    ' external-helper "$ready" &
    sidecar_pid=$!
    trap 'code=$?; kill "$sidecar_pid" 2>/dev/null || true; wait "$sidecar_pid" 2>/dev/null || true; (exit "$code"); _report_update_exit' EXIT
    for ((i=0; i<100; i++)); do
        [[ -s "$ready" ]] && break
        kill -0 "$sidecar_pid" || exit 1
        sleep 0.05
    done
    [[ -s "$ready" && "$(readlink "/proc/$sidecar_pid/exe")" == "$sidecar" ]] || exit 1
fi
update_x-ui || exit $?
if [[ "$TEST_MODE" == running_sidecar ]]; then
    kill -0 "$sidecar_pid" || exit 1
    printf 'still running\n' >&8
    wait "$sidecar_pid" || exit 1
    trap _report_update_exit EXIT
    [[ "$("$sidecar")" == new-helper ]] || exit 1
fi
`

			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bash, "-c", driver)
			cmd.Dir = dir
			cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"),
				"TEST_ROOT="+dir, "TEST_MODE="+tc.mode, "TEST_TAR="+tc.tarImpl, "XUI_UPDATE_TAG="+tc.tag,
			)
			out, err := runStagingScript(t, cmd, dir, tc.mode == "interrupted")
			if (err != nil) != tc.wantFail {
				t.Fatalf("exit err = %v, wantFail %t\n%s", err, tc.wantFail, out)
			}
			if !strings.Contains(string(out), tc.wantMsg) {
				t.Errorf("output missing %q:\n%s", tc.wantMsg, out)
			}
			status := readScriptState(t, dir, "status.json")
			wantState := "success"
			wantCode := "0"
			if tc.wantFail {
				wantState, wantCode = "failed", "2"
			}
			if tc.mode == "interrupted" {
				wantCode = "143"
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 143 {
					t.Fatalf("interrupted updater exit = %v, want 143", err)
				}
			}
			if !strings.Contains(status, `"runId":"17","state":"`+wantState+`","exitCode":`+wantCode+",") {
				t.Errorf("wrong update status: %s", status)
			}
			if stages, err := filepath.Glob(filepath.Join(dir, ".x-ui-update-stage.*")); err != nil || len(stages) != 0 {
				t.Errorf("update stage leaked: %v (%v)", stages, err)
			}
			if tc.mode != "consumer_failure" {
				gotBin := readScriptState(t, dir, "x-ui/x-ui")
				wantBin := newBin
				if tc.wantOldBin {
					wantBin = oldBin
				}
				if gotBin != wantBin {
					t.Errorf("x-ui/x-ui content = %q, want %q", gotBin, wantBin)
				}
			}
			events := readScriptState(t, dir, "events")
			if tc.wantFail && strings.Contains(events, "systemctl start x-ui") {
				t.Errorf("failed update restarted panel: %q", events)
			}
			if tc.mode == "unit_removed_during_staging" && (strings.Contains(events, "systemctl stop") || strings.Contains(events, "systemctl disable") || strings.Contains(events, "pkill")) {
				t.Errorf("unit removal during staging still stopped service or killed sidecars: %q", events)
			}
			if stopped := strings.Contains(events, "systemctl stop x-ui"); stopped != tc.wantStopped {
				t.Errorf("panel stopped = %t, want %t; events=%q", stopped, tc.wantStopped, events)
			}
			if tc.mode == "bad_tag" && strings.Contains(events, "archive-download") {
				t.Errorf("unexpected version downloaded an archive: %q", events)
			}
			if tc.mode == "compact_tag" || tc.mode == "pretty_tag" {
				if !strings.Contains(events, "archive-download ") ||
					// LUCX-HOOK: the fork downloads panel releases from AlexeyLCP/lucx-ui,
					// not upstream MHSanaei/3x-ui (update.sh fork URLs).
					!strings.Contains(events, "https://github.com/AlexeyLCP/lucx-ui/releases/download/v3.8.0/x-ui-linux-") ||
					!strings.Contains(events, ".tar.gz") {
					t.Errorf("latest response did not download the expected release URL: %q", events)
				}
			}
			if got := readScriptState(t, dir, "x-ui/bin/custom.dat"); got != "custom-geodata" {
				t.Errorf("custom geodata was lost: %q", got)
			}
			if tc.mode == "symlink_collision" {
				if got := readScriptState(t, dir, "sentinel.dat"); got != "sentinel-original" {
					t.Errorf("external symlink target overwritten: %q", got)
				}
				info, err := os.Lstat(filepath.Join(dir, "x-ui/bin/geoip.dat"))
				if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o640 {
					t.Fatalf("release asset did not replace symlink with mode 0640: %v, %v", info, err)
				}
				if got := readScriptState(t, dir, "x-ui/bin/geoip.dat"); got != "release-geoip" {
					t.Errorf("release asset was not installed: %q", got)
				}
				copyInfo, err := os.Stat(filepath.Join(dir, "x-ui/bin/geoip-copy.dat"))
				if err != nil || !os.SameFile(info, copyInfo) {
					t.Errorf("release hardlink was not preserved: %v", err)
				}
				if !strings.Contains(events, "systemctl start x-ui\n") {
					t.Errorf("panel was not started after update: %q", events)
				}
			}
			if tc.mode == "running_sidecar" {
				if got := readScriptState(t, dir, "x-ui/bin/custom.dat"); got != "custom-geodata" {
					t.Errorf("custom geodata was lost: %q", got)
				}
				if !strings.Contains(events, "systemctl start x-ui\n") {
					t.Errorf("panel was not started after update: %q", events)
				}
			}
		})
	}
}

func TestNormalizeXUIFolder(t *testing.T) {
	bash := requireBash(t)
	dir := realTempDir(t)
	if err := os.Mkdir(filepath.Join(dir, "real"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/", filepath.Join(dir, "root-alias")); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{"install.sh", "update.sh"} {
		t.Run(script, func(t *testing.T) {
			fn := scriptFunction(t, script, "normalize_xui_folder")
			for _, tc := range []struct{ path, want string }{
				{filepath.Join(dir, "alias", "custom") + "///", filepath.Join(dir, "real", "custom")},
				{"", ""},
				{"relative/x-ui", ""},
				{"////", ""},
				{dir + "/real/..", ""},
				{filepath.Join(dir, "root-alias"), ""},
			} {
				out, err := exec.Command(bash, "-c", fn+`normalize_xui_folder "$1"`, "bash", tc.path).CombinedOutput()
				if tc.want == "" {
					if err == nil {
						t.Errorf("invalid folder %q accepted: %s", tc.path, out)
					}
				} else if err != nil || strings.TrimSpace(string(out)) != tc.want {
					t.Errorf("normalize %q: got %q (%v), want %q", tc.path, out, err, tc.want)
				}
			}
		})
	}
}

func TestPrepareUpdateEnvironmentUsesEffectiveEnv(t *testing.T) {
	bash := requireBash(t)
	dir := realTempDir(t)
	fn := scriptFunction(t, "update.sh", "_fail") +
		scriptFunction(t, "update.sh", "load_xui_env") +
		scriptFunction(t, "update.sh", "normalize_xui_folder") +
		scriptFunction(t, "update.sh", "prepare_update_environment")
	driver := `red= plain=
xui_folder="$TEST_ROOT/old"
curl_bin=/fake/curl
XUI_UPDATE_PROXY=http://old-proxy.invalid
xui_env_file_path() { printf '%s\n' "$TEST_ROOT/panel-env"; }
` + fn + `
prepare_update_environment
printf '%s\n' "$xui_folder" "${curl_cmd[@]}"
`
	for _, proxy := range []string{"http://new-proxy.invalid:3128", ""} {
		if err := os.WriteFile(filepath.Join(dir, "panel-env"), []byte("XUI_MAIN_FOLDER=\"$TEST_ROOT/new///\"\nXUI_UPDATE_PROXY="+proxy+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bash, "-c", driver)
		cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"), "TEST_ROOT="+dir)
		out, err := cmd.CombinedOutput()
		want := filepath.Join(dir, "new") + "\n/fake/curl\n"
		if proxy != "" {
			want += "--proxy\n" + proxy + "\n"
		}
		if err != nil || string(out) != want {
			t.Errorf("effective environment proxy %q: got %q (%v), want %q", proxy, out, err, want)
		}
	}
}

// The fake download blocks in a shell builtin so SIGTERM reaches the real
// script's trap without waiting for a separate sleep process to finish.
const waitForStagingInterrupt = `
wait_for_interrupt() {
    mkfifo "$TEST_ROOT/download.fifo" || exit 1
    exec 9<>"$TEST_ROOT/download.fifo"
    printf 'ready\n' > "$TEST_ROOT/download-ready"
    read -r -t 15 ignored <&9
}
`

func runStagingScript(t *testing.T, cmd *exec.Cmd, dir string, interrupt bool) ([]byte, error) {
	t.Helper()
	if !interrupt {
		return cmd.CombinedOutput()
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "download-ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("download never reached the staging barrier:\n%s", &out)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	err := cmd.Wait()
	return out.Bytes(), err
}

func TestInstallStagesArchiveBeforeRemovingExisting(t *testing.T) {
	bash := requireBash(t)
	installBody := scriptFunction(t, "install.sh", "resolve_latest_tag") +
		scriptFunction(t, "install.sh", "verify_release_checksum") +
		scriptFunction(t, "install.sh", "is_legacy_checksum_tag") +
		scriptFunction(t, "install.sh", "normalize_xui_folder") +
		scriptFunction(t, "install.sh", "is_nonempty_regular_file") +
		scriptFunction(t, "install.sh", "_cleanup_install_exit") +
		strings.NewReplacer(
			"/usr/bin/x-ui", "$TEST_ROOT/bin/x-ui",
			"/var/log/x-ui", "$TEST_ROOT/log",
			"/etc/.git", "$TEST_ROOT/etc/.git",
			"/etc/init.d/x-ui", "$TEST_ROOT/init.d/x-ui",
		).Replace(scriptFunction(t, "install.sh", "install_x-ui"))

	for _, tc := range []struct {
		name       string
		mode       string
		wantMsg    string
		preStop    bool
		wantBackup bool
		wantStart  bool
	}{
		{name: "corrupt archive leaves existing install untouched", mode: "corrupt", wantMsg: "Failed to extract", preStop: true},
		{name: "archive missing binary leaves existing install untouched", mode: "missing_bin", wantMsg: "nonempty regular x-ui", preStop: true},
		{name: "archive directory is not a panel binary", mode: "directory_bin", wantMsg: "nonempty regular x-ui", preStop: true},
		{name: "archive empty binary leaves existing install untouched", mode: "empty_bin", wantMsg: "nonempty regular x-ui", preStop: true},
		{name: "archive symlink is not a panel binary", mode: "symlink_bin", wantMsg: "nonempty regular x-ui", preStop: true},
		{name: "symlinked staging root is rejected", mode: "symlink_root", wantMsg: "real x-ui directory", preStop: true},
		{name: "empty downloaded menu rejected", mode: "empty_menu", wantMsg: "Downloaded x-ui.sh", preStop: true},
		{name: "symlink downloaded menu rejected", mode: "symlink_menu", wantMsg: "Downloaded x-ui.sh", preStop: true},
		{name: "interrupted install cleans stage", mode: "interrupted", wantMsg: "Beginning to install", preStop: true},
		{name: "backup failure aborts before deletion and restarts the old panel", mode: "backup_failure", wantMsg: "back up bin/", wantStart: true},
		{name: "backup failure leaves inactive panel stopped", mode: "inactive_backup_failure", wantMsg: "back up bin/"},
		{name: "failed old tree removal retains the custom backup", mode: "remove_failure", wantMsg: "backup retained at", wantBackup: true},
		{name: "failed staged publication retains the custom backup", mode: "publish_failure", wantMsg: "backup retained at", wantBackup: true},
		{name: "failed custom restore retains the custom backup", mode: "restore_failure", wantMsg: "backup retained at", wantBackup: true},
		{name: "failed backup enumeration retains the custom backup", mode: "find_failure", wantMsg: "backup retained at", wantBackup: true},
		{name: "legacy archive need not bundle the separately downloaded CLI", mode: "legacy", wantMsg: "pre-v3.8.0", wantStart: true},
		{name: "rolling release with valid checksum installs", mode: "rolling", wantMsg: "Checksum verified:", wantStart: true},
		{name: "linked bin directory custom files are preserved", mode: "linked_bin", wantMsg: "Restored custom file", wantStart: true},
		{name: "invalid redirect tag fails before download", mode: "bad_tag_redirect", wantMsg: "unexpected x-ui version: ../v3.8.0", preStop: true},
		{name: "invalid API tag fails before download", mode: "bad_tag_api", wantMsg: "unexpected x-ui version: ../v3.8.0", preStop: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := realTempDir(t)
			for _, sub := range []string{"x-ui/bin", "empty/x-ui", "release/x-ui/bin", "systemd", "init.d", "bin"} {
				if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for name, content := range map[string]string{
				"x-ui/x-ui":                 "existing-binary",
				"x-ui/bin/custom.dat":       "custom-geodata",
				"empty/x-ui/README.md":      "no binary\n",
				"release/x-ui/x-ui":         "#!/bin/bash\nexit 0\n",
				"release/x-ui/x-ui.service": "new unit\n",
				"systemd/x-ui.service":      "old unit\n",
				"events":                    "",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.mode == "directory_bin" || tc.mode == "empty_bin" || tc.mode == "symlink_bin" {
				path := filepath.Join(dir, "release/x-ui/x-ui")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				var err error
				switch tc.mode {
				case "directory_bin":
					err = os.Mkdir(path, 0o700)
				case "empty_bin":
					err = os.WriteFile(path, nil, 0o700)
				case "symlink_bin":
					err = os.Symlink("x-ui.service", path)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if tc.mode == "symlink_root" {
				if err := os.Rename(filepath.Join(dir, "release/x-ui"), filepath.Join(dir, "real-tree")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(dir, "real-tree"), filepath.Join(dir, "release/x-ui")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.mode == "linked_bin" {
				if err := os.Rename(filepath.Join(dir, "x-ui/bin"), filepath.Join(dir, "custom-bin")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("../custom-bin", filepath.Join(dir, "x-ui/bin")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.mode == "legacy" {
				if err := os.WriteFile(filepath.Join(dir, "x-ui/bin/owned.dat"), []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("missing-release-target", filepath.Join(dir, "release/x-ui/bin/owned.dat")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "x-ui/bin/config.json"), []byte("stale config"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			driver := `red= green= yellow= blue= plain=
xui_folder="$TEST_ROOT/x-ui"
xui_service="$TEST_ROOT/systemd"
release=ubuntu
load_xui_env() { :; }
require_repo_files() { :; }
arch() { printf 'amd64\n'; }
systemctl() {
    printf 'systemctl %s\n' "$*" >> "$TEST_ROOT/events"
    if [[ "$TEST_MODE" == inactive_backup_failure && "$1" == is-active ]]; then return 1; fi
}
config_after_install() { :; }
setup_fail2ban() { :; }
pkill() { :; }
chown() { :; }
_install_xui_service_unit() { command cp "$1" "$xui_service/x-ui.service"; }
mv() {
    local src="${@: -2:1}"
    if [[ "$TEST_MODE" == *backup_failure && "$src" == "$TEST_ROOT/x-ui/bin" ]]; then return 42; fi
    if [[ "$TEST_MODE" == publish_failure && "$src" == "$TEST_ROOT"/.x-ui-install-stage.*/x-ui ]]; then return 42; fi
    command mv "$@"
}
cp() {
    if [[ "$TEST_MODE" == restore_failure && "${@: -1}" == *bin/custom.dat ]]; then return 42; fi
    command cp "$@"
}
rm() {
    if [[ "$TEST_MODE" == remove_failure && "${@: -1}" == "$TEST_ROOT/x-ui" ]]; then return 42; fi
    command rm "$@"
}
find() {
    if [[ "$TEST_MODE" == find_failure && "$1" == "$TEST_ROOT"/x-ui-bin-backup.*/bin ]]; then return 42; fi
    command find "$@"
}
curl() {
    if [[ "$*" == *"releases/latest"* && "$*" == *"%{url_effective}"* ]]; then
        case "$TEST_MODE" in
            bad_tag_redirect) printf 'https://github.com/MHSanaei/3x-ui/releases/tag/../v3.8.0' ;;
            *) printf 'https://github.com/MHSanaei/3x-ui/releases/latest' ;;
        esac
        return 0
    fi
    if [[ "$*" == *"api.github.com"* ]]; then
        printf '{"tag_name":"../v3.8.0"}\n'
        return 0
    fi
    local out=""
    local args="$*"
    while [[ $# -gt 0 ]]; do
        case "$1" in
            -o|-fLRo) out="$2"; shift 2 ;;
            *) shift ;;
        esac
    done
    case "$args" in
        *.sha256*)
            if [[ "$TEST_MODE" == legacy ]]; then printf 404; return 0; fi
            sha256sum "${out%.sha256}" > "$out"
            printf 200 ;;
        *x-ui.sh*)
            case "$TEST_MODE" in
                empty_menu) : > "$out" ;;
                symlink_menu) ln -s "$TEST_ROOT/x-ui/x-ui" "$out" ;;
                *) printf '#!/bin/bash\n' > "$out" ;;
            esac ;;
        *)
            printf 'archive-download %s\n' "$args" >> "$TEST_ROOT/downloads"
            case "$TEST_MODE" in
                corrupt) printf 'not-a-valid-gzip-archive' > "$out" ;;
                interrupted) printf partial > "$out"; wait_for_interrupt ;;
                missing_bin) tar -czf "$out" -C "$TEST_ROOT/empty" x-ui ;;
                *) tar -czf "$out" -C "$TEST_ROOT/release" x-ui ;;
            esac ;;
    esac
}
` + waitForStagingInterrupt + installBody + `
case "$TEST_MODE" in
    legacy) install_x-ui v3.7.0 ;;
    rolling) install_x-ui dev ;;
    bad_tag_redirect|bad_tag_api) install_x-ui ;;
    *) install_x-ui v3.8.0 ;;
esac
`

			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bash, "-c", driver)
			cmd.Dir = dir
			cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"), "TEST_ROOT="+dir, "TEST_MODE="+tc.mode)
			out, err := runStagingScript(t, cmd, dir, tc.mode == "interrupted")
			if (err == nil) != (tc.mode == "legacy" || tc.mode == "linked_bin" || tc.mode == "rolling") || !strings.Contains(string(out), tc.wantMsg) {
				t.Fatalf("unexpected result, want message %q, got err=%v\n%s", tc.wantMsg, err, out)
			}
			if tc.mode == "interrupted" {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 143 {
					t.Fatalf("interrupted install exit = %v, want 143", err)
				}
			}
			if tc.preStop || strings.HasSuffix(tc.mode, "backup_failure") {
				if got := readScriptState(t, dir, "x-ui/x-ui"); got != "existing-binary" {
					t.Errorf("existing binary modified: %q", got)
				}
			}
			backups, globErr := filepath.Glob(filepath.Join(dir, "x-ui-bin-backup.*"))
			if globErr != nil {
				t.Fatal(globErr)
			}
			if tc.wantBackup {
				if len(backups) != 1 || !strings.Contains(string(out), backups[0]) {
					t.Fatalf("expected exact retained-backup path, got %v\n%s", backups, out)
				}
				if got := readScriptState(t, backups[0], "bin/custom.dat"); got != "custom-geodata" {
					t.Errorf("backup custom geodata changed: %q", got)
				}
			} else {
				if len(backups) != 0 {
					t.Errorf("unexpected retained backup: %v", backups)
				}
				if got := readScriptState(t, dir, "x-ui/bin/custom.dat"); got != "custom-geodata" {
					t.Errorf("existing bin/custom.dat modified: %q", got)
				}
			}
			events := readScriptState(t, dir, "events")
			if tc.mode == "legacy" {
				if target, err := os.Readlink(filepath.Join(dir, "x-ui/bin/owned.dat")); err != nil || target != "missing-release-target" {
					t.Errorf("release's dangling symlink was overwritten: %q (%v)", target, err)
				}
				if _, err := os.Stat(filepath.Join(dir, "x-ui/bin/config.json")); !os.IsNotExist(err) {
					t.Errorf("generated config restored: %v", err)
				}
			}
			if tc.preStop && events != "" {
				t.Errorf("systemctl should not run before archive staging succeeds, got %q", events)
			}
			started := strings.Contains(events, "systemctl start x-ui\n") || strings.Contains(events, "systemctl restart x-ui\n")
			if started != tc.wantStart {
				t.Errorf("panel started = %t, want %t; events=%q", started, tc.wantStart, events)
			}
			if stages, err := filepath.Glob(filepath.Join(dir, ".x-ui-install-stage.*")); err != nil || len(stages) != 0 {
				t.Errorf("install stage leaked: %v (%v)", stages, err)
			}
			if tc.mode == "bad_tag_redirect" || tc.mode == "bad_tag_api" {
				if data, err := os.ReadFile(filepath.Join(dir, "downloads")); err == nil && strings.TrimSpace(string(data)) != "" {
					t.Errorf("unexpected tag downloaded an archive: %q", data)
				} else if err != nil && !os.IsNotExist(err) {
					t.Errorf("read downloads: %v", err)
				}
			}
		})
	}
}

func TestResolveLatestTagFallsBackToCompactAPIResponse(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "install.sh", "resolve_latest_tag")
	driver := `curl() {
    case "$*" in
        *api.github.com*) printf '%s' "$TEST_API_BODY" ;;
        *releases/latest*) printf '%s' "${TEST_REDIRECT_URL:-https://github.com/MHSanaei/3x-ui/releases/latest}" ;;
    esac
}
` + fn + `printf '%s' "$(resolve_latest_tag)"` + "\n"
	cases := []struct {
		name, apiBody, want string
	}{
		{
			name:    "compact response without final newline",
			apiBody: `{"url":"x","tag_name":"v3.13.0","body":"y","mentions_count":3}`,
			want:    "v3.13.0",
		},
		{
			name:    "normal multiline pretty response",
			apiBody: "{\n  \"url\": \"x\",\n  \"tag_name\": \"v3.13.0\",\n  \"body\": \"y\",\n  \"mentions_count\": 3\n}\n",
			want:    "v3.13.0",
		},
		{
			name:    "whitespace before and after colon",
			apiBody: "{\n  \"url\": \"x\",\n  \"tag_name\" : \"v3.13.0\",\n  \"body\": \"y\"\n}\n",
			want:    "v3.13.0",
		},
		{
			name:    "missing tag or API error body",
			apiBody: `{"message":"API rate limit exceeded"}`,
			want:    "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bash, "-c", driver)
			cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"), "TEST_API_BODY="+tc.apiBody)
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != tc.want {
				t.Fatalf("resolve_latest_tag = %q (err=%v), want %q", out, err, tc.want)
			}
		})
	}
	t.Run("redirect success skips API fallback", func(t *testing.T) {
		driver := `curl() {
    case "$*" in
        *api.github.com*) printf 'API_FALLBACK_CALLED'; return 1 ;;
        *releases/latest*) printf '%s' "$TEST_REDIRECT_URL" ;;
    esac
}
` + fn + `printf '%s' "$(resolve_latest_tag)"` + "\n"
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bash, "-c", driver)
		cmd.Env = append(filterEnv(os.Environ(), "XUI_", "TEST_"),
			"TEST_REDIRECT_URL=https://github.com/MHSanaei/3x-ui/releases/tag/v3.13.0")
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != "v3.13.0" {
			t.Fatalf("resolve_latest_tag = %q (err=%v), want %q", out, err, "v3.13.0")
		}
	})
}

func TestLegacyVersionRejectsShellInjection(t *testing.T) {
	bash := requireBash(t)
	dir := t.TempDir()
	driver := `red= plain=
curl() { printf ':\n'; }
` + scriptFunction(t, "x-ui.sh", "legacy_version") + "legacy_version\n"

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, "-c", driver)
	cmd.Stdin = strings.NewReader("2.4.0; touch \"$TEST_ROOT/pwned\"\n")
	cmd.Env = append(filterEnv(os.Environ(), "TEST_"), "TEST_ROOT="+dir)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Invalid panel version format") {
		t.Fatalf("expected validation error, got err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "pwned")); !os.IsNotExist(statErr) {
		t.Fatalf("shell injection executed inside legacy_version (stat=%v)", statErr)
	}
}

func TestCertMenuRevokeRejectsPartialAndRegexDomain(t *testing.T) {
	bash := requireBash(t)
	fn := strings.ReplaceAll(scriptFunction(t, "x-ui.sh", "ssl_cert_issue_main"), "/root/cert", "$TEST_ROOT/cert")

	for _, tc := range []struct {
		name   string
		domain string
	}{
		{name: "partial word", domain: "com"},
		{name: "regex wildcard", domain: ".*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			certFile := filepath.Join(dir, "cert", "example.com", "fullchain.pem")
			if err := os.MkdirAll(filepath.Dir(certFile), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(certFile, []byte("cert-data"), 0o600); err != nil {
				t.Fatal(err)
			}
			driver := `red= green= yellow= plain=
xui_folder="$TEST_ROOT"
show_menu() { return 0; }
LOGI() { printf '%s\n' "$*"; }
LOGE() { printf '%s\n' "$*"; }
` + fn + "ssl_cert_issue_main\n"

			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bash, "-c", driver)
			cmd.Stdin = strings.NewReader("2\n" + tc.domain + "\n0\n")
			cmd.Env = append(filterEnv(os.Environ(), "TEST_"), "TEST_ROOT="+dir, "HOME="+dir)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("unexpected error: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "Invalid domain entered.") {
				t.Errorf("expected invalid-domain rejection for %q:\n%s", tc.domain, out)
			}
			if got := readScriptState(t, dir, filepath.Join("cert", "example.com", "fullchain.pem")); got != "cert-data" {
				t.Errorf("certificate file damaged or removed: %q", got)
			}
		})
	}
}

// realTempDir is t.TempDir() with symlinks resolved: the scripts normalize paths with
// pwd -P, and the macOS temp directory sits behind the /var -> /private/var link.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func filterEnv(env []string, prefixes ...string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		skip := false
		for _, p := range prefixes {
			if strings.HasPrefix(entry, p) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, entry)
		}
	}
	return out
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func toBashPath(p string) string {
	p = filepath.ToSlash(p)
	if runtime.GOOS == "windows" && len(p) >= 2 && p[1] == ':' {
		return "/" + strings.ToLower(p[:1]) + p[2:]
	}
	return p
}

func runBashScript(t *testing.T, bash, dir, driver, stdin string) (string, error) {
	t.Helper()
	driverPath := filepath.Join(dir, "driver.sh")
	if err := os.WriteFile(driverPath, []byte(driver), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), bash, toBashPath(driverPath))
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func makeReleaseTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o755,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSslCertIssueMainRejectsUnsafeDomainMatches(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "x-ui.sh", "ssl_cert_issue_main")

	for _, tc := range []struct {
		name       string
		choice     string
		domain     string
		wantAccept bool
	}{
		{"revoke rejects empty", "2", "", false},
		{"revoke rejects partial label", "2", "com", false},
		{"revoke rejects regex", "2", ".*", false},
		{"revoke rejects traversal", "2", "../etc", false},
		{"revoke accepts exact domain", "2", "example.com", true},
		{"renew rejects empty", "3", "", false},
		{"renew rejects partial label", "3", "com", false},
		{"renew rejects regex", "3", ".*", false},
		{"renew accepts exact domain", "3", "example.com", true},
		{"panel path rejects empty", "5", "", false},
		{"panel path rejects partial label", "5", "com", false},
		{"panel path rejects regex", "5", ".*", false},
		{"panel path accepts exact domain", "5", "example.com", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			certRoot := filepath.Join(root, "certs")
			homeDir := filepath.Join(root, "home")
			xuiDir := filepath.Join(root, "xui")
			for _, dom := range []string{"example.com", "sub.example.com"} {
				d := filepath.Join(certRoot, dom)
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
				for _, f := range []string{"fullchain.pem", "privkey.pem"} {
					if err := os.WriteFile(filepath.Join(d, f), []byte("cert-"+dom), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			acmeDir := filepath.Join(homeDir, ".acme.sh")
			if err := os.MkdirAll(acmeDir, 0o700); err != nil {
				t.Fatal(err)
			}
			acmeLog := filepath.Join(root, "acme.log")
			acmeScript := fmt.Sprintf("#!/bin/bash\nprintf '%%s\\n' \"$*\" >> %q\n", toBashPath(acmeLog))
			if err := os.WriteFile(filepath.Join(acmeDir, "acme.sh"), []byte(acmeScript), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(xuiDir, 0o700); err != nil {
				t.Fatal(err)
			}
			xuiLog := filepath.Join(root, "xui.log")
			xuiMock := fmt.Sprintf("#!/bin/bash\nprintf '%%s\\n' \"$*\" >> %q\n", toBashPath(xuiLog))
			if err := os.WriteFile(filepath.Join(xuiDir, "x-ui"), []byte(xuiMock), 0o700); err != nil {
				t.Fatal(err)
			}

			patched := strings.ReplaceAll(fn, "/root/cert", toBashPath(certRoot))
			driver := fmt.Sprintf(`set -u
export HOME=%q
green= yellow= plain=
xui_folder=%q
LOGI() { printf 'LOGI: %%s\n' "$*"; }
lucx_acme_available() { return 1; }
lucx_acme_migrate() { :; }
restart() { :; }
show_menu() { exit 0; }
%s
ssl_cert_issue_main
`, toBashPath(homeDir), toBashPath(xuiDir), patched)

			var stdin string
			if tc.choice == "5" {
				stdin = fmt.Sprintf("5\n1\n%s\n0\n", tc.domain)
			} else {
				stdin = fmt.Sprintf("%s\n%s\n0\n", tc.choice, tc.domain)
			}
			out, err := runBashScript(t, bash, root, driver, stdin)
			if err != nil {
				t.Fatalf("ssl_cert_issue_main failed: %v\n%s", err, out)
			}

			acmeRaw, _ := os.ReadFile(acmeLog)
			xuiRaw, _ := os.ReadFile(xuiLog)
			if !tc.wantAccept {
				if !strings.Contains(out, "Invalid domain entered.") {
					t.Errorf("expected 'Invalid domain entered.' for choice=%s domain=%q\nout:\n%s", tc.choice, tc.domain, out)
				}
				if len(acmeRaw) != 0 {
					t.Errorf("acme.sh was invoked for rejected domain %q: %q", tc.domain, string(acmeRaw))
				}
				if len(xuiRaw) != 0 {
					t.Errorf("x-ui was invoked for rejected domain %q: %q", tc.domain, string(xuiRaw))
				}
				if _, err := os.Stat(filepath.Join(certRoot, "example.com", "fullchain.pem")); err != nil {
					t.Errorf("example.com cert was damaged on rejected input %q: %v", tc.domain, err)
				}
				return
			}

			if strings.Contains(out, "Invalid domain entered.") {
				t.Errorf("exact domain %q was unexpectedly rejected:\n%s", tc.domain, out)
			}
			switch tc.choice {
			case "2":
				if !strings.Contains(string(acmeRaw), "--revoke -d example.com") {
					t.Errorf("missing revoke call for example.com; acme log=%q", string(acmeRaw))
				}
				if _, err := os.Stat(filepath.Join(certRoot, "example.com")); !os.IsNotExist(err) {
					t.Errorf("example.com cert dir should be removed, stat err=%v", err)
				}
				if _, err := os.Stat(filepath.Join(certRoot, "sub.example.com", "fullchain.pem")); err != nil {
					t.Errorf("sibling cert sub.example.com was removed: %v", err)
				}
			case "3":
				if !strings.Contains(string(acmeRaw), "--renew -d example.com --force") {
					t.Errorf("missing force renew call for example.com; acme log=%q", string(acmeRaw))
				}
			case "5":
				if !strings.Contains(string(xuiRaw), "cert -webCert "+toBashPath(filepath.Join(certRoot, "example.com", "fullchain.pem"))) {
					t.Errorf("missing x-ui cert path update; xui log=%q", string(xuiRaw))
				}
			}
		})
	}
}

func TestUpdateXuiStagesBeforeStopAndPreservesLiveBinaryOnCorruption(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "update.sh", "update_x-ui")
	failFn := scriptFunction(t, "update.sh", "_fail")
	reportFn := scriptFunction(t, "update.sh", "_report_update_exit")
	statusFn := scriptFunction(t, "update.sh", "_write_update_status")
	normalizeFn := scriptFunction(t, "update.sh", "normalize_xui_folder")
	regularFn := scriptFunction(t, "update.sh", "is_nonempty_regular_file")
	legacyFn := scriptFunction(t, "update.sh", "is_legacy_checksum_tag")
	checksumFn := scriptFunction(t, "update.sh", "verify_release_checksum")

	for _, tc := range []struct {
		name        string
		corrupt     bool
		sidecarCode string
		wantErr     string
	}{
		{"corrupt archive keeps live binary untouched", true, "200", "Failed to extract the x-ui release archive"},
		{"checksum mismatch keeps live binary untouched", false, "bad200", "Checksum mismatch"},
		{"sidecar 500 fails closed", false, "500", "Failed to verify checksum"},
		{"current release missing checksum fails closed", false, "404", "Failed to verify checksum"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			xuiDir := filepath.Join(root, "x-ui")
			svcDir := filepath.Join(root, "systemd")
			binDir := filepath.Join(root, "usrbin")
			for _, d := range []string{xuiDir, svcDir, binDir} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			liveBin := "#!/bin/bash\necho v-live-1.0\n"
			if err := os.WriteFile(filepath.Join(xuiDir, "x-ui"), []byte(liveBin), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(svcDir, "x-ui.service"), []byte("[Unit]\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			payloadPath := filepath.Join(root, "payload.tar.gz")
			if tc.corrupt {
				if err := os.WriteFile(payloadPath, []byte("not-a-valid-gzip-archive"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				tarBytes := makeReleaseTarGz(t, map[string]string{
					"x-ui/x-ui":    "#!/bin/bash\necho v-new-2.0\n",
					"x-ui/x-ui.sh": "#!/bin/bash\n",
				})
				if err := os.WriteFile(payloadPath, tarBytes, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			payloadSum := sha256.Sum256(mustRead(t, payloadPath))
			curlMock := filepath.Join(root, "mock-curl")
			curlBody := fmt.Sprintf(`#!/bin/bash
out=""
url=""
write_code=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        -o) out="$2"; shift 2 ;;
        -fLRo) out="$2"; shift 2 ;;
        -w) write_code="$2"; shift 2 ;;
        http*://*) url="$1"; shift ;;
        *) shift ;;
    esac
done
if [[ "$url" == *.sha256 ]]; then
    case %q in
        404) printf '404'; exit 0 ;;
        500) printf '500'; exit 0 ;;
        bad200)
            printf '0000000000000000000000000000000000000000000000000000000000000000  x-ui.tar.gz\n' > "$out"
            printf '200'
            exit 0 ;;
        200)
            printf '%%s  x-ui-linux-amd64.tar.gz\n' %q > "$out"
            printf '200'
            exit 0 ;;
    esac
fi
if [[ "$url" == *.tar.gz ]]; then
    cp %q "$out"
    exit 0
fi
exit 0
`, tc.sidecarCode, hex.EncodeToString(payloadSum[:]), toBashPath(payloadPath))
			if err := os.WriteFile(curlMock, []byte(curlBody), 0o700); err != nil {
				t.Fatal(err)
			}

			systemctlLog := filepath.Join(root, "systemctl.log")
			patched := strings.ReplaceAll(fn, "/usr/bin/x-ui", toBashPath(filepath.Join(binDir, "x-ui")))
			driver := fmt.Sprintf(`set -u
red= green= yellow= blue= plain=
release=ubuntu
xui_folder=%q
xui_service=%q
XUI_MAIN_FOLDER=%q
XUI_UPDATE_TAG=v3.8.0
xui_update_run_id=1
xui_update_status_file=%q
curl_bin=%q
curl_cmd=(%q)
arch() { echo amd64; }
load_xui_env() { :; }
require_repo_files() { return 0; }
systemctl() { printf '%%s\n' "$*" >> %q; }
pkill() { :; }
%s
%s
%s
%s
%s
%s
%s
%s
trap _report_update_exit EXIT
update_x-ui
`, toBashPath(xuiDir), toBashPath(svcDir), toBashPath(xuiDir),
				toBashPath(filepath.Join(root, "status.json")),
				toBashPath(curlMock), toBashPath(curlMock), toBashPath(systemctlLog),
				failFn, statusFn, reportFn, normalizeFn, regularFn, legacyFn, checksumFn, patched)

			out, err := runBashScript(t, bash, root, driver, "")
			if err == nil {
				t.Fatalf("expected update_x-ui to fail, but it succeeded:\n%s", out)
			}
			if !strings.Contains(out, tc.wantErr) {
				t.Errorf("expected error %q, got:\n%s", tc.wantErr, out)
			}
			gotBin, rerr := os.ReadFile(filepath.Join(xuiDir, "x-ui"))
			if rerr != nil || string(gotBin) != liveBin {
				t.Fatalf("live binary was modified or deleted: err=%v got=%q", rerr, string(gotBin))
			}
			if raw, _ := os.ReadFile(systemctlLog); strings.Contains(string(raw), "stop x-ui") {
				t.Errorf("systemctl stop x-ui was called before archive verification: %q", string(raw))
			}
			entries, _ := os.ReadDir(root)
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".x-ui-update-stage.") {
					t.Errorf("leaked staging directory: %s", e.Name())
				}
			}
		})
	}
}

// LUCX-HOOK: external services can keep a packaged Caddy binary running during an update.
func TestUpdateXuiReplacesRunningCaddyBinary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux executable inode locking")
	}
	bash := requireBash(t)
	root := t.TempDir()
	xuiDir := filepath.Join(root, "x-ui")
	svcDir := filepath.Join(root, "systemd")
	binDir := filepath.Join(root, "usrbin")
	for _, dir := range []string{filepath.Join(xuiDir, "bin"), svcDir, binDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	caddyName := "caddy-naive-linux-amd64"
	caddyPath := filepath.Join(xuiDir, "bin", caddyName)
	// Use a real ELF to reproduce ETXTBSY without downloading or binding ports with Caddy.
	liveCaddy, err := os.ReadFile(bash)
	if err != nil || !bytes.HasPrefix(liveCaddy, []byte("\x7fELF")) {
		t.Fatalf("expected a native Bash executable: %v", err)
	}
	customGeo := filepath.Join(xuiDir, "bin", "custom-geosite.dat")
	for path, content := range map[string][]byte{
		caddyPath:                             liveCaddy,
		filepath.Join(xuiDir, "x-ui"):         []byte("#!/bin/bash\necho v-live-1.0\n"),
		filepath.Join(svcDir, "x-ui.service"): []byte("[Unit]\nDescription=old x-ui\n"),
		customGeo:                             []byte("custom geodata"),
	} {
		if err := os.WriteFile(path, content, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	newCaddy := "#!/bin/bash\necho new-caddy\n"
	tarBytes := makeReleaseTarGz(t, map[string]string{
		"x-ui/x-ui":                      "#!/bin/bash\necho v-new-2.0\n",
		"x-ui/x-ui.sh":                   "#!/bin/bash\n",
		"x-ui/x-ui.service":              "[Unit]\nDescription=new x-ui\n",
		"x-ui/bin/xray-linux-amd64":      "#!/bin/bash\n",
		"x-ui/bin/install-awg-module.sh": "#!/bin/bash\nexit 0\n",
		"x-ui/bin/" + caddyName:          newCaddy,
	})
	sum := sha256.Sum256(tarBytes)
	payloadPath := filepath.Join(root, "release.tar.gz")
	if err := os.WriteFile(payloadPath, tarBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	fn := scriptFunction(t, "update.sh", "update_x-ui")
	fn = strings.NewReplacer(
		"/usr/bin/x-ui", toBashPath(filepath.Join(binDir, "x-ui")),
		"/var/log/x-ui", toBashPath(filepath.Join(root, "log")),
		"/etc/x-ui/.awg-reboot-needed", toBashPath(filepath.Join(root, "awg-reboot-needed")),
	).Replace(fn)
	failFn := scriptFunction(t, "update.sh", "_fail")
	normalizeFn := scriptFunction(t, "update.sh", "normalize_xui_folder")
	regularFn := scriptFunction(t, "update.sh", "is_nonempty_regular_file")
	legacyFn := scriptFunction(t, "update.sh", "is_legacy_checksum_tag")
	checksumFn := scriptFunction(t, "update.sh", "verify_release_checksum")
	systemctlLog := filepath.Join(root, "systemctl.log")
	driver := fmt.Sprintf(`set -u
red= green= yellow= blue= plain=
release=ubuntu
xui_folder=%q
xui_service=%q
XUI_MAIN_FOLDER=%q
XUI_UPDATE_TAG=v3.8.0
curl_cmd=(mock_curl)
arch() { echo amd64; }
load_xui_env() { :; }
require_repo_files() { :; }
systemctl() { printf '%%s\n' "$*" >> %q; }
pkill() { :; }
chown() { :; }
setup_fail2ban() { :; }
config_after_update() { :; }
_install_xui_service_unit() { cp -f "$1" "${xui_service}/x-ui.service"; }
mock_curl() {
    local out="" url=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            -o|-fLRo) out="$2"; shift 2 ;;
            http*://*) url="$1"; shift ;;
            *) shift ;;
        esac
    done
    if [[ "$url" == *.sha256 ]]; then
        printf '%%s  x-ui-linux-amd64.tar.gz\n' %q > "$out"
        printf '200'
    elif [[ "$url" == *.tar.gz ]]; then
        cp %q "$out"
    else
        return 1
    fi
}
%s
%s
%s
%s
%s
%s

caddy_path=%q
ready=%q
alive=%q
fifo=%q
mkfifo "$fifo" || exit 1
exec 8<>"$fifo"
"$caddy_path" --noprofile --norc -c '
    printf "ready\n" > "$1"
    read -r -t 30 message <&8 && [[ "$message" == "still running" ]] || exit 1
    printf "alive\n" > "$2"
' caddy "$ready" "$alive" &
caddy_pid=$!
trap 'kill "$caddy_pid" 2>/dev/null || true; wait "$caddy_pid" 2>/dev/null || true' EXIT
for ((i=0; i<100; i++)); do
    [[ -s "$ready" ]] && break
    kill -0 "$caddy_pid" || exit 1
    sleep 0.05
done
[[ -s "$ready" && "$(readlink "/proc/$caddy_pid/exe")" == "$caddy_path" ]] || exit 1

update_x-ui
kill -0 "$caddy_pid" || exit 1
printf 'still running\n' >&8
wait "$caddy_pid" || exit 1
trap - EXIT
[[ "$(cat "$alive")" == "alive" ]] || exit 1
`, toBashPath(xuiDir), toBashPath(svcDir), toBashPath(xuiDir), toBashPath(systemctlLog),
		hex.EncodeToString(sum[:]), toBashPath(payloadPath), failFn, normalizeFn, regularFn, legacyFn, checksumFn, fn,
		toBashPath(caddyPath), toBashPath(filepath.Join(root, "ready")),
		toBashPath(filepath.Join(root, "alive")), toBashPath(filepath.Join(root, "caddy.fifo")))

	out, err := runBashScript(t, bash, root, driver, "")
	if err != nil {
		t.Fatalf("update_x-ui failed while Caddy was executing: %v\n%s", err, out)
	}
	gotCaddy, err := os.ReadFile(caddyPath)
	if err != nil || string(gotCaddy) != newCaddy {
		t.Fatalf("running Caddy binary was not replaced: %v", err)
	}
	if got, err := exec.CommandContext(t.Context(), caddyPath).CombinedOutput(); err != nil || string(got) != "new-caddy\n" {
		t.Fatalf("new Caddy executable cannot start: %v, output=%q", err, got)
	}
	if got, err := os.ReadFile(customGeo); err != nil || string(got) != "custom geodata" {
		t.Fatalf("custom geodata was lost: %v, content=%q", err, got)
	}
	if log, err := os.ReadFile(systemctlLog); err != nil || !strings.Contains(string(log), "start x-ui\n") {
		t.Fatalf("panel was not started after update: %v, log=%q", err, log)
	}
}

// END LUCX-HOOK

func TestInstallXuiCustomFolderAndCorruptArchive(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "install.sh", "install_x-ui")
	checksumFn := scriptFunction(t, "install.sh", "verify_release_checksum")
	legacyFn := scriptFunction(t, "install.sh", "is_legacy_checksum_tag")
	regularFn := scriptFunction(t, "install.sh", "is_nonempty_regular_file")
	cleanupFn := scriptFunction(t, "install.sh", "_cleanup_install_exit")
	normalizeFn := scriptFunction(t, "install.sh", "normalize_xui_folder")

	t.Run("custom XUI_MAIN_FOLDER extracts matching archive cleanly", func(t *testing.T) {
		root := t.TempDir()
		customDir := filepath.Join(root, "custom-lucx")
		svcDir := filepath.Join(root, "systemd")
		binDir := filepath.Join(root, "usrbin")
		logDir := filepath.Join(root, "varlog")
		for _, d := range []string{svcDir, binDir, logDir} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}

		tarBytes := makeReleaseTarGz(t, map[string]string{
			"x-ui/x-ui":                      "#!/bin/bash\necho installed-custom-v2\n",
			"x-ui/x-ui.sh":                   "#!/bin/bash\n",
			"x-ui/bin/xray-linux-amd64":      "#!/bin/bash\n",
			"x-ui/x-ui.service":              "[Unit]\nDescription=x-ui\n",
			"x-ui/bin/install-awg-module.sh": "#!/bin/bash\nexit 0\n",
		})
		sum := sha256.Sum256(tarBytes)
		sumHex := hex.EncodeToString(sum[:])
		payloadPath := filepath.Join(root, "release.tar.gz")
		if err := os.WriteFile(payloadPath, tarBytes, 0o600); err != nil {
			t.Fatal(err)
		}

		patched := strings.ReplaceAll(fn, "/usr/bin/x-ui", toBashPath(filepath.Join(binDir, "x-ui")))
		patched = strings.ReplaceAll(patched, "/var/log/x-ui", toBashPath(logDir))

		driver := fmt.Sprintf(`set -u
red= green= yellow= blue= plain=
release=ubuntu
xui_folder=%q
xui_service=%q
XUI_MAIN_FOLDER=%q
LUCX_HOST_TUNE=0
arch() { echo amd64; }
load_xui_env() { :; }
resolve_latest_tag() { echo v3.8.0; }
require_repo_files() { return 0; }
lucx_fetch_geofiles() { return 0; }
lucx_fetch_ipdb() { return 0; }
config_after_install() { :; }
setup_fail2ban() { :; }
_install_xui_service_unit() { cp -f "$1" "${xui_service}/x-ui.service"; }
systemctl() { :; }
chown() { :; }
curl() {
    local out="" url=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            -o|-fLRo) out="$2"; shift 2 ;;
            -w|--retry|--retry-delay|--connect-timeout|--speed-limit|--speed-time|--max-time) shift 2 ;;
            http*://*) url="$1"; shift ;;
            *) shift ;;
        esac
    done
    if [[ "$url" == *.sha256 ]]; then
        printf '%s  x-ui-linux-amd64.tar.gz\n' > "$out"
        printf '200'
        return 0
    fi
    if [[ "$url" == *.tar.gz ]]; then
        cp %q "$out"
        return 0
    fi
    if [[ "$url" == */x-ui.sh ]]; then
        printf '#!/bin/bash\necho cli\n' > "$out"
        return 0
    fi
    return 0
}
%s
%s
%s
%s
%s
%s
install_x-ui
`, toBashPath(customDir)+"/", toBashPath(svcDir), toBashPath(customDir)+"/",
			sumHex, toBashPath(payloadPath), checksumFn, legacyFn, regularFn, cleanupFn, normalizeFn, patched)

		out, err := runBashScript(t, bash, root, driver, "")
		if err != nil {
			t.Fatalf("install_x-ui with custom XUI_MAIN_FOLDER failed: %v\n%s", err, out)
		}
		got, err := os.ReadFile(filepath.Join(customDir, "x-ui"))
		if err != nil || !strings.Contains(string(got), "installed-custom-v2") {
			t.Fatalf("expected binary installed in %s: err=%v got=%q", customDir, err, string(got))
		}
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".x-ui-install-stage.") || strings.HasSuffix(e.Name(), ".tar.gz") && e.Name() != "release.tar.gz" {
				t.Errorf("leftover install artifact: %s", e.Name())
			}
		}
	})

	t.Run("corrupt archive leaves existing custom installation untouched", func(t *testing.T) {
		root := t.TempDir()
		customDir := filepath.Join(root, "custom-lucx")
		binDir := filepath.Join(root, "usrbin")
		if err := os.MkdirAll(customDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(binDir, 0o700); err != nil {
			t.Fatal(err)
		}
		liveBin := "#!/bin/bash\necho live-v1\n"
		if err := os.WriteFile(filepath.Join(customDir, "x-ui"), []byte(liveBin), 0o700); err != nil {
			t.Fatal(err)
		}
		corruptPath := filepath.Join(root, "corrupt.tar.gz")
		corruptBytes := []byte("corrupt-tarball-data")
		if err := os.WriteFile(corruptPath, corruptBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		corruptSum := sha256.Sum256(corruptBytes)
		systemctlLog := filepath.Join(root, "systemctl.log")

		patched := strings.ReplaceAll(fn, "/usr/bin/x-ui", toBashPath(filepath.Join(binDir, "x-ui")))
		driver := fmt.Sprintf(`set -u
red= green= yellow= blue= plain=
release=ubuntu
xui_folder=%q
XUI_MAIN_FOLDER=%q
arch() { echo amd64; }
load_xui_env() { :; }
resolve_latest_tag() { echo v3.8.0; }
require_repo_files() { return 0; }
systemctl() { printf '%%s\n' "$*" >> %q; }
curl() {
    local out="" url=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            -o|-fLRo) out="$2"; shift 2 ;;
            -w|--retry|--retry-delay|--connect-timeout|--speed-limit|--speed-time|--max-time) shift 2 ;;
            http*://*) url="$1"; shift ;;
            *) shift ;;
        esac
    done
    if [[ "$url" == *.sha256 ]]; then
        printf '%%s  x-ui-linux-amd64.tar.gz\n' %q > "$out"
        printf '200'
        return 0
    fi
    if [[ "$url" == *.tar.gz ]]; then
        cp %q "$out"
        return 0
    fi
    if [[ "$url" == */x-ui.sh ]]; then
        printf '#!/bin/bash\necho cli\n' > "$out"
        return 0
    fi
    return 0
}
%s
%s
%s
%s
%s
install_x-ui
`, toBashPath(customDir), toBashPath(customDir), toBashPath(systemctlLog),
			hex.EncodeToString(corruptSum[:]), toBashPath(corruptPath), checksumFn, legacyFn, regularFn, cleanupFn, patched)

		out, err := runBashScript(t, bash, root, driver, "")
		if err == nil {
			t.Fatalf("expected corrupt archive install to fail:\n%s", out)
		}
		got, rerr := os.ReadFile(filepath.Join(customDir, "x-ui"))
		if rerr != nil || string(got) != liveBin {
			t.Fatalf("live binary was modified on corrupt archive: err=%v got=%q", rerr, string(got))
		}
		if raw, _ := os.ReadFile(systemctlLog); strings.Contains(string(raw), "stop x-ui") {
			t.Errorf("systemctl stop x-ui was called before archive extraction: %q", string(raw))
		}
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".x-ui-install-stage.") || strings.HasSuffix(e.Name(), "custom-lucx-linux-amd64.tar.gz") {
				t.Errorf("leftover install artifact: %s", e.Name())
			}
		}
	})
}
