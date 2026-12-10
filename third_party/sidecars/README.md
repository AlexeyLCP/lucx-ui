# Tunnel sidecar binaries

gzipped amd64 binaries fetched by `install.sh` / `update.sh` into `/usr/local/x-ui/bin/`.
Not packed into `x-ui-linux-amd64.tar.gz` (SourceCraft 100 MB release cap).

| File | Upstream |
|---|---|
| `caddy-naive-linux-amd64.gz` | klzgrad/forwardproxy `v2.11.7-naive2` |
| `naive-client-linux-amd64.gz` | klzgrad/naiveproxy `v154.0.8037.49-5` |
| `olcrtc-linux-amd64.gz` | ghostlane-project/olcrtc `v0.15.1` (`42dd44d2`) |
| `qwdtt-linux-amd64.gz` | SpaceNeuroX/proxy-turn-vk-android `v1.4.4` (`a296c57e`) `./server` + LucX `qwdtt-subnet.patch` (`10.68.66.1/16`) |
| `mieru-linux-amd64.gz` | enfein/mieru `v3.39.0` mita |
| `mieru-client-linux-amd64.gz` | enfein/mieru `v3.39.0` mieru |
| `trusttunnel-linux-amd64.gz` | TrustTunnel/TrustTunnel `v1.3.0-beta.2` + LucX `trusttunnel-proxy-protocol.patch` (PROXY v1 from loopback peers; `--version` ends in `+lucx.proxy`), built by `bin/build-trusttunnel.sh` |
| `trusttunnel-client-linux-amd64.gz` | TrustTunnel/TrustTunnelClient `v1.3.0-rc.2` |
| `anytls-linux-amd64.gz` | anytls/anytls-go `v0.0.13` `anytls-server` + LucX overlays: `-cert/-key` (`main.go`), `-fallback` (`inbound_tcp.go`) and `-users-file`/`-proxy-protocol`/`-stats` (`users.go`: per-user passwords, real client IP behind the SNI gateway, per-user traffic; a users-file reload closes connections of removed users) |
| `tproxy-linux-amd64` / `mtproxy-linux-amd64` | telegramdesktop/tproxy-server `c8adb8b7` + TelegramMessenger/MTProxy `f36d8af7` — packed by `.github/workflows/release.yml` into the GitHub amd64 tarball (not stored as gz here) |
| `nginx-linux-*` | nginx.org `1.30.5` stream+ssl_preread — built by `bin/pack-sidecars.sh` into the GitHub tarball |
| `masks/*.json` | infosave2007/aivpn `v1.2.0` `masks.tar.gz` (arch-independent MaskProfile JSONs) — the release packs them into every panel tarball at `bin/tunnel/aivpn-masks/`; `aivpn-server` exits without at least one |

`freeturn-linux-{amd64,arm64}` is downloaded by `bin/pack-sidecars.sh` from
`hackdiaz-dev/free-turn-proxy` v5.1.0 and SHA256-verified before packaging.
The upstream HBL `LICENSE` is shipped as `bin/freeturn-LICENSE.txt`; retain it
when redistributing the binary (including the license's kindness-to-bunnies
condition).

Licenses stay with those projects. Refresh from a LucX release tarball:

```bash
python -c "..."  # or extract from x-ui-linux-amd64.tar.gz and gzip -9
```
