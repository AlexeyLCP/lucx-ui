package sub

import (
	"encoding/base64"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-json"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestApplyRemarkToLinkRewritesFragment(t *testing.T) {
	link := "vless://uuid@example.com:443?security=reality&pbk=abc&sid=12#old-name"
	out := applyRemarkToLink(link, "DE-Provider")
	u, err := url.Parse(out)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if u.Fragment != "DE-Provider" {
		t.Fatalf("fragment = %q, want DE-Provider", u.Fragment)
	}
	// Everything before the fragment must be byte-for-byte preserved.
	if !strings.HasPrefix(out, "vless://uuid@example.com:443?security=reality&pbk=abc&sid=12#") {
		t.Fatalf("link body altered: %s", out)
	}
}

func TestApplyRemarkToLinkVmessSetsPs(t *testing.T) {
	payload := map[string]any{"v": "2", "ps": "old", "add": "1.2.3.4", "port": "443", "id": "uuid"}
	b, _ := json.Marshal(payload)
	link := "vmess://" + base64.StdEncoding.EncodeToString(b)

	out := applyRemarkToLink(link, "NL-Node")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(out, "vmess://"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["ps"] != "NL-Node" {
		t.Fatalf("ps = %v, want NL-Node", got["ps"])
	}
	if got["id"] != "uuid" {
		t.Fatalf("credentials lost: %v", got)
	}
}

func TestApplyRemarkEmptyKeepsLinkVerbatim(t *testing.T) {
	link := "trojan://pass@1.2.3.4:8443?security=tls#orig"
	if out := applyRemarkToLink(link, ""); out != link {
		t.Fatalf("empty remark altered link: %s", out)
	}
}

func TestParsedExternalOutboundTagsProxy(t *testing.T) {
	link := "vless://uuid@example.com:443?type=tcp&security=reality&pbk=abc&sid=12&fp=chrome#srv"
	data := parsedExternalOutbound(link)
	if data == nil {
		t.Fatal("expected an outbound, got nil")
	}
	var ob map[string]any
	if err := json.Unmarshal(data, &ob); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ob["tag"] != "proxy" {
		t.Fatalf("tag = %v, want proxy", ob["tag"])
	}
	if ob["protocol"] != "vless" {
		t.Fatalf("protocol = %v, want vless", ob["protocol"])
	}
}

func TestDecodeSubscriptionBodyBase64(t *testing.T) {
	plain := "vless://uuid@a.com:443#one\ntrojan://pw@b.com:8443#two\n"
	body := []byte(base64.StdEncoding.EncodeToString([]byte(plain)))
	links := decodeSubscriptionBody(body)
	if len(links) != 2 || links[0] != "vless://uuid@a.com:443#one" || links[1] != "trojan://pw@b.com:8443#two" {
		t.Fatalf("decoded links = %#v", links)
	}
}

func TestDecodeSubscriptionBodyPlainSkipsComments(t *testing.T) {
	body := []byte("# header\nvmess://abc\n\nnot-a-link\nss://def#x\n")
	links := decodeSubscriptionBody(body)
	if len(links) != 2 || links[0] != "vmess://abc" || links[1] != "ss://def#x" {
		t.Fatalf("decoded links = %#v", links)
	}
}

func TestExpandEntryLinkAppliesRemark(t *testing.T) {
	got := expandEntry(externalLinkEntry{Kind: model.ExternalLinkKindLink, Value: "trojan://pw@b.com:8443#orig", Remark: "DE"})
	if len(got) != 1 || got[0].Name != "DE" {
		t.Fatalf("expandEntry = %#v", got)
	}
}

func TestExpandEntrySubscriptionAppliesNamePrefix(t *testing.T) {
	const subURL = "https://provider.example/sub-prefix"
	subscriptionCache.Lock()
	subscriptionCache.m[subURL] = subscriptionCacheEntry{
		links:     []string{"trojan://pw@b.com:8443#HK-01"},
		fetchedAt: time.Now(),
	}
	subscriptionCache.Unlock()
	t.Cleanup(func() {
		subscriptionCache.Lock()
		delete(subscriptionCache.m, subURL)
		subscriptionCache.Unlock()
	})

	got := expandEntry(externalLinkEntry{
		Kind:       model.ExternalLinkKindSubscription,
		Value:      subURL,
		NamePrefix: "[zjh] ",
		Email:      "zjh",
	})
	if len(got) != 1 || got[0].Name != "[zjh] HK-01" {
		t.Fatalf("expandEntry = %#v", got)
	}
}

func TestExpandEntryLinkFallsBackToOriginalName(t *testing.T) {
	got := expandEntry(externalLinkEntry{Kind: model.ExternalLinkKindLink, Value: "trojan://pw@b.com:8443#orig", Remark: ""})
	if len(got) != 1 || got[0].Name != "orig" {
		t.Fatalf("expandEntry empty remark = %#v, want Name=orig", got)
	}
}

func TestLinkDisplayName(t *testing.T) {
	payload := map[string]any{"v": "2", "ps": "NL-Node", "add": "1.2.3.4", "port": "443", "id": "uuid"}
	b, _ := json.Marshal(payload)
	vmess := "vmess://" + base64.StdEncoding.EncodeToString(b)

	cases := []struct {
		link string
		want string
	}{
		{"vless://uuid@a.com:443#one", "one"},
		{"trojan://pw@b.com:8443#" + url.PathEscape("DE Node"), "DE Node"},
		{vmess, "NL-Node"},
		{"ss://def", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := linkDisplayName(c.link); got != c.want {
			t.Errorf("linkDisplayName(%q) = %q, want %q", c.link, got, c.want)
		}
	}
}

func TestClashProxyFromExternalTrojanReality(t *testing.T) {
	link := "trojan://provider-pass@37.27.201.56:8443?type=tcp&security=reality&sni=aws.amazon.com&pbk=PBK&sid=298b44&fp=chrome#srv"
	svc := NewSubClashService(false, "", false, NewSubService(""))
	proxy := svc.clashProxyFromExternal(link, "DE-Provider")
	if proxy == nil {
		t.Fatal("expected a clash proxy, got nil")
	}
	if proxy["type"] != "trojan" {
		t.Fatalf("type = %v, want trojan", proxy["type"])
	}
	if proxy["server"] != "37.27.201.56" {
		t.Fatalf("server = %v", proxy["server"])
	}
	if proxy["password"] != "provider-pass" {
		t.Fatalf("password = %v", proxy["password"])
	}
	if proxy["name"] != "DE-Provider" {
		t.Fatalf("name = %v", proxy["name"])
	}
	if proxy["tls"] != true {
		t.Fatalf("expected reality→tls true, got %v", proxy["tls"])
	}
}

// LUCX-HOOK (issue #136): $name macro inside stored sidecar URIs.
func TestExpandEntryAppliesNameMacro(t *testing.T) {
	got := expandEntry(externalLinkEntry{
		Kind:   model.ExternalLinkKindLink,
		Value:  "olcrtc://peer?cred@https://meet.jit.si/room-$name#KEY",
		Remark: "My Server",
	})
	if len(got) != 1 {
		t.Fatalf("expandEntry = %#v", got)
	}
	want := "olcrtc://peer?cred@https://meet.jit.si/room-My%20Server#KEY"
	if got[0].Link != want {
		t.Fatalf("macro link = %q, want %q", got[0].Link, want)
	}
	// olcRTC fragment is the crypto key — the remark must never rewrite it.
	if out := applyRemarkToLink(got[0].Link, got[0].Name); out != want {
		t.Fatalf("applyRemarkToLink corrupted olcrtc link: %q", out)
	}
}

func TestExpandEntrySidecarRemarkNeverRewritesLink(t *testing.T) {
	link := "csqtt://AAABAAEAAQABAAEAAQABAAEAAQABAAEA"
	got := expandEntry(externalLinkEntry{Kind: model.ExternalLinkKindLink, Value: link, Remark: "Node A"})
	if got[0].Link != link {
		t.Fatalf("csqtt link corrupted: %q", got[0].Link)
	}
	if out := applyRemarkToLink(link, "Node A"); out != link {
		t.Fatalf("applyRemarkToLink corrupted csqtt link: %q", out)
	}
}

func TestSidecarSubNameMacro(t *testing.T) {
	in := &model.Inbound{Protocol: model.Qwdtt, Remark: "S 1"}
	if got := sidecarSubNameMacro("qwdtt://config?peer=$name", in); got != "qwdtt://config?peer=S%201" {
		t.Fatalf("got %q", got)
	}
	if got := sidecarSubNameMacro("qwdtt://config?peer=$name", &model.Inbound{Protocol: model.Qwdtt, Remark: ""}); got != "qwdtt://config?peer=$name" {
		t.Fatalf("empty remark kept literal: %q", got)
	}
	vless := &model.Inbound{Protocol: model.VLESS, Remark: "S 1"}
	if got := sidecarSubNameMacro("vless://u@h:1#x", vless); got != "vless://u@h:1#x" {
		t.Fatalf("vless must be untouched: %q", got)
	}
}

// Only server links pass: an app deeplink or a plain URL from the provider would reach the
// subscriber's app as a directive (a routing profile, an import) the operator never chose.
func TestDecodeSubscriptionBodyKeepsOnlyServerShareLinks(t *testing.T) {
	body := []byte("VLESS://u@a:1#a\nincy://autorouting/onadd/https://p.example/r.json\nhttps://p.example/page\n" +
		"happ://routing/add/x\nvpn://payload\ntuic://u:p@a:1#t\nhy2://p@a:1#h\nmasque://a:1?type=masque#m\nnot a link://x\n")
	got := decodeSubscriptionBody(body)
	want := []string{"VLESS://u@a:1#a", "vpn://payload", "tuic://u:p@a:1#t", "hy2://p@a:1#h", "masque://a:1?type=masque#m"}
	if !slices.Equal(got, want) {
		t.Fatalf("decoded links = %q, want %q", got, want)
	}
}

func TestDecodeSubscriptionBodyKeepsLucxShareLinks(t *testing.T) {
	want := []string{
		"mierus://u:p@example.com:8443?profile=m&port=8443&protocol=TCP#Mieru",
		"mieru://u:p@example.com:8443#MieruLegacy",
		"olcrtc://peer?cred@https://meet.jit.si/room#KEY",
		"snolc://peer?cred@https://meet.jit.si/room#KEY",
		"tt://?AAECAwQ",
		"trusttunnel://u:p@example.com:443#TT",
		"qwdtt://config?name=Home&peer=1.2.3.4%3A56000&pass=x",
		"wdtt://1.2.3.4:56000:56001:9000:pass:abc",
		"csqtt://AAABAAEAAQABAAEAAQABAAEAAQABAAEA",
		"mrtt://AAABAAEAAQABAAEAAQABAAEAAQABAAEA",
		"freeturn://AAABAAEAAQABAAEAAQABAAEAAQABAAEA",
		"turnable://uuid:call@vk.com/vless#Turnable",
		"openflux://v1/Eg0IAxgCIAAoATgBQABKAQQBTAJAAQ",
		"dnst://t.example.com/vaydns/socks?pk=abc#VayDNS",
		"vaydns://t.example.com?pk=abc#Vay",
		"slipnet://AAABAAEAAQ",
		"masterdns://v1/dG9tbA",
		"stormdns://AAABAAEAAQ",
		"cottendns://AAABAAEAAQ",
		"soar://AAABAAEAAQ",
		"phobos://Y29uZg#user",
		"awg://key@example.com:51820#awg",
		"amneziawg://Y29uZg#amnezia",
		"aivpn://opaque-key",
		"naive+quic://u:p@example.com:443#NaiveQ",
		"masque://u:p@example.com:443#Masque",
		"shadowtls://pw@example.com:443#STLS",
		"snell://pw@example.com:443#Snell",
		"ssh://u:p@example.com:22#SSH",
		"socks5h://u:p@example.com:1080#Socks",
		"wireturn://eyJwcm9maWxlcyI6W119",
		"wt://eyJwcm9maWxlcyI6W119",
		"yptun://opaque",
		"rawline://opaque",
		"json://#eyJ0eXBlIjoidmxlc3MifQ",
		"throne://add/eyJ0eXBlIjoidmxlc3MifQ",
	}
	blocked := []string{
		"https://provider.example/page",
		"happ://routing/add/x",
		"incy://autorouting/onadd/x",
		"throne://route/eyJydWxlcyI6W119",
		"throne://add/",
		"v2rayng://install-sub?url=https://p.example/sub",
		"mierus://",
	}
	lines := append(blocked, want...)
	got := decodeSubscriptionBody([]byte(strings.Join(lines, "\n")))
	if !slices.Equal(got, want) {
		t.Fatalf("decoded links = %q, want %q", got, want)
	}
}

func TestApplyRemarkToLinkPreservesOpaqueSidecarPayloads(t *testing.T) {
	unchanged := []string{
		"OLCRTC://peer?cred@https://meet.jit.si/room#KEY",
		"snolc://peer?cred@https://meet.jit.si/room#KEY",
		"mrtt://AAABAAEAAQABAAEAAQABAAEAAQABAAEA",
		"freeturn://AAABAAEAAQABAAEAAQABAAEAAQABAAEA",
		"tt://?AAECAwQ",
		"masterdns://v1/dG9tbA",
		"stormdns://AAABAAEAAQ",
		"cottendns://AAABAAEAAQ",
		"soar://AAABAAEAAQ",
		"slipnet://AAABAAEAAQ",
		"aivpn://opaque-key",
		"dnst://eyJ0cmFuc3BvcnQiOiJ2YXlkbnMifQ",
		"json://#eyJ0eXBlIjoidmxlc3MifQ",
		"throne://add/eyJ0eXBlIjoidmxlc3MifQ",
		"throne://route/eyJydWxlcyI6W119",
		"wireturn://eyJwcm9maWxlcyI6W119",
		"wt://eyJwcm9maWxlcyI6W119",
		"yptun://opaque",
		"rawline://opaque",
		"happ://routing/onadd/eyJydWxlcyI6W119",
		"incy://autorouting/onadd/https://p.example/r.json",
		"v2rayng://install-sub?url=https://p.example/sub",
	}
	for _, raw := range unchanged {
		if got := applyRemarkToLink(raw, "[Ext] Node"); got != raw {
			t.Fatalf("applyRemarkToLink(%q) = %q, want untouched", raw, got)
		}
	}
	renameable := []struct {
		raw  string
		want string
	}{
		{
			raw:  "mierus://u:p@example.com:8443?port=8443&protocol=TCP#old",
			want: "mierus://u:p@example.com:8443?port=8443&protocol=TCP#%5BExt%5D%20Node",
		},
		{
			raw:  "phobos://Y29uZg#old",
			want: "phobos://Y29uZg#%5BExt%5D%20Node",
		},
		{
			raw:  "tt://u:p@example.com:443#old",
			want: "tt://u:p@example.com:443#%5BExt%5D%20Node",
		},
		{
			raw:  "awg://key@example.com:51820#old",
			want: "awg://key@example.com:51820#%5BExt%5D%20Node",
		},
		{
			raw:  "dnst://t.example.com/vaydns/socks?pk=abc#old",
			want: "dnst://t.example.com/vaydns/socks?pk=abc#%5BExt%5D%20Node",
		},
	}
	for _, tc := range renameable {
		if got := applyRemarkToLink(tc.raw, "[Ext] Node"); got != tc.want {
			t.Fatalf("applyRemarkToLink(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
