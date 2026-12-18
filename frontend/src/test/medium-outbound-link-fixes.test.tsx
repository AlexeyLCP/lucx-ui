import { describe, expect, it } from 'vitest';

import { isSupportedOutboundProtocol } from '@/lib/xray/outbound-form-adapter';
import {
  parseHysteria2Link,
  parseOutboundLink,
  parseShadowsocksLink,
  parseTrojanLink,
  parseVlessLink,
} from '@/lib/xray/outbound-link-parser';
import { Base64 } from '@/utils';

describe('outbound link parser & protocol guard (#35)', () => {
  it('flags opaque sidecar schemes as unsupported for Xray OutboundFormModal', async () => {
    for (const link of [
      'naive+https://user:pass@example.com:443#nv',
      'mieru://user:pass@example.com:8443',
      'olcrtc://jitsi?datachannel@room#key',
      'awg://priv@example.com:51820',
      'throne://add/abc123',
    ]) {
      const parsed = await parseOutboundLink(link);
      expect(parsed).not.toBeNull();
      expect(isSupportedOutboundProtocol(parsed?.protocol)).toBe(false);
    }

    expect(isSupportedOutboundProtocol('vless')).toBe(true);
    expect(isSupportedOutboundProtocol('VLESS')).toBe(true);
    expect(isSupportedOutboundProtocol('hysteria')).toBe(true);
    expect(isSupportedOutboundProtocol('amneziawg')).toBe(true);
  });

  it('decodes percent-encoded credentials in Trojan, VLESS, and Hysteria2 links', () => {
    const trojan = parseTrojanLink(
      `trojan://${encodeURIComponent('p@ss:w/rd%20!')}@srv.example:443?security=tls#tj`,
    );
    expect(trojan).not.toBeNull();
    expect(
      (trojan!.settings as { servers: Array<{ password: string }> }).servers[0].password,
    ).toBe('p@ss:w/rd%20!');

    const vless = parseVlessLink(
      `vless://${encodeURIComponent('user@id/1')}@srv.example:443?security=none#vl`,
    );
    expect(vless).not.toBeNull();
    expect((vless!.settings as { id: string }).id).toBe('user@id/1');

    const hyEncoded = parseHysteria2Link(
      `hysteria2://${encodeURIComponent('s3cr@t/pw!')}@srv.example:443?sni=srv.example#hy`,
    );
    expect(hyEncoded).not.toBeNull();
    expect(
      (
        (hyEncoded!.streamSettings as Record<string, unknown>).hysteriaSettings as {
          auth: string;
        }
      ).auth,
    ).toBe('s3cr@t/pw!');
  });

  it('preserves user:password auth in Hysteria2 links', () => {
    const hy = parseHysteria2Link(
      'hysteria2://alice:s3cr%40t@srv.example:443?sni=srv.example#hy-userpass',
    );
    expect(hy).not.toBeNull();
    expect(
      ((hy!.streamSettings as Record<string, unknown>).hysteriaSettings as { auth: string }).auth,
    ).toBe('alice:s3cr@t');
  });

  it('strips IPv6 square brackets from parsed addresses across protocols', () => {
    const vless = parseVlessLink('vless://uuid@[2001:db8::1]:443?security=none#v6');
    expect(vless).not.toBeNull();
    expect((vless!.settings as { address: string; port: number }).address).toBe('2001:db8::1');
    expect((vless!.settings as { address: string; port: number }).port).toBe(443);

    const trojan = parseTrojanLink('trojan://secret@[2001:db8::2]:8443?security=tls#v6');
    expect(trojan).not.toBeNull();
    expect(
      (trojan!.settings as { servers: Array<{ address: string; port: number }> }).servers[0],
    ).toMatchObject({ address: '2001:db8::2', port: 8443 });

    const hy2 = parseHysteria2Link('hysteria2://auth@[2001:db8::3]:443?sni=example.com#v6');
    expect(hy2).not.toBeNull();
    expect(hy2!.settings as { address: string; port: number }).toMatchObject({
      address: '2001:db8::3',
      port: 443,
    });

    const userinfo = Base64.encode('aes-256-gcm:pw', true);
    const ssModern = parseShadowsocksLink(`ss://${userinfo}@[2001:db8::4]:8388#v6`);
    expect(ssModern).not.toBeNull();
    expect(
      (ssModern!.settings as { servers: Array<{ address: string; port: number }> }).servers[0],
    ).toMatchObject({ address: '2001:db8::4', port: 8388 });

    const ssLegacy = parseShadowsocksLink(
      `ss://${Base64.encode('aes-256-gcm:pw@[2001:db8::5]:8389')}#v6-legacy`,
    );
    expect(ssLegacy).not.toBeNull();
    expect(
      (ssLegacy!.settings as { servers: Array<{ address: string; port: number }> }).servers[0],
    ).toMatchObject({ address: '2001:db8::5', port: 8389 });
  });
});
