#!/bin/bash
# Copyright (c) 2025 LucX-UI Project.
# Licensed under the PolyForm Noncommercial License 1.0.0.
# LucX-UI Component. Free for personal and educational use.
# Commercial use (including VPN resale) requires explicit written permission from the author.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

set -e

# =============================================================================
# LucX-UI: Установка модуля ядра AmneziaWG (DKMS + update-initramfs)
#
# Универсальный скрипт — работает на Debian/Ubuntu/Armbian с любым ядром.
# Обходит проблему "linux-headers-$(uname -r) не найден" через fallback на
# meta-package + предложение reboot если ядро обновилось но не загружено.
# Подход перенят из pumbaX/awg-multi-script (do_install).
#
# Флаги:
#   --force-rebuild       пересобрать даже если SHA уже целевой / модуль загружен
#   --no-kernel-upgrade   не трогать linux-image meta-package (панель / Cores)
#   --uninstall           снять модуль + awg/awg-quick; .conf не трогает
# =============================================================================

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[0;33m'; NC='\033[0m'

# Panel / systemd-run has no TTY. apt + needrestart otherwise hang forever
# on "Restart services?" / conffile prompts — Cores → Rebuild then looks dead.
export DEBIAN_FRONTEND="${DEBIAN_FRONTEND:-noninteractive}"
export NEEDRESTART_MODE="${NEEDRESTART_MODE:-a}"
export NEEDRESTART_SUSPEND="${NEEDRESTART_SUSPEND:-1}"
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:${PATH:-}"

FORCE_REBUILD=0
NO_KERNEL_UPGRADE=0
DO_UNINSTALL=0
for arg in "$@"; do
    case "$arg" in
        --force-rebuild) FORCE_REBUILD=1 ;;
        --no-kernel-upgrade) NO_KERNEL_UPGRADE=1 ;;
        --uninstall) DO_UNINSTALL=1 ;;
        -h|--help)
            echo "Usage: $0 [--force-rebuild] [--no-kernel-upgrade] [--uninstall]"
            exit 0
            ;;
        *)
            echo -e "${RED}Unknown argument: ${arg}${NC}"
            echo "Usage: $0 [--force-rebuild] [--no-kernel-upgrade] [--uninstall]"
            exit 1
            ;;
    esac
done

[[ $EUID -ne 0 ]] && { echo -e "${RED}Запустите с правами root${NC}"; exit 1; }

# Marker file written after a successful DKMS install: the commit SHA the
# module was built from. Compared against AWG_KMOD_PIN (not floating master) —
# unpinned master made every panel update a rebuild and could swap a v3
# netlink ABI under pre-v3 host tools. Bump the pins only after a stand test.
# PACKAGE_VERSION is always "1.0.0" (v1 and v3 alike), so a version string
# cannot discriminate builds.
AWG_MODULE_MARKER="/etc/x-ui/.awg-module-version"
AWG_KMOD_PIN="63ed35de3d3f135b17e8eae0b84949e7700303be"
# Tag of the same commit, stamped into src/version.h before the DKMS build —
# see the stamp comment in the build block.
AWG_KMOD_TAG="v3.1.20261113-02"
# DKMS tree/version name of the pinned build (tarball clone has no .git, so
# the version is the short pin SHA).
AWG_KMOD_DKMS_VER="${AWG_KMOD_PIN:0:12}"
AWG_TOOLS_PIN="ee0f0a9aa34ff0a0da4b3433b9512781cfe02843"

# awg_dkms_versions lists every registered DKMS version of amneziawg, one per
# line. dkms 3.x (Debian 12/13, Ubuntu 24.04+) prints "amneziawg/<ver>, <kernel>,
# ..." while 2.x printed "amneziawg, <ver>, <kernel>, ..." — both shapes must
# parse. A missed version stays registered and `dkms autoinstall` on the next
# kernel upgrade rebuilds it over the current module (rollback after reboot).
awg_dkms_versions() {
    dkms status amneziawg 2>/dev/null | grep -oP 'amneziawg[,/] ?\K[^,]+' | sort -u || true
}

# Prefer a GitHub tarball over `git fetch`. git-smart-HTTP 401 prompts
# Username/Password on a headless install (Igor, 2026-09-02) and then dies.
git_clone_sha() {
    local url="$1" sha="$2" dest="$3"
    local repo tmp
    repo="${url#https://github.com/}"
    repo="${repo%.git}"
    tmp="$(mktemp /tmp/awg-src-XXXXXX.tar.gz)"
    export GIT_TERMINAL_PROMPT=0
    export GIT_ASKPASS=/bin/true
    if command -v curl >/dev/null 2>&1; then
        if curl -fsSL --retry 5 --retry-delay 2 --connect-timeout 20 --max-time 180 \
            -o "$tmp" "https://codeload.github.com/${repo}/tar.gz/${sha}" \
            && tar -tzf "$tmp" >/dev/null 2>&1; then
            rm -rf "$dest"
            mkdir -p "$dest"
            tar -C "$dest" --strip-components=1 -xzf "$tmp"
            rm -f "$tmp"
            return 0
        fi
        if curl -fsSL --retry 5 --retry-delay 2 --connect-timeout 20 --max-time 180 \
            -o "$tmp" "https://github.com/${repo}/archive/${sha}.tar.gz" \
            && tar -tzf "$tmp" >/dev/null 2>&1; then
            rm -rf "$dest"
            mkdir -p "$dest"
            tar -C "$dest" --strip-components=1 -xzf "$tmp"
            rm -f "$tmp"
            return 0
        fi
    fi
    rm -f "$tmp"
    echo -e "${RED}failed to fetch ${repo}@${sha}${NC}" >&2
    return 1
}

