import { z } from 'zod';

import { AmneziawgInboundSettingsSchema } from './amneziawg';
import { HttpInboundSettingsSchema } from './http';
import { HysteriaInboundSettingsSchema } from './hysteria';
import { MasqueInboundSettingsSchema } from './masque';
import { MixedInboundSettingsSchema } from './mixed';
import { MtprotoInboundSettingsSchema } from './mtproto';
import { TelemtInboundSettingsSchema } from './telemt'; // LUCX-HOOK: Telemt
import { AwgInboundSettingsSchema } from './awg'; // LUCX-HOOK: AWG protocol
import { NaiveInboundSettingsSchema } from './naive'; // LUCX-HOOK: NaiveProxy
import { OlcrtcInboundSettingsSchema } from './olcrtc'; // LUCX-HOOK: olcRTC
import { QwdttInboundSettingsSchema } from './qwdtt'; // LUCX-HOOK: qWDTT
import { CsqttInboundSettingsSchema } from './csqtt'; // LUCX-HOOK: CSQTT
import { MrttInboundSettingsSchema } from './mrtt'; // LUCX-HOOK: MRTT
import { MasterdnsInboundSettingsSchema } from './masterdns'; // LUCX-HOOK: MasterDNSVPN
import { AivpnInboundSettingsSchema } from './aivpn'; // LUCX-HOOK: AIVPN
import { OpenfluxInboundSettingsSchema } from './openflux'; // LUCX-HOOK: OpenFlux
import { MieruInboundSettingsSchema } from './mieru'; // LUCX-HOOK: mieru
import { TrustTunnelInboundSettingsSchema } from './trusttunnel'; // LUCX-HOOK: TrustTunnel
import { AnytlsInboundSettingsSchema } from './anytls'; // LUCX-HOOK: AnyTLS
import { WgosocksInboundSettingsSchema } from './wgosocks'; // LUCX-HOOK: wgobfs SOCKS5-exit
import { TproxyInboundSettingsSchema } from './tproxy'; // LUCX-HOOK: Telegram WEB proxy
import { CoverInboundSettingsSchema } from './cover'; // LUCX-HOOK: cover site
import { GatewayInboundSettingsSchema } from './gateway'; // LUCX-HOOK: nginx SNI mux
import { ShadowsocksInboundSettingsSchema } from './shadowsocks';
import { TrojanInboundSettingsSchema } from './trojan';
import { TuicInboundSettingsSchema } from './tuic';
import { TunInboundSettingsSchema } from './tun';
import { TunnelInboundSettingsSchema } from './tunnel';
import { foldUsersAlias } from './users-alias';
import { VlessInboundSettingsSchema } from './vless';
import { VmessInboundSettingsSchema } from './vmess';
import { WireguardInboundSettingsSchema } from './wireguard';

export * from './amneziawg';
export * from './http';
export * from './hysteria';
export * from './masque';
export * from './mixed';
export * from './mtproto';
// LUCX-HOOK: LucX protocol schemas
export * from './telemt';
export * from './awg';
export * from './naive';
export * from './olcrtc';
export * from './qwdtt';
export * from './csqtt';
export * from './mrtt';
export * from './masterdns';
export * from './aivpn';
export * from './openflux';
export * from './mieru';
export * from './trusttunnel';
export * from './anytls';
export * from './wgosocks';
export * from './tproxy';
export * from './cover';
export * from './gateway';
export * from './shadowsocks';
export * from './trojan';
export * from './tuic';
export * from './tun';
export * from './tunnel';
export * from './users-alias';
export * from './vless';
export * from './vmess';
export * from './wireguard';

