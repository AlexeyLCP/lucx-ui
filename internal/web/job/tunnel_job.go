// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package job

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// TunnelJob reconciles external tunnel sidecars and folds NaiveProxy access_log
// traffic/online into panel accounting (mirrors AwgJob / MtprotoJob). Naive
// clients never hit Xray user>>>email stats, so without this they stay offline
// with zero traffic forever.
type TunnelJob struct {
	tunnelService  service.TunnelService
	inboundService service.InboundService
	clientService  service.ClientService
	settingService service.SettingService
}

// NewTunnelJob creates a new tunnel reconcile/traffic job instance.
func NewTunnelJob() *TunnelJob {
	return new(TunnelJob)
}

// Run converges tunnel cores once, then scrapes Naive access logs for
// per-client traffic deltas and online status.
func (j *TunnelJob) Run() {
	j.tunnelService.Reconcile()
	(&service.SidecarOutboundService{}).Reconcile()
	j.collectNaiveTraffic()
	j.collectMieruTraffic()
	j.collectTrustTunnelTraffic()
	j.collectAnytlsTraffic()
	j.collectOlcrtcTraffic()
	j.collectQwdttTraffic()
	j.collectTproxyTraffic()
	j.collectWgosocksTraffic()
	j.collectCsqttTraffic()
	j.collectMasterdnsTraffic()
	j.collectMrttTraffic()
	j.collectOpenfluxTraffic()
	j.collectAivpnTraffic()
	if inbounds, err := j.inboundService.GetAllInbounds(); err == nil {
		tunnel.GetManager().ReconcileWanted(tunnel.Telemt, "telemt-", "telemt", localTelemtInstances(inbounds))
	}
}

func localTelemtInstances(inbounds []*model.Inbound) []tunnel.Instance {
	telemt := make([]tunnel.Instance, 0)
	for _, ib := range inbounds {
		if ib == nil || ib.NodeID != nil {
			continue
		}
		if insts, ok := tunnel.TelemtInstancesFromInbound(ib); ok {
			telemt = append(telemt, insts...)
		}
	}
	return telemt
}

func (j *TunnelJob) collectNaiveTraffic() {
	secret, err := j.settingService.GetSecret()
	if err != nil || len(secret) == 0 {
		return
	}
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var targets []tunnel.NaiveScrapeTarget
	routedTags := make(map[string]bool)
	emailsByTag := map[string][]string{}

	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Naive || !ib.Enable || ib.NodeID != nil {
			continue
		}
		cfg, ok := tunnel.ConfigFromInbound(ib)
		if !ok || cfg.UseRawConfig {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg.RouteThroughXray {
			routedTags[tag] = true
		}
		userToEmail := naiveUserMapForInbound(secret, ib)
		if len(userToEmail) == 0 {
			continue
		}
		for _, email := range userToEmail {
			emailsByTag[tag] = append(emailsByTag[tag], email)
		}
		targets = append(targets, tunnel.NaiveScrapeTarget{
			Key:         tunnel.NaiveKey(ib.Id),
			Tag:         tag,
			UserToEmail: userToEmail,
		})
	}

	// Legacy global lucxTunnel_naive when no protocol=naive inbound exists.
	if len(targets) == 0 {
		if t, tag, routed, ok := j.legacyNaiveTarget(secret); ok {
			targets = append(targets, t)
			if routed {
				routedTags[tag] = true
			}
			for _, email := range t.UserToEmail {
				emailsByTag[tag] = append(emailsByTag[tag], email)
			}
		}
	}

	if len(targets) == 0 {
		return
	}

	now := time.Now()
	deltas, onlineEmails := tunnel.GetManager().CollectNaiveTraffic(targets, now, tunnel.NaiveOnlineGrace)

	// Lines without ts get sentinel -1 → treat as online now.
	onlineEmails = normalizeNaiveOnline(onlineEmails, deltas, now)

	clientTraffics := make([]*xray.ClientTraffic, 0, len(deltas))
	inboundUp := make(map[string]int64)
	inboundDown := make(map[string]int64)
	for _, d := range deltas {
		clientTraffics = append(clientTraffics, &xray.ClientTraffic{
			Email: d.Email,
			Up:    d.Up,
			Down:  d.Down,
		})
		// Routed inbounds already meter inbound>>>tag via the SOCKS bridge;
		// only roll up non-routed here (same as awg_job / mtproto_job).
		if !routedTags[d.Tag] {
			inboundUp[d.Tag] += d.Up
			inboundDown[d.Tag] += d.Down
		}
	}
	traffics := make([]*xray.Traffic, 0, len(inboundUp))
	for tag, up := range inboundUp {
		traffics = append(traffics, &xray.Traffic{
			IsInbound: true,
			Tag:       tag,
			Up:        up,
			Down:      inboundDown[tag],
		})
	}
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		if _, _, err := j.inboundService.AddTraffic(traffics, clientTraffics); err != nil {
			logger.Warning("tunnel job: add traffic failed:", err)
		}
	}
	extra := make([]string, 0, len(deltas))
	for _, d := range deltas {
		if d.Tag != "" {
			extra = append(extra, d.Tag)
		}
	}
	recordSidecarLive(emailsByTag, onlineEmails, now.UnixMilli())
	for _, d := range deltas {
		service.RecordLiveInbound(d.Email, d.Tag, d.Up+d.Down, now.UnixMilli())
	}
	j.inboundService.RefreshLocalOnlineClients(onlineEmails, tunnel.LiveTags(emailsByTag, onlineEmails, extra))
}

