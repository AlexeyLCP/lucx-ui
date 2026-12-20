import { describe, expect, it } from 'vitest';

import {
  parseHysteria2Link,
  parseOutboundLink,
  parseShadowsocksLink,
  parseTrojanLink,
  parseVlessLink,
  parseXrayOutboundLink,
} from '@/lib/xray/outbound-link-parser';
import { Base64 } from '@/utils';

type ServerList = { servers: Array<{ address: string; port: number; password: string }> };

describe('outbound link parser & Xray link import guard (#35)', () => {
  it('parseXrayOutboundLink rejects opaque sidecar/tunnel schemes while accepting Xray links', async () => {
    for (const opaqueLink of [
      'amneziawg://priv@example.com:51820?publickey=pub',
      'hysteria://example.com:443?auth=secret',
      'masque://example.com:443?token=abc',
      'naive+https://user:pass@example.com:443#nv',
      'mieru://user:pass@example.com:8443',
      'throne://add/abc123',
    ]) {
      await expect(parseXrayOutboundLink(opaqueLink)).resolves.toBeNull();
      // External-link validation still accepts opaque schemes via parseOutboundLink.
      await expect(parseOutboundLink(opaqueLink)).resolves.not.toBeNull();
    }

    const vless = await parseXrayOutboundLink('vless://uuid@example.com:443?security=none#vl');
    expect(vless?.protocol).toBe('vless');

    const hy2 = await parseXrayOutboundLink('hysteria2://secret@example.com:443?sni=example.com#h');
    expect(hy2?.protocol).toBe('hysteria');

    const wg = await parseXrayOutboundLink(
      'wireguard://priv@example.com:51820?publickey=pub&address=10.0.0.2/32#wg',
    );
    expect(wg?.protocol).toBe('wireguard');
  });

  it('decodes percent-encoded credentials in Trojan, VLESS, and Hysteria2 links', () => {
    const trojan = parseTrojanLink(
      `trojan://${encodeURIComponent('p@ss:w/rd%20!')}@srv.example:443?security=tls#tj`,
    );
    expect(trojan).not.toBeNull();
    expect((trojan!.settings as ServerList).servers[0].password).toBe('p@ss:w/rd%20!');

    const vless = parseVlessLink(
      `vless://${encodeURIComponent('user@id/1')}@srv.example:443?security=none#vl`,
    );
    expect(vless).not.toBeNull();
    expect((vless!.settings as { id: string }).id).toBe('user@id/1');

    const hyEncoded = parseHysteria2Link(
      `hysteria2://${encodeURIComponent('s3cr@t/pw!')}@srv.example:443?sni=srv.example#hy`,
    );
    expect(hyEncoded).not.toBeNull();
    const hyEncodedStream = hyEncoded!.streamSettings as Record<string, unknown>;
    expect((hyEncodedStream.hysteriaSettings as { auth: string }).auth).toBe('s3cr@t/pw!');
  });

  it('preserves user:password auth in Hysteria2 links', () => {
    const hy = parseHysteria2Link(
      'hysteria2://alice:s3cr%40t@srv.example:443?sni=srv.example#hy-userpass',
    );
    expect(hy).not.toBeNull();
    const hyStream = hy!.streamSettings as Record<string, unknown>;
    expect((hyStream.hysteriaSettings as { auth: string }).auth).toBe('alice:s3cr@t');
  });

  it('strips IPv6 square brackets from parsed addresses across protocols', () => {
    const vless = parseVlessLink('vless://uuid@[2001:db8::1]:443?security=none#v6');
    expect(vless).not.toBeNull();
    expect((vless!.settings as { address: string; port: number }).address).toBe('2001:db8::1');
    expect((vless!.settings as { address: string; port: number }).port).toBe(443);

    const trojan = parseTrojanLink('trojan://secret@[2001:db8::2]:8443?security=tls#v6');
    expect(trojan).not.toBeNull();
    expect((trojan!.settings as ServerList).servers[0]).toMatchObject({
      address: '2001:db8::2',
      port: 8443,
    });

    const hy2 = parseHysteria2Link('hysteria2://auth@[2001:db8::3]:443?sni=example.com#v6');
    expect(hy2).not.toBeNull();
    expect(hy2!.settings as { address: string; port: number }).toMatchObject({
      address: '2001:db8::3',
      port: 443,
    });

    const userinfo = Base64.encode('aes-256-gcm:pw', true);
    const ssModern = parseShadowsocksLink(`ss://${userinfo}@[2001:db8::4]:8388#v6`);
    expect(ssModern).not.toBeNull();
    expect((ssModern!.settings as ServerList).servers[0]).toMatchObject({
      address: '2001:db8::4',
      port: 8388,
    });

    const ssLegacy = parseShadowsocksLink(
      `ss://${Base64.encode('aes-256-gcm:pw@[2001:db8::5]:8389')}#v6-legacy`,
    );
    expect(ssLegacy).not.toBeNull();
    expect((ssLegacy!.settings as ServerList).servers[0]).toMatchObject({
      address: '2001:db8::5',
      port: 8389,
    });
  });
});
