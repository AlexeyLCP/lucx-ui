// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
	"github.com/mhsanaei/3x-ui/v3/internal/util/random"

	"gorm.io/gorm"
)

type GatewayApplyRequest struct {
	Selected     []int             `json:"selected"`
	Steal        []int             `json:"steal"`
	PublicHost   string            `json:"publicHost"`
	LogLevel     string            `json:"logLevel,omitempty"`
	UFW          bool              `json:"ufw"`
	HidePanel    bool              `json:"hidePanel"`
	HideNaive    []int             `json:"hideNaive"`
	NaiveCoverID int               `json:"naiveCoverId,omitempty"`
	Inside       []int             `json:"inside"`
	Paths        map[string]string `json:"paths"`
	SNI          map[string]string `json:"sni"`
}

type GatewayPreviewResult struct {
	Applied    bool                `json:"applied"`
	PublicHost string              `json:"publicHost"`
	BindIP     string              `json:"bindIP"`
	LogLevel   string              `json:"logLevel"`
	Rows       []tunnel.PreviewRow `json:"rows"`
	MaskedIds  []int               `json:"maskedIds,omitempty"`
	UFW        bool                `json:"ufw"`
	UFWAllow   []string            `json:"ufwAllow,omitempty"`
	HidePanel  bool                `json:"hidePanel"`
	WebPort    int                 `json:"webPort,omitempty"`
	WebTLS     bool                `json:"webTLS,omitempty"`
}

func (s *InboundService) GatewayPreview(gatewayID int, publicHost string) (*GatewayPreviewResult, error) {
	gw, others, err := s.gatewayAndOthers(gatewayID)
	if err != nil {
		return nil, err
	}
	cfg, _ := tunnel.GatewayConfigFromInbound(gw)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if publicHost == "" {
		publicHost = tunnel.ResolveGatewayPublicHost("", cfg.PublicHost, panelPublicHost(), others)
	}
	binds := cfg.Binds()
	if len(binds) == 0 {
		binds = tunnel.CleanBinds([]string{tunnel.LocalIPv4()})
	}
	var masked []int
	for _, s := range cfg.Snapshot {
		masked = append(masked, s.InboundID)
	}
	rows := tunnel.BuildPreview(gw.Port, publicHost, others, binds...)
	web, sub := gatewayExtraPorts()
	cert, _ := (&SettingService{}).GetCertFile()
	return &GatewayPreviewResult{
		Applied:    cfg.Applied(),
		PublicHost: publicHost,
		BindIP:     strings.Join(binds, ", "),
		LogLevel:   cfg.LogLevel,
		Rows:       rows,
		MaskedIds:  masked,
		UFW:        cfg.UFW,
		UFWAllow:   tunnel.GatewayUFWAllow(web, sub, tunnel.SSHDPort(), rows, ufwDefaultMoved(rows), cfg.HidePanel),
		HidePanel:  cfg.HidePanel,
		WebPort:    web,
		WebTLS:     strings.TrimSpace(cert) != "",
	}, nil
}

