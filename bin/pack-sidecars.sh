#!/bin/bash
# Copyright (c) 2026 LucX-UI Project.
# Licensed under the PolyForm Noncommercial License 1.0.0.
# LucX-UI Component. Free for personal and educational use.
# Commercial use (including VPN resale) requires explicit written permission from the author.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

set -euo pipefail

ARCH="${1:?arch}"
DEST="${2:?dest dir}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CURL_RETRY="--retry 5 --retry-all-errors --retry-delay 3"

fetch() {
    wget -q --tries=5 --waitretry=10 --retry-on-http-error=429,500,502,503 "$@"
}

have() {
    [[ -s "${DEST}/$1" ]]
}

mkdir -p "$DEST"

if ! have "caddy-naive-linux-${ARCH}"; then
    if [[ "$ARCH" == amd64 ]]; then
        fetch -O /tmp/caddy-naive.tar.xz "https://github.com/klzgrad/forwardproxy/releases/download/v2.11.7-naive2/caddy-forwardproxy-naive.tar.xz"
        tar -xJf /tmp/caddy-naive.tar.xz -C /tmp
        mv /tmp/caddy-forwardproxy-naive/caddy "${DEST}/caddy-naive-linux-amd64"
        rm -rf /tmp/caddy-forwardproxy-naive /tmp/caddy-naive.tar.xz
    else
        # xcaddy path: caddy v2.11.9 carries caddyhttp.IdleTimeoutsFromContext,
        # so the naive2 (e747854e) forwardproxy builds against the tag — the
        # same source as the amd64 prebuilt tarball above.
        go install github.com/caddyserver/xcaddy/cmd/xcaddy@v0.4.7
        CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" "$(go env GOPATH)/bin/xcaddy" build v2.11.9 \
            --with github.com/caddyserver/forwardproxy=github.com/klzgrad/forwardproxy@e747854e78743dba85c039b38ed185fb11d93667 \
            --output "${DEST}/caddy-naive-linux-${ARCH}"
    fi
    chmod +x "${DEST}/caddy-naive-linux-${ARCH}"
fi

# PIN: caddy-naive = v2.11.7-naive2 (eMudhra block + read_body_idle stream fix).
# The naive2 tag points at forwardproxy e747854e; pair the client with -5+.

if ! have "naive-client-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) naive_xz="naiveproxy-v154.0.8037.49-5-linux-x64.tar.xz" ;;
        arm64) naive_xz="naiveproxy-v154.0.8037.49-5-linux-arm64.tar.xz" ;;
        *) echo "no naive-client for ${ARCH}" >&2; exit 1 ;;
    esac
    fetch -O "/tmp/${naive_xz}" "https://github.com/klzgrad/naiveproxy/releases/download/v154.0.8037.49-5/${naive_xz}"
    mkdir -p /tmp/naiveclient
    tar -xJf "/tmp/${naive_xz}" -C /tmp/naiveclient
    naive_bin=$(find /tmp/naiveclient -type f -name naive | head -n1)
    mv "$naive_bin" "${DEST}/naive-client-linux-${ARCH}"
    chmod +x "${DEST}/naive-client-linux-${ARCH}"
    rm -rf /tmp/naiveclient "/tmp/${naive_xz}"
fi

# olcRTC core = ghostlane-project/olcrtc v0.18.0 (8e99b6fc), the actively
# maintained fork of archived openlibrecommunity/olcrtc (#157). V0.15.1 ended a
# vk-calls signaling socket gone silent for 30 s so the session rejoins;
# v0.17.0 adds the DION and ktalk providers plus jitsi relay/keepalive fixes;
# v0.18.0 adds the VK Teams (vkteams) guest carrier, /stats refusal reasons and
# stalled-link rejoin. Wire format (OLC2 records, OLVC5 frames), the srv YAML
# schema (mode/auth/room/crypto/net/vp8/sei/video/socks.proxy_*/liveness/debug)
# and the olcrtc:// URI grammar are unchanged from the archived engine, so the
# panel's RenderYAML/ClientURI need no edits. Providers: jitsi, telemost,
# wbstream, salutejazz, vkcalls, mtslink, dion, ktalk, vkteams. go 1.26.3 via
# GOTOOLCHAIN=auto.
if ! have "olcrtc-linux-${ARCH}"; then
    git init -q /tmp/olcrtc
    git -C /tmp/olcrtc remote add origin https://github.com/ghostlane-project/olcrtc.git
    git -C /tmp/olcrtc fetch -q --depth 1 origin 8e99b6fc6fe2d7ac4a57c82471a0ff6eb0060ec9
    git -C /tmp/olcrtc checkout -q FETCH_HEAD
    (
        cd /tmp/olcrtc
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/olcrtc-linux-${ARCH}" ./cmd/olcrtc
    )
    chmod +x "${DEST}/olcrtc-linux-${ARCH}"
    rm -rf /tmp/olcrtc
