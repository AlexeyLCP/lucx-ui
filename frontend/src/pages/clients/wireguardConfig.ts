// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { tunnelConfigEndpoints, tunnelEndpointLabel } from './tunnelEndpoints';
import type { HostEndpoint } from '@/lib/hosts/host-link';
import { formatInboundLabel } from '@/lib/inbounds/label';
import { joinConfLines, peerAllowedIPsLine } from '@/lib/xray/conf-lines';
import { formatUrlHost, preferPublicHost, resolveShareHost } from '@/lib/xray/inbound-link';
import type { ClientRecord, InboundOption } from '@/hooks/useClients';
import { collapseKeepaliveForVersion } from '@/lib/awg/timer';
import { instanceSection, obfuscatedEndpoint, wgosocksPhobosLink } from '@/lib/wgo/link'; // LUCX-HOOK: wgobfs
import { awgVersionAtLeast, awgVersionCeiling, type AwgVersion } from '@/lib/xray/inbound-link';
import { WgoObfuscationSchema } from '@/schemas/protocols/inbound/wgo';

export function isWireguardClient(client: ClientRecord | null | undefined): boolean {
  if (!client) return false;
  return !!(
    client.privateKey ||
    client.publicKey ||
    client.allowedIPs ||
    client.preSharedKey ||
    // LUCX-HOOK: a numeric keepalive is WireGuard-family evidence; an AWG3
    // range string is not (it belongs to the AmneziaWG profile only).
    (typeof client.keepAlive === 'string' ? !client.keepAlive.includes('-') : !!client.keepAlive)
  );
}

export function findWireguardInbounds(
  client: ClientRecord | null | undefined,
  inboundsById: Record<number, InboundOption>,
): InboundOption[] {
  return (client?.inboundIds || [])
    .map((id) => inboundsById?.[id])
    .filter((ib): ib is InboundOption => ib?.protocol === 'wireguard');
}

export function findWireguardInbound(
  client: ClientRecord | null | undefined,
  inboundsById: Record<number, InboundOption>,
): InboundOption | undefined {
  return findWireguardInbounds(client, inboundsById)[0];
}

export function buildWireguardClientConfig(
  client: ClientRecord,
  inbound: InboundOption | undefined,
  host = window.location.hostname,
  publicHost = '',
  addressOverride = '',
  hostEndpoint?: HostEndpoint,
): string {
  // LUCX-HOOK: an imported public-only peer has no exportable secret — emit
  // nothing instead of a .conf with a blank PrivateKey.
  if (!client.privateKey && !/^[A-Za-z0-9+/]{43}=$/.test(client.password || '')) return '';
  const endpointHost =
    hostEndpoint?.dest ||
    resolveShareHost(inbound ?? {}, inbound?.nodeAddress ?? '', preferPublicHost(host, publicHost));
  const address = addressOverride || client.allowedIPs || '10.0.0.2/32';
  const endpoint = `${formatUrlHost(endpointHost)}:${hostEndpoint?.port || inbound?.port || ''}`;
  const inboundName = inbound ? formatInboundLabel(inbound.tag, inbound.remark) : '';
  const remark = [inboundName, hostEndpoint?.remark, client.email, client.comment]
    .filter(Boolean)
    .join(' - ');
  const lines = [
    '[Interface]',
    `PrivateKey = ${client.privateKey || client.password || ''}`,
    `Address = ${address}`,
    `DNS = ${inbound?.wgDns || '1.1.1.1, 1.0.0.1'}`,
  ];
  if (inbound?.wgMtu && inbound.wgMtu > 0) lines.push(`MTU = ${inbound.wgMtu}`);
  lines.push('');
  if (remark) lines.push(`# ${remark}`);
  lines.push('[Peer]', `PublicKey = ${inbound?.wgPublicKey || ''}`);
  if (client.preSharedKey) lines.push(`PresharedKey = ${client.preSharedKey}`);
  lines.push(peerAllowedIPsLine(inbound?.wgClientAllowedIPs), `Endpoint = ${endpoint}`);
  // LUCX-HOOK: keepAlive may arrive as a number or a numeric string (AWG lets it
  // be a range string — that renders nothing here, matching pre-merge behavior).
  const keepalive = Number(
    typeof client.keepAlive === 'number' ? client.keepAlive : String(client.keepAlive ?? '').trim(),
  );
  if (Number.isFinite(keepalive) && keepalive > 0) lines.push(`PersistentKeepalive = ${keepalive}`);
  return joinConfLines(lines);
}

