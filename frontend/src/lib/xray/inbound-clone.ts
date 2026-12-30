import { RandomUtil, Wireguard } from '@/utils';
import {
  type AwgObfuscation,
  awgClientVersion,
  generateAwgObfuscation,
  handshakesOffTransportGrid,
} from '@/lib/xray/amneziawg-obfuscation';
import { createDefaultProxyAccount } from '@/lib/xray/inbound-defaults';
import { coerceInboundJsonField, type DBInbound } from '@/models/dbinbound';
import { Protocols } from '@/schemas/primitives';

type JsonRecord = Record<string, unknown>;

function isRecord(value: unknown): value is JsonRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

const isOn = (value: unknown) => Number(value) > 0;

// A blank Hn is rendered as n, WireGuard's own message type, and the backend's range parser
// reads "01" or "1 - 1" as n too, so those spellings are vanilla as well (headerOrDefault).
function isCustomHeader(value: unknown, n: number): boolean {
  const header = String(value ?? '').replace(/\s/g, '');
  if (header === '') return false;
  const bounds = header.split('-');
  return bounds.length > 2 || !bounds.every((b) => /^\d+$/.test(b) && Number(b) === n);
}

const AWG_HEADERS = ['h1', 'h2', 'h3', 'h4'] as const;

// Only obfuscation the source turns on is renewed: a vanilla or older-client profile must stay
// one (#6557). I1-I5, padding, timing and the switches are the operator's profile and are kept.
function freshAmneziawgServer(server: JsonRecord): JsonRecord {
  const version = awgClientVersion(server);
  let fresh = renewAmneziawgObfuscation(server, generateAwgObfuscation(version));
  // A 2.0 draw clears the transport grid of its own S4, but a source with S4 off keeps its S4.
  // Kept S1/S2 can make the grid unreachable, so the redraws are capped.
  const renewed = (['s1', 's2', 's3'] as const).filter((s) => isOn(server[s]));
  for (let draws = 1; version === '2.0' && draws < 64; draws++) {
    if (handshakesOffTransportGrid(fresh, renewed)) break;
    fresh = renewAmneziawgObfuscation(server, generateAwgObfuscation(version));
  }
  return fresh;
}

function renewAmneziawgObfuscation(server: JsonRecord, generated: AwgObfuscation): JsonRecord {
  const fresh: JsonRecord = { ...server, ...Wireguard.generateKeypair() };
  const renew = (...fields: (keyof AwgObfuscation)[]) => {
    for (const field of fields) fresh[field] = generated[field];
  };
  if (isOn(server.jc)) renew('jc', 'jmin', 'jmax');
  if (isOn(server.s1)) renew('s1');
  if (isOn(server.s2)) renew('s2');
  // ValidateObfuscation rejects S1 + 56 == S2. With only one side renewed the generator cannot
  // rule that out, so the pair then keeps the source's values, which the backend already accepted.
  if ((Number(fresh.s1) || 0) + 56 === Number(fresh.s2)) {
    fresh.s1 = server.s1;
    fresh.s2 = server.s2;
  }
  if (isOn(server.s3)) renew('s3');
  if (isOn(server.s4)) renew('s4');
  if (server.headerProtectionKey) renew('headerProtectionKey');
  // Custom headers take the draw's form: ranges from the 2.0 generator, single values otherwise.
  AWG_HEADERS.forEach((h, i) => {
    if (isCustomHeader(server[h], i + 1)) renew(h);
  });
  return fresh;
}

