import { deriveWireguardPublicKey } from '@/utils';
import { effectiveMtu } from '@/lib/xray/amneziawg-obfuscation';
import { AmneziaWGKeepAliveRangeSchema } from '@/schemas/primitives/keepalive';

import type { Inbound } from '@/schemas/api/inbound';
import type { AmneziawgInboundSettings } from '@/schemas/protocols/inbound/amneziawg';
import type {
  WireguardInboundPeer,
  WireguardInboundSettings,
} from '@/schemas/protocols/inbound/wireguard';
import type { FinalMaskStreamSettings } from '@/schemas/protocols/stream/finalmask';

import { hasWgQuickHook, joinConfLines, peerAllowedIPsLine } from './conf-lines';
import { vlessEncryptionAuthKind } from './vless-encryption';
import { encodeOpenfluxLink } from './openflux-link';
import { gcm } from '@noble/ciphers/aes.js'; // LUCX-HOOK: csqtt link cipher
import { concatBytes, utf8ToBytes } from '@noble/ciphers/utils.js'; // LUCX-HOOK
import { sha256 } from '@noble/hashes/sha2.js'; // LUCX-HOOK
import { hmac } from '@noble/hashes/hmac.js'; // LUCX-HOOK
import { collapseKeepaliveForVersion } from '@/lib/awg/timer';
import { awgIBytes, awgWorstCaseIBytesBudget } from './awg-budget';
import { awgPortableIField } from './awg-descriptor';
import type { AwgInboundSettings } from '@/schemas/protocols/inbound/awg';

// WireGuard and AmneziaWG peer links and configs, built per page of peers; every
// other share link comes from the subscription generator (/panel/api/.../links).
const SHARE_HOSTNAME_RE =
  /^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$/;

// Format a host for interpolation into a URL authority. IPv6 literals are
// wrapped in square brackets per RFC 3986; IPv4 and hostnames are left as-is.
// Any brackets already present are first stripped so the helper is idempotent.
export function formatUrlHost(address: string): string {
  const bare = address.replace(/^\[|\]$/g, '');
  return bare.includes(':') ? `[${bare}]` : bare;
}

// Recursively checks whether a finalmask payload has any non-empty
// content. Empty arrays / empty objects / empty strings all return false;
// any truthy primitive returns true. Used to decide whether the link
// should carry an `fm` blob at all.
function hasShareableFinalMaskValue(value: unknown): boolean {
  if (value == null) return false;
  if (Array.isArray(value)) return value.some(hasShareableFinalMaskValue);
  if (typeof value === 'object') {
    return Object.values(value as Record<string, unknown>).some(hasShareableFinalMaskValue);
  }
  if (typeof value === 'string') return value.length > 0;
  return true;
}

function withLegacyFragmentRanges(finalmask: FinalMaskStreamSettings): FinalMaskStreamSettings {
  // Stored rows reach here unparsed: dropEmptyFinalMask deletes an empty `tcp` on save.
  if (!Array.isArray(finalmask.tcp)) return finalmask;
  let changed = false;
  const tcp = finalmask.tcp.map((mask) => {
    if (mask.type !== 'fragment' || !mask.settings) return mask;

    const settings = mask.settings;
    const legacy: Record<string, unknown> = {};
    if (settings.length === undefined && Array.isArray(settings.lengths)) {
      const length = settings.lengths.at(-1);
      if (typeof length === 'string' && length.trim().length > 0) legacy.length = length;
    }
    if (settings.delay === undefined && Array.isArray(settings.delays)) {
      const delay = settings.delays.at(-1);
      if (typeof delay === 'string' && delay.trim().length > 0) legacy.delay = delay;
    }
    if (Object.keys(legacy).length === 0) return mask;

    changed = true;
    return { ...mask, settings: { ...settings, ...legacy } };
  });

  return changed ? { ...finalmask, tcp } : finalmask;
}

// The "filter" mask (xray-core 26.10.21) screens the listener's source IPs, and a client core older
// than it refuses the unknown type. Mirrors dropServerOnlyFinalMasks in internal/sub.
function withoutServerOnlyMasks(finalmask: FinalMaskStreamSettings): FinalMaskStreamSettings {
  const next: Record<string, unknown> = { ...finalmask };
  let changed = false;
  for (const layer of ['tcp', 'udp'] as const) {
    const masks = finalmask[layer];
    if (!Array.isArray(masks)) continue;
    const kept = masks.filter((mask) => mask?.type !== 'filter');
    if (kept.length === masks.length) continue;
    changed = true;
    if (kept.length > 0) next[layer] = kept;
    else delete next[layer];
  }
  return changed ? (next as FinalMaskStreamSettings) : finalmask;
}

function serializeFinalMask(finalmask: FinalMaskStreamSettings | undefined): string {
  if (!finalmask) return '';
  const shareable = withLegacyFragmentRanges(withoutServerOnlyMasks(finalmask));
  return hasShareableFinalMaskValue(shareable) ? JSON.stringify(shareable) : '';
}

function applyFinalMaskToParams(
  finalmask: FinalMaskStreamSettings | undefined,
  params: URLSearchParams,
): void {
  const payload = serializeFinalMask(finalmask);
  if (payload.length > 0) params.set('fm', payload);
}

export interface GenWireguardLinkInput {
  settings: WireguardInboundSettings;
  address: string;
  port: number;
  remark?: string;
  peerIndex: number;
  serverPublicKey?: string;
  finalmask?: FinalMaskStreamSettings;
}

export function wireguardServerPublicKey(secretKey: unknown): string {
  return deriveWireguardPublicKey(secretKey);
}

// Wireguard share link: wireguard://<peerPrivKey>@<host>:<port>
//   ?publickey=<serverPub>&address=<peerAllowedIP>&mtu&dns&presharedkey&keepalive#<remark>
// pubKey is derived from the server's secretKey via Wireguard.generateKeypair
// at call time (Zod's schema stores secretKey only — pubKey isn't on the
// wire). Returns '' when the peer index is out of bounds.
export function genWireguardLink(input: GenWireguardLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const peer = settings.peers[peerIndex];
  if (!peer) return '';

  const url = new URL(`wireguard://${formatUrlHost(address)}:${port}`);
  url.username = peer.privateKey ?? '';

  const pubKey = input.serverPublicKey ?? wireguardServerPublicKey(settings.secretKey);
  if (pubKey.length > 0) url.searchParams.set('publickey', pubKey);
  if (Array.isArray(peer.allowedIPs) && peer.allowedIPs.length > 0) {
    url.searchParams.set('address', peer.allowedIPs.join(','));
  }
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    url.searchParams.set('mtu', String(settings.mtu));
  }
  if (settings.dns) url.searchParams.set('dns', settings.dns);
  if (peer.preSharedKey) url.searchParams.set('presharedkey', peer.preSharedKey);
  if (typeof peer.keepAlive === 'number' && peer.keepAlive > 0) {
    url.searchParams.set('keepalive', String(peer.keepAlive));
  }
  applyFinalMaskToParams(input.finalmask, url.searchParams);

  url.hash = encodeURIComponent(remark);
  return url.toString();
}

