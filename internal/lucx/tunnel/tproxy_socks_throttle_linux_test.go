//go:build linux

// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestShouldLogOriginalDestFailureThrottlesWithinGate(t *testing.T) {
	prev := lastOrigDestLog.Swap(0)
	t.Cleanup(func() { lastOrigDestLog.Store(prev) })

	base := int64(1_000_000_000_000)
	if !shouldLogOriginalDestFailure(base) {
		t.Fatal("first failure must be logged")
	}
	if shouldLogOriginalDestFailure(base + int64(time.Second)) {
		t.Fatal("failure within origDestLogGate must be suppressed")
	}
	if shouldLogOriginalDestFailure(base + int64(origDestLogGate) - 1) {
		t.Fatal("failure just before origDestLogGate expires must be suppressed")
	}
	if !shouldLogOriginalDestFailure(base + int64(origDestLogGate)) {
		t.Fatal("failure once origDestLogGate elapsed must be logged")
	}
	if shouldLogOriginalDestFailure(base + int64(origDestLogGate) + int64(time.Second)) {
		t.Fatal("subsequent failure inside new gate window must be suppressed")
	}
}

func TestShouldLogOriginalDestFailureConcurrentSingleWinner(t *testing.T) {
	prev := lastOrigDestLog.Swap(0)
	t.Cleanup(func() { lastOrigDestLog.Store(prev) })

	const workers = 32
	now := int64(2_000_000_000_000)
	start := make(chan struct{})
	var logged atomic.Int32
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			<-start
			if shouldLogOriginalDestFailure(now) {
				logged.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := logged.Load(); got != 1 {
		t.Fatalf("concurrent failures at identical timestamp logged %d times, want 1", got)
	}
}