uninstall_awg_module() {
    echo -e "${YELLOW}=== Удаление модуля ядра AmneziaWG ===${NC}"
    local conf iface ver
    if command -v awg-quick >/dev/null 2>&1; then
        shopt -s nullglob
        for conf in /etc/amnezia/amneziawg/awg*.conf /etc/amnezia/amneziawg/awgo-*.conf; do
            if grep -qF "# Managed by x-ui - do not edit" "$conf" 2>/dev/null; then
                echo -e "${YELLOW}awg-quick down $(basename "$conf")${NC}"
                awg-quick down "$conf" >/dev/null 2>&1 || true
            fi
        done
        shopt -u nullglob
    fi
    if command -v ip >/dev/null 2>&1; then
        while read -r iface; do
            [[ -n "$iface" ]] || continue
            conf="/etc/amnezia/amneziawg/${iface}.conf"
            if ! grep -qF "# Managed by x-ui - do not edit" "$conf" 2>/dev/null; then
                continue
            fi
            echo -e "${YELLOW}ip link delete ${iface}${NC}"
            ip link delete "$iface" >/dev/null 2>&1 || true
        done < <(ip -o link show 2>/dev/null | awk -F': ' '{print $2}' | cut -d'@' -f1 | grep -E '^(awg[0-9]+|awgo-[0-9]+)$' || true)
    fi
    rmmod amneziawg >/dev/null 2>&1 || true
    if command -v dkms >/dev/null 2>&1; then
        while read -r ver; do
            [[ -n "$ver" ]] || continue
            echo -e "${YELLOW}dkms remove amneziawg/${ver}${NC}"
            dkms remove -m amneziawg -v "$ver" --all >/dev/null 2>&1 || true
        done < <(dkms status amneziawg 2>/dev/null | grep -oP 'amneziawg[,/] ?\K[^,]+' | sort -u || true)
    fi
    rm -rf /usr/src/amneziawg-* /var/lib/dkms/amneziawg
    rm -f /usr/bin/awg /usr/bin/awg-quick \
        /usr/local/bin/awg /usr/local/bin/awg-quick \
        /usr/sbin/awg /usr/sbin/awg-quick \
        /usr/local/sbin/awg /usr/local/sbin/awg-quick
    rm -f /usr/share/man/man8/awg.8 /usr/share/man/man8/awg-quick.8 \
        /usr/local/share/man/man8/awg.8 /usr/local/share/man/man8/awg-quick.8
    rm -f /etc/modules-load.d/amneziawg.conf
    rm -f "$AWG_MODULE_MARKER" /etc/x-ui/.awg-reboot-needed
    rm -f /etc/sysctl.d/99-awg-performance.conf
    sysctl --system >/dev/null 2>&1 || true
    update-initramfs -u -k all >/dev/null 2>&1 || update-initramfs -u >/dev/null 2>&1 || true
    echo -e "${GREEN}=== AWG модуль удалён ===${NC}"
    echo -e "${YELLOW}Конфиги в /etc/amnezia/amneziawg/ не тронуты.${NC}"
    echo -e "${YELLOW}Вернуть: x-ui install-awg   или   bash $0${NC}"
}

if [[ $DO_UNINSTALL -eq 1 ]]; then
    uninstall_awg_module
    exit 0
fi

echo -e "${GREEN}=== Установка модуля ядра AmneziaWG ===${NC}"

# Detect OS
if [[ -f /etc/os-release ]]; then
    source /etc/os-release
    OS_ID=$ID
else
    echo -e "${RED}Не удалось определить ОС (/etc/os-release отсутствует)${NC}"
    exit 1
fi

# awg_tools_stale reports whether the installed awg tools predate AWG 3.1 and
# must be rebuilt. Tools < v3.1 do not parse RandomTrailers / DisableCookies
# and abort awg-quick with "Line unrecognized"; `awg version` prints
# "amneziawg-tools v3.1.20260812 - https://amnezia.org", so anything under 3.1
# (or unparsable, or awg-quick missing) is stale. v3.0 tools still parse HPK.
# Extracted so both the early-exit and the rebuild section share one rule.
awg_tools_stale() {
    if ! command -v awg-quick &>/dev/null; then
        return 0
    fi
    local TOOLS_MAJ TOOLS_MIN
    TOOLS_MAJ=$(awg version 2>/dev/null | grep -oP 'v\K[0-9]+' | head -1 || true)
    TOOLS_MIN=$(awg version 2>/dev/null | grep -oP 'v[0-9]+\.\K[0-9]+' | head -1 || true)
    if [[ "${TOOLS_MAJ:-0}" -lt 3 ]] || { [[ "${TOOLS_MAJ:-0}" -eq 3 ]] && [[ "${TOOLS_MIN:-0}" -lt 1 ]]; }; then
        return 0
    fi
    return 1
}

# Compat for the udp_tunnel ABI change: Linux 7.1.5 changed
# udp_tunnel_sock_release / setup_udp_tunnel_sock from struct socket * to
# struct sock *, but distros backport the new ABI BELOW that version — the
# version-gated macro in the tree then mis-decodes struct sock * again
# (Igor, Ubuntu generic 7.0.0-38: "expected 'struct sock *' but argument is
# of type 'struct socket *'"). Replace the LINUX_VERSION_CODE-gated macro
# pair in compat/compat.h with a compile-time signature probe (PR #218
# style); call sites in socket.c already pass struct sock *.
apply_udp_tunnel_abi_compat() {
    local f="${1:-compat/compat.h}"
    if grep -qF 'wg_setup_udp_tunnel_sock' "$f" 2>/dev/null; then
        echo -e "${GREEN}udp_tunnel ABI wrappers already in tree — skip.${NC}"
        return 0
    fi
    if ! command -v python3 >/dev/null 2>&1; then
        echo -e "${YELLOW}python3 нет — патч udp_tunnel ABI пропущен (ядра с backport-ABI не соберутся).${NC}"
        return 0
    fi
    echo -e "${YELLOW}Патч udp_tunnel ABI (детект сигнатуры вместо версии)...${NC}"
    python3 - "$f" <<'PY'
import sys
path = sys.argv[1]
text = open(path, encoding="utf-8", errors="surrogateescape").read()
needle = """\
#if LINUX_VERSION_CODE < KERNEL_VERSION(7, 1, 5)
#include <net/udp_tunnel.h>
#if !(defined(UTS_UBUNTU_RELEASE_ABI) && LINUX_VERSION_CODE >= KERNEL_VERSION(7, 0, 0) && UTS_UBUNTU_RELEASE_ABI >= 38)
#define setup_udp_tunnel_sock(net, sk, sock_cfg) setup_udp_tunnel_sock(net, sk->sk_socket, sock_cfg)
#endif
#define udp_tunnel_sock_release(sk) udp_tunnel_sock_release(sk->sk_socket)
#endif
"""
dispatch = """\
/*
 * Linux 7.1.5 changed udp_tunnel_sock_release()/setup_udp_tunnel_sock() from
 * struct socket * to struct sock *, but distros backport the new ABI below
 * that version (Ubuntu generic 7.0.0-38, Debian 13 7.1.7+deb13), so
 * LINUX_VERSION_CODE cannot detect it. Probe the real signature at compile
 * time instead; call sites in socket.c already pass struct sock *.
 * From amneziawg-linux-kernel-module PR #218, adapted. LucX-UI patch.
 */
#if LINUX_VERSION_CODE < KERNEL_VERSION(7, 1, 5)
#include <net/udp_tunnel.h>

static inline void wg_udp_tunnel_sock_release(struct sock *sk)
{
	if (__builtin_types_compatible_p(typeof(&udp_tunnel_sock_release), void (*)(struct sock *)))
		((void (*)(struct sock *))udp_tunnel_sock_release)(sk);
	else
		((void (*)(struct socket *))udp_tunnel_sock_release)(sk->sk_socket);
}

static inline void wg_setup_udp_tunnel_sock(struct net *net, struct sock *sk,
					    struct udp_tunnel_sock_cfg *cfg)
{
	if (__builtin_types_compatible_p(typeof(&setup_udp_tunnel_sock),
					 void (*)(struct net *, struct sock *, struct udp_tunnel_sock_cfg *)))
		((void (*)(struct net *, struct sock *, struct udp_tunnel_sock_cfg *))setup_udp_tunnel_sock)(net, sk, cfg);
	else
		((void (*)(struct net *, struct socket *, struct udp_tunnel_sock_cfg *))setup_udp_tunnel_sock)(net, sk->sk_socket, cfg);
}

/* Macros come AFTER the wrapper bodies: inside a wrapper the raw symbol
 * must still resolve to the real kernel function, not to itself. */
#define setup_udp_tunnel_sock(net, sk, sock_cfg) wg_setup_udp_tunnel_sock(net, sk, sock_cfg)
#define udp_tunnel_sock_release(sk) wg_udp_tunnel_sock_release(sk)
#endif
"""
if needle not in text:
    sys.stderr.write("udp_tunnel ABI: version-gated block not found in compat.h\n")
    sys.exit(1)
open(path, "w", encoding="utf-8", errors="surrogateescape").write(text.replace(needle, dispatch, 1))
PY
}

