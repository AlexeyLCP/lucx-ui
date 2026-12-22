import { Base64, Wireguard } from '@/utils';
import { effectiveMtu } from '@/lib/xray/amneziawg-obfuscation';
import { AmneziaWGKeepAliveRangeSchema } from '@/schemas/primitives/keepalive';

import type { Inbound } from '@/schemas/api/inbound';
import type { AmneziawgInboundSettings } from '@/schemas/protocols/inbound/amneziawg';
import type { VlessClient } from '@/schemas/protocols/inbound/vless';
import type { VmessSecurity } from '@/schemas/protocols/shared/vmess';
import type {
  WireguardInboundPeer,
  WireguardInboundSettings,
} from '@/schemas/protocols/inbound/wireguard';
import type { AwgInboundSettings } from '@/schemas/protocols/inbound/awg'; // LUCX-HOOK: AWG
import type { ExternalProxyEntry } from '@/schemas/protocols/stream/external-proxy';
import type { FinalMaskStreamSettings } from '@/schemas/protocols/stream/finalmask';
import type { XHttpStreamSettings } from '@/schemas/protocols/stream/xhttp';

// LUCX-HOOK: AWG vpn:// builder helpers
import { collapseKeepaliveForVersion } from '@/lib/awg/timer';
import { bytesFromBase64Url, isQCompress, toBase64Url, vpnUriFromConf } from '@/lib/awg/vpnuri';
import { awgIBytes, awgWorstCaseIBytesBudget } from './awg-budget';
import { awgPortableIField } from './awg-descriptor';
// END LUCX-HOOK
import { resolveXmuxExclusivity } from './stream-wire-normalize';
import { parseGeckoPacketSize } from '@/lib/xray/forms/transport/FinalMaskForm';
import { UTLS_FINGERPRINT } from '@/schemas/primitives';
import { hasWgQuickHook, joinConfLines } from './conf-lines';
import { getHeaderValue } from './headers';
import { encodeOpenfluxLink } from './openflux-link';
import { genMasterdnsLink } from './masterdns-link'; // LUCX-HOOK: MasterDNSVPN config wrapper
import { gcm } from '@noble/ciphers/aes.js'; // LUCX-HOOK: csqtt link cipher
import { concatBytes, utf8ToBytes } from '@noble/ciphers/utils.js'; // LUCX-HOOK
import { sha256 } from '@noble/hashes/sha2.js'; // LUCX-HOOK
import { hmac } from '@noble/hashes/hmac.js'; // LUCX-HOOK
import { canEnableTlsFlow } from './protocol-capabilities';
import { deriveSpiderX } from './spider-x';
import { vlessEncryptionAuthKind } from './vless-encryption';
import { normalizeTuicCongestionController, resolveTuicServerSettings } from '@/lib/tuic';

// Share-link generators. Each per-protocol fn takes a typed inbound plus
// client overrides and returns a URL (or '' when the protocol doesn't
// support shareable links). The helpers below were previously static
// methods on the Inbound class; extracting them removes the
// XrayCommonClass dependency and lets these run against Zod-parsed data
// directly.

type ForceTls = 'same' | 'tls' | 'none';
const SHARE_HOSTNAME_RE =
  /^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$/;

// Wrap IPv6 literals in square brackets per RFC 3986; idempotent if already bracketed.
export function formatUrlHost(address: string): string {
  const bare = address.trim().replace(/^\[|\]$/g, '');
  return bare.includes(':') ? `[${bare}]` : bare;
}

// Extract the bare host from a `host:port`, `[ipv6]:port`, or bare `ipv6`/`host`
// target string without slicing bare IPv6 addresses on an internal ':'.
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

// xHTTP headers ship as Record<string, string> on the wire (Zod schema)
// rather than the legacy class's HeaderEntry[]. Lookup by case-folded key.
function xhttpHostFallback(xhttp: XHttpStreamSettings | undefined): string {
  return getHeaderValue(xhttp?.headers, 'host');
}

// Pull the bidirectional SplitHTTPConfig fields out of xhttp into a
// compact extra payload. Server-only fields (noSSEHeader, scMaxBufferedPosts,
// scStreamUpServerSecs, serverMaxHeaderBytes) are excluded — the client
// reading the share link wouldn't honor them.
function buildXhttpExtra(xhttp: XHttpStreamSettings | undefined): Record<string, unknown> | null {
  if (!xhttp) return null;
  const extra: Record<string, unknown> = {};

  if (typeof xhttp.mode === 'string' && xhttp.mode.length > 0) {
    extra.mode = xhttp.mode;
  }

  if (typeof xhttp.xPaddingBytes === 'string' && xhttp.xPaddingBytes.length > 0) {
    extra.xPaddingBytes = xhttp.xPaddingBytes;
  }
  if (xhttp.xPaddingObfsMode === true) {
    extra.xPaddingObfsMode = true;
    for (const k of [
      'xPaddingKey',
      'xPaddingHeader',
      'xPaddingPlacement',
      'xPaddingMethod',
    ] as const) {
      const v = xhttp[k];
      if (typeof v === 'string' && v.length > 0) extra[k] = v;
    }
  }

  const stringFields = [
    'uplinkHTTPMethod',
    'sessionIDPlacement',
    'sessionIDKey',
    'sessionIDTable',
    'sessionIDLength',
    'seqPlacement',
    'seqKey',
    'uplinkDataPlacement',
    'uplinkDataKey',
    'scMaxEachPostBytes',
    'scMinPostsIntervalMs',
  ] as const;
  // Values matching xray-core's own defaults stay off the wire — old panels
  // seeded them into every config and the literal values are a DPI
  // fingerprint (#5141). Mirrors the sub service's filter.
  const coreDefaults: Partial<Record<(typeof stringFields)[number], string>> = {
    scMaxEachPostBytes: '1000000',
    scMinPostsIntervalMs: '30',
  };
  for (const k of stringFields) {
    const v = xhttp[k];
    if (typeof v === 'string' && v.length > 0 && v !== coreDefaults[k]) extra[k] = v;
  }
  // xray-core #6258 renamed these fields, but older clients still read the
  // legacy names from share-link extra. Emit both names so one link works
  // across old and new clients while the stored panel config stays canonical.
  if (typeof extra.sessionIDPlacement === 'string') {
    extra.sessionPlacement = extra.sessionIDPlacement;
  }
  if (typeof extra.sessionIDKey === 'string') {
    extra.sessionKey = extra.sessionIDKey;
  }

  if (xhttp.xmux && Object.keys(xhttp.xmux).length > 0) {
    extra.xmux = resolveXmuxExclusivity(xhttp.xmux);
  }
  if (xhttp.downloadSettings && Object.keys(xhttp.downloadSettings).length > 0) {
    extra.downloadSettings = xhttp.downloadSettings;
  }
  if (xhttp.noGRPCHeader) extra.noGRPCHeader = true;
  if (xhttp.uplinkChunkSize && xhttp.uplinkChunkSize !== '0') {
    extra.uplinkChunkSize = xhttp.uplinkChunkSize;
  }

  // Headers on the wire are a record; emit them as a map upstream's
  // SplitHTTPConfig.headers expects, dropping Host (already on the URL).
  if (xhttp.headers && Object.keys(xhttp.headers).length > 0) {
    const headersMap: Record<string, string> = {};
    for (const [name, value] of Object.entries(xhttp.headers)) {
      if (name.toLowerCase() === 'host') continue;
      headersMap[name] = value;
    }
    if (Object.keys(headersMap).length > 0) extra.headers = headersMap;
  }

  return Object.keys(extra).length > 0 ? extra : null;
}

