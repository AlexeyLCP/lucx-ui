// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

func CoverKey(id int) string { return "cover-" + strconv.Itoa(id) }

// gatewayPanelRoutes collects the loopback HTTP routes the site fronts: the
// hidden panel/sub paths recorded by an applied gateway, plus any enabled
// CSQTT inbound's web panel path (its HTTPS panel on :46002).
func gatewayPanelRoutes(others []*model.Inbound) []CoverRoute {
	var out []CoverRoute
	for _, o := range others {
		cfg, ok := GatewayConfigFromInbound(o)
		if ok && cfg.Applied() && cfg.HidePanel && len(cfg.PanelRoutes) > 0 {
			out = append(out, cfg.PanelRoutes...)
			break
		}
	}
	for _, o := range others {
		if o == nil || !o.Enable || o.Protocol != model.Csqtt {
			continue
		}
		if cfg, ok := CsqttConfigFromInbound(o); ok {
			if r, ok := cfg.WebPanelRoute(); ok {
				out = append(out, r)
			}
		}
	}
	return out
}

func CoverSiteDir(id int) string {
	return filepath.Join(absWorkDir(), CoverKey(id)+"-site")
}

// defaultDecoyHTML is the nginx welcome page the tester's decoy serves.
// A probe that gets an empty Cover scores as a proxy; this page is the click
// path so the operator does not upload a ZIP.
const defaultDecoyHTML = `<!doctype html><html><head><meta charset="utf-8"><title>Welcome to nginx!</title>
<style>body{font-family:sans-serif;background:#f4f4f4;text-align:center;padding-top:80px;color:#333}
h1{color:#2b6cb0}p{color:#666}</style></head>
<body><h1>Welcome to nginx!</h1>
<p>If you see this page, the nginx web server is successfully installed and working.</p></body></html>
`

// EnsureDefaultDecoy writes index.html when the cover site dir has none.
// An uploaded ZIP is left alone.
func EnsureDefaultDecoy(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("cover: site directory is empty")
	}
	index := filepath.Join(dir, "index.html")
	if st, err := os.Stat(index); err == nil && !st.IsDir() {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(index, []byte(defaultDecoyHTML), 0o644)
}

func RemoveCoverSite(id int) {
	_ = os.RemoveAll(CoverSiteDir(id))
}

func CoverConfigFromInbound(ib *model.Inbound) (CoverConfig, bool) {
	if ib == nil || ib.Protocol != model.Cover {
		return CoverConfig{}, false
	}
	cfg := DefaultCoverConfig()
	if raw := strings.TrimSpace(ib.Settings); raw != "" && raw != "{}" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if r := strings.TrimSpace(ib.Remark); r != "" && strings.TrimSpace(cfg.Remark) == "" {
		cfg.Remark = r
	}
	cfg.Enabled = ib.Enable
	return cfg.Merge(), true
}

func SettingsBehindCover(protocol model.Protocol, settings string) bool {
	if protocol != model.Naive && protocol != model.Tproxy {
		return false
	}
	var s struct {
		BehindCover bool `json:"behindCover"`
	}
	_ = json.Unmarshal([]byte(settings), &s)
	return s.BehindCover
}

func tproxyBehindCoverReady(ib *model.Inbound, panelCert, panelKey string) bool {
	insts, ok := TproxyInstancesFromInbound(ib, panelCert, panelKey)
	if !ok {
		return false
	}
	for _, inst := range insts {
		if inst.Core == Tproxy && inst.Enabled {
			return true
		}
	}
	return false
}