// collectMieruTraffic scrapes running mita daemons for per-user byte counters
// (folds deltas like collectNaiveTraffic) and ages out online status.
func (j *TunnelJob) collectMieruTraffic() {
	secret, err := j.settingService.GetSecret()
	if err != nil || len(secret) == 0 {
		return
	}
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}

	var targets []tunnel.MieruScrapeTarget
	routedTags := make(map[string]bool)
	emailsByTag := map[string][]string{}

	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Mieru || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg, ok := tunnel.MieruConfigFromInbound(ib); ok && cfg.RouteThroughXray {
			routedTags[tag] = true
		}
		userToEmail := mieruUserMapForInbound(secret, ib)
		if len(userToEmail) == 0 {
			continue
		}
		for _, email := range userToEmail {
			emailsByTag[tag] = append(emailsByTag[tag], email)
		}
		targets = append(targets, tunnel.MieruScrapeTarget{
			Key:         tunnel.MieruKey(ib.Id),
			Tag:         tag,
			UserToEmail: userToEmail,
		})
	}

	if len(targets) == 0 {
		return
	}

	now := time.Now()
	deltas, onlineEmails := tunnel.GetManager().CollectMieruTraffic(targets, now, tunnel.MieruOnlineGrace)

	// Deltas this tick also count as online (activity even when LastActive
	// parsing failed), mirroring normalizeNaiveOnline.
	onlineSet := make(map[string]struct{}, len(onlineEmails)+len(deltas))
	for _, e := range onlineEmails {
		if e = strings.TrimSpace(e); e != "" {
			onlineSet[e] = struct{}{}
		}
	}
	for _, d := range deltas {
		if e := strings.TrimSpace(d.Email); e != "" {
			onlineSet[e] = struct{}{}
		}
	}
	onlineEmails = make([]string, 0, len(onlineSet))
	for e := range onlineSet {
		onlineEmails = append(onlineEmails, e)
	}

	clientTraffics := make([]*xray.ClientTraffic, 0, len(deltas))
	inboundUp := make(map[string]int64)
	inboundDown := make(map[string]int64)
	for _, d := range deltas {
		clientTraffics = append(clientTraffics, &xray.ClientTraffic{
			Email: d.Email,
			Up:    d.Up,
			Down:  d.Down,
		})
		// Routed inbounds already meter inbound>>>tag via the SOCKS bridge;
		// only roll up non-routed here (same as naive/AWG/mtproto jobs).
		if !routedTags[d.Tag] {
			inboundUp[d.Tag] += d.Up
			inboundDown[d.Tag] += d.Down
		}
	}
	traffics := make([]*xray.Traffic, 0, len(inboundUp))
	for tag, up := range inboundUp {
		traffics = append(traffics, &xray.Traffic{
			IsInbound: true,
			Tag:       tag,
			Up:        up,
			Down:      inboundDown[tag],
		})
	}
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		if _, _, err := j.inboundService.AddTraffic(traffics, clientTraffics); err != nil {
			logger.Warning("tunnel job: add mieru traffic failed:", err)
		}
	}
	extra := make([]string, 0, len(deltas))
	for _, d := range deltas {
		if d.Tag != "" {
			extra = append(extra, d.Tag)
		}
	}
	recordSidecarLive(emailsByTag, onlineEmails, now.UnixMilli())
	for _, d := range deltas {
		service.RecordLiveInbound(d.Email, d.Tag, d.Up+d.Down, now.UnixMilli())
	}
	j.inboundService.RefreshLocalOnlineClients(onlineEmails, tunnel.LiveTags(emailsByTag, onlineEmails, extra))
}

