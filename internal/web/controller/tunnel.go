// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/util/common"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

const coreUploadMax = 200 << 20

func saveCoreUpload(c *gin.Context, dst string) error {
	file, err := c.FormFile("file")
	if err != nil {
		return err
	}
	if file.Size > coreUploadMax {
		return common.NewError("upload exceeds 200 MB")
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	var magic [4]byte
	if _, err := io.ReadFull(src, magic[:]); err != nil {
		return common.NewError("upload is not an ELF binary")
	}
	if string(magic[:]) != "\x7fELF" {
		return common.NewError("upload is not an ELF binary")
	}
	tmp := dst + ".upload"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := out.Write(magic[:]); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, coreUploadMax+1-4))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if n > coreUploadMax {
		_ = os.Remove(tmp)
		return common.NewError("upload exceeds 200 MB")
	}
	_ = os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// TunnelController exposes the external tunnel sidecars (NaiveProxy caddy):
// config CRUD, lifecycle, logs, Caddyfile preview/validation and binary
// management. Routes live under /panel/api/tunnel/* and share the panel API
// auth + CSRF middleware.
//
// xrayService is held so mutating handlers can force-regenerate the Xray
// config when the NaiveProxy SOCKS egress bridge changes (routeThroughXray
// toggle / outbound / enable flip). The bridge lives only in the generated
// config — same reason AwgOutboundController force-restarts.
type TunnelController struct {
	svc         *service.TunnelService
	xrayService service.XrayService
}

// NewTunnelController creates a new TunnelController bound to the given gin
// group and registers its routes.
func NewTunnelController(g *gin.RouterGroup) *TunnelController {
	a := &TunnelController{svc: &service.TunnelService{}}
	a.initRouter(g)
	return a
}

