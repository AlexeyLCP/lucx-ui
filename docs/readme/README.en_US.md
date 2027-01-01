<!-- LUCX-HOOK: LucX-UI fork README — Streamlined EN README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **Advanced Xray panel** — AmneziaWG (kernel + native, up to 3.1), import of existing AWG, tunnel sidecars & sidecar outbounds (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), masking site Cover + Gateway, Scanner Guard, Clash / Amnezia `vpn://` / Happ subscriptions, RoscomVPN + Geo-Aggregator geo, Happ routing.

<p align="center">
  <a href="https://github.com/AlexeyLCP/lucx-ui/releases"><img src="https://img.shields.io/github/v/release/AlexeyLCP/lucx-ui" alt="Release"></a>
  <a href="https://github.com/AlexeyLCP/lucx-ui/actions"><img src="https://img.shields.io/github/actions/workflow/status/AlexeyLCP/lucx-ui/release.yml.svg" alt="Build"></a>
  <a href="https://github.com/AlexeyLCP/lucx-ui/releases/latest"><img src="https://img.shields.io/github/downloads/AlexeyLCP/lucx-ui/total.svg" alt="Downloads"></a>
  <a href="../LICENSING.md"><img src="https://img.shields.io/badge/license-GPL--3.0%20%2B%20PolyForm--NC-blue" alt="License"></a>
  <a href="https://yoomoney.ru/to/41001989176429"><img src="https://img.shields.io/badge/donate-☕-yellow" alt="Donate"></a>
  <a href="https://boosty.to/alexeylcp"><img src="https://img.shields.io/badge/boosty-subscribe-orange" alt="Boosty"></a>
</p>

<p align="center">
  <b>English</b> |
  <a href="../../README.md">Русский</a> |
  <a href="README.fa_IR.md">فارسی</a> |
  <a href="README.ar_EG.md">العربية</a> |
  <a href="README.zh_CN.md">中文</a> |
  <a href="README.es_ES.md">Español</a> |
  <a href="README.tr_TR.md">Türkçe</a>
</p>

> [!WARNING]
> **For personal, non-commercial, scientific, research, and educational use only.** Commercial use — including VPN resale or paid panels — requires explicit written permission under PolyForm Noncommercial 1.0.0.

---

## ⚡ Quick Start

One-line installation on **Linux (Ubuntu / Debian / CentOS / AlmaLinux / Arch, etc.)**:

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

If GitHub is unreachable, the same files can be fetched from Yandex (SourceCraft). No tokens or git needed: the panel, geo files and scripts come down in a single archive:

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

Afterwards `x-ui update` downloads updates from the same place (the source is recorded in `/etc/x-ui/install-source`).

<details>
<summary><b>🛠️ Advanced Installation & Configuration (Cloud-Init, Docker, PostgreSQL, Env Vars)</b></summary>

### Non-Interactive Install (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
Credentials are saved to `/etc/x-ui/install-result.env`.

### Docker
Images are published on every release tag (`ghcr.io/alexeylcp/lucx-ui`):

```bash
docker run -d \
  --name lucx-ui \
  --restart unless-stopped \
  --cap-add=NET_ADMIN \
  --cap-add=NET_RAW \
  -p 2053:2053 \
  -v $PWD/db/:/etc/x-ui/ \
  ghcr.io/alexeylcp/lucx-ui:latest
```

Or `docker compose up -d` — same image; `docker compose build` builds locally.

With PostgreSQL: uncomment the `XUI_DB_*` lines in `docker-compose.yml` and run:

```bash
docker compose --profile postgres up -d
```

### Key Environment Variables (`/etc/default/x-ui`)
| Variable | Description | Default |
| --- | --- | --- |
| `XUI_DB_TYPE` | Database engine (`sqlite` or `postgres`) | `sqlite` |
| `XUI_DB_DSN` | PostgreSQL DSN | — |
| `XUI_ENABLE_FAIL2BAN` | Enable Fail2ban for IP limits | `true` |
| `XUI_LOG_LEVEL` | Log level (`debug`, `info`, `notice`, `warning`, `error`) | `info` |