# True when the kernel headers already declare timer_delete(). A static
# wrapper then conflicts (Ubuntu 22.04 5.15.0-194). Older 5.15 (0-82) has
# no declaration and needs the del_timer wrap.
kernel_declares_timer_delete() {
    local kver="${1:-$(uname -r)}"
    local hdr="/lib/modules/${kver}/build/include/linux/timer.h"
    [[ -f "$hdr" ]] && grep -qE 'timer_delete[[:space:]]*\(' "$hdr"
}

# Upstream compat skips timer_delete() on ISUBUNTU2204, assuming a 5.15
# backport. 5.15.0-82-generic has none → implicit declaration, DKMS fails.
# Drop that exception only when this kernel's headers do not declare it.
# 5.15.0-194 and 5.4.0-216 do declare it; a static wrapper conflicts.
apply_timer_delete_compat() {
    local f="${1:-compat/compat.h}"
    local kver="${2:-$(uname -r)}"
    if [[ ! -f "$f" ]]; then
        return 0
    fi
    if kernel_declares_timer_delete "$kver"; then
        echo -e "${GREEN}timer_delete есть в заголовках ${kver} — обёртку не ставим.${NC}"
        return 0
    fi
    if ! grep -qF 'KERNEL_VERSION(6, 1, 91) && !defined(ISUBUNTU2004) && !defined(ISUBUNTU2204)' "$f"; then
        echo -e "${GREEN}timer_delete compat already patched — skip.${NC}"
        return 0
    fi
    echo -e "${YELLOW}Патч timer_delete (ядро ${kver} без timer_delete)...${NC}"
    sed -i 's/KERNEL_VERSION(6, 1, 91) && !defined(ISUBUNTU2004) && !defined(ISUBUNTU2204) && !defined(ISRHEL9)/KERNEL_VERSION(6, 1, 91) \&\& !defined(ISUBUNTU2004) \&\& !defined(ISRHEL9)/' "$f"
}

# AWG 3 header protection needs the ChaCha library API
# (chacha_init / chacha20_crypt on u32 state). That API exists from Linux 5.5.
# 5.4 (Ubuntu 20.04) still ships the skcipher header, so the <6.16 struct
# wrapper calls functions that are not there → DKMS dies in main.o.
# Zinc is built into the module on kernels < 5.10, which covers < 5.5.
# Upstream PR amnezia-vpn/amneziawg-linux-kernel-module#244. No-op once merged.
apply_chacha_lib_compat() {
    local f="${1:-compat/compat.h}"
    if [[ ! -f "$f" ]]; then
        return 0
    fi
    if grep -qF 'CHACHA20_CONSTANT_EXPA' "$f" 2>/dev/null; then
        echo -e "${GREEN}chacha library compat already in tree — skip.${NC}"
        return 0
    fi
    if ! grep -qF '(chacha_init)(state->x, key, iv)' "$f" 2>/dev/null; then
        echo -e "${GREEN}chacha library wrappers absent — skip.${NC}"
        return 0
    fi
    if ! command -v python3 >/dev/null 2>&1; then
        echo -e "${YELLOW}python3 нет — патч chacha library пропущен (ядра < 5.5 не соберутся).${NC}"
        return 0
    fi
    echo -e "${YELLOW}Патч chacha library (ядро < 5.5, PR #244)...${NC}"
    python3 - "$f" <<'PY'
import sys
path = sys.argv[1]
text = open(path, encoding="utf-8", errors="surrogateescape").read()
old = """\
static inline void __compat_chacha_init(struct chacha_state *state,
					const u32 *key,
					const u8 *iv)
{
	(chacha_init)(state->x, key, iv);
}
#define chacha_init(state, key, iv) __compat_chacha_init((state), (key), (iv))

static inline void __compat_chacha20_crypt(struct chacha_state *state,
					       u8 *dst, const u8 *src,
					       unsigned int bytes)
{
	(chacha20_crypt)(state->x, dst, src, bytes);
}
#define chacha20_crypt(s, d, src, b) __compat_chacha20_crypt((s),(d),(src),(b))
"""
new = """\
#if LINUX_VERSION_CODE < KERNEL_VERSION(5, 5, 0)
#include <linux/string.h>
#include <zinc/chacha20.h>
static inline void __compat_chacha_init(struct chacha_state *state,
					const u32 *key,
					const u8 *iv)
{
	state->x[0] = CHACHA20_CONSTANT_EXPA;
	state->x[1] = CHACHA20_CONSTANT_ND_3;
	state->x[2] = CHACHA20_CONSTANT_2_BY;
	state->x[3] = CHACHA20_CONSTANT_TE_K;
	state->x[4] = key[0];
	state->x[5] = key[1];
	state->x[6] = key[2];
	state->x[7] = key[3];
	state->x[8] = key[4];
	state->x[9] = key[5];
	state->x[10] = key[6];
	state->x[11] = key[7];
	state->x[12] = get_unaligned_le32(iv + 0);
	state->x[13] = get_unaligned_le32(iv + 4);
	state->x[14] = get_unaligned_le32(iv + 8);
	state->x[15] = get_unaligned_le32(iv + 12);
}
static inline void __compat_chacha20_crypt(struct chacha_state *state,
					       u8 *dst, const u8 *src,
					       unsigned int bytes)
{
	struct chacha20_ctx ctx;

	memcpy(ctx.state, state->x, sizeof(ctx.state));
	chacha20(&ctx, dst, src, bytes, DONT_USE_SIMD);
	memcpy(state->x, ctx.state, sizeof(ctx.state));
}
#else
static inline void __compat_chacha_init(struct chacha_state *state,
					const u32 *key,
					const u8 *iv)
{
	(chacha_init)(state->x, key, iv);
}
static inline void __compat_chacha20_crypt(struct chacha_state *state,
					       u8 *dst, const u8 *src,
					       unsigned int bytes)
{
	(chacha20_crypt)(state->x, dst, src, bytes);
}
#endif
#define chacha_init(state, key, iv) __compat_chacha_init((state), (key), (iv))
#define chacha20_crypt(s, d, src, b) __compat_chacha20_crypt((s),(d),(src),(b))
"""
if old not in text:
    sys.stderr.write("chacha library ABI: wrapper block not found\n")
    sys.exit(1)
open(path, "w", encoding="utf-8", errors="surrogateescape").write(text.replace(old, new, 1))
PY
}

