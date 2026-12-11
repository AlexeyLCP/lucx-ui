# 04 — Current state

Extracted from AGENTS.md. This file is project law.
Read when the task depends on a known issue or product constraint.
Changelog: `docs/progress.md`, last 1–2 entries only.

---

## Known Issues

### 1. ~~AWG sidecar bloated vs mtproto (the baseline)~~ — CLOSED

**Resolved (2026-07-13):** refactor by deleting dead code. Files `params.go`, `cps.go`, `config.go`, `templates.go`, `types.go`, `helpers.go` + 5 tests were fully dead — their functions (`GenerateAWGParams`, `GenerateCPS`, `BuildServerConfig`, `RenderPostUp`, etc.) were only called by tests, no live call site used them. Key/obfuscation generation is done in the frontend (`createDefaultAwgInboundSettings`). AWG cut from 19 to 8 files (6 .go + 2 tests) — nearly symmetric with mtproto (9 files). Upstream updates now need ~20 files ported instead of 29.

**Finished (2026-07-18):** slimming toward mtproto parity. `cps/` and `signature/` stay separate. **Do not re-slim:** import, diagnostics, outbound (`awgo-N`), portfwd, vpnuri, kernel/gVisor fallback are live product, not dead mtproto copies. A second Amnezia path (`protocol=amneziawg` / `amneziawgnet`) exists for no-module hosts — do not mix with kernel `protocol=awg` on the same iface name without checking.

### 2. ~~Sidecar not verified in real runtime on a VPS~~ — CLOSED

**Resolved (2026-07-16):** sidecar verified in real runtime on tester VPSes (VladufQa on ruvds-rdu8b, Kirill Rudenko on runode). Kernel routing (without routeThroughXray) works — handshake, ICMP, HTTPS, traffic. routeThroughXray works after PR #13 (needRestart + policy routing + sniffing). Releases v3.5.0-lucx.20–31 tested by testers.

### 3. Dependabot — security updates only

Version updates (weekly PRs for new versions) are disabled — `updates: []` in `.github/dependabot.yml`. This removes noise from minor npm/gomod/github-actions updates that piled up as open PRs (10 were closed before the v3.5.0 migration). Security updates (CVE) stay on via GitHub Settings → Dependabot security updates — Dependabot will auto-open a PR for any found vulnerability. To restore version updates — replace `updates: []` with the full list (template in a comment in the yml).