// The clone has no clients yet, so no one can depend on these inbound-level secrets (#7559).
// Each comes from the generator the add form uses, so its format matches a new inbound.
function withFreshCredentials(protocol: string, settings: JsonRecord): JsonRecord {
  switch (protocol) {
    case Protocols.WIREGUARD: {
      // The backend prefers a stored public key, so the clone leaves it to be derived anew.
      const { publicKey: _publicKey, pubKey: _pubKey, ...rest } = settings;
      return { ...rest, secretKey: Wireguard.generateKeypair().privateKey };
    }
    case Protocols.AMNEZIAWG:
      // No server block: the backend builds a fresh one on add, so leave it to that.
      if (!isRecord(settings.server)) return settings;
      return { ...settings, server: freshAmneziawgServer(settings.server) };
    case Protocols.SHADOWSOCKS: {
      const method = typeof settings.method === 'string' ? settings.method : undefined;
      return { ...settings, password: RandomUtil.randomShadowsocksPassword(method) };
    }
    case Protocols.HTTP:
    case Protocols.MIXED:
      // auth is kept. A no-auth Mixed row's stored accounts apply once auth is switched to password.
      if (!Array.isArray(settings.accounts)) return settings;
      return { ...settings, accounts: settings.accounts.map(() => createDefaultProxyAccount()) };
    default:
      return settings;
  }
}

// Short IDs are drawn afresh, not checked against the source: an overlap admits no one to a clone
// without clients. Key pair, target and SNI are transport identity an operator may share on purpose.
function cloneStreamSettings(value: unknown): string {
  const stream = coerceInboundJsonField(value);
  const reality = stream.realitySettings;
  if (isRecord(reality) && Array.isArray(reality.shortIds)) {
    const realitySettings = { ...reality, shortIds: RandomUtil.randomShortIds() };
    return JSON.stringify({ ...stream, realitySettings });
  }
  return typeof value === 'string' ? value : JSON.stringify(value ?? {});
}

// LUCX-HOOK: mieru clone port-remap (issue #218).

type MieruPortBinding = {
  port?: number;
  portRange?: string;
  protocol?: 'TCP' | 'UDP';
};

/*
 * Ports a mieru inbound actually binds, read from settings.portBindings (the
 * row's port mirrors only the primary binding). Used by the clone pre-check
 * and the conflict-aware remap below.
 */
export function mieruBindingPorts(dbInbound: DBInbound): number[] {
  if (dbInbound.protocol !== 'mieru') return [];
  let bindings: MieruPortBinding[] = [];
  try {
    const raw = coerceInboundJsonField(dbInbound.settings);
    if (Array.isArray(raw?.portBindings)) bindings = raw.portBindings as MieruPortBinding[];
  } catch {
    return [];
  }
  const out = new Set<number>();
  for (const b of bindings) {
    if (typeof b.port === 'number') {
      out.add(b.port);
    } else if (b.portRange) {
      const span = /^(\d+)-(\d+)$/.exec(b.portRange.trim());
      if (span) {
        for (let p = parseInt(span[1], 10); p <= parseInt(span[2], 10) && p <= 65535; p++) {
          out.add(p);
        }
      }
    }
  }
  return [...out];
}

function freePort(used: Set<number>, after: number): number | undefined {
  for (let p = after; p <= 65535; p++) {
    if (!used.has(p)) return p;
  }
  return undefined;
}

function remapMieruBinding(b: MieruPortBinding, used: Set<number>): MieruPortBinding {
  if (b.portRange) {
    const span = /^(\d+)-(\d+)$/.exec(b.portRange.trim());
    if (!span) return b;
    const start = parseInt(span[1], 10);
    const size = parseInt(span[2], 10) - start + 1;
    for (let s = start + 1; s + size - 1 <= 65535; s++) {
      let clash = false;
      for (let p = s; p < s + size; p++) {
        if (used.has(p)) {
          clash = true;
          break;
        }
      }
      if (!clash) return { ...b, portRange: `${s}-${s + size - 1}` };
    }
    return b;
  }
  if (typeof b.port !== 'number') return b;
  const next = freePort(used, b.port + 1);
  return next === undefined ? b : { ...b, port: next };
}

/*
 * Shift each binding to the first free port after its original, never onto a
 * source binding and never onto a port bound on the target. A binding with no
 * room is left verbatim so the backend checkMieruPortConflict rejects the
 * whole create with a clear error instead of the clone silently misbehaving.
 */
