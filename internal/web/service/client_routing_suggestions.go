package service

import (
	"context"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// LUCX-HOOK: routing rules can match AWG/WG tunnel addresses and Naive inbound
// tags as well as Xray users. Only the fields needed to build those options
// are exposed, using the same bounded search as the upstream email picker.
type RoutingClientSuggestion struct {
	Email      string `json:"email" example:"alice@example.com"`
	AllowedIPs string `json:"allowedIPs" gorm:"column:allowed_ips" example:"10.8.0.2/32"`
	InboundIds []int  `json:"inboundIds" gorm:"-" example:"[3,5]"`
}

type RoutingClientSuggestions struct {
	Clients []RoutingClientSuggestion `json:"clients"`
}

func (s *ClientService) ListRoutingSuggestions(ctx context.Context, search string) (RoutingClientSuggestions, error) {
	db := database.GetDB().WithContext(ctx)
	query := db.Model(&model.ClientRecord{}).Where("email <> ''")
	if search = strings.TrimSpace(search); search != "" {
		variants := caseVariants(search)
		conditions, args := clientTextSearch(variants, []string{"email", "COALESCE(wg_allowed_ips, '')"})
		inboundConditions, inboundArgs := clientTextSearch(variants, []string{"i.tag", "i.protocol"})
		if strings.EqualFold(search, "wg") {
			inboundConditions = append(inboundConditions, "i.protocol = 'wireguard'")
		}
		conditions = append(conditions, "EXISTS (SELECT 1 FROM client_inbounds ci JOIN inbounds i ON i.id = ci.inbound_id WHERE ci.client_id = clients.id AND ("+strings.Join(inboundConditions, " OR ")+"))")
		query = query.Where("("+strings.Join(conditions, " OR ")+")", append(args, inboundArgs...)...)
	}
	result := RoutingClientSuggestions{Clients: make([]RoutingClientSuggestion, 0, clientEmailSuggestionLimit)}
	var rows []struct {
		ID         int
		Email      string
		AllowedIPs string `gorm:"column:allowed_ips"`
	}
	if err := query.Select("id, email, COALESCE(wg_allowed_ips, '') AS allowed_ips").Order("email").Limit(clientEmailSuggestionLimit).Scan(&rows).Error; err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, nil
	}
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	var links []model.ClientInbound
	if err := db.Select("client_id", "inbound_id").Where("client_id IN ?", ids).Order("inbound_id").Find(&links).Error; err != nil {
		return result, err
	}
	attachments := make(map[int][]int, len(ids))
	for _, link := range links {
		attachments[link.ClientId] = append(attachments[link.ClientId], link.InboundId)
	}
	for _, row := range rows {
		inboundIDs := attachments[row.ID]
		if inboundIDs == nil {
			inboundIDs = []int{}
		}
		result.Clients = append(result.Clients, RoutingClientSuggestion{Email: row.Email, AllowedIPs: row.AllowedIPs, InboundIds: inboundIDs})
	}
	return result, nil
}