// CoverInstanceFromInbound builds the single Caddy process for one cover
// inbound, folding matching behindCover naive/tproxy + path routes.
func CoverInstanceFromInbound(ib *model.Inbound, others []*model.Inbound, secret []byte, panelCert, panelKey string) (Instance, bool) {
	cfg, ok := CoverConfigFromInbound(ib)
	if !ok {
		return Instance{}, false
	}
	key := CoverKey(ib.Id)
	disabled := Instance{Core: Cover, Key: key, Enabled: false}
	if !cfg.Enabled {
		return disabled, true
	}
	att, certFile, keyFile, ok := coverAttachFor(ib, cfg, others, secret, panelCert, panelKey)
	if !ok {
		return disabled, true
	}
	caddyfile := RenderCoverCaddyfile(cfg.Hostname, certFile, keyFile, att)
	caddyPath := configPathFor(key, Cover)
	return Instance{
		Core:             Cover,
		Key:              key,
		Enabled:          true,
		ConfigText:       caddyfile,
		Args:             []string{"run", "--config", absPath(caddyPath), "--adapter", "caddyfile"},
		FingerprintExtra: CertFileHash(certFile),
		ProbePort:        att.httpsPort,
	}, true
}

// StandaloneCoverInstance is the cover's own sidecar: off while a unified
// gateway serves the site, which also holds the cover's loopback port.
func StandaloneCoverInstance(ib *model.Inbound, all []*model.Inbound, secret []byte, panelCert, panelKey string) (Instance, bool) {
	if ib == nil || ib.Protocol != model.Cover {
		return Instance{}, false
	}
	if GatewayAbsorbed(ib, all) {
		return Instance{Core: Cover, Key: CoverKey(ib.Id), Enabled: false}, true
	}
	return CoverInstanceFromInbound(ib, all, secret, panelCert, panelKey)
}

// coverAttachFor resolves certs, public source and attached naive/tproxy for
// one cover inbound — shared by the standalone render and the unified
// gateway site block.
func coverAttachFor(ib *model.Inbound, cfg CoverConfig, others []*model.Inbound, secret []byte, panelCert, panelKey string) (coverAttach, string, string, bool) {
	if err := cfg.Validate(); err != nil {
		logger.Warningf("tunnel: cover-%d disabled: %v", ib.Id, err)
		return coverAttach{}, "", "", false
	}
	certFile, keyFile := cfg.ResolveCertPaths(panelCert, panelKey)
	if err := validatePEMCert("cover", certFile, keyFile, cfg.Hostname); err != nil {
		logger.Warningf("tunnel: cover-%d disabled: %v", ib.Id, err)
		return coverAttach{}, "", "", false
	}
	publicDir, publicUpstream, err := coverPublicSource(ib.Id, cfg)
	if err != nil {
		logger.Warningf("tunnel: cover-%d disabled: %v", ib.Id, err)
		return coverAttach{}, "", "", false
	}

	httpsPort := coverHTTPSPort
	skipHTTP := false
	if IsLoopbackListen(ib.Listen) {
		skipHTTP = true
		if ib.Port > 0 {
			httpsPort = ib.Port
		}
	}
	att := coverAttach{
		routes: cfg.Routes, publicDir: publicDir, publicUpstream: publicUpstream, httpsPort: httpsPort, skipHTTP: skipHTTP,
		localPort: cfg.LocalPort, loginPage: cfg.LoginPage,
	}
	if ip := net.ParseIP(strings.TrimSpace(ib.Listen)); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
		att.listenIP = ip.String()
	}
	for _, o := range others {
		if o == nil || !o.Enable || o.NodeID != nil {
			continue
		}
		switch o.Protocol {
		case model.Tproxy:
			tcfg, ok := TproxyConfigFromInbound(o)
			if !ok || !tcfg.BehindCover || tcfg.Hostname != cfg.Hostname {
				continue
			}
			if !tproxyBehindCoverReady(o, panelCert, panelKey) {
				continue
			}
			att.tproxyRelay = tproxyLoopback(o.Id, 2)
			att.routes = nil
			att.publicDir = ""
			att.publicUpstream = ""
		case model.Naive:
			ncfg, ok := ConfigFromInbound(o)
			if ok && ncfg.BehindCover && !naiveMatchesCover(ncfg, cfg.Hostname) && !naiveMatchedByAnyCover(ncfg, others) {
				logger.Warningf("tunnel: cover-%d: naive-%d (%s) is not served by hostname %q", ib.Id, o.Id, ncfg.Remark, cfg.Hostname)
			}
		}
	}
	if att.tproxyRelay == 0 {
		naives := coverNaivesFor(cfg.Hostname, others, secret)
		if err := validateCoverNaiveAttachments(naives); err != nil {
			// Refuse an ambiguous proxy group, including after an import or edit.
			// Keep serving the ordinary Cover site.
			logger.Warningf("tunnel: cover-%d: %v", ib.Id, err)
		} else {
			att.naives = naives
		}
	}
	att.routes = append(att.routes, gatewayPanelRoutes(others)...)
	att.routes = markH2CRoutes(att.routes, others)
	return att, certFile, keyFile, true
}

