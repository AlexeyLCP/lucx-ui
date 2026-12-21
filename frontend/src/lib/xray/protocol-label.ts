// LucX-fork protocols get an explicit "(LucX)" mark; "amneziawg", "tuic" and
// "masque" ship with vanilla 3x-ui v3.12.0 and stay unmarked. Anything not in
// the map falls back to its raw protocol key (vmess, vless, ...).
const PROTOCOL_DISPLAY_NAMES: Record<string, string> = {
  telemt: 'Telemt (LucX)',
  awg: 'AmneziaWG (LucX)',
  naive: 'NaiveProxy (LucX)',
  olcrtc: 'olcRTC (LucX)',
  qwdtt: 'qWDTT (LucX)',
  csqtt: 'CSQTT (LucX)',
  mrtt: 'MRTT (LucX)',
  masterdns: 'MasterDNSVPN (LucX)',
  aivpn: 'AIVPN (LucX)',
  openflux: 'OpenFlux (LucX)',
  mieru: 'Mieru (LucX)',
  trusttunnel: 'TrustTunnel (LucX)',
  anytls: 'AnyTLS (LucX)',
  wgosocks: 'wgobfs SOCKS5 (LucX)',
  tproxy: 'Telegram WEB proxy (LucX)',
  cover: 'Cover site (LucX)',
  gateway: 'SNI gateway (LucX)',
  tuic: 'TUIC',
};

export function protocolLabel(protocol: string): string {
  return PROTOCOL_DISPLAY_NAMES[protocol] ?? protocol;
}