// restartXrayIfNeeded regenerates Xray config when the tunnel SOCKS bridge
// must be added/moved/dropped. Force-restart (not the deferred flag) so the
// bridge is live before the caller returns.
func clipHostMsg(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

func (a *TunnelController) hostCheck(c *gin.Context) {
	var req struct {
		Protocol string `json:"protocol"`
		Port     int    `json:"port"`
		Listen   string `json:"listen"`
		Tag      string `json:"tag"`
		Settings string `json:"settings"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonObj(c, gin.H{"status": "refused", "msg": "invalid host check"}, nil)
		return
	}
	err := (&service.InboundService{}).CheckLucxHostLocal(&model.Inbound{
		Protocol: model.Protocol(req.Protocol),
		Port:     req.Port,
		Listen:   req.Listen,
		Tag:      req.Tag,
		Settings: req.Settings,
	})
	if err != nil {
		jsonObj(c, gin.H{"status": "refused", "msg": clipHostMsg(err.Error())}, nil)
		return
	}
	jsonObj(c, gin.H{"status": "ok"}, nil)
}

// restartXrayIfNeeded regenerates Xray config when the tunnel SOCKS bridge
// must be added/moved/dropped. Force-restart (not the deferred flag) so the
// bridge is live before the caller returns.
func (a *TunnelController) restartXrayIfNeeded(need bool) {
	if !need {
		return
	}
	if err := a.xrayService.RestartXray(true); err != nil {
		logger.Warning("tunnel: restart xray after bridge change failed:", err)
	}
}

func (a *TunnelController) initRouter(g *gin.RouterGroup) {
	g.POST("/hostCheck", a.hostCheck)

	naive := g.Group("/naive")
	naive.GET("/status", a.status)
	naive.GET("/config", a.getConfig)
	naive.POST("/config", a.saveConfig)
	naive.POST("/rotateClient", a.rotateNaiveClient)
	naive.POST("/start", a.start)
	naive.POST("/stop", a.stop)
	naive.POST("/restart", a.restart)
	naive.GET("/logs", a.logs)
	naive.POST("/preview", a.preview)
	naive.POST("/validate", a.validate)
	naive.POST("/upload", a.uploadBinary)
	naive.POST("/download", a.downloadBinary)
	naive.POST("/deleteBinary", a.deleteBinary)

	olcrtc := g.Group("/olcrtc")
	olcrtc.GET("/status", a.olcrtcStatus)
	olcrtc.GET("/config", a.olcrtcGetConfig)
	olcrtc.POST("/config", a.olcrtcSaveConfig)
	olcrtc.POST("/start", a.olcrtcStart)
	olcrtc.POST("/stop", a.olcrtcStop)
	olcrtc.POST("/restart", a.olcrtcRestart)
	olcrtc.GET("/logs", a.olcrtcLogs)
	olcrtc.POST("/preview", a.olcrtcPreview)
	olcrtc.POST("/upload", a.olcrtcUploadBinary)
	olcrtc.POST("/download", a.olcrtcDownloadBinary)
	olcrtc.POST("/deleteBinary", a.olcrtcDeleteBinary)

	qwdtt := g.Group("/qwdtt")
	qwdtt.GET("/status", a.qwdttStatus)
	qwdtt.GET("/config", a.qwdttGetConfig)
	qwdtt.POST("/config", a.qwdttSaveConfig)
	qwdtt.POST("/start", a.qwdttStart)
	qwdtt.POST("/stop", a.qwdttStop)
	qwdtt.POST("/restart", a.qwdttRestart)
	qwdtt.GET("/logs", a.qwdttLogs)
	qwdtt.POST("/upload", a.qwdttUploadBinary)
	qwdtt.POST("/download", a.qwdttDownloadBinary)
	qwdtt.POST("/deleteBinary", a.qwdttDeleteBinary)

	csqtt := g.Group("/csqtt")
	csqtt.GET("/status", a.csqttStatus)
	csqtt.GET("/logs", a.csqttLogs)
	csqtt.POST("/upload", a.csqttUploadBinary)
	csqtt.POST("/download", a.csqttDownloadBinary)
	csqtt.POST("/deleteBinary", a.csqttDeleteBinary)

	mrtt := g.Group("/mrtt")
	mrtt.GET("/status", a.mrttStatus)
	mrtt.GET("/logs", a.mrttLogs)
	mrtt.POST("/upload", a.mrttUploadBinary)
	mrtt.POST("/download", a.mrttDownloadBinary)
	mrtt.POST("/deleteBinary", a.mrttDeleteBinary)

	masterdns := g.Group("/masterdns")
	masterdns.GET("/status", a.masterdnsStatus)
	masterdns.GET("/logs", a.masterdnsLogs)
	masterdns.POST("/upload", a.masterdnsUploadBinary)
	masterdns.POST("/download", a.masterdnsDownloadBinary)
	masterdns.POST("/deleteBinary", a.masterdnsDeleteBinary)

	// aivpn: binary management for Settings → Cores plus the client surface
	// of the one local inbound (the core owns clients.json; the panel drives
	// its management unix-socket API).
	aivpn := g.Group("/aivpn")
	aivpn.GET("/status", a.aivpnStatus)
	aivpn.GET("/logs", a.aivpnLogs)
	aivpn.POST("/upload", a.aivpnUploadBinary)
	aivpn.POST("/download", a.aivpnDownloadBinary)
	aivpn.POST("/deleteBinary", a.aivpnDeleteBinary)
	aivpn.GET("/clients", a.aivpnClients)
	aivpn.GET("/clientKey", a.aivpnClientKey)
	aivpn.POST("/clients/add", a.aivpnAddClient)
	aivpn.POST("/clients/enable", a.aivpnEnableClient)
	aivpn.POST("/clients/delete", a.aivpnDeleteClient)

	openflux := g.Group("/openflux")
	openflux.GET("/status", a.openfluxStatus)
	openflux.GET("/logs", a.openfluxLogs)
	openflux.POST("/upload", a.openfluxUploadBinary)
	openflux.POST("/download", a.openfluxDownloadBinary)
	openflux.POST("/deleteBinary", a.openfluxDeleteBinary)

	// mieru is inbound-only (no legacy config/lifecycle): status, logs and
	// binary management for the Settings → Cores page.
	mieru := g.Group("/mieru")
	mieru.GET("/status", a.mieruStatus)
	mieru.GET("/logs", a.mieruLogs)
	mieru.POST("/upload", a.mieruUploadBinary)
	mieru.POST("/download", a.mieruDownloadBinary)
	mieru.POST("/deleteBinary", a.mieruDeleteBinary)

	trusttunnel := g.Group("/trusttunnel")
	trusttunnel.GET("/status", a.trustTunnelStatus)
	trusttunnel.GET("/logs", a.trustTunnelLogs)
	trusttunnel.POST("/upload", a.trustTunnelUploadBinary)
	trusttunnel.POST("/download", a.trustTunnelDownloadBinary)
	trusttunnel.POST("/deleteBinary", a.trustTunnelDeleteBinary)

	// anytls is inbound-only (no legacy config/lifecycle): status, logs and
	// binary management for the Settings → Cores page.
	anytls := g.Group("/anytls")
	anytls.GET("/status", a.anytlsStatus)
	anytls.GET("/logs", a.anytlsLogs)
	anytls.POST("/upload", a.anytlsUploadBinary)
	anytls.POST("/download", a.anytlsDownloadBinary)
	anytls.POST("/deleteBinary", a.anytlsDeleteBinary)

	// wgobfs serves both the kernel-WG wgo proxies and wgosocks exits with
	// one binary: status, logs and binary management for Settings → Cores.
	wgo := g.Group("/wgo")
	wgo.GET("/status", a.wgoCoreStatus)
	wgo.GET("/logs", a.wgoCoreLogs)
	wgo.POST("/upload", a.wgoUploadBinary)
	wgo.POST("/download", a.wgoDownloadBinary)
	wgo.POST("/deleteBinary", a.wgoDeleteBinary)

	tproxy := g.Group("/tproxy")
	tproxy.GET("/status", a.tproxyStatus)
	tproxy.GET("/logs", a.tproxyLogs)
	tproxy.POST("/upload", a.tproxyUploadBinary)
	tproxy.POST("/download", a.tproxyDownloadBinary)
	tproxy.POST("/deleteBinary", a.tproxyDeleteBinary)
	tproxy.POST("/uploadSite", a.tproxyUploadSite)
	tproxy.GET("/site", a.tproxySiteFiles)

	mtproxy := g.Group("/mtproxy")
	mtproxy.GET("/status", a.mtproxyStatus)
	mtproxy.GET("/logs", a.mtproxyLogs)
	mtproxy.POST("/upload", a.mtproxyUploadBinary)
	mtproxy.POST("/download", a.mtproxyDownloadBinary)
	mtproxy.POST("/deleteBinary", a.mtproxyDeleteBinary)
	telemt := g.Group("/telemt")
	telemt.GET("/status", a.telemtStatus)
	telemt.GET("/logs", a.telemtLogs)
	telemt.POST("/upload", a.telemtUploadBinary)
	telemt.POST("/download", a.telemtDownloadBinary)
	telemt.POST("/deleteBinary", a.telemtDeleteBinary)
	zig := g.Group("/mtproto-zig")
	zig.GET("/status", a.mtprotoZigStatus)
	zig.GET("/logs", a.mtprotoZigLogs)
	zig.POST("/upload", a.mtprotoZigUploadBinary)
	zig.POST("/download", a.mtprotoZigDownloadBinary)
	zig.POST("/deleteBinary", a.mtprotoZigDeleteBinary)
}

func (a *TunnelController) status(c *gin.Context) {
	st, err := a.svc.NaiveStatus()
	if err != nil {
		jsonMsg(c, "tunnel: status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) getConfig(c *gin.Context) {
	cfg, err := a.svc.LoadNaiveConfig()
	if err != nil {
		jsonMsg(c, "tunnel: config load failed", err)
		return
	}
	jsonObj(c, cfg, nil)
}

func (a *TunnelController) saveConfig(c *gin.Context) {
	cfg := tunnel.DefaultNaiveConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		jsonMsg(c, "tunnel: invalid config body", err)
		return
	}
	needRestart, err := a.svc.SaveNaiveConfig(cfg)
	if err != nil {
		jsonMsg(c, "tunnel: config save failed", err)
		return
	}
	a.restartXrayIfNeeded(needRestart)
	st, err := a.svc.NaiveStatus()
	if err != nil {
		jsonMsg(c, "tunnel: status after save failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) start(c *gin.Context) {
	needRestart, err := a.svc.StartNaive()
	if err == nil {
		a.restartXrayIfNeeded(needRestart)
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.started"), err)
}

func (a *TunnelController) stop(c *gin.Context) {
	needRestart, err := a.svc.StopNaive()
	if err == nil {
		a.restartXrayIfNeeded(needRestart)
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.stopped"), err)
}

func (a *TunnelController) restart(c *gin.Context) {
	needRestart, err := a.svc.RestartNaive()
	if err == nil {
		a.restartXrayIfNeeded(needRestart)
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.restarted"), err)
}

func (a *TunnelController) logs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.NaiveLogs(lines), nil)
}

// rotateNaiveClient rotates one NaiveProxy client's credentials (#272): the
// endpoint mints a fresh per-client salt so only this client's link changes.
// The response carries the new pair; the rotated client must re-import.
func (a *TunnelController) rotateNaiveClient(c *gin.Context) {
	var body struct {
		InboundId int    `json:"inboundId"`
		Email     string `json:"email"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid rotateClient body", err)
		return
	}
	pair, err := a.svc.RotateNaiveInboundClient(body.InboundId, body.Email)
	if err != nil {
		jsonMsg(c, "tunnel: rotate failed", err)
		return
	}
	jsonObj(c, gin.H{"user": pair.User, "pass": pair.Pass}, nil)
}

func (a *TunnelController) preview(c *gin.Context) {
	cfg := tunnel.DefaultNaiveConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		jsonMsg(c, "tunnel: invalid preview body", err)
		return
	}
	text, err := a.svc.PreviewNaive(cfg)
	if err != nil {
		jsonMsg(c, "tunnel: preview failed", err)
		return
	}
	jsonObj(c, gin.H{"caddyfile": text}, nil)
}