// collectTrustTunnelTraffic scrapes endpoint Prometheus metrics. Counters are
// aggregate (no username labels) → inbound rollup always; per-client
// traffic/online only when the inbound has a single enabled client.
func (j *TunnelJob) collectTrustTunnelTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var targets []tunnel.TrustTunnelScrapeTarget
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	userMaps := map[string]map[string]string{}
	secret, _ := (&service.SettingService{}).GetSecret()
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.TrustTunnel || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		emailsByTag[tag] = trustTunnelEmailsForInbound(ib)
		userMaps[tag] = mieruUserMapForInbound(secret, ib) // credentials username → email
		cfg, ok := tunnel.TrustTunnelConfigFromInbound(ib)
		if ok && cfg.RouteThroughXray {
			routedTags[tag] = true
		}
		if !ok || cfg.MetricsPort <= 0 {
			continue
		}
		targets = append(targets, tunnel.TrustTunnelScrapeTarget{
			Key:         tunnel.TrustTunnelKey(ib.Id),
			Tag:         tag,
			MetricsPort: cfg.MetricsPort,
		})
	}
	if len(targets) == 0 {
		return
	}
	snaps := tunnel.GetManager().CollectTrustTunnelTraffic(targets)
	traffics := make([]*xray.Traffic, 0, len(snaps))
	clientTraffics := make([]*xray.ClientTraffic, 0)
	onlineEmails := make([]string, 0)
	liveTags := make([]string, 0)
	for _, d := range snaps {
		live := d.Sessions > 0 || d.Up > 0 || d.Down > 0
		if live {
			liveTags = append(liveTags, d.Tag)
		}
		if !routedTags[d.Tag] && (d.Up > 0 || d.Down > 0) {
			traffics = append(traffics, &xray.Traffic{
				IsInbound: true,
				Tag:       d.Tag,
				Up:        d.Up,
				Down:      d.Down,
			})
		}
		if d.PerUser {
			ct, online := trustTunnelPerUser(d, userMaps[d.Tag])
			clientTraffics = append(clientTraffics, ct...)
			onlineEmails = append(onlineEmails, online...)
			continue
		}
		if !live {
			continue
		}
		email := tunnel.TrustTunnelSoleClient(emailsByTag[d.Tag])
		if email == "" {
			continue
		}
		if d.Up > 0 || d.Down > 0 {
			clientTraffics = append(clientTraffics, &xray.ClientTraffic{
				Email: email,
				Up:    d.Up,
				Down:  d.Down,
			})
		}
		onlineEmails = append(onlineEmails, email)
	}
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		if _, _, err := j.inboundService.AddTraffic(traffics, clientTraffics); err != nil {
			logger.Warning("tunnel job: add trusttunnel traffic failed:", err)
		}
	}
	if len(onlineEmails) > 0 || len(liveTags) > 0 {
		j.inboundService.RefreshLocalOnlineClients(onlineEmails, liveTags)
	}
}