fi

# Telemt (telemt/telemt). Pin a release commit before publishing binaries;
# the panel keeps it separate from the upstream mtproto/mtg backend.
if ! have "telemt-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) telemt_tgt="x86_64-unknown-linux-musl" ;;
        arm64) telemt_tgt="aarch64-unknown-linux-musl" ;;
        *) echo "no telemt for ${ARCH}" >&2; exit 1 ;;
    esac
    # 3.5.17: strict config keys stay opt-in (general.config_strict), so the
    # panel's rendered TOML keeps loading; adds retry-jitter + Retry-After.
    TELEMT_REF="66708d2866f3f3a4541c4fa67984d408e71a8af4"
    git init -q /tmp/telemt
    git -C /tmp/telemt remote add origin https://github.com/telemt/telemt.git
    git -C /tmp/telemt fetch -q --depth 1 origin "$TELEMT_REF"
    git -C /tmp/telemt checkout -q FETCH_HEAD
    (
        cd /tmp/telemt
        cargo zigbuild --release --target "$telemt_tgt"
        cp "target/${telemt_tgt}/release/telemt" "${DEST}/telemt-linux-${ARCH}"
    )
    chmod +x "${DEST}/telemt-linux-${ARCH}"
    rm -rf /tmp/telemt
fi

# mtproto.zig WEB backend. Pinned release source; legacy tproxy remains the
# default until an operator selects backend=mtproto-zig.
if ! have "mtproto-zig-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) zig_tgt="x86_64-linux" ;;
        arm64) zig_tgt="aarch64-linux" ;;
        *) echo "no mtproto-zig for ${ARCH}" >&2; exit 1 ;;
    esac
    # v1.15.x needs Zig 0.16.0 (build.zig uses the 0.16 Run API). Both matrix
    # jobs run on ubuntu-latest (x86_64) and cross-compile; 0.14.1 stays on PATH.
    ZIG16_DIR="/tmp/zig-0.16.0-mtproto"
    rm -rf "$ZIG16_DIR" && mkdir -p "$ZIG16_DIR"
    fetch -O /tmp/zig16.tar.xz "https://ziglang.org/download/0.16.0/zig-x86_64-linux-0.16.0.tar.xz"
    tar -xJf /tmp/zig16.tar.xz -C "$ZIG16_DIR" --strip-components=1
    ZIG_REF="v1.15.7"
    git init -q /tmp/mtproto-zig
    git -C /tmp/mtproto-zig remote add origin https://github.com/sleep3r/mtproto.zig.git
    git -C /tmp/mtproto-zig fetch -q --depth 1 origin "$ZIG_REF"
    git -C /tmp/mtproto-zig checkout -q FETCH_HEAD
    (
        cd /tmp/mtproto-zig
        "${ZIG16_DIR}/zig" build -Doptimize=ReleaseFast -Dtarget="$zig_tgt"
        cp zig-out/bin/mtproto-proxy "${DEST}/mtproto-zig-linux-${ARCH}"
    )
    chmod +x "${DEST}/mtproto-zig-linux-${ARCH}"
    rm -rf /tmp/mtproto-zig "$ZIG16_DIR" /tmp/zig16.tar.xz
fi

# MasterDNSVPN server (masterking32/MasterDnsVPN, Go). PIN main@7198b45b —
# not unpinned (#127). Panel renders the server TOML + secret; the binary is
# Go std-lib only (no CGO), plain `go build ./cmd/server`.
if ! have "masterdns-linux-${ARCH}"; then
    git init -q /tmp/masterdns
    git -C /tmp/masterdns remote add origin https://github.com/masterking32/MasterDnsVPN.git
    git -C /tmp/masterdns fetch -q --depth 1 origin 7198b45b86c7def2e226e41bcca3eca8ca2ea502
    git -C /tmp/masterdns checkout -q FETCH_HEAD
    (
        cd /tmp/masterdns
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/masterdns-linux-${ARCH}" ./cmd/server
    )
    chmod +x "${DEST}/masterdns-linux-${ARCH}"
    rm -rf /tmp/masterdns