func (a *TunnelController) validate(c *gin.Context) {
	var body struct {
		Text string `json:"text"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid validate body", err)
		return
	}
	if err := a.svc.ValidateCaddyfile(body.Text); err != nil {
		jsonMsg(c, "tunnel: Caddyfile invalid", err)
		return
	}
	jsonObj(c, gin.H{"valid": true}, nil)
}

// uploadBinary replaces the core binary on disk (multipart field "file").
// The route is exempt from the global body limit in web.go because caddy
// builds are ~50 MB.
func (a *TunnelController) uploadBinary(c *gin.Context) {
	dst := tunnel.Naive.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded binary failed:", err)
		jsonMsg(c, "tunnel: upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.uploaded"), nil)
}

// tunnelDownloadRequest is the body of every core binary download endpoint.
// SHA256 is optional: when present the service refuses to install a download
// whose digest does not match, which is the only defence against a mirror or
// a path that hands back something other than the release asset.
type tunnelDownloadRequest struct {
	URL    string `json:"url" example:"https://github.com/AlexeyLCP/lucx-ui/releases/download/v3.6.0-lucx.124/caddy-naive-linux-amd64"`
	SHA256 string `json:"sha256,omitempty" example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
}

func (a *TunnelController) downloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid download body", err)
		return
	}
	if err := a.svc.DownloadBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.downloaded"), nil)
}