// LUCX-HOOK: AWG — client .conf builder for AmneziaWG, mirroring buildWireguardClientConfig
// but inserting the Jc/Jmin/Jmax/S1-S4/H1-H4/I1-I5 obfuscation block into [Interface].
// AWG uses the same Curve25519 keypair/PSK/AllowedIPs as WireGuard, so the client
// record shape is identical; only the obfuscation lines (sourced from the inbound
// hints) are AWG-specific.

// isAwgClient reports whether the client carries AWG/WireGuard-style key fields.
// AWG clients use the same fields (privateKey/publicKey/allowedIPs/preSharedKey),
// so the same check applies — the distinction is made by the inbound protocol.
export function isAwgClient(client: ClientRecord | null | undefined): boolean {
  return isWireguardClient(client);
}

// findAwgInbounds returns every AWG inbound attached to the client (stable
// inboundIds order). Multi-attach clients need one .conf panel per inbound —
// each carries its own awgVersion ceiling, obfuscation block, port and peer
// pubkey. findAwgInbound keeps the first-only helper for single-inbound call
// sites.
export function findAwgInbounds(
  client: ClientRecord | null | undefined,
  inboundsById: Record<number, InboundOption>,
): InboundOption[] {
  return (client?.inboundIds || [])
    .map((id) => inboundsById[id])
    .filter((ib): ib is InboundOption => ib?.protocol === 'awg' && ib.enable === true);
}

export function findAwgInbound(
  client: ClientRecord | null | undefined,
  inboundsById: Record<number, InboundOption>,
): InboundOption | undefined {
  return findAwgInbounds(client, inboundsById)[0];
}

