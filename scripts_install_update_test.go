package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func requireBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		if custom := strings.TrimSpace(os.Getenv("XUI_TEST_BASH")); custom != "" {
			return custom
		}
		t.Skip("installer regressions require a POSIX environment; set XUI_TEST_BASH to run on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is required for isolated script regression tests")
	}
	return bash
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

	for _, tc := range []struct {
		name        string
		corrupt     bool
		sidecarCode string
		wantErr     string
	}{
		{"corrupt archive keeps live binary untouched", true, "404", "Failed to extract the x-ui release archive"},
		{"checksum mismatch keeps live binary untouched", false, "bad200", "Checksum mismatch"},
		{"sidecar 500 fails closed", false, "500", "Failed to download the checksum"},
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
    esac
fi
if [[ "$url" == *.tar.gz ]]; then
    cp %q "$out"
    exit 0
fi
exit 0
`, tc.sidecarCode, toBashPath(payloadPath))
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
trap _report_update_exit EXIT
update_x-ui
`, toBashPath(xuiDir), toBashPath(svcDir), toBashPath(xuiDir),
				toBashPath(filepath.Join(root, "status.json")),
				toBashPath(curlMock), toBashPath(curlMock), toBashPath(systemctlLog),
				failFn, statusFn, reportFn, patched)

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

func TestInstallXuiCustomFolderAndCorruptArchive(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "install.sh", "install_x-ui")
	checksumFn := scriptFunction(t, "install.sh", "verify_release_checksum")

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
install_x-ui
`, toBashPath(customDir)+"/", toBashPath(svcDir), toBashPath(customDir)+"/",
			sumHex, toBashPath(payloadPath), checksumFn, patched)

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
		if err := os.WriteFile(corruptPath, []byte("corrupt-tarball-data"), 0o600); err != nil {
			t.Fatal(err)
		}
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
        printf '404'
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
install_x-ui
`, toBashPath(customDir), toBashPath(customDir), toBashPath(systemctlLog),
			toBashPath(corruptPath), checksumFn, patched)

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
