import { z } from 'zod';
import { maskSubnet } from '@/lib/awg/subnet'; // LUCX-HOOK: kernel IPv4 validation
import { WgoObfuscationSchema } from './wgo'; // LUCX-HOOK: wgobfs presets

// AntD InputNumber emits null (not undefined) when the user clears it, and
// the form store hands that null straight to safeParse on submit — a bare
// .optional() would reject it and block the save.
const optionalClearedInt = (schema: z.ZodNumber) =>
  z.preprocess((v) => (v == null ? undefined : v), schema.optional());

// LUCX-HOOK: LucX KeepAliveValue / overlay write-back may store a string
const optionalKeepAlive = z.preprocess(
  (v) => {
    if (v == null || v === '') return undefined;
    if (typeof v === 'string') {
      if (/^\d+$/.test(v)) return Number.parseInt(v, 10);
      return v;
    }
    return v;
  },
  z.union([z.number().int().min(0), z.string()]).optional(),
);
// END LUCX-HOOK

// Wireguard inbound is peer-based (no clients). Each peer is a client device
// the server accepts; secretKey is the server-side private key and pubKey is
// derived from it at runtime (not persisted on the wire). Inbound peers
// optionally store the client's privateKey so the panel can render configs
// for the user — outbound peers never have a privateKey.
export const WireguardInboundPeerSchema = z.object({
  privateKey: z.string().optional(),
  publicKey: z.string().min(1),
  preSharedKey: z.string().optional(),
  allowedIPs: z.array(z.string()).default([]),
  keepAlive: optionalKeepAlive,
  // Panel-only annotation (#5168): which client/device this peer belongs to.
  // Rides along in the settings JSON like privateKey does; xray-core ignores
  // unknown peer fields.
  comment: z.string().optional(),
});
export type WireguardInboundPeer = z.infer<typeof WireguardInboundPeerSchema>;

// A WireGuard inbound client (multi-client model). Each client is one peer the
// server accepts: the panel stores its keypair so it can render a full .conf/QR,
// and allowedIPs is the client's unique tunnel address (allocated server-side
// when left blank). Keys are optional on the wire — the backend generates them
// when absent.
export const WireguardClientSchema = z.object({
  privateKey: z.string().optional(),
  publicKey: z.string().optional(),
  preSharedKey: z.string().optional(),
  allowedIPs: z.array(z.string()).default([]),
  keepAlive: optionalKeepAlive,
  email: z.string().min(1),
  limitIp: z.number().int().min(0).default(0),
  totalGB: z.number().int().min(0).default(0),
  expiryTime: z.number().int().default(0),
  enable: z.boolean().default(true),
  tgId: z
    .union([z.number(), z.string()])
    .transform((v) => Number(v) || 0)
    .default(0),
  subId: z.string().default(''),
  comment: z.string().default(''),
  reset: z.number().int().min(0).default(0),
  created_at: z.number().int().optional(),
  updated_at: z.number().int().optional(),
});
export type WireguardClient = z.infer<typeof WireguardClientSchema>;

export const WireguardInboundSettingsSchema = z
  .object({
    // LUCX-HOOK: kernel backend is opt-in; existing settings stay on Xray.
    kernel: z.boolean().optional(),
    fwMark: z.preprocess(
      (v) => (v === '' ? undefined : v),
      z
        .string()
        .regex(/^(?:off|0[xX][0-9a-fA-F]{1,8}|[0-9]{1,10})$/)
        .optional(),
    ),
    address: z.string().optional(),
    tproxyPort: optionalClearedInt(z.number().int().min(1024).max(65535)),
    // END LUCX-HOOK
    mtu: optionalClearedInt(z.number().int().min(1)),
    secretKey: z.string().min(1),
    dns: z.string().optional(),
    // Export-only [Peer] AllowedIPs of generated client configs (#7343); blank
    // keeps 0.0.0.0/0, ::/0. Unrelated to a client's own allowedIPs address.
    clientAllowedIPs: z.string().optional(),
    peers: z.array(WireguardInboundPeerSchema).default([]),
    clients: z.array(WireguardClientSchema).default([]),
    noKernelTun: z.boolean().default(false),
    // Admin-configurable base subnet new clients are auto-allocated from —
    // mirrors AmneziaWG's settings.server.subnetIp/subnetCidr. Optional and
    // left blank by default: an inbound that never sets this keeps the
    // pre-existing behavior (infer from existing clients' own addresses, else
    // fall back to 10.0.0.0/24 server-side).
    subnetIp: z.string().default(''),
    subnetCidr: optionalClearedInt(z.number().int().min(1).max(32)),
    // LUCX-HOOK: wgobfs obfuscation (optional — absent on pre-feature and
    // vanilla inbounds, the feature stays hidden).
    obfuscation: WgoObfuscationSchema.optional(),
  })
  // LUCX-HOOK: the kernel IPv4 bridge requires explicit server routing resources.
  .superRefine((settings, ctx) => {
    if (!settings.kernel) return;
    const prefix = Number(settings.address?.split('/')[1]);
    if (!settings.address || !maskSubnet(settings.address) || prefix < 8 || prefix > 30) {
      ctx.addIssue({
        code: 'custom',
        path: ['address'],
        message: 'pages.xray.wireguard.kernelAddressRequired',
      });
    }
    if (!settings.tproxyPort) {
      ctx.addIssue({
        code: 'custom',
        path: ['tproxyPort'],
        message: 'pages.xray.wireguard.kernelPortRequired',
      });
    }
    if (settings.obfuscation?.enabled && (settings.obfuscation.presets?.length ?? 0) === 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['obfuscation', 'presets'],
        message: 'pages.inbounds.form.wgoPresetRequired',
      });
    }
  });
// END LUCX-HOOK
export type WireguardInboundSettings = z.infer<typeof WireguardInboundSettingsSchema>;