func (s *InboundService) GatewayApply(gatewayID int, req GatewayApplyRequest) error {
	gw, others, err := s.gatewayAndOthers(gatewayID)
	if err != nil {
		return err
	}
	cfg, _ := tunnel.GatewayConfigFromInbound(gw)
	if cfg.Applied() {
		return common.NewError("gateway: revert first")
	}
	byID := map[int]*model.Inbound{}
	for _, o := range others {
		byID[o.Id] = o
	}
	host := tunnel.ResolveGatewayPublicHost(req.PublicHost, cfg.PublicHost, panelPublicHost(), others)
	selected := map[int]bool{}
	for _, id := range req.Selected {
		selected[id] = true
	}
	inside := map[int]bool{}
	for _, id := range req.Inside {
		ib := byID[id]
		if ib != nil && ib.Protocol == model.Naive {
			req.HideNaive = append(req.HideNaive, id)
			continue
		}
		inside[id] = true
	}
	if len(selected) == 0 && len(inside) == 0 && len(req.HideNaive) == 0 {
		return common.NewError("gateway: nothing selected")
	}
	binds := gatewayBindIPs(byID, selected, inside, tunnel.LocalIPv4())
	db := database.GetDB()
	// Snapshot originals before any SNI edit. REALITY serverNames are never
	// written (SetInboundSNI ignores them); other SNI edits must still revert.
	snap := map[int]*tunnel.GatewaySnapshotRow{}
	remember := func(ib *model.Inbound) {
		if ib == nil || snap[ib.Id] != nil {
			return
		}
		snap[ib.Id] = &tunnel.GatewaySnapshotRow{
			InboundID: ib.Id, Listen: ib.Listen, Port: ib.Port,
			StreamSettings: ib.StreamSettings, Settings: ib.Settings,
		}
	}
	for id := range selected {
		remember(byID[id])
	}
	for id := range inside {
		remember(byID[id])
	}
	for _, id := range req.HideNaive {
		remember(byID[id])
	}
	for idStr, sni := range req.SNI {
		id, err := strconv.Atoi(idStr)
		if err != nil || !selected[id] || inside[id] {
			continue
		}
		tunnel.SetInboundSNI(byID[id], sni)
	}
	// Check the proposed group before applyNaiveMoves writes to the database.
	preflightRows := tunnel.BuildPreview(gw.Port, host, others, binds...)
	if err := validateNaiveOnSite(byID, preflightRows, selected, req.HideNaive, req.NaiveCoverID); err != nil {
		return err
	}
	if err := applyNaiveMoves(byID, tunnel.PlanNaivePublic(gw.Port, others)); err != nil {
		return err
	}
	rows := tunnel.BuildPreview(gw.Port, host, others, binds...)
	if len(inside) > 0 {
		if _, cover := selectedSiteHost(rows, selected); !cover {
			return common.NewError("gateway: pick Cover to hide a protocol inside the site")
		}
	}
	if err := hideNaiveOnSite(byID, rows, selected, req.HideNaive, req.NaiveCoverID); err != nil {
		return err
	}
	routeSelected := map[int]bool{}
	for id, on := range selected {
		if on && !inside[id] {
			routeSelected[id] = true
		}
	}
	selectedSteal := map[int]bool{}
	for _, id := range req.Steal {
		selectedSteal[id] = true
	}
	coverPort := 0
	for _, row := range rows {
		if row.Class == tunnel.ClassCaddy && selected[row.InboundID] {
			coverPort = row.NewPort
			break
		}
	}
	// Issue #171: a REALITY row and the site sharing the operator's own name
	// is a legal layout when that stealing actually applies here — the mux
	// routes the name to Xray and failed handshakes fall back to the site.
	allow := ""
	if coverPort > 0 {
		allow = tunnel.SelfSniRealitySNI(rows, routeSelected, selectedSteal)
	}
	if c := tunnel.SNIClashAllow(rows, routeSelected, allow); c != "" {
		return common.NewError("gateway: duplicate SNI", c)
	}
	for _, o := range others {
		// Anything left public on TCP :443 wins the bind race with the
		// gateway — one of them then fails to listen. An inbound pinned to
		// an IP the gateway doesn't bind never collides with it.
		if o == nil || !o.Enable || selected[o.Id] || inside[o.Id] || o.Port != gw.Port ||
			tunnel.IsLoopbackListen(o.Listen) || !tunnel.InboundUsesTCP(o) ||
			!bindsOverlap(inboundBindAddr(o), binds) {
			continue
		}
		return common.NewErrorf("gateway: inbound %q still occupies TCP :%d — select it or move it off", gatewayInboundLabel(o), o.Port)
	}
	if err := panelOccupiesGateway(gw.Port, binds); err != nil {
		return err
	}
	cert, key := gatewayPanelCertPair()
	for _, row := range rows {
		ib := byID[row.InboundID]
		if !selected[row.InboundID] || row.Class != tunnel.ClassCaddy ||
			ib == nil || ib.Protocol != model.Naive {
			continue
		}
		ncfg, _ := tunnel.ConfigFromInbound(ib)
		if !ncfg.UseAcme {
			continue
		}
		// Auto TLS has no public :80/:443 to renew on once masked — point it
		// at the panel cert when it covers the domain, else fail loudly.
		if err := tunnel.ValidateCertFiles(cert, key, ncfg.Domain); err != nil {
			return common.NewErrorf("gateway: %q uses Auto TLS which can't renew behind masking — set cert/key paths (panel cert doesn't cover %q)", ib.Remark, ncfg.Domain)
		}
		tunnel.SetNaiveCert(ib, cert, key)
		if err := db.Model(ib).Select("settings").Updates(ib).Error; err != nil {
			return err
		}
	}
	if req.HidePanel {
		front := false
		for _, row := range rows {
			if !selected[row.InboundID] {
				continue
			}
			if row.Protocol == string(model.Cover) || row.Protocol == string(model.Tproxy) {
				front = true
				break
			}
		}
		if !front {
			return common.NewError("gateway: hide panel needs Cover or WEB proxy selected")
		}
		routes := panelCoverRoutes()
		if len(routes) == 0 {
			return common.NewError("gateway: set a panel base path (not /) before hiding the panel")
		}
		cfg.HidePanel = true
		cfg.PanelRoutes = routes
	}
	siteHost, _ := selectedSiteHost(rows, selected)
	insidePath, err := applyInside(byID, rows, selected, inside, req.Paths, siteHost)
	if err != nil {
		return err
	}
	// REALITY steal: loop-marked rows (dest points back into this server)
	// are forced to the cover loopback — Xray dials dest on every failed
	// handshake, so a self-referencing dest recurses Caddy↔Xray and
	// multiplies sockets with zero clients. req.Steal opts healthy reality
	// rows in; a cover row must exist. (coverPort is detected above, before
	// the duplicate-SNI check — the self-SNI pair needs it.)
	for _, row := range rows {
		loop := row.StealDest != ""
		if !row.SNILocked || coverPort <= 0 || !selected[row.InboundID] || (!loop && !selectedSteal[row.InboundID]) {
			continue
		}
		ib := byID[row.InboundID]
		if ib == nil {
			continue
		}
		ib.StreamSettings = tunnel.SetRealityDest(ib.StreamSettings, gatewayStealDest(coverPort))
	}
	var snapRows []tunnel.GatewaySnapshotRow
	for _, row := range rows {
		ib := byID[row.InboundID]
		sr := snap[row.InboundID]
		if ib == nil || sr == nil {
			continue
		}
		move := (selected[row.InboundID] && row.Class != tunnel.ClassSkip && !inside[row.InboundID]) || inside[row.InboundID]
		if !move && !hideNaiveID(req.HideNaive, row.InboundID) {
			delete(snap, row.InboundID)
			continue
		}
		if move {
			tunnel.MoveListen(ib, row.NewListen, row.NewPort)
			if !inside[row.InboundID] && !row.NoProxy && tunnel.XrayAcceptsProxyProtocol(ib.Protocol) {
				ib.StreamSettings = tunnel.SetAcceptProxyProtocol(ib.StreamSettings, true)
			}
		}
		if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).Updates(map[string]any{
			"listen": ib.Listen, "port": ib.Port,
			"stream_settings": ib.StreamSettings, "settings": ib.Settings,
		}).Error; err != nil {
			return err
		}
		disabled, err := disableInboundHosts(db, ib.Id)
		if err != nil {
			return err
		}
		sr.DisabledHostIDs = disabled
		sr.AppliedSettings, sr.AppliedStreamSettings = ib.Settings, ib.StreamSettings
		if (row.HostAddress != "" || inside[row.InboundID]) && (move || hideNaiveID(req.HideNaive, row.InboundID)) {
			h := gatewayHost(ib.Id, row, inside[row.InboundID], siteHost, insidePath[row.InboundID])
			if err := db.Create(&h).Error; err != nil {
				return err
			}
			sr.HostID = h.Id
		}
		snapRows = append(snapRows, *sr)
	}
	cfg.PublicHost = host
	if strings.TrimSpace(req.LogLevel) != "" {
		cfg.LogLevel = tunnel.NormalizeGatewayLogLevel(req.LogLevel)
	}
	cfg.BindIPs = binds
	cfg.HTTPBinds = panelHTTPBinds(binds)
	cfg.BindIP = ""
	if len(binds) > 0 {
		cfg.BindIP = binds[0]
	}
	cfg.Snapshot = snapRows
	cfg.Routes = tunnel.RoutesFromPreview(rows, routeSelected)
	cfg.Fallback = tunnel.CoverFallback(rows, selected)
	cfg.Unified = true
	cfg.Enabled = true
	cfg.UFW = req.UFW
	if req.UFW {
		cfg.UFWWasActive = tunnel.UFWActive()
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	gw.Settings = string(body)
	gw.Enable = true
	gw.Listen = cfg.BindIP
	if gw.Port <= 0 {
		gw.Port = 443
	}
	if err := db.Model(gw).Select("settings", "enable", "port", "listen").Updates(gw).Error; err != nil {
		return err
	}
	s.ensureGatewayRuntime(gw, others)
	if req.UFW {
		web, sub := gatewayExtraPorts()
		ssh := tunnel.SSHDPort()
		// Same set as the snapshot loop's move condition above plus explicitly
		// hidden naive: every inbound whose port leaves the public internet.
		// Before lucx.297 only "selected" rows closed their ports, so proto-
		// cols hidden inside the site (and hideNaive) kept their old allow
		// rules — ufw status showed the whole stack public with masking on.
		moved := map[int]bool{}
		for _, row := range rows {
			if (selected[row.InboundID] && row.Class != tunnel.ClassSkip && !inside[row.InboundID]) ||
				inside[row.InboundID] || hideNaiveID(req.HideNaive, row.InboundID) {
				moved[row.InboundID] = true
			}
		}
		allows := tunnel.GatewayUFWAllow(web, sub, ssh, rows, moved, req.HidePanel)
		closePorts := tunnel.GatewayUFWClose(web, sub, ssh, rows, moved, req.HidePanel)
		if err := tunnel.ApplyUFW(allows, closePorts); err != nil {
			return common.NewError("gateway applied, ufw:", err)
		}
	}
	return nil
}

