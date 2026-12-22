# 07 — Debug tunnels

Extracted from AGENTS.md. This file is project law.

---

### Pattern 1bh: a node-hosted AnyTLS inbound hands every client the shared password — FIXED (lucx.401)

- **Symptom:** on the master, every `anytls://` link for an AnyTLS inbound that lives on a node carries the inbound's own (shared) password, so switching a client off, deleting him or letting him expire cuts him off only when his app refreshes the subscription. A local AnyTLS inbound on the same panel is fine (long derived passwords).
- **Cause:** `settings.authSeed` was never written for AnyTLS — `ensureNodeAuthSeed` covers naive / mieru / TrustTunnel, and an inbound adopted from the node gets no seed at all — so `anytlsTakesUserPasswords` answered false and `genAnytlsLink` served the shared password (the lucx.375 fallback).
- **Fix (lucx.401):** the traffic-sync job marks a node dirty while it holds a seedless AnyTLS inbound and advertises the `anytls-users` cap; `ReconcileNode` then pushes the inbound with a fresh `authSeed` and keeps it only after the node took the push. The node advertises `anytls-users` in `X-3x-Node-Caps` only when its AnyTLS binary takes `-users-file`; its users file then carries the seed-derived line and its own seedless one, so links issued earlier by either panel keep working.
- **Check:**
  1. Central row: `select settings from inbounds where protocol='anytls' and node_id is not null;` — a seeded row has `"authSeed"`.
  2. Node log / users file: `bin/tunnel/anytls-<id>-data/users` on the node lists each enabled client twice.
  3. A master link for that inbound now carries a long derived password, not `settings.password`.
- **No seed after a reconcile:**
  - the node is on lucx.400 or older, or its AnyTLS binary lacks `-users-file` (no `anytls-users` cap) — by design, the shared password stays;
  - the node refused the push — the master's log carries `reconcile inbound "<tag>": …`; the subscription stays on the shared password until a push lands.
- **Seeded, then the node lost the cap** (its AnyTLS binary was replaced by one without `-users-file`, or it was rolled back below lucx.401): the master keeps the seed and keeps serving per-user links for that inbound, which such a node no longer serves. Not self-healing by design — a stripped push would be undone by the node's own `PreserveAuthSeed` and the two panels would flap. Restore the overlay binary, or clear the key on that one row (`json_remove(settings,'$.authSeed')`) and let the next reconcile push it.
- **Expected once per node inbound:** the AnyTLS sidecar restarts when the seed lands (its users file changes), and the master's subscription switches that inbound's links to per-user passwords on the next fetch.
- **Lesson:** a credential the server never revokes must not be the fallback for "this panel cannot derive this client's password". Derive on both sides from a shared seed — but only after the far end confirmed it can serve it, or the fallback turns into dead links.

---

### Pattern 1bg: a switched-off client is back on AnyTLS after a subscription refresh — FIXED (lucx.400)

- **Symptom (Андрей, 10.12.2026, lucx.399):** a client expired, the toggle switched off, yet after re-adding his subscription to Prizrak-Box "almost every connection still works" — AnyTLS included, after the lucx.342 / lucx.366 / lucx.369 fixes.
- **Cause:** the subscription served the SHARED inbound password to a client the server had switched off. `genAnytlsLink` kept `cfg.Password` whenever `anytlsClientPassword` returned `""`, and `""` also means "client disabled or detached". The earlier fixes removed the per-user password on the server; that held only until the client's next subscription refresh (auto-update interval, or re-adding the sub), which replaced the dead per-user link with a fresh shared-password one. The IP-limit freeze went through the same path.
- **Fix (lucx.400):** `genAnytlsLink` returns no link for a named client that is disabled or not attached — the guard naive / mieru / TrustTunnel / wgosocks already had.
- **Check:** fetch the switched-off client's subscription. It must carry no `anytls://` line. A line with the inbound's own password (`anytls://<settings.password>@…`) is this bug; one with a long derived password is a users-file problem (Pattern 1bf).
- **Not this:**
  - a client on a node-hosted AnyTLS inbound whose link was issued before the switch-off: before lucx.401 those inbounds were seedless, the link carried the shared password and kept working until the profile was refreshed (Pattern 1bh);
  - a profile cached from before lucx.342 (shared password by design — rotate the inbound password, Pattern 1bf);
  - single-credential tunnels (olcRTC, qWDTT, CSQTT, tproxy, OpenFlux): nothing per client to revoke.
- **Lesson:** a credential the server never revokes must not be the fallback for "this client has no credential of his own" — an empty result is exactly what a switched-off client produces. Test revocation with a subscription refresh, not only with the link the client already had.

---

### Pattern 1bf: a deleted client keeps full AnyTLS access — FIXED (lucx.366)

- **Symptom (Андрей / Сила Растений, Boosty, 18.11.2026, lucx.360):** deleting a client from the panel kills his VLESS connections (timeouts, as expected) but every AnyTLS connection of the same user stays alive and working through Prizrak Box.
- **Cause (two layers):**
  1. AnyTLS multiplexes every tunneled stream over ONE long-lived authenticated TLS connection. The users-file reload (lucx.342) correctly removed the deleted client's derived password line and rejected NEW handshakes — but just swapped the password table: already authenticated sessions were never touched, so the client kept pumping traffic through the established session indefinitely.
  2. The shared inbound password stays valid forever by design («older links keep working», Rule 0). Links issued before lucx.342 — or hand-issued `anytls://` links — carry the shared password, so client deletion revokes nothing for them. And rotating the shared password on a non-routed inbound did not reach the running process at all: the new password rides `-password-file`, whose content is invisible to the fingerprint → no restart, old shared password stayed live until the next panel restart.
- **Fix (lucx.366):** (a) the overlay tracks every authenticated connection by password hash (`registerLiveSession` in `anytls-server-users.go.overlay`, registration in `anytls-server-inbound_tcp.go.overlay` right after auth); a users-file reload closes every session whose hash the new table dropped (`dropRevokedSessions`, log line `users-file reload: closed N connection(s) of removed users`) — deletion/disabling a client now also kills its live sidecar session within the reconcile tick (10 s) + file watch (2 s), matching the VLESS behavior. Overlay unit tests ride `anytls-server-users_test.go.overlay` and run in both build scripts (`pack-sidecars.sh`, `sourcecraft-release.sh`); (b) the panel feeds a hash of the shared password into `FingerprintExtra` (`AnytlsInstanceFromInbound`) so a rotation restarts the non-routed process too (the routed `-p` was already in Args).
- **Healing without update:** on the AnyTLS inbound change the password and save, then `x-ui restart`. The restart drops every live sidecar session; on a routed inbound the rotation also applies from the save alone (`-p` rides the fingerprint), on a non-routed one the old build only reads the new password file at process start — hence the restart. The new shared password makes old shared-password links fail; per-user links (lucx.342+) are HMAC-derived and survive the swap. Deleted-client configs then die on the next handshake.
- **Not this:** deleted client still working for the first ~12 s after deletion (reconcile tick + file watch — normal); a client that reconnects AFTER deletion with a per-user password and gets the fallback site (that is `-fallback` doing its job on a failed login); «anytls stays up» for clients that are still in the client list.
- **Lesson:** revoking a credential in a table is not revoking the sessions that credential authenticated — any sidecar with long-lived multiplexed sessions needs a kill-on-reload path, exactly what VLESS gets for free from Xray's config restart.

- **Follow-up (lucx.369) — revocation only worked on the master:** Андрей updated every server to 368; the deleted client stopped working via HH1 (master) but kept riding AnyTLS on the servers that were LucX nodes. Cause: sub links for node-hosted anytls inbounds were hardcoded to the shared password (`inbound.NodeID != nil` → «the panel can't check the node's binary»), and the shared password is never revoked. Fix: `SubService.anytlsTakesUserPasswords` — local = binary probe, node = gate on the learned `panelVersion` (`>= lucx.342`, the users-file release; `parseLucxRelease` parses "…-lucx.N"). The node's users file already holds per-user lines (authSeed sync), so deletion now revokes node clients the same as master ones. Cached old shared links stay valid (Rule 0) — rotate the inbound password to kill those.

---

### Pattern 1be: aivpn server runs, clients added, QR button dead — FIXED (lucx.357)

