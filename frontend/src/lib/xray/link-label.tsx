import { Tag } from 'antd';
import { Base64 } from '@/utils';
// LUCX-HOOK: stored-block inflate for panel-minted vpn:// envelopes
import { inflateStored } from '@/lib/awg/vpnuri';
// END LUCX-HOOK

/* Shared parsing + rendering for the "protocol / transport / security"
   labels shown above share links in the QR modal, the client info modal
   and the subscription page. Keeping it in one place means the colour
   scheme and the email/stats stripping stay identical across all three. */

export interface LinkParts {
  protocol: string;
  network: string;
  security: string;
  remark: string;
  port: string;
}

const PROTOCOL_LABELS: Record<string, string> = {
  vless: 'Vless',
  vmess: 'Vmess',
  trojan: 'Trojan',
  ss: 'Shadowsocks',
  shadowsocks: 'Shadowsocks',
  hysteria2: 'Hysteria2',
  hy2: 'Hysteria2',
  hysteria: 'Hysteria',
  wireguard: 'WireGuard',
  wg: 'WireGuard',
  tg: 'MTProto',
  vpn: 'AmneziaWG',
  amneziawg: 'AmneziaWG',
  awg: 'AmneziaWG (LucX)',
  tuic: 'TUIC',
  masque: 'MASQUE',
  // LUCX-HOOK: tunnel / AWG share schemes
  naive: 'Naive',
  olcrtc: 'olcRTC',
  qwdtt: 'qWDTT',
  csqtt: 'CSQTT',
  mrtt: 'MRTT',
  masterdns: 'MasterDnsVPN',
  aivpn: 'AIVPN',
  openflux: 'OpenFlux',
  wdtt: 'qWDTT',
  mieru: 'mieru',
  mierus: 'mieru',
  tt: 'TrustTunnel',
  anytls: 'AnyTLS',
  webproxy: 'Telegram WEB',
};

const PROTOCOL_COLORS: Record<string, string> = {
  Vless: 'geekblue',
  Vmess: 'blue',
  Trojan: 'volcano',
  Shadowsocks: 'purple',
  Hysteria: 'magenta',
  Hysteria2: 'magenta',
  WireGuard: 'cyan',
  MTProto: 'blue',
  AmneziaWG: 'yellow',
  'AmneziaWG (LucX)': 'yellow',
  TUIC: 'orange',
  MASQUE: 'red',
  Naive: 'orange',
  olcRTC: 'cyan',
  qWDTT: 'gold',
  CSQTT: 'gold',
  MRTT: 'gold',
  MasterDnsVPN: 'green',
  OpenFlux: 'geekblue',
  AIVPN: 'cyan',
  mieru: 'geekblue',
  TrustTunnel: 'purple',
  AnyTLS: 'gold',
  'Telegram WEB': 'blue',
};

const SECURITY_COLORS: Record<string, string> = {
  TLS: 'green',
  XTLS: 'green',
  REALITY: 'purple',
  FAKETLS: 'green',
};

const TRANSPORT_COLOR = 'gold';

const TAG_STYLE = { marginInlineEnd: 0, fontWeight: 600, letterSpacing: '0.3px' };

