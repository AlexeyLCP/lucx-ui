# 08 — LucX overlay catalog (next upstream merge)

Three piles. Merge `origin/main`, then restore pile 1 and 2 onto origin files. Keep pile 3 as whole files. Never `--ours` a whole origin file (Rule 8).

| Pile | What | Detector |
|---|---|---|
| 1 | Origin file + `LUCX-HOOK` | `git grep -c LUCX-HOOK` count drop |
| 2 | Origin file we patched **without** a marker | count stays; `git diff origin/main -- path` goes to zero |
| 3 | No origin twin | file missing on `origin/main` |

```
git grep -c LUCX-HOOK > /tmp/hooks-before
git merge --no-commit --no-ff origin/main
git grep -c LUCX-HOOK > /tmp/hooks-after
# drop = lost pile 1. Then walk pile 2: git diff origin/main -- <file>
```

i18n: extra keys in all 14 `internal/web/translation/*.json` have **no** HOOK. Dead-keys CI requires the same key set as en-US.

`frontend/src/generated/*` — `npm run gen`, never hand-merge.

## Traps (v3.8.0)

| Where | Must keep |
|---|---|
| `internal/web/service/client_link.go` (+ upstream helpers) | tunnel sets (`isTunnel`, `clientsOnLowerTunnel`) include **`model.AWG` (kernel "awg")**, not only upstream's `WireGuard`/`AmneziaWG`; `keepLinkOwnedFields` restore: a **blank `before` field is not ownership** — upper-tunnel attach mints survive (lucx.299, v3.10.2) |
|---|---|
| `internal/sub/service.go` `getInboundsBySubId` | lucx protocols in the SQL `IN` list (now inside a LUCX-HOOK marker; `openflux` included, lucx.313) |
| `internal/sub/service.go` `ResolveRequest` | never use `X-Real-IP` as share host |
| `internal/sub/controller.go` `enforceHwid` | device IP = `subscriptionClientIP` (peer + forwarded only from a trustedProxyCIDRs peer, lucx.344); X-Real-IP stays forbidden as a host |
| `internal/sub/service.go` `amneziaWGConfigText` | upstream v3.13 semantics adopted: S3/S4 only when >0, I-fields without portable filter (lucx tests updated; kernel `awg` path keeps its own Jc-gated zeros in `internal/awg/client_conf.go`) |
| `internal/web/service/inbound.go` UpdateInbound | sidecar in-place `Update`, snapshot **old** protocol on del |
| `internal/web/service/inbound_settings_commit.go` | kernel peer structural validation after rebase |
| `frontend/src/pages/inbounds/form/protocols/wireguard.tsx` | kernel selector, kernel backend fields, import preview, wgobfs presets, noKernelTun |
| `frontend/src/pages/inbounds/form/protocols/index.ts` | export all LucX protocol field components |
| `internal/web/service/client_inbound_apply.go` | share-only: no `clients[]`, no `MarshalIndent` of settings |
| `internal/web/service/client_crud.go` Update | do not broadcast keys/AllowedIPs across tunnel inbounds |
| `internal/web/service/inbound_node.go` | auto-tag port change → same row + new tag |
| `internal/web/service/inbound_node.go` `ReconcileNode` | the push is the HOOK-wrapped one: a freshly minted AnyTLS `authSeed` is kept only when the node took it (`pushed`); `buildInboundForNodePush` itself stays verbatim (`TestNodePushCarriesSettingsVerbatim`) |
| `frontend/.../InboundFormModal.tsx` | **one** Form+Tabs; `AwgInboundIdProvider`; lucx protocols in the list |
| `frontend/.../qr/QrPanel.tsx` | Happ QR cutoff **2953**, not 2000 (no HOOK) |
| `frontend/.../clients/ClientInfoModal.tsx` | kernel AWG ConfigBlock (download .conf), not only ClientQrModal |
| `install.sh` / `update.sh` after fail2ban | `bash bin/install-awg-module.sh` (lost in v3.8 overlay, lucx.248) |
| `update.sh` staged release copy | tar-stream publication replaces a running sidecar and a colliding symlink without writing through the link; keep the running-Caddy regression in `scripts_install_update_test.go` |
| `internal/database/model/model.go` | unmarked LucX fields (`NeverLogIPs`, `ClientHwid.LastIP`) + `serializer:jsonlenient` on six Host list columns (lucx.342) — re-apply tags on merge |
| `frontend/src/pages/api-docs/endpoints.ts` | `neverLogIps` / `lastIp` doc strings edited in place (lucx.342) |
| `frontend/src/styles/page-shell.css` `AppSidebar.css` | `100dvh` fallbacks added after `100vh` (lucx.342, unmarked) |
| `x-ui.sh` / `install.sh` acme `--issue` | `LUCX_ACME_LISTEN_PORT=` prefix + `"${LUCX_ACME_ARGS[@]}"` after `--httpport`; upstream port prompt stays as the `else` branch |