func (a *TunnelController) deleteBinary(c *gin.Context) {
	if err := a.svc.DeleteBinary(); err != nil {
		jsonMsg(c, "tunnel: binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.naive.toasts.deleted"), nil)
}

// --- olcRTC ---------------------------------------------------------------

func (a *TunnelController) olcrtcStatus(c *gin.Context) {
	st, err := a.svc.OlcrtcStatus()
	if err != nil {
		jsonMsg(c, "tunnel: olcrtc status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) olcrtcGetConfig(c *gin.Context) {
	cfg, err := a.svc.LoadOlcrtcConfig()
	if err != nil {
		jsonMsg(c, "tunnel: olcrtc config load failed", err)
		return
	}
	jsonObj(c, cfg, nil)
}

func (a *TunnelController) olcrtcSaveConfig(c *gin.Context) {
	cfg := tunnel.DefaultOlcrtcConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		jsonMsg(c, "tunnel: invalid olcrtc config body", err)
		return
	}
	if err := a.svc.SaveOlcrtcConfig(cfg); err != nil {
		jsonMsg(c, "tunnel: olcrtc config save failed", err)
		return
	}
	st, err := a.svc.OlcrtcStatus()
	if err != nil {
		jsonMsg(c, "tunnel: olcrtc status after save failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) olcrtcStart(c *gin.Context) {
	err := a.svc.StartOlcrtc()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.started"), err)
}

func (a *TunnelController) olcrtcStop(c *gin.Context) {
	err := a.svc.StopOlcrtc()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.stopped"), err)
}

func (a *TunnelController) olcrtcRestart(c *gin.Context) {
	err := a.svc.RestartOlcrtc()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.restarted"), err)
}

func (a *TunnelController) olcrtcLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.OlcrtcLogs(lines), nil)
}

func (a *TunnelController) olcrtcPreview(c *gin.Context) {
	cfg := tunnel.DefaultOlcrtcConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		jsonMsg(c, "tunnel: invalid olcrtc preview body", err)
		return
	}
	text, err := a.svc.PreviewOlcrtc(cfg)
	if err != nil {
		jsonMsg(c, "tunnel: olcrtc preview failed", err)
		return
	}
	jsonObj(c, gin.H{"yaml": text}, nil)
}

func (a *TunnelController) olcrtcUploadBinary(c *gin.Context) {
	dst := tunnel.Olcrtc.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded olcrtc binary failed:", err)
		jsonMsg(c, "tunnel: olcrtc upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.uploaded"), nil)
}

func (a *TunnelController) olcrtcDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid olcrtc download body", err)
		return
	}
	if err := a.svc.DownloadOlcrtcBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: olcrtc download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.downloaded"), nil)
}

func (a *TunnelController) olcrtcDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteOlcrtcBinary(); err != nil {
		jsonMsg(c, "tunnel: olcrtc binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.olcrtc.toasts.deleted"), nil)
}

// --- qWDTT ----------------------------------------------------------------

func (a *TunnelController) qwdttStatus(c *gin.Context) {
	st, err := a.svc.QwdttStatus()
	if err != nil {
		jsonMsg(c, "tunnel: qwdtt status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) qwdttGetConfig(c *gin.Context) {
	cfg, err := a.svc.LoadQwdttConfig()
	if err != nil {
		jsonMsg(c, "tunnel: qwdtt config load failed", err)
		return
	}
	jsonObj(c, cfg, nil)
}

func (a *TunnelController) qwdttSaveConfig(c *gin.Context) {
	cfg := tunnel.DefaultQwdttConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		jsonMsg(c, "tunnel: invalid qwdtt config body", err)
		return
	}
	if err := a.svc.SaveQwdttConfig(cfg); err != nil {
		jsonMsg(c, "tunnel: qwdtt config save failed", err)
		return
	}
	st, err := a.svc.QwdttStatus()
	if err != nil {
		jsonMsg(c, "tunnel: qwdtt status after save failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) qwdttStart(c *gin.Context) {
	err := a.svc.StartQwdtt()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.started"), err)
}

func (a *TunnelController) qwdttStop(c *gin.Context) {
	err := a.svc.StopQwdtt()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.stopped"), err)
}

func (a *TunnelController) qwdttRestart(c *gin.Context) {
	err := a.svc.RestartQwdtt()
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.restarted"), err)
}

func (a *TunnelController) qwdttLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.QwdttLogs(lines), nil)
}

func (a *TunnelController) qwdttUploadBinary(c *gin.Context) {
	dst := tunnel.Qwdtt.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded qwdtt binary failed:", err)
		jsonMsg(c, "tunnel: qwdtt upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.uploaded"), nil)
}