function applyXhttpExtraToObj(
  xhttp: XHttpStreamSettings | undefined,
  obj: Record<string, unknown>,
): void {
  if (!xhttp) return;
  if (typeof xhttp.xPaddingBytes === 'string' && xhttp.xPaddingBytes.length > 0) {
    obj.x_padding_bytes = xhttp.xPaddingBytes;
  }
  const extra = buildXhttpExtra(xhttp);
  if (!extra) return;
  for (const [k, v] of Object.entries(extra)) obj[k] = v;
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

function applyFinalMaskToObj(
  finalmask: FinalMaskStreamSettings | undefined,
  obj: Record<string, unknown>,
): void {
  const payload = serializeFinalMask(finalmask);
  if (payload.length > 0) obj.fm = payload;
}

function externalProxyAlpn(value: ExternalProxyEntry['alpn']): string {
  if (Array.isArray(value)) return value.filter(Boolean).join(',');
  return '';
}

function externalProxyPins(value: ExternalProxyEntry['pinnedPeerCertSha256']): string {
  if (Array.isArray(value)) return value.filter(Boolean).join(',');
  return '';
}

// Xray drops cipherSuites under every uTLS fingerprint and reads an empty one as
// chrome, so a link carrying cs must ask for unsafe; the sub server does the same.
function pinUnsafeFingerprintForCipherSuites(
  link: URLSearchParams | Record<string, unknown>,
): void {
  if (link instanceof URLSearchParams) {
    if (link.get('cs') && !link.get('fp')) link.set('fp', UTLS_FINGERPRINT.UTLS_UNSAFE);
  } else if (link.cs && !link.fp) {
    link.fp = UTLS_FINGERPRINT.UTLS_UNSAFE;
  }
}

function applyExternalProxyTLSObj(
  externalProxy: ExternalProxyEntry | null | undefined,
  obj: Record<string, unknown>,
  security: string,
): void {
  if (!externalProxy || security !== 'tls') return;
  const sni =
    externalProxy.sni && externalProxy.sni.length > 0 ? externalProxy.sni : externalProxy.dest;
  if (sni && sni.length > 0) obj.sni = sni;
  if (externalProxy.fingerprint && externalProxy.fingerprint.length > 0)
    obj.fp = externalProxy.fingerprint;
  const alpn = externalProxyAlpn(externalProxy.alpn);
  if (alpn.length > 0) obj.alpn = alpn;
  const pins = externalProxyPins(externalProxy.pinnedPeerCertSha256);
  if (pins.length > 0) obj.pcs = pins;
  if (externalProxy.verifyPeerCertByName && externalProxy.verifyPeerCertByName.length > 0) {
    obj.vcn = externalProxy.verifyPeerCertByName;
  }
  if (externalProxy.echConfigList && externalProxy.echConfigList.length > 0)
    obj.ech = externalProxy.echConfigList;
  if (externalProxy.cipherSuites && externalProxy.cipherSuites.length > 0)
    obj.cs = externalProxy.cipherSuites;
}

// Host header / path overrides from a Host-backed externalProxy entry, mirroring
// the backend's applyEndpointHostPath: only rewrites the fields the transport
// already emits, never adds spurious ones.
function applyExternalProxyHostPathObj(
  externalProxy: ExternalProxyEntry | null | undefined,
  obj: Record<string, unknown>,
): void {
  if (!externalProxy) return;
  const hostHeader = externalProxy.hostHeader ?? '';
  if (hostHeader.length > 0 && 'host' in obj) obj.host = hostHeader;
  const path = externalProxy.path ?? '';
  if (path.length > 0 && 'path' in obj) obj.path = path;
}

function applyExternalProxyHostPath(
  externalProxy: ExternalProxyEntry | null | undefined,
  params: URLSearchParams,
): void {
  if (!externalProxy) return;
  const hostHeader = externalProxy.hostHeader ?? '';
  if (hostHeader.length > 0 && params.has('host')) params.set('host', hostHeader);
  const path = externalProxy.path ?? '';
  if (path.length > 0 && params.has('path')) params.set('path', path);
}

export interface GenVmessLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  forceTls?: ForceTls;
  remark?: string;
  clientId: string;
  security?: VmessSecurity;
  externalProxy?: ExternalProxyEntry | null;
}

// VMess share link: `vmess://` followed by base64-encoded JSON. The JSON
// schema is the v2rayN-compatible "v2" shape. Returns '' if the inbound
// is not vmess so dispatcher code can fall through cleanly.
export function genVmessLink(input: GenVmessLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    forceTls = 'same',
    remark = '',
    clientId,
    security,
    externalProxy = null,
  } = input;

  if (inbound.protocol !== 'vmess') return '';

  const stream = inbound.streamSettings;
  if (!stream) return '';

  const tls = forceTls === 'same' ? (stream.security ?? 'none') : forceTls;
  const obj: Record<string, unknown> = {
    v: '2',
    ps: remark,
    add: address,
    port,
    id: clientId,
    scy: security,
    net: stream.network,
    tls,
  };

  if (stream.network === 'tcp') {
    const tcp = stream.tcpSettings;
    const header = tcp.header;
    if (header) {
      obj.type = header.type;
      if (header.type === 'http') {
        const request = header.request;
        if (request) {
          obj.path = request.path.join(',');
          const host =
            getHeaderValue(header.response?.headers, 'host') ||
            getHeaderValue(request.headers, 'host');
          if (host) obj.host = host;
        }
      }
    } else {
      obj.type = 'none';
    }
  } else if (stream.network === 'kcp') {
    const kcp = stream.kcpSettings;
    obj.mtu = kcp.mtu;
    obj.tti = kcp.tti;
  } else if (stream.network === 'ws') {
    const ws = stream.wsSettings;
    obj.path = ws.path;
    obj.host = ws.host.length > 0 ? ws.host : getHeaderValue(ws.headers, 'host');
  } else if (stream.network === 'grpc') {
    const grpc = stream.grpcSettings;
    obj.path = grpc.serviceName;
    obj.authority = grpc.authority;
    if (grpc.multiMode) obj.type = 'multi';
  } else if (stream.network === 'httpupgrade') {
    const hu = stream.httpupgradeSettings;
    obj.path = hu.path;
    obj.host = hu.host.length > 0 ? hu.host : getHeaderValue(hu.headers, 'host');
  } else if (stream.network === 'xhttp') {
    const xhttp = stream.xhttpSettings;
    obj.path = xhttp.path;
    obj.host = xhttp.host.length > 0 ? xhttp.host : xhttpHostFallback(xhttp);
    obj.type = xhttp.mode;
    applyXhttpExtraToObj(xhttp, obj);
  }

  applyFinalMaskToObj(stream.finalmask, obj);

  if (tls === 'tls' && stream.security === 'tls') {
    const tlsSettings = stream.tlsSettings;
    if (tlsSettings.serverName.length > 0) obj.sni = tlsSettings.serverName;
    if (tlsSettings.settings.fingerprint.length > 0) obj.fp = tlsSettings.settings.fingerprint;
    if (tlsSettings.alpn.length > 0) obj.alpn = tlsSettings.alpn.join(',');
    if (tlsSettings.settings.echConfigList.length > 0) obj.ech = tlsSettings.settings.echConfigList;
    if (tlsSettings.settings.verifyPeerCertByName.length > 0) {
      obj.vcn = tlsSettings.settings.verifyPeerCertByName;
    }
    if (tlsSettings.settings.pinnedPeerCertSha256.length > 0) {
      obj.pcs = tlsSettings.settings.pinnedPeerCertSha256.join(',');
    }
    if (tlsSettings.cipherSuites && tlsSettings.cipherSuites.length > 0) {
      obj.cs = tlsSettings.cipherSuites;
    }
  }

  applyExternalProxyTLSObj(externalProxy, obj, tls);
  applyExternalProxyHostPathObj(externalProxy, obj);
  pinUnsafeFingerprintForCipherSuites(obj);

  return 'vmess://' + Base64.encode(JSON.stringify(obj, null, 2));
}