func (s *InboundService) GatewayRevert(gatewayID int) error {
	gw, others, err := s.gatewayAndOthers(gatewayID)
	if err != nil {
		return err
	}
	cfg, _ := tunnel.GatewayConfigFromInbound(gw)
	if !cfg.Applied() {
		return common.NewError("gateway: nothing to revert")
	}
	if cfg.UFW {
		web, sub := gatewayExtraPorts()
		restore := tunnel.GatewayUFWRestore(web, sub, cfg.Snapshot, cfg.HidePanel)
		if err := tunnel.RevertUFW(cfg.UFWWasActive, restore); err != nil {
			logger.Warningf("gateway: ufw revert: %v", err)
		}
	}
	tunnel.GetManager().Remove(tunnel.GatewayKey(gw.Id))
	db := database.GetDB()
	byID := map[int]*model.Inbound{}
	for _, o := range others {
		byID[o.Id] = o
	}
	for _, sr := range cfg.Snapshot {
		if sr.HostID > 0 {
			_ = db.Delete(&model.Host{}, sr.HostID).Error
		}
		ib := byID[sr.InboundID]
		if ib == nil {
			continue
		}
		if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).Updates(tunnel.RevertUpdates(sr, ib)).Error; err != nil {
			return err
		}
		if len(sr.DisabledHostIDs) > 0 {
			_ = db.Model(&model.Host{}).Where("id IN ?", sr.DisabledHostIDs).Updates(map[string]any{"is_disabled": false}).Error
		}
	}
	cfg.Snapshot = nil
	cfg.Routes = nil
	cfg.Fallback = ""
	cfg.Unified = false
	cfg.BindIP = ""
	cfg.BindIPs = nil
	cfg.HTTPBinds = nil
	cfg.UFW = false
	cfg.UFWWasActive = false
	cfg.HidePanel = false
	cfg.PanelRoutes = nil
	cfg.Enabled = false
	body, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	gw.Settings = string(body)
	gw.Enable = false
	gw.Listen = ""
	if err := db.Model(gw).Select("settings", "enable", "listen").Updates(gw).Error; err != nil {
		return err
	}
	s.ensureGatewayRuntime(gw, others)
	s.sweepOrphanGatewayHosts()
	_ = (&XrayService{inboundService: *s}).RestartXray(true)
	return nil
}