# 6.19 compat includes <crypto/blake2s.h> for the state/arg rename. On
# kernels < 5.10 Zinc still builds blake2s.o; Ubuntu 20.04 5.4.0-216 also
# ships the kernel header → redefinition. Skip the kernel include when Zinc
# owns blake2s. cookie.c still compiles via zinc/blake2s.h + blake2s_ctx alias.
apply_blake2s_zinc_compat() {
    local f="${1:-compat/compat.h}"
    if [[ ! -f "$f" ]]; then
        return 0
    fi
    if grep -A4 'KERNEL_VERSION(6, 19, 0)' "$f" 2>/dev/null | grep -qF 'KERNEL_VERSION(5, 10, 0)'; then
        echo -e "${GREEN}blake2s zinc include already patched — skip.${NC}"
        return 0
    fi
    if ! grep -qF '#include <crypto/blake2s.h>' "$f" 2>/dev/null; then
        echo -e "${GREEN}blake2s kernel include absent — skip.${NC}"
        return 0
    fi
    if ! command -v python3 >/dev/null 2>&1; then
        echo -e "${YELLOW}python3 нет — патч blake2s zinc пропущен (ядра < 5.10 + backported blake2s не соберутся).${NC}"
        return 0
    fi
    echo -e "${YELLOW}Патч blake2s include (Zinc vs kernel header на < 5.10)...${NC}"
    python3 - "$f" <<'PY'
import sys
path = sys.argv[1]
text = open(path, encoding="utf-8", errors="surrogateescape").read()
old = """\
#if LINUX_VERSION_CODE < KERNEL_VERSION(6, 19, 0)
#include <crypto/blake2s.h>
#define blake2s_ctx blake2s_state
"""
new = """\
#if LINUX_VERSION_CODE < KERNEL_VERSION(6, 19, 0)
#if LINUX_VERSION_CODE >= KERNEL_VERSION(5, 10, 0)
#include <crypto/blake2s.h>
#endif
#define blake2s_ctx blake2s_state
"""
if old not in text:
    sys.stderr.write("blake2s zinc: include block not found\n")
    sys.exit(1)
open(path, "w", encoding="utf-8", errors="surrogateescape").write(text.replace(old, new, 1))
PY
}

# Skip DKMS/kernel when the installed module SHA already matches AWG_KMOD_PIN
# (lucx.145/153). --force-rebuild (Cores / x-ui install-awg) bypasses.
# No network + module already present → do not force a reinstall.
AWG_NEED_MODULE=1
if [[ $FORCE_REBUILD -eq 0 ]]; then
    INSTALLED_AWG_SHA=""
    [[ -f "$AWG_MODULE_MARKER" ]] && INSTALLED_AWG_SHA=$(tr -d '[:space:]' < "$AWG_MODULE_MARKER" 2>/dev/null)
    if [[ -n "$INSTALLED_AWG_SHA" && "$INSTALLED_AWG_SHA" == "$AWG_KMOD_PIN" ]]; then
        AWG_NEED_MODULE=0
    fi
    # lucx.343: a matching marker proves the pin, not the artifact — hosts whose
    # last build predates the version.h sed below keep the frozen upstream
    # stamp (live: marker 4569c4c with an 0812 .ko) and would skip forever.
    if [[ $AWG_NEED_MODULE -eq 0 ]]; then
        # Signed modules (MOK/secure boot) install as bare amneziawg.ko (#261).
        KO=$(find "/lib/modules/$(uname -r)/updates/dkms" -name 'amneziawg.ko' -o -name 'amneziawg.ko.*' 2>/dev/null | head -1)
        STAMP=$(modinfo -F version "$KO" 2>/dev/null | head -1)
        if [[ -n "$KO" && "$STAMP" != "${AWG_KMOD_TAG#v}" ]]; then
            echo -e "${YELLOW}Артефакт /lib/modules помечен '${STAMP:-?}' вместо ${AWG_KMOD_TAG#v} — пересборка.${NC}"
            AWG_NEED_MODULE=1
        fi
    fi
    # A stale DKMS version (left registered by an older script that missed the
    # dkms 3.x "name/version" output) would be rebuilt by dkms autoinstall on
    # the next kernel upgrade and overwrite the target module. Run the build
    # path once so it retires every other version.
    if [[ $AWG_NEED_MODULE -eq 0 ]] && command -v dkms >/dev/null 2>&1; then
        STALE_DKMS_VER=$(awg_dkms_versions | grep -vxF "$AWG_KMOD_DKMS_VER" | head -1 || true)
        if [[ -n "$STALE_DKMS_VER" ]]; then
            echo -e "${YELLOW}Найдена устаревшая версия DKMS amneziawg/${STALE_DKMS_VER} — пересборка для её удаления.${NC}"
            AWG_NEED_MODULE=1
        fi
    fi
    if [[ $AWG_NEED_MODULE -eq 0 ]] && ! awg_tools_stale; then
        echo -e "${GREEN}Модуль amneziawg уже целевой (${INSTALLED_AWG_SHA:0:12}) — пропуск.${NC}"
        modprobe amneziawg 2>/dev/null || true
        exit 0
    fi
    if [[ $AWG_NEED_MODULE -eq 0 ]]; then
        echo -e "${YELLOW}Тулзы awg устарели (< v3.1) — обновляем (модуль не пересобираем).${NC}"
    fi
fi

# 1. Install build dependencies
echo -e "${GREEN}Установка сборочных зависимостей...${NC}"
apt-get update -qq

# Core build tools + DKMS. Module and tools come from GitHub TARBALLS
# (git_clone_sha), so git itself is not needed on the host. Small utilities
# kept: net-tools (upstream x-ui.sh menu uses netstat when present), curl,
# python3 (compat patches), ca-certificates. Dropped vs the pumbaX list:
# git, qrencode, bc, unzip, gnupg — nothing in this script or the panel
# calls them (gnupg for the postgres repo path is installed by install.sh).
# CRITICAL deps go in their own apt call (lucx.70): apt is all-or-nothing per
# invocation, so one unavailable optional package used to abort the whole
# transaction and leave dkms missing → "dkms: command not found" at `dkms
# build` (line ~232). Optional utilities stay best-effort and never block.
apt-get install -y -q \
    build-essential dkms libmnl-dev pkg-config python3 curl ca-certificates \
    2>/dev/null || true
apt-get install -y -q \
    curl python3 net-tools ca-certificates \
    2>/dev/null || true

# Fail early with a clear message when the critical toolchain is genuinely
# absent (no network / no repo) instead of dying later at `dkms build` with a
# bare "dkms: command not found". If dkms/make/gcc already exist from a
# previous run we proceed even when apt itself failed.
if ! command -v dkms >/dev/null 2>&1 || ! command -v make >/dev/null 2>&1 || ! command -v gcc >/dev/null 2>&1; then
    echo -e "${RED}dkms/build-essential не установились (нет сети или репозитория).${NC}"
    echo -e "${RED}Вручную: apt-get update && apt-get install -y build-essential dkms libmnl-dev pkg-config${NC}"
    echo -e "${RED}затем:  bash bin/install-awg-module.sh${NC}"
    exit 1
fi

