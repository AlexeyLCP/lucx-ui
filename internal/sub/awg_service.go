// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"fmt"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/awg/vpnuri"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// SubAwgService builds AmneziaWG client subscription bodies (.conf / vpn://)
// for a given subId, reusing BuildAwgClientConf.
type SubAwgService struct {
	SubService *SubService
}

func NewSubAwgService(sub *SubService) *SubAwgService {
	return &SubAwgService{SubService: sub}
}

// GetAwg returns the subscription body and Subscription-Userinfo header.
// format: "" or "conf" → plain .conf (multi-inbound separated by "# ---");
// "vpn" → vpn:// lines (one per conf). inboundId > 0 keeps only that inbound.
func (s *SubAwgService) GetAwg(subId, host, format string, inboundId int, observation ...*subscriptionFetchObservation) (body, header string, err error) {
	subReq := s.SubService.ForRequest(host)
	if len(observation) > 0 {
		subReq.fetchObservation = observation[0]
	}
	subReq.subscriptionBody = true
	inbounds, err := subReq.getInboundsBySubId(subId)
	if err != nil {
		return "", "", err
	}

	var confs []string
	seenEmails := make(map[string]struct{})
	for _, inbound := range inbounds {
		if inbound.Protocol != model.AWG || !awgInboundWanted(inbound.Id, inboundId) {
			continue
		}
		if inbound.BalancerOnly {
			continue
		}
		clients := subReq.matchingClients(inbound, subId)
		if len(clients) == 0 {
			continue
		}
		// LUCX-HOOK: /panel/hosts override — one conf per endpoint, the same tier
		// logic (client binding → group → inbound hosts) as the raw links.
		baseEps, closed := subReq.hostEndpoints(inbound, "raw")
		if closed {
			continue
		}
		fallbackHost := subReq.resolveInboundAddress(inbound)
		if fallbackHost == "" {
			fallbackHost = host
		}
		for i := range clients {
			client := clients[i]
			if !client.Enable || strings.TrimSpace(client.PrivateKey) == "" {
				continue
			}
			seenEmails[client.Email] = struct{}{}
			eps, bound := subReq.selectHostEndpoints(inbound, client, "raw", baseEps)
			if len(eps) == 0 && bound {
				continue
			}
			if len(eps) == 0 {
				eps = []map[string]any{{"dest": fallbackHost, "port": float64(inbound.Port), "remark": ""}}
			}
			for _, ep := range eps {
				dest, _ := ep["dest"].(string)
				portF, okPort := ep["port"].(float64)
				if dest == "" || !okPort {
					continue
				}
				conf, confErr := service.BuildAwgClientConf(inbound, &client, dest, int(portF))
				if confErr != nil || strings.TrimSpace(conf) == "" {
					continue
				}
				// Label multi-inbound confs so operators can split them.
				label := inbound.Remark
				if label == "" {
					label = inbound.Tag
				}
				if epRemark, _ := ep["remark"].(string); epRemark != "" && label != "" {
					label += " - " + epRemark
				} else if epRemark != "" {
					label = epRemark
				}
				if label != "" {
					label = strings.NewReplacer("\n", " ", "\r", " ").Replace(label)
					conf = "# " + label + "\n" + conf
				}
				confs = append(confs, conf)
			}
		}
	}

	if len(confs) == 0 {
		return "", "", nil
	}

	emails := make([]string, 0, len(seenEmails))
	for e := range seenEmails {
		emails = append(emails, e)
	}
	traffic, _ := subReq.AggregateTrafficByEmails(emails)
	header = fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d",
		traffic.Up, traffic.Down, traffic.Total, traffic.ExpiryTime/1000)

	format = strings.ToLower(strings.TrimSpace(format))
	if format == "vpn" {
		var lines []string
		for _, conf := range confs {
			uri, uriErr := vpnuri.EncodeConf(conf)
			if uriErr != nil {
				// Fall back to conf block if encode fails for one entry.
				lines = append(lines, conf)
				continue
			}
			lines = append(lines, uri)
		}
		return strings.Join(lines, "\n"), header, nil
	}

	return strings.Join(confs, "\n\n# ---\n\n"), header, nil
}

func awgInboundWanted(id, filter int) bool {
	return filter <= 0 || id == filter
}