// filterAwgObfuscation trims the backend's pre-rendered AWG obfuscation block
// (the inbound "ceiling" — every field the inbound carries, including S3/S4,
// I1-I5, and HeaderProtectionKey for v3) down to the field set a given export
// version understands. v1.5 keeps Jc/Jmin/Jmax/S1/S2/H1-H4 only; v2 adds S3/S4
// + I1-I5; v3 adds HeaderProtectionKey. Older awg-quick builds reject unknown
// lines ("Line unrecognized"), so a v1/v2 client must never receive a v3 block.
export function filterAwgObfuscation(block: string, version: AwgVersion): string {
  const drop: string[] = [];
  // S3/S4 and I1-I5 are AWG v2+ only.
  if (!awgVersionAtLeast(version, '2')) {
    drop.push('S3 =', 'S4 =', 'I1 =', 'I2 =', 'I3 =', 'I4 =', 'I5 =');
  }
  // HeaderProtectionKey is AWG3-only.
  if (!awgVersionAtLeast(version, '3')) {
    drop.push('HeaderProtectionKey =');
    // AWG3 device-level timers/padding — v1/v2 kernels reject these lines.
    drop.push('ContentPaddingAddition =');
    drop.push('RekeyAfterTime =');
    drop.push('RekeyTimeout =');
    drop.push('RejectAfterTime =');
    drop.push('KeepaliveTimeout =');
    drop.push('MaxHandshakeAttempts =');
  }
  if (!awgVersionAtLeast(version, '3.1')) {
    drop.push('RandomTrailers =');
    drop.push('DisableCookies =');
  }
  if (drop.length === 0) return block;
  return block
    .split('\n')
    .filter((line) => !drop.some((prefix) => line.startsWith(prefix)))
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

// buildAwgClientConfig builds a full AmneziaWG client .conf: [Interface] with
// the client's keypair, tunnel address, MTU, DNS, and the AWG obfuscation block
// (Jc/S1-S4/H1-H4/I1-I5), then [Peer] with the server public key, PSK, the
// full-tunnel AllowedIPs, and the endpoint. The obfuscation block is trimmed to
// awgVersionExport when provided (≤ the inbound ceiling); absent = the ceiling.
export function buildAwgClientConfig(
  client: ClientRecord,
  inbound: InboundOption | undefined,
  host = window.location.hostname,
  publicHost = '',
  awgVersionExport?: AwgVersion,
  hostEndpoint?: HostEndpoint,
): string {
  const endpointHost =
    hostEndpoint?.dest ||
    resolveShareHost(inbound ?? {}, inbound?.nodeAddress ?? '', preferPublicHost(host, publicHost));
  // Multi-attach: each AWG inbound has its own peer tunnel IP in settings.
  // Prefer that over the single clients-table allowedIPs (shared across attaches).
  const email: string = client.email || '';
  const peerAddresses = (inbound as { awgPeerAddresses?: Record<string, string> } | undefined)
    ?.awgPeerAddresses;
  const peerFromInbound = email && peerAddresses ? peerAddresses[email] : undefined;
  const address = peerFromInbound || client.allowedIPs || '10.200.0.2/32';
  const endpoint = `${formatUrlHost(endpointHost)}:${hostEndpoint?.port || inbound?.port || ''}`;
  const inboundName = inbound ? formatInboundLabel(inbound.tag, inbound.remark) : '';
  const remark = [inboundName, hostEndpoint?.remark, client.email, client.comment]
    .filter(Boolean)
    .join(' - ');
  const lines = [
    '[Interface]',
    `PrivateKey = ${client.privateKey || client.password || ''}`,
    `Address = ${address}`,
    `DNS = ${inbound?.wgDns || '1.1.1.1, 1.0.0.1'}`,
  ];
  if (inbound?.wgMtu && inbound.wgMtu > 0) lines.push(`MTU = ${inbound.wgMtu}`);
  const ceiling = awgVersionCeiling(String(inbound?.awgVersion ?? ''));
  const target =
    awgVersionExport && awgVersionAtLeast(ceiling, awgVersionExport) ? awgVersionExport : ceiling;
  if (inbound?.awgObfuscation) {
    const trimmed = filterAwgObfuscation(String(inbound.awgObfuscation), target).trimEnd();
    if (trimmed) lines.push(trimmed);
  }
  lines.push('');
  if (remark) lines.push(`# ${remark}`);
  lines.push('[Peer]', `PublicKey = ${inbound?.wgPublicKey || ''}`);
  if (client.preSharedKey) lines.push(`PresharedKey = ${client.preSharedKey}`);
  lines.push('AllowedIPs = 0.0.0.0/0, ::/0', `Endpoint = ${endpoint}`);
  const ka = collapseKeepaliveForVersion(client.keepAlive, awgVersionAtLeast(target, '3'));
  if (ka) lines.push(`PersistentKeepalive = ${ka}`);
  return lines.join('\n');
}
// END LUCX-HOOK

// LUCX-HOOK: wgobfs — obfuscated WG exports and wgosocks client links.
// Preset binding lives in the export UI (default preset unless picked); the
// phobos:// payload carries everything the client helper needs.

export function wireguardObfuscation(
  inbound: InboundOption | undefined,
): import('@/schemas/protocols/inbound/wgo').WgoObfuscation | null {
  const raw = (inbound as { wgObfuscation?: string } | undefined)?.wgObfuscation;
  if (!raw) return null;
  try {
    const parsed = WgoObfuscationSchema.safeParse(JSON.parse(raw));
    return parsed.success && parsed.data.enabled && parsed.data.presets.length > 0
      ? parsed.data
      : null;
  } catch {
    return null;
  }
}

export function buildObfuscatedWireguardConfig(
  client: ClientRecord,
  inbound: InboundOption | undefined,
  preset: import('@/schemas/protocols/inbound/wgo').WgoPreset,
  host = window.location.hostname,
  publicHost = '',
  addressOverride = '',
): string {
  const base = buildWireguardClientConfig(client, inbound, host, publicHost, addressOverride);
  if (!base) return '';
  const endpointHost = resolveShareHost(
    inbound ?? {},
    inbound?.nodeAddress ?? '',
    preferPublicHost(host, publicHost),
  );
  const conf = base.replace(/Endpoint = .*/, `Endpoint = ${obfuscatedEndpoint(preset)}`);
  return `${conf}\n${instanceSection(preset, endpointHost)}`;
}

export interface WgosocksInboundConfig {
  key: string;
  masking: string;
  mediaSsrc?: string;
  clients: { email: string; login: string; password: string; enable?: boolean }[];
}

export function parseWgosocksInboundConfig(
  inbound: InboundOption | undefined,
): WgosocksInboundConfig | null {
  const raw = (inbound as { wgosocksConfig?: string } | undefined)?.wgosocksConfig;
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as WgosocksInboundConfig;
    return parsed && parsed.key && parsed.masking ? parsed : null;
  } catch {
    return null;
  }
}