## Traps (v3.13.5)

| Where | Must keep |
|---|---|
| `internal/web/service/inbound_core_build.go` `inboundCoreBuildError` | skip `lucxRuntimeSidecar(protocol)` — the new save-time Xray-core check refuses `awg` and the tunnel sidecars as unknown protocols |
| `internal/web/service/node.go` `askNode` | capability from `panelVersion` only (heartbeat = one request per tick); network `/lucx/hello` lives in `ProbeNodeCapability`, called by controller add/refresh |
| `internal/web/controller/node.go` `add` | `refreshNodeCapability` only for enabled nodes — probing a disabled entry stamps its guid and later blocks setEnable on a dead address |
| `internal/database/db.go` sqlite driver | connect hook must register `xui_ordered_text_digest` aggregator — our `sqlite3_xui_pragmas` replaces upstream's `panelSQLiteDriver` |
| `internal/web/runtime/remote.go` `updateInboundAt` + `remote_config_error.go` | stale-id retry: legacy `record not found` refusal → forget id, refetch, retry once, else AddInbound |
| `frontend/src/pages/inbounds/form/protocols/wireguard.tsx` | kernel backend block (kernel/address/tproxyPort/fwMark), wgobfs presets, kernel import preview — upstream's new field set dropped them |
| `frontend/src/pages/inbounds/form/InboundFormModal.tsx` | render all LucX protocol fields (upstream split them into `protocols/*`, the merge dropped the imports); `AwgInboundIdProvider`; `otherAwgSubnets`; sidecar stream/port defaults on protocol switch; WEB tproxy-zig select; masked-by-gateway hint; `filterNodesForProtocol` |
| `frontend/src/pages/clients/ClientInfoModal.tsx` `ClientQrModal.tsx` `ClientsPage.tsx` `ClientFormModal.tsx` `useClients.ts` `wireguardConfig.ts` | kernel AWG panels + kernel WG hint, wgobfs/wgosocks panels, naive rotate, neverLogIps switch/row, devices column (lucx.342), `keepAlive` numeric-string parsing, public-only WG guard |
| `frontend/src/pages/xray/XrayPage.tsx` `hooks/useXraySetting.ts` | `AwgOutboundsTab` + `SidecarOutboundsTab` rendered under the outbound section; `awgOutboundTags` exposed on the hook and passed to `BalancersTab` |
| `frontend/src/lib/hosts/host-link.ts` | `HOST_LINK_PROTOCOLS` includes `awg`; `:0` suffix → inboundPort (upstream resolution) |
| `frontend/src/pages/api-docs/endpoints.ts` | `id: 'lucx'` section at the tail with the 168 sidecar routes (`TestRouteRegistryContract`) |
| `frontend/src/pages/inbounds/qr/QrPanel.tsx` | Happ QR cutoff **2953** + vpn:// resolve; upstream deleted `QrCodeModal` (per-client QR lives in `ClientQrModal` → `QrPanel`) |
| `frontend/src/styles/page-shell.css` | masking/scanguard/cleanip page shells + warm palette blocks (survive in `useTheme.tsx`) |
| `internal/web/service/client_bulk.go` `client_crud.go` `client_inbound_apply.go` | share-only sidecars and kernel AWG stay off every batched splice fast path (`allLocalNonTunnelInbounds`, `createBatchedNonTunnel`, `bulkAttachBatchedNonTunnel`, `bulkCreate`, update gate); per-target copy from `rec.ToClient()` + `mintTunnelKeypairOnce` |
| `internal/web/service/inbound_node.go` | auto-tag `case 0` matcher: skip `paired`, require `sharesInboundIdentity`, skip `origin == masterGuid`, set `paired[c.Id]`; AnyTLS seed wrapper must update `*runtimeIb` to the seeded payload and tolerate bad JSON in `joins.name` |
| `internal/web/service/inbound.go` | `oldTagWasAuto` accepts the bare node auto tag only when the port changed |
| `internal/web/service/inbound_settings_patch.go` | `validateClientProtocolCredentials` returns nil for LucX sidecar protocols (email identity) |

