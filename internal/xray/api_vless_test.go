package xray

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/xtls/xray-core/proxy/vless"
	"google.golang.org/protobuf/proto"

	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
)

func TestBuildUserAccountPreservesVlessTestseedAndTestpreFromJSONNumber(t *testing.T) {
	raw := json_util.RawMessage(`{
		"clients": [
			{
				"id": "5f2eb9d6-3a2f-4a55-9812-6ea1e2f7a333",
				"email": "hot@example.test",
				"flow": "xtls-rprx-vision",
				"testseed": [900, 500, 900, 256],
				"testpre": 3
			}
		],
		"decryption": "none"
	}`)

	clients, _, ok := splitSettingsClients(raw)
	if !ok {
		t.Fatal("splitSettingsClients failed")
	}
	entry, exists := clients["hot@example.test"]
	if !exists {
		t.Fatal("client entry missing")
	}
	if _, isNum := entry.user["testpre"].(json.Number); !isNum {
		t.Fatalf("expected splitSettingsClients to decode testpre as json.Number, got %T", entry.user["testpre"])
	}

	tm, err := buildUserAccount("vless", entry.user)
	if err != nil {
		t.Fatalf("buildUserAccount: %v", err)
	}
	account := new(vless.Account)
	if err := proto.Unmarshal(tm.Value, account); err != nil {
		t.Fatalf("unmarshal vless account: %v", err)
	}
	wantSeed := []uint32{900, 500, 900, 256}
	if !reflect.DeepEqual(account.Testseed, wantSeed) {
		t.Fatalf("Testseed = %v, want %v", account.Testseed, wantSeed)
	}
	if account.Testpre != 3 {
		t.Fatalf("Testpre = %d, want 3", account.Testpre)
	}
}