func gatewayPanelCertPair() (cert, key string) {
	st := SettingService{}
	cert, _ = st.GetCertFile()
	key, _ = st.GetKeyFile()
	return
}

func loopbackDest(tls bool, port int) string {
	if port <= 0 {
		return ""
	}
	if tls {
		return fmt.Sprintf("https://127.0.0.1:%d", port)
	}
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func panelCoverRoutes() []tunnel.CoverRoute {
	st := SettingService{}
	var out []tunnel.CoverRoute
	add := func(path, dest string) {
		path = strings.TrimSpace(path)
		if path == "" || path == "/" || dest == "" {
			return
		}
		out = append(out, tunnel.CoverRoute{Path: strings.TrimSuffix(path, "/"), Dest: dest})
	}
	base, _ := st.GetBasePath()
	web, _ := st.GetPort()
	cert, _ := st.GetCertFile()
	add(base, loopbackDest(strings.TrimSpace(cert) != "", web))
	if on, err := st.GetSubEnable(); err == nil && on {
		subPort, _ := st.GetSubPort()
		subCert, _ := st.GetSubCertFile()
		dest := loopbackDest(strings.TrimSpace(subCert) != "", subPort)
		p, _ := st.GetSubPath()
		add(p, dest)
		if jsonOn, _ := st.GetSubJsonEnable(); jsonOn {
			jp, _ := st.GetSubJsonPath()
			add(jp, dest)
		}
		if clashOn, _ := st.GetSubClashEnable(); clashOn {
			cp, _ := st.GetSubClashPath()
			add(cp, dest)
		}
		if awgOn, _ := st.GetSubAwgEnable(); awgOn {
			ap, _ := st.GetSubAwgPath()
			add(ap, dest)
		}
	}
	return out
}

func gatewayExtraPorts() (web, sub int) {
	st := SettingService{}
	web, _ = st.GetPort()
	if on, err := st.GetSubEnable(); err == nil && on {
		sub, _ = st.GetSubPort()
	}
	return
}

func ufwDefaultMoved(rows []tunnel.PreviewRow) map[int]bool {
	m := map[int]bool{}
	for _, r := range rows {
		if r.Class != tunnel.ClassSkip {
			m[r.InboundID] = true
		}
	}
	return m
}

const gatewayHostRemark = "gateway"

func panelPublicHost() string {
	st := SettingService{}
	if d, err := st.GetSubDomain(); err == nil && strings.TrimSpace(d) != "" {
		return d
	}
	d, _ := st.GetWebDomain()
	return d
}

// gatewayBindIPs keeps the gateway on the IPs the masked inbounds already
// listened on, so DNS and client links stay valid on multi-IP hosts: one
// listen per distinct specific IP. An inbound on all interfaces (or none
// left public) falls back to the default-route IP as before.
func gatewayBindIPs(byID map[int]*model.Inbound, selected, inside map[int]bool, fallback string) []string {
	var own []string
	for _, set := range []map[int]bool{selected, inside} {
		for id, on := range set {
			ib := byID[id]
			if !on || ib == nil || tunnel.IsLoopbackListen(ib.Listen) {
				continue
			}
			ip := net.ParseIP(strings.TrimSpace(ib.Listen))
			if ip == nil || ip.IsUnspecified() {
				return tunnel.CleanBinds([]string{fallback})
			}
			own = append(own, ip.String())
		}
	}
	if len(own) == 0 {
		return tunnel.CleanBinds([]string{fallback})
	}
	sort.Strings(own)
	return tunnel.CleanBinds(own)
}

// bindsOverlap: a listen collides with any of the gateway binds (no binds =
// the gateway takes every interface).
func bindsOverlap(a bindAddr, binds []string) bool {
	if len(binds) == 0 {
		return listenOverlaps(a, bindAddr{})
	}
	for _, b := range binds {
		if listenOverlaps(a, bindAddr{listen: b}) {
			return true
		}
	}
	return false
}

// panelOccupiesGateway: the panel's own web/subscription server already
// holds one of the gateway's IP:port — Caddy would fail to bind there.
func panelOccupiesGateway(port int, binds []string) error {
	st := SettingService{}
	check := func(what, listen string, p int) error {
		if p != port || tunnel.IsLoopbackListen(listen) || !bindsOverlap(bindAddr{listen: strings.TrimSpace(listen)}, binds) {
			return nil
		}
		if strings.TrimSpace(listen) == "" {
			listen = "0.0.0.0"
		}
		return common.NewErrorf("gateway: panel %s listens on %s:%d — give the masked inbound its own IP/domain or move the %s off :%d", what, listen, p, what, p)
	}
	webListen, _ := st.GetListen()
	webPort, _ := st.GetPort()
	if err := check("web", webListen, webPort); err != nil {
		return err
	}
	if on, err := st.GetSubEnable(); err == nil && on {
		subListen, _ := st.GetSubListen()
		subPort, _ := st.GetSubPort()
		if err := check("subscription", subListen, subPort); err != nil {
			return err
		}
	}
	return nil
}

// panelHTTPBinds: the panel's own specific IPs (web, subscription) that the
// gateway doesn't bind. The gateway takes only their :80, so HTTP redirects
// and ACME HTTP-01 renewals of the panel's certificate keep working there.
func panelHTTPBinds(binds []string) []string {
	if len(binds) == 0 {
		return nil
	}
	st := SettingService{}
	listens := []string{}
	if l, err := st.GetListen(); err == nil {
		listens = append(listens, l)
	}
	if on, err := st.GetSubEnable(); err == nil && on {
		if l, err := st.GetSubListen(); err == nil {
			listens = append(listens, l)
		}
	}
	var out []string
	for _, l := range listens {
		ip := net.ParseIP(strings.TrimSpace(l))
		if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || bindsOverlap(bindAddr{listen: ip.String()}, binds) {
			continue
		}
		out = append(out, ip.String())
	}
	return tunnel.CleanBinds(out)
}

// gatewayInboundLabel keeps gateway error text self-contained; upstream's
// inboundLabel(remark, tag, id) in port_conflict.go handles the panel-wide one.
func gatewayInboundLabel(ib *model.Inbound) string {
	if ib == nil {
		return ""
	}
	if s := strings.TrimSpace(ib.Remark); s != "" {
		return s
	}
	return fmt.Sprintf("%s #%d", ib.Protocol, ib.Id)
}

// BindAppliedRealityDest used to rewrite REALITY dest to the Cover loopback
// on every reconcile. That stole the Microsoft handshake and survived Revert
// when the snapshot was taken after the write. It is a no-op: dest stays
// whatever the operator set.
func (s *InboundService) BindAppliedRealityDest() bool {
	return false
}

// gatewayStealDest is the loopback cover target for a stolen REALITY dest.
func gatewayStealDest(coverPort int) string {
	return fmt.Sprintf("127.0.0.1:%d", coverPort)
}

func hideNaiveID(ids []int, id int) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func disableInboundHosts(db *gorm.DB, inboundID int) ([]int, error) {
	var hosts []model.Host
	if err := db.Where("inbound_id = ? AND is_disabled = ?", inboundID, false).Find(&hosts).Error; err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(hosts))
	for _, h := range hosts {
		if err := db.Model(&model.Host{}).Where("id = ?", h.Id).Updates(map[string]any{"is_disabled": true}).Error; err != nil {
			return nil, err
		}
		ids = append(ids, h.Id)
	}
	return ids, nil
}