func (j *TunnelJob) collectAnytlsTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var targets []tunnel.AnytlsScrapeTarget
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	perUserTags := map[string]bool{}
	clientTraffics := make([]*xray.ClientTraffic, 0)
	onlineEmails := make([]string, 0)
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Anytls || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		cfg, ok := tunnel.AnytlsConfigFromInbound(ib)
		if !ok {
			continue
		}
		if st, ok := tunnel.ReadAnytlsStats(ib.Id); ok {
			perUserTags[tag] = true
			ct, online := anytlsUserDeltas(ib.Id, tag, st, anytlsEmailsForInbound(ib))
			clientTraffics = append(clientTraffics, ct...)
			onlineEmails = append(onlineEmails, online...)
		}
		// Routed inbounds are already metered inbound>>>tag by the injected
		// SOCKS bridge (injectAnytlsEgress); scraping them too double-counts.
		if cfg.RouteThroughXray && cfg.RouteXrayPort > 0 {
			routedTags[tag] = true
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		targets = append(targets, tunnel.AnytlsScrapeTarget{
			Key:  tunnel.AnytlsKey(ib.Id),
			Tag:  tag,
			Port: cfg.Port,
		})
	}
	if len(targets) == 0 {
		tunnel.GetManager().PruneAnytlsAccounting()
		return
	}
	snaps := tunnel.GetManager().CollectAnytlsTraffic(targets)
	traffics := make([]*xray.Traffic, 0, len(snaps))
	liveTags := make([]string, 0)
	for _, d := range snaps {
		live := d.Sessions > 0 || d.Up > 0 || d.Down > 0
		if live {
			liveTags = append(liveTags, d.Tag)
		}
		if !routedTags[d.Tag] && (d.Up > 0 || d.Down > 0) {
			traffics = append(traffics, &xray.Traffic{
				IsInbound: true,
				Tag:       d.Tag,
				Up:        d.Up,
				Down:      d.Down,
			})
		}
		if !live || perUserTags[d.Tag] {
			continue
		}
		email := tunnel.TrustTunnelSoleClient(emailsByTag[d.Tag])
		if email == "" {
			continue
		}
		if d.Up > 0 || d.Down > 0 {
			clientTraffics = append(clientTraffics, &xray.ClientTraffic{
				Email: email,
				Up:    d.Up,
				Down:  d.Down,
			})
		}
		onlineEmails = append(onlineEmails, email)
	}
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		if _, _, err := j.inboundService.AddTraffic(traffics, clientTraffics); err != nil {
			logger.Warning("tunnel job: add anytls traffic failed:", err)
		}
	}
	if len(onlineEmails) > 0 || len(liveTags) > 0 {
		j.inboundService.RefreshLocalOnlineClients(onlineEmails, liveTags)
	}
}

func (j *TunnelJob) collectOlcrtcTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Olcrtc || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg, ok := tunnel.OlcrtcConfigFromInbound(ib); ok && cfg.RouteThroughXray && cfg.RouteXrayPort > 0 {
			// Routed inbounds are already metered inbound>>>tag via the SOCKS
			// bridge (injectOlcrtcEgress); collecting them again doubles them.
			routedTags[tag] = true
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectOlcrtcTraffic(tunnel.OlcrtcKey(ib.Id), tag))
	}
	j.commitSidecarScrape("olcrtc", snaps, emailsByTag, routedTags)
}

func (j *TunnelJob) collectQwdttTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Qwdtt || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg, ok := tunnel.QwdttConfigFromInbound(ib); ok && cfg.RouteThroughXray {
			// Routed inbounds are already metered inbound>>>tag via the TUN
			// bridge (injectQwdttEgress); the wdtt0/wdttraw0 scrape carries
			// the same bytes.
			routedTags[tag] = true
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectQwdttTraffic(tag))
	}
	j.commitSidecarScrape("qwdtt", snaps, emailsByTag, routedTags)
}

func (j *TunnelJob) collectTproxyTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Tproxy || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg, ok := tunnel.TproxyConfigFromInbound(ib); ok && cfg.RouteThroughXray && cfg.RouteXrayPort > 0 {
			// Routed inbounds are already metered inbound>>>tag via the SOCKS
			// bridge (injectTproxyEgress); the /proc io scrape carries the
			// same bytes.
			routedTags[tag] = true
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectTproxyTraffic(tunnel.TproxyKey(ib.Id), tag))
	}
	j.commitSidecarScrape("tproxy", snaps, emailsByTag, routedTags)
}