// Plain-text WireGuard client config (.conf format). Mirrors the legacy
// getWireguardTxt — same DNS defaults (1.1.1.1, 1.0.0.1), MTU optional,
// presharedKey + keepAlive only emitted when present on the peer. The
// final newline structure follows the legacy: no newline after Endpoint,
// optional preSharedKey appended with leading \n, keepAlive appended
// with leading \n AND trailing \n.
export function genWireguardConfig(input: GenWireguardLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const peer = settings.peers[peerIndex];
  if (!peer) return '';

  const pubKey = input.serverPublicKey ?? wireguardServerPublicKey(settings.secretKey);

  const lines = [
    '[Interface]',
    `PrivateKey = ${peer.privateKey ?? ''}`,
    `Address = ${Array.isArray(peer.allowedIPs) ? peer.allowedIPs.join(', ') : ''}`,
    `DNS = ${settings.dns || '1.1.1.1, 1.0.0.1'}`,
  ];
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    lines.push(`MTU = ${settings.mtu}`);
  }
  lines.push(
    '',
    `# ${remark}`,
    '[Peer]',
    `PublicKey = ${pubKey}`,
    peerAllowedIPsLine(settings.clientAllowedIPs),
  );
  lines.push(`Endpoint = ${formatUrlHost(address)}:${port}`);
  if (peer.preSharedKey && peer.preSharedKey.length > 0) {
    lines.push(`PresharedKey = ${peer.preSharedKey}`);
  }
  if (typeof peer.keepAlive === 'number' && peer.keepAlive > 0) {
    lines.push(`PersistentKeepalive = ${peer.keepAlive}`, '');
  }
  return joinConfLines(lines);
}

// Shared input shape for both the per-client vpn:// link and .conf
// builders below — settings.clients (not a peers array; unlike WireGuard,
// AmneziaWG was multi-client from day one, so there's no legacy format).
export interface GenAmneziaWGLinkInput {
  settings: AmneziawgInboundSettings;
  address: string;
  port: number;
  remark?: string;
  peerIndex: number;
}

function amneziaWGHLine(key: string, value: string | undefined, fallback: string): string {
  return `${key} = ${typeof value === 'string' && value.trim() !== '' ? value : fallback}`;
}