// Param-style helpers (vless/trojan/ss/hysteria links). These mirror the
// legacy applyXhttpExtraToParams / applyFinalMaskToParams /
// applyExternalProxyTLSParams but write to a URLSearchParams instance
// directly. Number values get coerced via .toString() on set — same as
// what URLSearchParams does internally so the resulting URL bytes match.

function applyXhttpExtraToParams(
  xhttp: XHttpStreamSettings | undefined,
  params: URLSearchParams,
): void {
  if (!xhttp) return;
  params.set('path', xhttp.path);
  const host = xhttp.host.length > 0 ? xhttp.host : xhttpHostFallback(xhttp);
  params.set('host', host);
  params.set('mode', xhttp.mode);
  if (typeof xhttp.xPaddingBytes === 'string' && xhttp.xPaddingBytes.length > 0) {
    params.set('x_padding_bytes', xhttp.xPaddingBytes);
  }
  const extra = buildXhttpExtra(xhttp);
  if (extra) params.set('extra', JSON.stringify(extra));
}

function applyFinalMaskToParams(
  finalmask: FinalMaskStreamSettings | undefined,
  params: URLSearchParams,
): void {
  const payload = serializeFinalMask(finalmask);
  if (payload.length > 0) params.set('fm', payload);
}

function applyExternalProxyTLSParams(
  externalProxy: ExternalProxyEntry | null | undefined,
  params: URLSearchParams,
  security: string,
): void {
  if (!externalProxy || security !== 'tls') return;
  const sni =
    externalProxy.sni && externalProxy.sni.length > 0 ? externalProxy.sni : externalProxy.dest;
  if (sni && sni.length > 0) params.set('sni', sni);
  if (externalProxy.fingerprint && externalProxy.fingerprint.length > 0)
    params.set('fp', externalProxy.fingerprint);
  const alpn = externalProxyAlpn(externalProxy.alpn);
  if (alpn.length > 0) params.set('alpn', alpn);
  const pins = externalProxyPins(externalProxy.pinnedPeerCertSha256);
  if (pins.length > 0) params.set('pcs', pins);
  if (externalProxy.verifyPeerCertByName && externalProxy.verifyPeerCertByName.length > 0) {
    params.set('vcn', externalProxy.verifyPeerCertByName);
  }
  if (externalProxy.echConfigList && externalProxy.echConfigList.length > 0)
    params.set('ech', externalProxy.echConfigList);
  if (externalProxy.cipherSuites && externalProxy.cipherSuites.length > 0)
    params.set('cs', externalProxy.cipherSuites);
}

export interface GenVlessLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  forceTls?: ForceTls;
  remark?: string;
  clientId: string;
  clientKey?: string;
  flow?: VlessClient['flow'];
  externalProxy?: ExternalProxyEntry | null;
}

// Mirror of the Go applyVlessRoute: bake a single 0-65535 value into the UUID's
// 3rd group (bytes 6-7), which xray reads as the vless route. Empty/invalid/non-
// UUID input is returned unchanged.
export function applyVlessRoute(id: string, route: string | undefined): string {
  const r = (route ?? '').trim();
  if (r === '' || !/^\d{1,5}$/.test(r)) return id;
  const n = Number(r);
  if (n > 65535) return id;
  if (!/^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/.test(id))
    return id;
  return id.slice(0, 14) + n.toString(16).padStart(4, '0') + id.slice(18);
}

// VLESS share link: vless://<uuid>@<host>:<port>?<query>#<remark>. The
// query carries network type, encryption, network-specific knobs, and
// security-specific knobs (TLS fingerprint/alpn/sni or Reality
// pbk/sid/spx). Returns '' if the inbound isn't vless.
export function genVlessLink(input: GenVlessLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    forceTls = 'same',
    remark = '',
    clientId,
    clientKey = '',
    flow = '',
    externalProxy = null,
  } = input;

  if (inbound.protocol !== 'vless') return '';
  const stream = inbound.streamSettings;
  if (!stream) return '';

  const security = forceTls === 'same' ? stream.security : forceTls;
  const params = new URLSearchParams();
  params.set('type', stream.network ?? 'tcp');
  params.set('encryption', inbound.settings.encryption);

  if (stream.network === 'tcp') {
    const tcp = stream.tcpSettings;
    if (tcp.header?.type === 'http') {
      const request = tcp.header.request;
      if (request) {
        params.set('path', request.path.join(','));
        const host =
          getHeaderValue(tcp.header.response?.headers, 'host') ||
          getHeaderValue(request.headers, 'host');
        if (host) params.set('host', host);
        params.set('headerType', 'http');
      }
    }
  } else if (stream.network === 'kcp') {
    const kcp = stream.kcpSettings;
    params.set('mtu', String(kcp.mtu));
    params.set('tti', String(kcp.tti));
  } else if (stream.network === 'ws') {
    const ws = stream.wsSettings;
    params.set('path', ws.path);
    params.set('host', ws.host.length > 0 ? ws.host : getHeaderValue(ws.headers, 'host'));
  } else if (stream.network === 'grpc') {
    const grpc = stream.grpcSettings;
    params.set('serviceName', grpc.serviceName);
    params.set('authority', grpc.authority);
    if (grpc.multiMode) params.set('mode', 'multi');
  } else if (stream.network === 'httpupgrade') {
    const hu = stream.httpupgradeSettings;
    params.set('path', hu.path);
    params.set('host', hu.host.length > 0 ? hu.host : getHeaderValue(hu.headers, 'host'));
  } else if (stream.network === 'xhttp') {
    applyXhttpExtraToParams(stream.xhttpSettings, params);
  }

  applyFinalMaskToParams(stream.finalmask, params);
  applyExternalProxyHostPath(externalProxy, params);

  if (security === 'tls') {
    params.set('security', 'tls');
    if (stream.security === 'tls') {
      const tls = stream.tlsSettings;
      if (tls.settings.fingerprint.length > 0) params.set('fp', tls.settings.fingerprint);
      params.set('alpn', tls.alpn.join(','));
      if (tls.serverName.length > 0) params.set('sni', tls.serverName);
      if (tls.settings.echConfigList.length > 0) params.set('ech', tls.settings.echConfigList);
      if (tls.settings.verifyPeerCertByName.length > 0) {
        params.set('vcn', tls.settings.verifyPeerCertByName);
      }
      if (tls.settings.pinnedPeerCertSha256.length > 0) {
        params.set('pcs', tls.settings.pinnedPeerCertSha256.join(','));
      }
      if (tls.cipherSuites && tls.cipherSuites.length > 0) {
        params.set('cs', tls.cipherSuites);
      }
    }
    applyExternalProxyTLSParams(externalProxy, params, security);
  } else if (security === 'reality') {
    params.set('security', 'reality');
    params.set('support-x25519mlkem768', 'true');
    if (stream.security === 'reality') {
      const reality = stream.realitySettings;
      params.set('pbk', reality.settings.publicKey);
      params.set('fp', reality.settings.fingerprint);

      const sni =
        reality.settings.serverName ||
        reality.serverNames?.[0] ||
        extractTargetHost(reality.target);

      if (sni && sni.length > 0) params.set('sni', sni);

      if (reality.shortIds.length > 0) params.set('sid', reality.shortIds[0]);
      const spx = deriveSpiderX(reality.settings.spiderX, clientKey);
      if (spx.length > 0) params.set('spx', spx);
      if (reality.settings.mldsa65Verify.length > 0)
        params.set('pqv', reality.settings.mldsa65Verify);
    }
  } else {
    params.set('security', 'none');
  }

  // Same gate as the backend's vlessFlowAllowed and the form's flow field, so the
  // panel link, share link and subscription agree.
  if (
    flow.length > 0 &&
    canEnableTlsFlow({
      protocol: inbound.protocol,
      settings: inbound.settings,
      streamSettings: stream,
    })
  ) {
    params.set('flow', flow);
  }

  pinUnsafeFingerprintForCipherSuites(params);
  const url = new URL(
    `vless://${encodeURIComponent(applyVlessRoute(clientId, externalProxy?.vlessRoute))}@${formatUrlHost(address)}:${port}`,
  );
  for (const [key, value] of params) url.searchParams.set(key, value);
  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
}