func (j *TunnelJob) commitSidecarScrape(name string, snaps []tunnel.SidecarTraffic, emailsByTag map[string][]string, routedTags map[string]bool) {
	if len(snaps) == 0 {
		return
	}
	traffics := make([]*xray.Traffic, 0, len(snaps))
	clientTraffics := make([]*xray.ClientTraffic, 0)
	onlineEmails := make([]string, 0)
	liveTags := make([]string, 0)
	for _, d := range snaps {
		live := d.Sessions > 0 || d.Up > 0 || d.Down > 0
		if live {
			liveTags = append(liveTags, d.Tag)
		}
		if !routedTags[d.Tag] && (d.Up > 0 || d.Down > 0) {
			traffics = append(traffics, &xray.Traffic{
				IsInbound: true,
				Tag:       d.Tag,
				Up:        d.Up,
				Down:      d.Down,
			})
		}
		if !live {
			continue
		}
		email := tunnel.TrustTunnelSoleClient(emailsByTag[d.Tag])
		if email == "" {
			continue
		}
		if d.Up > 0 || d.Down > 0 {
			clientTraffics = append(clientTraffics, &xray.ClientTraffic{
				Email: email,
				Up:    d.Up,
				Down:  d.Down,
			})
		}
		onlineEmails = append(onlineEmails, email)
		service.RecordLiveInbound(email, d.Tag, d.Up+d.Down, time.Now().UnixMilli())
	}
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		if _, _, err := j.inboundService.AddTraffic(traffics, clientTraffics); err != nil {
			logger.Warningf("tunnel job: add %s traffic failed: %v", name, err)
		}
	}
	if len(onlineEmails) > 0 || len(liveTags) > 0 {
		j.inboundService.RefreshLocalOnlineClients(onlineEmails, liveTags)
	}
}

// anytlsStatsMark is the last per-user counters read from one AnyTLS stats
// file; the server counts from its own start, the panel adds the difference.
type anytlsStatsMark struct {
	started int64
	users   map[string][2]int64
}

var (
	anytlsStatsMu    sync.Mutex
	anytlsStatsMarks = map[int]anytlsStatsMark{}
	// anytlsPanelStart: bytes a server counted before this panel process
	// started were credited by the previous one, so they are skipped.
	anytlsPanelStart = time.Now().Unix()
)

// anytlsUserDeltas turns the stats file of inbound id into client traffic
// since the last read and records each user's live inbound and client IPs.
// The shared password's user ("") is credited only when the inbound has a
// single client. Returns the traffic and the users online now.
func anytlsUserDeltas(id int, tag string, st tunnel.AnytlsStats, emails []string) ([]*xray.ClientTraffic, []string) {
	anytlsStatsMu.Lock()
	prev, seen := anytlsStatsMarks[id]
	if seen && prev.started != st.Started {
		seen, prev = st.Started > anytlsPanelStart, anytlsStatsMark{}
	} else if !seen {
		seen = st.Started > anytlsPanelStart
	}
	mark := anytlsStatsMark{started: st.Started, users: map[string][2]int64{}}
	for name, u := range st.Users {
		mark.users[name] = [2]int64{u.Up, u.Down}
	}
	anytlsStatsMarks[id] = mark
	anytlsStatsMu.Unlock()

	attached := map[string]bool{}
	for _, e := range emails {
		attached[e] = true
	}
	sole := tunnel.TrustTunnelSoleClient(emails)
	now := time.Now()
	var traffic []*xray.ClientTraffic
	var online []string
	for name, u := range st.Users {
		email := name
		if email == "" {
			email = sole
		}
		if email == "" || !attached[email] {
			continue
		}
		var up, down int64
		if seen {
			p := prev.users[name]
			up, down = u.Up-p[0], u.Down-p[1]
			if up < 0 || down < 0 {
				up, down = u.Up, u.Down
			}
		}
		if up > 0 || down > 0 {
			traffic = append(traffic, &xray.ClientTraffic{Email: email, Up: up, Down: down})
		}
		active := false
		for ip, e := range u.IPs {
			if e.Active > 0 {
				active = true
				service.RecordLiveIP(email, ip, tag, now.UnixMilli())
			}
		}
		if active || up > 0 || down > 0 {
			online = append(online, email)
			service.RecordLiveInbound(email, tag, up+down, now.UnixMilli())
		}
	}
	return traffic, online
}

