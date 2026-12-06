package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
)

func TestPersistConfigWritesCurrentSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	p := NewTestProcess(&Config{RouterConfig: json_util.RawMessage(`{"rules":[]}`)}, path)

	p.SetConfig(&Config{RouterConfig: json_util.RawMessage(`{"rules":[{"outboundTag":"warp"}]}`)})
	if err := p.PersistConfig(); err != nil {
		t.Fatalf("PersistConfig: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"outboundTag": "warp"`) && !strings.Contains(string(data), `"outboundTag":"warp"`) {
		t.Fatalf("config file does not hold the new routing:\n%s", data)
	}

	// Re-persisting the same snapshot must not touch the file: Xray-core's own
	// config watcher hot-applies any file change it sees, and a pointless
	// rewrite right after boot rebuilt a REALITY/XHTTP handler half-initialized
	// (#241). mtime is the observable: it must stay at the first write.
	p.SetConfig(&Config{RouterConfig: json_util.RawMessage(`{"rules":[{"outboundTag":"warp"}]}`)})
	if err := p.PersistConfig(); err != nil {
		t.Fatalf("second PersistConfig: %v", err)
	}
	// Backdate the file so the next assertions do not depend on filesystem
	// mtime granularity: an identical write must keep the backdated stamp, a
	// changed one must move past it.
	t0 := time.Now().Add(-10 * time.Second)
	if err := os.Chtimes(path, t0, t0); err != nil {
		t.Fatal(err)
	}
	p.SetConfig(&Config{RouterConfig: json_util.RawMessage(`{"rules":[{"outboundTag":"warp"}]}`)})
	if err := p.PersistConfig(); err != nil {
		t.Fatalf("identical PersistConfig: %v", err)
	}
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if drift := st.ModTime().Sub(t0); drift > 500*time.Millisecond || drift < -500*time.Millisecond {
		t.Fatalf("an identical snapshot must not rewrite the file, mtime moved to %v", st.ModTime())
	}
	p.SetConfig(&Config{RouterConfig: json_util.RawMessage(`{"rules":[]}`)})
	if err := p.PersistConfig(); err != nil {
		t.Fatalf("changed PersistConfig: %v", err)
	}
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if !st.ModTime().After(t0) {
		t.Fatal("an actually changed config must rewrite the file")
	}
}