// Shared network-branch writer used by trojan + shadowsocks links.
// VLESS and VMess don't call this because they have minor per-protocol
// quirks inline (vmess maps `multi` differently into obj.type; vless sets
// encryption=none up-front).
function writeNetworkParams(
  stream: NonNullable<Inbound['streamSettings']>,
  params: URLSearchParams,
): void {
  if (stream.network === 'tcp') {
    const tcp = stream.tcpSettings;
    if (tcp.header?.type === 'http') {
      const request = tcp.header.request;
      if (request) {
        params.set('path', request.path.join(','));
        const host =
          getHeaderValue(tcp.header.response?.headers, 'host') ||
          getHeaderValue(request.headers, 'host');
        if (host) params.set('host', host);
        params.set('headerType', 'http');
      }
    }
  } else if (stream.network === 'kcp') {
    const kcp = stream.kcpSettings;
    params.set('mtu', String(kcp.mtu));
    params.set('tti', String(kcp.tti));
  } else if (stream.network === 'ws') {
    const ws = stream.wsSettings;
    params.set('path', ws.path);
    params.set('host', ws.host.length > 0 ? ws.host : getHeaderValue(ws.headers, 'host'));
  } else if (stream.network === 'grpc') {
    const grpc = stream.grpcSettings;
    params.set('serviceName', grpc.serviceName);
    params.set('authority', grpc.authority);
    if (grpc.multiMode) params.set('mode', 'multi');
  } else if (stream.network === 'httpupgrade') {
    const hu = stream.httpupgradeSettings;
    params.set('path', hu.path);
    params.set('host', hu.host.length > 0 ? hu.host : getHeaderValue(hu.headers, 'host'));
  } else if (stream.network === 'xhttp') {
    applyXhttpExtraToParams(stream.xhttpSettings, params);
  }
}

function writeTlsParams(
  stream: NonNullable<Inbound['streamSettings']>,
  params: URLSearchParams,
): void {
  if (stream.security !== 'tls') return;
  const tls = stream.tlsSettings;
  if (tls.settings.fingerprint.length > 0) params.set('fp', tls.settings.fingerprint);
  params.set('alpn', tls.alpn.join(','));
  if (tls.settings.echConfigList.length > 0) params.set('ech', tls.settings.echConfigList);
  if (tls.serverName.length > 0) params.set('sni', tls.serverName);
  if (tls.settings.verifyPeerCertByName.length > 0) {
    params.set('vcn', tls.settings.verifyPeerCertByName);
  }
  if (tls.settings.pinnedPeerCertSha256.length > 0) {
    params.set('pcs', tls.settings.pinnedPeerCertSha256.join(','));
  }
  if (tls.cipherSuites && tls.cipherSuites.length > 0) {
    params.set('cs', tls.cipherSuites);
  }
}

// Reality query-string writer shared by VLESS and Trojan. Preserves the
// legacy SNI-omission quirk (see genVlessLink for the full story).
function writeRealityParams(
  stream: NonNullable<Inbound['streamSettings']>,
  params: URLSearchParams,
  clientKey: string,
): void {
  if (stream.security !== 'reality') return;
  const reality = stream.realitySettings;
  params.set('pbk', reality.settings.publicKey);
  params.set('fp', reality.settings.fingerprint);

  const sni =
    reality.settings.serverName || reality.serverNames?.[0] || extractTargetHost(reality.target);

  if (sni && sni.length > 0) params.set('sni', sni);

  if (reality.shortIds.length > 0) params.set('sid', reality.shortIds[0]);
  const spx = deriveSpiderX(reality.settings.spiderX, clientKey);
  if (spx.length > 0) params.set('spx', spx);
  if (reality.settings.mldsa65Verify.length > 0) params.set('pqv', reality.settings.mldsa65Verify);
}

export interface GenTrojanLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  forceTls?: ForceTls;
  remark?: string;
  clientPassword: string;
  clientKey?: string;
  externalProxy?: ExternalProxyEntry | null;
}

// Trojan share link: trojan://<password>@<host>:<port>?<query>#<remark>.
// Same query-string shape as VLESS minus the `encryption` and `flow`
// fields. Returns '' if the inbound isn't trojan.
export function genTrojanLink(input: GenTrojanLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    forceTls = 'same',
    remark = '',
    clientPassword,
    clientKey = '',
    externalProxy = null,
  } = input;

  if (inbound.protocol !== 'trojan') return '';
  const stream = inbound.streamSettings;
  if (!stream) return '';

  const security = forceTls === 'same' ? stream.security : forceTls;
  const params = new URLSearchParams();
  params.set('type', stream.network ?? 'tcp');

  writeNetworkParams(stream, params);
  applyFinalMaskToParams(stream.finalmask, params);
  applyExternalProxyHostPath(externalProxy, params);

  if (security === 'tls') {
    params.set('security', 'tls');
    writeTlsParams(stream, params);
    applyExternalProxyTLSParams(externalProxy, params, security);
  } else if (security === 'reality') {
    params.set('security', 'reality');
    writeRealityParams(stream, params, clientKey);
  } else {
    params.set('security', 'none');
  }

  pinUnsafeFingerprintForCipherSuites(params);
  const url = new URL(
    `trojan://${encodeURIComponent(clientPassword)}@${formatUrlHost(address)}:${port}`,
  );
  for (const [key, value] of params) url.searchParams.set(key, value);
  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
}

export interface GenShadowsocksLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  forceTls?: ForceTls;
  remark?: string;
  clientPassword?: string;
  externalProxy?: ExternalProxyEntry | null;
}

