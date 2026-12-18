package awg

import (
	"runtime"
	"sync"
	"testing"
)

// TestManagerCleanupFlushesPeerRoutesBeforeDelete verifies that Remove,
// Reconcile, and StopAll invoke flushPeerRoutesLocked while the managed entry
// is still present in m.procs (previously delete(m.procs, id) ran first,
// turning flushPeerRoutesLocked into a silent no-op).
func TestManagerCleanupFlushesPeerRoutesBeforeDelete(t *testing.T) {
	origDir := awgConfigDir
	origNet := netClassBase
	origQuick := awgQuickFunc
	awgConfigDir = t.TempDir()
	netClassBase = t.TempDir()
	awgQuickFunc = func(verb, confPath string) ([]byte, error) { return nil, nil }
	t.Cleanup(func() {
		awgConfigDir = origDir
		netClassBase = origNet
		awgQuickFunc = origQuick
	})

	newEntry := func(id int) *managed {
		return &managed{
			proc:       newProcess("awgtest", configPathForID(id), "test"),
			ifname:     "awgtest",
			peerRoutes: []string{"192.0.2.0/24"},
		}
	}

	t.Run("Remove flushes peer routes before deleting entry", func(t *testing.T) {
		m := &Manager{procs: map[int]*managed{}, swept: true}
		entry := newEntry(1)
		m.procs[1] = entry
		m.Remove(1)
		if _, ok := m.procs[1]; ok {
			t.Fatal("m.procs[1] still present after Remove")
		}
		if runtime.GOOS == "linux" && len(entry.peerRoutes) != 0 {
			t.Fatalf("peerRoutes = %v, want flushed before delete", entry.peerRoutes)
		}
	})

	t.Run("Reconcile flushes peer routes before deleting entry", func(t *testing.T) {
		m := &Manager{procs: map[int]*managed{}, swept: true}
		entry := newEntry(2)
		m.procs[2] = entry
		m.Reconcile(nil)
		if _, ok := m.procs[2]; ok {
			t.Fatal("m.procs[2] still present after Reconcile(nil)")
		}
		if runtime.GOOS == "linux" && len(entry.peerRoutes) != 0 {
			t.Fatalf("peerRoutes = %v, want flushed before delete", entry.peerRoutes)
		}
	})

	t.Run("StopAll flushes peer routes before deleting entry", func(t *testing.T) {
		m := &Manager{procs: map[int]*managed{}, swept: true}
		entry := newEntry(3)
		m.procs[3] = entry
		m.StopAll()
		if len(m.procs) != 0 {
			t.Fatalf("len(m.procs) = %d, want 0 after StopAll", len(m.procs))
		}
		if runtime.GOOS == "linux" && len(entry.peerRoutes) != 0 {
			t.Fatalf("peerRoutes = %v, want flushed before delete", entry.peerRoutes)
		}
	})
}

// TestModuleSupportsAwgConcurrentAccess exercises ModuleSupportsAwg3,
// SetModuleSupportsAwg3, ModuleSupportsAwg31, and SetModuleSupportsAwg31
// concurrently under -race.
func TestModuleSupportsAwgConcurrentAccess(t *testing.T) {
	t.Cleanup(func() {
		SetModuleSupportsAwg3(nil)
		SetModuleSupportsAwg31(nil)
	})

	yes := true
	no := false

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if (idx+j)%2 == 0 {
					SetModuleSupportsAwg3(&yes)
					SetModuleSupportsAwg31(&no)
				} else {
					SetModuleSupportsAwg3(&no)
					SetModuleSupportsAwg31(&yes)
				}
				_ = ModuleSupportsAwg3()
				_ = ModuleSupportsAwg31()
			}
		}(i)
	}
	wg.Wait()
}