---

## 1 — Overlay with HOOK

### Install / Docker / CI

| File | Why |
|---|---|
| `install.sh` | fork URLs, Yandex geo, geo before first start, AWG after fail2ban, ACME port prompt + `lucx-acme.sh migrate` |
| `x-ui.sh` | install-source, RoscomVPN geo, AWG module menu, ACME port prompt, migrate on renew, restore on uninstall |
| `DockerInit.sh` | RoscomVPN geo, `bin/lucx-acme.sh` into the image |
| `Dockerfile` | LucX image |
| `docker-compose.yml` | GHCR |
| `.github/FUNDING.yml` | donations to LucX author |
| `.github/workflows/docker.yml` | GHCR, no Docker Hub, amd64+arm64 |
| `.github/workflows/release.yml` | lucx tag suffix, slim tarball, sidecars, arm64, stable, `bin/lucx-acme.sh` |
| `.github/workflows/mutation.yml` | mutate LucX packages only |

### Go

| File | Why |
|---|---|
| `internal/config/config.go` + `_test.go` | `lucxVersion` suffix |
| `internal/database/db.go` | KeepAlive widen, `awg_outbounds`, prune hidden SOCKS |
| `internal/database/model/model.go` | lucx protocols, KeepAliveValue |
| `internal/mtproto/manager.go` | lucx touch |
| `internal/sub/service.go` | GetLink/GetSubs lucx protocols, AWG conf, host, I-fields |
| `internal/sub/controller.go` | `/awg/` routes, Happ |
| `internal/util/link/outbound.go` `ParseLink` | `openflux://` opaque like qwdtt/olcrtc (lucx.313) |
| `internal/web/web.go` | AWG/tunnel/scanguard cadence, stop, upload limit (scanguard hook, lucx.346) |
| `internal/sub/clash_service.go` | kernel AWG clash proxy, mieru clash proxy (`type: mieru`, lucx.362) |
| `internal/sub/sub.go` | AWG sub URL |
| `internal/web/web.go` | AWG/tunnel/scanguard cadence, stop, upload limit (scanguard hook, lucx.346) |
| `internal/web/entity/entity.go` | favicon, log days, Happ ROSCOM, AWG sub URI |
| `internal/web/runtime/local.go` | AWG/sidecar Add/Del/Update |
| `internal/web/job/xray_traffic_job.go` | AWG speed into broadcast; devices broadcast (lucx.342) |
| `internal/web/controller/api.go` | lucx API routes (+ scanguard/cleanip groups, lucx.346/347) |
| `internal/web/controller/inbound.go` | AWG/sidecar save, I-field warn |
| `internal/web/controller/client.go` | awgBody / subBody |
| `internal/web/controller/server.go` | version / geo / cores |
| `internal/web/controller/node.go` | lucx node capability |
| `internal/web/controller/dist.go` | lucx static |
| `internal/web/controller/xray_setting.go` | lucx xray settings |
| `internal/web/service/inbound.go` | AWG/sidecar create/update, deploy gate |
| `internal/web/service/inbound_node.go` | share-only node sync, auto-tag; AnyTLS seed on the reconcile push + `PreserveAuthSeed` over a stale snapshot (lucx.401) |
| `internal/web/runtime/remote.go` | node host check; `SupportsAnytlsUsers` cap lookup (lucx.401) |
| `internal/web/job/node_traffic_sync_job.go` | mark a node dirty while it holds a seedless AnyTLS inbound on an `anytls-users` node (lucx.401) |
| `internal/web/middleware/config_envelope.go` | `anytls-users` appended to `X-3x-Node-Caps` when the AnyTLS binary takes a users file (lucx.401) |
| `internal/web/service/inbound_migration.go` | lucx protocol migrate |
| `internal/web/service/inbound_protocol.go` + `_test.go` | lucx protocol helpers |
| `internal/web/service/inbound_sublink.go` | lucx sub links |
| `internal/web/service/client_crud.go` | one keypair, no IP/key broadcast |
| `internal/web/service/client_inbound_apply.go` | skip UUID / share-only settings |
| `internal/web/service/client_bulk.go` | tunnel field strip |
| `internal/web/service/client_link.go` | lucx link export |
| `internal/web/service/client_lookup.go` | lucx lookup |
| `internal/web/service/client_hwid.go` | HWID request IP + device last IP (lucx.342) |
| `internal/web/service/client_paging.go` | neverLogIps in the slim list (lucx.342) |
| `internal/web/service/xray.go` + `xray_config_inject_test.go` | inject AWG TUN/outbounds |
| `internal/web/service/setting.go` | lucx settings keys |
| `internal/web/service/server.go` `backupSQLite` / `ImportDB` | embed + restore the masking-site files (backup_site_files.go, lucx.313) |
| `internal/web/service/node.go` + `node_contract.go` | lucx node |
| `internal/web/service/port_conflict.go` | lucx transports |
| `internal/web/service/panel/panel.go` + `panel_test.go` | release notes / version |
| `internal/web/service/panel/sponsor.go` | fork sponsor list URL (`AlexeyLCP/lucx-ui` raw) |
| `internal/web/service/tgbot/tgbot_client.go` + `tgbot_send.go` | lucx bot |