**⚠️ Gotcha (2026-07-18):** `updates: []` does NOT stop **grouped** version-update PRs if they are enabled in the GitHub UI (Settings → Advanced Security → Dependabot grouped version updates) — that’s a separate toggle that doesn’t read our yml. On 18.07 ten PRs appeared (grpc, antd, vite, storybook, actions/*) — closed, each with comment “version updates disabled”. Dependabot on a closed PR says “won't notify you again about this release, but will on a new version” — so it comes back periodically. **Full disable:** Settings → Advanced Security → turn off Dependabot version updates (+ grouped). Every new version-update PR — close with the same comment; **check the queue before every push (step 11.5)**.

### 4. routeThroughXray — harder than mtproto

AWG routeThroughXray is **fundamentally harder** than mtproto because of the kernel→userspace bridge:

| | mtproto | AWG |
|---|---|---|
| Sidecar type | userspace daemon (mtg) | kernel module (awg-quick) |
| Traffic type | TCP (FakeTLS → MTProto) | IP packets (kernel) |
| Bridge into Xray | SOCKS5 loopback (TCP) | TUN inbound (IP) |
| How traffic reaches Xray | mtg itself dials 127.0.0.1:port | policy routing: `ip rule iif awgN lookup 1000+N` → `default dev tunN` |
| NAT | not needed (mtg → SOCKS → Xray) | not needed (Xray → outbound NATs itself) |
| needRestart | `mtprotoRoutesThroughXray` in AddInbound/DelInbound/UpdateInbound | `awgRoutesThroughXray` — same points (added in PR #13) |
| Route maintenance | not needed (SOCKS port is permanent) | `ensureXrayRouting` in the reconcile loop (10s) — tunN is recreated on every Xray restart. In kernel mode — `ensureNatRules` (same loop): MASQUERADE/FORWARD die on iptables flush |
| Sniffing | SOCKS inbound does it itself | TUN inbound — needs explicit `sniffing: {routeOnly:true}` (without it domain rules don’t work) |

Not to re-add: tun2socks (replaced by TUN inbound), DNS in the server .conf (breaks system DNS), fixed table 100 + gateway 10.254.254.1/30 (break multi-inbound).

**Post-restart window (CLOSED 2026-07-19):** restarting Xray (panel button) killed tunN and the `default dev tunN table 1000+N` route until the next AWG reconcile-cron tick (up to 10s routed clients had no internet; “re-select outbound” just triggered reconcile earlier than cron). Fix: `ensureAwgRouting()` in `RestartXray` right after `p.Start()` — route is restored in sync with the new tunN. Verified on v3.6.0-lucx.48/test2: after `systemctl restart x-ui` at t+8s the route is there, ping 0% loss.

### 5. ~~AWG3 (AmneziaWG 3) — forward-compat field `headerProtectionKey`~~ — CLOSED (lucx.50)

**Resolved (2026-07-31):** AWG3 officially merged upstream and enabled in LucX-UI from lucx.50.
- `amnezia-vpn/amneziawg-linux-kernel-module`: PR #192 “feat: AmneziaWG 3.0” merged to master 30.07.2026T21:54Z, tags **`v3.0.20260730`**/**`v3.0.20260731`**(+ -02…-04). `header_protection.c` exists only from those tags; in `v1.0.20260611`/`v1.0.20260725` it does NOT. ⚠️ the kernel rejects HPK with `-EINVAL` if any of S1–S4 < 12.
- ⚠️ **Module version numbers do NOT reflect protocol version (lucx.58):** upstream stamps `PACKAGE_VERSION="1.0.0"` (src/dkms.conf) and `WIREGUARD_VERSION=1.0.0` (src/Makefile) in **every** release — a module built from a v3 tag reports the same “1.0.0” via modinfo/dkms as a v1 module. The only reliable AWG3 signal is a functional probe: symbol `awg_header_protection_set_key` in `/proc/kallsyms` (kernel) + `awg version` ≥ v3 (tools). See Pattern 1j.
- `amnezia-vpn/amneziawg-tools`: PR #60 merged 30.07.2026, tag **`v3.0.20260730`**. `HeaderProtectionKey` is parsed in `.conf` (`config.c`, `parse_key`); `awg version` prints `amneziawg-tools v3.0.20260730 - https://amnezia.org` (fallback from src/version.h when git-describe didn’t run).
- ⚠️ Building module v3.0 failed on kernels < 6.7 (`nla_put_uint`) — fix is already in master, so a current master build works on older kernels too; auto kernel upgrade in `bin/install-awg-module.sh` (lucx.58) solves it systemically.

**What lucx.50 did:**
1. `generateObfuscation` (`controller/awg.go`) again returns `headerProtectionKey` — but **only when `awgVersion == "3"`** in the request. For v1.5/v2 the field is absent from the response (not `""`), so `regenerateObfuscation` (`Object.entries(obf).forEach(setValue)`) won’t overwrite the operator’s manual value.
2. Renderers `renderServerConf` (`manager.go`), `renderClientConf` (`client_conf.go`), `inboundAwgHints` (`inbound.go`) write HPK **only when `awgVersion == "3"` AND the key is non-empty**. For v1/v2 the line is omitted — old kernels keep working.
3. Generator `GenerateAWGParams` (`cps/params.go`) now **guarantees S1–S4 ≥ 12** (`MinSForHPK = 12`, `enforceSMin`) for all profiles — config is valid for AWG3 whether or not HPK is set. `GenerateHeaderProtectionKey()` + `AWGParams.WithHeaderProtectionKey()` generate the key (crypto/rand, 32 bytes, base64).
4. New field `awgVersion` (`"1.5"`/`"2"`/`"3"`) across the pipeline — on the inbound (server ceiling) and in client export (≤ ceiling, runtime selector in `ClientQrModal`/`ClientInfoModal`).
5. Migration renamed: `pruneAwgHeaderProtectionKey` → `migrateAwgVersion` (`migrate_awg_hpk.go`). Now backfills `awgVersion:"2"` on pre-lucx.50 inbounds/outbounds AND clears non-empty HPK from anything that isn’t v3 (fix for lucx.47 regression victims + guard against a future version bump).

**Lesson (still holds):** “Regenerate obfuscation” silently writes into the form everything the backend returned. Any field unsupported by the current kernel → reconcile crash. Solution — version-gate emission, not full silence: the field is returned/written only when the version explicitly supports it.

### 6. geo files overwritten on panel update — upstream behavior, we do NOT fix (decision 2026-08-09)

**Essence:** if geo is in the tarball, `update.sh` unpacks over the top → stock names reset. Symptom (Aleksandr SacredX, lucx.88): custom geosite groups vanished after web update → Xray won’t start. **Decision:** leave unpack-overwrite alone (parity with upstream). Advice: keep custom groups in a **separate filename**. lucx.198: fetch runs **before** first start so a fresh install is not missing geo. lucx.230: install/update **skip** a stock `.dat` that already exists (missing → fetch). Fresh geo: Xray `geodata.assets` cron + panel Geofiles / `x-ui update-geofiles`. Geo is not packed in the GitHub panel tarball; Yandex ships `x-ui-geo.tar.gz`.

**Stock since lucx.99 (10 files, lucx.305):** `geoip/geosite.dat` (Loyalsoldier), `_IR` (chocolate4u), `_RU` (runetfreedom), **`_ROSCOM`** (hydraponique/roscomvpn-{geoip,geosite} — RKN geoblock / category-ru / category-ads / youtube/telegram/steam), **`_GA`** (Ground-Zerro/Geo-Aggregator — RU blocklist aggregate, 19 categories incl. youtube/telegram/steam + `itDog-russia-inside`; category index `db/catalog.json`). ROSCOM/`_GA` are separate names, don't overwrite others' customs. Update: panel Version → Geofiles / `x-ui` menu → RoscomVPN / Geo-Aggregator / `update-all-geofiles`. In routing: `ext:geosite_ROSCOM.dat:category-geoblock-ru`, `ext:geosite_GA.dat:<tag>` etc. (ROSCOM presets in `constants.ts`; `constants.ts` has no GA presets). Geodata browser picks up any `*.dat` in `bin/`.

**GA quirks (no-release upstream, lucx.305):** Geo-Aggregator has no GitHub releases — the `.dat` files are raw main-branch URLs (`raw.githubusercontent.com/.../main/geodat/`). `geofileEntry.URL` marks such sources in `geofileAllowlist`: no tag pinning, no `.sha256sum` (GA publishes none) — direct download, unchanged bytes skip the install/restart via a content-hash compare (raw serves no `Last-Modified`, so 304 never happens). Trust rests on TLS, exactly like Xray's own `geodata.assets` fetches. Seeding (`ApplyGeodata`) only fills panels still on the vanilla Loyalsoldier pair — existing LucX panels get the `_GA` files via the panel's "use standard sources" button or the next cron/manual update.

**lucx.306 — missing geodata asset must not keep the core down ( Игорь's GA restart loop):** the Xray core validates `geodata.assets[].file` presence at config build and exits on the first missing one; a failed stock fetch (GA geoip is 35 MB, raw.githubusercontent may be unreachable) put the panel in a restart loop with every client offline. Root fix: `GetXrayConfig` runs `lucx.SanitizeGeodataAssets` — the config the core receives only carries assets whose file exists in `bin/`; the saved template (operator's GeodataSection) keeps the entry, and the file's appearance (install fetch, panel Geofiles button, `x-ui` menu) brings it back on the next build. install.sh geo fetch `--max-time` raised 180→600 s for the bigger files. Seeding into the template stays as it is — the sanitize is the safety net, not a rollback of the stock list.

**Important for diagnosing “/awg/ doesn’t work”:** sub endpoints (`/sub/`, `/json/`, `/clash/`, `/awg/`) listen on the sub service on a **separate port** (default 2096), not the panel port — reverse proxy must forward them to the sub port.

### 7. systemd sandbox denies `open(/dev/net/tun)` → Xray TUN inbounds die `operation not permitted` (found 2026-10-28, fix pending in units)

**Symptom (ŹȺҚ™, 28.10.2026, after updating to lucx.329):** Xray restart loop, `exit status 255` / `app/proxyman/inbound: failed to start proxy > operation not permitted` every 2 s, ALL inbounds down. Rollback / xray core swap / install.sh re-run / reboot do NOT help (the hardened unit stays).

**Root cause (reproduced on the host without the panel):** xray 26.10.21 TUN inbounds (routed AWG/qWDTT bridges, `injectAwgEgress`/`injectQwdttEgress` — this host: two kernel-AWG inbounds, ports 443+27373, both `routeThroughXray`) open `/dev/net/tun` at inbound start. The shipped hardened units (`x-ui.service.{debian,rhel,arch}`, b42a1c0b 05.10.2026) under **systemd 249 (Ubuntu 22.04)** deny that open with EPERM — the interplay is `RestrictAddressFamilies="AF_INET AF_INET6 AF_UNIX AF_NETLINK"` × `ProtectClock=yes` (each alone is fine; strace shows `openat("/dev/net/tun", O_RDWR) = EPERM`; `SystemCallFilter=@system-service` also coexists fine and `DevicePolicy=closed` alone reproduces it — a restrictive DEVICE policy is the mechanism, ProtectClock tightens it on 249). Hosts with other systemd releases / older cores are unaffected — explains why it hit one box.

**Healing for an already-hit host (no panel change needed; survives install/update):**
```
mkdir -p /etc/systemd/system/x-ui.service.d
printf '[Service]\nDeviceAllow=/dev/net/tun\n' > /etc/systemd/system/x-ui.service.d/20-lucx-device.conf
systemctl daemon-reload && systemctl restart x-ui
```
Verified live: with the drop-in, the FULL unit replica (all hardening + `SystemCallFilter=@system-service`) starts xray and tun1/tun2 come up; sourcecraft/install generators never touch `20-*` files. Applied on this host 18:42 (xray running, tun1/tun2 created).

**Release fix:** `DeviceAllow=/dev/net/tun` is included in the three shipped units. Existing affected hosts need the drop-in above; include it in release notes (RU+EN). The seccomp whitelist remains unchanged.

**Diagnostic check (added after the diagnosis):** the AWG diagnostics modal's xray-tun chain runs a `tun device` line first (`tunSandboxDeviceCheck`, `internal/awg/diagnostics.go`) — it opens `/dev/net/tun` through the prober (`sh -c "exec 3<>/dev/net/tun"`, fd lives only for the shell's lifetime) under the panel's own unit, so it sees the same sandbox as the Xray child and fails with the heal path in the detail when the host is affected.