// Base64url (RFC 4648 §5), no padding — matches the real AmneziaVPN app's
// own Qt::Base64UrlEncoding | Qt::OmitTrailingEquals framing for vpn:// links.
function toBase64UrlText(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = '';
  for (const b of bytes) binary += String.fromCharCode(b);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

// AmneziaWG share link: vpn://<base64url .conf text>, matching the real
// AmneziaVPN app's own share-link scheme. The app's import path base64url-
// decodes, best-effort qUncompresses (falls back to the raw bytes when the
// input isn't qCompress-framed, which plain text never is), then parses the
// result as a flat bag of "Key = Value" lines regardless of which
// [Interface]/[Peer] section they came from — so wrapping the same .conf
// text genAmneziaWGConfig already produces is sufficient; no JSON schema or
// compression needs replicating. Confirmed against the app's own source
// (importController.cpp's checkConfigFormat/extractWireGuardConfig).
export function genAmneziaWGLink(input: GenAmneziaWGLinkInput): string {
  const cfgText = genAmneziaWGConfig(input);
  if (!cfgText) return '';
  return `vpn://${toBase64UrlText(cfgText)}`;
}

// Plain-text AmneziaWG client config (.conf format). Mirrors
// genWireguardConfig, plus the obfuscation lines every AmneziaWG client must
// share with the server (see internal/amneziawg.writeObfuscation on the Go
// side).
export function genAmneziaWGConfig(input: GenAmneziaWGLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const client = settings.clients[peerIndex];
  if (!client) return '';
  const server = settings.server;
  if (!server || typeof server !== 'object') return '';

  const lines = [
    '[Interface]',
    `PrivateKey = ${client.privateKey ?? ''}`,
    `Address = ${Array.isArray(client.allowedIPs) ? client.allowedIPs.join(', ') : ''}`,
  ];
  const dns = [server.primaryDns, server.secondaryDns].filter(
    (v) => typeof v === 'string' && v.trim() !== '',
  );
  if (dns.length > 0) lines.push(`DNS = ${dns.join(', ')}`);
  lines.push(`MTU = ${effectiveMtu(server.mtu, server.s4)}`);
  lines.push(`Jc = ${server.jc}`, `Jmin = ${server.jmin}`, `Jmax = ${server.jmax}`);
  lines.push(`S1 = ${server.s1}`, `S2 = ${server.s2}`);
  if (server.s3) lines.push(`S3 = ${server.s3}`);
  if (server.s4) lines.push(`S4 = ${server.s4}`);
  lines.push(amneziaWGHLine('H1', server.h1, '1'), amneziaWGHLine('H2', server.h2, '2'));
  lines.push(amneziaWGHLine('H3', server.h3, '3'), amneziaWGHLine('H4', server.h4, '4'));
  if (server.i1) lines.push(`I1 = ${server.i1}`);
  if (server.i2) lines.push(`I2 = ${server.i2}`);
  if (server.i3) lines.push(`I3 = ${server.i3}`);
  if (server.i4) lines.push(`I4 = ${server.i4}`);
  if (server.i5) lines.push(`I5 = ${server.i5}`);
  const optional31: Array<[string, string | undefined]> = [
    ['HeaderProtectionKey', server.headerProtectionKey],
    ['ContentPaddingAddition', server.contentPaddingAddition],
    ['RekeyAfterTime', server.rekeyAfterTime],
    ['RekeyTimeout', server.rekeyTimeout],
    ['RejectAfterTime', server.rejectAfterTime],
    ['KeepaliveTimeout', server.keepaliveTimeout],
    ['MaxHandshakeAttempts', server.maxHandshakeAttempts],
  ];
  for (const [key, value] of optional31) {
    if (typeof value === 'string' && value.trim() !== '') lines.push(`${key} = ${value}`);
  }
  if (server.randomTrailers) lines.push('RandomTrailers = on');
  if (server.disableCookies) lines.push('DisableCookies = on');
  // Peer field order follows wg-quick(8) and the panel's other two AmneziaWG
  // emitters (amneziaWGConfigText in Go, buildAmneziaWGClientConfig); all three
  // are independent implementations and must not drift apart.
  lines.push('', `# ${remark}`, '[Peer]', `PublicKey = ${server.publicKey ?? ''}`);
  if (client.preSharedKey && client.preSharedKey.length > 0) {
    lines.push(`PresharedKey = ${client.preSharedKey}`);
  }
  lines.push(
    peerAllowedIPsLine(server.clientAllowedIPs),
    `Endpoint = ${formatUrlHost(address)}:${port}`,
  );
  if (typeof client.keepAlive === 'string') {
    if (!AmneziaWGKeepAliveRangeSchema.safeParse(client.keepAlive).success) return '';
    lines.push(`PersistentKeepalive = ${client.keepAlive}`);
  } else if (typeof client.keepAlive === 'number' && client.keepAlive > 0) {
    lines.push(`PersistentKeepalive = ${client.keepAlive}`);
  }
  return joinConfLines(lines);
}

export interface GenAmneziaWGFanoutInput {
  inbound: Inbound;
  remark?: string;
  peerOffset?: number;
  hostOverride?: string;
  fallbackHostname: string;
}

function amneziaWGFanout(
  input: GenAmneziaWGFanoutInput,
  render: (input: GenAmneziaWGLinkInput) => string,
): string[][] {
  const { inbound, remark = '', peerOffset = 0, hostOverride = '', fallbackHostname } = input;
  if (inbound.protocol !== 'amneziawg') return [];
  const endpoints = tunnelEndpoints(inbound, resolveAddr(inbound, hostOverride, fallbackHostname));
  const settings = inbound.settings as AmneziawgInboundSettings;
  const clients = settings.clients ?? [];
  return clients.map((c, i) =>
    endpoints.map((e) =>
      render({
        settings,
        address: e.address,
        port: e.port,
        remark: tunnelPeerRemark(remark, e.remark, peerOffset + i, c),
        peerIndex: i,
      }),
    ),
  );
}

// Per-peer lists with one entry per advertised endpoint (Host), peer-major.
export function genAmneziaWGPeerLinks(input: GenAmneziaWGFanoutInput): string[][] {
  return amneziaWGFanout(input, genAmneziaWGLink);
}

export function genAmneziaWGPeerConfigs(input: GenAmneziaWGFanoutInput): string[][] {
  return amneziaWGFanout(input, genAmneziaWGConfig);
}

export function genAmneziaWGLinks(input: GenAmneziaWGFanoutInput): string {
  return genAmneziaWGPeerLinks(input).flat().join('\r\n');
}

export function genAmneziaWGConfigs(input: GenAmneziaWGFanoutInput): string {
  return genAmneziaWGPeerConfigs(input).flat().join('\r\n');
}

export function wireguardConfigFromLink(link: string, fallbackRemark = ''): string {
  let url: URL;
  try {
    url = new URL(link);
  } catch {
    return '';
  }
  const scheme = url.protocol.replace(/:$/, '');
  if (scheme !== 'wireguard' && scheme !== 'wg') return '';

  const params = url.searchParams;
  const pick = (...keys: string[]): string => {
    for (const k of keys) {
      const v = params.get(k);
      if (v) return v;
    }
    return '';
  };

  let privateKey: string;
  try {
    privateKey = decodeURIComponent(url.username);
  } catch {
    privateKey = url.username;
  }
  const host = url.hostname;
  const endpoint = host ? (url.port ? `${host}:${url.port}` : host) : '';
  const address = pick('address', 'ip') || '10.0.0.2/32';
  const publicKey = pick('publickey', 'publicKey', 'public_key', 'peerPublicKey');
  const dns = pick('dns') || '1.1.1.1, 1.0.0.1';
  const mtu = pick('mtu');
  const psk = pick('presharedkey', 'preshared_key', 'pre-shared-key', 'psk');
  const keepAlive = pick('keepalive', 'persistentkeepalive', 'persistent_keepalive');
  const allowedIPs = pick('allowedips', 'allowed_ips') || '0.0.0.0/0, ::/0';

  let remark = fallbackRemark;
  try {
    const decoded = decodeURIComponent(url.hash.replace(/^#/, ''));
    if (decoded) remark = decoded;
  } catch {
    const raw = url.hash.replace(/^#/, '');
    if (raw) remark = raw;
  }

  const lines = [
    '[Interface]',
    `PrivateKey = ${privateKey}`,
    `Address = ${address}`,
    `DNS = ${dns}`,
  ];
  if (mtu && Number(mtu) > 0) lines.push(`MTU = ${mtu}`);
  lines.push('');
  if (remark) lines.push(`# ${remark}`);
  lines.push('[Peer]', `PublicKey = ${publicKey}`);
  if (psk) lines.push(`PresharedKey = ${psk}`);
  lines.push(`AllowedIPs = ${allowedIPs}`, `Endpoint = ${endpoint}`);
  if (keepAlive && Number(keepAlive) > 0) lines.push(`PersistentKeepalive = ${keepAlive}`);
  return joinConfLines(lines);
}

// Reverse of toBase64Url above -- recovers a vpn:// link's plain .conf
// payload for display/copy/download/QR, the AmneziaWG counterpart of
// wireguardConfigFromLink. Simpler than that function: a vpn:// link's
// payload already *is* the .conf text (see genAmneziaWGLink's own doc
// comment), so there's nothing to reconstruct from query params -- just
// decode. Mirrors link-label.tsx's own private fromBase64Url (used there
// only to pull the remark/port back out for the tag label); duplicated
// rather than imported since both are tiny, self-contained, and each
// file already owns the matching encode or decode half of this pair.
function fromBase64Url(value: string): string {
  const b64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return new TextDecoder().decode(bytes);
}

export function amneziawgConfigFromLink(link: string): string {
  const trimmed = link.trim();
  if (!trimmed.startsWith('vpn://')) return '';
  try {
    const conf = fromBase64Url(trimmed.slice('vpn://'.length));
    return hasWgQuickHook(conf) ? '' : conf;
  } catch {
    return '';
  }
}

export type { WireguardInboundPeer };

function isUnixSocketListen(listen: string): boolean {
  return listen.startsWith('/') || listen.startsWith('@');
}

function normalizeShareHost(host: string): string {
  const h = host.trim();
  if (h.length === 0 || h.includes('://') || h.startsWith('//') || /[/?#@]/.test(h)) {
    return '';
  }
  if (h.startsWith('[')) {
    if (!h.endsWith(']')) return '';
    try {
      return new URL(`http://${h}`).hostname;
    } catch {
      return '';
    }
  }
  if (h.includes(':')) {
    try {
      return new URL(`http://[${h}]`).hostname;
    } catch {
      return '';
    }
  }
  return SHARE_HOSTNAME_RE.test(h) ? h : '';
}

function isShareableHost(host: string): boolean {
  const h = normalizeShareHost(host)
    .replace(/^\[|\]$/g, '')
    .toLowerCase();
  if (h.length === 0) return false;
  if (h === '0.0.0.0' || h === '::' || h === '::0') return false;
  if (h === 'localhost' || h === '::1' || h.startsWith('127.')) return false;
  return true;
}

function shareableListenFrom(listen: string): string {
  const trimmed = listen.trim();
  return trimmed.length > 0 && !isUnixSocketListen(trimmed) && isShareableHost(trimmed)
    ? normalizeShareHost(trimmed)
    : '';
}

type ShareAddrStrategy = 'node' | 'listen' | 'custom';

function normalizeShareAddrStrategy(strategy: string | undefined): ShareAddrStrategy {
  return strategy === 'listen' || strategy === 'custom' ? strategy : 'node';
}

// ShareHostFields is the subset of an inbound resolveShareHost needs, so callers
// holding only a lightweight projection (e.g. the clients page InboundOption)
// can pick the same host as the full-inbound share/QR path.
export interface ShareHostFields {
  listen?: string;
  shareAddr?: string;
  shareAddrStrategy?: string;
}

// resolveShareHost picks the host that goes into share/QR links, the browser-side
// analog of the backend resolveInboundAddress. hostOverride is the hosting node's
// address (empty for this panel's own inbounds); fallbackHostname is the
// already-resolved panel/public host used as the last resort — kept verbatim when
// it fails normalization (e.g. an underscore intranet hostname) so the last
// resort never degrades to an empty host.
export function resolveShareHost(
  fields: ShareHostFields,
  hostOverride: string,
  fallbackHostname: string,
): string {
  const nodeAddr = normalizeShareHost(hostOverride);
  const listenAddr = shareableListenFrom(fields.listen ?? '');
  const customAddr = normalizeShareHost(fields.shareAddr ?? '');
  const fallbackAddr = normalizeShareHost(fallbackHostname) || fallbackHostname.trim();
  switch (normalizeShareAddrStrategy(fields.shareAddrStrategy)) {
    case 'listen':
      return listenAddr || nodeAddr || fallbackAddr;
    case 'custom':
      return customAddr || nodeAddr || listenAddr || fallbackAddr;
    default:
      return nodeAddr || listenAddr || fallbackAddr;
  }
}

// Orchestrators.
// resolveAddr picks the host that goes into share/QR links. The default
// `node` strategy keeps the previous node-address-first behavior for
// node-managed inbounds; other strategies let a row prefer its listen address
// or a custom endpoint.
export function resolveAddr(
  inbound: Inbound,
  hostOverride: string,
  fallbackHostname: string,
): string {
  return resolveShareHost(inbound, hostOverride, fallbackHostname);
}

// A loopback browser host means the panel was reached through a tunnel (e.g.
// SSH-forwarded 127.0.0.1/localhost), so it can never be a shareable link host.
function isLoopbackHost(host: string): boolean {
  const h = host
    .trim()
    .replace(/^\[|\]$/g, '')
    .toLowerCase();
  return h === 'localhost' || h === '::1' || h.startsWith('127.');
}

// preferPublicHost is the browser-side analog of the backend's
// configuredPublicHost: when the panel is reached on a loopback host, prefer a
// configured public host (Sub/Web Domain) for share/QR links instead of leaking
// localhost. An explicit per-inbound listen or node override still wins, since
// resolveAddr only reaches the fallbackHostname after those.
export function preferPublicHost(browserHost: string, publicHost: string): string {
  return publicHost && isLoopbackHost(browserHost) ? publicHost : browserHost;
}

// Per-peer wireguard fanout. Each peer gets its own link (or .conf
// block) with an index-suffixed remark, joined by \r\n. Matches the
// legacy genWireguardLinks / genWireguardConfigs exactly.
export interface GenWireguardFanoutInput {
  inbound: Inbound;
  remark?: string;
  peerOffset?: number;
  hostOverride?: string;
  fallbackHostname: string;
  nodeId?: number | null;
  hostAwgSupport?: GenAwgLinkInput['hostAwgSupport'];
}

// WireGuard is multi-client: each client is one accepted peer. The canonical
// store is settings.clients; legacy single-config inbounds (pre-migration) are
// still rendered from settings.peers. Both carry the privateKey/allowedIPs/
// preSharedKey/keepAlive the link and .conf need, so they project to the same
// peer shape and reuse genWireguardLink/genWireguardConfig unchanged.
function wgRenderPeers(settings: WireguardInboundSettings): WireguardInboundPeer[] {
  const clients = settings.clients ?? [];
  if (clients.length > 0) {
    return clients.map((c) => ({ ...c, publicKey: c.publicKey ?? '' }));
  }
  return settings.peers ?? [];
}

// Hosts reach wireguard/amneziawg as externalProxy entries (withHostEndpoints);
// with none, every peer is advertised on the inbound's own address.
export function tunnelEndpoints(
  inbound: Inbound,
  addr: string,
): Array<{ address: string; port: number; remark: string }> {
  const externals = inbound.streamSettings?.externalProxy;
  if (Array.isArray(externals) && externals.length > 0) {
    return externals.map((ep) => ({ address: ep.dest, port: ep.port, remark: ep.remark ?? '' }));
  }
  return [{ address: addr, port: inbound.port, remark: '' }];
}

export function tunnelPeerRemark(
  remark: string,
  endpointRemark: string,
  index: number,
  peer: unknown,
): string {
  const base = [remark, endpointRemark].filter((x) => x.length > 0).join('-');
  return `${base}-${index + 1}${wgPeerCommentSuffix(peer)}`;
}

function wireguardFanout(
  input: GenWireguardFanoutInput,
  render: (input: GenWireguardLinkInput) => string,
): string[][] {
  const { inbound, remark = '', peerOffset = 0, hostOverride = '', fallbackHostname } = input;
  if (inbound.protocol !== 'wireguard') return [];
  const endpoints = tunnelEndpoints(inbound, resolveAddr(inbound, hostOverride, fallbackHostname));
  const baseSettings = inbound.settings as WireguardInboundSettings;
  const peers = wgRenderPeers(baseSettings);
  const settings: WireguardInboundSettings = { ...baseSettings, peers };
  const serverPublicKey = wireguardServerPublicKey(settings.secretKey);
  return peers.map((p, i) =>
    endpoints.map((e) =>
      render({
        settings,
        address: e.address,
        port: e.port,
        remark: tunnelPeerRemark(remark, e.remark, peerOffset + i, p),
        peerIndex: i,
        finalmask: inbound.streamSettings?.finalmask,
        serverPublicKey,
      }),
    ),
  );
}

// Per-peer lists with one entry per advertised endpoint (Host), peer-major.
export function genWireguardPeerLinks(input: GenWireguardFanoutInput): string[][] {
  return wireguardFanout(input, genWireguardLink);
}

export function genWireguardPeerConfigs(input: GenWireguardFanoutInput): string[][] {
  return wireguardFanout(input, genWireguardConfig);
}

export function genWireguardLinks(input: GenWireguardFanoutInput): string {
  return genWireguardPeerLinks(input).flat().join('\r\n');
}

export function genWireguardConfigs(input: GenWireguardFanoutInput): string {
  return genWireguardPeerConfigs(input).flat().join('\r\n');
}

// Peer comments (#5168) are panel-side annotations; when present they ride
// along in the share remark so the device is identifiable in client apps.
function wgPeerCommentSuffix(peer: unknown): string {
  const comment = (peer as { comment?: unknown })?.comment;
  return typeof comment === 'string' && comment.trim() !== '' ? ` (${comment.trim()})` : '';
}

// Only the post-quantum key payloads outgrow a QR; the REALITY ML-KEM hint and the
// mlkem768x25519plus prefix of an X25519-authenticated encryption do not (#6730).
export function isPostQuantumLink(link: string): boolean {
  const withoutRemark = link.split('#', 1)[0];
  const queryStart = withoutRemark.indexOf('?');
  if (queryStart < 0) return false;
  const params = new URLSearchParams(withoutRemark.slice(queryStart + 1));
  if (params.get('pqv')) return true;
  return vlessEncryptionAuthKind(params.get('encryption') ?? '')?.startsWith('mlkem768') ?? false;
}

// ==== LUCX-HOOK: LucX protocol link builders (clients-page share links for

// protocols the panel renders itself; the sub server mirrors these) ====

function extractTargetHost(target: string | undefined): string {
  const trimmed = (target ?? '').trim();
  if (!trimmed) return '';
  if (trimmed.startsWith('[')) {
    const close = trimmed.indexOf(']');
    return close > 1 ? trimmed.slice(1, close) : trimmed.replace(/^\[|\]$/g, '');
  }
  const firstColon = trimmed.indexOf(':');
  if (firstColon < 0) return trimmed;
  // Multiple colons without brackets => bare IPv6 literal (no port suffix).
  if (trimmed.indexOf(':', firstColon + 1) >= 0) return trimmed;
  return trimmed.slice(0, firstColon);
}

export interface GenQwdttLinkInput {
  inbound: Inbound;
  address?: string;
  remark?: string;
}

// genQwdttLink builds qwdtt://config?... for the SpaceNeuroX Android client.
// peer = settings.subHost, else address:dtlsPort (address from resolveAddr /
// panel host). Empty password → ''.
export interface GenAnytlsLinkInput {
  inbound: Inbound;
  address?: string;
  remark?: string;
}

export function genTproxyLink(input: { inbound: Inbound }): string {
  if (input.inbound.protocol !== 'tproxy') return '';
  const s = input.inbound.settings as { hostname?: string; secret?: string };
  const host = (s.hostname ?? '').trim();
  const secret = (s.secret ?? '').trim();
  if (!host || !secret) return '';
  return `https://t.me/webproxy?server=${encodeURIComponent(host)}&secret=${encodeURIComponent(secret)}`;
}

export function genAnytlsLink(input: GenAnytlsLinkInput): string {
  if (input.inbound.protocol !== 'anytls') return '';
  const s = input.inbound.settings as { port?: number; password?: string; sni?: string };
  const pass = (s.password ?? '').trim();
  const sni = (s.sni ?? '').trim();
  if (!pass || !sni) return '';
  const host = (input.address ?? '').trim();
  if (!host) return '';
  const port = input.inbound.port > 0 ? input.inbound.port : s.port && s.port > 0 ? s.port : 8443;
  const hostPort =
    host.includes(':') && !host.startsWith('[') ? `[${host}]:${port}` : `${host}:${port}`;
  const remark = (input.remark ?? '').trim();
  const frag = remark ? `#${encodeURIComponent(remark)}` : '';
  return `anytls://${encodeURIComponent(pass)}@${hostPort}/?sni=${encodeURIComponent(sni)}${frag}`;
}

export function genOpenfluxLink(input: {
  inbound: Inbound;
  address?: string;
  remark?: string;
}): string {
  if (input.inbound.protocol !== 'openflux') return '';
  const s = input.inbound.settings as {
    secret?: string;
    shareHost?: string;
    yandexUrl?: string;
    mailruUrl?: string;
    cupsUrl?: string;
    vyandexUrl?: string;
    boardsUrl?: string;
    telemostUrl?: string;
    avitoUrl?: string;
  };
  const host = (s.shareHost || input.address || '').trim();
  return encodeOpenfluxLink({
    secret: s.secret || '',
    host,
    port: input.inbound.port,
    remark: input.remark || input.inbound.remark,
    yandexUrl: (s.yandexUrl || '').trim(),
    mailruUrl: (s.mailruUrl || '').trim(),
    cupsUrl: (s.cupsUrl || '').trim(),
    // LUCX-HOOK (#148): carriers shareable since core v0.13.0.
    vyandexUrl: (s.vyandexUrl || '').trim(),
    boardsUrl: (s.boardsUrl || '').trim(),
    telemostUrl: (s.telemostUrl || '').trim(),
    avitoUrl: (s.avitoUrl || '').trim(),
  });
}

export interface GenCsqttLinkInput {
  inbound: Inbound;
  address?: string;
}

// amurcanov/csqtt v2.5.0 encrypts every share link: key = SHA256(seed),
// IV = HMAC-SHA256(key, payload)[:12] (deterministic), AES-256-GCM,
// output = csqtt:// + base64url(IV || ciphertext || tag) — web_panel.rs.
const CSQTT_CIPHER_SEED = 'csqtt-chiper-key';
const csqttCipherKey = sha256(utf8ToBytes(CSQTT_CIPHER_SEED));

// Base64url of raw bytes (RFC 4648 §5, no padding) — AmneziaVPN/CSQTT framing.
function bytesToBase64Url(bytes: Uint8Array): string {
  let binary = '';
  for (const b of bytes) binary += String.fromCharCode(b);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function encryptCsqttLink(payload: string): string {
  const iv = hmac(sha256, csqttCipherKey, utf8ToBytes(payload)).slice(0, 12);
  const sealed = gcm(csqttCipherKey, iv).encrypt(utf8ToBytes(payload));
  return `csqtt://${bytesToBase64Url(concatBytes(iv, sealed))}`;
}

export function genCsqttLink(input: GenCsqttLinkInput): string {
  if (input.inbound.protocol !== 'csqtt') return '';
  const s = input.inbound.settings as {
    listenAddr?: string;
    password?: string;
    subHost?: string;
    vkHashes?: string;
  };
  const pass = (s.password ?? '').trim();
  if (!pass) return '';
  let host = extractTargetHost(s.subHost);
  if (!host) {
    host = (input.address ?? '').trim().replace(/^\[|\]$/g, '');
  }
  if (!host) return '';
  let port = input.inbound.port || 46000;
  const la = (s.listenAddr ?? '').trim();
  if (la.includes(':')) {
    const p = Number(la.slice(la.lastIndexOf(':') + 1));
    if (Number.isFinite(p) && p > 0) port = p;
  }
  let payload = `connect?v=2&host=${encodeURIComponent(host)}&peer=${port}&password=${encodeURIComponent(pass)}`;
  const hashes = (s.vkHashes ?? '')
    .split(/[,+\s]+/)
    .map((h) => h.trim())
    .filter(Boolean)
    .slice(0, 6);
  if (hashes.length) {
    payload += `&hashes=${hashes.map((h) => encodeURIComponent(h)).join('+')}`;
  }
  return encryptCsqttLink(payload);
}

export function genQwdttLink(input: GenQwdttLinkInput): string {
  if (input.inbound.protocol !== 'qwdtt') return '';
  const s = input.inbound.settings as {
    listenAddr?: string;
    password?: string;
    subHost?: string;
    vkHashes?: string;
    workers?: number;
    clientPort?: number;
    remark?: string;
  };
  const pass = (s.password ?? '').trim();
  if (!pass) return '';
  let peer = (s.subHost ?? '').trim();
  if (!peer) {
    const host = (input.address ?? '').trim();
    if (!host) return '';
    let dtlsPort = input.inbound.port || 56000;
    const la = (s.listenAddr ?? '').trim();
    if (la.includes(':')) {
      const p = Number(la.slice(la.lastIndexOf(':') + 1));
      if (Number.isFinite(p) && p > 0) dtlsPort = p;
    }
    const hasExplicitPort = /^\[[^\]]+\]:\d+$/.test(host) || /^[^:]+:\d+$/.test(host);
    peer = hasExplicitPort ? host : `${formatUrlHost(host)}:${dtlsPort}`;
  }
  const name = (input.remark || s.remark || 'qWDTT').trim() || 'qWDTT';
  const q = new URLSearchParams();
  q.set('name', name);
  q.set('peer', peer);
  const hashes = (s.vkHashes ?? '').trim();
  if (hashes) q.set('hashes', hashes);
  q.set('workers', String(s.workers && s.workers > 0 ? s.workers : 16));
  q.set('port', String(s.clientPort && s.clientPort > 0 ? s.clientPort : 9000));
  q.set('pass', pass);
  return `qwdtt://config?${q.toString()}`;
}

export interface GenOlcrtcLinkInput {
  inbound: Inbound;
  remark?: string;
}

// genOlcrtcLink builds olcrtc://provider?transport@room#key (single credential).
export function genOlcrtcLink(input: GenOlcrtcLinkInput): string {
  if (input.inbound.protocol !== 'olcrtc') return '';
  const s = input.inbound.settings as {
    provider?: string;
    roomId?: string;
    cryptoKey?: string;
    transport?: string;
    vp8Fps?: number;
    vp8Batch?: number;
    seiFps?: number;
    seiBatch?: number;
    seiFrag?: number;
    seiAck?: number;
    videoW?: number;
    videoH?: number;
    videoFps?: number;
    videoCodec?: string;
  };
  const room = (s.roomId ?? '').trim();
  const key = (s.cryptoKey ?? '').trim();
  if (!room || !key) return '';
  const provider = (s.provider ?? 'jitsi').trim() || 'jitsi';
  let transport = (s.transport ?? 'datachannel').trim() || 'datachannel';
  if (transport === 'vp8channel') {
    const fps = s.vp8Fps && s.vp8Fps > 0 ? s.vp8Fps : 60;
    const batch = s.vp8Batch && s.vp8Batch > 0 ? s.vp8Batch : 64;
    transport = `vp8channel<vp8-fps=${fps}&vp8-batch=${batch}>`;
  } else if (transport === 'seichannel') {
    transport = `seichannel<fps=${s.seiFps || 30}&batch=${s.seiBatch || 64}&frag=${s.seiFrag || 900}&ack-ms=${s.seiAck || 2000}>`;
  } else if (transport === 'videochannel') {
    transport = `videochannel<video-w=${s.videoW || 1080}&video-h=${s.videoH || 1080}&video-fps=${s.videoFps || 30}&video-codec=${s.videoCodec || 'qrcode'}>`;
  }
  return `olcrtc://${provider}?${transport}@${room}#${key}`;
}

// Per-peer wireguard fanout. Each peer gets its own link (or .conf
// block) with an index-suffixed remark, joined by \r\n. Matches the

// LUCX-HOOK: AWG share-link + .conf generators (mirror WireGuard with AWG obfuscation params).
export interface GenAwgLinkInput {
  settings: AwgInboundSettings;
  address: string;
  port: number;
  remark?: string;
  peerIndex: number;
  // awgVersionOverride clamps the emitted config field set to a version at or
  // below the inbound's ceiling (settings.awgVersion). Used by the clients-page
  // export selector so a v3 inbound can hand a v2 client a v2 config. Absent =
  // the ceiling (what the subscription/share-link path uses). Ignored by
  // genAwgLink — share-links always use the ceiling.
  awgVersionOverride?: AwgVersion;
  // null = hosted on this panel machine, a number = node-hosted, undefined =
  // caller doesn't know (skips the host-support gate below).
  nodeId?: number | null;
  // Mirrors status.awg's module flags; consulted only when nodeId === null.
  hostAwgSupport?: { moduleAwg3: boolean; moduleAwg31: boolean };
}

// Mirrors awg.AwgVersionFieldsAllowed (internal/awg/version_gate.go) so a
// browser artifact never enables a field the server .conf drops.
function awgVersionFieldsAllowed(
  versionAsks: boolean,
  localInbound: boolean,
  hostSupports: boolean,
): boolean {
  if (!versionAsks) return false;
  if (!localInbound) return true;
  return hostSupports;
}

// awgPeerShape projects an AWG client (new publicKey/privateKey/preSharedKey/
// allowedIPs/keepAlive fields, or legacy id/password) to the peer shape the
// link/config generators consume — same fields as WireguardInboundPeer.
function awgPeerShape(c: AwgInboundSettings['clients'][number]): WireguardInboundPeer {
  return {
    privateKey: c.privateKey ?? '',
    publicKey: c.publicKey || (c.id ?? ''),
    preSharedKey: c.preSharedKey ?? '',
    allowedIPs: c.allowedIPs ?? [],
    keepAlive: c.keepAlive ?? 0,
    comment: '',
  } as WireguardInboundPeer;
}

// AwgVersion is the AmneziaWG protocol version a client config / share-link is
// generated for. '1.5' omits S3/S4, I1-I5, and HeaderProtectionKey; '2' adds
// S3/S4 + optional I1-I5 but omits HeaderProtectionKey; '3' adds
// HeaderProtectionKey. The server .conf's version is the ceiling — a client
// version higher than the server's breaks the handshake on must-match fields.
export type AwgVersion = '1.5' | '2' | '3' | '3.1';

const AWG_VERSION_ORDER: Record<AwgVersion, number> = { '1.5': 1, '2': 2, '3': 3, '3.1': 4 };

// awgVersionCeiling normalizes a stored awgVersion to one of the known
// values, defaulting to '2' (the safe, universally-accepted version) for
// absent/garbage values. Mirrors awg.NormalizeAWGVersion on the backend.
export function awgVersionCeiling(v: string | undefined | null): AwgVersion {
  if (v === '1.5' || v === '2' || v === '3' || v === '3.1') return v;
  return '2';
}

// awgVersionAtLeast reports whether target includes the feature set of floor
// (so callers gate per-version field emission: emit HeaderProtectionKey only
// when awgVersionAtLeast(v, '3'), etc.).
export function awgVersionAtLeast(target: AwgVersion, floor: AwgVersion): boolean {
  return AWG_VERSION_ORDER[target] >= AWG_VERSION_ORDER[floor];
}

// awgTimerEmit returns the shareable form of an AWG3 device-timer value, or ''
// when it is the kernel default and must be omitted. The value is a string that
// may carry an inclusive range ("100-500") — returned verbatim so the native
// kernel range survives into share-links and exported .conf text.
function awgTimerEmit(v: string | number | undefined): string {
  if (v === undefined || v === null) return '';
  const s = String(v).trim();
  if (s === '' || s === '0' || s === '0-0') return '';
  return s;
}

// finalizeLinkUrl renders a share-link URL. URLSearchParams writes a space as
// "+", but raw-grammar clients (Throne's AWG i1-i5 tags) read the query
// literally, and a literal "+" in a value is already %2B — so every remaining
// "+" is a space and must ride as %20.
function finalizeLinkUrl(url: URL): string {
  return url.toString().replaceAll('+', '%20');
}

export function genAwgLink(input: GenAwgLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const rawPeer = settings.clients?.[peerIndex];
  if (!rawPeer) return '';
  const peer = awgPeerShape(rawPeer);
  const localInbound = input.nodeId === null;
  const hostSupports3 = input.hostAwgSupport?.moduleAwg3 ?? false;
  const hostSupports31 = input.hostAwgSupport?.moduleAwg31 ?? false;

  const url = new URL(`amneziawg://${formatUrlHost(address)}:${port}`);
  url.username = peer.privateKey ?? '';

  // Server public key is derived from the inbound privateKey (Curve25519).
  const pubKey = wireguardServerPublicKey(settings.privateKey);
  if (pubKey.length > 0) url.searchParams.set('publickey', pubKey);
  const allowedAddresses = peer.allowedIPs.filter(Boolean);
  if (allowedAddresses.length > 0) {
    url.searchParams.set('address', allowedAddresses.join(','));
  }
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    url.searchParams.set('mtu', String(settings.mtu));
  }
  // AWG obfuscation params, gated by the inbound's awgVersion (the server
  // ceiling). Jc/Jmin/Jmax + S1/S2 + H1-H4 exist in every AWG version; S3/S4
  // and I1-I5 were added in AWG v2 (Android 2.0.1); HeaderProtectionKey is
  // AWG3-only (desktop 5.0.0.5 / Android 3.0.1). A version higher than the
  // server's must-match fields would break the handshake, so we never emit a
  // field set the server .conf does not carry.
  const v = awgVersionCeiling(settings.awgVersion);
  if (settings.jc) url.searchParams.set('jc', String(settings.jc));
  if (settings.jmin) url.searchParams.set('jmin', String(settings.jmin));
  if (settings.jmax) url.searchParams.set('jmax', String(settings.jmax));
  url.searchParams.set('s1', String(settings.s1));
  url.searchParams.set('s2', String(settings.s2));
  if (awgVersionAtLeast(v, '2')) {
    url.searchParams.set('s3', String(settings.s3));
    url.searchParams.set('s4', String(settings.s4));
  }
  if ((settings.h1 ?? '').trim()) url.searchParams.set('h1', settings.h1);
  if ((settings.h2 ?? '').trim()) url.searchParams.set('h2', settings.h2);
  if ((settings.h3 ?? '').trim()) url.searchParams.set('h3', settings.h3);
  if ((settings.h4 ?? '').trim()) url.searchParams.set('h4', settings.h4);
  // Budgeted all-or-nothing like every other emitter — this one was the odd
  // link out — then per field, since grammar is a property of the value.
  if (
    awgVersionAtLeast(v, '2') &&
    awgIBytes(settings.i1, settings.i2, settings.i3, settings.i4, settings.i5) <=
      awgWorstCaseIBytesBudget((settings.headerProtectionKey ?? '').trim() !== '')
  ) {
    for (const [key, value] of [
      ['i1', settings.i1],
      ['i2', settings.i2],
      ['i3', settings.i3],
      ['i4', settings.i4],
      ['i5', settings.i5],
    ] as Array<[string, string | undefined]>) {
      if (awgPortableIField(value)) url.searchParams.set(key, (value ?? '').trim());
    }
  }
  if (
    awgVersionFieldsAllowed(awgVersionAtLeast(v, '3'), localInbound, hostSupports3) &&
    (settings.headerProtectionKey ?? '').trim()
  ) {
    url.searchParams.set('headerprotectionkey', settings.headerProtectionKey);
  }
  // AWG3 device-level timers/padding — "0"/empty = kernel default. Only emitted
  // for v3. Values may be inclusive ranges ("100-500") and pass through verbatim.
  if (awgVersionFieldsAllowed(awgVersionAtLeast(v, '3'), localInbound, hostSupports3)) {
    const timers: Array<[string, string]> = [
      ['contentpaddingaddition', awgTimerEmit(settings.contentPaddingAddition)],
      ['rekeyaftertime', awgTimerEmit(settings.rekeyAfterTime)],
      ['rekeytimeout', awgTimerEmit(settings.rekeyTimeout)],
      ['rejectaftertime', awgTimerEmit(settings.rejectAfterTime)],
      ['keepalivetimeout', awgTimerEmit(settings.keepaliveTimeout)],
      ['maxhandshakeattempts', awgTimerEmit(settings.maxHandshakeAttempts)],
    ];
    for (const [key, val] of timers) {
      if (val) url.searchParams.set(key, val);
    }
  }
  if (awgVersionFieldsAllowed(awgVersionAtLeast(v, '3.1'), localInbound, hostSupports31)) {
    if (settings.randomTrailers) url.searchParams.set('randomtrailers', 'true');
    if (settings.disableCookies) url.searchParams.set('disablecookies', 'true');
  }
  if (settings.dns) url.searchParams.set('dns', settings.dns);
  if (peer.preSharedKey) url.searchParams.set('presharedkey', peer.preSharedKey);
  {
    const ka = collapseKeepaliveForVersion(peer.keepAlive, awgVersionAtLeast(v, '3'));
    if (ka) url.searchParams.set('keepalive', ka);
  }

  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
}

export function genAwgConfig(input: GenAwgLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const rawPeer = settings.clients?.[peerIndex];
  if (!rawPeer) return '';
  const peer = awgPeerShape(rawPeer);
  const localInbound = input.nodeId === null;
  const hostSupports3 = input.hostAwgSupport?.moduleAwg3 ?? false;
  const hostSupports31 = input.hostAwgSupport?.moduleAwg31 ?? false;

  const pubKey = wireguardServerPublicKey(settings.privateKey);

  const lines: string[] = [
    '[Interface]',
    `PrivateKey = ${peer.privateKey ?? ''}`,
    `Address = ${peer.allowedIPs.filter(Boolean).join(', ')}`,
    `DNS = ${settings.dns || '1.1.1.1, 1.0.0.1'}`,
  ];
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    lines.push(`MTU = ${settings.mtu}`);
  }
  // AWG obfuscation params in [Interface], gated by awgVersion (the server
  // ceiling — see genAwgLink). S3/S4 and I1-I5 are AWG v2+; HeaderProtectionKey
  // is AWG3-only. versionOverride clamps the emitted set to a version at or
  // below the ceiling (clients-page export selector); absent = ceiling.
  const ceiling = awgVersionCeiling(settings.awgVersion);
  const override =
    input.awgVersionOverride && awgVersionAtLeast(ceiling, input.awgVersionOverride)
      ? input.awgVersionOverride
      : ceiling;
  if (settings.jc) lines.push(`Jc = ${settings.jc}`);
  if (settings.jmin) lines.push(`Jmin = ${settings.jmin}`);
  if (settings.jmax) lines.push(`Jmax = ${settings.jmax}`);
  // Written always, zeros included: 0 means "do not pad", and a dropped line
  // makes the client pad to its own default instead. Only the version gates.
  lines.push(`S1 = ${settings.s1}`, `S2 = ${settings.s2}`);
  if (awgVersionAtLeast(override, '2')) {
    lines.push(`S3 = ${settings.s3}`, `S4 = ${settings.s4}`);
  }
  if ((settings.h1 ?? '').trim()) lines.push(`H1 = ${settings.h1}`);
  if ((settings.h2 ?? '').trim()) lines.push(`H2 = ${settings.h2}`);
  if ((settings.h3 ?? '').trim()) lines.push(`H3 = ${settings.h3}`);
  if ((settings.h4 ?? '').trim()) lines.push(`H4 = ${settings.h4}`);
  // Verbatim CPS tags ("<b 0xHEX>"), AWG v2+, and budgeted all-or-nothing like
  // every Go renderer: a set the kernel cannot read back must not be shown.
  if (
    awgVersionAtLeast(override, '2') &&
    awgIBytes(settings.i1, settings.i2, settings.i3, settings.i4, settings.i5) <=
      awgWorstCaseIBytesBudget((settings.headerProtectionKey ?? '').trim() !== '')
  ) {
    const iFields: Array<[string, string | undefined]> = [
      ['I1', settings.i1],
      ['I2', settings.i2],
      ['I3', settings.i3],
      ['I4', settings.i4],
      ['I5', settings.i5],
    ];
    for (const [key, value] of iFields) {
      if (awgPortableIField(value)) lines.push(`${key} = ${(value ?? '').trim()}`);
    }
  }
  // HeaderProtectionKey (AWG3) — written only at version '3'. Older awg-quick
  // builds reject the line ("Line unrecognized"), so it must never reach a v1/v2
  // config. S1-S4 >= 12 is required (enforced by the generator for v3).
  if (
    awgVersionFieldsAllowed(awgVersionAtLeast(override, '3'), localInbound, hostSupports3) &&
    (settings.headerProtectionKey ?? '').trim()
  ) {
    lines.push(`HeaderProtectionKey = ${settings.headerProtectionKey}`);
  }
  // AWG3 device-level timers/padding — "0"/empty = kernel default. Only for v3.
  // Values may be inclusive ranges ("100-500") and pass through verbatim.
  if (awgVersionFieldsAllowed(awgVersionAtLeast(override, '3'), localInbound, hostSupports3)) {
    const timerLines: Array<[string, string]> = [
      ['ContentPaddingAddition', awgTimerEmit(settings.contentPaddingAddition)],
      ['RekeyAfterTime', awgTimerEmit(settings.rekeyAfterTime)],
      ['RekeyTimeout', awgTimerEmit(settings.rekeyTimeout)],
      ['RejectAfterTime', awgTimerEmit(settings.rejectAfterTime)],
      ['KeepaliveTimeout', awgTimerEmit(settings.keepaliveTimeout)],
      ['MaxHandshakeAttempts', awgTimerEmit(settings.maxHandshakeAttempts)],
    ];
    for (const [key, val] of timerLines) {
      if (val) lines.push(`${key} = ${val}`);
    }
  }
  if (awgVersionFieldsAllowed(awgVersionAtLeast(override, '3.1'), localInbound, hostSupports31)) {
    if (settings.randomTrailers) lines.push('RandomTrailers = on');
    if (settings.disableCookies) lines.push('DisableCookies = on');
  }

  lines.push(
    '',
    `# ${remark}`,
    '[Peer]',
    `PublicKey = ${pubKey}`,
    'AllowedIPs = 0.0.0.0/0, ::/0',
    `Endpoint = ${formatUrlHost(address)}:${port}`,
  );
  if (peer.preSharedKey && peer.preSharedKey.length > 0) {
    lines.push(`PresharedKey = ${peer.preSharedKey}`);
  }
  {
    const ka = collapseKeepaliveForVersion(peer.keepAlive, awgVersionAtLeast(override, '3'));
    if (ka) {
      lines.push(`PersistentKeepalive = ${ka}`, '');
    }
  }
  return joinConfLines(lines);
}

export function genAwgConfigs(input: {
  inbound: Inbound;
  remark?: string;
  hostOverride?: string;
  fallbackHostname: string;
  nodeId?: number | null;
  hostAwgSupport?: { moduleAwg3: boolean; moduleAwg31: boolean };
}): string {
  const {
    inbound,
    remark = '',
    hostOverride = '',
    fallbackHostname,
    nodeId,
    hostAwgSupport,
  } = input;
  if (inbound.protocol !== 'awg') return '';
  const settings = inbound.settings as AwgInboundSettings;
  // Hosts reach awg as externalProxy entries (withHostEndpoints); with none,
  // every client is advertised on the inbound's own address.
  const endpoints = tunnelEndpoints(inbound, resolveAddr(inbound, hostOverride, fallbackHostname));
  return settings.clients
    .flatMap((c, i) =>
      endpoints.map((e) =>
        genAwgConfig({
          settings,
          address: e.address,
          port: e.port,
          remark: tunnelPeerRemark(remark, e.remark, i, c),
          peerIndex: i,
          nodeId,
          hostAwgSupport,
        }),
      ),
    )
    .join('\r\n');
}
// END LUCX-HOOK