### Frontend (HOOK)

| File | Why |
|---|---|
| `frontend/src/schemas/primitives/protocol.ts` | lucx protocol enum |
| `frontend/src/schemas/protocols/inbound/index.ts` | union lucx inbound schemas |
| `frontend/src/schemas/protocols/inbound/wireguard.ts` | lucx keepalive |
| `frontend/src/schemas/client.ts` / `setting.ts` / `xray.ts` / `node.ts` | lucx fields |
| `frontend/src/lib/xray/inbound-defaults.ts` | default AWG/sidecar settings |
| `frontend/src/lib/xray/inbound-link.ts` | genAwgLink / sidecar URIs |
| `frontend/src/lib/xray/link-label.tsx` | lucx labels |
| `frontend/src/lib/xray/protocol-capabilities.ts` | lucx caps |
| `frontend/src/pages/inbounds/form/InboundFormModal.tsx` | one form + lucx tabs |
| `frontend/src/pages/inbounds/form/protocols/index.ts` | export lucx fields |
| `frontend/src/pages/inbounds/list/InboundList.tsx` `RowActions.tsx` `helpers.ts` | lucx list |
| `frontend/src/pages/inbounds/info/InboundInfoModal.tsx` `helpers.ts` | lucx info |
| `frontend/src/pages/inbounds/InboundsPage.tsx` `useInbounds.ts` | lucx page |
| `frontend/src/pages/clients/ClientFormModal.tsx` `ClientQrModal.tsx` `ClientInfoModal.tsx` `ClientsPage.tsx` `wireguardConfig.ts` | AWG QR/.conf |
| `frontend/src/pages/sub/SubPage.tsx` | AMNEZIA / vpn:// |
| `frontend/src/pages/xray/XrayPage.tsx` `balancers/BalancersTab.tsx` `basics/constants.ts` `routing/*` | kernel AWG outbounds + routing |
| `frontend/src/pages/settings/GeneralTab.tsx` | lucx settings |
| `frontend/src/pages/index/GeodataSection.tsx` `VersionModal.tsx` | ROSCOM, lucx version |
| `frontend/src/pages/login/LoginPage.tsx` `LoginPage.css` | lucx login |
| `frontend/src/layouts/AppSidebar.tsx` | Tunnels menu |
| `frontend/src/routes.tsx` | `/panel/tunnels` |
| `frontend/src/routes/panelRoutes.tsx` | LucX pages list (+ `/scanguard`, `/cleanip`, lucx.346/347) |
| `frontend/src/api/queryKeys.ts` `queries/useOutboundTags.ts` | lucx keys (+ `keys.scanguard()`, `keys.cleanIp()`, lucx.346/347) |
| `frontend/src/hooks/useTheme.tsx` `useXraySetting.ts` | Sand/Graphite |
| `frontend/src/hooks/usePageTitle.ts` | masking title |
| `frontend/src/models/status.ts` | lucx status |
| `frontend/src/styles/page-shell.css` `page-cards.css` | lucx chrome |
| `frontend/src/env.d.ts` | lucx env |
| `frontend/src/pages/api-docs/endpoints.ts` | lucx API docs |
| `frontend/src/test/inbound-link.test.ts` `wireguard-client-config.test.ts` `link-label.test.ts` `rule-form-preserve-fields.test.tsx` | lucx tests |

