import { getMessage } from '@/utils/messageBus';
import { ColorUtils, ClipboardManager, FileManager } from '@/utils';
import { Protocols } from '@/schemas/primitives';
import { coerceInboundJsonField } from '@/models/dbinbound';
import { canEnableTlsFlow, isSS2022 as isSS2022Helper } from '@/lib/xray/protocol-capabilities';
import { fetchSubscriptionBody, isAmneziaVpnUrl } from '@/lib/sub/fetchBody';

import type { ClientSetting, ClientStats, DBInboundLike, InboundInfo } from './types';

const LINK_PROTOCOLS: ReadonlySet<string> = new Set([
  Protocols.VMESS,
  Protocols.VLESS,
  Protocols.TROJAN,
  Protocols.SHADOWSOCKS,
  Protocols.HYSTERIA,
  Protocols.MTPROTO,
  Protocols.TUIC,
  Protocols.MASQUE,
  Protocols.QWDTT, // LUCX-HOOK: single-credential qwdtt://
  Protocols.CSQTT, // LUCX-HOOK: single-credential csqtt://
  Protocols.MASTERDNS, // LUCX-HOOK: single masterdns:// (client-config wrapper)
  Protocols.OPENFLUX, // LUCX-HOOK: single openflux://
  Protocols.OLCRTC, // LUCX-HOOK: single-credential olcrtc://
  Protocols.MRTT, // LUCX-HOOK: single-credential / per-client mrtt://
  Protocols.NAIVE, // LUCX-HOOK: server-rendered HMAC naive://
  Protocols.MIERU, // LUCX-HOOK: server-rendered HMAC mierus://
  Protocols.TRUSTTUNNEL, // LUCX-HOOK: server-rendered HMAC tt://
  Protocols.ANYTLS, // LUCX-HOOK: server-rendered anytls://
  Protocols.TPROXY, // LUCX-HOOK: tproxy://
  Protocols.TELEMT, // LUCX-HOOK: tg://proxy
  Protocols.Wgosocks, // LUCX-HOOK: phobos://
]);

export function hasShareLink(protocol: string): boolean {
  return LINK_PROTOCOLS.has(protocol);
}

// Single-credential tunnel sidecars: no clients to attach; one share URI.
export function isSingleCredTunnel(protocol: string): boolean {
  return (
    protocol === Protocols.QWDTT ||
    protocol === Protocols.CSQTT ||
    protocol === Protocols.MASTERDNS ||
    protocol === Protocols.OPENFLUX ||
    protocol === Protocols.OLCRTC ||
    protocol === Protocols.TPROXY
  );
}

function readHeader(headers: unknown, name: string): string {
  const needle = name.toLowerCase();
  if (Array.isArray(headers)) {
    for (const h of headers) {
      if (
        h &&
        typeof h === 'object' &&
        String((h as { name?: string }).name ?? '').toLowerCase() === needle
      ) {
        return String((h as { value?: unknown }).value ?? '');
      }
    }
    return '';
  }
  if (headers && typeof headers === 'object') {
    for (const [k, v] of Object.entries(headers as Record<string, unknown>)) {
      if (k.toLowerCase() === needle) {
        return Array.isArray(v) ? String(v[0] ?? '') : String(v ?? '');
      }
    }
  }
  return '';
}

function readNetworkHost(stream: Record<string, unknown>, network: string): string | null {
  switch (network) {
    case 'tcp': {
      const tcp = stream.tcpSettings as
        | { header?: { request?: { headers?: unknown } } }
        | undefined;
      return readHeader(tcp?.header?.request?.headers, 'host');
    }
    case 'ws': {
      const ws = stream.wsSettings as { host?: string; headers?: unknown } | undefined;
      return ws?.host && ws.host.length > 0 ? ws.host : readHeader(ws?.headers, 'host');
    }
    case 'httpupgrade': {
      const hu = stream.httpupgradeSettings as { host?: string; headers?: unknown } | undefined;
      return hu?.host && hu.host.length > 0 ? hu.host : readHeader(hu?.headers, 'host');
    }
    case 'xhttp': {
      const xh = stream.xhttpSettings as { host?: string; headers?: unknown } | undefined;
      return xh?.host && xh.host.length > 0 ? xh.host : readHeader(xh?.headers, 'host');
    }
    default:
      return null;
  }
}