func (a *TunnelController) qwdttDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid qwdtt download body", err)
		return
	}
	if err := a.svc.DownloadQwdttBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: qwdtt download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.downloaded"), nil)
}

func (a *TunnelController) qwdttDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteQwdttBinary(); err != nil {
		jsonMsg(c, "tunnel: qwdtt binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.qwdtt.toasts.deleted"), nil)
}

func (a *TunnelController) csqttStatus(c *gin.Context) {
	st, err := a.svc.CsqttStatus()
	if err != nil {
		jsonMsg(c, "tunnel: csqtt status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) csqttLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.CsqttLogs(lines), nil)
}

func (a *TunnelController) csqttUploadBinary(c *gin.Context) {
	dst := tunnel.Csqtt.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded csqtt binary failed:", err)
		jsonMsg(c, "tunnel: csqtt upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.csqtt.toasts.uploaded"), nil)
}

func (a *TunnelController) csqttDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid csqtt download body", err)
		return
	}
	if err := a.svc.DownloadCsqttBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: csqtt download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.csqtt.toasts.downloaded"), nil)
}

func (a *TunnelController) csqttDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteCsqttBinary(); err != nil {
		jsonMsg(c, "tunnel: csqtt binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.csqtt.toasts.deleted"), nil)
}

func (a *TunnelController) mrttStatus(c *gin.Context) {
	st, err := a.svc.MrttStatus()
	if err != nil {
		jsonMsg(c, "tunnel: mrtt status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) mrttLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.MrttLogs(lines), nil)
}

func (a *TunnelController) mrttUploadBinary(c *gin.Context) {
	dst := tunnel.Mrtt.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded mrtt binary failed:", err)
		jsonMsg(c, "tunnel: mrtt upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mrtt.toasts.uploaded"), nil)
}

func (a *TunnelController) mrttDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid mrtt download body", err)
		return
	}
	if err := a.svc.DownloadMrttBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: mrtt download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mrtt.toasts.downloaded"), nil)
}

func (a *TunnelController) mrttDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteMrttBinary(); err != nil {
		jsonMsg(c, "tunnel: mrtt binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mrtt.toasts.deleted"), nil)
}

func (a *TunnelController) masterdnsStatus(c *gin.Context) {
	st, err := a.svc.MasterdnsStatus()
	if err != nil {
		jsonMsg(c, "tunnel: masterdns status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) masterdnsLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.MasterdnsLogs(lines), nil)
}

func (a *TunnelController) masterdnsUploadBinary(c *gin.Context) {
	dst := tunnel.Masterdns.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded masterdns binary failed:", err)
		jsonMsg(c, "tunnel: masterdns upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.masterdns.toasts.uploaded"), nil)
}

func (a *TunnelController) masterdnsDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid masterdns download body", err)
		return
	}
	if err := a.svc.DownloadMasterdnsBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: masterdns download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.masterdns.toasts.downloaded"), nil)
}

func (a *TunnelController) masterdnsDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteMasterdnsBinary(); err != nil {
		jsonMsg(c, "tunnel: masterdns binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.masterdns.toasts.deleted"), nil)
}

func (a *TunnelController) aivpnStatus(c *gin.Context) {
	st, err := a.svc.AivpnStatus()
	if err != nil {
		jsonMsg(c, "tunnel: aivpn status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) aivpnLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.AivpnLogs(lines), nil)
}

func (a *TunnelController) aivpnUploadBinary(c *gin.Context) {
	dst := tunnel.Aivpn.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded aivpn binary failed:", err)
		jsonMsg(c, "tunnel: aivpn upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.aivpn.toasts.uploaded"), nil)
}

func (a *TunnelController) aivpnDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid aivpn download body", err)
		return
	}
	if err := a.svc.DownloadAivpnBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: aivpn download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.aivpn.toasts.downloaded"), nil)
}

func (a *TunnelController) aivpnDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteAivpnBinary(); err != nil {
		jsonMsg(c, "tunnel: aivpn binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.aivpn.toasts.deleted"), nil)
}

