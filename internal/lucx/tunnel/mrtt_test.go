package tunnel

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func mrttTestInbound() *model.Inbound {
	return &model.Inbound{
		Id:       7,
		Enable:   true,
		Port:     56100,
		Protocol: model.Mrtt,
		Remark:   "mrtt stand",
		Settings: `{"subHost":"203.0.113.10","routeThroughXray":true}`,
	}
}

func TestMrttConfigFromInbound_PortFollowsInbound(t *testing.T) {
	cfg, ok := MrttConfigFromInbound(mrttTestInbound())
	if !ok {
		t.Fatal("expected a config")
	}
	if cfg.ListenAddr != "0.0.0.0:56100" {
		t.Fatalf("listen = %q, want the inbound port", cfg.ListenAddr)
	}
	if cfg.TunAddr != "10.66.68.1/24" || cfg.DNS != "8.8.8.8" {
		t.Fatalf("defaults lost: %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestMrttValidate_TunAddrMaskWindow(t *testing.T) {
	cases := []struct {
		cidr string
		ok   bool
	}{
		{"10.66.68.1/24", true},
		{"10.66.68.1/16", true},
		{"10.66.68.0/24", false}, // network address — the logged mrtt crash loop
		{"10.66.68.1/25", false},
		{"10.66.68.1/8", false},
		{"not-a-cidr", false},
	}
	for _, tc := range cases {
		cfg := DefaultMrttConfig()
		cfg.TunAddr = tc.cidr
		err := cfg.Validate()
		if tc.ok != (err == nil) {
			t.Fatalf("tunAddr %q: err=%v, want ok=%v", tc.cidr, err, tc.ok)
		}
	}
}

func TestMrttInstanceFromInbound_InstanceModeArgs(t *testing.T) {
	inst, ok := MrttInstanceFromInbound(mrttTestInbound())
	if !ok || !inst.Enabled {
		t.Fatalf("instance = %+v ok=%v", inst, ok)
	}
	want := []string{
		"-listen", "0.0.0.0:56100",
		"-instance", "mrtt-7",
		"-no-nat", "-no-web",
		"-iface", "mrtt1",
		"-tun-addr", "10.66.68.1/24",
		"-dns", "8.8.8.8",
		"-config-dir", inst.Args[13],
		"-desired", inst.Args[15],
	}
	for i, w := range want {
		if inst.Args[i] != w {
			t.Fatalf("argv[%d] = %q, want %q (full: %v)", i, inst.Args[i], w, inst.Args)
		}
	}
	if !inst.RouteThroughXray || inst.TunName != MrttTunName(7) || inst.RouteTable != mrttRouteTable {
		t.Fatalf("routing state = %+v", inst)
	}
	if inst.RouteIfaces[0] != mrttIface {
		t.Fatalf("route ifaces = %v", inst.RouteIfaces)
	}
	if inst.ProbePort != 0 {
		t.Fatalf("mrtt listens UDP-only; probe port must stay 0, got %d", inst.ProbePort)
	}
}

func TestMrttInstanceFromInbound_Disabled(t *testing.T) {
	ib := mrttTestInbound()
	ib.Enable = false
	inst, ok := MrttInstanceFromInbound(ib)
	if !ok || inst.Enabled {
		t.Fatalf("disabled inbound must render a disabled instance, got %+v ok=%v", inst, ok)
	}
}

func TestMrttPassword_DerivedAndStable(t *testing.T) {
	secret := []byte("panel-secret")
	a := MrttPassword(secret, 7, "Alice@x")
	b := MrttPassword(secret, 7, "alice@X")
	if a != b || len(a) != 32 {
		t.Fatalf("password must be case-insensitive 32-hex, got %q vs %q", a, b)
	}
	if strings.ContainsAny(a, "| \t") {
		t.Fatalf("password violates the upstream charset: %q", a)
	}
	if MrttPassword(secret, 8, "alice@x") == a {
		t.Fatal("different inbound must derive a different password")
	}
	if MrttPassword([]byte("other"), 7, "alice@x") == a {
		t.Fatal("different secret must derive a different password")
	}
}

func TestMrttDesiredJSON_EnabledOnly(t *testing.T) {
	ib := mrttTestInbound()
	secret := []byte("panel-secret")
	clients := []model.Client{
		{Email: "alive@x", Enable: true},
		{Email: "off@x", Enable: false},
		{Email: "expired@x", Enable: true, ExpiryTime: 1000},
		{Email: "", Enable: true},
	}
	raw, err := MrttDesiredJSON(secret, ib, clients)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Passwords []struct {
			Password string `json:"password"`
			Name     string `json:"name"`
		} `json:"passwords"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Passwords) != 1 || parsed.Passwords[0].Name != "alive@x" {
		t.Fatalf("desired = %s, want exactly alive@x", raw)
	}
	if parsed.Passwords[0].Password != MrttPassword(secret, 7, "alive@x") {
		t.Fatal("desired password does not match the derivation")
	}
}

func TestMrttClientURI_Envelope(t *testing.T) {
	cfg, ok := MrttConfigFromInbound(mrttTestInbound())
	if !ok {
		t.Fatal("expected a config")
	}
	link := cfg.MrttClientURI(7, []byte("panel-secret"), "alive@x")
	const prefix = "mrtt://"
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link = %q", link)
	}
	raw, err := base64.RawURLEncoding.DecodeString(link[len(prefix):])
	if err != nil {
		t.Fatalf("payload is not base64url: %v", err)
	}
	if len(raw) < 12+16 {
		t.Fatalf("payload too short for nonce+tag: %d bytes", len(raw))
	}
	// Same inputs → same password, different random nonce: both links decrypt
	// to the same payload but the envelopes must not be byte-identical.
	second := cfg.MrttClientURI(7, []byte("panel-secret"), "alive@x")
	if second == link {
		t.Fatal("random nonce collapsed: two links are identical")
	}
	if !strings.HasPrefix(second, prefix) {
		t.Fatalf("second link = %q", second)
	}
}

func TestReadMrttPasswordCounters(t *testing.T) {
	dir := t.TempDir()
	got, err := ReadMrttPasswordCounters(dir)
	if err != nil || len(got) != 0 {
		t.Fatalf("missing passwords.json = %v, %v; want empty map, nil", got, err)
	}
	body := `{"passwords":{"pw1":{"up_bytes":120,"down_bytes":340},"pw2":{"up_bytes":-1,"down_bytes":5},"":{"up_bytes":1,"down_bytes":2}}}`
	if err := os.WriteFile(filepath.Join(dir, "passwords.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = ReadMrttPasswordCounters(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["pw1"].Up != 120 || got["pw1"].Down != 340 {
		t.Fatalf("counters = %+v, want only valid pw1", got)
	}
}

func TestCollectMrttMemberTrafficDeltas(t *testing.T) {
	m := newManager()
	first := map[string]MrttPasswordCounter{"pw1": {Up: 100, Down: 200}}
	if deltas := m.CollectMrttMemberTraffic("mrtt-1", first); len(deltas) != 0 {
		t.Fatalf("first scrape must establish baseline, got %+v", deltas)
	}
	next := map[string]MrttPasswordCounter{"pw1": {Up: 150, Down: 260}}
	deltas := m.CollectMrttMemberTraffic("mrtt-1", next)
	if len(deltas) != 1 || deltas[0].Password != "pw1" || deltas[0].Up != 50 || deltas[0].Down != 60 {
		t.Fatalf("deltas = %+v, want pw1 +50/+60", deltas)
	}
	reset := map[string]MrttPasswordCounter{"pw1": {Up: 7, Down: 9}}
	deltas = m.CollectMrttMemberTraffic("mrtt-1", reset)
	if len(deltas) != 1 || deltas[0].Up != 7 || deltas[0].Down != 9 {
		t.Fatalf("reset deltas = %+v, want fresh counters 7/9", deltas)
	}
	m.Remove("mrtt-1")
	if deltas := m.CollectMrttMemberTraffic("mrtt-1", reset); len(deltas) != 0 {
		t.Fatalf("after Remove first scrape must baseline again, got %+v", deltas)
	}
}

func TestMrttClientURI_NoHostNoLink(t *testing.T) {
	ib := mrttTestInbound()
	var s struct {
		SubHost string `json:"subHost"`
	}
	s.SubHost = ""
	ib.Settings = `{}`
	cfg, ok := MrttConfigFromInbound(ib)
	if !ok {
		t.Fatal("expected a config")
	}
	if cfg.MrttClientURI(7, []byte("panel-secret"), "alive@x") != "" {
		t.Fatal("no share host → no link")
	}
}
