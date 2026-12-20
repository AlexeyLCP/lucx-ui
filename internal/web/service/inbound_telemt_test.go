package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// Telemt is a standalone sidecar process (runtime/local.go), not an Xray
// protocol: rendering it into bin/config.json makes xray-core reject the whole
// config ("unknown config id: telemt", exit 23) and the watchdog crash-loops
// on it (#300). lucxRuntimeSidecar must exclude it from the generated config
// while the regular Xray inbounds keep flowing.
func TestGetXrayConfig_ExcludesTelemtInbound(t *testing.T) {
	setupConflictDB(t)
	useTestRuntimeManager(t).SetLocalRuntimeOverride(&fakeNodeRuntime{})
	db := database.GetDB()

	vless := &model.Inbound{
		UserId: 1, Tag: "in-32111-vless", Enable: true, Port: 32111, Protocol: model.VLESS,
		Settings: `{"clients":[],"decryption":"none"}`, StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	telemt := &model.Inbound{
		UserId: 1, Tag: "in-32112-telemt", Enable: true, Port: 32112, Protocol: model.Telemt,
		Settings: `{"clients":[{"email":"tg@x","secret":"ee16000000000000000000000000000000000000000000000000000000000000","enable":true}],"tlsDomain":"telegram.example"}`,
	}
	for _, ib := range []*model.Inbound{vless, telemt} {
		if err := db.Create(ib).Error; err != nil {
			t.Fatalf("create %s inbound: %v", ib.Protocol, err)
		}
	}

	cfg, err := (&XrayService{}).GetXrayConfig()
	if err != nil {
		t.Fatalf("GetXrayConfig: %v", err)
	}
	vlessFound, telemtFound := false, false
	for _, in := range cfg.InboundConfigs {
		switch in.Tag {
		case "in-32111-vless":
			vlessFound = true
		case "in-32112-telemt":
			telemtFound = true
		}
	}
	if telemtFound {
		t.Fatal("telemt inbound leaked into the generated Xray config")
	}
	if !vlessFound {
		t.Fatal("regular vless inbound missing from the generated config")
	}
}