type aivpnClientRequest struct {
	InboundId int    `json:"inboundId"`
	Name      string `json:"name"`
	ClientId  string `json:"clientId"`
	Enabled   bool   `json:"enabled"`
}

func (a *TunnelController) aivpnClients(c *gin.Context) {
	id, _ := strconv.Atoi(c.Query("inboundId"))
	if inbound := (&service.TunnelService{}).AivpnInbound(id); inbound == nil {
		jsonMsg(c, "tunnel: aivpn inbound not found or disabled", nil)
		return
	}
	rows, err := (&service.AivpnService{}).Clients(id)
	if err != nil {
		jsonMsg(c, "tunnel: aivpn clients failed", err)
		return
	}
	jsonObj(c, rows, nil)
}

func (a *TunnelController) aivpnClientKey(c *gin.Context) {
	id := strings.TrimSpace(c.Query("clientId"))
	if id == "" {
		jsonMsg(c, "tunnel: aivpn client id is required", nil)
		return
	}
	inboundId, _ := strconv.Atoi(c.Query("inboundId"))
	if inbound := (&service.TunnelService{}).AivpnInbound(inboundId); inbound == nil {
		jsonMsg(c, "tunnel: aivpn inbound not found or disabled", nil)
		return
	}
	key, err := (&service.AivpnService{}).Key(inboundId, id)
	if err != nil {
		jsonMsg(c, "tunnel: aivpn client key failed", err)
		return
	}
	jsonObj(c, key, nil)
}

func (a *TunnelController) aivpnAddClient(c *gin.Context) {
	var body aivpnClientRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid aivpn client body", err)
		return
	}
	client, err := (&service.AivpnService{}).Add(body.InboundId, body.Name)
	if err != nil {
		jsonMsg(c, "tunnel: aivpn add client failed", err)
		return
	}
	jsonObj(c, client, nil)
}

func (a *TunnelController) aivpnEnableClient(c *gin.Context) {
	var body aivpnClientRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid aivpn client body", err)
		return
	}
	if err := (&service.AivpnService{}).SetEnabled(body.InboundId, body.ClientId, body.Enabled); err != nil {
		jsonMsg(c, "tunnel: aivpn enable client failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.form.aivpn.toasts.clientEnabled"), nil)
}

func (a *TunnelController) aivpnDeleteClient(c *gin.Context) {
	var body aivpnClientRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid aivpn client body", err)
		return
	}
	if err := (&service.AivpnService{}).Remove(body.InboundId, body.ClientId); err != nil {
		jsonMsg(c, "tunnel: aivpn delete client failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.form.aivpn.toasts.clientDeleted"), nil)
}

func (a *TunnelController) openfluxStatus(c *gin.Context) {
	st, err := a.svc.OpenfluxStatus()
	if err != nil {
		jsonMsg(c, "tunnel: openflux status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) openfluxLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.OpenfluxLogs(lines), nil)
}

func (a *TunnelController) openfluxUploadBinary(c *gin.Context) {
	if err := saveCoreUpload(c, tunnel.Openflux.BinaryPath()); err != nil {
		logger.Warning("tunnel: save uploaded openflux binary failed:", err)
		jsonMsg(c, "tunnel: openflux upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.openflux.toasts.uploaded"), nil)
}

func (a *TunnelController) openfluxDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid openflux download body", err)
		return
	}
	if err := a.svc.DownloadOpenfluxBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: openflux download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.openflux.toasts.downloaded"), nil)
}

func (a *TunnelController) openfluxDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteOpenfluxBinary(); err != nil {
		jsonMsg(c, "tunnel: openflux binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.openflux.toasts.deleted"), nil)
}

// --- mieru (inbound-only: status/logs/binary for the Cores page) ----------

func (a *TunnelController) mieruStatus(c *gin.Context) {
	st, err := a.svc.MieruStatus()
	if err != nil {
		jsonMsg(c, "tunnel: mieru status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) mieruLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.MieruLogs(lines), nil)
}

func (a *TunnelController) mieruUploadBinary(c *gin.Context) {
	dst := tunnel.Mieru.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded mieru binary failed:", err)
		jsonMsg(c, "tunnel: mieru upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mieru.toasts.uploaded"), nil)
}

func (a *TunnelController) mieruDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid mieru download body", err)
		return
	}
	if err := a.svc.DownloadMieruBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: mieru download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mieru.toasts.downloaded"), nil)
}

func (a *TunnelController) mieruDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteMieruBinary(); err != nil {
		jsonMsg(c, "tunnel: mieru binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mieru.toasts.deleted"), nil)
}

// --- TrustTunnel (inbound-only: status/logs/binary for the Cores page) ----