---

## 2 — Overlay **without** HOOK

Origin twins. Merge taking origin deletes these with **no count drop**. Re-apply from `git show our-pre-merge:path`. Wrap new edits in HOOK when touching them.

### Install / CI

| File | Why |
|---|---|
| `update.sh` | `AlexeyLCP/lucx-ui` URLs, sha256 sidecar, AWG after fail2ban, `lucx-acme.sh migrate` (HOOK) |
| `.github/workflows/ci.yml` | lucx CI bits |
| `.github/workflows/smoke.yml` | lucx smoke |
| `.github/dependabot.yml` | lucx ignore/grouping |
| `.gitattributes` `.gitignore` | lucx paths |

### Go

| File | Why |
|---|---|
| `internal/sub/json_service.go` | lucx JSON sub bits |
| `internal/web/service/inbound_amneziawg.go` | lucx patches on userspace AmneziaWG |
| `internal/web/service/inbound_clients.go` | lucx client JSON |
| `internal/web/service/inbound_mtproto.go` | lucx mtproto |
| `internal/web/service/inbound_flow_restore.go` | persistIntendedFlow |
| `internal/web/service/client_wireguard.go` | lucx WG/AWG overlap |
| `internal/amneziawg/params.go` | lucx param bits |
| `internal/amneziawgnet/device.go` | lucx device bits |
| `tools/openapigen/main.go` | lucx OpenAPI fields |

Tests on origin twins (no HOOK): `internal/sub/forwarded_trust_test.go`, `service_amneziawg_test.go`, `json_service_test.go`, `clash_service_test.go`, `service_test.go`; `internal/web/service/node_tag_sync_test.go`, `inbound_amneziawg_test.go`, `inbound_migration_test.go`, `client_attach_test.go`, `client_wireguard_test.go`, `port_conflict_test.go`, and siblings in the same packages. If origin has the test file, keep our extra cases.

### Frontend