func anytlsEmailsForInbound(ib *model.Inbound) []string {
	if ib == nil {
		return nil
	}
	clients, err := (&service.ClientService{}).ListForInbound(database.GetDB(), ib.Id)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(clients))
	for i := range clients {
		if !clients[i].Enable {
			continue
		}
		if e := strings.TrimSpace(clients[i].Email); e != "" {
			out = append(out, e)
		}
	}
	return out
}

// trustTunnelPerUser credits each /clients row to its client (by the derived
// credentials username) and records live inbounds and IPs. Rows for unknown
// usernames (a client removed since the endpoint started) are dropped.
func trustTunnelPerUser(d tunnel.TrustTunnelTraffic, userToEmail map[string]string) ([]*xray.ClientTraffic, []string) {
	now := time.Now().UnixMilli()
	var traffic []*xray.ClientTraffic
	var online []string
	for _, u := range d.Users {
		email := userToEmail[u.User]
		if email == "" {
			continue
		}
		if u.Up > 0 || u.Down > 0 {
			traffic = append(traffic, &xray.ClientTraffic{Email: email, Up: u.Up, Down: u.Down})
		}
		if u.Sessions > 0 || u.Up > 0 || u.Down > 0 {
			online = append(online, email)
			service.RecordLiveInbound(email, d.Tag, u.Up+u.Down, now)
			if u.Sessions > 0 && u.IP != "" {
				// Loopback (the gateway, before PROXY support) is ignored here.
				service.RecordLiveIP(email, u.IP, d.Tag, now)
			}
		}
	}
	return traffic, online
}

func trustTunnelEmailsForInbound(ib *model.Inbound) []string {
	var s struct {
		Clients []struct {
			Email  string `json:"email"`
			Enable bool   `json:"enable"`
		} `json:"clients"`
	}
	_ = json.Unmarshal([]byte(ib.Settings), &s)
	out := make([]string, 0, len(s.Clients))
	for _, c := range s.Clients {
		email := strings.TrimSpace(c.Email)
		if !c.Enable || email == "" {
			continue
		}
		out = append(out, email)
	}
	return out
}

func mieruUserMapForInbound(secret []byte, ib *model.Inbound) map[string]string {
	var s struct {
		Clients []struct {
			Email  string `json:"email"`
			Enable bool   `json:"enable"`
		} `json:"clients"`
	}
	_ = json.Unmarshal([]byte(ib.Settings), &s)
	out := make(map[string]string)
	for _, c := range s.Clients {
		email := strings.TrimSpace(c.Email)
		if !c.Enable || email == "" {
			continue
		}
		pair := tunnel.InboundAuthPair(secret, ib, email)
		if pair.User != "" {
			out[pair.User] = email
		}
	}
	return out
}

func naiveUserMapForInbound(secret []byte, ib *model.Inbound) map[string]string {
	var s struct {
		Clients []struct {
			Email  string `json:"email"`
			Enable bool   `json:"enable"`
		} `json:"clients"`
	}
	_ = json.Unmarshal([]byte(ib.Settings), &s)
	out := make(map[string]string)
	for _, c := range s.Clients {
		email := strings.TrimSpace(c.Email)
		if !c.Enable || email == "" {
			continue
		}
		pair := tunnel.InboundAuthPair(secret, ib, email)
		if pair.User != "" {
			out[pair.User] = email
		}
	}
	return out
}