// Shadowsocks share link: base64(method:clientPw) for legacy SS, and
// percent-encoded method:serverPw:clientPw for 2022-blake3 (SIP022).
export function genShadowsocksLink(input: GenShadowsocksLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    forceTls = 'same',
    remark = '',
    clientPassword = '',
    externalProxy = null,
  } = input;

  if (inbound.protocol !== 'shadowsocks') return '';
  const stream = inbound.streamSettings;
  if (!stream) return '';
  const settings = inbound.settings;

  const security = forceTls === 'same' ? stream.security : forceTls;
  const params = new URLSearchParams();
  params.set('type', stream.network ?? 'tcp');

  writeNetworkParams(stream, params);
  applyFinalMaskToParams(stream.finalmask, params);
  applyExternalProxyHostPath(externalProxy, params);

  if (security === 'tls') {
    params.set('security', 'tls');
    writeTlsParams(stream, params);
    applyExternalProxyTLSParams(externalProxy, params, security);
  }

  // SIP002 clients (v2rayN) ignore type/headerType/host/path and only read
  // `plugin`. Re-encode a TCP http header as obfs-local so they build a
  // matching tcp/http outbound (v2rayN forces request path "/").
  if ((stream.network ?? 'tcp') === 'tcp' && params.get('headerType') === 'http') {
    const host = params.get('host') ?? '';
    params.delete('type');
    params.delete('headerType');
    params.delete('host');
    params.delete('path');
    params.set('plugin', `obfs-local;obfs=http;obfs-host=${host}`);
  }

  pinUnsafeFingerprintForCipherSuites(params);
  const isSS2022 = settings.method.substring(0, 4) === '2022';
  const passwords: string[] = [];
  if (isSS2022) {
    passwords.push(settings.password);
    if (clientPassword.length > 0) passwords.push(clientPassword);
  } else {
    passwords.push(clientPassword.length > 0 ? clientPassword : settings.password);
  }

  if (isSS2022) {
    // SIP022 (2022-blake3-*) forbids base64 userinfo: method and each key are
    // percent-encoded, joined by literal ':' separators. Built by hand because
    // `new URL` would re-encode the inner key separator to %3A.
    const userinfo = [settings.method, ...passwords].map(encodeURIComponent).join(':');
    let link = `ss://${userinfo}@${formatUrlHost(address)}:${port}`;
    const query = params.toString();
    if (query) link += `?${query}`;
    link += `#${encodeURIComponent(remark)}`;
    return link;
  }

  // SIP002 userinfo is base64(method:pw).
  const userinfo = Base64.encode(`${settings.method}:${passwords.join(':')}`, true);
  const url = new URL(`ss://${userinfo}@${formatUrlHost(address)}:${port}`);
  for (const [key, value] of params) url.searchParams.set(key, value);
  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
}

export interface GenHysteriaLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  remark?: string;
  clientAuth: string;
  externalProxy?: ExternalProxyEntry | null;
}

// Hysteria2's pinSHA256 must be a 64-char lowercase hex string — Xray-core
// clients hex-decode it and crash on a base64 value. The panel stores pins as
// base64 (xray-core's native TLS format / the generate button) or hex, either
// bare or colon-separated as `openssl x509 -fingerprint -sha256` emits it. Each
// entry is coerced to bare hex. Values that are neither a 32-byte hex nor a
// 32-byte base64 SHA-256 pass through unchanged.
function hysteriaPinHex(pin: string): string {
  const stripped = pin.trim().replace(/:/g, '');
  if (/^[0-9a-fA-F]{64}$/.test(stripped)) return stripped.toLowerCase();
  try {
    const binary = atob(pin.trim().replace(/-/g, '+').replace(/_/g, '/'));
    if (binary.length !== 32) return pin;
    let hex = '';
    for (let i = 0; i < binary.length; i++) {
      hex += binary.charCodeAt(i).toString(16).padStart(2, '0');
    }
    return hex;
  } catch {
    return pin;
  }
}

// Hysteria2 hop range advertised as `mport`. xray-core 26.9.9 moved hopping
// from finalmask.quicParams.udpHop to a 'udphop' UDP mask; inbounds stored
// before the upgrade still carry the old key.
function udpHopPorts(stream: NonNullable<Inbound['streamSettings']>): string {
  for (const mask of stream.finalmask?.udp ?? []) {
    if (mask.type !== 'udphop') continue;
    const ports = mask.settings?.remotePorts;
    if (typeof ports === 'string' && ports.trim().length > 0) return ports.trim();
  }
  return stream.finalmask?.quicParams?.udpHop?.ports?.trim() ?? '';
}

// Hysteria share link: hysteria2://<auth>@<host>:<port>?<query>#<remark>.
// The scheme is always hysteria2 — xray-core builds version 2 only, so the
// settings schema pins it there and the subscription server emits the same
// scheme. Salamander obfuscation pulls its password from
// finalmask.udp[type=salamander] when present; the broader finalmask payload
// still rides under `fm` like the other links.
//
// Note: legacy genHysteriaLink reads stream.tls.settings.allowInsecure,
// which isn't a field on TlsStreamSettings.Settings — the guard is always
// false. We omit the `insecure` param here to stay byte-stable.
export function genHysteriaLink(input: GenHysteriaLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    remark = '',
    clientAuth,
    externalProxy = null,
  } = input;

  if (inbound.protocol !== 'hysteria') return '';
  const stream = inbound.streamSettings;
  if (!stream || stream.security !== 'tls') return '';

  const scheme = 'hysteria2';

  const params = new URLSearchParams();
  params.set('security', 'tls');
  const tls = stream.tlsSettings;
  if (tls.settings.fingerprint.length > 0) params.set('fp', tls.settings.fingerprint);
  if (tls.alpn.length > 0) params.set('alpn', tls.alpn.join(','));
  if (tls.settings.echConfigList.length > 0) params.set('ech', tls.settings.echConfigList);
  if (tls.serverName.length > 0) params.set('sni', tls.serverName);
  if (tls.settings.verifyPeerCertByName.length > 0) {
    params.set('vcn', tls.settings.verifyPeerCertByName);
  }
  if (tls.settings.pinnedPeerCertSha256.length > 0) {
    params.set('pinSHA256', tls.settings.pinnedPeerCertSha256.map(hysteriaPinHex).join(','));
  }
  // An external-proxy entry can pin a different endpoint's certificate.
  // Hysteria carries it as hex `pinSHA256` (not the `pcs` other protocols
  // use), so coerce each entry through hysteriaPinHex like the main pin.
  if (Array.isArray(externalProxy?.pinnedPeerCertSha256)) {
    const epPins = externalProxy.pinnedPeerCertSha256.filter(Boolean).map(hysteriaPinHex);
    if (epPins.length > 0) params.set('pinSHA256', epPins.join(','));
  }

  const udpMasks = stream.finalmask?.udp;
  if (Array.isArray(udpMasks)) {
    const salamander = udpMasks.find((m) => m?.type === 'salamander');
    const obfsPassword = salamander?.settings?.password;
    if (typeof obfsPassword === 'string' && obfsPassword.length > 0) {
      // packetSize (Gecko mode) exports via v2rayN's native fields; the
      // experimental fm=<json> dump breaks mihomo and other strict clients.
      const range = parseGeckoPacketSize(salamander?.settings?.packetSize);
      if (range) {
        params.set('obfs', 'gecko');
        params.set('minPacketSize', String(range.min));
        params.set('maxPacketSize', String(range.max));
      } else {
        params.set('obfs', 'salamander');
      }
      params.set('obfs-password', obfsPassword);
    }
  }

  const hopPorts = udpHopPorts(stream);
  if (hopPorts.length > 0) {
    params.set('mport', hopPorts);
  }

  const url = new URL(
    `${scheme}://${encodeURIComponent(clientAuth)}@${formatUrlHost(address)}:${port}`,
  );
  for (const [key, value] of params) url.searchParams.set(key, value);
  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
}