function remapMieruBindings(
  bindings: MieruPortBinding[],
  used: Set<number> | undefined,
): MieruPortBinding[] {
  if (!used) return bindings;
  const blocked = new Set(used);
  for (const b of bindings) {
    for (const p of mieruBindingPortValues(b)) blocked.add(p);
  }
  // Sequential remap: a chosen port is blocked for the next binding too.
  return bindings.map((b) => {
    const next = remapMieruBinding(b, blocked);
    for (const p of mieruBindingPortValues(next)) blocked.add(p);
    return next;
  });
}

function mieruBindingPortValues(b: MieruPortBinding): number[] {
  if (typeof b.port === 'number') return [b.port];
  if (b.portRange) {
    const span = /^(\d+)-(\d+)$/.exec(b.portRange.trim());
    if (span) {
      const start = parseInt(span[1], 10);
      const end = parseInt(span[2], 10);
      return Array.from({ length: Math.min(end, 65535) - start + 1 }, (_, i) => start + i);
    }
  }
  return [];
}
// END LUCX-HOOK

/*
 * Payload for POST /panel/api/inbounds/add reproducing `dbInbound` as a
 * staged copy: fresh port, empty client list (emails are unique panel-wide
 * and UUIDs must not repeat across nodes), disabled, no tag (the backend
 * regenerates one with the correct per-node prefix), cleared listen (listen
 * addresses are node-local). `nodeId === null` targets the local panel; the
 * field is omitted from the wire payload then, matching the add-form adapter.
 */
export function buildClonePayload(
  dbInbound: DBInbound,
  port: number,
  nodeId: number | null,
  // LUCX-HOOK: mieru port-bindings may collide across the batch; the used set
  // shifts them to free ports per target.
  used?: Set<number>,
) {
  // A malformed source coerces to {}, so the clone gets just an empty client list.
  const raw: JsonRecord = { ...coerceInboundJsonField(dbInbound.settings), clients: [] };
  // LUCX-HOOK: Mieru keeps its real listeners inside settings.portBindings; a
  // verbatim copy collides with the source inbound on create (issue #218)
  // because the backend reads bindings, not the row's port. Remap on the
  // operator's explicit Clone click only — never on save/update.
  if (dbInbound.protocol === 'mieru' && Array.isArray(raw.portBindings)) {
    raw.portBindings = remapMieruBindings(raw.portBindings as MieruPortBinding[], used);
  }
  const clonedSettings = JSON.stringify(withFreshCredentials(dbInbound.protocol, raw));
  const streamSettingsString = cloneStreamSettings(dbInbound.streamSettings);
  const sniffingString =
    typeof dbInbound.sniffing === 'string'
      ? dbInbound.sniffing
      : JSON.stringify(dbInbound.sniffing ?? {});
  return {
    up: 0,
    down: 0,
    total: 0,
    remark: `${dbInbound.remark} (clone)`,
    enable: false,
    expiryTime: 0,
    listen: '',
    port,
    protocol: dbInbound.protocol,
    settings: clonedSettings,
    streamSettings: streamSettingsString,
    sniffing: sniffingString,
    shareAddrStrategy: dbInbound.shareAddrStrategy,
    shareAddr: dbInbound.shareAddr,
    ...(nodeId != null ? { nodeId } : {}),
  };
}

/*
 * Random clone port in the add-form's range, avoiding ports already bound on
 * the target node (client-side pre-check; the backend's node-scoped conflict
 * check stays the final arbiter). A few random tries cover the common sparse
 * case; a target so dense that those all miss falls back to a deterministic
 * scan so a free port is always found when one exists.
 */
export function pickClonePort(used: Set<number> | undefined): number {
  let port = RandomUtil.randomInteger(10000, 60000);
  if (!used) return port;
  for (let attempts = 0; attempts < 20 && used.has(port); attempts++) {
    port = RandomUtil.randomInteger(10000, 60000);
  }
  if (used.has(port)) {
    for (port = 10000; port <= 60000 && used.has(port); port++) {
      /* dense-range scan */
    }
    if (port > 60000) port = RandomUtil.randomInteger(10000, 60000);
  }
  return port;
}
