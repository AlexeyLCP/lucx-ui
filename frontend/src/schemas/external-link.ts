import { z } from 'zod';

// The schemes link.ParseLink dispatches on. Only the scheme is checked while typing: the
// server's parser vets the whole link when the client is saved.
// Client routing/profile links the backend accepts without turning them into
// proxy outbounds (mirrors isClientDirectiveLink in client_external_link.go).
const CLIENT_DIRECTIVE_SCHEMES = new Set(['happ', 'incy', 'throne', 'v2rayng', 'v2rayn']);

export function isClientDirectiveLink(value: string): boolean {
  const sep = value.indexOf('://');
  if (sep <= 0) return false;
  return (
    CLIENT_DIRECTIVE_SCHEMES.has(value.slice(0, sep).toLowerCase()) &&
    value.slice(sep + 3).trim() !== ''
  );
}

// Strict Xray/MASQUE/AmneziaVPN schemes validated by POST /panel/api/xray/parseOutboundLink.
// Sidecar, opaque AWG, directive, and SOCKS links are validated by ParseExternalLink on save.
export const XRAY_OUTBOUND_LINK_SCHEMES = [
  'vmess',
  'vless',
  'trojan',
  'ss',
  'hysteria2',
  'hy2',
  'wireguard',
  'wg',
  'masque',
  'vpn',
] as const;

export const SHARE_LINK_SCHEMES = [
  'aivpn',
  'amneziawg',
  'anytls',
  'awg',
  'brook',
  'cottendns',
  'csqtt',
  'dnst',
  'dnstt',
  'freeturn',
  'gost',
  'hy2',
  'hysteria',
  'hysteria2',
  'json',
  'juicity',
  'masque',
  'masterdns',
  'mieru',
  'mierus',
  'mrtt',
  'mtproto',
  'naive',
  'naive+https',
  'naive+quic',
  'olcrtc',
  'openflux',
  'phobos',
  'qwdtt',
  'rawline',
  'shadowtls',
  'slipnet',
  'slipstream',
  'snell',
  'snolc',
  'soar',
  'socks',
  'socks4',
  'socks4a',
  'socks5',
  'socks5h',
  'ss',
  'ssh',
  'ssr',
  'sstp',
  'stormdns',
  'tg',
  'tproxy',
  'trojan',
  'trusttunnel',
  'tt',
  'tuic',
  'turnable',
  'vaydns',
  'vless',
  'vmess',
  'vpn',
  'wdtt',
  'wg',
  'wireguard',
  'wireturn',
  'wt',
  'yptun',
] as const;

function hasShareScheme(value: string, scheme: string): boolean {
  return (
    value.toLowerCase().startsWith(`${scheme}://`) && value.slice(scheme.length + 3).trim() !== ''
  );
}

export const ExternalShareLinkValueSchema = z
  .string()
  .trim()
  .refine(
    (value) =>
      value === '' ||
      isClientDirectiveLink(value) ||
      SHARE_LINK_SCHEMES.some((scheme) => hasShareScheme(value, scheme)),
    'pages.clients.externalLinkInvalid',
  );
export const ExternalSubscriptionValueSchema = z
  .string()
  .trim()
  .refine((value) => {
    if (value === '') return true;
    try {
      const url = new URL(value);
      return (url.protocol === 'http:' || url.protocol === 'https:') && url.hostname !== '';
    } catch {
      return false;
    }
  }, 'pages.clients.externalSubscriptionInvalid');

export const ExternalLinkInputSchema = z
  .object({
    kind: z.enum(['link', 'subscription']),
    value: z.string().trim(),
    remark: z.string().trim(),
    enable: z.boolean(),
    expiryTime: z.number().int().min(0),
    namePrefix: z.string(),
  })
  .superRefine((row, ctx) => {
    const schema =
      row.kind === 'subscription' ? ExternalSubscriptionValueSchema : ExternalShareLinkValueSchema;
    const result = schema.safeParse(row.value);
    if (!result.success)
      ctx.addIssue({ code: 'custom', path: ['value'], message: result.error.issues[0].message });
  });

export const ExternalLinkFormSchema = ExternalLinkInputSchema.safeExtend({
  lastFetchAt: z.number(),
  lastFetchError: z.string(),
});
export const ExternalLinksFormSchema = z.object({ externalLinks: z.array(ExternalLinkFormSchema) });
export const ExternalLinksAppendSchema = z.object({
  externalLinks: z
    .array(ExternalLinkInputSchema)
    .refine(
      (rows) => rows.some((row) => row.value !== ''),
      'pages.clients.bulkAppendLinksRequired',
    ),
});

export type ExternalLinkInput = z.infer<typeof ExternalLinkInputSchema>;
export type ExternalLinkRow = z.infer<typeof ExternalLinkFormSchema>;
export type ExternalLinksFormValues = z.infer<typeof ExternalLinksFormSchema>;