function readNetworkPath(stream: Record<string, unknown>, network: string): string | null {
  switch (network) {
    case 'tcp': {
      const tcp = stream.tcpSettings as { header?: { request?: { path?: string[] } } } | undefined;
      return tcp?.header?.request?.path?.[0] ?? null;
    }
    case 'ws':
      return (stream.wsSettings as { path?: string } | undefined)?.path ?? null;
    case 'httpupgrade':
      return (stream.httpupgradeSettings as { path?: string } | undefined)?.path ?? null;
    case 'xhttp':
      return (stream.xhttpSettings as { path?: string } | undefined)?.path ?? null;
    default:
      return null;
  }
}

export function buildInboundInfo(dbInbound: DBInboundLike): InboundInfo {
  const settings = coerceInboundJsonField(dbInbound.settings) as Record<string, unknown>;
  const stream = coerceInboundJsonField(dbInbound.streamSettings) as Record<string, unknown>;
  const network = (stream.network as string | undefined) ?? '';
  const security = (stream.security as string | undefined) ?? 'none';
  const clients = Array.isArray(settings.clients) ? (settings.clients as ClientSetting[]) : [];
  const xhttpSettings = stream.xhttpSettings as { mode?: string } | undefined;
  const grpcSettings = stream.grpcSettings as
    | { multiMode?: boolean; serviceName?: string }
    | undefined;
  let serverName = '';
  if (security === 'tls') {
    const tls = stream.tlsSettings as { sni?: string; serverName?: string } | undefined;
    serverName = tls?.sni ?? tls?.serverName ?? '';
  } else if (security === 'reality') {
    const reality = stream.realitySettings as
      | { serverNames?: string[]; serverName?: string }
      | undefined;
    if (Array.isArray(reality?.serverNames)) {
      serverName = reality.serverNames.join(', ');
    } else if (reality?.serverName) {
      serverName = reality.serverName;
    }
  }
  return {
    protocol: dbInbound.protocol,
    clients,
    settings,
    isTcp: network === 'tcp',
    isWs: network === 'ws',
    isHttpupgrade: network === 'httpupgrade',
    isXHTTP: network === 'xhttp',
    isGrpc: network === 'grpc',
    isSS2022: isSS2022Helper({
      protocol: dbInbound.protocol,
      settings: settings as { method?: string },
    }),
    isVlessTlsFlow: canEnableTlsFlow({
      protocol: dbInbound.protocol,
      settings: {
        encryption: settings.encryption as string | undefined,
        decryption: settings.decryption as string | undefined,
      },
      streamSettings: { network, security },
    }),
    host: readNetworkHost(stream, network),
    path: readNetworkPath(stream, network),
    serviceName: grpcSettings?.serviceName ?? '',
    serverName,
    stream: {
      network,
      security,
      xhttp: xhttpSettings ? { mode: xhttpSettings.mode } : undefined,
      grpc: grpcSettings ? { multiMode: grpcSettings.multiMode } : undefined,
    },
  };
}

export async function copyText(value: unknown, t: (k: string) => string) {
  const raw = String(value ?? '');
  if (!raw) return;
  try {
    // vpn:// row stores the HTTPS subscription URL; copy the response body
    // (real vpn:// payload) so Amnezia / clipboard match the tag.
    const text = isAmneziaVpnUrl(raw) ? await fetchSubscriptionBody(raw) : raw;
    const ok = await ClipboardManager.copyText(text);
    if (ok) getMessage().success(t('copied'));
  } catch (e) {
    getMessage().error(e instanceof Error && e.message ? e.message : t('somethingWentWrong'));
  }
}

export function downloadText(content: string, filename: string) {
  FileManager.downloadTextFile(content, filename);
}

// One file per advertised Host, so a peer behind two Hosts gets two names.
export function peerConfFileName(peerIndex: number, endpointIndex: number, endpointCount: number) {
  const suffix = endpointCount > 1 ? `-${endpointIndex + 1}` : '';
  return `peer-${peerIndex + 1}${suffix}.conf`;
}

export function statsColor(stats: ClientStats, trafficDiff: number) {
  return ColorUtils.usageColor(stats.up + stats.down, trafficDiff, stats.total);
}

export function formatIpInfo(record: unknown) {
  if (record == null) return '';
  if (typeof record === 'string' || typeof record === 'number') return String(record);
  const r = record as {
    ip?: string;
    IP?: string;
    timestamp?: number | string;
    Timestamp?: number | string;
  };
  const ip = r.ip || r.IP || '';
  const ts = r.timestamp || r.Timestamp || 0;
  if (!ip) return String(record);
  if (!ts) return String(ip);
  const date = new Date(Number(ts) * 1000);
  const timeStr = date
    .toLocaleString('en-GB', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    })
    .replace(',', '');
  return `${ip} (${timeStr})`;
}