func (a *TunnelController) trustTunnelStatus(c *gin.Context) {
	st, err := a.svc.TrustTunnelStatus()
	if err != nil {
		jsonMsg(c, "tunnel: trusttunnel status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) trustTunnelLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.TrustTunnelLogs(lines), nil)
}

func (a *TunnelController) trustTunnelUploadBinary(c *gin.Context) {
	dst := tunnel.TrustTunnel.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded trusttunnel binary failed:", err)
		jsonMsg(c, "tunnel: trusttunnel upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.trusttunnel.toasts.uploaded"), nil)
}

func (a *TunnelController) trustTunnelDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid trusttunnel download body", err)
		return
	}
	if err := a.svc.DownloadTrustTunnelBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: trusttunnel download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.trusttunnel.toasts.downloaded"), nil)
}

func (a *TunnelController) trustTunnelDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteTrustTunnelBinary(); err != nil {
		jsonMsg(c, "tunnel: trusttunnel binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.trusttunnel.toasts.deleted"), nil)
}

// --- AnyTLS (inbound-only: status/logs/binary for the Cores page) ----------

func (a *TunnelController) anytlsStatus(c *gin.Context) {
	st, err := a.svc.AnytlsStatus()
	if err != nil {
		jsonMsg(c, "tunnel: anytls status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) anytlsLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.AnytlsLogs(lines), nil)
}

func (a *TunnelController) anytlsUploadBinary(c *gin.Context) {
	dst := tunnel.Anytls.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded anytls binary failed:", err)
		jsonMsg(c, "tunnel: anytls upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.anytls.toasts.uploaded"), nil)
}

func (a *TunnelController) anytlsDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid anytls download body", err)
		return
	}
	if err := a.svc.DownloadAnytlsBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: anytls download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.anytls.toasts.downloaded"), nil)
}

func (a *TunnelController) anytlsDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteAnytlsBinary(); err != nil {
		jsonMsg(c, "tunnel: anytls binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.anytls.toasts.deleted"), nil)
}

// LUCX-HOOK: wgobfs core-level (Cores tab) handlers — one binary for both
// the kernel-WG wgo proxies and the wgosocks exits.
func (a *TunnelController) wgoCoreStatus(c *gin.Context) {
	st, err := a.svc.WgoStatus()
	if err != nil {
		jsonMsg(c, "tunnel: wgo status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) wgoCoreLogs(c *gin.Context) {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	jsonObj(c, a.svc.WgoLogs(lines), nil)
}

func (a *TunnelController) wgoUploadBinary(c *gin.Context) {
	dst := tunnel.Wgo.BinaryPath()
	if err := saveCoreUpload(c, dst); err != nil {
		logger.Warning("tunnel: save uploaded wgobfs binary failed:", err)
		jsonMsg(c, "tunnel: wgo upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.wgo.toasts.uploaded"), nil)
}

func (a *TunnelController) wgoDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid wgo download body", err)
		return
	}
	if err := a.svc.DownloadWgoBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: wgo download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.wgo.toasts.downloaded"), nil)
}

func (a *TunnelController) wgoDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteWgoBinary(); err != nil {
		jsonMsg(c, "tunnel: wgo binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.wgo.toasts.deleted"), nil)
}

func (a *TunnelController) tproxyStatus(c *gin.Context) {
	st, err := a.svc.TproxyStatus()
	if err != nil {
		jsonMsg(c, "tunnel: tproxy status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) tproxyLogs(c *gin.Context) {
	jsonObj(c, a.svc.TproxyLogs(tproxyLogLines(c)), nil)
}

func (a *TunnelController) tproxyUploadBinary(c *gin.Context) {
	if err := saveCoreUpload(c, tunnel.Tproxy.BinaryPath()); err != nil {
		jsonMsg(c, "tunnel: tproxy upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.tproxy.toasts.uploaded"), nil)
}

func (a *TunnelController) tproxyDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid tproxy download body", err)
		return
	}
	if err := a.svc.DownloadTproxyBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: tproxy download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.tproxy.toasts.downloaded"), nil)
}

func (a *TunnelController) tproxyDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteTproxyBinary(); err != nil {
		jsonMsg(c, "tunnel: tproxy binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.tproxy.toasts.deleted"), nil)
}

func (a *TunnelController) tproxyUploadSite(c *gin.Context) {
	id, err := strconv.Atoi(c.Query("id"))
	if err != nil || id <= 0 {
		jsonMsg(c, "tunnel: tproxy site needs inbound id", err)
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		jsonMsg(c, "tunnel: tproxy site upload failed", err)
		return
	}
	if file.Size > 20<<20 {
		jsonMsg(c, "tunnel: tproxy site zip exceeds 20 MB", common.NewError("zip too large"))
		return
	}
	src, err := file.Open()
	if err != nil {
		jsonMsg(c, "tunnel: tproxy site upload failed", err)
		return
	}
	defer src.Close()
	body, err := io.ReadAll(io.LimitReader(src, 20<<20+1))
	if err != nil {
		jsonMsg(c, "tunnel: tproxy site upload failed", err)
		return
	}
	if err := a.svc.UploadTproxySite(id, body); err != nil {
		jsonMsg(c, "tunnel: tproxy site extract failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.tproxy.toasts.siteUploaded"), nil)
}