fi

# AIVPN server (infosave2007/aivpn, MIT, rust). PIN v1.3.3 — wire-compatible
# with our v1.2.0 configs (1.3.x keeps the wire format, connection keys and
# server configuration; 1.3.3 changes desktop clients only). 1.3.1 shipped the
# RUSTSEC-2026-0592 URL-parser fix.
# Ships prebuilt: aivpn-server-linux-x86_64 (any glibc x86_64) and
# aivpn-server-linux-aarch64-musl (static).
if ! have "aivpn-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) aivpn_url="https://github.com/infosave2007/aivpn/releases/download/v1.3.3/aivpn-server-linux-x86_64" ;;
        arm64) aivpn_url="https://github.com/infosave2007/aivpn/releases/download/v1.3.3/aivpn-server-linux-aarch64-musl" ;;
        *) echo "no aivpn for ${ARCH}" >&2; exit 1 ;;
    esac
    fetch -O "${DEST}/aivpn-linux-${ARCH}" "${aivpn_url}"
    chmod +x "${DEST}/aivpn-linux-${ARCH}"
fi

# AIVPN masks (MaskProfile JSONs) — the server exits without at least one.
# Vendored from the pinned v1.2.0 release's masks.tar.gz (arch-independent):
# refresh = fetch the pinned release's masks.tar.gz and overwrite
# third_party/sidecars/masks/. They ship in every panel tarball.
mkdir -p "${DEST}/tunnel/aivpn-masks"
cp -f "${ROOT}/third_party/sidecars/masks/"*.json "${DEST}/tunnel/aivpn-masks/"

# OpenFlux exit (p1neappleXpress/OpenFlux). PIN v0.17.1 (f492a1a3) — not
# unpinned main (#148). The .conf contract (Role/Mode/Codec/EncryptionKeyFile/
# CookieStore/URL + [Transport] Type/Priority/URL/Dial/Listen) and the
# openflux://v1 envelope are unchanged from the v0.13.0 pin; v0.14–v0.17 are
# transport-speed and direct-first-carrier work (MTU follows live carriers,
# bounded queues), plus new carriers (mailru, bitrix24) the panel may expose
# later. Bonding in a stored .conf logs "no longer supported" and fails over.
if ! have "openflux-linux-${ARCH}"; then
    git init -q /tmp/openflux
    git -C /tmp/openflux remote add origin https://github.com/p1neappleXpress/OpenFlux.git
    git -C /tmp/openflux fetch -q --depth 1 origin f492a1a33b7581ad8f88118f97e0b866adda3cdc
    git -C /tmp/openflux checkout -q FETCH_HEAD
    (
        cd /tmp/openflux
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/openflux-linux-${ARCH}" .
    )
    chmod +x "${DEST}/openflux-linux-${ARCH}"
    rm -rf /tmp/openflux
fi

# CSQTT rust-server (amurcanov/csqtt). PIN v2.5.0 (fd936ef0) — not unpinned master.
# Needs rustc 1.97.1 + zig + cargo-zigbuild (release.yml installs them).
if ! have "csqtt-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) csqtt_tgt="x86_64-unknown-linux-musl" ;;
        arm64) csqtt_tgt="aarch64-unknown-linux-musl" ;;
        *) echo "no csqtt for ${ARCH}" >&2; exit 1 ;;
    esac
    command -v cargo >/dev/null
    command -v rustup >/dev/null
    command -v zig >/dev/null
    cargo zigbuild --help >/dev/null
    git init -q /tmp/csqtt
    git -C /tmp/csqtt remote add origin https://github.com/amurcanov/csqtt.git
    git -C /tmp/csqtt fetch -q --depth 1 origin fd936ef087c34cc46f26111dc2361f43b8b03c07
    git -C /tmp/csqtt checkout -q FETCH_HEAD
    (
        cd /tmp/csqtt/rust-server
        rustup toolchain install 1.97.1 --profile minimal
        rustup target add "${csqtt_tgt}" --toolchain 1.97.1
        cargo +1.97.1 zigbuild --release --target "${csqtt_tgt}"
        cp "target/${csqtt_tgt}/release/csqtt" "${DEST}/csqtt-linux-${ARCH}"
    )
    chmod +x "${DEST}/csqtt-linux-${ARCH}"
    rm -rf /tmp/csqtt