- **Symptom (Hastelo, 10.11.2026):** after the masks fix (Pattern 1bd) the server is up and clients add, but the `QR code` button in the inbound client table is disabled — no `aivpn://` key in any row; the reprint path logs "connection key not present in client payload".
- **Cause:** the pinned v1.2.0 (`InitialV2`) management API returns the PSK-stripped `ClientView` for list / single-GET / add — `id, name, vpn_ip, enabled, stats…`, **no** `connection_key`. The minted key lives behind `GET /api/v1/clients/:id/connection-key` → `{"connection_key": "aivpn://<b64urljson>"}` (`mgmt_service/client_ops.rs::connection_key` — `{s,k,p,i,n` + `sk`/`mop` parity fields). The panel read only the client payload.
- **Fix (lucx.357):** `AivpnAPI.ClientKey` calls the endpoint first, legacypayload scan stays the fallback; panel relays `GET /panel/api/tunnel/aivpn/clientKey?inboundId=…&clientId=…` (`AivpnService.Key`); the inbound-form QR button fetches on click and opens the modal — no pre-gating on `row.key` (list rows stay key-less forever in v1.2.0).
- **Healing without update:** none in the panel — grab the key by hand: `curl -so /dev/null --unix-socket /usr/local/x-ui/bin/tunnel/aivpn-data/mgmt.sock http://aivpn/api/v1/clients/<id>/connection-key | head -c400` (jq `.connection_key`).
- **Not this:** a key fetch that fails with `public_endpoint_not_configured` — server.json has no `server_ip` and the core has no public endpoint to stamp into the key; set the inbound's "Public host" field. A modal that opens but shows "qrTooLarge" — keys are ~400-600 chars, inside the 2953 limit; that would mean a corrupted upstream response.
- **Lesson:** a breaking core release that "strips secrets from views" moves the print path to a dedicated endpoint — audit every panel consumer of that view after a pin bump, not just the wire format (same lesson as the OLC2 bump, Pattern 1o).

---

### Pattern 1bd: aivpn `No masks found in /var/lib/aivpn/masks`, exit 1 loop — FIXED (lucx.356)