# openresolv НЕ ставим. Наш рендерер не пишет DNS= в .conf (client_conf.go /
# manager.go), значит awg-quick не зовёт resolvconf вообще. При этом на
# Debian 12+ openresolv конфликтует с systemd-resolved: apt удаляет resolved
# и libnss-resolve, /etc/resolv.conf остаётся висячей ссылкой на
# /run/systemd/resolve/resolv.conf → системный DNS полностью падает
# (воспроизведено тестером на чистом Debian 13). Не ре-анимировать эту
# установку без отдельного разговора.

# systemd-resolved — на Debian 13+ resolvconf symlink указывает на
# systemd-resolved backend, но сам сервис может быть не enabled. Тогда
# awg-quick up с DNS= падает с "Failed to set DNS configuration: Unit
# dbus-org.freedesktop.resolve1.service not found" → интерфейс откатывается
# → reconcile failed every 10s (поймано тестером VladufQa на awgo-3).
# Enable сервис если он установлен; openresolv выше намеренно НЕ ставится.
if systemctl list-unit-files 2>/dev/null | grep -q systemd-resolved; then
    systemctl enable --now systemd-resolved 2>/dev/null && \
        echo -e "${GREEN}systemd-resolved enabled (resolvconf backend)${NC}" || true
fi

# iptables — PostUp панели ставит MASQUERADE/FORWARD через iptables.
# На Debian 13+ iptables отсутствует из коробки (только nftables), и
# awg-quick up падает с "iptables: command not found" (exit 127) — интерфейс
# вообще не поднимается. Пакет iptables ставит shim над nf_tables, наши
# правила работают через него прозрачно.
apt-get install -y -q iptables 2>/dev/null || echo -e "${YELLOW}iptables не установлен — kernel NAT (PostUp) будет падать${NC}"

# 1b. Network performance tuning — VPN tunnels (AWG + WireGuard) suffer from
# asymmetric upload throughput when the kernel TCP buffers are left at the
# Linux default (208 KB). A 100 Mbps residential uplink can only push ~1-2
# Mbps through an AWG tunnel with default rmem/wmem because the TCP send
# window never grows large enough to keep the pipe full under the per-packet
# crypto + obfuscation overhead. Raising the buffers to 64 MB lets TCP scale
# the window to the BDP and recover the full uplink rate (measured: upload
# went from 1 Mbps to 9 Mbps on a 100/10 Mbps link after this tuning).
# BBR + fq qdisc are also required (BBR for congestion control that doesn't
# back off on packet loss from obfuscation padding; fq for flow isolation).
# This mirrors the recommendation in amneziawg-go issue #112 and the
# WireGuard performance community consensus.
SYSCTL_FILE="/etc/sysctl.d/99-awg-performance.conf"
cat > "$SYSCTL_FILE" <<'SYSCTL'
# AWG / WireGuard performance tuning — large TCP buffers for VPN throughput.
# Default Linux rmem/wmem (208 KB) caps upload at ~1-2 Mbps through AWG.
# See amneziawg-go issue #112 and LucX-UI lucx.45.
net.core.rmem_max = 67108864
net.core.wmem_max = 67108864
net.core.rmem_default = 262144
net.core.wmem_default = 262144
net.core.netdev_max_backlog = 5000
net.ipv4.tcp_rmem = 4096 87380 67108864
net.ipv4.tcp_wmem = 4096 65536 67108864
# BBR congestion control + fq queue discipline — BBR doesn't back off on
# obfuscation-induced packet loss; fq isolates flows so one speedtest doesn't
# starve the AWG keepalive. These are no-ops if already set (idempotent).
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
SYSCTL
sysctl --system >/dev/null 2>&1 || sysctl -p "$SYSCTL_FILE" >/dev/null 2>&1 || true
echo -e "${GREEN}Network performance tuning applied (BBR + fq + 64MB TCP buffers)${NC}"

# 2. Install kernel headers — универсальная логика с fallback
RUNNING_KERNEL=$(uname -r)
echo -e "${GREEN}Ядро: ${RUNNING_KERNEL}${NC}"

# Сначала пробуем точный пакет headers для текущего ядра
if [[ ! -d "/lib/modules/${RUNNING_KERNEL}/build" ]]; then
    echo -e "${GREEN}Установка linux-headers для ${RUNNING_KERNEL}...${NC}"
    apt-get install -y -q "linux-headers-${RUNNING_KERNEL}" 2>/dev/null || true
fi

# Meta upgrade — only when the RUNNING kernel has no headers and the exact
# headers package did not appear. DKMS needs headers only, but a reboot must
# reach a kernel the module was built for: install the headers meta first
# (small), then the VERSIONED image for the kernel the headers target.
# linux-image-<krel> has no linux-firmware Depends, unlike the
# linux-image-generic meta which drags firmware + modules-extra + microcode
# (~792 MB on a clean Ubuntu 24.04 — report Mr. Zaic, 2026-12-02). The full
# meta stays as the fallback when the versioned image is unavailable.
# Kernel is touched only on a rebuild due (AWG_NEED_MODULE) — matches lucx.58.
# --no-kernel-upgrade: Cores must not pull a new linux-image. Never fatal.
if [[ $NO_KERNEL_UPGRADE -eq 0 && $AWG_NEED_MODULE -eq 1 && ! -d "/lib/modules/${RUNNING_KERNEL}/build" ]]; then
    echo -e "${YELLOW}Headers для текущего ядра недоступны — пробуем headers meta...${NC}"
    case "$OS_ID" in
        debian)  HDR_META="linux-headers-amd64";  IMG_META="linux-image-amd64"  ;;
        armbian) HDR_META="";                     IMG_META="" ;;
        *)       HDR_META="linux-headers-generic"; IMG_META="linux-image-generic" ;;
    esac
    if [[ -n "$HDR_META" ]] && apt-get install -y -q "$HDR_META" 2>/dev/null; then
        NEW_K=""
        for d in $(ls -1 /lib/modules 2>/dev/null | sort -rV); do
            if [[ -d "/lib/modules/$d/build" ]]; then NEW_K="$d"; break; fi
        done
        if [[ -n "$NEW_K" && "$NEW_K" != "$RUNNING_KERNEL" ]] \
            && apt-get install -y -q "linux-image-${NEW_K}" 2>/dev/null; then
            echo -e "${GREEN}Ядро обновлено до ${NEW_K} (точный image, без firmware).${NC}"
        elif [[ -n "$IMG_META" ]]; then
            echo -e "${YELLOW}Точный linux-image-${NEW_K:-?} недоступен — пробуем meta ${IMG_META} (тянет firmware)...${NC}"
            apt-get install -y -q "$IMG_META" 2>/dev/null || \
                echo -e "${YELLOW}Не удалось обновить ядро — работаем на текущем${NC}"
        fi
    elif [[ -n "$IMG_META" ]]; then
        apt-get install -y -q "$IMG_META" "$HDR_META" 2>/dev/null || \
            echo -e "${YELLOW}Не удалось обновить ядро (meta-package) — работаем на текущем${NC}"
    else
        echo -e "${YELLOW}Авто-апгрейд ядра для ${OS_ID} не поддерживается — пропущен${NC}"
    fi
elif [[ $NO_KERNEL_UPGRADE -eq 1 && ! -d "/lib/modules/${RUNNING_KERNEL}/build" ]]; then
    echo -e "${YELLOW}Авто-апгрейд ядра пропущен (--no-kernel-upgrade)${NC}"