| File | Why |
|---|---|
| `frontend/src/pages/inbounds/qr/QrPanel.tsx` | Happ QR 2953 + vpn:// resolve |
| `frontend/src/pages/settings/HappSettingsContent.tsx` | ROSCOM Happ source |
| `frontend/src/pages/settings/SettingsPage.tsx` | Cores tab |
| `frontend/src/pages/settings/SubscriptionFormatsTab.tsx` `SubscriptionGeneralTab.tsx` | AWG sub URI |
| `frontend/src/hooks/useClients.ts` | lucx client fields |
| `frontend/src/lib/xray/inbound-form-adapter.ts` | lucx protocol form |
| `frontend/src/models/dbinbound.ts` `setting.ts` | lucx model fields |
| `frontend/src/pages/clients/amneziawgConfig.ts` | lucx userspace conf |
| `frontend/src/pages/clients/BulkAttachInboundsModal.tsx` `BulkDetachInboundsModal.tsx` | touch-screen pickers (lucx.342) |
| `frontend/src/pages/hosts/HostFormModal.tsx` | modal body height in dvh (lucx.342) |
| `frontend/src/pages/clients/ClientsPage.css` `ClientInfoModal.css` | touch targets, table wrap (lucx.342) |
| `frontend/src/pages/inbounds/info/InboundInfoModal.css` | table wrap on phones (lucx.342) |
| `frontend/src/entries/login.tsx` `entries/subpage.tsx` | touch.css import (lucx.342) |
| `frontend/src/pages/clients/ClientBulkAddModal.tsx` `FilterDrawer.tsx` `SubLinksModal.tsx` | lucx client UI |
| `frontend/src/pages/inbounds/list/InboundStatsModal.tsx` `types.ts` `useInboundColumns.tsx` | lucx columns |
| `frontend/src/pages/index/IndexPage.tsx` `OverviewActionBar.tsx` `PanelUpdateModal.tsx` `PanelUpdateModal.css` | lucx update UI |
| `frontend/src/pages/nodes/NodesPage.tsx` | lucx node capability |
| `frontend/src/layouts/PanelLayout.tsx` `AppSidebar.css` | lucx chrome |
| `frontend/src/main.tsx` | lucx boot |
| `frontend/src/components/command-palette/CommandPalette.tsx` | lucx palette entries (scanner-guard + clean-ip entries are HOOK blocks, lucx.346/347) |
| `frontend/src/schemas/status.ts` | lucx status |
| `frontend/package.json` `vitest.config.ts` `.oxlintrc.json` `.storybook/preview.tsx` | lucx scripts/tests |

### i18n

All 13 `internal/web/translation/*.json` — LucX keys in every locale. No HOOK. Copy new keys from `en-US.json` into the other 12.

---

## 3 — Ours, no origin twin

Keep the directory. Origin will not have these.