</details>

---

## 🛡️ Why LucX-UI?

[3x-ui](https://github.com/MHSanaei/3x-ui) is an excellent multi-protocol panel with a modern frontend (React 19 + Ant Design 6). LucX-UI keeps everything 3x-ui has and adds what upstream lacks: **kernel AmneziaWG** (alongside upstream's native `amneziawg`), **import of existing AWG**, **tunnel sidecars** (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), **masking site Cover + Gateway** and **Scanner Guard**, **extended subscriptions** (Clash Meta AWG, Amnezia `vpn://`, Happ) and **RoscomVPN / Geo-Aggregator geo packs + Happ profiles** (the geodata browser is already upstream — [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165), v3.7.0):

<details>
<summary><b>Compare with 3x-ui</b></summary>

| Feature | 3x-ui | LucX-UI |
|---|:---:|:---:|
| AmneziaWG inbound (kernel sidecar via `awg-quick`) | ✗ | ✓ |
| Native AmneziaWG inbound (`amneziawg`, userspace) | ✓ | ✓ |
| Import of existing AWG (awg-multi / toolza3 / Docker) | ✗ | ✓ |
| Kernel AWG without module → embedded amneziawg-go | ✗ | ✓ |
| Live AWG client/inbound speed in the panel | ✗ | ✓ |
| AWG CPS obfuscation (TLS / DNS / SIP / QUIC + browser fingerprints) | ✗ | ✓ |
| AWG outbound — VPN chaining to upstream AWG servers (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1 (`RandomTrailers` / `DisableCookies`, anti-DPI) | ✗ | ✓ |
| Client config version presets (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| In-panel AWG diagnostics (routing / NAT / peers / handshakes) | ✗ | ✓ |
| AWG in Clash Meta + Amnezia subscription `/awg/` (`.conf` / `vpn://`) | ✗ | ✓ |
| NaiveProxy tunnel sidecar (Caddy + forward_proxy, supervised) | ✗ | ✓ |
| Per-client NaiveProxy credentials + `naive+https://` in subscriptions | ✗ | ✓ |
| NaiveProxy → Xray routing (SOCKS loopback bridge, optional) | ✗ | ✓ |
| olcRTC tunnel sidecar (WebRTC via meet rooms, supervised) | ✗ | ✓ |
| qWDTT tunnel sidecar (WireGuard over VK TURN, supervised) | ✗ | ✓ |
| CSQTT tunnel sidecar (TURN/RTP, supervised; not qWDTT) | ✗ | ✓ |
| MRTT tunnel sidecar (TCP-over-WebRTC via VK Teams/MAX, supervised) | ✗ | ✓ |
| MasterDNSVPN tunnel sidecar (DNS tunnel via a delegated domain) | ✗ | ✓ |
| OpenFlux tunnel sidecar (l4-exit, Yandex / Mail.ru / Cups carrier URLs) | ✗ | ✓ |
| wgosocks — SOCKS5 exit on the wgobfs engine (`phobos://`, login/password) | ✗ | ✓ |
| Kernel-WireGuard obfuscation (wgobfs: MEDIA / TLS / AUTO / NONE) | ✗ | ✓ |
| Masking site Cover (:80/:443, Behind cover, sign-in page) + Gateway SNI-mux | ✗ | ✓ |
| Scanner Guard — RKN scanner subnet blocking (ipset / nftables, auto-refresh) | ✗ | ✓ |
| AIVPN tunnel sidecar (anti-DPI UDP VPN, QUIC/STUN masks, `aivpn://` keys) | ✗ | ✓ |
| mieru tunnel sidecar (`mita`, per-client traffic, supervised) | ✗ | ✓ |
| AnyTLS sidecar (anytls-go, TLS proxy) | ✗ | ✓ |
| TrustTunnel sidecar (AdGuard VPN protocol, HTTPS-like, supervised) | ✗ | ✓ |
| Sidecar outbounds (Naive / mieru / TrustTunnel client → SOCKS, routing & pools) | ✗ | ✓ |
| Geodata browser — pick geosite/geoip categories from panel | ✓ | ✓ |
| RoscomVPN geo pack (`geoip/geosite_ROSCOM.dat`, RKN lists) | ✗ | ✓ |
| Geo-Aggregator geo pack (`geoip/geosite_GA.dat`, RU blocklist aggregate) | ✗ | ✓ |
| Happ routing profiles (RoscomVPN deeplink + custom) | ✗ | ✓ |
| Smart Cluster outbound links (outbound config generator from an inbound) | ✗ | ✓ |
| React 19 + AntD 6 + Vite 8 + Zod 4 frontend | ✓ | ✓ (inherited) |
| All Xray protocols (VLESS / VMess / Trojan / Shadowsocks / ...) | ✓ | ✓ |
| Telegram WEB proxy inbound (`tproxy`, t.me/webproxy) | ✗ | ✓ |
| Frictionless upstream sync (LUCX-HOOK isolation) | — | ✓ |

</details>

A kernel sidecar (like 3x-ui's MTProto `mtg`) means AWG runs as a real kernel interface — not a userspace shim — so Xray routes decrypted traffic through its own TUN inbound, giving you the full routing, sniffing and domain-rule power of Xray on AWG traffic. No module — the same LucX `awg` inbound runs on embedded amneziawg-go. Upstream's native `amneziawg` protocol stays in the panel next to it.

---

## 🌟 About LucX-UI

**LucX-UI** is an enhanced fork of [3x-ui](https://github.com/MHSanaei/3x-ui) (currently synced to upstream **v3.12.0**). On top of stock Xray protocols it adds **AmneziaWG** in two modes — kernel sidecar `awg` (same idea as MTProto/`mtg`) and upstream's native `amneziawg` — up to **AWG 3.1**; **import** of awg-multi / toolza3 / Docker / AmneziaVPN; panel-supervised **tunnel sidecars** (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs/wgosocks); **masking site Cover + Gateway SNI-mux** and **Scanner Guard**; extended **subscriptions** (Clash Meta AWG, Amnezia `/awg/` + `vpn://`, Happ routing); **Telegram WEB proxy** (`tproxy`) and **RoscomVPN / Geo-Aggregator geo packs** (category browser shared with upstream since v3.7.0). 100% upstream compatibility via strict `LUCX-HOOK` isolation.

<details>
<summary><b>🛡️ AmneziaWG (AWG) Features</b></summary>

- **AWG Inbounds & Outbounds** — kernel sidecar (`awg-quick`), client mode dial-out to upstream AWG servers (`awgo-{id}`), 10-second automatic reconcile loop, and an embedded DKMS kernel-module builder.
- **Two engines** — the panel offers both the kernel-mode `AmneziaWG (kernel)` (`awg-quick`, when the module is installed) and upstream's native `amneziawg`. No module — the LucX `awg` inbound runs on embedded amneziawg-go (SOCKS into Xray); with the module — through the kernel, with no settings change.
- **Import of existing AWG** — Inbounds gets an import banner: awg-multi / toolza3 / Docker Amnezia / AmneziaVPN. Keys, IPs, port and obfuscation are carried over as-is; the kernel interface is renamed in place, handshakes stay up.
- **Live speed** — speed columns for AWG clients and inbounds on the Clients / Inbounds pages (Xray stats never see AWG traffic).
- **Advanced obfuscation** — presets Lite / Standard / Pro / Premium / Minecraft (Jc/Jmin/Jmax/S1–S4/H1–H4; Premium also adds TLS 1.3 handshake sizes + HPK, Minecraft — RakNet sizes + full I1–I5), CPS packet mimicry (TLS, DNS, SIP, QUIC) and browser TLS fingerprints (Chrome, Firefox, Safari).
- **AWG3 / HeaderProtectionKey** — AmneziaWG 3 header protection with auto-generated 32-byte keys; the server-set max protocol version decides which features are written into client configs.
- **AWG 3.1** — `RandomTrailers` (random packet tail, breaks size-based DPI classification) and `DisableCookies`; kernel module + tools auto-upgrade to v3.1 along with the panel.
- **Client version presets** — generate client configs for AWG 1.5 / 2 / 3 / 3.1 from a single inbound: pick the format your client app understands.
- **Live Signature Capture** — obfuscation parameters I1–I5 captured from real QUIC handshakes with front domains.
- **Routing & diagnostics** — two routing modes (Kernel NAT and Route through Xray with policy routing & sniffing) plus one-click AWG diagnostics from the panel.

</details>

<details>
<summary><b>🚇 Tunnel Sidecars (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs, Telegram WEB proxy)</b></summary>

- **NaiveProxy** — Caddy with the `forward_proxy` plugin ([klzgrad](https://github.com/klzgrad/forwardproxy) fork, HTTP/2 and HTTP/3 padding) runs as a panel-supervised sidecar: the panel renders the Caddyfile, manages start/stop/restart with crash-reviving reconcile and a three-level health probe (process → TCP → TLS).
- **Per-client credentials** — every enabled panel client automatically gets a personal `basic_auth` pair (derived from the panel secret, stored nowhere); disabling a client revokes it on the next reconcile.
- **Subscriptions** — each client's subscription carries their personal `naive+https://` link next to Xray/AWG (standard format for NekoBox / husi / Exclave); the panel has a QR code and a strong-password generator.
- **Panel UX** — Auto TLS (Let's Encrypt) or your own cert/key, raw-Caddyfile mode with `caddy adapt` validation, Caddyfile preview, process logs, binary upload/download.
- **Route through Xray (optional)** — Caddy can dial destinations via a hidden loopback SOCKS bridge (`upstream socks5://127.0.0.1:…`, native forward_proxy — no binary patches) tagged `lucx-tunnel-naive`: NaiveProxy traffic gets full Xray routing / sniffing / domain rules (same pattern as MTProto). Default egress is direct.
- **olcRTC** — TCP-over-WebRTC tunnel via a legal video-call room ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — maintained fork of the archived [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc), Apache-2.0): Jitsi / Yandex Telemost / WB Stream. No public ports on the VPS — the binary joins the room as an ordinary silent participant. Panel renders the server YAML, supervises the process, and exposes a copyable `olcrtc://` URI for [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox clients.
- **qWDTT** — WireGuard through VK Calls TURN relays ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android), GPL-3.0 server). Requires root (TUN + NAT). Panel supervises the process, exposes `qwdtt://` / `wdtt://` URIs and a JSON subscription for the Android client. The operator supplies live VK call hashes themselves.
- **CSQTT** — TURN/RTP tunnel ([amurcanov/csqtt](https://github.com/amurcanov/csqtt), PolyForm NC). Not compatible with qWDTT (they cannot live on the same host). One password = one device. The `csqtt://…` share link is encrypted with AES-256-GCM since core 2.5.0 (the password travels inside, never in plaintext). The CSQTT web panel (members, stats) can be hosted behind the site: its own path, login and password (`webUser` / `webPass` / `webPath`), with the external port 46002 closed by the firewall. Clients: CSQTT Android APK; iOS [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) in CSQTT mode. The LucX commercial grant does not cover CSQTT.
- **mieru** — censorship-resistant proxy over its own protocol instead of TLS ([enfein/mieru](https://github.com/enfein/mieru) `mita`, GPL-3.0). Multi-client: each panel client gets its own HMAC credentials, a separate traffic counter and online status, and a `mierus://` share link. Clients: mieru CLI, mihomo, Clash Verge Rev, husi, Exclave.
- **TrustTunnel** — the AdGuard VPN protocol ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel), Apache-2.0): traffic indistinguishable from ordinary HTTPS (HTTP/1.1 + HTTP/2 + QUIC). Uses the panel's ACME certificate (needs a domain with an issued cert), emits a `tt://?` deep link for Flutter / CLI clients.
- **AnyTLS sidecar** — [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` with a LucX certificate overlay: a TLS proxy that breaks the outer TLS handshake to hide the TLS-in-TLS fingerprint. Certificates — the panel's ACME (`webCertFile`/`webKeyFile`) or your own certFile/keyFile (no cert, or SNI not in the SAN — the inbound will not save). One shared password per inbound; share `anytls://pass@host:port/?sni=…`. Clients: sing-box, mihomo, Shadowrocket, Stash, Loon.
- **Telegram WEB proxy (`tproxy`)** — sidecar `tproxy-server` + official MTProxy + Caddy TLS reverse_proxy on `hostname:443`, the client gets `t.me/webproxy`. Backend is a choice: classic `tproxy-server` + MTProxy or the new **MTProto Zig** (HTTPS/WebSocket relay). The "through Xray" route is still **parked** (MTProxy egresses directly; see lucx.211).
- **MRTT** — TCP-over-WebRTC tunnel via VK Teams / MAX call relays ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT), GPL-3.0). Multi-client: each enabled panel client gets its own derived password and `mrtt://` link. Requires root (TUN + panel-managed firewall).
- **MasterDNSVPN** — DNS tunnel ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)): the NS record of a delegated domain points at this host, and DNS queries carry the traffic. The QR/subscription carries the client TOML as base64 — unpack per the MasterDnsVPN client instructions.
- **OpenFlux** — l4-exit ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux), GPL-3.0): one link = one active client; a new user = a new inbound with its own port and carrier URL. Direct mode uses the inbound's port; you can optionally add extra Yandex / Mail.ru / Cups carrier URLs.
- **wgosocks (wgobfs engine)** — SOCKS5 exit on the obfuscator engine ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`, GPL-3.0, fork of [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator)): apps speak SOCKS5 to a local obfuscator client, and the traffic exits on this server. The client gets a `phobos://` link with login/password; masking MEDIA (RTP) / TLS / AUTO / NONE (XOR only). The same engine adds obfuscation presets to the kernel-WireGuard inbound (`wgo`).
- **AIVPN** — anti-DPI UDP VPN ([infosave2007/aivpn](https://github.com/infosave2007/aivpn), MIT): packets are masked as STUN / QUIC v1 (HTTP/3 CONNECT-UDP) / ICE media of Zoom, Telemost, Telegram calls, WhatsApp; a PFS ratchet is built in. Root required — TUN and NAT are set up by the core itself. The panel renders `server.json`, supervises the process and hands out `aivpn://` keys via the management API (keys are minted by the core, the panel generates nothing). Clients: official AIVPN apps (Android / Windows / iOS). One inbound per host.
- **Sidecar outbounds** — client-mode Naive / mieru / TrustTunnel: paste a share link (`naive+https://` / `mierus://` / `tt://`) and the tag appears in routing rules and balancer pools (same as an AWG outbound). On disable, traffic goes to blackhole, not to `direct` — nothing leaks. Client binaries ship in the tar.gz.

</details>

<details>
<summary><b>🛡️ Masking & protection (Cover, Gateway, Scanner Guard)</b></summary>

- **Cover (masking site)** — a camouflage website on :80/:443 under the panel's TLS certificate. NaiveProxy and Telegram WEB proxy hide behind the cover (Behind cover); path routes lead to loopback Xray inbounds (WS/HTTPUpgrade — HTTP/1.1, XHTTP/gRPC — HTTP/2); sign-in-page mode answers any URL with a failing form — there is no way to sign in, the site just looks alive.
- **Gateway (SNI-mux)** — an optional SNI multiplexer on TCP 443 (nginx `ssl_preread`): several HTTPS services on one port with no name conflicts. Enabled with a button on the Masking page and does not touch existing inbounds on install/update.
- **Scanner Guard** — blocks incoming connections from known RKN/government scanner subnets via ipset + iptables or native nftables (one DROP rule per address family). Lists refresh automatically, panel clients are never affected; the panel shows status, a dropped-connections counter and auto re-applies the rules.

</details>

<details>
<summary><b>📦 Subscriptions, geodata & client routing</b></summary>

- **Amnezia subscription** — a dedicated `/awg/{subId}` endpoint returns a pure AmneziaWG `.conf` (or `?format=vpn` → a `vpn://…` body) for AmneziaVPN / Happ; links appear next to Clash / JSON / base64 in the panel and Telegram bot.
- **AWG in Clash Meta** — the subscription emits AmneziaWG peers via `amnezia-wg-option`, so Clash Meta accepts AWG alongside VLESS/Trojan.
- **Geodata browser** — open any `geoip*.dat` / `geosite*.dat` right from the routing UI: search categories, multi-select into a rule (in upstream since [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0, by [STRENCH0](https://github.com/STRENCH0)).
- **RoscomVPN geo pack** — fresh `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat` ([hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)): RKN lists (`category-geoblock-ru`, `category-ru`, ads, YouTube / Telegram / Steam, …). Update from the panel Version → Geofiles or the `x-ui` menu.
- **Geo-Aggregator geo pack** — `geoip_GA.dat` / `geosite_GA.dat` ([Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)): an aggregate of RU blocklists, 19 categories (including youtube/telegram/steam + `itDog-russia-inside`), category index at `db/catalog.json`. Separate filenames — other people's customs are never overwritten.
- **Happ routing profiles** — Settings → Happ: pick the routing source — built-in RoscomVPN deeplinks (Default / JsonSub / Whitelist) or your own free-text (based on [hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing)).

</details>

<details>
<summary><b>🚀 Core 3x-ui features</b></summary>

- **Protocols:** VLESS, VMess, Trojan, Shadowsocks, WireGuard, Hysteria2, TUIC, MTProto, HTTP, SOCKS, TUN.
- **Transports & security:** REALITY, TLS, XTLS, gRPC, WebSocket, XHTTP, Fallbacks.
- **Management:** traffic quotas, IP limits (Fail2ban), online status, subscriptions, Telegram bot, REST API, Multi-node, SQLite / PostgreSQL.

</details>

<details>
<summary><b>📸 Screenshots</b></summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../media/01-overview-dark.png">
  <img alt="Overview" src="../../media/01-overview-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../media/02-add-inbound-dark.png">
  <img alt="Inbounds" src="../../media/02-add-inbound-light.png">
</picture>

</details>

---

## 🔄 Migration from 3x-ui and existing AWG

LucX-UI uses the same Xray-core / SQLite (or PostgreSQL) database schema as 3x-ui; AWG tables are created automatically on first run. To install over a working 3x-ui, back up the database first, then run the standard install command:

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

The installer builds the AWG kernel module automatically (`bin/install-awg-module.sh`, DKMS). After install, run `x-ui` in the console to see the module version, and add AWG inbounds from the panel.

**After install:** subscriptions (`/sub/`, `/json/`, `/clash/`, `/awg/`) listen on a **separate port** (default **2096**), not the panel port — a reverse proxy must forward it too. Keep custom geo files under a **separate filename** — stock names (`geoip.dat` / `geosite.dat` and `_IR` / `_RU` / `_ROSCOM`) are overwritten on geofile update.

<details>
<summary><b>AWG keys in the panel</b></summary>

There is no separate "keys" screen in the panel — a key is a client of an AmneziaWG inbound:

1. **Inbounds → Add inbound**, protocol **AmneziaWG (kernel)** (or native `amneziawg`).
2. **Clients → Add client**, attach to that inbound.
3. QR / download `.conf` / subscription `/awg/{subId}`.

The default inbound subnet is `/24` — up to ~253 clients.

</details>

<details>
<summary><b>From existing AWG on the host</b></summary>

If the server already runs **awg-multi**, **toolza3** or **Docker Amnezia** — the panel **does not touch** foreign `awg0`/`awg1`. The Inbounds page shows an **Import existing AWG** banner: preview peers → one inbound per interface. Keys / IPs / port / obfuscation are copied as-is. A kernel interface is renamed in place (`awg{id}`), handshakes do not drop. Userspace/Docker: stop the old manager — those clients reconnect once.

Without a kernel module, LucX `awg` inbounds still come up on embedded amneziawg-go. Upstream's native `amneziawg` protocol is available in the panel next to it.

</details>

---

## 🧿 Keenetic (Entware) installation

The panel can be installed right on **Keenetic / Netcraze** with Entware — Xray, tunnel sidecars, subscriptions and AWG work. The AWG kernel is **not built** (Keenetic firmware is closed, no kernel headers): LucX `awg` inbounds run on embedded amneziawg-go. Phobos/wgobfs presets run on top of the firmware's stock kernel-WireGuard (KeeneticOS 4.1+), and `wgosocks` works entirely without the kernel. **aarch64 / 64-bit models only** (mips and armv7 are not supported — LucX releases are built for amd64/arm64).

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

The wrapper is adapted from the [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) script (by [tommilevs](https://gitlab.com/tommilevs), GPL-3.0) — thanks to him. Management: `/opt/bin/x-ui` (not the Linux script from the archive). Details — in the [manual](../../docs/content/docs/en/guide/install-keenetic.mdx). Do not run `install-awg` on the router and do not replace the wrapper with the upstream `x-ui.sh`; update via `bash lucx-keenetic.sh update`.

---

## 📜 License & terms

The project is published under **two licenses** for its own code, while third-party binaries/data are distributed under their upstream terms (full matrix in [LICENSING.md](../LICENSING.md)):

<details>
<summary><b>License matrix</b></summary>

| Component | License |
|---|---|
| Original 3x-ui source code | **GPL-3.0** |
| LucX-UI components (`internal/awg/`, `internal/lucx/`, LucX frontend pages) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*` (Caddy) | **Apache-2.0** |
| `forward_proxy` plugin ([klzgrad](https://github.com/klzgrad/forwardproxy)) | **MIT** |
| NaiveProxy / `bin/naive-client-*` ([klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)) | **BSD-3-Clause** |
| `bin/olcrtc-*` ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — fork of openlibrecommunity) | **Apache-2.0** |
| `bin/qwdtt-*` ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)) | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0** (amurcanov; the LucX grant does not cover it) |
| `bin/mrtt-*` ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)) | **GPL-3.0** |
| `bin/openflux-*` ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)) | **GPL-3.0** |
| `bin/masterdns-*` ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)) | MIT-family (see the repository) |
| `bin/wgobfs-*` ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`) | **GPL-3.0** (external binary) |
| `bin/nginx-*` (Gateway, `ssl_preread`) | **BSD-2-Clause** |
| `bin/mieru-*` (`mita`, [enfein/mieru](https://github.com/enfein/mieru)) | **GPL-3.0** |
| `bin/trusttunnel-*` ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)) | **Apache-2.0** |
| `bin/anytls-*` ([anytls/anytls-go](https://github.com/anytls/anytls-go)) | No explicit license upstream (see LICENSING.md) |
| `bin/aivpn-*` ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)) | **MIT** |
| AmneziaWG kernel module & tools ([amnezia-vpn](https://github.com/amnezia-vpn)) | **GPL-2.0** (module; installed on the host) |
| Stock geo `.dat` (Loyalsoldier / IR / RU / ROSCOM) | Terms of each dataset (see LICENSING.md) |

Tunnel binaries are **child processes** — the panel does not link them statically. The qWDTT GPL applies to that binary and its sources, not to LucX PolyForm code. CSQTT is third-party PolyForm NC: redistribute with their LICENSE; LucX commercial permission does not cover it.

</details>

---

## 🤝 Acknowledgements & credits

LucX-UI is built on many open-source projects and the work of many people. Thank you all.

<details>
<summary><b>Testers & contributors</b></summary>

- **VladufQa**, **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) — AWG `routeThroughXray`), **302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24)), **Aleksandr SacredX**, **alireza0**, the **[3x-ui](https://github.com/MHSanaei/3x-ui)** team ([MHSanaei](https://github.com/MHSanaei) and contributors).

</details>

<details>
<summary><b>Financial support</b> (Boosty, by tier)</summary>

The same list is shown on the Sponsors page in the panel itself (`/panel/sponsors`).

- **Handshake**: **VladufQa**, **пётр смолин** (Pyotr Smolin)
- **Pong**: **Сила Растений** (Sila Rasteniy), **Mr. Zaic**
- **Ping**: **Камслат Глорихо** (Kamslat Glorixo), **Михаил Ляшенко** (Mikhail Lyashenko)
- Subscribers: **Игорь** (Igor), **Aleksandr S.**

</details>

<details>
<summary><b>Upstream PRs we ported</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** — [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules* (geodata browser).

</details>

<details>
<summary><b>Projects & inspiration</b></summary>

| Project | What we use | License |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | Base panel | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) — kernel module & tools | AmneziaWG protocol / AWG3 | GPL-2.0 (module) |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | NaiveProxy protocol / client reference | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | NaiveProxy sidecar binary | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) (fork of [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc)) | olcRTC core | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | WireGuard obfuscation core (STUN/AUTO/NONE) | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) — `src/phobos-obfuscator` | wgobfs engine: obfuscation presets for kernel-WireGuard (`wgo`) and wgosocks (mode=socks5, MEDIA/TLS masking, socks5-users), the `phobos://` format | GPL-3.0 (core), AGPL-3.0 (their panel — not used) |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | MRTT server | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | OpenFlux (l4-exit) server | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | MasterDNSVPN DNS-tunnel server | MIT-family |
| [nginx](https://nginx.org/) | Gateway SNI-mux (`ssl_preread`) | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | qWDTT server | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | CSQTT server | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | CSQTT iOS client | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | mieru `mita` server | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | TrustTunnel endpoint | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | AnyTLS server | No explicit license |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | Caddyfile integration reference | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | Tunnel-sidecar panel concept (qWDTT / olcRTC) | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui), [roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite), [roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | RoscomVPN geo pack + Happ profiles | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat), [chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules), [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | Stock geoip/geosite | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script), [hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | AWG ops inspiration | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) ([tommilevs](https://gitlab.com/tommilevs)) | Entware wrapper — the base of `bin/lucx-keenetic.sh` (Keenetic) | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT), [mimicry generator phenomenonrt.github.io/generatorM](https://phenomenonrt.github.io/generatorM/) | AWG preset for Minecraft Bedrock (RakNet): the `minecraft` cps profiles | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client), [refraction-networking/utls](https://github.com/refraction-networking/utls) | TLS fingerprint references for CPS | — |

</details>

---

## ☕ Support the project

LucX-UI is free for personal use. **Liked it — put a ⭐ on the repository**: it helps others find the project and supports development. Donations are optional but always appreciated:

<details>
<summary><b>Donations</b></summary>

| Method | Details |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty** (subscription) | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty** (one-time) | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney** (RUB, Russia) | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ For developers

<details>
<summary><b>Architecture, build & upstream sync (click to expand)</b></summary>

**Architecture & isolation rule.** All LucX code lives in isolated packages (`internal/awg/`, `internal/lucx/`); changes to upstream 3x-ui files go only inside `// LUCX-HOOK` / `// END LUCX-HOOK` markers, so every upstream release is a near-trivial port. See [AGENTS.md](../../AGENTS.md) — it has the full architecture map, project rules, known issues and debug patterns.

**Build from source** (requires Go 1.27+, Node.js 24+, gcc with CGO for SQLite — fully builds only on Linux; on Windows without gcc the CGO sqlite package fails):

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# pre-push hygiene: bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**Upstream sync procedure** (current base — upstream **v3.12.0**; merge upstream tags/main, not old v3.5→v3.6):

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# resolve block by block (see AGENTS.md rule 8) — never blanket --ours/--theirs
git grep -c "LUCX-HOOK"  # compare marker counts before/after — this is how lost blocks show up
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