func (j *TunnelJob) legacyNaiveTarget(secret []byte) (tunnel.NaiveScrapeTarget, string, bool, bool) {
	cfg, err := j.tunnelService.LoadNaiveConfig()
	if err != nil || !cfg.Enabled || cfg.UseRawConfig {
		return tunnel.NaiveScrapeTarget{}, "", false, false
	}
	clients, err := j.clientService.List()
	if err != nil {
		return tunnel.NaiveScrapeTarget{}, "", false, false
	}
	userToEmail := make(map[string]string)
	for _, c := range clients {
		email := strings.TrimSpace(c.Email)
		if !c.Enable || email == "" {
			continue
		}
		pair := tunnel.ClientAuth(secret, email)
		if pair.User != "" {
			userToEmail[pair.User] = email
		}
	}
	if len(userToEmail) == 0 {
		return tunnel.NaiveScrapeTarget{}, "", false, false
	}
	// Legacy core has no inbound tag; skip inbound rollup (empty tag) and still
	// attribute per-client traffic/online.
	return tunnel.NaiveScrapeTarget{
		Key:         string(tunnel.Naive),
		Tag:         "",
		UserToEmail: userToEmail,
	}, "", cfg.RouteThroughXray, true
}

// normalizeNaiveOnline drops empty emails; CollectNaiveTraffic already applied grace.
// Deltas this tick also count as online (activity even when ts was missing).
func normalizeNaiveOnline(online []string, deltas []tunnel.NaiveClientTraffic, _ time.Time) []string {
	set := make(map[string]struct{}, len(online)+len(deltas))
	for _, e := range online {
		if e = strings.TrimSpace(e); e != "" {
			set[e] = struct{}{}
		}
	}
	for _, d := range deltas {
		if e := strings.TrimSpace(d.Email); e != "" {
			set[e] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for e := range set {
		out = append(out, e)
	}
	return out
}

// collectWgosocksTraffic meters wgosocks inbounds via /proc/<pid>/io deltas
// (tproxy pattern). Per-client traffic is not separable in the engine: the
// sole enabled client gets the totals, multi-client inbounds roll up to the
// inbound only (commitSidecarScrape + TrustTunnelSoleClient).
func (j *TunnelJob) collectWgosocksTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Wgosocks || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectWgosocksTraffic(tunnel.WgosocksKey(ib.Id), tag))
	}
	j.commitSidecarScrape("wgosocks", snaps, emailsByTag, nil)
}

// collectCsqttTraffic meters the singleton csqtt core via /proc/<pid>/io
// deltas (tproxy/olcRTC pattern). The core carries one shared device
// password, so per-client attribution follows the sole-client rule; routed
// inbounds are already metered inbound>>>tag by the policy-route bridge.
func (j *TunnelJob) collectCsqttTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	routedTags := map[string]bool{}
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Csqtt || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		if cfg, ok := tunnel.CsqttConfigFromInbound(ib); ok && cfg.RouteThroughXray {
			// Routed inbounds are already metered inbound>>>tag via the
			// policy-route bridge; the /proc io scrape carries the same bytes.
			routedTags[tag] = true
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectCsqttTraffic(tag))
	}
	j.commitSidecarScrape("csqtt", snaps, emailsByTag, routedTags)
}

// collectMasterdnsTraffic meters the singleton masterdns core via
// /proc/<pid>/io deltas (no routed egress — direct core).
func (j *TunnelJob) collectMasterdnsTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Masterdns || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectMasterdnsTraffic(tag))
	}
	j.commitSidecarScrape("masterdns", snaps, emailsByTag, nil)
}

// collectOpenfluxTraffic meters openflux exits via /proc/<pid>/io deltas
// (no routed egress — direct core).
func (j *TunnelJob) collectOpenfluxTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Openflux || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectOpenfluxTraffic(tunnel.OpenfluxKey(ib.Id), tag))
	}
	j.commitSidecarScrape("openflux", snaps, emailsByTag, nil)
}

// collectAivpnTraffic meters the singleton aivpn core via /proc/<pid>/io
// deltas. AIVPN clients live in the core DB, so no per-client emails attach:
// only the inbound tag goes live for the Inbounds gate.
func (j *TunnelJob) collectAivpnTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	var snaps []tunnel.SidecarTraffic
	emailsByTag := map[string][]string{}
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Aivpn || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		emailsByTag[tag] = anytlsEmailsForInbound(ib)
		snaps = append(snaps, tunnel.GetManager().CollectAivpnTraffic(tag))
	}
	j.commitSidecarScrape("aivpn", snaps, emailsByTag, nil)
}