func (a *TunnelController) tproxySiteFiles(c *gin.Context) {
	id, err := strconv.Atoi(c.Query("id"))
	if err != nil || id <= 0 {
		jsonMsg(c, "tunnel: tproxy site needs inbound id", err)
		return
	}
	files, err := a.svc.TproxySiteFiles(id)
	if err != nil {
		jsonMsg(c, "tunnel: tproxy site list failed", err)
		return
	}
	jsonObj(c, files, nil)
}

func (a *TunnelController) mtproxyStatus(c *gin.Context) {
	st, err := a.svc.MtproxyStatus()
	if err != nil {
		jsonMsg(c, "tunnel: mtproxy status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) mtproxyLogs(c *gin.Context) {
	jsonObj(c, a.svc.MtproxyLogs(tproxyLogLines(c)), nil)
}

func (a *TunnelController) mtproxyUploadBinary(c *gin.Context) {
	if err := saveCoreUpload(c, tunnel.Mtproxy.BinaryPath()); err != nil {
		jsonMsg(c, "tunnel: mtproxy upload failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mtproxy.toasts.uploaded"), nil)
}

func (a *TunnelController) mtproxyDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid mtproxy download body", err)
		return
	}
	if err := a.svc.DownloadMtproxyBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: mtproxy download failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mtproxy.toasts.downloaded"), nil)
}

func (a *TunnelController) mtproxyDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteMtproxyBinary(); err != nil {
		jsonMsg(c, "tunnel: mtproxy binary delete failed", err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.tunnels.mtproxy.toasts.deleted"), nil)
}

func (a *TunnelController) telemtStatus(c *gin.Context) {
	st, err := a.svc.TelemtStatus()
	if err != nil {
		jsonMsg(c, "tunnel: telemt status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) telemtLogs(c *gin.Context) {
	jsonObj(c, a.svc.TelemtLogs(tproxyLogLines(c)), nil)
}

func (a *TunnelController) telemtUploadBinary(c *gin.Context) {
	if err := saveCoreUpload(c, tunnel.Telemt.BinaryPath()); err != nil {
		jsonMsg(c, "tunnel: telemt upload failed", err)
		return
	}
	jsonMsg(c, "telemt uploaded", nil)
}

func (a *TunnelController) telemtDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid telemt download body", err)
		return
	}
	if err := a.svc.DownloadTelemtBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: telemt download failed", err)
		return
	}
	jsonMsg(c, "telemt downloaded", nil)
}

func (a *TunnelController) telemtDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteTelemtBinary(); err != nil {
		jsonMsg(c, "tunnel: telemt binary delete failed", err)
		return
	}
	jsonMsg(c, "telemt deleted", nil)
}

func (a *TunnelController) mtprotoZigStatus(c *gin.Context) {
	st, err := a.svc.MtprotoZigStatus()
	if err != nil {
		jsonMsg(c, "tunnel: mtproto-zig status failed", err)
		return
	}
	jsonObj(c, st, nil)
}

func (a *TunnelController) mtprotoZigLogs(c *gin.Context) {
	jsonObj(c, a.svc.MtprotoZigLogs(tproxyLogLines(c)), nil)
}

func (a *TunnelController) mtprotoZigUploadBinary(c *gin.Context) {
	if err := saveCoreUpload(c, tunnel.MtprotoZig.BinaryPath()); err != nil {
		jsonMsg(c, "tunnel: mtproto-zig upload failed", err)
		return
	}
	jsonMsg(c, "mtproto-zig uploaded", nil)
}

func (a *TunnelController) mtprotoZigDownloadBinary(c *gin.Context) {
	var body tunnelDownloadRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "tunnel: invalid mtproto-zig download body", err)
		return
	}
	if err := a.svc.DownloadMtprotoZigBinary(body.URL, body.SHA256); err != nil {
		jsonMsg(c, "tunnel: mtproto-zig download failed", err)
		return
	}
	jsonMsg(c, "mtproto-zig downloaded", nil)
}

func (a *TunnelController) mtprotoZigDeleteBinary(c *gin.Context) {
	if err := a.svc.DeleteMtprotoZigBinary(); err != nil {
		jsonMsg(c, "tunnel: mtproto-zig binary delete failed", err)
		return
	}
	jsonMsg(c, "mtproto-zig deleted", nil)
}

func tproxyLogLines(c *gin.Context) int {
	lines := 200
	if n := c.Query("lines"); n != "" {
		if parsed, err := strconv.Atoi(n); err == nil && parsed > 0 {
			lines = parsed
		}
	}
	return lines
}