export interface GenMtprotoLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  clientSecret?: string;
}

// Builds a per-client Telegram proxy deep link for an mtproto inbound from the
// client's own FakeTLS secret. No remark fragment is added: Telegram proxy deep
// links have no name field, and a trailing "#remark" gets folded into the last
// query value by lenient parsers, breaking the server address. The panel shows
// the remark separately from the link.
export function genMtprotoLink(input: GenMtprotoLinkInput): string {
  const { inbound, address, port = inbound.port, clientSecret = '' } = input;
  if (inbound.protocol !== 'mtproto') return '';
  if (clientSecret.length === 0) return '';
  const url = new URL('tg://proxy');
  url.searchParams.set('server', address);
  url.searchParams.set('port', String(port));
  url.searchParams.set('secret', clientSecret);
  return finalizeLinkUrl(url);
}

export interface GenTuicLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  remark?: string;
  clientUuid?: string;
  clientPassword?: string;
  externalProxy?: ExternalProxyEntry | null;
}

export function genTuicLink(input: GenTuicLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    remark = '',
    clientUuid = '',
    clientPassword = '',
    externalProxy = null,
  } = input;
  if (!clientUuid || !clientPassword) return '';

  const rawSettings = inbound.settings as Record<string, unknown>;
  const server = resolveTuicServerSettings(rawSettings);
  const host = formatUrlHost(externalProxy?.dest || address);
  const targetPort = externalProxy?.port || port;

  const url = new URL(
    `tuic://${encodeURIComponent(clientUuid)}:${encodeURIComponent(clientPassword)}@${host}:${targetPort}`,
  );
  const cc = normalizeTuicCongestionController(
    server.congestion_control ?? rawSettings.congestion_control,
  );
  url.searchParams.set('congestion_control', cc);

  const epAlpn = externalProxyAlpn(externalProxy?.alpn);
  const alpn =
    epAlpn ||
    (Array.isArray(server.alpn) && server.alpn.length > 0
      ? (server.alpn as string[]).join(',')
      : null) ||
    (Array.isArray(rawSettings.alpn) && rawSettings.alpn.length > 0
      ? (rawSettings.alpn as string[]).join(',')
      : null) ||
    'h3,spdy/3.1';
  url.searchParams.set('alpn', alpn);

  const sni = externalProxy?.sni || (server.sni as string) || (rawSettings.sni as string);
  if (sni) {
    url.searchParams.set('sni', sni);
  }
  const udpRelay =
    (server.udp_relay_mode as string) || (rawSettings.udp_relay_mode as string) || 'native';
  url.searchParams.set('udp_relay_mode', udpRelay);

  const allowInsecure = externalProxy?.allowInsecure ? '1' : '0';
  url.searchParams.set('allow_insecure', allowInsecure);

  if (remark) {
    url.hash = encodeURIComponent(remark);
  }

  return finalizeLinkUrl(url);
}

export interface GenWireguardLinkInput {
  settings: WireguardInboundSettings;
  address: string;
  port: number;
  remark?: string;
  peerIndex: number;
  finalmask?: FinalMaskStreamSettings;
}

// Wireguard share link: wireguard://<peerPrivKey>@<host>:<port>
//   ?publickey=<serverPub>&address=<peerAllowedIP>&mtu=<mtu>#<remark>
// pubKey is derived from the server's secretKey via Wireguard.generateKeypair
// at call time (Zod's schema stores secretKey only — pubKey isn't on the
// wire). Returns '' when the peer index is out of bounds.
export function genWireguardLink(input: GenWireguardLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const peer = settings.peers[peerIndex];
  // LUCX-HOOK: public-only imports cannot produce usable client credentials.
  if (!peer?.privateKey) return '';
  // END LUCX-HOOK

  const url = new URL(`wireguard://${formatUrlHost(address)}:${port}`);
  url.username = peer.privateKey ?? '';

  const pubKey = Wireguard.derivePublicKey(settings.secretKey);
  if (pubKey.length > 0) url.searchParams.set('publickey', pubKey);
  if (peer.allowedIPs.length > 0) {
    url.searchParams.set('address', peer.allowedIPs.join(','));
  }
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    url.searchParams.set('mtu', String(settings.mtu));
  }
  applyFinalMaskToParams(input.finalmask, url.searchParams);

  url.hash = encodeURIComponent(remark);
  return finalizeLinkUrl(url);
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
  // LUCX-HOOK: public-only imports cannot produce usable client credentials.
  if (!peer?.privateKey) return '';
  // END LUCX-HOOK

  const pubKey = Wireguard.derivePublicKey(settings.secretKey);

  const lines = [
    '[Interface]',
    `PrivateKey = ${peer.privateKey ?? ''}`,
    `Address = ${peer.allowedIPs.join(', ')}`,
    `DNS = ${settings.dns || '1.1.1.1, 1.0.0.1'}`,
  ];
  if (typeof settings.mtu === 'number' && settings.mtu > 0) {
    lines.push(`MTU = ${settings.mtu}`);
  }
  lines.push('', `# ${remark}`, '[Peer]', `PublicKey = ${pubKey}`, 'AllowedIPs = 0.0.0.0/0, ::/0');
  lines.push(`Endpoint = ${formatUrlHost(address)}:${port}`);
  if (peer.preSharedKey && peer.preSharedKey.length > 0) {
    lines.push(`PresharedKey = ${peer.preSharedKey}`);
  }
  // LUCX-HOOK: zero S is "do not pad" — the line stays in the .conf even
  // when 0, or the client pads to its own default; keepalive emits AWG3
  // ranges (awgTimerEmit), I-fields go through the portable filter.
  const ka = awgTimerEmit(peer.keepAlive as string | number | undefined);
  if (ka) lines.push(`PersistentKeepalive = ${ka}`);
  lines.push('');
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
  return `${key} = ${value && value.trim() !== '' ? value : fallback}`;
}

// AmneziaWG share link. LUCX-HOOK: the payload is the official Amnezia JSON
// container (vpn:// + Base64URL(qCompress(JSON)), same envelope as the Go
// side in internal/awg/vpnuri) — AmneziaVPN 5.x imports it natively and keeps
// every AWG 3.0 field, while a raw-.conf vpn:// payload makes the app drop
// HeaderProtectionKey & co, so the tunnel never handshakes.
export function genAmneziaWGLink(input: GenAmneziaWGLinkInput): string {
  const cfgText = genAmneziaWGConfig(input);
  if (!cfgText) return '';
  return vpnUriFromConf(cfgText);
}
// END LUCX-HOOK