// collectMrttTraffic meters mrtt inbounds via /proc/<pid>/io deltas for
// inbound totals, and reads the mrtt-server passwords.json counters for
// per-client attribution (the core persists one up_bytes/down_bytes pair per
// desired password every 60s). Routed inbounds skip the inbound scrape
// (policy-route bridge meters inbound>>>tag) but still credit clients.
func (j *TunnelJob) collectMrttTraffic() {
	inbounds, err := j.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel job: get inbounds failed:", err)
		return
	}
	secret, err := j.settingService.GetSecret()
	if err != nil {
		logger.Warning("tunnel job: mrtt get secret failed:", err)
	}
	var snaps []tunnel.SidecarTraffic
	routedTags := map[string]bool{}
	clientByEmail := map[string]*xray.ClientTraffic{}
	onlineEmails := make([]string, 0)
	onlineSeen := map[string]bool{}
	now := time.Now()
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.Mrtt || !ib.Enable || ib.NodeID != nil {
			continue
		}
		tag := strings.TrimSpace(ib.Tag)
		if tag == "" {
			continue
		}
		cfg, ok := tunnel.MrttConfigFromInbound(ib)
		if ok && cfg.RouteThroughXray {
			routedTags[tag] = true
		}
		key := tunnel.MrttKey(ib.Id)
		snaps = append(snaps, tunnel.GetManager().CollectMrttTraffic(key, tag))
		if !ok || len(secret) == 0 {
			continue
		}
		clients, clientErr := (&service.ClientService{}).ListForInbound(database.GetDB(), ib.Id)
		if clientErr != nil {
			continue
		}
		emailByPassword := make(map[string]string, len(clients))
		for _, c := range clients {
			email := strings.TrimSpace(c.Email)
			if email == "" {
				continue
			}
			emailByPassword[tunnel.MrttPassword(secret, ib.Id, email)] = email
		}
		counters, counterErr := tunnel.ReadMrttPasswordCounters(cfg.ResolveConfigDir())
		if counterErr != nil || len(emailByPassword) == 0 {
			continue
		}
		for _, d := range tunnel.GetManager().CollectMrttMemberTraffic(key, counters) {
			email, attached := emailByPassword[d.Password]
			if !attached {
				continue
			}
			entry := clientByEmail[email]
			if entry == nil {
				entry = &xray.ClientTraffic{Email: email}
				clientByEmail[email] = entry
			}
			entry.Up += d.Up
			entry.Down += d.Down
			if !onlineSeen[email] {
				onlineSeen[email] = true
				onlineEmails = append(onlineEmails, email)
			}
			service.RecordLiveInbound(email, tag, d.Up+d.Down, now.UnixMilli())
		}
	}
	j.commitSidecarScrape("mrtt", snaps, nil, routedTags)
	if len(clientByEmail) > 0 {
		clientTraffics := make([]*xray.ClientTraffic, 0, len(clientByEmail))
		for _, entry := range clientByEmail {
			clientTraffics = append(clientTraffics, entry)
		}
		if _, _, err := j.inboundService.AddTraffic(nil, clientTraffics); err != nil {
			logger.Warningf("tunnel job: add mrtt client traffic failed: %v", err)
		}
	}
	if len(onlineEmails) > 0 {
		j.inboundService.RefreshLocalOnlineClients(onlineEmails, nil)
	}
}

// recordSidecarLive marks each online email as using the sidecar inbounds it
// is attached to; the per-delta records that follow carry the byte weight.
func recordSidecarLive(emailsByTag map[string][]string, onlineEmails []string, nowMs int64) {
	online := make(map[string]bool, len(onlineEmails))
	for _, e := range onlineEmails {
		online[strings.TrimSpace(e)] = true
	}
	for tag, emails := range emailsByTag {
		for _, e := range emails {
			if online[e] {
				service.RecordLiveInbound(e, tag, 0, nowMs)
			}
		}
	}
}
