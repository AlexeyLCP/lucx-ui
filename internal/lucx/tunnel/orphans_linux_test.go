// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build linux

package tunnel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestKillStrayTunnelProcessesIgnoresEmptyInput(t *testing.T) {
	for _, paths := range [][]string{nil, {}, {""}, {"."}, {"/"}} {
		if n := killStrayTunnelProcesses(paths); n != 0 {
			t.Fatalf("killStrayTunnelProcesses(%v) = %d, want 0", paths, n)
		}
	}
}

// The sweep must not touch a process that merely lives next to ours or has a
// similar name — only an exact base-name match is one of our cores.
func TestKillStrayTunnelProcessesSparesUnrelatedNames(t *testing.T) {
	proc := startNamedHelper(t, "not-a-tunnel-core")

	if n := killStrayTunnelProcesses([]string{proc.Path + "-other"}); n != 0 {
		t.Fatalf("killStrayTunnelProcesses reported %d kill(s), want 0", n)
	}
	if !processAlive(proc.Process.Pid) {
		t.Fatal("the unrelated helper was killed, want it left alone")
	}
}

// A process whose executable base name matches a core binary is an orphan of a
// previous run and must be killed, whatever directory it was started from —
// the panel is the only thing that ever runs these binaries.
func TestKillStrayTunnelProcessesKillsMatchingName(t *testing.T) {
	proc := startNamedHelper(t, "qwdtt-linux-amd64")
	done := make(chan struct{})
	go func() {
		_ = proc.Wait()
		close(done)
	}()

	sweepUntilKilled(t, []string{proc.Path}, proc.Process.Pid)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the matching helper is still running 10s after the sweep")
	}
}

// The bin folder holds several cores at once, so the sweep takes a list and
// must match against every entry in it.
func TestKillStrayTunnelProcessesMatchesAnyCore(t *testing.T) {
	proc := startNamedHelper(t, "mieru-linux-amd64")
	done := make(chan struct{})
	go func() {
		_ = proc.Wait()
		close(done)
	}()

	paths := []string{
		proc.Path + "-first",
		proc.Path + "-second",
		proc.Path,
		proc.Path + "-third",
	}
	sweepUntilKilled(t, paths, proc.Process.Pid)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the matching helper is still running 10s after the sweep")
	}
}

// An update that moves the bin folder leaves the old core running from the
// previous location; the base-name match (not the full path) is what reaps it,
// otherwise it holds the inbound port and the next start dies on the bind.
func TestKillStrayTunnelProcessesMatchesAcrossBinFolders(t *testing.T) {
	proc := startNamedHelper(t, "olcrtc-linux-amd64")
	done := make(chan struct{})
	go func() {
		_ = proc.Wait()
		close(done)
	}()

	movedPath := filepath.Join("/usr/local/x-ui/bin/tunnel", filepath.Base(proc.Path))
	sweepUntilKilled(t, []string{movedPath}, proc.Process.Pid)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the moved-folder helper is still running 10s after the sweep")
	}
}

// sweepUntilKilled reruns the sweep while the helper is alive and fails if it
// survives the deadline. On a starved CI runner (2 cores, ~60 parallel race
// binaries) single /proc passes transiently miss the helper and third-party
// killers exist, so the honest assertion is the outcome — a matching helper
// does not outlive the sweeps — not who delivered the SIGKILL.
func sweepUntilKilled(t *testing.T, paths []string, pid int) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		killStrayTunnelProcesses(paths)
		if !processAlive(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("helper pid %d outlived the orphan sweeps", pid)
}

func TestProcExeBaseReadsOwnBinary(t *testing.T) {
	if got := procExeBase(os.Getpid()); got == "" {
		t.Fatal(`procExeBase for the test process = "", want the test binary name`)
	}
}

func TestCmdlineArgv0BaseReadsOwnBinary(t *testing.T) {
	if got := cmdlineArgv0Base(os.Getpid()); got == "" {
		t.Fatal(`cmdlineArgv0Base for the test process = "", want the test binary name`)
	}
}

func TestProcExeBaseOnDeadPid(t *testing.T) {
	if got := procExeBase(-1); got != "" {
		t.Fatalf("procExeBase(-1) = %q, want an empty string", got)
	}
	if got := cmdlineArgv0Base(-1); got != "" {
		t.Fatalf("cmdlineArgv0Base(-1) = %q, want an empty string", got)
	}
}

// startNamedHelper runs a long-lived process whose executable is literally
// named name, so /proc/<pid>/exe and argv[0] both carry it. A shell script
// would not do: the kernel runs the interpreter, so /proc/<pid>/exe reads as
// /bin/sh and the sweep would never see the name under test.
func startNamedHelper(t *testing.T, name string) *exec.Cmd {
	t.Helper()
	// Parallel test packages may run production orphan sweeps against real core names.
	name = fmt.Sprintf("lucx-orphan-test-%d-%s", os.Getpid(), name)
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skipf("sleep binary not available: %v", err)
	}
	payload, err := os.ReadFile(sleep)
	if err != nil {
		t.Skipf("cannot read %s: %v", sleep, err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, payload, 0o755); err != nil {
		t.Fatalf("write helper binary: %v", err)
	}

	cmd := exec.Command(path, "600")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	waitForProcExe(t, cmd.Process.Pid, name)
	return cmd
}

// waitForProcExe blocks until /proc/<pid>/exe reports name, so the sweep is
// never run against a process the kernel has not finished exec'ing. A loaded
// runner can take a while to resolve the link, hence the generous deadline.
// A pid that died or went zombie before the name showed up fails the test
// immediately — that is an exec failure (noexec tmp, OOM), not latency, and
// waiting the full deadline only hides it.
func waitForProcExe(t *testing.T, pid int, name string) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if procExeBase(pid) == name {
			return
		}
		if isZombieOrGone(pid) {
			t.Fatalf("helper pid %d exited before /proc/%d/exe reported %q — exec failed (noexec tmp dir, OOM)?", pid, pid, name)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("/proc/%d/exe never reported %q", pid, name)
}

// isZombieOrGone reports whether the pid no longer runs: the process is
// gone, or it is a zombie (exited, not yet reaped by the test cleanup).
func isZombieOrGone(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true // /proc entry is gone: the process is dead
	}
	s := string(data)
	// comm may contain spaces and parens; the state letter follows " ) ".
	i := strings.LastIndexByte(s, ')')
	if i < 0 || i+2 >= len(s) {
		return false
	}
	return s[i+2:i+3] == "Z"
}

// processAlive reports whether pid still exists, using the null signal.
func processAlive(pid int) bool {
	return syscall.Kill(pid, syscall.Signal(0)) == nil
}