// coverNaivesFor selects enabled Naive inbounds that have credentials.
// No service account and no enabled client means no forward_proxy handler.
func coverNaivesFor(hostname string, others []*model.Inbound, secret []byte) []coverNaiveAttachment {
	var out []coverNaiveAttachment
	for _, ib := range others {
		if ib == nil || !ib.Enable || ib.NodeID != nil {
			continue
		}
		cfg, ok := ConfigFromInbound(ib)
		if !ok || !naiveMatchesCover(cfg, hostname) {
			continue
		}
		auth := naiveClientAuth(secret, ib)
		if len(cfg.forwardProxyAuth(auth)) == 0 {
			continue
		}
		out = append(out, coverNaiveAttachment{
			id: ib.Id, tag: ib.Tag, config: cfg, auth: auth,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// ValidateCoverNaives validates the same effective group used by the renderer.
func ValidateCoverNaives(hostname string, inbounds []*model.Inbound, secret []byte) error {
	return validateCoverNaiveAttachments(coverNaivesFor(hostname, inbounds, secret))
}

func validateCoverNaiveAttachments(naives []coverNaiveAttachment) error {
	credentials := make(map[AuthPair]int)
	ports := make(map[int]int)
	for _, n := range naives {
		c := n.config
		// The ordered chain requires a handler to pass unmatched
		// credentials onward. Preserve the setting of a single handler.
		if len(naives) > 1 && !c.ProbeResistance {
			return fmt.Errorf("cover: incompatible authorization fallback on Naive #%d", n.id)
		}
		for _, pair := range c.forwardProxyAuth(n.auth) {
			if strings.TrimSpace(pair.User) == "" || pair.Pass == "" {
				return fmt.Errorf("cover: incomplete credentials on Naive #%d", n.id)
			}
			if strings.ContainsAny(pair.User, ":\r\n") || strings.ContainsAny(pair.Pass, "\r\n") {
				return fmt.Errorf("cover: invalid Basic credentials on Naive #%d", n.id)
			}
			if owner, ok := credentials[pair]; ok && owner != n.id {
				return fmt.Errorf("cover: duplicate credentials on Naive #%d and #%d", owner, n.id)
			}
			credentials[pair] = n.id
		}
		if c.RouteThroughXray {
			if c.RouteXrayPort < 1 || c.RouteXrayPort > 65535 || strings.TrimSpace(n.tag) == "" {
				return fmt.Errorf("cover: missing Xray bridge configuration on Naive #%d", n.id)
			}
			if owner, ok := ports[c.RouteXrayPort]; ok && owner != n.id {
				return fmt.Errorf("cover: duplicate Xray bridge port on Naive #%d and #%d", owner, n.id)
			}
			ports[c.RouteXrayPort] = n.id
		}
	}
	return nil
}

// markH2CRoutes flags routes whose dest is a loopback Xray inbound using
// XHTTP/SplitHTTP/gRPC; the cover must reach those over h2c, not HTTP/1.1.
func markH2CRoutes(routes []CoverRoute, others []*model.Inbound) []CoverRoute {
	h2c := map[string]bool{}
	for _, o := range others {
		if o == nil || !o.Enable || !IsLoopbackListen(o.Listen) || o.Port <= 0 {
			continue
		}
		switch netw, _ := parseStream(o.StreamSettings); netw {
		case "xhttp", "splithttp", "grpc":
			h2c[strconv.Itoa(o.Port)] = true
		}
	}
	if len(h2c) == 0 {
		return routes
	}
	out := make([]CoverRoute, len(routes))
	for i, r := range routes {
		if _, port, err := net.SplitHostPort(strings.TrimSpace(r.Dest)); err == nil && h2c[port] {
			r.H2C = true
		}
		out[i] = r
	}
	return out
}

// naiveClientAuth derives the enabled per-client basic_auth pairs of one
// Naive inbound from the panel secret.
func naiveClientAuth(secret []byte, ib *model.Inbound) []AuthPair {
	if len(secret) == 0 {
		return nil
	}
	var s naiveInboundSettings
	_ = json.Unmarshal([]byte(ib.Settings), &s)
	var extra []AuthPair
	for _, c := range s.Clients {
		if !c.Enable || strings.TrimSpace(c.Email) == "" {
			continue
		}
		extra = append(extra, InboundAuthPair(secret, ib, c.Email))
	}
	return extra
}

func coverPublicSource(id int, cfg CoverConfig) (publicDir, publicUpstream string, err error) {
	switch cfg.SiteSource {
	case "upstream":
		return "", strings.TrimSpace(cfg.SiteUpstream), nil
	case "dir":
		dir := strings.TrimSpace(cfg.SiteDir)
		if err := RequireIndexHTML(dir); err != nil {
			return "", "", err
		}
		return absPath(dir), "", nil
	default:
		dir := CoverSiteDir(id)
		if err := EnsureDefaultDecoy(dir); err != nil {
			return "", "", err
		}
		return absPath(dir), "", nil
	}
}

func ListCoverSite(id int) []string {
	return ListSiteFiles(CoverSiteDir(id))
}

func naiveMatchesCover(n NaiveConfig, hostname string) bool {
	if !n.BehindCover || n.UseRawConfig {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(hostname))
	if h == "" {
		return false
	}
	d := strings.ToLower(strings.TrimSpace(n.Domain))
	return d == "" || d == h
}

// naiveMatchedByAnyCover reports whether any enabled local Cover inbound in
// others matches this Naive's hostname, preventing secondary Covers (such as a
// dedicated XHTTP Cover) from logging false mismatch warnings on every tick.
func naiveMatchedByAnyCover(n NaiveConfig, others []*model.Inbound) bool {
	for _, o := range others {
		cfg, ok := CoverConfigFromInbound(o)
		if !ok || o.NodeID != nil || !cfg.Enabled {
			continue
		}
		if naiveMatchesCover(n, cfg.Hostname) {
			return true
		}
	}
	return false
}

// NaiveFrontedByCover is true when a runnable cover inbound will inject this
// naive's forward_proxy. Only then should naive's own Caddy stay down.
func NaiveFrontedByCover(ib *model.Inbound, all []*model.Inbound, secret []byte, panelCert, panelKey string) bool {
	ncfg, ok := ConfigFromInbound(ib)
	if !ok || !ib.Enable || ib.NodeID != nil || !ncfg.BehindCover {
		return false
	}
	for _, o := range all {
		cfg, ok := CoverConfigFromInbound(o)
		if !ok || o.NodeID != nil || !cfg.Enabled || !naiveMatchesCover(ncfg, cfg.Hostname) {
			continue
		}
		att, _, _, ok := coverAttachFor(o, cfg, all, secret, panelCert, panelKey)
		if !ok {
			continue
		}
		for _, n := range att.naives {
			if n.id == ib.Id {
				return true
			}
		}
	}
	return false
}