| Dir / file | What |
|---|---|
| `internal/awg/` | kernel AWG sidecar |
| `internal/awg/peer_routes{,_linux,_other,_test}.go` | peer LAN routes (issue #126) |
| `internal/lucx/` | tunnel sidecars, kernel WireGuard, geodata, parser, scanner guard (`internal/lucx/scanguard/` — lucx.346) |
| `internal/database/migrate_awg*.go` `migrate_geodata.go` `migrate_naive_inbound.go` `migrate_tunnel_*.go` `repair_tunnel_fields.go` | LucX migrations |
| `internal/database/model/awg_outbound.go` `sidecar_outbound.go` `lenient_json.go` `lenient_json_test.go` | LucX tables + lenient JSON serializer (lucx.342) |
| `internal/util/crypto/nosni.go` + `_test.go` | no-SNI throwaway certificate (lucx.342) |
| `internal/sub/awg_*.go` `roscomvpn.go` `client_ip.go` `service_{awg,naive,qwdtt,trusttunnel}_test.go` `clash_awg_test.go` | LucX sub (`client_ip.go`: HWID device IP behind trustedProxyCIDRs, lucx.344) |
| `internal/web/controller/awg.go` `awg_outbound.go` `lucx.go` `tunnel.go` `sidecar_outbound.go` `kernel_wireguard.go` `wgo.go` `scanguard.go` `cleanip.go` | LucX API |
| `internal/web/job/awg_job.go` `awg_speed_buffer.go` `tunnel_job.go` `log_retention_job.go` `kernel_wireguard_job.go` `scanguard_job.go` | LucX jobs (wgo reconcile lives in kernel_wireguard_job + tunnel_job) |
| `internal/web/favicon/` | panel tab icon |
| `internal/web/service/inbound_lucx.go` `client_awg.go` `awg_*.go` `tunnel.go` `gateway.go` `sidecar_outbound.go` `lucx_online.go` `network_tuning.go` `client_tunnel_creds.go` `kernel_wireguard.go` `kernel_wgosocks_test.go` `backup_site_files{,_test}.go` `scanguard.go` `cleanip.go` | LucX service |
| `internal/web/service/ip_privacy.go` `ip_provider.go` `live_inbounds.go` + their `_test.go` | IP privacy / provider / live inbounds (lucx.342) |
| `internal/sub/sub_site_test.go` `service_anytls_test.go` | lucx sub tests (lucx.342) |
| `internal/sub/json_client_warp.go` + `_test.go`, `internal/util/clientwarp/` | PR #185: client-side WARP in the JSON sub (lucx.342) |
| `internal/web/job/anytls_stats_test.go` `trusttunnel_peruser_test.go` | lucx job tests (lucx.342) |
| `frontend/src/pages/tunnels/` | Tunnels page |
| `frontend/src/pages/scanguard/` | Scanner Guard page (lucx.346) |
| `frontend/src/pages/cleanip/` | Clean IP scanner page (lucx.347) |
| `frontend/src/pages/masking/` | Masking/gateway wizard (self-SNI pair allowed via steal, lucx.349) |
| `frontend/src/components/clients/ClientDevicesCell.tsx` `hooks/useCoarsePointer.ts` `useBodyScrollLock.ts` `styles/touch.css` | Devices column + touch UX (lucx.342) |
| `frontend/src/pages/inbounds/form/protocols/{awg,naive,olcrtc,qwdtt,csqtt,mieru,trusttunnel,anytls,tproxy,cover}.tsx` | lucx forms |
| `frontend/src/pages/xray/awg-outbounds/` `sidecar-outbounds/` | lucx outbound UI |
| `frontend/src/pages/settings/CoresTab.tsx` | sidecar binaries |
| `frontend/src/pages/inbounds/AwgImportBanner.tsx` | AWG import |
| `frontend/src/lib/awg/` `lib/mieru/` `lib/sub/` `lib/xray/awg-*.ts` | lucx libs |
| `frontend/src/api/{awg-import,awg-outbounds,sidecar-outbounds,tunnels,scanguard,cleanip}.ts` | lucx API |
| `frontend/src/schemas/{awg-*,tunnel,sidecar-outbound,scanguard,cleanip}.ts` `protocols/inbound/{awg,naive,wgo,wgosocks,wireguard,…}.ts` `frontend/src/lib/wgo/link.ts` | lucx zod/lib |
| `frontend/src/test/awg-*.ts*` `qwdtt-*.ts` `csqtt-*.ts` `vpnuri.test.ts` `sub-*.ts` `cores-*.tsx` | lucx tests |
| `bin/` | install-awg, check-lucx, pack-sidecars, sourcecraft, lucx-acme (ACME on loopback, :80 forwarded) |
| `third_party/sidecars/` `third_party/patches/` | sidecar blobs |
| `.github/workflows/upstream-watch.yml` | watch origin releases |
| `.sourcecraft/` | Yandex CI |
| `.agents/` `docs/progress.md` `docs/LICENSING.md` | fork docs |
| `sponsors/` | panel sponsor list (Boosty supporters), fed to `panel/sponsor.go` |
| `LICENSE-PolyForm-Noncommercial.txt` | LucX license |

PolyForm vs GPL split: Rule 10 / `docs/LICENSING.md`.

---

## Refresh

- New HOOK on an origin file → pile 1, same commit.
- Patch on an origin file without HOOK → pile 2 **and** wrap it in HOOK if you can.
- New LucX-only file → pile 3 (directory is enough).
