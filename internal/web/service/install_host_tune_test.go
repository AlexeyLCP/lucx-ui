// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"os"
	"strings"
	"testing"
)

// Issue #215: the installer must ship and invoke the host-tuning script
// through the same LUCX-HOOK channel as lucx-acme.sh, and the script itself
// must stay opt-out-able and never fatal. Static pins (the real effects of
// the script need a root Linux host — CI shellcheck lints it too).
func TestInstallScriptWiresHostTune(t *testing.T) {
	inst, err := os.ReadFile("../../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	got := string(inst)
	for _, want := range []string{
		"LUCX_HOST_TUNE:-1",
		"bin/lucx-host-tune.sh",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("install.sh lost the host-tune hook (%s)", want)
		}
	}
	// Opt-out wins over the hook.
	if idxTune := strings.Index(got, "LUCX_HOST_TUNE:-1"); idxTune < 0 {
		t.Fatal("opt-out gate missing")
	}

	// Issue #272: the AWG auto-reboot must be opt-out-able (--no-reboot /
	// XUI_AWG_AUTO_REBOOT=0) and keep the marker file so a manual reboot
	// finishes it; the flag must gate BEFORE the marker is removed.
	idxReboot := strings.Index(got, "XUI_AWG_AUTO_REBOOT:-1")
	if idxReboot < 0 {
		t.Fatal("install.sh lost the auto-reboot opt-out gate")
	}
	idxRm := strings.Index(got, "rm -f /etc/x-ui/.awg-reboot-needed")
	if idxRm < 0 || idxRm < idxReboot {
		t.Fatal("the marker removal must sit behind the opt-out gate")
	}
	if !strings.Contains(got, "AUTO-REBOOT DISABLED") || !strings.Contains(got, "--no-sysctl") {
		t.Fatal("install.sh lost the opt-out messaging/flags")
	}
	if !strings.Contains(got, "--no-reboot") || !strings.Contains(got, "--no-sysctl") {
		t.Fatal("install.sh lost the opt-out flags")
	}

	script, err := os.ReadFile("../../../bin/lucx-host-tune.sh")
	if err != nil {
		t.Fatal(err)
	}
	sg := string(script)
	for _, want := range []string{
		`LUCX_HOST_TUNE:-1`,
		"99-lucx-host-tune.conf",
		"LimitNOFILE=1048576",
		"exit 0",
	} {
		if !strings.Contains(sg, want) {
			t.Fatalf("lucx-host-tune.sh missing %q", want)
		}
	}
	// Never fatal: the script must not use set -e (a failing sysctl on a
	// container host must not abort the installer).
	if strings.Contains(sg, "set -e") {
		t.Fatal("host-tune script must not use set -e")
	}
}