fi

# MRTT server (ttrroyy/MRTT, GPL-3.0, Go). PIN v2.6 (29b236ef) — not
# unpinned master (Pattern 1o). Panel-managed instance mode (-instance
# -no-nat -no-web -desired); Go 1.26 toolchain < ours, CGO_ENABLED=0.
if ! have "mrtt-linux-${ARCH}"; then
    git init -q /tmp/mrtt
    git -C /tmp/mrtt remote add origin https://github.com/ttrroyy/MRTT.git
    git -C /tmp/mrtt fetch -q --depth 1 origin 29b236efc7180387ea4e12c1c639ccf8fd5a7528
    git -C /tmp/mrtt checkout -q FETCH_HEAD
    (
        cd /tmp/mrtt
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/mrtt-linux-${ARCH}" ./server
    )
    chmod +x "${DEST}/mrtt-linux-${ARCH}"
    rm -rf /tmp/mrtt
fi

# qWDTT (SpaceNeuroX/proxy-turn-vk-android, Go). PIN 81179e54 (v1.5.1) — not
# unpinned; carries our subnet patch (third_party/patches/qwdtt-subnet.patch,
# applies clean to v1.5.1; server/main.go flags unchanged). v1.5.x answers
# VK closing anonymous call joins (02.12.2026): account / VK-Teams guest
# credential paths live in the Go CLIENT, the ./server argv stays the same.
rm -f "${DEST}/qwdtt-linux-${ARCH}"
if ! have "qwdtt-linux-${ARCH}"; then
    git init -q /tmp/qwdtt
    git -C /tmp/qwdtt remote add origin https://github.com/SpaceNeuroX/proxy-turn-vk-android.git
    git -C /tmp/qwdtt fetch -q --depth 1 origin 81179e5476d5a761872479383e82a7404f64beb0
    git -C /tmp/qwdtt checkout -q FETCH_HEAD
    git -C /tmp/qwdtt apply "${ROOT}/third_party/patches/qwdtt-subnet.patch"
    (
        cd /tmp/qwdtt
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/qwdtt-linux-${ARCH}" ./server
    )
    chmod +x "${DEST}/qwdtt-linux-${ARCH}"
    rm -rf /tmp/qwdtt
fi

if ! have "mieru-linux-${ARCH}" || ! have "mieru-client-linux-${ARCH}"; then
    # v3.41.0 (adc9a97a): TCP fragment traffic pattern, UDP retransmit tuning, UDP close data-loss & restart goroutine-leak fixes.
    git clone --depth 1 --branch v3.41.0 https://github.com/enfein/mieru.git /tmp/mieru
    (
        cd /tmp/mieru
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/mieru-linux-${ARCH}" ./cmd/mita
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/mieru-client-linux-${ARCH}" ./cmd/mieru
    )
    chmod +x "${DEST}/mieru-linux-${ARCH}" "${DEST}/mieru-client-linux-${ARCH}"
    rm -rf /tmp/mieru
fi

# LUCX: built from source with the PROXY v1 patch (the stock release can't
# see client IPs behind the SNI gateway). A vendored copy wins, so refresh
# third_party/sidecars/linux-<arch>/trusttunnel-linux-<arch>.gz after a rebuild.
# TrustTunnel endpoint v1.3.1 (client_random_auth_key + subscription URL);
# TrustTunnelClient v1.3.0 stable (TLV deep-link export, tls_profile).
if ! have "trusttunnel-linux-${ARCH}"; then
    bash "${ROOT}/bin/build-trusttunnel.sh" "${ARCH}" "${DEST}"
fi

if ! have "trusttunnel-client-linux-${ARCH}"; then
    case "$ARCH" in
        amd64) ttc_tgz="trusttunnel_client-v1.3.0-linux-x86_64.tar.gz" ;;
        arm64) ttc_tgz="trusttunnel_client-v1.3.0-linux-aarch64.tar.gz" ;;
        *) echo "no trusttunnel-client for ${ARCH}" >&2; exit 1 ;;
    esac
    fetch -O "/tmp/${ttc_tgz}" "https://github.com/TrustTunnel/TrustTunnelClient/releases/download/v1.3.0/${ttc_tgz}"
    mkdir -p /tmp/ttclient
    tar -xzf "/tmp/${ttc_tgz}" -C /tmp/ttclient
    ttc_bin=$(find /tmp/ttclient -type f -name trusttunnel_client | head -n1)
    mv "$ttc_bin" "${DEST}/trusttunnel-client-linux-${ARCH}"
    chmod +x "${DEST}/trusttunnel-client-linux-${ARCH}"
    rm -rf /tmp/ttclient "/tmp/${ttc_tgz}"