// Plain-text AmneziaWG client config (.conf format). Mirrors
// genWireguardConfig, plus the obfuscation lines every AmneziaWG client must
// share with the server (see internal/amneziawg.writeObfuscation on the Go
// side).
export function genAmneziaWGConfig(input: GenAmneziaWGLinkInput): string {
  const { settings, address, port, remark = '', peerIndex } = input;
  const client = settings.clients[peerIndex];
  if (!client) return '';
  const server = settings.server;

  const lines = [
    '[Interface]',
    `PrivateKey = ${client.privateKey ?? ''}`,
    `Address = ${(client.allowedIPs ?? []).join(', ')}`,
  ];
  const dns = [server.primaryDns, server.secondaryDns].filter((v) => !!v && v.trim() !== '');
  if (dns.length > 0) lines.push(`DNS = ${dns.join(', ')}`);
  lines.push(`MTU = ${effectiveMtu(server.mtu, server.s4)}`);
  lines.push(`Jc = ${server.jc}`, `Jmin = ${server.jmin}`, `Jmax = ${server.jmax}`);
  // LUCX-HOOK: zero S is "do not pad" — the line stays in the .conf even
  // when 0, or the client pads to its own default.
  lines.push(`S1 = ${server.s1}`, `S2 = ${server.s2}`, `S3 = ${server.s3}`, `S4 = ${server.s4}`);
  lines.push(amneziaWGHLine('H1', server.h1, '1'), amneziaWGHLine('H2', server.h2, '2'));
  lines.push(amneziaWGHLine('H3', server.h3, '3'), amneziaWGHLine('H4', server.h4, '4'));
  // LUCX-HOOK: per field — a descriptor this client's engine cannot parse
  // costs it the whole file, so each value goes through the portable filter.
  const portableFields: Array<[string, string | undefined]> = [
    ['I1', server.i1],
    ['I2', server.i2],
    ['I3', server.i3],
    ['I4', server.i4],
    ['I5', server.i5],
  ];
  for (const [key, value] of portableFields) {
    if (awgPortableIField(value)) lines.push(`${key} = ${(value ?? '').trim()}`);
  }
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
    if (value && value.trim() !== '') lines.push(`${key} = ${value}`);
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
  lines.push('AllowedIPs = 0.0.0.0/0, ::/0', `Endpoint = ${formatUrlHost(address)}:${port}`);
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
  hostOverride?: string;
  fallbackHostname: string;
}

function amneziaWGFanout(
  input: GenAmneziaWGFanoutInput,
  render: (input: GenAmneziaWGLinkInput) => string,
): string[][] {
  const { inbound, remark = '', hostOverride = '', fallbackHostname } = input;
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
        remark: tunnelPeerRemark(remark, e.remark, i, c),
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
  {
    // LUCX-HOOK: AWG3 ranges survive the keepalive; joinConfLines rejects
    // values that carry line breaks (injection guard).
    const ka = awgTimerEmit(keepAlive);
    if (ka) lines.push(`PersistentKeepalive = ${ka}`);
  }
  return joinConfLines(lines);
}

// Base64url decode (RFC 4648 §5) -- recovers a legacy plain-.conf vpn://
// link's payload for display/copy/download/QR, the AmneziaWG counterpart of
// wireguardConfigFromLink. A vpn:// payload already *is* the .conf text, so
// there's nothing to reconstruct from query params -- just decode. Mirrors
// link-label.tsx's own private fromBase64Url (used there only to pull the
// remark/port back out for the tag label); duplicated rather than imported
// since both files already own the matching half of this pair.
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
    // LUCX-HOOK: LucX vpn:// is qCompress(JSON); never UTF-8 decode the envelope.
    if (isQCompress(bytesFromBase64Url(trimmed.slice('vpn://'.length)))) return '';
    // END LUCX-HOOK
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

// Returns the client array for protocols that have one; null for http, mixed,
// tunnel, wireguard, hysteria2-without-clients, and any protocol without one.
type ClientShape = {
  id?: string;
  uuid?: string;
  security?: VmessSecurity;
  flow?: VlessClient['flow'];
  password?: string;
  auth?: string;
  secret?: string;
  email?: string;
  subId?: string;
};

// Mirror of the Go subKey: the stable per-client identity spx derivation
// keys on — subscription id first, unique email as the fallback.
function clientSubKey(client: ClientShape): string {
  return client.subId || client.email || '';
}

export function getInboundClients(inbound: Inbound): ClientShape[] | null {
  switch (inbound.protocol) {
    case 'vmess':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'vless':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'trojan':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'hysteria':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'mtproto':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'tuic':
      return (inbound.settings.clients ?? []) as ClientShape[];
    case 'shadowsocks':
      return (inbound.settings.clients ?? []) as ClientShape[];
    default:
      return null;
  }
}

export interface GenLinkInput {
  inbound: Inbound;
  address: string;
  port?: number;
  forceTls?: ForceTls;
  remark?: string;
  client: ClientShape;
  externalProxy?: ExternalProxyEntry | null;
}

// XDRIVE has no link format; a link carrying its storage secrets would leak them.
function hasNoLinkFormat(inbound: Inbound): boolean {
  return inbound.streamSettings?.network === 'xdrive';
}

// Per-protocol dispatcher matching the legacy `genLink` switch. Returns
// '' for protocols that don't have client-based share links (wireguard
// goes through genWireguardLinks/Configs separately, http/mixed/tunnel
// don't have share URLs).
export function genLink(input: GenLinkInput): string {
  const {
    inbound,
    address,
    port = inbound.port,
    forceTls = 'same',
    remark = '',
    client,
    externalProxy = null,
  } = input;
  if (hasNoLinkFormat(inbound)) return '';
  switch (inbound.protocol) {
    case 'vmess':
      return genVmessLink({
        inbound,
        address,
        port,
        forceTls,
        remark,
        clientId: client.id ?? '',
        security: client.security,
        externalProxy,
      });
    case 'vless':
      return genVlessLink({
        inbound,
        address,
        port,
        forceTls,
        remark,
        clientId: client.id ?? '',
        clientKey: clientSubKey(client),
        flow: client.flow,
        externalProxy,
      });
    case 'shadowsocks':
      return genShadowsocksLink({
        inbound,
        address,
        port,
        forceTls,
        remark,
        clientPassword: client.password ?? '',
        externalProxy,
      });
    case 'trojan':
      return genTrojanLink({
        inbound,
        address,
        port,
        forceTls,
        remark,
        clientPassword: client.password ?? '',
        clientKey: clientSubKey(client),
        externalProxy,
      });
    case 'hysteria':
      return genHysteriaLink({
        inbound,
        address,
        port,
        remark,
        clientAuth: client.auth ?? '',
        externalProxy,
      });
    case 'mtproto':
      return genMtprotoLink({ inbound, address, port, clientSecret: client.secret ?? '' });
    case 'tuic':
      return genTuicLink({
        inbound,
        address,
        port,
        remark,
        clientUuid: client.uuid ?? client.id ?? '',
        clientPassword: client.password ?? '',
        externalProxy,
      });
    case 'qwdtt':
      return genQwdttLink({ inbound, address, remark });
    case 'csqtt':
      return genCsqttLink({ inbound, address });
    case 'masterdns': // LUCX-HOOK: MasterDNSVPN client-config wrapper
      return genMasterdnsLink({ inbound });
    case 'openflux':
      return genOpenfluxLink({ inbound, address, remark });
    case 'anytls':
      return genAnytlsLink({ inbound, address, remark });
    case 'tproxy':
      return genTproxyLink({ inbound });
    case 'olcrtc':
      return genOlcrtcLink({ inbound, remark });
    default:
      return '';
  }
}

