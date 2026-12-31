// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// awg_dkms_versions must read every registered amneziawg version from both
// dkms output shapes: 3.x prints "amneziawg/<ver>, <kernel>, ..." while 2.x
// printed "amneziawg, <ver>, <kernel>, ...". A version missed here stays
// registered, and `dkms autoinstall` on the next kernel upgrade rebuilds it
// over the pinned module (rolled-back module after reboot).
func TestInstallAwgModuleParsesDkmsVersions(t *testing.T) {
	bash := requireBash(t)
	fn := scriptFunction(t, "bin/install-awg-module.sh", "awg_dkms_versions")

	for _, tc := range []struct {
		name   string
		status string
		want   string
	}{
		{
			name: "dkms 3.x slash output",
			status: "amneziawg/63ed35de3d3f, 6.1.0-28-amd64, x86_64: installed\n" +
				"amneziawg/4569c4c, 6.1.0-28-amd64, x86_64: installed\n",
			want: "4569c4c\n63ed35de3d3f\n",
		},
		{
			name: "dkms 2.x comma output",
			status: "amneziawg, 63ed35de3d3f, 5.15.0-194-generic, x86_64: installed\n" +
				"amneziawg, old-pin, 5.15.0-194-generic, x86_64: installed\n",
			want: "63ed35de3d3f\nold-pin\n",
		},
		{
			name:   "no registered versions",
			status: "amneziawg: not found\n",
			want:   "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			binDir := filepath.Join(dir, "bin")
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			stub := "#!/bin/bash\ncat <<'OUT'\n" + tc.status + "OUT\n"
			if err := os.WriteFile(filepath.Join(binDir, "dkms"), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
			driver := "export PATH=\"" + toBashPath(binDir) + ":$PATH\"\n" + fn + "\nawg_dkms_versions\n"
			out, err := runBashScript(t, bash, dir, driver, "")
			if err != nil {
				t.Fatalf("awg_dkms_versions driver: %v\n%s", err, out)
			}
			if out != tc.want {
				t.Fatalf("awg_dkms_versions = %q, want %q", out, tc.want)
			}
		})
	}
}