fi

# wgobfs — Phobos fork of ClusterM wg-obfuscator (GPL-3.0, C). PIN 82607524
# (release 1.5.0; reactive bump policy). Local packing uses the host cc (or
# WGOBFS_CC); the release workflow cross-builds the musl static via zig —
# see release.yml.
if ! have "wgobfs-linux-${ARCH}"; then
    WGOBFS_PIN=826075248530ba9ec056d3772e7b78cceb428fb0
    git init -q /tmp/phobos
    git -C /tmp/phobos remote add origin https://github.com/Ground-Zerro/Phobos.git
    git -C /tmp/phobos fetch -q --depth 1 origin "${WGOBFS_PIN}"
    git -C /tmp/phobos checkout -q FETCH_HEAD
    if [[ "${WGOBFS_CC:-cc}" == *zig* ]]; then
        sed -i 's/target("avx512f")/target("avx512f,evex512")/' /tmp/phobos/src/phobos-obfuscator/obfuscation.h
    fi
    make -C /tmp/phobos/src/phobos-obfuscator -j"$(nproc)" CC="${WGOBFS_CC:-cc}" STATIC=1 ARCH=lucx-neutral
    cp /tmp/phobos/src/phobos-obfuscator/wg-obfuscator "${DEST}/wgobfs-linux-${ARCH}"
    chmod +x "${DEST}/wgobfs-linux-${ARCH}"
    rm -rf /tmp/phobos
fi

if ! have "anytls-linux-${ARCH}"; then
    overlay="${ROOT}/third_party/patches/anytls-server-main.go.overlay"
    git init -q /tmp/anytls
    git -C /tmp/anytls remote add origin https://github.com/anytls/anytls-go.git
    git -C /tmp/anytls fetch -q --depth 1 origin v0.0.13
    git -C /tmp/anytls checkout -q FETCH_HEAD
    cp "$overlay" /tmp/anytls/cmd/server/main.go
    cp "${ROOT}/third_party/patches/anytls-server-inbound_tcp.go.overlay" /tmp/anytls/cmd/server/inbound_tcp.go
    cp "${ROOT}/third_party/patches/anytls-server-users.go.overlay" /tmp/anytls/cmd/server/users.go
    cp "${ROOT}/third_party/patches/anytls-server-users_test.go.overlay" /tmp/anytls/cmd/server/users_test.go
    (
        cd /tmp/anytls
        # The users-file session registry is sidecar logic the panel never
        # links: run its overlay tests while the patched tree is on disk.
        CGO_ENABLED=0 go test ./cmd/server/
    )
    (
        cd /tmp/anytls
        GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${DEST}/anytls-linux-${ARCH}" ./cmd/server
    )
    chmod +x "${DEST}/anytls-linux-${ARCH}"
    rm -rf /tmp/anytls
fi

# Caddy L4 SNI mux — merged build: l4 routing + forwardproxy (naive/cover
# sites live inside the gateway Caddyfile) + caddylucx l4chan bridge.
# PIN: caddy v2.11.9 (IdleTimeoutsFromContext is in the tag, so forwardproxy
# naive2 e747854e builds against it) + caddy-l4 v0.1.3 (tagged; l4 post-v0.1.2
# fixes: UDP session goroutine leak on shutdown, hijacked-conn prefetch pool,
# proxy_protocol policy pass-through, half_close_timeout, TLS handshake_timeout).
if ! have "caddy-layer4-linux-${ARCH}"; then
    go install github.com/caddyserver/xcaddy/cmd/xcaddy@v0.4.7
    CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" "$(go env GOPATH)/bin/xcaddy" build v2.11.9 \
        --with github.com/mholt/caddy-l4@v0.1.3 \
        --with github.com/caddyserver/forwardproxy=github.com/klzgrad/forwardproxy@e747854e78743dba85c039b38ed185fb11d93667 \
        --with "github.com/lucx-ui/caddylucx=${ROOT}/caddylucx" \
        --output "${DEST}/caddy-layer4-linux-${ARCH}"
    chmod +x "${DEST}/caddy-layer4-linux-${ARCH}"
fi