func gatewayHost(id int, row tunnel.PreviewRow, inside bool, site, path string) model.Host {
	h := model.Host{
		GroupId:   random.NumLower(16),
		InboundId: id,
		Remark:    gatewayHostRemark,
		Address:   row.HostAddress,
		Port:      row.HostPort,
		Security:  "same",
	}
	if h.Port <= 0 {
		h.Port = 443
	}
	if !inside {
		return h
	}
	h.Address = site
	h.Port = 443
	h.Security = "tls"
	h.Sni = site
	h.Path = path
	return h
}

// applyInside parks WS/HTTPUpgrade/XHTTP/SplitHTTP behind the selected Cover
// path and records the path used for the subscription host. Cover settings are
// mutated in memory; the caller saves them with the rest of the snapshot.
func applyInside(byID map[int]*model.Inbound, rows []tunnel.PreviewRow, selected map[int]bool, inside map[int]bool, paths map[string]string, site string) (map[int]string, error) {
	out := map[int]string{}
	if len(inside) == 0 {
		return out, nil
	}
	var cover *model.Inbound
	for _, row := range rows {
		if row.Protocol != string(model.Cover) {
			continue
		}
		if selected != nil && !selected[row.InboundID] {
			continue
		}
		if ib := byID[row.InboundID]; ib != nil {
			cover = ib
			break
		}
	}
	if cover == nil {
		return nil, common.NewError("gateway: pick Cover to hide a protocol inside the site")
	}
	for id := range inside {
		ib := byID[id]
		row := previewRow(rows, id)
		if ib == nil || row.InboundID == 0 || !row.CanInside {
			return nil, common.NewErrorf("gateway: inbound %d cannot hide inside the site", id)
		}
		path := ""
		if paths != nil {
			path = strings.TrimSpace(paths[strconv.Itoa(id)])
		}
		if path == "" || path == "/" {
			if existing := strings.TrimSpace(row.Path); existing != "" && existing != "/" {
				path = existing
			} else {
				path = "/" + random.NumLower(12)
			}
		}
		dest := fmt.Sprintf("127.0.0.1:%d", row.NewPort)
		next, err := tunnel.AppendCoverRoute(cover.Settings, path, dest)
		if err != nil {
			return nil, err
		}
		cover.Settings = next
		ib.StreamSettings = tunnel.SetPlainPathWithHost(ib.StreamSettings, path, site)
		out[id] = path
	}
	return out, nil
}

