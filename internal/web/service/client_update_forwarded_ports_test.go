package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestUpdatePersistsForwardedPortsOnAWG(t *testing.T) {
	setupBulkDB(t)
	inboundSvc := &InboundService{}
	svc := &ClientService{}

	seeded := model.Client{
		Email:      "fwd@x",
		SubID:      "sub-fwd",
		Enable:     true,
		PublicKey:  "pub",
		PrivateKey: "priv",
		AllowedIPs: []string{"10.8.0.2/32"},
	}
	ib := mkInbound(t, 51820, model.AWG, clientsSettings(t, []model.Client{seeded}))
	if err := svc.SyncInbound(nil, ib.Id, []model.Client{seeded}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	updated := seeded
	// LUCX-HOOK: upstream 3.12 pointer — explicit spec, "" included.
	spec := "8080"
	updated.ForwardedPorts = &spec
	if _, err := svc.Update(inboundSvc, lookupClientRecord(t, "fwd@x").Id, updated, 0); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if got := inboundForwardedPorts(t, inboundSvc, ib.Id, "fwd@x"); got != "8080" {
		t.Fatalf("inbound forwardedPorts = %q, want 8080", got)
	}
	if got := lookupClientRecord(t, "fwd@x").ForwardedPorts; got != "8080" {
		t.Fatalf("client record forwardedPorts = %q, want 8080", got)
	}
}