- **Symptom (live log, 10.11.2026):** `tunnel: aivpn | ERROR aivpn_server::bootstrap: Failed to create server: Session error: No masks found in "/var/lib/aivpn/masks" — place mask JSON files there before starting the server`; the sidecar warns first (`server will not accept connections until masks are recorded`) then exits 1 on every reconcile tick.
- **Cause:** aivpn-server (pinned v1.2.0) refuses to boot without at least one `MaskProfile` JSON in its `mask_dir` (default `/var/lib/aivpn/masks`; also `--mask-dir` / `AIVPN_MASK_DIR`). The masks are the anti-DPI traffic-shaping profiles (QUIC, WebRTC, VK, WhatsApp…); the server signs, rotates and hands them to clients itself — clients never need their own. Upstream's `install-server.sh` copies `assets/masks/` or downloads `masks.tar.gz` from the release; LucX packed the *binary* but never shipped the *masks*.
- **Fix (lucx.356):** upstream masks vendored at `third_party/sidecars/masks/*.json` (from the pinned v1.2.0 release's `masks.tar.gz`); every panel tarball packs them at `bin/tunnel/aivpn-masks/` (`bin/pack-sidecars.sh` + `bin/sourcecraft-release.sh` + `DockerInit.sh`). The panel renders `mask_dir` → `bin/tunnel/aivpn-masks` in `server.json`; with no mask present `AivpnInstanceFromInbound` gates the instance DOWN with a warning (no crash-loop; re-enables on the next tick once masks appear).
- **Healing an already-hit host without update:** `mkdir -p /var/lib/aivpn/masks && curl -L <pinned-release>/masks.tar.gz | tar zx -C /var/lib/aivpn/masks` then wait one tick. With the update: nothing — the tarball carries the masks and the instance comes up on its own.
- **Not this:** `bind: address already in use` on the UDP port (port busy, different line); "Registered clients: 0" before the warn is normal for a fresh core.
- **Lesson:** a sidecar pin bump that requires bundled data files is a release-packing change, not "the operator should mkdir" (same lesson as Pattern 1aa). Refresh rule: bumping the aivpn pin → overwrite `third_party/sidecars/masks/` with the new release's `masks.tar.gz`.

---

### Pattern 1bc: routed anytls connects but the tunnel dies mid-TLS (curl rc=35) — FIXED (lucx.303)

- **Symptom (VladufQa, 16.10.2026, lucx.302):** clients connect "без xray", dead "с xray". End-to-end curl through the chain gave `SSL_CONNECT_ERROR` (35) instantly, TCP reached xray (the hidden socks on 40349 was up and listening, the bridge relay was alive).
- **Cause:** the tproxy pattern's bridge (`serveTproxySocksBridge` on 23990) dials the hidden socks with **noauth** (`proxy.SOCKS5(..., nil, ...)`), while `injectAnytlsEgress` generated the hidden inbound with `auth: "password"` (a lucx.190 inherited flag) — the socks rejected every bridge handshake and the forwarded stream died silently. Plus the sandbox boundary set had **no CAP_KILL**: a root panel could not stop/signal a sidecar running under the bridge uid (`stop before restart failed: operation not permitted`, then `start: already running` each tick, config changes never applied until a full service restart).
- **Fix (lucx.303):** (a) anytls hidden socks is generated noauth — the bridge is its only dialer (naive keeps auth: its dialer passes credentials); the inject test pins the noauth settings; (b) `CAP_KILL` in the `CapabilityBoundingSet` of the three unit files and both drop-in generators, so the panel can stop/signals/sweep foreign-uid sidecars.
- **Diagnosing a mid-chain death:** `runuser -u lucx-mtproxy -- curl -sm8 https://api.ipify.org` — rc=35 (TLS died) = the socks/handshake layer; a timeout = the outbound chain; an empty reply = the bridge/handshake. Compare with the same curl as root (direct egress).
- **Healing without update:** none for the auth mismatch (the hidden socks needs regeneration) — wait for the update; the CAP_KILL part heals on panel update alone.
- **Not this:** `bind: address already in use` right after a panel update — the old (foreign-uid) sidecar survived the panel restart in the same second; systemd clears the whole cgroup on service restart, so that loop is one-shot.
- **Lesson:** two components that share a private listener must agree on the listener's authentication mode — audit both sides of every loopback bridge, not just the firewall rule.

### Pattern 1bb: two routed anytls inbounds refuse the whole Xray config ("both bind") — FIXED (lucx.302)

- **Symptom (VladufQa, 16.10.2026, after lucx.301):** `xray config refused: inbounds "in-8444-tcp" and "in-8443-tcp" both bind 127.0.0.1:32779 (tcp)` on every restart — the whole Xray down, every protocol offline; the second anytls crashes `exit status 1` each tick.
- **Cause:** `mtproto.FreeLocalPort()` returns freshly freed ephemeral ports; two sidecars saved back to back often get THE SAME egress port, and no normalizer excluded the already-taken ones. `injectSocksEgress` guarded tags only (the tproxy injector had the port check; the shared one did not) → two hidden socks inbounds on one bind → Xray refuses the entire config. The `exit status 1` crash is usually the sidecar's own bind/log error on that box — read the `anytls-N |` log line.
- **Fix (lucx.302):** (a) `injectSocksEgress` skips the second hidden socks with a warn when the bind is taken — Xray always boots; (b) both normalizers (`normalizeSidecarXrayPort` + `normalizeMtprotoXrayPort`) exclude other sidecars' `routeXrayPort` and re-allocate a stored collision (backend plumbing — Rule 0 untouched); (c) the uid-bridge dial target is the lowest-id routed anytls, deterministic.
- **Healing without update:** disable «Route through Xray» on one of the two anytls inbounds — Xray comes back. With the update: re-save both; the ports diverge and both stay routed (one shared bridge).
- **Not this:** `anytls process exited: exit status 1` with a single routed anytls — that is the sidecar's own startup fatal (bind busy by a foreign listener, cert load) — read its log line, not the Xray refactor.
- **Lesson:** allocation functions that probe-and-release ephemeral ports must exclude the pool of ports the same program hands out elsewhere; probe-free allocations collide the second time they run in a row.

### Pattern 1ba: anytls "Route through Xray" silently does nothing — FIXED (lucx.301)

- **Symptom (VladufQa, 16.10.2026):** anytls inbound has `routeThroughXray: true` + `routeXrayPort`, the process runs, TLS through the nginx SNI-front works, but egress never goes via Xray — it exits directly from the host IP. No error anywhere.
- **Cause:** the shared bridge REDIRECT matches `--uid-owner lucx-mtproxy` (999), while the anytls child runs with the panel's own (root) credentials — the rule never matches any of its egress. Broken since the feature shipped (lucx.273); invisible while direct egress still works for the client's purpose.
- **Healing an already-hit host on the old unit (no CAP_CHOWN):** the panel warns once and keeps running as root — direct egress. Update the panel (or re-run update.sh) so the unit/drop-in gains CAP_CHOWN, then wait a reconcile tick or save the inbound.
- **Fix (lucx.301):** routed anytls runs under the bridge uid: `Instance.RunUid` (fingerprint member) + `Proc.SetRunUid` + `syscall.Credential`; cert/key are passed as `anytls-N-cert.pem/-key.pem` ExtraFiles copies the panel chowns (CAP_CHOWN in the bounding set); the password goes on the argv instead of the file the uid could not read. Remove stops the copies. Fallback chain: no bridge user or chown failure → root + direct egress + warn-once (no per-tick flood — the lucx.300 lesson).
- **Not this:** qWDTT routeThroughXray (a kernel-TUN policy route, different mechanism and it works); `routeXrayPort` listener missing → check Xray regenerated with the hidden socks inbound.
- **Lesson:** a uid-scoped firewall bridge only works if the routed process actually runs under that uid — audit the process credentials together with the rule, not just the rule.

### Pattern 1az: reconcile floods `chmod ... operation not permitted` on every tick — FIXED (lucx.300)


- **Symptom (Chingiz, 15.10.2026):** every ~10 s the panel log warns `tunnel: reconcile cover-2: tunnel: make bin/caddy-naive-linux-amd64 executable: chmod bin/caddy-naive-linux-amd64: operation not permitted`; the cover/naive sidecar never starts. Reinstalling over the top once stopped the flood.
- **Cause:** two defects stacked. (1) The GitHub release tarball is packed by Actions as user `runner`, so `tar zxvf x-ui-linux-*.tar.gz` as root keeps GNU `--same-owner` and every `bin/*` lands owned by the foreign runner uid — `install.sh` never normalized it (update.sh did: its "Changing owner" `chown -R root:root ${xui_folder}`, which is exactly why a reinstall healed the host). (2) lucx.293 narrowed the unit bounding set to `DAC_OVERRIDE NET_ADMIN NET_BIND_SERVICE NET_RAW SETUID SETGID` — no `CAP_FOWNER` — and chmod(2) needs owner-match or CAP_FOWNER specifically; CAP_DAC_OVERRIDE does not cover mode changes. `Manager.start` chmod'ed the binary unconditionally before every start, treated EPERM as fatal, and the 10 s tunnel_job cron retried forever: flood + sidecar down.
- **Fix (lucx.300):** (a) `Manager.start` chmods only when the binary has no exec bit at all (`Perm()&0o111`); an already-executable foreign-owned binary starts without any chmod (test `TestEnsureExecutable`); (b) `install.sh` chowns the extracted tree root (`chown -R root:root .` after the bin restore, before first start). update.sh already had the equivalent, so updates self-heal.
- **Healing an already-hit host without update:** `chown root:root /usr/local/x-ui/bin/*` — or just update: with (a) the already-executable binaries start once the new panel is live, no chown needed.
- **Not this:** chmod on files the panel itself created (owner = panel uid — fine); `chattr +i`/append-only binaries, which EPERM even full-cap root — check `lsattr`. A foreign :80 owner or a missing binary produce different messages.
- **Lesson:** the sandbox subtracts capabilities the panel still uses transitively. Any runtime chmod must be skippable, and anything the shell extracts must be root-owned before the sandboxed unit touches it — ownership is part of the install contract now.

### Pattern 1ay: acme.sh `tcp port 80 is already used` with Cover on — FIXED (lucx.298)

- **Symptom:** `x-ui` SSL issue or acme.sh cron renew fails with `tcp port 80 is already used by caddy-naive-lin`, or a cert issued before Cover was enabled stops renewing.
- **Cause:** the LucX Caddy owns :80, and acme.sh standalone wanted :80 itself.
- **Fix:** acme.sh listens on `127.0.0.1:<port>` (`/etc/x-ui/acme-http-port`, default 29380). Caddy :80 relays `/.well-known/acme-challenge/*` there. With :80 free, the `bin/lucx-acme.sh` pre-hook runs a temporary socat :80 -> port, and the post-hook stops it.
- **Check:** `bash /usr/local/x-ui/bin/lucx-acme.sh port`; `grep -E 'HTTPPort|LocalAddress|PreHook|PostHook' ~/.acme.sh/<domain>*/<domain>.conf`; `grep -A1 acme-challenge /usr/local/x-ui/bin/tunnel/*.caddyfile`; `curl -i http://<domain>/.well-known/acme-challenge/x` gives 502 while Cover is up (relay alive, acme.sh idle), not 301.
- **Not this:** a foreign :80 owner (nginx/apache) — the prompt and pre-hook name it and stop. Masking on: nothing listens on :80, so check UFW for TCP 80.
- Renumbered from 1aw in PR #134: main already had 1aw (lucx.296). Since lucx.298 the dashboard shows the module version (`/sys/module/amneziawg/version`), not the marker SHA — see progress lucx.298.

### Pattern 1ax: masking on but `ufw status` shows every port allow — FIXED (lucx.297)

- **Symptom (Malderin, 14.10.2026, lucx.295):** after applying masking (hide panel), `ufw status` lists all inbound ports and the panel port as ALLOW; Revert→Apply does not change it.
- **Cause:** the UFW allow/close lists were built from "selected" rows only. Inbound protocols hidden **inside the site** (`req.Inside`) and **hideNaive** rows are not in `selected`, so their public ports stayed (and were re-added by) GatewayUFWAllow, and GatewayUFWClose skipped them. Deterministic, so re-apply reproduces it. The delete syntax `ufw --force delete allow <port>/<proto>` is valid — canonical ufw 0.36.2 strips `--force` before command parsing (checked upstream parser source).
- **Fix:** GatewayUFWAllow/GatewayUFWClose take a `moved` set (selected maskables + inside + hideNaive), mirror of the snapshot loop's move condition in GatewayApply. Hidden panel/sub close rules now include the `/udp` half. lucx.299: ApplyUFW also sweeps `ufw show added` and deletes every remaining incoming-allow rule whose target port is closed — a manual bare `ufw allow <port>` is one proto-less entry (the `port/tcp`+`port/udp` deletes report it non-existent), full-syntax rules (`from … to any port X`) never match simple deletes. Ranges (`p1:p2`), outbound rules, app profiles stay.
- **Correct end state:** SSH (+custom sshd port), 80, 443 (the mask facade), panel/sub only when not hidden, and ports of inbounds NOT masked. 443 stays open by design when the gateway itself is the facade.
- **If something still leaks:** `ufw show added` prints exact rules; since lucx.299 single-port rules in any syntax are swept on Apply. Left alone: port ranges containing the port, and foreign firewalls (firewalld/shorewall).
- **Healing:** update, restart, revert then apply masking again.

### Pattern 1aw: sidecar traffic counted twice when routeThroughXray is on — FIXED (lucx.296)

- **Symptom:** panel inbound totals grow far faster than real usage (2 TB class over time) on tunnel-sidecar inbounds. AWG itself is NOT affected — `awg_job.go` already skips the kernel rollup for routed inbounds (Xray meters the TUN with the same tag).
- **Cause:** `collectAnytlsTraffic` / `collectOlcrtcTraffic` / `collectQwdttTraffic` / `collectTproxyTraffic` committed inbound rollups for routed inbounds too. The Xray bridge injected by `injectSocksEgress` / `injectQwdttEgress` carries the same tag, so every bridged byte was added twice. qWDTT defaults `routeThroughXray: true` (qwdtt.go DefaultQwdttConfig), so it doubled out of the box.
- **Fix:** routedTags guard in all four collectors; `commitSidecarScrape` takes a routedTags map, mirroring the naive/mieru pattern. Per-client rows (TrustTunnelSoleClient) are kept: the bridge cannot attribute to users.
- **Known limit:** non-routed olcrtc/tproxy still meter from `/proc/<pid>/io` (rchar/wchar — every read+write syscall, ~2x network bytes + log I/O). See the shortcut comment in sidecar_stats.go.
- **Distinguishing a counting bug from a real loop:** compare the panel with `awg show <iface> transfer` (kernel truth), then with `/proc/net/dev` / vnstat deltas: panel ≫ NIC = accounting bug; NIC ≈ panel on an idle tunnel = real loop (check `ip -s link show awgN` twice, 60 s apart).

### Pattern 1av: mtproxy `Operation not permitted` / masking locks the panel out — FIXED (lucx.293)

- **Symptom (Malderin, 14.10.2026):** after the v3.10 update, `tunnel: mtproxy-N process exited: exit status 1`, then `change_user_group: failed to clear supplementary groups list: Operation not permitted`, `fatal: cannot change user to lucx-mtproxy`, and `mtfront_pre_init: Assertion parent_pid == real_parent_pid failed`. WEB proxy and MTProto on that inbound stay down. Separately, disabling masking with UFW on makes the panel unreachable until `ufw disable` from SSH. After UFW is turned back on, `ufw status` still shows every inbound port and the panel port as ALLOW while the masking page says hide is on.
- **Cause:** `CapabilityBoundingSet` had no `CAP_SETUID`/`CAP_SETGID`, so the engine's `setgroups()` got EPERM and the parent exited; the worker's `getppid()` was no longer the parent. `ProtectSystem=full` left `/etc/ufw` read-only, so panel `ufw` writes failed. Revert did nothing when UFW was already active, and Apply never deleted old allow rules.
- **Fix:** bounding set gains `CAP_SETUID` `CAP_SETGID`. `/etc/ufw` is writable. Apply deletes hidden-port allows. Revert re-allows panel, sub, and moved ports when UFW stays on.
- **Healing:** update and restart. Re-apply masking if the firewall list should match the page. SSH in and `ufw allow <panel-port>/tcp` if a host is locked out before the update.
- **Not this:** `database is locked` on the client-ip / traffic jobs. That is SQLite busy past the 10s timeout, a different host, and not this sandbox hole.

### Pattern 1au: journal full of `dial tcp 127.0.0.1:1: connection refused` — FIXED (lucx.290)

- **Symptom:** `journalctl -u x-ui` is almost only `tunnel: gateway-N | … layer4 … handling connection … dial tcp 127.0.0.1:1: connect: connection refused`. Remotes are scanners, not panel users. Disk growth is journald, not Naive `access.json` (capped at 32MB).
- **Cause:** unmatched SNI hit a catch-all `proxy 127.0.0.1:1`. Nothing listens there, so caddy-l4 logs every dial, and the sidecar log writer copies each line to the panel log.
- **Fix:** omit that catch-all. caddy-l4 closes the conn with no error. A real fallback (cover / `l4http`) stays.
- **Healing:** update. One gateway restart on the next reconcile. `matching connection … EOF` lines can remain: the client hung up before SNI, and caddy logs that itself.
- **Not this:** a matched SNI whose backend is down. That dials the real loopback port, not `:1`.

### Pattern 1at: gateway SIGTERM every ~5s, master `update/3` EOF — FIXED (lucx.286)

- **Symptom (Gennady, 05.10.2026):** on the exit node `gateway-N` gets SIGTERM every ~5s, then `stopped` and immediately `started`. No `config changed, restarting`. Caddyfile md5 is stable. Master logs `reconcile inbound "n2-…": POST …/inbounds/update/N: EOF` on the same period. `l4http: no http listener "cover-N"` is only during that shutdown, from the master's IP.
- **Cause:** node-sync pushes the gateway inbound every 5s. `Local.UpdateInbound` did Del+Add for every tunnel proto, so each push SIGTERM'd caddy. The panel API is behind that caddy on :443, so the POST died with EOF, `pushedFP` was never stored, and the master retried forever.
- **Fix:** same-protocol enable goes through Ensure. Unchanged fingerprint does not restart. A real config change may EOF once; the next tick matches and sticks.
- **Healing:** update both panels. The loop stops on the first successful push. No inbound save required.
- **Not this:** Pattern 1ar (grace timeout, has `config changed` or a one-shot kill). Pattern 1as (`record not found`, not EOF).

### Pattern 1as: node `update/<id>` "record not found" retry loop — FIXED (lucx.283)

- **Symptom (Gennady, 05.10.2026):** after deleting and recreating a node-side cover site, the master logs `POST /panel/api/inbounds/update/3 ... record not found` on every 5 s node-sync tick.
- **Cause:** `Remote.remoteIDByTag` cached the node-side tag→id; a row recreated on the node got a new id and the stale cache was served without a refetch. The failed push kept the node dirty → retry each tick, forever.
- **Fix:** `postUpdate` drops the stale cache entry on "record not found" and retries once with a refetched id; a tag gone entirely falls back to create.
- **Healing:** none needed — a master on lucx.283+ self-heals on the first reconcile tick.

### Pattern 1ar: gateway SIGTERM timeout while masking is on — FIXED (lucx.282)

- **Symptom (Gennady, 05.10.2026):** `tunnel: gateway-N did not stop after SIGTERM, killing process group` while masking is on. Gone when masking is off. Caddy logs `exiting; byeee` on SIGTERM and stays up. Also `$HOME` empty and `l4http: no http listener "cover-N"`.
- **Cause:** Caddy HTTP shutdown waits forever when `grace_period` is unset. Masking keeps connections on :443, so the 5s stop always times out. A route can still name `cover-N` after that site block failed to render.
- **Fix:** `grace_period 1s` in generated Caddyfiles. Drop `l4http` routes whose site did not render. Set `HOME` when systemd left it empty.
- **Healing:** update, then save masking (or wait one reconcile) so the Caddyfile is rewritten. One warning on the old process is normal; it must not repeat.
- **If `config changed, restarting` repeats every ~10s:** the gateway fingerprint is still moving. Diff `/usr/local/x-ui/bin/tunnel/gateway-N.caddyfile` across two ticks before changing anything else.

### Pattern 1aq: CSQTT connects, no traffic — Xray bridge incomplete — FIXED (lucx.277)

- **Symptom (VladufQa, 01.10.2026):** CSQTT connects, traffic does not flow.
- **Cause:** lucx.238 defaulted `routeThroughXray` on and stripped MASQUERADE, but only installed `iif csqtt1 lookup 1910`. AWG's bridge also has FORWARD accept, `rp_filter=2` on the source iface, and MSS clamp. The binary does not install those (upstream `deploy.sh` does; LucX does not run it). With UFW, FORWARD policy DROP eats `csqtt1 → tunN`. UDP connect is INPUT, so the session stays up.
- **Fix:** default off. Off = host NAT (MASQUERADE + FORWARD) and the policy rule is removed. On = full bridge, FORWARD inserted at 1 so it beats UFW reject.
- **Healing:** save the inbound (or wait one reconcile). Existing rows with `routeThroughXray: true` stay routed and get the bridge. Rows missing the key, and new inbounds, use host NAT.

### Pattern 1ap: TrustTunnel sub has extra dead links — FIXED (lucx.276)

- **Symptom (VladufQa, 01.10.2026):** TrustTunnel created, subscription has two links — the first works, the second does not. With HTTP/3 selected there are four (two of them dead).
- **Cause:** `ShareLines` emitted every transport twice — spec TLV (`tt://?`) and the Throne authority URI (`tt://user:pass@host?...`). Audit of the parsers: official app / Exclave (`TrustTunnelFmt.kt` native TLV) / husi (`tturl.Parse`) accept TLV only and throw on the URI (`:` kills base64url) — the line is silently dropped by `runCatching`; Throne desktop parses the TLV too since 18.09.2026 (`trusttunnel.cpp ParseFromDeepLink`), so the URI form is dead weight everywhere and dupes the profile list.
- **Fix:** `ShareLines` emits TLV only: http2 → 1 link, quic → 2 (https + quic, TLV 0x09 = 1/2).
- **Healing:** refresh the subscription.
- **Lesson:** before fanning out the same server in two URI dialects, check which client actually parses each dialect; one spec link beats a compatibility fallback no client needs.

### Pattern 1ao: TrustTunnel HTTP/2 listens UDP; NekoBox shows the wrong pair — FIXED (lucx.267)

- **Symptom (VladufQa, 24.09.2026):** HTTP/2 picker → NekoBox shows HTTP and QUIC, and the port listens UDP. HTTP/3 picker → QUIC and QUIC. Wanted: HTTP/2 = one HTTPS listener; HTTP/3 = HTTPS + QUIC.
- **Cause:** `RenderVpnToml` always wrote `[listen_protocols.quic]`. TLV omitted `upstream_protocol` on HTTP/2; NekoBox treated `tt://?` without that tag as QUIC. HTTP/3 tagged both share lines as h3.
- **Fix:** QUIC listen only when upstream is http3 (TCP stays). TLV always sets protocol 1 or 2. HTTP/3 share emits https and quic, each as TLV and Throne URI.
- **Healing:** save the inbound (rewrites vpn.toml) and refresh the subscription.

### Pattern 1an: Naive on the 443 mux times out — FIXED (lucx.266)

- **Symptom:** Apply masking, Naive has no traffic, client timeout. Unticked, Apply says Naive still occupies :443.
- **Cause:** naive-client SNI is the URL host and HTTP/3 does not survive a TCP-only mux. Default port is 443, so leaving it public also loses the bind to the gateway.
- **Fix:** Classify Naive as public. Apply moves it off 443, opens that port, does not write a gateway Host. Reconcile releases a Naive already in the snapshot. Refresh the subscription.
- **Lesson:** do not put a protocol on the SNI mux when the client cannot send a different SNI than the host it dials.

### Pattern 1am: CSQTT hashes in the panel, no connect — FIXED (lucx.265)
- **Symptom (VladufQa, 23.09.2026):** CSQTT inbound with VK hashes set does not connect. Same hashes on qWDTT connect.
- **Cause:** Android `parseLinkHashes` splits the raw `hashes` query on `+` before percent-decode. Panel encoded the separator as `%2B`, so the list arrived as one hash. qWDTT wants commas and decodes first.
- **Fix:** share and `/sub/` emit `hashes=h1+h2` (raw `+`). `%2B` stays only for a plus inside one hash.
- **Healing without update:** delete the hashes field, re-import, or hand-edit the link: replace `%2B` between hashes with `+`.
- **Lesson:** a client that splits before decode does not want `url.Values.Encode` on that separator.

### Pattern 1al: Masking public host is a REALITY decoy; page resets while typing — FIXED (lucx.263)
- **Symptom (VladufQa, 22.09.2026):** public host shows `wwwqa.microsoft.com` instead of the panel/Cover domain. VLESS link times out; manual panel SNI + port 443 works. Typing the host refreshes after each character. Naive listen stays on its old port, so UFW close kills it. Apply: `inbound "" still occupies TCP :443`.
- **Cause:** empty public host fell through to the first classified SNI (REALITY dest). Preview query key included the field, so each keystroke unmounted the form. Client port (`Host :443`) was not shown; panel naive export used the loopback port. Empty remark made the occupy error useless.
- **Fix:** resolve host as request → saved (unless it is that decoy) → panel domain → Cover hostname. Local input state. Listen shows `· :443`. Export uses the gateway Host port.
- **Healing without update:** type is broken on this build — set the Cover hostname in the inbound, or edit the client to panel domain:443. Do not Apply while the field shows a decoy.

### Pattern 1ak: naive behind Masking, share `?sni=` ignored — FIXED (lucx.258)
- **Symptom (VladufQa):** openssl to naive SNI works; NekoBox/sub link times out. `naive-client` on the stand: Domain host → 200; publicHost and `?sni=` → fail.
- **Cause:** lucx.253 wrote Masking Host (`vladnl.work.gd`) as URL host and `sni=inbound.domain`. klzgrad naiveproxy has no `?sni=`; SNI = publicHost → L4 to WEB proxy, not naive.
- **Fix:** `ClientURLAt` URL host = inbound Domain, port from Host (443). No `?sni=`.
- **Healing without update:** paste `naive+https://user:pass@<naive-domain>:443` (not the public cover host).
- **Lesson:** do not invent query params the client binary does not implement.

### Pattern 1aj: Masking L4 `aborted matching according to timeout` — FIXED (lucx.257)
- **Symptom (VladufQa, 21.09.2026):** openssl/curl to naive SNI work; phone NekoBox → timeout. Log: `layer4 matching connection … aborted matching according to timeout`.
- **Cause:** caddy-l4 waits for a TLS ClientHello before SNI routing. Default `matching_timeout` is 3s. Slow/mobile/fragmented hello never matches; catch-all never runs.
- **Fix:** `matching_timeout 15s` in the gateway Caddyfile.
- **Healing without update:** none — Caddyfile is rewritten on reconcile.
- **Lesson:** an SNI mux that peeks TLS cannot use a LAN-sized match deadline on WAN clients.

### Pattern 1ai: naive behind Masking, SNI → timeout — FIXED (lucx.256)
- **Symptom (VladufQa, 21.09.2026):** naive up behind SNI gateway. No extra SNI → TCP CONNECT works. With SNI → client timeout.
- **Cause:** Masking remaps naive to `127.0.0.1:54807`. `enableH3` (default) makes Caddy send `Alt-Svc: h3=":54807"`. L4 muxes TCP 443 only. NekoBox/Chromium QUIC to public `:54807` never falls back (same as Pattern 1ab).
- **Fix:** `writeCaddyServers` pins `protocols h1 h2` whenever PROXY/loopback is on (naive, cover, tproxy).
- **Healing without update:** turn off HTTP/3 on the naive inbound, save.
- **Lesson:** a TCP-only front must not advertise HTTP/3 on the backend’s private port.

### Pattern 1ah: CSQTT “password already assigned to another Device ID” after delete/recreate — FIXED (lucx.243)
- **Symptom (zk0xch, 17.09.2026):** first inbound + iPhone import works. Delete inbound, create again, import — client says the password belongs to another device_id. New password in the card does not help. Restoring the *first* device_id on the phone works with any password.
- **Cause:** CSQTT is a singleton key (`csqtt`). `Remove` stopped the process but `removeManagedFiles` skipped singleton data dirs. `csqtt.db` kept `main_device_id`. `--password` overwrites the password; the (pre-2.5.0) `--device-id` flag did not clear the stored id. iOS re-import mints a new device_id.
- **Fix:** wipe `csqtt-data` on inbound delete. Stamp the panel password; a change drops `csqtt.db`. Core 2.5.0 (lucx.308) removed the `--device-id` CLI flag — device binding is client-minted/server-side now; the DeviceID form field is gone.
- **Healing without update:** stop the inbound, `rm -rf /usr/local/x-ui/bin/tunnel/csqtt-data`, save/enable again, import once.
- **Lesson:** a sidecar SQLite bind is part of inbound identity. Singleton key + “keep files” means delete is not delete.

### Pattern 1af: CSQTT connected, no internet / no Xray outbound — FIXED (lucx.238)
- **Symptom:** CSQTT inbound up, client connects, no traffic. No “Route through Xray” on the form.
- **Cause:** lucx.233 skipped Xray on purpose. TUN `csqtt1` (`10.66.67.0/24`) never got policy routing into an Xray TUN (qWDTT has this). Direct MASQUERADE only if the binary installs it; operators expected the qWDTT-style outbound picker.
- **Fix:** `routeThroughXray` default on. `iif csqtt1 lookup 1910` → Xray TUN. Optional outbound tag.
- **Healing without update:** none in the panel. Host NAT `iptables -t nat -A POSTROUTING -s 10.66.67.0/24 -j MASQUERADE` + `sysctl net.ipv4.ip_forward=1` is a temporary direct path.
- **Lesson:** a kernel TUN sidecar without the Xray TUN bridge is “connected, no internet” the first time someone picks an outbound.

### Pattern 1ae: CSQTT enable kills Xray `unknown config id: csqtt` — FIXED (lucx.237)
- **Symptom (Max, 16.09.2026):** start CSQTT inbound → `Failure in running xray-core: exit status 23` / `unknown config id: csqtt` (tag `in-46000-tcp`). Whole Xray down.
- **Cause:** lucx.233 inbound was a sidecar, but `GetXrayConfig` and Local AddInbound still treated it as an Xray protocol. Xray has no `csqtt`.
- **Fix:** skip via `lucxRuntimeSidecar`; Local Ensure/Remove `CsqttKey` like qWDTT.
- **Healing without update:** disable the CSQTT inbound (or delete it) so Xray can start.
- **Lesson:** a new sidecar protocol must be on every “not Xray” list in the same commit (`lucxRuntimeSidecar` / `isTunnelInboundProto` / Add/Del). One shared skip beats a copied if-chain.

### Pattern 1ad: cover+naive white page — ZIP is fine (unreleased, after 221)
- **Symptom (Max, 06.09.2026):** naive Behind cover works, browser gets a white page instead of the cover ZIP.
- **Cause:** lucx.217 stripped `root`/`encode`/`file_server` next to `forward_proxy` (padding `None` on the stand). The real killer was `host:443` (lucx.220). Re-test with `:443, "host"`: ZIP + encode → site 200 and padding Variant1. `host:443` + ZIP → None.
- **Fix:** cover emits the ZIP again when naive is attached. Listen stays `:443, "host"`.
- **Healing without update:** none on 221 — wait for the next panel, or hand-edit the cover Caddyfile (will be overwritten on reconcile).
- **Lesson:** after a listen-address fix, re-test the thing you deleted “because padding”. Do not keep a workaround whose cause moved.

### Pattern 1ab: naive Behind cover, NekoBox “timeout” — FIXED (lucx.221)
- **Symptom (Max, 06.09.2026):** naive and tproxy work alone; Behind cover + NekoBox+ → «Тайм-аут». Cover Caddyfile has `forward_proxy` and `:443, "host"`. Panel shows naive-N stopped (expected: cover fronts it).
- **Cause:** cover always wrote `protocols h1 h2` when naive was attached. UI default `enableH3: true`. Standalone naive Caddy allows QUIC; NekoBox tries HTTP/3 and never falls back. Same host with h1/h2-only cover times out.
- **Fix:** cover copies naive `enableH3`. Tproxy-in-front still pins h1/h2.
- **Healing without update:** turn off HTTP/3 (QUIC) on the naive inbound, save, reconnect.
- **Lesson:** a camouflage front must inherit the protocol flags of the thing it fronts. E2E with `naive-client` over TCP does not catch NekoBox QUIC.

### Pattern 1ac: dead tproxy Behind cover kills naive — FIXED (lucx.221)
- **Symptom:** tproxy Behind cover without its own `index.html` logs `tproxy-N disabled: site needs index.html`, but cover still `reverse_proxy` to the loopback relay. Naive on the same hostname is stopped (`NaiveFrontedByCover`) and has no `forward_proxy`.
- **Cause:** `CoverInstanceFromInbound` attached tproxy on hostname match alone. `NaiveFrontedByCover` did not check that cover actually injected naive.
- **Fix:** attach tproxy only if `Tproxy` core is Enabled. Naive is fronted only when cover `ConfigText` contains `forward_proxy`.
- **Healing without update:** upload a site zip on the tproxy inbound (cover’s zip is not reused), or disable tproxy Behind cover.
- **Lesson:** exclusive “tproxy owns the host” must not run when the tproxy stack is down.

### Pattern 1aa: tproxy “token.key: no such file” on a fresh panel — FIXED (lucx.220)
- **Symptom (Andrey, 06.09.2026):** new Telegram WEB proxy → `tproxy-N process exited: exit status 1` / `token_key_file: open /usr/local/x-ui/bin/tunnel/token.key: no such file or directory`. Pasting the panel 32-hex secret into that file does not help (wrong key, often 0644 or 33 bytes with newline).
- **Cause:** tproxy-server `f7a6acc4` (lucx.218) requires a persistent 32-byte HMAC file, mode `0600`/`0400`. Default path is `token.key` next to the relay JSON. LucX never created it.
- **Fix:** `ensureTproxyTokenKey` writes the file once and sets `token_key_file` in the rendered config. Existing bytes are never replaced.
- **Healing without update:** `head -c 32 /dev/urandom | sudo tee /usr/local/x-ui/bin/tunnel/token.key >/dev/null; sudo chmod 600 /usr/local/x-ui/bin/tunnel/token.key` then wait one reconcile tick (or save the inbound).
- **Lesson:** a sidecar pin bump that adds a required secret file is a panel provisioner change, not “the operator should mkdir”.

### Pattern 1y: qWDTT from a managed node vanishes after attach — FIXED
- **Symptom (xFilosofx, #59, 03.09.2026):** attach qWDTT (node inbound) to a client → success → refresh → gone from attached list and subscription.
- **Cause:** qWDTT/olcRTC are share-only (`client_inbounds`, no `settings.clients[]`). Node heartbeat `setRemoteTraffic` did `GetClients(snapshot)` → empty → `SyncInbound(..., [])` pruned every attach.
- **Fix:** skip `shareOnlySidecar` in that sync loop. Membership stays on the master.
- **Healing:** update master; re-attach. Local (non-node) qWDTT was never wiped.
- **Lesson:** never rebuild master membership from a node snapshot that cannot represent it.

### Pattern 1x: naive / mieru / TrustTunnel sub from the master is dead — FIXED (lucx.202)
- **Symptom (Alexandr_Sh / Илья, 01.09.2026):** standalone node links work; after adding the node to a master, master’s subscription for naive/mieru (and TrustTunnel) does not connect.
- **Cause:** pairs were `HMAC(this panel’s secret, this row’s inbound.Id, email)`. `wireInbound` does not send `id`. Master sub used master secret+id; node sidecar used node secret+id.
- **Fix:** `settings.authSeed` minted on the master when `NodeID != nil`, pushed with settings. `InboundAuthPair` uses the seed when present. Empty seed = old HMAC (local inbounds unchanged). Form strip: Zod `authSeed` optional + `PreserveAuthSeed` on update. qWDTT empty `subHost` uses `resolveInboundAddress` (node host), not the master’s outbound IP.
- **Healing:** update master and node to lucx.202+. Next node reconcile writes the seed and pushes; clients must re-fetch the **master** subscription (node-issued links for that inbound rotate once).
- **Lesson:** anything derived from panel-local secret/id cannot be the client password of a node-hosted sidecar. Put the HMAC key in the inbound JSON that already syncs.

### Pattern 1m: tunnel-sidecar lives on after inbound delete (“spams logs even though I deleted it”) — FIXED (lucx.115)
- **Cause:** dual source of truth for tunnel cores. Besides inbounds (`olcrtc-{id}` / `naive-{id}`) the legacy path lives on: settings blob `lucxTunnel_{naive,olcrtc,qwdtt}` + Tunnels-page card (Start/Stop/Save) + manager key without prefix (`olcrtc`). `reconcile{Naive,Olcrtc}Inbounds` with NO inbounds fell back to the blob and `Ensure`’d the legacy core: a blob with `enabled:true` resurrected the process every tick (10 s). Deleting the inbound only tore down `{core}-{id}`. How the blob becomes `enabled:true` after lucx.102 migration: migration writes `migratedToInbound` and REMOVES `enabled`, but the legacy Start/Save button on the Tunnels page re-saves the blob as a struct without the marker and with `enabled:true`. Two adjacent gaps: with empty `want`, `Reconcile{Naive,Olcrtc}` wasn’t called → orphan `{core}-{id}` weren’t swept; a migrated blob was treated as legitimate desired-state. Same footgun on all three cores (naive/olcrtc/qwdtt).
- **Symptom (VladufQa, 13.08.2026):** deleted olcRTC inbound — panel keeps spamming olcrtc `[ice] TRACE` logs, process holds the client (STUN from client IP).
- **Fix (lucx.115, `internal/web/service/tunnel.go`):** (1) `tunnelBlobMigrated(key)` reads the marker; all three reconciles’ fallback under a migrated blob force `Enabled=false`; (2) fallback instead of bare `Ensure` calls `Reconcile{Naive,Olcrtc}` with the legacy instance in want → orphan `{core}-{id}` are swept even with an empty inbound list; (3) `legacyLifecycleBlocked` — Start/Restart/Save of legacy endpoints refuse (“manage on the Inbounds page”) if the blob is migrated OR a protocol inbound exists; Stop is NOT blocked (zombie-kill button).
- **Diagnostics:** `ps aux | grep -E 'olcrtc|caddy-naive|qwdtt'` — config path in argv reveals the key: `tunnel/olcrtc.yaml` = legacy core, `tunnel/olcrtc-N.yaml` = inbound orphan. Blob state: `sqlite3 /etc/x-ui/x-ui.db "select value from settings where key like 'lucxTunnel_%'"` (`enabled:true` without marker = zombie state).
- **Healing an already-hit host without update:** Tunnels → core card → Stop (persists enabled=false), or `pkill -f olcrtc-linux` / `pkill -f caddy-naive` — current reconcile without the fix will restart it, with the fix it won’t.
- **Lesson:** if a feature migrates storage (settings blob → inbound), the reconcile fallback to old storage must respect the migration marker, and old-path lifecycle endpoints must refuse after migration. Otherwise deleting the NEW entity resurrects the OLD one. Orphan-key sweep must work even with empty `want`.

### Pattern 1o: olcRTC “worked, then broke” after panel update — upstream wire-break + unpinned master — FIXED (lucx.132)
- **Symptom:** olcRTC tunnel (any provider — Telemost/Jitsi/WB) worked; after `x-ui update` / web update clients stop connecting though config/room/provider didn’t change. Report NoName (16.08.2026): “Friday it flew through Yandex, yesterday it stopped”.
- **Cause:** `release.yml` built olcrtc from **unpinned `master`**. Upstream on 14.08.2026 merged PR #140 “Refactor/global overhaul” (252 files), fully rewriting the crypto layer: old format (raw key → XChaCha20-Poly1305, frame `[24B nonce][ct][tag]`) replaced by “OLC2” (HKDF-SHA256 directional keys, frame `magic "OLC2"|counter|16B prefix|ct|tag`, replay-window, AAD). **No fallback to the old format** — their readme: “no compatibility fallback… Upgrade both endpoints together”. Server after update speaks OLC2, client app (owenclave/olcbox) stays on old crypto → no packet passes auth → tunnel is dead. YAML/URI schemas are compatible — only the data plane breaks.
- **Diagnostics:** binary version isn’t printed (`usage: olcrtc <config.yaml>` on any flag). Check the date of `/usr/local/x-ui/bin/olcrtc-linux-amd64` (matches last panel update) and sidecar logs `journalctl -u x-ui | grep -i olcrtc` (prefix `olcrtc: <label> |`). Key signal: server was updated, client app was not.
- **Fix (lucx.132):** pin `OLCRTC_REF` to `3339cd36716885e583429f97e73462cde4984e2e` (last master before PR #140). Clone via `git init + fetch --depth 1 <SHA> + checkout FETCH_HEAD`.
- **lucx.199:** pin moved to `ebe518a2af2d3c5da4d55c3872f8f3298a4d2f45` (OLC2). Server now speaks OLC2. Old owenclave / pre-16.08 olcbox → `muxconn: decrypt failed` / `chacha20poly1305: message authentication failed` (VladufQa, 01.09.2026). Client must be olcbox nightly 16.08.2026+. YAML/URI unchanged. **lucx.218:** pin moved to `54bd269b` (same OLC2 wire + KCP framing fix).
- **Healing:** update panel to lucx.199+ and use an OLC2 client. To stay on old crypto: keep `olcrtc-linux-amd64` from lucx.118–198 (`3339cd36`).
- **Lesson:** never unpin to `master`. Bump the SHA when both ends speak the new wire.

### Pattern 1p: TrustTunnel “listens, no traffic” + outbound AWG — FIXED (lucx.133)
- **Symptom:** process `trusttunnel-N` UP, TCP/UDP :443 listening, client connects, no internet. Log: `trusttunnel egress : target tag [ SW ] not found, skipping injection`. `ss` shows no loopback SOCKS (`routeXrayPort`).
- **Cause:** `injectAwgOutbounds` ran after the SOCKS inject. `injectSocksEgress` on an unknown tag **exited entirely** — SOCKS never came up, while TOML already wrote `socks5 = 127.0.0.1:<port>`. AWG-TUN doesn’t do that (bridge always).
- **Fix (lucx.133):** awgo tags are injected before egress; unknown tag → warning + SOCKS without force-route.
- **Workaround without update:** turn off “via Xray” or clear outbound (empty = catch-all, SOCKS comes up).
- **Lesson:** a bridge injector must not be all-or-nothing because of an optional force-route. The rule target must exist **before** lookup.

### Pattern 1q: attach qWDTT → client update “empty client ID” — FIXED (lucx.144)
- **Symptom (Tuna, 20.08.2026):** after attaching qWDTT, Clients save fails `POST /panel/api/clients/update/fox` → `empty client ID`. Same for olcRTC.
- **Cause:** qWDTT/olcRTC are `shareOnlySidecar` — membership is `client_inbounds` only, inbound settings have no `clients[]`. Attach/detach skipped that JSON; `UpdateInboundClient` still scanned settings, missed the email, returned `empty client ID`.
- **Fix (lucx.144):** `UpdateInboundClient` no-op for share-only; `Update` skips those inbounds and still writes `ClientRecord` when nothing else is attached. Tests `TestUpdateAfterShareOnlyAttach`, `TestUpdateShareOnlyOnlyClient`.
- **Lesson:** if attach/detach have a protocol-specific path, **update must too**. Walking “every inbound id” through the Xray-clients JSON path breaks share-only sidecars.

### Pattern 1w: Throne mieru `traffic-pattern` shows `%2F` — FIXED (lucx.196)
- **Symptom (Tuna, 30.08.2026):** Throne on PC gets `CO%2FD%2FvIF…==` instead of `CO/D/vIF…==`.
- **Cause:** `ClientLink` used `url.QueryEscape` on std base64. `/` → `%2F`. Throne does not decode `%2F` (same as Pattern 1r).
- **Fix:** write `traffic-pattern=` as-is. Test forbids `%2F`.
- **Healing without update:** none — the link is generated live. Update the panel and re-copy `mierus://`.

### Pattern 1r: TrustTunnel `client_random_prefix=%2F` — NekoBox+ drops it — FIXED (lucx.145)
- **Symptom (doc. bravn, lucx.144):** Throne/NekoBox+ link has `client_random_prefix=3eb5d634%2Fffffffff`; NekoBox+ does not write the prefix.
- **Cause:** lucx.142 appended the prefix via `url.QueryEscape`, which encodes `/` as `%2F`. The value is only hex or hex/mask (`ValidClientRandomPrefix`) — `/` is safe raw in the query. NekoBox+ does not URL-decode that param.
- **Fix:** `ClientURI` writes `client_random_prefix=` as-is. Test forbids `%2F`. TLV `tt://?` already carried `/` in binary (unchanged).

### Pattern 1t: update `gunzip failed` / `Text file busy` on caddy-naive / trusttunnel — FIXED (lucx.164)
- **Symptom:** `x-ui update` / web update prints `/dev/fd/63: line 126: bin/caddy-naive-linux-amd64: Text file busy` and `gunzip failed` (same for `trusttunnel-linux-*` or any live sidecar). Curl progress bars succeed. Panel comes up.
- **Cause:** lucx.161 moved sidecar fetch AFTER `systemctl start x-ui`. Reconcile execs the old `bin/<core>-linux-*`. `gzip -dc > dest` opens that inode O_WRONLY → ETXTBSY. Non-running sidecars (clients, unused cores) unpack fine.
- **Fix (lucx.164):** write `${name}.new`, `mv -f` onto dest (directory entry swaps; old process keeps old inode), `pkill -f ${name}` so the next reconcile tick execs the new file.
- **Healing an already-hit host without lucx.164:** panel is already new. Only the binaries that printed `gunzip failed` stayed old. Either leave them (if that core did not change) or:
  `pkill -f caddy-naive-linux-amd64; pkill -f trusttunnel-linux-amd64`
  then re-run `x-ui update` once lucx.164 is on `main` (menu curls fresh `update.sh`).
- **Lesson:** never write over an executable that may be running. Same rule the Go Cores download already follows (`dst+".download"` + `Rename`).

### Pattern 1u: qWDTT paste of the full panel link hangs on DTLS — FIXED (lucx.167)
- **Symptom (VladufQa, 24.08.2026):** SpaceNeuroX 1.4.2. Compact `wdtt://ip:dtls:wg:local:pass:hash` connects. A lone `qwdtt://config?…` connects. Pasting the panel's two-line block (modern + legacy) hangs on `[DTLS] Handshake…` / step DTLS 10s.
- **Cause:** `genQwdttLink` (frontend + `/sub/`) concatenated `qwdtt://config?…\nwdtt://…`. Client `SubscriptionImport.parsePayload` does `startsWith("qwdtt://config")` then `Uri.parse` of the **whole** clipboard. The second line rides into `pass` → wrong password → DTLS timeout. Official APK export is a single `qwdtt://config?` line (`ExportProfileSheet`).
- **Fix (lucx.167):** emit only `qwdtt://config?`. `LegacyURI` stays a separate copy on the Tunnels card. Tests forbid a newline / `wdtt://` in the share string.
- **Healing without lucx.167:** paste only the first line, or only the `wdtt://` line, never both.
- **Lesson:** one client, one clipboard URI. Two formats for two apps (TrustTunnel TLV + Throne) is fine; two formats for the same SpaceNeuroX importer is not.

### Pattern 1s: qWDTT DTLS handshake timeout 10s — stale sidecar vs client 1.4.2 — FIXED (lucx.163)
- **Symptom (VladufQa, 22.08.2026):** SpaceNeuroX client log: DNS/VK/WRAP/TURN green, then `[DTLS] Handshake…` and `step DTLS did not finish in 10s`. Operator asked whether listen should be `0.0.0.0:56000` or the server IP.
- **Cause:** two independent footguns. (1) **Listen vs SubHost:** `-listen` is the server bind (`0.0.0.0:56000`); `subHost` is the advertised `peer` (`PUBLIC_IP:56000`). Putting `0.0.0.0` in `subHost` makes the client DTLS to itself. (2) **Wire skew:** we shipped Ex3-ui `v1.0` extra-qwdtt (~qWDTT 1.4.0, 09.08). Client `v1.4.2` (19.08) commit `Harden server authentication and transport` bumped pion/dtls 3.1.2→3.1.5 and changed WRAP/auth. Same timeout is also upstream issue #31 (even 1.4↔1.4 around 15.08).
- **Fix (lucx.163):** pin `qwdtt-linux-*` to SpaceNeuroX SHA `6c2f7a627d9fc0b54240035818ff86b6d2b6c76f` (`v1.4.2` `./server`). Live binary is `third_party/sidecars/linux-amd64/qwdtt-linux-amd64.gz` (install/update fetch). `release.yml` / `sourcecraft-release.sh` build from that SHA, not Ex3-ui. CLI flags (`-listen/-password/-dns/…`) unchanged. **lucx.218:** `v1.4.3` (`fae121ef`). **lucx.232:** `v1.4.4` (`a296c57e`).
- **Diagnostics:** `ps aux | grep qwdtt`; `ss -ulnp | grep 56000`; inbound `listenAddr=0.0.0.0:56000` and `subHost=<public>:56000`; client APK ≥ 1.4.2. Binary date under `/usr/local/x-ui/bin/qwdtt-linux-amd64` older than 19.08.2026 = this bug.
- **Healing an already-hit host without lucx.163:** replace `/usr/local/x-ui/bin/qwdtt-linux-amd64` with a `v1.4.2` `./server` build (Cores upload or gunzip the third_party blob), restart the inbound. Confirm `subHost` is the public IP, re-issue the `qwdtt://` link.
- **Lesson:** same as Pattern 1o. A sidecar taken from a third-party panel tarball ages in silence. Pin the upstream SHA of the protocol we claim to speak; bump only with a matching client.

---

### Pattern 1z: Telegram WEB proxy (tproxy) "connects, no traffic" + dies on save — FIXED (lucx.203)
- **Symptom (VladufQa, 03.09.2026):** tproxy inbound: TCP to the port connects but no traffic; after saving the inbound the whole stack stops listening. mtproxy-18 log: `change_user_group: can't find the user mtproxy to switch to` / `fatal: cannot change user to (none)`, exit 1 loop. Zero panel-log lines explaining the teardown.
- **Cause 1 (crash loop):** the pinned MTProxy `f36d8af` has `DEFAULT_ENGINE_USER "mtproxy"` (common/server-functions.h). We passed no `-u`; the panel runs as root, so the engine drops to user `mtproxy`, which does not exist → fatal on every start. Backend dead → Caddy accepts TCP, no data flows.
- **Cause 2 (silent teardown):** `TproxyInstancesFromInbound` returned the all-disabled triple on ANY failed check (missing site zip, cert not covering hostname, asset fetch) without logging — reconcile stopped all three processes with no reason in the log. "Works with the modal open" was just the upload endpoint's immediate reconcile with the still-valid stored row; the save rewrote the row and a check (most likely the site dir) failed.
- **Fix:** (1) `ensureMtproxyUser()` — `useradd -r -M -N mtproxy` when root, and `mtproxyArgs` always passes `-u <resolved>` (mtproxy → nobody → current user); assets relaxed to 0755/0644 (public core.telegram.org values, the dropped user re-reads proxy-multi.conf on periodic reload). (2) every disable path now logs `tunnel: tproxy-<id> disabled: <reason>`.
- **Not bugs:** `proxy-multi.conf` full of `proxy_for <dc> 149.154.x.x:8888;` lines is the stock file from `core.telegram.org/getProxyConfig` — correct. "Port busy" with TrustTunnel on 443 is correct: WEB proxy is hardwired to 443 by the client type, one port = one listener, TT already owns it.
- **Still client-side:** WEB proxy is a POC type — regular Telegram apps do not register `t.me/webproxy`; testing needs a TD desktop POC build or the POC Android client.
- **Lesson:** a C sidecar with a built-in privilege-drop user needs that user provisioned (or an explicit `-u`), and a function that returns "all disabled" must say why — otherwise every field report starts with "чет не завелось" and nothing else.

### Pattern 1af: tproxy “via Xray” hangs and kills all routing — FIXED (lucx.219)

- **Symptom (VladufQa / Max, 04.09.2026):** WEB proxy + routeThroughXray. Telegram connects, no DC traffic. Other inbounds die until tproxy is off.
- **Cause (prod Vladru.work.gd, lucx.209):** iptables REDIRECT into dokodemo. Sniffing `http,tls,quic` on raw MTProto DC sockets stalled (`CLOSE-WAIT Recv-Q=1`), mtproxy kept dialing every DC, xray hit thousands of fds, **all** routing died. lucx.210 removed sniffing; testers still hung. lucx.211 parked the toggle.
- **lucx.219:** uid `lucx-mtproxy` (not host `mtproxy`) NAT OUTPUT REDIRECT → panel SOCKS5 bridge → Xray SOCKS inbound, no sniffing (same path as mtg). Dokodemo and TUN both leaked CLOSE-WAIT. Direct egress remains the default.
- **Healing:** update to 219 and turn “Route through Xray” on.

### Pattern 1v: AnyTLS dead when UFW is on, port is allowed — FIXED
- **Symptom (Max, 29.08.2026):** AnyTLS works with UFW off. Port 8555 is in `ufw status` and `ufw-user-input` ACCEPT, but clients hang. `tcpdump` shows SYN in, no SYN-ACK. `iptables -L INPUT`: first rules are `RETURN tcp dpt:8555 /* lucx-anytls-anytls-17 */` with packet counters climbing; UFW’s 8555 ACCEPT stays at 0 pkts.
- **Cause:** lucx.190 traffic scrape inserted `-j RETURN` at the top of builtin INPUT. RETURN from a builtin chain applies the chain policy. UFW sets INPUT policy DROP → SYN is counted then dropped, never reaches `ufw-user-input`. Comment `lucx-anytls-anytls-17` = `lucx-anytls-` + inbound key `anytls-17` (inbound id 17). Same for leftover 8443 rules from older anytls inbounds.
- **Fix (lucx.192):** accounting must not terminate INPUT. lucx.192 first jumped to empty `LUCX_ANYTLS_ACCT` (UFW works, but iptables-nft often leaves jump counters at 0 → panel traffic/online stay empty). Now `-j MARK --set-xmark 0x0/0x0` (non-terminating, counters increment). Sweep leftover `-j RETURN` and `-j LUCX_ANYTLS_ACCT`.
- **Healing without lucx.192:** `iptables -I INPUT 1 -p tcp --dport 8555 -j ACCEPT` (and 8443 if those RETURN rules exist). Deleting RETURN is pointless — scrape re-inserts until the update. Or leave UFW off.
- **Lesson:** accounting rules must not change filter policy. `-j RETURN` on a builtin chain is not a no-op when policy is DROP. Jump-to-empty-chain is also not a counter: use a non-terminating target (`MARK 0/0`).

### Pattern 1ag: qWDTT floods the panel log with INFO lines — FIXED (lucx.345)

- **Symptom (Orly, 06.11.2026):** every qWDTT session spams the panel log/journald with `tunnel: qwdtt | [Stats]…`, `[RAW]…`, one line per connection; real `[ERR]` lines drown. Operator asked to keep only errors.
- **Cause:** the core has no log-level flag (verified SpaceNeuroX v1.4.4 `a296c57e` and master: flags are only `-listen/-wg-port/-config-dir/-password/-dns/-listen-raw/-listen-direct`); the panel echoed every sidecar line at Info from `procLogWriter`.
- **Fix:** per-core echo filter in `procLogWriter` (`procEchoFilter` in `process.go`): the manager key `qwdtt` echoes only lines containing `[ERR]` or `panic:`; every other core echoes everything as before. The ring (Logs viewer, `GET /panel/api/tunnel/qwdtt/logs`) and the `3xui.log` file backend (always DEBUG) keep all lines. Panel lifecycle lines (`started/stopped/config changed/exited`) are separate logger calls and stay.
- **CSQTT joined (lucx.367):** same flood shape (tester Andrew K., 18.11.2026) — `[CSQTT] UDP setup … rejected` per scanner probe, `dropped uplink IPv4 packet …` per bad packet, `[INFO] GETCONF …` per connect; tunnel keeps working. The filter now covers `csqtt` too; the matcher is `[ERR` (qwdtt's `[ERR]` tag + a rust-tracing `[ERROR]` tag from the csqtt core). Same ring/Logs-viewer guarantee.
- **Edge:** `log.Fatalf` startup lines carry no `[ERR]` tag, but the process exit is always logged at Error level; error-ish lines without the tag land in the ring only. If a future qwdtt/csqtt release renames the error tag, errors go quiet in journald — check the Logs viewer first.
- **Lesson:** filter at the panel echo, not in the core — third-party cores log however they log and the panel is the only choke point.

### Pattern 1bi: routed NaiveProxy CONNECT dies with `invalid username/password` on the loopback SOCKS bridge

- **Symptom:** a Naive inbound with `routeThroughXray` (typical Cover/:443 cascade) accepts the client, then every request fails. Gateway log: `socks connect tcp 127.0.0.1:<routeXrayPort>-><dst>: invalid username/password`. Direct Naive outbounds on the same host can still work.
- **Cause:** lucx.415 moved `SocksBridgeAuth` credentials into named returns assigned only inside `sync.Once.Do`. The first call still minted a password; every later call returned empty strings. Caddy rendered `upstream socks5://:@127.0.0.1:<port>` and Xray injected `auth: password` with no accounts.
- **Check:** `grep 'upstream socks5' bin/tunnel/gateway-*.caddyfile` — a healthy routed inbound has `socks5://lucx:<pass>@127.0.0.1:<port>`. Empty userinfo (`socks5://:@`) is this bug. `curl -x socks5h://127.0.0.1:<routeXrayPort> https://api.ipify.org` then fails with `No authentication method was acceptable`.
- **Fix:** cache the generated pair in package vars and return those vars on every `SocksBridgeAuth` call. After the panel update, re-save Masking / the Naive inbound so Caddy and Xray regenerate with the same pair. Client links stay the same (Rule 0).
- **Lesson:** `sync.Once` must write process-lifetime state, not the named returns of the first caller. A unit test that only checks the first `SocksBridgeAuth` call will miss this.

### Pattern 1ah: routed sidecar "cannot bind 127.0.0.1:23990 (tcp): another process holds it" — FIXED (lucx.414)

- **Symptom (tester, 17.12.2026):** an anytls inbound with routeThroughXray never comes up. Xray status carries `config refused: inbound "in-4443-tcp-udp" cannot bind 127.0.0.1:23990 (tcp): another process holds it`. `ss -tlnp` shows 127.0.0.1:23990 and [::1]:23990 held by **x-ui itself** (pid of the panel, not xray). Restarting Xray, disabling other inbounds — nothing helps; re-saving the inbound keeps the same port.
- **Cause:** 23990 TCP on loopback is the panel's OWN shared REDIRECT→SOCKS bridge (`startTproxySocksBridge`, `tproxy_socks_linux.go`) — it listens whenever any routed sidecar (tproxy/anytls/…) is reconciled; that listener is required, not a hijack. The hidden socks inbound of a routed sidecar binds `routeXrayPort` from the inbound settings; the allocator (`mtproto.FreeLocalPort`, bind 127.0.0.1:0) had handed out 23990 once while the bridge was not listening yet (save on a fresh boot before the first reconcile tick, or a host with a widened `net.ipv4.ip_local_port_range`). `takenXrayEgressPorts` only knew other sidecars' ports, so every later save kept the stored 23990 and the bind guard refused the whole config — the inbound can never start.
- **Fix (lucx.414):** `takenXrayEgressPorts` seeds the taken set with `tunnel.TproxySocksRedirectPort()` — fresh allocations skip it, and a stored 23990 is re-allocated on the next save of the inbound (backend plumbing, not client data — Rule 0 exempt). One choke point covers every protocol (anytls/tproxy/naive/olcrtc/mieru/masterdns/trusttunnel/mtproto share the map).
- **Healing on .412 without update:** edit the inbound → routeThroughXray OFF → Save (deletes the stored port) → reopen the form (do NOT reuse the open modal: the frontend echoes the stale `routeXrayPort` back) → routeThroughXray ON → Save. The panel now holds 23990, so `FreeLocalPort` cannot hand it out again.
- **Lesson:** a port allocator inside the panel must exclude every port the panel itself listens on, not only the ports its siblings hold. "Another process holds it" where the process is x-ui is a self-collision, not a foreign program.