func previewRow(rows []tunnel.PreviewRow, id int) tunnel.PreviewRow {
	for _, row := range rows {
		if row.InboundID == id {
			return row
		}
	}
	return tunnel.PreviewRow{}
}

func hideNaiveOnSite(byID map[int]*model.Inbound, rows []tunnel.PreviewRow, selected map[int]bool, ids []int, naiveCoverID int) error {
	if len(ids) == 0 {
		return nil
	}
	host, cover, err := selectedNaiveSiteHost(rows, selected, naiveCoverID)
	if err != nil {
		return err
	}
	db := database.GetDB()
	for _, id := range ids {
		ib := byID[id]
		if ib == nil || ib.Protocol != model.Naive {
			continue
		}
		tunnel.HideNaiveOnSite(ib, host, cover)
		if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).Update("settings", ib.Settings).Error; err != nil {
			return err
		}
	}
	return nil
}

func validateNaiveOnSite(byID map[int]*model.Inbound, rows []tunnel.PreviewRow, selected map[int]bool, ids []int, naiveCoverID int) error {
	if len(ids) == 0 {
		return nil
	}
	host, cover, err := selectedNaiveSiteHost(rows, selected, naiveCoverID)
	if err != nil {
		return err
	}
	if !cover {
		return nil
	}
	secret, err := (&SettingService{}).GetSecret()
	if err != nil {
		return err
	}
	return guardCoverNaives(byID, host, ids, secret)
}

// Validate prospective settings without modifying the live rows.
func guardCoverNaives(byID map[int]*model.Inbound, host string, ids []int, secret []byte) error {
	requested := make(map[int]bool, len(ids))
	for _, id := range ids {
		ib := byID[id]
		if ib == nil || ib.Protocol != model.Naive {
			continue
		}
		cfg, ok := tunnel.ConfigFromInbound(ib)
		if !ok || cfg.UseRawConfig {
			return common.NewErrorf("gateway: invalid Naive #%d for Cover", id)
		}
		requested[id] = true
	}
	candidates := make([]*model.Inbound, 0, len(byID))
	for id, ib := range byID {
		if ib == nil {
			continue
		}
		if requested[id] {
			clone := *ib
			tunnel.HideNaiveOnSite(&clone, host, true)
			candidates = append(candidates, &clone)
		} else {
			candidates = append(candidates, ib)
		}
	}
	return tunnel.ValidateCoverNaives(host, candidates, secret)
}

// Fetch the secret before entering the write transaction.
func naiveCoverSecret(ib *model.Inbound) ([]byte, error) {
	cfg, ok := tunnel.ConfigFromInbound(ib)
	if !ok || ib.NodeID != nil || !cfg.BehindCover || cfg.UseRawConfig {
		return nil, nil
	}
	return (&SettingService{}).GetSecret()
}

// Validate an addition, edit or enable against the transaction's other rows.
func validateNaiveCoverChange(tx *gorm.DB, ib *model.Inbound, secret []byte) error {
	cfg, ok := tunnel.ConfigFromInbound(ib)
	if !ok || !ib.Enable || ib.NodeID != nil || !cfg.BehindCover || cfg.UseRawConfig {
		return nil
	}
	var candidates []*model.Inbound
	if err := tx.Where("node_id IS NULL AND id <> ? AND protocol IN ?", ib.Id,
		[]model.Protocol{model.Naive, model.Cover}).Find(&candidates).Error; err != nil {
		return err
	}
	candidates = append(candidates, ib)
	if host := strings.TrimSpace(cfg.Domain); host != "" {
		return tunnel.ValidateCoverNaives(host, candidates, secret)
	}
	// Legacy empty domain attaches to a Cover by its current hostname.
	for _, row := range candidates {
		cover, ok := tunnel.CoverConfigFromInbound(row)
		if ok && cover.Enabled {
			if err := tunnel.ValidateCoverNaives(cover.Hostname, candidates, secret); err != nil {
				return err
			}
		}
	}
	return nil
}

