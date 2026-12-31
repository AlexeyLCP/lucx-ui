// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package job

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestLocalTelemtInstancesSkipRemoteInbounds(t *testing.T) {
	nodeID := 7
	local := &model.Inbound{
		Id: 1, Enable: true, Port: 443, Protocol: model.Telemt,
		Settings: `{"tlsDomain":"telegram.example","clients":[{"email":"a@x","secret":"ee00","enable":true}]}`,
	}
	remote := &model.Inbound{
		Id: 2, NodeID: &nodeID, Enable: true, Port: 443, Protocol: model.Telemt,
		Settings: `{"tlsDomain":"telegram.example","clients":[{"email":"b@x","secret":"ee11","enable":true}]}`,
	}

	got := localTelemtInstances([]*model.Inbound{local, remote, nil})
	if len(got) != 1 || got[0].Key != "telemt-1" {
		t.Fatalf("local telemt instances = %+v, want only telemt-1", got)
	}
}