export interface GenAllLinksEntry {
  remark: string;
  link: string;
}

export interface GenAllLinksInput {
  inbound: Inbound;
  remark?: string;
  client: ClientShape;
  hostOverride?: string;
  fallbackHostname: string;
}

// Fans out a single client's link per externalProxy entry, or just one link
// when there are no external proxies. The panel copy/QR remark is the inbound
// remark plus the externalProxy remark, dash-joined (the configurable
// subscription remark model was removed; subscription output uses the template).
export function genAllLinks(input: GenAllLinksInput): GenAllLinksEntry[] {
  const { inbound, remark = '', client, hostOverride = '', fallbackHostname } = input;

  const addr = resolveAddr(inbound, hostOverride, fallbackHostname);
  const port = inbound.port;

  const composeRemark = (proxyRemark: string): string =>
    [remark, proxyRemark].filter((x) => x.length > 0).join('-');

  const externals = inbound.streamSettings?.externalProxy;
  if (!externals || externals.length === 0) {
    const r = composeRemark('');
    const link = genLink({ inbound, address: addr, port, forceTls: 'same', remark: r, client });
    // XDRIVE keeps the empty entry (no share URI). Other empty links stay dropped
    // so a sidecar with no URI does not emit a blank QR row (lucx.109).
    if (!link && !hasNoLinkFormat(inbound)) return [];
    return [{ remark: r, link }];
  }
  return externals.map((ep) => {
    const r = composeRemark(ep.remark);
    return {
      remark: r,
      link: genLink({
        inbound,
        address: ep.dest,
        port: ep.port,
        forceTls: ep.forceTls,
        remark: r,
        client,
        externalProxy: ep,
      }),
    };
  });
}

export interface GenInboundLinksInput {
  inbound: Inbound;
  remark?: string;
  hostOverride?: string;
  fallbackHostname: string;
  // LUCX-HOOK: AWG-only inputs on an upstream type — no other protocol reads them.
  // Read only by the 'awg' branch below — see GenAwgLinkInput for meaning.
  nodeId?: number | null;
  hostAwgSupport?: { moduleAwg3: boolean; moduleAwg31: boolean };
  // END LUCX-HOOK
}

// Top-level entrypoint that produces the full \r\n-joined block a user
// pastes into a client. Iterates per-client for protocols with clients,
// falls back to a single SS link for single-user 2022-blake3-chacha20,
// and emits per-peer .conf blocks for wireguard and amneziawg. Returns '' for the
// other clientless protocols (http, mixed, tunnel).
export function genInboundLinks(input: GenInboundLinksInput): string {
  const {
    inbound,
    remark = '',
    hostOverride = '',
    fallbackHostname,
    // LUCX-HOOK: destructured only to reach genAwgConfigs in the 'awg' branch.
    nodeId,
    hostAwgSupport,
    // END LUCX-HOOK
  } = input;
  if (hasNoLinkFormat(inbound)) return '';
  const addr = resolveAddr(inbound, hostOverride, fallbackHostname);
  const clients = getInboundClients(inbound);
  if (clients && (clients.length > 0 || inbound.protocol !== 'shadowsocks')) {
    const links: string[] = [];
    for (const client of clients) {
      const entries = genAllLinks({ inbound, remark, client, hostOverride, fallbackHostname });
      for (const e of entries) links.push(e.link);
    }
    return links.join('\r\n');
  }
  if (inbound.protocol === 'shadowsocks') {
    return genShadowsocksLink({
      inbound,
      address: addr,
      port: inbound.port,
      forceTls: 'same',
      remark,
    });
  }
  if (inbound.protocol === 'wireguard') {
    return genWireguardConfigs({ inbound, remark, hostOverride, fallbackHostname });
  }
  if (inbound.protocol === 'amneziawg') {
    return genAmneziaWGConfigs({ inbound, remark, hostOverride, fallbackHostname });
  }
  // LUCX-HOOK: AWG — render per-client .conf blocks (same path as WireGuard).
  if (inbound.protocol === 'awg') {
    return genAwgConfigs({
      inbound,
      remark,
      hostOverride,
      fallbackHostname,
      nodeId,
      hostAwgSupport,
    });
  }
  // LUCX-HOOK: single-credential tunnel sidecars (no clients array).
  if (inbound.protocol === 'qwdtt') {
    return genQwdttLink({ inbound, address: addr, remark });
  }
  if (inbound.protocol === 'csqtt') {
    return genCsqttLink({ inbound, address: addr });
  }
  if (inbound.protocol === 'masterdns') {
    return genMasterdnsLink({ inbound });
  }
  if (inbound.protocol === 'openflux') {
    return genOpenfluxLink({ inbound, address: addr, remark });
  }
  if (inbound.protocol === 'olcrtc') {
    return genOlcrtcLink({ inbound, remark });
  }
  if (inbound.protocol === 'anytls') {
    return genAnytlsLink({ inbound, address: addr, remark });
  }
  if (inbound.protocol === 'tproxy') {
    return genTproxyLink({ inbound });
  }
  // END LUCX-HOOK
  return '';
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

function encryptCsqttLink(payload: string): string {
  const iv = hmac(sha256, csqttCipherKey, utf8ToBytes(payload)).slice(0, 12);
  const sealed = gcm(csqttCipherKey, iv).encrypt(utf8ToBytes(payload));
  return `csqtt://${toBase64Url(concatBytes(iv, sealed))}`;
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
// legacy genWireguardLinks / genWireguardConfigs exactly.
export interface GenWireguardFanoutInput {
  inbound: Inbound;
  remark?: string;
  hostOverride?: string;
  fallbackHostname: string;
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
  return settings.peers;
}

// Hosts reach wireguard/amneziawg as externalProxy entries (withHostEndpoints);
// with none, every peer is advertised on the inbound's own address.
function tunnelEndpoints(
  inbound: Inbound,
  addr: string,
): Array<{ address: string; port: number; remark: string }> {
  const externals = inbound.streamSettings?.externalProxy;
  if (Array.isArray(externals) && externals.length > 0) {
    return externals.map((ep) => ({ address: ep.dest, port: ep.port, remark: ep.remark ?? '' }));
  }
  return [{ address: addr, port: inbound.port, remark: '' }];
}

function tunnelPeerRemark(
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
  const { inbound, remark = '', hostOverride = '', fallbackHostname } = input;
  if (inbound.protocol !== 'wireguard') return [];
  const endpoints = tunnelEndpoints(inbound, resolveAddr(inbound, hostOverride, fallbackHostname));
  const baseSettings = inbound.settings as WireguardInboundSettings;
  const peers = wgRenderPeers(baseSettings);
  const settings: WireguardInboundSettings = { ...baseSettings, peers };
  return peers.map((p, i) =>
    endpoints.map((e) =>
      render({
        settings,
        address: e.address,
        port: e.port,
        remark: tunnelPeerRemark(remark, e.remark, i, p),
        peerIndex: i,
        finalmask: inbound.streamSettings?.finalmask,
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
  const pubKey = Wireguard.derivePublicKey(settings.privateKey);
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

  const pubKey = Wireguard.derivePublicKey(settings.privateKey);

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

export function genAwgConfigs(input: GenInboundLinksInput): string {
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
