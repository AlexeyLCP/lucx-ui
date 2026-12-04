package service

import (
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

func TestApplyInside_XHTTP(t *testing.T) {
	coverUnselected := &model.Inbound{
		Id: 1, Protocol: model.Cover, Enable: true, Port: 443,
		Settings: `{"hostname":"other.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	coverSelected := &model.Inbound{
		Id: 2, Protocol: model.Cover, Enable: true, Port: 443,
		Settings: `{"hostname":"cover.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	xhttpCustom := &model.Inbound{
		Id: 10, Protocol: model.VLESS, Enable: true, Port: 8443,
		StreamSettings: `{"network":"xhttp","security":"tls","tlsSettings":{"serverName":"old.example.com"},"xhttpSettings":{"path":"/bridge-xh","host":"old.example.com"}}`,
	}
	xhttpRoot := &model.Inbound{
		Id: 11, Protocol: model.VLESS, Enable: true, Port: 8444,
		StreamSettings: `{"network":"xhttp","security":"none","xhttpSettings":{"path":"/"}}`,
	}

	byID := map[int]*model.Inbound{
		1:  coverUnselected,
		2:  coverSelected,
		10: xhttpCustom,
		11: xhttpRoot,
	}
	rows := []tunnel.PreviewRow{
		{InboundID: 1, Protocol: string(model.Cover), SNI: "other.example.com"},
		{InboundID: 2, Protocol: string(model.Cover), SNI: "cover.example.com"},
		{InboundID: 10, Protocol: string(model.VLESS), CanInside: true, Path: "/bridge-xh", NewPort: 1443},
		{InboundID: 11, Protocol: string(model.VLESS), CanInside: true, Path: "/", NewPort: 1444},
	}
	selected := map[int]bool{2: true}
	inside := map[int]bool{10: true, 11: true}

	gotPaths, err := applyInside(byID, rows, selected, inside, nil, "cover.example.com")
	if err != nil {
		t.Fatalf("applyInside failed: %v", err)
	}
	if gotPaths[10] != "/bridge-xh" {
		t.Fatalf("expected existing path /bridge-xh to be preserved, got %q", gotPaths[10])
	}
	if !strings.HasPrefix(gotPaths[11], "/") || gotPaths[11] == "/" {
		t.Fatalf("expected random non-root path for /, got %q", gotPaths[11])
	}
	if strings.Contains(coverUnselected.Settings, "/bridge-xh") {
		t.Fatalf("unselected cover must not receive routes: %s", coverUnselected.Settings)
	}
	for _, want := range []string{`"/bridge-xh"`, `"127.0.0.1:1443"`, `"` + gotPaths[11] + `"`, `"127.0.0.1:1444"`} {
		if !strings.Contains(coverSelected.Settings, want) {
			t.Fatalf("selected cover missing %s:\n%s", want, coverSelected.Settings)
		}
	}
	for _, want := range []string{`"path":"/bridge-xh"`, `"host":"cover.example.com"`, `"security":"none"`} {
		if !strings.Contains(xhttpCustom.StreamSettings, want) {
			t.Fatalf("xhttpCustom stream missing %s:\n%s", want, xhttpCustom.StreamSettings)
		}
	}
	if strings.Contains(xhttpCustom.StreamSettings, "tlsSettings") {
		t.Fatalf("xhttpCustom must drop tlsSettings:\n%s", xhttpCustom.StreamSettings)
	}
	if !strings.Contains(xhttpRoot.StreamSettings, `"path":"`+gotPaths[11]+`"`) ||
		!strings.Contains(xhttpRoot.StreamSettings, `"host":"cover.example.com"`) {
		t.Fatalf("xhttpRoot stream not updated:\n%s", xhttpRoot.StreamSettings)
	}
}