// Reverse of inbound-link.ts's own toBase64Url — base64url (RFC 4648 §5, no
// padding) back to the original unicode text, needed to read the remark/
// endpoint back out of a vpn:// link's opaque payload below.
function bytesFromBase64Url(value: string): Uint8Array {
  const b64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

function isQCompress(bytes: Uint8Array): boolean {
  if (bytes.length < 6) return false;
  return bytes[4] === 0x78 && [0x01, 0x5e, 0x9c, 0xda].includes(bytes[5]);
}

// LucX vpn:// is qCompress(JSON); upstream amneziawg is plain .conf text.
// Never TextDecoder the compressed envelope - that is the client-card mojibake.
function vpnLinkPlaintext(payload: string): string {
  const bytes = bytesFromBase64Url(payload);
  if (isQCompress(bytes)) {
    // LUCX-HOOK: panel-minted envelopes use stored-block zlib - inflate them
    // synchronously so labels keep the remark/port; Go-side envelopes degrade.
    const inflated = inflateStored(bytes);
    if (!inflated) return '';
    const text = new TextDecoder().decode(inflated);
    if (text.includes('\uFFFD')) return '';
    return text.trimStart().startsWith('{') ? text : '';
    // END LUCX-HOOK
  }
  const text = new TextDecoder().decode(bytes);
  if (text.includes('\uFFFD')) return '';
  if (
    !text.includes('[Interface]') &&
    !text.includes('[Peer]') &&
    !text.trimStart().startsWith('{')
  ) {
    return '';
  }
  return text;
}

// Hysteria2 lets the authority carry a hop list ("host:123,5000-6000"), which URL refuses as a port.
const HOP_PORT_AUTHORITY = /^([a-z0-9]+:\/\/[^/?#]*:)(\d+(?:[,-]\d+)+)(?=[/?#]|$)/i;

/* Pull protocol, transport, security plus the remark and port out of a share
   link. vless/trojan carry network+security as `type`/`security` query params
   and the remark in the URL hash; vmess packs them into the base64 JSON as
   `net`/`tls`/`ps`/`port`. Returns null when the scheme is unknown or the
   payload can't be parsed, so callers fall back to "Link N".

   The remark is shown verbatim: the panel displays the subscription's clean
   (name-only) remarks — the per-client traffic/expiry info is rendered only
   into the body a client app imports, so there is nothing to strip here. */
export function parseLinkParts(link: string): LinkParts | null {
  const trimmed = link.trim();
  const scheme = /^([a-z0-9+.-]+):\/\//i.exec(trimmed)?.[1]?.toLowerCase() ?? '';
  if (!scheme) return null;
  // LUCX-HOOK: naive+https://user:pass@host:port#email
  if (scheme === 'naive+https' || scheme === 'naive+http') {
    return parseNaiveLink(trimmed, scheme.endsWith('https') ? 'HTTPS' : 'HTTP');
  }
  const baseScheme = scheme.includes('+') ? scheme.split('+')[0] : scheme;
  const protocol =
    (/^https:\/\/t\.me\/webproxy\?/i.test(trimmed) ? PROTOCOL_LABELS.webproxy : undefined) ??
    PROTOCOL_LABELS[baseScheme] ??
    PROTOCOL_LABELS[scheme] ??
    scheme.charAt(0).toUpperCase() + scheme.slice(1);
  let network = '';
  let security = '';
  let remark = '';
  let port = '';
  if (scheme === 'vmess') {
    try {
      const json = JSON.parse(Base64.decode(trimmed.slice('vmess://'.length).split('#')[0])) as {
        net?: string;
        tls?: string;
        ps?: string;
        port?: string | number;
      };
      network = json.net ?? '';
      security = json.tls ?? '';
      remark = typeof json.ps === 'string' ? json.ps : '';
      port = json.port != null ? String(json.port) : '';
    } catch {
      /* unparseable payload, fall back to protocol only */
    }
  } else if (scheme === 'vpn') {
    try {
      const cfgText = vpnLinkPlaintext(trimmed.slice('vpn://'.length));
      if (cfgText.trimStart().startsWith('{')) {
        const env = JSON.parse(cfgText) as {
          description?: string;
          containers?: { awg?: { port?: string | number } }[];
        };
        remark = typeof env.description === 'string' ? env.description : '';
        // LUCX-HOOK: the JSON container carries the endpoint port in
        // containers[0].awg.port - surface it like the raw .conf branch does.
        const envPort = env.containers?.[0]?.awg?.port;
        if (envPort != null && String(envPort) !== '') port = String(envPort);
        // END LUCX-HOOK
      } else if (cfgText) {
        remark = /^#\s?(.*)$/m.exec(cfgText)?.[1]?.trim() ?? '';
        port = /^Endpoint\s*=\s*.+:(\d+)\s*$/m.exec(cfgText)?.[1] ?? '';
      }
    } catch {
      /* unparseable payload, fall back to protocol only */
    }
  } else if (scheme === 'olcrtc') {
    const body = trimmed.slice('olcrtc://'.length);
    const hashIdx = body.indexOf('#');
    const main = hashIdx >= 0 ? body.slice(0, hashIdx) : body;
    const at = main.lastIndexOf('@');
    remark = at >= 0 ? main.slice(at + 1) : main;
  } else if (scheme === 'anytls') {
    try {
      const url = new URL(trimmed);
      port = url.port || '';
      remark = url.hostname || '';
    } catch {
      remark = '';
    }
  } else if (scheme === 'qwdtt' || scheme === 'wdtt') {
    try {
      const url = new URL(trimmed.replace(/^wdtt:/i, 'qwdtt:'));
      remark = url.searchParams.get('name') || url.searchParams.get('peer') || '';
    } catch {
      remark = '';
    }
  } else if (scheme === 'csqtt') {
    try {
      const url = new URL(trimmed);
      remark = url.searchParams.get('host') || '';
      port = url.searchParams.get('peer') || '';
    } catch {
      remark = '';
    }
  } else if (scheme === 'amneziawg') {
    try {
      const url = new URL(trimmed);
      port = url.port || '';
      const hash = url.hash.replace(/^#/, '');
      try {
        remark = decodeURIComponent(hash);
      } catch {
        remark = hash;
      }
    } catch {
      /* fall back */
    }
  } else {
    let hopPorts = '';
    let urlText = trimmed;
    if (scheme === 'hysteria2' || scheme === 'hy2') {
      urlText = trimmed.replace(HOP_PORT_AUTHORITY, (_, head: string, ports: string) => {
        hopPorts = ports;
        return head + ports.split(/[,-]/)[0];
      });
    }
    try {
      const url = new URL(urlText);
      network = url.searchParams.get('type') ?? '';
      // type=masque would only repeat the protocol tag; the HTTP version is what varies.
      if (scheme === 'masque') network = url.searchParams.get('alpn') === 'h2' ? 'h2' : 'h3';
      security = url.searchParams.get('security') ?? '';
      /* tg://proxy links (mtproto) carry the port in a `port` query param, not
         the URL authority, so fall back to it when there is no authority port. */
      port = hopPorts || url.port || (url.searchParams.get('port') ?? '');
      const hash = url.hash.replace(/^#/, '');
      try {
        remark = decodeURIComponent(hash);
      } catch {
        remark = hash;
      }
    } catch {
      /* not URL-shaped, fall back to protocol only */
    }
    if (scheme === 'tg') security = 'FakeTLS';
    if (scheme === 'tuic') {
      network = 'quic';
      security = 'TLS';
    }
  }
  if (security === 'none') security = '';
  return {
    protocol,
    network: network.toUpperCase(),
    security: security.toUpperCase(),
    remark: remark.trim(),
    port,
  };
}

/** Parse naive+https://user:pass@host:port#remark into LinkParts. */
function parseNaiveLink(link: string, security: string): LinkParts {
  let remark = '';
  let port = '';
  // Strip naive+ so URL() can parse https://...
  const rest = link.replace(/^naive\+/i, '');
  try {
    const url = new URL(rest);
    port = url.port || (security === 'HTTPS' ? '443' : '80');
    if (port === '443' || port === '80') port = '';
    const hash = url.hash.replace(/^#/, '');
    try {
      remark = decodeURIComponent(hash);
    } catch {
      remark = hash;
    }
  } catch {
    const hashIdx = link.indexOf('#');
    if (hashIdx >= 0) {
      try {
        remark = decodeURIComponent(link.slice(hashIdx + 1));
      } catch {
        remark = link.slice(hashIdx + 1);
      }
    }
  }
  return {
    protocol: 'Naive',
    network: '',
    security,
    remark: remark.trim(),
    port,
  };
}

/* The inbound remark and port joined as they appear after the tags, e.g.
   "22:10452". Either piece may be empty. */
export function linkMetaText(parts: LinkParts): string {
  return [parts.remark, parts.port].filter(Boolean).join(':');
}

export function LinkTags({ parts }: { parts: LinkParts }) {
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flexShrink: 0 }}>
      <Tag color={PROTOCOL_COLORS[parts.protocol]} style={TAG_STYLE}>
        {parts.protocol}
      </Tag>
      {parts.network && (
        <Tag color={TRANSPORT_COLOR} style={TAG_STYLE}>
          {parts.network}
        </Tag>
      )}
      {parts.security && (
        <Tag color={SECURITY_COLORS[parts.security]} style={TAG_STYLE}>
          {parts.security}
        </Tag>
      )}
    </span>
  );
}

// LUCX-HOOK: AWG share is amneziawg:// (has #remark) + vpn:// (opaque). Hide the
// first; steal its remark. Group rows by protocol so mixed inbounds don't interleave.
export interface DisplaySubLink {
  link: string;
  parts: LinkParts | null;
}

const PROTOCOL_RANK: Record<string, number> = {
  Vless: 0,
  Vmess: 1,
  Trojan: 2,
  Shadowsocks: 3,
  Hysteria2: 4,
  Hysteria: 5,
  AnyTLS: 6,
  Naive: 7,
  MTProto: 8,
  'Telegram WEB': 9,
  WireGuard: 10,
  AmneziaWG: 11,
  olcRTC: 12,
  qWDTT: 13,
  CSQTT: 14,
  mieru: 15,
  TrustTunnel: 16,
  OpenFlux: 17,
  MasterDnsVPN: 18,
  MRTT: 19,
  AIVPN: 20,
  tproxy: 21,
  cover: 22,
  gateway: 23,
  Wgosocks: 24,
};

export function displaySubLinks(links: string[]): DisplaySubLink[] {
  const rows: DisplaySubLink[] = [];
  for (let i = 0; i < links.length; i++) {
    const link = links[i];
    if (link.startsWith('amneziawg://')) continue;
    let parts = parseLinkParts(link);
    if (link.startsWith('vpn://') && i > 0 && links[i - 1].startsWith('amneziawg://')) {
      const prev = parseLinkParts(links[i - 1]);
      if (prev) {
        parts = {
          protocol: parts?.protocol || prev.protocol,
          network: parts?.network || prev.network,
          security: parts?.security || prev.security,
          remark: (parts?.remark || prev.remark).trim(),
          port: parts?.port || prev.port,
        };
      }
    }
    rows.push({ link, parts });
  }
  return rows
    .map((row, idx) => ({ row, idx }))
    .sort((a, b) => {
      const ra = PROTOCOL_RANK[a.row.parts?.protocol ?? ''] ?? 50;
      const rb = PROTOCOL_RANK[b.row.parts?.protocol ?? ''] ?? 50;
      if (ra !== rb) return ra - rb;
      return a.idx - b.idx;
    })
    .map((x) => x.row);
}
// END LUCX-HOOK
