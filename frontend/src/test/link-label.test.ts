import { describe, it, expect } from 'vitest';

import { parseLinkParts, linkMetaText, displaySubLinks } from '@/lib/xray/link-label';
import { genAmneziaWGLink } from '@/lib/xray/inbound-link';
import type { AmneziawgInboundSettings } from '@/schemas/protocols/inbound/amneziawg';
import { OlcrtcConfigSchema } from '@/schemas/tunnel';
import { OlcrtcInboundSettingsSchema } from '@/schemas/protocols/inbound/olcrtc';

// The panel shows the subscription's remark verbatim. Per-client traffic/expiry
// info is rendered only into the body a client app imports (backend, first link
// only), so the panel's display links are already clean — nothing is stripped.
describe('link-label parseLinkParts', () => {
  const linkWith = (remark: string) =>
    `vless://uid@host.example.com:443?type=tcp&security=tls#${encodeURIComponent(remark)}`;

  it('parses protocol / network / security and keeps the remark verbatim', () => {
    const parts = parseLinkParts(linkWith('Germany-john@example.com'));
    expect(parts?.protocol).toBe('Vless');
    expect(parts?.network).toBe('TCP');
    expect(parts?.security).toBe('TLS');
    expect(parts?.remark).toBe('Germany-john@example.com');
    expect(parts?.port).toBe('443');
  });

  it('linkMetaText joins the remark with the port', () => {
    const parts = parseLinkParts(linkWith('Germany-john@example.com'));
    expect(parts && linkMetaText(parts)).toBe('Germany-john@example.com:443');
  });

  it('returns null for an unparseable scheme', () => {
    expect(parseLinkParts('not-a-link')).toBeNull();
  });

  // MTProto share links are tg://proxy deep links whose port rides in a query
  // param, not the URL authority; they carry no transport and use FakeTLS.
  it('labels an mtproto tg://proxy link with its query-param port and FakeTLS', () => {
    const parts = parseLinkParts(
      'tg://proxy?server=host.example.com&port=8443&secret=ee00#mt-inbound',
    );
    expect(parts?.protocol).toBe('MTProto');
    expect(parts?.network).toBe('');
    expect(parts?.security).toBe('FAKETLS');
    expect(parts?.port).toBe('8443');
    expect(parts?.remark).toBe('mt-inbound');
    expect(parts && linkMetaText(parts)).toBe('mt-inbound:8443');
  });

  // A masque link names its transport as type=masque, which would repeat the protocol
  // tag; the one thing that varies is the HTTP version the client dials.
  it('labels a masque link with the HTTP version it dials instead of a second MASQUE tag', () => {
    const parts = parseLinkParts(
      'masque://host.example.com:8443?type=masque&security=tls&alpn=h2#masque-inbound',
    );
    expect(parts).toEqual({
      protocol: 'MASQUE',
      network: 'H2',
      security: 'TLS',
      remark: 'masque-inbound',
      port: '8443',
    });
  });

  // Hysteria2's URI scheme lets the port be a hop list, which the URL parser refuses as a port.
  it.each([
    [
      'hysteria2://letmein@example.com:123,5000-6000/?insecure=1&sni=real.example.com#hop-node',
      'hop-node',
      '123,5000-6000',
    ],
    ['hy2://letmein@[2001:db8::1]:5000-6000?sni=real.example.com#v6-hop', 'v6-hop', '5000-6000'],
  ])('labels a hysteria2 link whose address carries hop ports: %s', (link, remark, port) => {
    const parts = parseLinkParts(link);
    expect(parts).toEqual({ protocol: 'Hysteria2', network: '', security: '', remark, port });
    expect(parts && linkMetaText(parts)).toBe(`${remark}:${port}`);
  });

  // AmneziaWG's vpn:// links are base64url of a plain .conf text, not a
  // structured URL (see inbound-link.ts's genAmneziaWGLink) -- there's no
  // query string or #hash available, so the remark/port have to be read back
  // out of the decoded .conf body instead. Regression test for a real report:
  // these links were showing a generic "Vpn" tag and falling back to "Link N"
  // instead of "AmneziaWG" + the actual remark:port, unlike every other
  // protocol's link row.
  it('labels an AmneziaWG vpn:// link with its decoded remark and endpoint port', () => {
    const settings = {
      server: {
        publicKey: 'serverPubKey==',
        jc: 5,
        jmin: 10,
        jmax: 50,
        s1: 30,
        s2: 45,
        s3: 10,
        s4: 5,
        h1: '',
        h2: '',
        h3: '',
        h4: '',
        i1: '',
      },
      clients: [{ email: 'peer-1', privateKey: 'clientPrivKey==', allowedIPs: ['10.8.1.2/32'] }],
    } as unknown as AmneziawgInboundSettings;

    // Cyrillic remark on purpose -- matches the real report, and exercises
    // the unicode round-trip through base64url (not just plain ASCII).
    const link = genAmneziaWGLink({
      settings,
      address: 'awg.example.test',
      port: 36541,
      remark: 'wg-Майфун',
      peerIndex: 0,
    });

    const parts = parseLinkParts(link);
    expect(parts?.protocol).toBe('AmneziaWG');
    expect(parts?.remark).toBe('wg-Майфун');
    expect(parts?.port).toBe('36541');
    expect(parts && linkMetaText(parts)).toBe('wg-Майфун:36541');
  });

  it('labels a tuic link with QUIC network and TLS security', () => {
    const link = 'tuic://uuid:pass@tuic.example.com:8443?congestion_control=bbr#tuic-remark';
    const parts = parseLinkParts(link);
    expect(parts?.protocol).toBe('TUIC');
    expect(parts?.network).toBe('QUIC');
    expect(parts?.security).toBe('TLS');
    expect(parts?.port).toBe('8443');
    expect(parts?.remark).toBe('tuic-remark');
  });

  it('labels Telegram WEB proxy links', () => {
    expect(parseLinkParts('https://t.me/webproxy?server=example.com&secret=abc')?.protocol).toBe(
      'Telegram WEB',
    );
  });

  it('labels a naive+https share link as Naive with HTTPS and remark', () => {
    const parts = parseLinkParts('naive+https://nxabc:pass@n.example.com:8443#alice@example.com');
    expect(parts?.protocol).toBe('Naive');
    expect(parts?.security).toBe('HTTPS');
    expect(parts?.remark).toBe('alice@example.com');
    expect(parts?.port).toBe('8443');
  });

  it('omits the default HTTPS port from naive link meta', () => {
    const parts = parseLinkParts('naive+https://u:p@n.example.com#client1');
    expect(parts?.protocol).toBe('Naive');
    expect(parts?.port).toBe('');
    expect(parts && linkMetaText(parts)).toBe('client1');
  });

  it('labels olcrtc, qwdtt and csqtt share URIs', () => {
    expect(parseLinkParts('olcrtc://jitsi?datachannel@https://meet.jit.si/r#aabb')?.protocol).toBe(
      'olcRTC',
    );
    expect(parseLinkParts('qwdtt://config?name=Home&peer=1.2.3.4%3A56000&pass=x')?.protocol).toBe(
      'qWDTT',
    );
    expect(parseLinkParts('csqtt://connect?v=2&host=1.2.3.4&peer=46000&password=x')?.protocol).toBe(
      'CSQTT',
    );
  });

  it('does not treat a LucX qCompress vpn:// envelope as a .conf remark', () => {
    const raw = Uint8Array.from([
      0, 0, 0, 16, 0x78, 0x9c, 0xff, 0x23, 0x20, 0x62, 0x61, 0x64, 0xfe, 0x00,
    ]);
    let bin = '';
    for (const b of raw) bin += String.fromCharCode(b);
    const link = `vpn://${btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')}`;
    const parts = parseLinkParts(link);
    expect(parts?.protocol).toBe('AmneziaWG');
    expect(parts?.remark).toBe('');
    expect(parts?.port).toBe('');
    expect(parts?.remark).not.toMatch(/\uFFFD/);
  });

  it('displaySubLinks labels vpn:// from the preceding amneziawg:// and groups by protocol', () => {
    const rows = displaySubLinks([
      'vless://u@h:443?type=tcp&security=reality#DE-satx',
      'amneziawg://k@10.0.0.1:51820?publickey=x#NL-ams',
      'vpn://e30',
      'vless://u@h:443?type=xhttp&security=reality#CH-switz',
      'amneziawg://k@10.0.0.2:51821#DE-awg',
      'vpn://e30',
    ]);
    expect(rows.map((r) => r.parts?.protocol)).toEqual([
      'Vless',
      'Vless',
      'AmneziaWG',
      'AmneziaWG',
    ]);
    expect(rows.map((r) => r.parts?.remark)).toEqual(['DE-satx', 'CH-switz', 'NL-ams', 'DE-awg']);
    expect(rows.filter((r) => r.link.startsWith('amneziawg://'))).toHaveLength(0);
    expect(rows.filter((r) => r.link.startsWith('vpn://'))).toHaveLength(2);
  });
});

// LucX regression: every olcRTC room provider the UI offers must parse in both
// the inbound settings schema and the tunnel core config schema.
it('accepts all new olcRTC providers in inbound and tunnel settings', () => {
  for (const provider of ['vkcalls', 'mtslink', 'salutejazz', 'dion', 'ktalk', 'vkteams']) {
    expect(OlcrtcInboundSettingsSchema.parse({ provider }).provider).toBe(provider);
    expect(OlcrtcConfigSchema.parse({ provider }).provider).toBe(provider);
  }
});