func selectedSiteHost(rows []tunnel.PreviewRow, selected map[int]bool) (host string, cover bool) {
	var tproxy string
	for _, r := range rows {
		if selected != nil && !selected[r.InboundID] {
			continue
		}
		switch r.Protocol {
		case string(model.Cover):
			if r.SNI != "" {
				return r.SNI, true
			}
		case string(model.Tproxy):
			if r.SNI != "" && tproxy == "" {
				tproxy = r.SNI
			}
		}
	}
	return tproxy, false
}

// selectedNaiveSiteHost resolves the site that hosts hidden Naive inbounds.
// When naiveCoverID is specified (> 0), that exact selected Cover/Tproxy row is
// used; otherwise it falls back to the first selected Cover/Tproxy for
// backwards compatibility.
func selectedNaiveSiteHost(rows []tunnel.PreviewRow, selected map[int]bool, naiveCoverID int) (host string, cover bool, err error) {
	if naiveCoverID > 0 {
		for _, r := range rows {
			if r.InboundID != naiveCoverID {
				continue
			}
			if selected != nil && !selected[r.InboundID] {
				return "", false, common.NewError("gateway: selected Naive cover site is not included in masking")
			}
			if r.Protocol != string(model.Cover) && r.Protocol != string(model.Tproxy) {
				return "", false, common.NewError("gateway: selected Naive cover target is not a Cover or WEB proxy")
			}
			if strings.TrimSpace(r.SNI) == "" {
				return "", false, common.NewError("gateway: selected Naive cover site has no hostname")
			}
			return r.SNI, r.Protocol == string(model.Cover), nil
		}
		return "", false, common.NewError("gateway: selected Naive cover site not found")
	}
	host, cover = selectedSiteHost(rows, selected)
	if host == "" {
		return "", false, common.NewError("gateway: pick Cover or WEB proxy to hide Naive behind 443")
	}
	return host, cover, nil
}

func applyNaiveMoves(byID map[int]*model.Inbound, moves []tunnel.NaiveMove) error {
	if len(moves) == 0 {
		return nil
	}
	cert, key := gatewayPanelCertPair()
	db := database.GetDB()
	for _, m := range moves {
		ib := byID[m.ID]
		if ib == nil {
			continue
		}
		ncfg, _ := tunnel.ConfigFromInbound(ib)
		if ncfg.UseAcme {
			if err := tunnel.ValidateCertFiles(cert, key, ncfg.Domain); err != nil {
				return common.NewErrorf("gateway: %q uses Auto TLS which needs port 443 — set cert/key (panel cert doesn't cover %q)", gatewayInboundLabel(ib), ncfg.Domain)
			}
			tunnel.SetNaiveCert(ib, cert, key)
		}
		m.Apply(ib)
		if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).Updates(map[string]any{
			"listen":   ib.Listen,
			"port":     ib.Port,
			"settings": ib.Settings,
		}).Error; err != nil {
			return err
		}
		_ = db.Where("inbound_id = ? AND remark = ?", ib.Id, gatewayHostRemark).Delete(&model.Host{}).Error
	}
	return nil
}

// ReleaseMaskedNaive undoes a previous Apply that hid naive on loopback.
// Called from reconcile so an update fixes it without a console.
func (s *InboundService) ReleaseMaskedNaive() {
	all, err := s.GetAllInbounds()
	if err != nil {
		return
	}
	db := database.GetDB()
	for _, gw := range all {
		if gw == nil || gw.Protocol != model.Gateway {
			continue
		}
		cfg, ok := tunnel.GatewayConfigFromInbound(gw)
		if !ok || !cfg.Applied() {
			continue
		}
		next, moves, changed := tunnel.ReleaseMaskedNaive(cfg, all, gw.Port)
		if !changed {
			continue
		}
		if err := applyNaiveMoves(indexInbounds(all), moves); err != nil {
			logger.Warning("gateway: release naive:", err)
			continue
		}
		if next.UFW {
			for _, m := range moves {
				if err := tunnel.AllowUFW(m.Port); err != nil {
					logger.Warning("gateway: ufw allow naive:", err)
				}
			}
		}
		body, err := json.Marshal(next)
		if err != nil {
			continue
		}
		gw.Settings = string(body)
		if err := db.Model(gw).Select("settings").Updates(gw).Error; err != nil {
			logger.Warning("gateway: save after naive release:", err)
		}
	}
}

func indexInbounds(all []*model.Inbound) map[int]*model.Inbound {
	byID := map[int]*model.Inbound{}
	for _, o := range all {
		if o != nil {
			byID[o.Id] = o
		}
	}
	return byID
}

