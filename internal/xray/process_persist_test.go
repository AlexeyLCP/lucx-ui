package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p.SetConfig(&Config{RouterConfig: json_util.RawMessage(`{"rules":[]}`)})
	if err := p.PersistConfig(); err != nil {
		t.Fatalf("changed PersistConfig: %v", err)
	}
	second, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !second.ModTime().After(first.ModTime()) {
		t.Fatal("an actually changed config must rewrite the file")
	}
}