export function buildWgosocksClientLink(
  clientEmail: string,
  inbound: InboundOption | undefined,
  host = window.location.hostname,
  publicHost = '',
): string {
  const cfg = parseWgosocksInboundConfig(inbound);
  if (!cfg || !inbound?.port) return '';
  const cred = (cfg.clients || []).find(
    (c) => c.email === clientEmail && c.enable !== false && c.login && c.password,
  );
  if (!cred) return '';
  const endpointHost = resolveShareHost(
    inbound ?? {},
    inbound?.nodeAddress ?? '',
    preferPublicHost(host, publicHost),
  );
  return wgosocksPhobosLink(clientEmail, endpointHost, inbound.port, cred.login, cred.password, {
    key: cfg.key,
    masking: cfg.masking,
    mediaSsrc: cfg.mediaSsrc,
  });
}
// END LUCX-HOOK
export function buildWireguardDeviceConfigs(
  client: ClientRecord,
  inbounds: InboundOption[],
  devices: import('@/schemas/client').WireguardDevices | undefined,
  addresses: Record<number, string> | undefined,
  hosts: import('@/schemas/api/host').HostRecord[],
  host: string,
  publicHost: string,
  includeDisabled = false,
) {
  return inbounds.flatMap((inbound) => {
    const entries = devices?.inbounds.find((entry) => entry.inboundId === inbound.id)?.devices;
    const identities = entries
      ? entries
          .filter((device) => includeDisabled || device.enable)
          .map((device) => ({
            id: device.id,
            name: device.name,
            enabled: device.enable,
            client: {
              ...client,
              privateKey: device.privateKey,
              publicKey: device.publicKey,
              preSharedKey: device.preSharedKey,
              allowedIPs: device.allowedIPs.join(', '),
            },
            address: device.allowedIPs.join(', '),
          }))
      : [
          {
            id: 'primary',
            name: '',
            enabled: client.enable !== false,
            client,
            address: addresses?.[inbound.id] ?? '',
          },
        ];
    return identities.flatMap((device) =>
      tunnelConfigEndpoints(inbound, hosts, host, publicHost).map((endpoint) => ({
        inbound,
        deviceId: device.id,
        deviceName: device.name,
        enabled: device.enabled,
        endpoint: [device.name, tunnelEndpointLabel(endpoint)].filter(Boolean).join(' - '),
        text: buildWireguardClientConfig(
          device.client,
          inbound,
          host,
          publicHost,
          device.address,
          endpoint,
        ),
      })),
    );
  });
}