fi

# Если точный пакет не найден — fallback на meta-package
if [[ ! -d "/lib/modules/${RUNNING_KERNEL}/build" ]]; then
    echo -e "${YELLOW}Точные headers не найдены, пробуем meta-package...${NC}"
    case "$OS_ID" in
        ubuntu|debian|linuxmint|raspbian)
            apt-get install -y -q linux-headers-generic 2>/dev/null || \
            apt-get install -y -q linux-headers-amd64 2>/dev/null || \
            apt-get install -y -q linux-headers-generic-hwe-22.04 2>/dev/null || true
            ;;
        armbian)
            apt-get install -y -q linux-headers-current-sunxi 2>/dev/null || \
            apt-get install -y -q linux-headers-current-rockchip 2>/dev/null || \
            apt-get install -y -q linux-headers-current-arm64 2>/dev/null || true
            ;;
        *)
            apt-get install -y -q linux-headers-amd64 2>/dev/null || \
            apt-get install -y -q linux-headers-generic 2>/dev/null || true
            ;;
    esac
fi

# If headers for the RUNNING kernel are still missing, DO NOT reboot here
# (lucx.122). Mid-script reboot aborted install.sh and forced a second run.
# Build for every kernel that already has headers; mark reboot-needed so
# install.sh/update.sh can finish the panel and reboot once at the end.
AWG_REBOOT_FLAG="/etc/x-ui/.awg-reboot-needed"
rm -f "$AWG_REBOOT_FLAG" 2>/dev/null || true
if [[ ! -d "/lib/modules/${RUNNING_KERNEL}/build" ]]; then
    NEWEST_HEADERS=$(ls -d /lib/modules/*/build 2>/dev/null | sort -V | tail -1)
    if [[ -n "$NEWEST_HEADERS" ]]; then
        NEWEST_KERNEL=$(basename "$(dirname "$NEWEST_HEADERS")")
        echo -e "${YELLOW}Headers for running kernel ${RUNNING_KERNEL} missing; found ${NEWEST_KERNEL}.${NC}"
        echo -e "${YELLOW}Building AWG for installed kernels with headers; reboot deferred to end of install/update.${NC}"
        mkdir -p "$(dirname "$AWG_REBOOT_FLAG")"
        echo "${NEWEST_KERNEL}" > "$AWG_REBOOT_FLAG"
    else
        echo -e "${RED}Заголовки ядра для ${RUNNING_KERNEL} не найдены.${NC}"
        echo -e "${YELLOW}Попробуй: apt-get install linux-headers-${RUNNING_KERNEL}${NC}"
        echo -e "${YELLOW}Или обнови ядро: apt-get install linux-image-amd64 && reboot${NC}"
        exit 1
    fi
else
    echo -e "${GREEN}Заголовки ядра: OK${NC}"
fi

# 3. Build and install kernel module via DKMS.
#    Version = the git tag/SHA of the exact commit built. Upstream hardcodes
#    PACKAGE_VERSION="1.0.0" / WIREGUARD_VERSION=1.0.0 in EVERY release (the
#    GitHub tags v1.0.20260611…v3.0.20260731 never reach the module build),
#    so the git-describe string stamped into DKMS here is the only record of
#    what the tree contains; the full commit SHA goes to the marker file for
#    update.sh's rebuild gate (a version string cannot discriminate v1 from
#    v3 — the module version literally starts with 1.0 on both).
#    Build-first-safe: the NEW tree is compiled while the running module is
#    still loaded; only a successful build swaps (unload old, retire the old
#    DKMS tree, install new). A failed build leaves the host on its existing
#    module — never module-less (the old rmmod-first order could strand a
#    host without amneziawg when the new build failed).
if [[ $AWG_NEED_MODULE -eq 1 ]]; then
    echo -e "${GREEN}Сборка модуля ядра из исходников (pin ${AWG_KMOD_PIN:0:12})...${NC}"
    KERNEL_MOD_DIR="/tmp/amneziawg-kmod-$$"
    git_clone_sha "https://github.com/amnezia-vpn/amneziawg-linux-kernel-module.git" "$AWG_KMOD_PIN" "$KERNEL_MOD_DIR" || {
        echo -e "${RED}Не удалось клонировать amneziawg-linux-kernel-module @ ${AWG_KMOD_PIN:0:12}${NC}"
        exit 1
    }
    cd "$KERNEL_MOD_DIR/src"

    if [[ -d "$KERNEL_MOD_DIR/.git" ]]; then
        MOD_VER=$(git describe --tags --always --dirty 2>/dev/null || echo "${AWG_KMOD_DKMS_VER}")
        MOD_SHA=$(git rev-parse HEAD 2>/dev/null || echo "$AWG_KMOD_PIN")
    else
        MOD_VER="${AWG_KMOD_DKMS_VER}"
        MOD_SHA="$AWG_KMOD_PIN"
    fi
    # Every registered version except the one we are about to install; the swap
    # retires all of them. Old versions left registered are rebuilt by
    # `dkms autoinstall` on the next kernel upgrade and overwrite the new
    # module (rollback after reboot).
    OLD_DKMS_VERS=$(awg_dkms_versions | grep -vxF "$MOD_VER" || true)

    apply_udp_tunnel_abi_compat compat/compat.h || \
        echo -e "${YELLOW}Патч udp_tunnel ABI не применился — продолжаем (backport-ABI не соберётся).${NC}"
    # Prefer the running kernel; if its headers are missing (meta-upgrade
    # already pulled a newer image), build for the first kernel that has
    # headers so install can finish without a mid-script reboot (lucx.122).
    BUILD_K="$(uname -r)"
    if [[ ! -d "/lib/modules/${BUILD_K}/build" ]]; then
        for KERN in $(ls -1 /lib/modules 2>/dev/null); do
            if [[ -d "/lib/modules/$KERN/build" ]]; then
                BUILD_K="$KERN"
                break
            fi
        done
    fi
    apply_timer_delete_compat compat/compat.h "$BUILD_K" || \
        echo -e "${YELLOW}Патч timer_delete не применился — Ubuntu 22.04 5.15 может не собраться.${NC}"
    apply_chacha_lib_compat compat/compat.h || \
        echo -e "${YELLOW}Патч chacha library не применился — ядра < 5.5 могут не собраться.${NC}"
    apply_blake2s_zinc_compat compat/compat.h || \
        echo -e "${YELLOW}Патч blake2s zinc не применился — Ubuntu 20.04 5.4 может не собраться.${NC}"

    # Upstream froze WIREGUARD_VERSION "3.1.20260812" in src/version.h on every
    # tag from 0812 through 0906 (v3.1.20261113-02 finally ships the tag value
    # itself, making this sed a no-op there); it stays because a future tag may
    # freeze again: Kbuild -D's the version only when the make variable is set
    # and DKMS's plain build never sets it, so /sys/module/amneziawg/version
    # (dashboard pill) and modinfo would keep reporting the frozen number for
    # every pin we build. Stamp our tag instead. Parseable X.Y only — the Go
    # side (moduleVersionAtLeast / ModuleSupportsAwg3*) trusts a 3.x sysfs
    # value; a bare SHA would disable the masked-kallsyms fallback and drop
    # HPK/timers from rendered configs.
    sed -i "s|#define WIREGUARD_VERSION .*|#define WIREGUARD_VERSION \"${AWG_KMOD_TAG#v}\"|" version.h

    # Stage the sources under the real version and compile for the booted kernel.
    # lucx.343: the same-version dkms state (/var/lib/dkms) survives the source
    # re-stage — left in place, dkms build/install report "already built/installed"
    # and skip, so a rebuild after a failed/stale stamp never recompiles.
    sed -i "s/^PACKAGE_VERSION=.*/PACKAGE_VERSION=\"${MOD_VER}\"/" dkms.conf
    rm -rf "/usr/src/amneziawg-${MOD_VER}"
    rm -rf "/var/lib/dkms/amneziawg/${MOD_VER}"
    make dkms-install WIREGUARD_VERSION="${MOD_VER}" 2>/dev/null || true
    dkms add -m amneziawg -v "${MOD_VER}" 2>/dev/null || true
    dkms build -m amneziawg -v "${MOD_VER}" -k "${BUILD_K}" || {
        echo -e "${RED}Ошибка сборки DKMS — текущий модуль не тронут.${NC}"
        mklog="/var/lib/dkms/amneziawg/${MOD_VER}/build/make.log"
        if [[ -f "$mklog" ]]; then
            echo -e "${YELLOW}--- ${mklog} (хвост) ---${NC}"
            tail -n 50 "$mklog" || true
        else
            echo -e "${YELLOW}make.log не найден. Заголовки: /lib/modules/${BUILD_K}/build${NC}"
        fi
        cd /tmp; rm -rf "$KERNEL_MOD_DIR"
        exit 1
    }

    # Build succeeded → swap: unload the old module and retire its DKMS tree,
    # then install the new one. Skip rmmod when a foreign (unmanaged) awgN is
    # up — those clients must stay online until the operator imports them.
    foreign_awg=0
    if command -v ip >/dev/null 2>&1; then
        while read -r iface; do
            [[ -n "$iface" ]] || continue
            conf="/etc/amnezia/amneziawg/${iface}.conf"
            if [[ -f "$conf" ]] && grep -qF "# Managed by x-ui - do not edit" "$conf" 2>/dev/null; then
                continue
            fi
            echo -e "${YELLOW}Чужой интерфейс ${iface} оставлен (не x-ui) — rmmod пропущен.${NC}"
            foreign_awg=1
            break
        done < <(ip -o link show 2>/dev/null | awk -F': ' '{print $2}' | cut -d'@' -f1 | grep -E '^awg[0-9]+$' || true)
    fi
    if [[ -n "$OLD_DKMS_VERS" ]]; then
        if [[ "$foreign_awg" -eq 1 ]]; then
            mkdir -p "$(dirname "$AWG_REBOOT_FLAG")"
            uname -r > "$AWG_REBOOT_FLAG" 2>/dev/null || true
            echo -e "${YELLOW}Новый модуль загрузится после reboot, текущие AWG-клиенты не сброшены.${NC}"
        elif ! rmmod amneziawg 2>/dev/null; then
            echo -e "${YELLOW}Не удалось выгрузить amneziawg (занят?) — новый модуль подхватится после перезагрузки.${NC}"
            mkdir -p "$(dirname "$AWG_REBOOT_FLAG")"
            uname -r > "$AWG_REBOOT_FLAG" 2>/dev/null || true
        fi
        # Retire every other version BEFORE installing the new one: all
        # versions share /lib/modules/<k>/updates/dkms/amneziawg.ko, so a later
        # `dkms remove` would delete the fresh module.
        while read -r OLD_VER; do
            [[ -n "$OLD_VER" ]] || continue
            dkms remove -m amneziawg -v "$OLD_VER" --all 2>/dev/null || true
            rm -rf "/var/lib/dkms/amneziawg/$OLD_VER" 2>/dev/null || true
            rm -rf "/usr/src/amneziawg-$OLD_VER" 2>/dev/null || true
        done <<< "$OLD_DKMS_VERS"
    fi
    dkms install -m amneziawg -v "${MOD_VER}" -k "${BUILD_K}" || {
        echo -e "${RED}dkms install не удалась — проверь /var/lib/dkms/amneziawg${NC}"
        cd /tmp; rm -rf "$KERNEL_MOD_DIR"
        exit 1
    }
    # lucx.343: dkms install may pass while /lib/modules keeps the older
    # same-version artifact ("already installed", identical vermagic) — the
    # fresh .ko.xz then stays in /var/lib/dkms and the booted kernel keeps the
    # old stamp (live: rebuilt 4569c4c, pill kept 3.1.20260812). DKMS's own
    # "specify --force" hint mis-parses --force as a kernel name.
    install_built_ko() { # $1=kernel — put the freshly built .ko into /lib/modules
        local K=$1 src dir dst
        # A signed build lands as bare amneziawg.ko, an unsigned one keeps the suffix (#261).
        src=$(find "/var/lib/dkms/amneziawg/${MOD_VER}/${K}/x86_64/module" -name 'amneziawg.ko' -o -name 'amneziawg.ko.*' 2>/dev/null | head -1)
        [[ -n "$src" ]] || return 0
        dir="/lib/modules/${K}/updates/dkms"
        dst="${dir}/$(basename "$src")"
        if ! cmp -s "$src" "$dst"; then
            mkdir -p "$dir"
            cp "$src" "$dst"
            depmod -a "$K" 2>/dev/null || true
            echo -e "${YELLOW}dkms install оставил старый артефакт для $K — скопирован свежий .ko.${NC}"
        fi
    }
    install_built_ko "${BUILD_K}"
    # Compile for every other installed kernel that has headers, so a reboot
    # into a freshly upgraded kernel boots straight onto the new module.
    for KERN in $(ls -1 /lib/modules 2>/dev/null); do
        [[ "$KERN" == "$BUILD_K" ]] && continue
        [[ -d "/lib/modules/$KERN/build" ]] || continue
        dkms build -m amneziawg -v "${MOD_VER}" -k "$KERN" 2>/dev/null && \
            dkms install -m amneziawg -v "${MOD_VER}" -k "$KERN" 2>/dev/null || \
            echo -e "${YELLOW}Модуль для ядра $KERN не собран — соберётся при следующем dkms autoinstall${NC}"
        install_built_ko "$KERN"
    done
    # lucx.343: the artifact on disk must carry the tag stamp — it is what the
    # next boot loads and what the Go side reads from sysfs (moduleVersionAtLeast).
    KO=$(find "/lib/modules/${BUILD_K}/updates/dkms" -name 'amneziawg.ko' -o -name 'amneziawg.ko.*' 2>/dev/null | head -1)
    STAMP=$(modinfo -F version "$KO" 2>/dev/null | head -1)
    if [[ -z "$KO" || "$STAMP" != "${AWG_KMOD_TAG#v}" ]]; then
        echo -e "${RED}/lib/modules/${BUILD_K} помечен '${STAMP:-нет}', ожидался ${AWG_KMOD_TAG#v} — после ребута вернётся старая версия.${NC}"
        cd /tmp; rm -rf "$KERNEL_MOD_DIR"
        exit 1
    fi

    cd /tmp; rm -rf "$KERNEL_MOD_DIR"
    # Write the commit SHA marker so update.sh's rebuild gate compares like
    # with like (git ls-remote of upstream master).
    mkdir -p "$(dirname "$AWG_MODULE_MARKER")"
    echo "${MOD_SHA:-$MOD_VER}" > "$AWG_MODULE_MARKER"
    echo -e "${GREEN}Модуль ядра собран и установлен (${MOD_VER}).${NC}"
fi

# 4. Build and install userspace tools (awg + awg-quick, both from src/).
#    Rebuild not only when missing but also when they predate AWG 3.1 (tools
#    < v3.1 reject RandomTrailers / DisableCookies with "Line unrecognized").
#    See awg_tools_stale above for the version rule.
if awg_tools_stale; then
    echo -e "${GREEN}Сборка утилит awg (pin ${AWG_TOOLS_PIN:0:12})...${NC}"
    TOOLS_DIR="/tmp/amneziawg-tools-$$"
    if git_clone_sha "https://github.com/amnezia-vpn/amneziawg-tools.git" "$AWG_TOOLS_PIN" "$TOOLS_DIR"; then
        ( cd "$TOOLS_DIR/src" && make && make install ) \
            && echo -e "${GREEN}Утилиты awg установлены.${NC}" \
            || echo -e "${RED}Сборка утилит awg упала — проверь build-essential (apt install build-essential). AWG не стартует без awg-quick.${NC}"
        cd /tmp; rm -rf "$TOOLS_DIR"
    else
        echo -e "${RED}Не удалось клонировать amneziawg-tools (сеть/GitHub?). AWG не стартует без awg-quick.${NC}"
    fi
fi

# Sanity: both binaries must exist now — a silent miss here is how panels end up
# with a running kernel module but no awg-quick (reconcile fails every 10s).
if ! command -v awg-quick &>/dev/null; then
    echo -e "${RED}ВНИМАНИЕ: awg-quick не найден после установки. AWG-инбаунды не поднимутся.${NC}"
    echo -e "${RED}Дособрать вручную: apt install build-essential curl && bash /usr/local/x-ui/bin/install-awg-module.sh${NC}"
fi

# Secure Boot state: mokutil is not an apt dependency of this script, so fall
# back to the EFI variable (last byte = 1 when enabled). Empty/legacy boot = 0.
awg_sb_enabled() {
    if command -v mokutil &>/dev/null; then
        mokutil --sb-state 2>/dev/null | grep -q "SecureBoot enabled" && return 0
        return 1
    fi
    local sb="/sys/firmware/efi/efivars/SecureBoot-8be4df61-93ca-11d0-9db0-00c04fd41ecb"
    [[ -f "$sb" ]] && [[ "$(tail -c 1 "$sb" 2>/dev/null | tr -d '\0')" == "1" ]] && return 0
    return 1
}

awg_sb_error() {
    echo -e "${RED}┌──────────────────────────────────────────────────────┐${NC}"
    echo -e "${RED}│ Модуль amneziawg не загружен: SECURE BOOT включён.   │${NC}"
    echo -e "${RED}│ Ядро отклонило неподписанный модуль                  │${NC}"
    echo -e "${RED}│ (Key was rejected by service).                       │${NC}"
    echo -e "${RED}│ Варианты: отключить Secure Boot в BIOS/UEFI хостера  │${NC}"
    echo -e "${RED}│ или подписать модуль (sbsign + MOK enrollment).      │${NC}"
    echo -e "${RED}└──────────────────────────────────────────────────────┘${NC}"
}

if awg_sb_enabled; then
    echo -e "${YELLOW}=== Найден активный Secure Boot: неподписанный модуль может не загрузиться ===${NC}"
fi

# 5. Load module and enable autostart (only if the running kernel has the module)
modprobe amneziawg 2>/dev/null || {
    if [[ -f "$AWG_REBOOT_FLAG" ]]; then
        echo -e "${YELLOW}Модуль собран для нового ядра — загрузится после reboot (в конце install/update).${NC}"
    elif awg_sb_enabled; then
        awg_sb_error
        echo -e "${RED}ERROR: Secure Boot заблокировал загрузку модуля. AWG-инбаунды не поднимутся.${NC}"
        exit 1
    else
        echo -e "${YELLOW}Не удалось загрузить модуль. Возможно, нужен ребут.${NC}"
        mkdir -p "$(dirname "$AWG_REBOOT_FLAG")"
        uname -r > "$AWG_REBOOT_FLAG" 2>/dev/null || true
    fi
}
echo "amneziawg" > /etc/modules-load.d/amneziawg.conf

# 6. Update initramfs (critical for reboot survival)
echo -e "${GREEN}Обновление initramfs...${NC}"
update-initramfs -u -k all 2>/dev/null || update-initramfs -u 2>/dev/null || {
    echo -e "${YELLOW}Предупреждение: update-initramfs не сработал. Модуль может не загрузиться после ребута.${NC}"
}

# 7. Secure Boot check
if [[ -d /sys/firmware/efi ]]; then
    if mokutil --sb-state 2>/dev/null | grep -q "SecureBoot enabled"; then
        echo -e "${YELLOW}┌──────────────────────────────────────────────────────┐${NC}"
        echo -e "${YELLOW}│ ОБНАРУЖЕН SECURE BOOT!                              │${NC}"
        echo -e "${YELLOW}│ Модуль amneziawg не подписан — может не загрузиться. │${NC}"
        echo -e "${YELLOW}│ Отключи Secure Boot в BIOS или подпиши модуль.       │${NC}"
        echo -e "${YELLOW}└──────────────────────────────────────────────────────┘${NC}"
    fi
fi

# 8. Verify
echo ""
if lsmod | grep -q amneziawg; then
    echo -e "${GREEN}✓ Модуль amneziawg загружен${NC}"
else
    echo -e "${YELLOW}⚠ Модуль не загружен — нужен ребут${NC}"
fi
command -v awg &>/dev/null && echo -e "${GREEN}✓ awg установлен ($(awg version 2>&1 | head -1))${NC}"
command -v awg-quick &>/dev/null && echo -e "${GREEN}✓ awg-quick установлен${NC}"
command -v resolvconf &>/dev/null && echo -e "${GREEN}✓ resolvconf backend (openresolv/systemd-resolved) установлен${NC}"
# Fallback marker write: if the build block was skipped (module already loaded
# from a prior install) the marker may still be absent on pre-lucx.51 systems.
# Backfill it from modinfo so update.sh's version gate works next time.
if [[ ! -f "$AWG_MODULE_MARKER" ]]; then
    MOD_VER_NOW=$(modinfo -F version amneziawg 2>/dev/null | head -1 || true)
    if [[ -n "$MOD_VER_NOW" ]]; then
        mkdir -p "$(dirname "$AWG_MODULE_MARKER")"
        echo "$MOD_VER_NOW" > "$AWG_MODULE_MARKER"
    fi
fi
echo -e "${GREEN}=== Установка AWG завершена ===${NC}"