// gatewayHostSweepGrace protects Host rows that GatewayApply has just created
// but not yet referenced from the saved snapshot: Apply writes the rows first
// and the snapshot last, outside one transaction, and Reconcile runs the sweep
// on its own tick.
const gatewayHostSweepGrace = 5 * time.Minute

// sweepOrphanGatewayHosts deletes "gateway" Host rows that no applied gateway
// snapshot references. It used to delete every such row whenever no gateway
// looked applied, which also wiped the rows of an Apply still in progress.
func (s *InboundService) sweepOrphanGatewayHosts() {
	all, err := s.GetAllInbounds()
	if err != nil {
		return
	}
	referenced := map[int]bool{}
	// LUCX-HOOK: Hosts adopted from remote nodes live on node-mirrored
	// inbounds, but their gateway snapshot exists only on the node, so the
	// master must never classify them as orphans (#195).
	nodeInbound := map[int]bool{}
	for _, ib := range all {
		if ib == nil {
			continue
		}
		if ib.NodeID != nil {
			nodeInbound[ib.Id] = true
			continue
		}
		if cfg, ok := tunnel.GatewayConfigFromInbound(ib); ok {
			for _, sr := range cfg.Snapshot {
				if sr.HostID > 0 {
					referenced[sr.HostID] = true
				}
			}
		}
	}
	db := database.GetDB()
	var hosts []model.Host
	if err := db.Select("id", "created_at", "inbound_id").Where("remark = ?", gatewayHostRemark).Find(&hosts).Error; err != nil {
		return
	}
	ids := orphanGatewayHostIDs(hosts, referenced, nodeInbound, time.Now().Add(-gatewayHostSweepGrace).UnixMilli())
	if len(ids) > 0 {
		if _, err := database.DeleteHosts(db, "id IN ?", ids); err != nil {
			return
		}
	}
}

// orphanGatewayHostIDs picks the gateway Host rows that are unreferenced and
// older than cutoff (ms). Hosts of node-mirrored inbounds are never swept:
// their gateway snapshot lives on the node, not on the master (#195).
func orphanGatewayHostIDs(hosts []model.Host, referenced map[int]bool, nodeInbound map[int]bool, cutoff int64) []int {
	var ids []int
	for _, h := range hosts {
		if nodeInbound[h.InboundId] {
			continue
		}
		if !referenced[h.Id] && h.CreatedAt < cutoff {
			ids = append(ids, h.Id)
		}
	}
	return ids
}

func (s *InboundService) EnsureGatewayInbound(userId int) (*model.Inbound, error) {
	all, err := s.GetAllInbounds()
	if err != nil {
		return nil, err
	}
	for _, ib := range all {
		if ib != nil && ib.Protocol == model.Gateway && ib.NodeID == nil {
			return ib, nil
		}
	}
	ib := &model.Inbound{
		UserId:         userId,
		Remark:         "SNI gateway",
		Enable:         false,
		Port:           443,
		Protocol:       model.Gateway,
		Listen:         "",
		Settings:       "{}",
		StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	created, _, err := s.AddInbound(ib)
	return created, err
}

func (s *InboundService) DisableGatewayMask(id int) (bool, error) {
	gw, err := s.GetInbound(id)
	if err != nil {
		return false, err
	}
	if gw.Protocol != model.Gateway {
		return false, nil
	}
	// The master's gateway caddy only ever masks panel-local inbounds. On a
	// node-hosted one the mask (snapshot, UFW, ports) lives on that node's
	// panel; a master-side revert would rewrite master mirror rows by the
	// node's inbound ids. Skip it — the node reverts its own mask on the
	// pushed update, and an adopted stale snapshot dies with the node.
	if gw.NodeID != nil {
		return false, nil
	}
	cfg, ok := tunnel.GatewayConfigFromInbound(gw)
	if !ok || !cfg.Applied() {
		return false, nil
	}
	return true, s.GatewayRevert(id)
}

func (s *InboundService) gatewayAndOthers(id int) (*model.Inbound, []*model.Inbound, error) {
	all, err := s.GetAllInbounds()
	if err != nil {
		return nil, nil, err
	}
	var gw *model.Inbound
	var others []*model.Inbound
	for _, ib := range all {
		if ib == nil || ib.NodeID != nil {
			continue
		}
		if ib.Id == id {
			gw = ib
			continue
		}
		others = append(others, ib)
	}
	if gw == nil || gw.Protocol != model.Gateway {
		return nil, nil, common.NewError("gateway inbound not found")
	}
	return gw, others, nil
}

func (s *InboundService) ensureGatewayRuntime(gw *model.Inbound, others []*model.Inbound) {
	secret, _ := (&SettingService{}).GetSecret()
	cert, key := gatewayPanelCertPair()
	if inst, ok := tunnel.GatewayInstanceFromInbound(gw, others, secret, cert, key); ok {
		_ = tunnel.GetManager().Ensure(inst)
	}
	(&TunnelService{inboundService: *s}).Reconcile()
}