**Not this:** `bind: address already in use` on the metrics/api/tun listeners when testing the config out of band while the live xray holds them (rename ports/devices in the test copy); tproxy-mode AWG inbounds (dokodemo EPERM on containers) — same message, different inbound; that mode is opt-in and this host does not use it.

### 8. Sidecar SIGTERM grace = 5 s — do NOT "fix" it to 15 s (decision 2026-11-13)

The panel gives every tunnel sidecar 5 s to exit after SIGTERM
(`gracefulStopTimeout`, `internal/lucx/tunnel/process.go`), then kills the
process group. mtproto.zig asks for 15 s to drain its active sessions, so a
panel restart/update cuts those connections (reported in issue #201).

**Decision: leave it at 5 s.** The grace period is shared by all cores; making
it per-core (or 15 s for everyone) trades panel-restart latency for a drain
window that only one core asks for. Not worth the extra machinery — the
cut sessions reconnect on their own.

**Do not** raise the timeout, add a per-core knob, or "fix" this in a future
issue. If a future release really needs it, it is a deliberate change, not a
bug fix.

### 9. AnyTLS revocation: what is left after lucx.400 / lucx.401

- **Closed in lucx.400:** the subscription handed the shared password to a
  switched-off client (Pattern 1bg).
- **Closed in lucx.401:** node-hosted inbounds were seedless, so every link
  for them carried the shared password. `ReconcileNode` now pushes a fresh
  `authSeed` and keeps it only after the node took it; the node advertises
  `anytls-users` in `X-3x-Node-Caps` only when its binary takes `-users-file`
  and its build writes both derivations to the users file. An older node or a
  node without the overlay binary stays on the shared password by design.
- **Still open:**
  - a link with the **shared password** that a device cached before
    lucx.342, or before the node was seeded, keeps working — it is the
    inbound's own password. Rotate it on the inbound to kill those
    (Pattern 1bf);
  - **single-credential tunnels** (olcRTC, qWDTT, CSQTT, tproxy, OpenFlux)
    have one password per inbound: a switched-off client keeps a cached link
    until the profile is refreshed, and nothing can revoke it earlier.
- **Not in scope (by code reading, not verified on a stand):** naive / mieru /
  TrustTunnel inbounds adopted from a node look seedless too — the push-path
  mint lost in the v3.6.0 merge was restored for AnyTLS only. The master's
  links for them would derive from master-side inputs the node never serves.

---