// Tagged-wrapper discriminated union. The discriminator (`protocol`) lives on
// the wrapper, not inside `settings`, mirroring the wire format Xray emits:
//   { protocol: 'vless', settings: { clients: [...], ... }, ... }
// Consumers narrow on `.protocol` and TypeScript narrows `.settings` to the
// matching leaf type.
export const InboundSettingsSchema = z.preprocess(
  (value) => {
    if (!value || typeof value !== 'object' || !('settings' in value)) return value;
    const { protocol, settings } = value as { protocol?: unknown; settings: unknown };
    return { ...value, settings: foldUsersAlias(String(protocol), settings) };
  },
  z.discriminatedUnion('protocol', [
    z.object({ protocol: z.literal('vmess'), settings: VmessInboundSettingsSchema }),
    z.object({ protocol: z.literal('vless'), settings: VlessInboundSettingsSchema }),
    z.object({ protocol: z.literal('trojan'), settings: TrojanInboundSettingsSchema }),
    z.object({ protocol: z.literal('shadowsocks'), settings: ShadowsocksInboundSettingsSchema }),
    z.object({ protocol: z.literal('wireguard'), settings: WireguardInboundSettingsSchema }),
    z.object({ protocol: z.literal('hysteria'), settings: HysteriaInboundSettingsSchema }),
    z.object({ protocol: z.literal('http'), settings: HttpInboundSettingsSchema }),
    z.object({ protocol: z.literal('mixed'), settings: MixedInboundSettingsSchema }),
    z.object({ protocol: z.literal('tunnel'), settings: TunnelInboundSettingsSchema }),
    z.object({ protocol: z.literal('tun'), settings: TunInboundSettingsSchema }),
    z.object({ protocol: z.literal('mtproto'), settings: MtprotoInboundSettingsSchema }),
    z.object({ protocol: z.literal('telemt'), settings: TelemtInboundSettingsSchema }), // LUCX-HOOK: Telemt
    z.object({ protocol: z.literal('amneziawg'), settings: AmneziawgInboundSettingsSchema }),
    z.object({ protocol: z.literal('tuic'), settings: TuicInboundSettingsSchema }),
    z.object({ protocol: z.literal('masque'), settings: MasqueInboundSettingsSchema }),
    // LUCX-HOOK: LucX protocols
    z.object({ protocol: z.literal('awg'), settings: AwgInboundSettingsSchema }), // LUCX-HOOK: AWG
    z.object({ protocol: z.literal('naive'), settings: NaiveInboundSettingsSchema }), // LUCX-HOOK: Naive
    z.object({ protocol: z.literal('olcrtc'), settings: OlcrtcInboundSettingsSchema }), // LUCX-HOOK: olcRTC
    z.object({ protocol: z.literal('qwdtt'), settings: QwdttInboundSettingsSchema }), // LUCX-HOOK: qWDTT
    z.object({ protocol: z.literal('csqtt'), settings: CsqttInboundSettingsSchema }), // LUCX-HOOK: CSQTT
    z.object({ protocol: z.literal('mrtt'), settings: MrttInboundSettingsSchema }), // LUCX-HOOK: MRTT
    z.object({ protocol: z.literal('masterdns'), settings: MasterdnsInboundSettingsSchema }), // LUCX-HOOK: MasterDNSVPN
    z.object({ protocol: z.literal('aivpn'), settings: AivpnInboundSettingsSchema }), // LUCX-HOOK: AIVPN
    z.object({ protocol: z.literal('openflux'), settings: OpenfluxInboundSettingsSchema }), // LUCX-HOOK: OpenFlux
    z.object({ protocol: z.literal('mieru'), settings: MieruInboundSettingsSchema }), // LUCX-HOOK: mieru
    z.object({ protocol: z.literal('trusttunnel'), settings: TrustTunnelInboundSettingsSchema }), // LUCX-HOOK: TrustTunnel
    z.object({ protocol: z.literal('anytls'), settings: AnytlsInboundSettingsSchema }), // LUCX-HOOK: AnyTLS
    z.object({ protocol: z.literal('wgosocks'), settings: WgosocksInboundSettingsSchema }), // LUCX-HOOK: wgobfs SOCKS5-exit
    z.object({ protocol: z.literal('tproxy'), settings: TproxyInboundSettingsSchema }), // LUCX-HOOK: Telegram WEB proxy
    z.object({ protocol: z.literal('cover'), settings: CoverInboundSettingsSchema }), // LUCX-HOOK: cover site
    z.object({ protocol: z.literal('gateway'), settings: GatewayInboundSettingsSchema }), // LUCX-HOOK: nginx SNI mux
  ]),
);
export type InboundSettings = z.infer<typeof InboundSettingsSchema>;
