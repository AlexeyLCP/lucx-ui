import { inflateRawSync } from 'node:zlib';
import { describe, expect, it } from 'vitest';

import {
  genAmneziaWGConfig,
  genAwgConfig,
  genAwgLink,
  genCsqttLink,
  genHysteriaLink,
  genInboundLinks,
  genQwdttLink,
  genShadowsocksLink,
  genTrojanLink,
  genVlessLink,
  genWireguardLink,
  genWireguardConfig,
} from '@/lib/xray/inbound-link';
import { encodeOpenfluxLink } from '@/lib/xray/openflux-link';
import { clustermIni, instanceSection, wgosocksClientConf } from '@/lib/wgo/link';
import { buildSubApps } from '@/pages/sub/subPageModel';
import type { Inbound } from '@/schemas/api/inbound';
import type { AwgInboundSettings } from '@/schemas/protocols/inbound/awg';
import type { AmneziawgInboundSettings } from '@/schemas/protocols/inbound/amneziawg';
import type { WireguardInboundSettings } from '@/schemas/protocols/inbound/wireguard';
import type { WgoPreset } from '@/schemas/protocols/inbound/wgo';

describe('link generator fixes (#36)', () => {
  it.each(['bad!', btoa('x'.repeat(31)), btoa('x'.repeat(33))])(
    'does not derive a false WireGuard public key from %s',
    (secretKey) => {
      const input = {
        settings: {
          secretKey,
          peers: [{ privateKey: 'peer', allowedIPs: ['10.0.0.2/32'] }],
        } as unknown as WireguardInboundSettings,
        address: 'example.com',
        port: 51820,
        peerIndex: 0,
      };
      expect(new URL(genWireguardLink(input)).searchParams.has('publickey')).toBe(false);
    },
  );

  it('emits single-user Shadowsocks 2022 link from genInboundLinks without trailing colon', () => {
    const inbound = {
      protocol: 'shadowsocks',
      port: 8388,
      listen: '',
      remark: 'ss2022',
      settings: {
        method: '2022-blake3-chacha20-poly1305',
        password: 'serverKeyBase64Value==',
        clients: [],
      },
      streamSettings: {
        network: 'tcp',
        security: 'none',
        tcpSettings: { header: { type: 'none' } },
      },
    } as unknown as Inbound;

    const single = genShadowsocksLink({ inbound, address: 'ss.example.com', remark: 'ss2022' });
    expect(single).toContain(
      `ss://${encodeURIComponent('2022-blake3-chacha20-poly1305')}:${encodeURIComponent('serverKeyBase64Value==')}@ss.example.com:8388`,
    );

    const fromTopLevel = genInboundLinks({
      inbound,
      remark: 'ss2022',
      fallbackHostname: 'ss.example.com',
    });
    expect(fromTopLevel).toBe(single);
  });

  it('percent-encodes special characters in genHysteriaLink and genVlessLink credentials', () => {
    const hyInbound = {
      protocol: 'hysteria',
      port: 443,
      streamSettings: {
        network: 'hysteria',
        security: 'tls',
        tlsSettings: {
          serverName: 'hy.example.com',
          alpn: ['h3'],
          settings: {
            fingerprint: '',
            echConfigList: '',
            verifyPeerCertByName: '',
            pinnedPeerCertSha256: [],
          },
        },
      },
    } as unknown as Inbound;

    const hyLink = genHysteriaLink({
      inbound: hyInbound,
      address: 'hy.example.com',
      clientAuth: 'p@ss/word#1?x',
      remark: 'hy',
    });
    expect(hyLink).toContain('hysteria2://p%40ss%2Fword%231%3Fx@hy.example.com:443');

    const vlessInbound = {
      protocol: 'vless',
      port: 443,
      settings: { encryption: 'none', clients: [] },
      streamSettings: {
        network: 'tcp',
        security: 'none',
        tcpSettings: { header: { type: 'none' } },
      },
    } as unknown as Inbound;

    const vlessLink = genVlessLink({
      inbound: vlessInbound,
      address: 'vl.example.com',
      clientId: 'user@name/1#x',
      remark: 'vl',
    });
    expect(vlessLink).toContain('vless://user%40name%2F1%23x@vl.example.com:443');
  });

  it('guards empty peerIndex, preserves dual-stack IPv6 allowedIPs, and blocks newline injection in genAwgLink/genAwgConfig', () => {
    const baseSettings = {
      awgVersion: '2',
      privateKey: '',
      mtu: 1420,
      dns: '1.1.1.1',
      jc: 4,
      jmin: 40,
      jmax: 70,
      s1: 15,
      s2: 20,
      s3: 10,
      s4: 10,
      h1: '100',
      h2: '200',
      h3: '300',
      h4: '400',
      clients: [
        {
          privateKey: 'peerPriv',
          publicKey: 'peerPub',
          allowedIPs: ['10.8.0.2/32', 'fd86::2/128'],
        },
      ],
    } as unknown as AwgInboundSettings;

    expect(
      genAwgLink({ settings: baseSettings, address: 'wg.example.com', port: 51820, peerIndex: 5 }),
    ).toBe('');
    expect(
      genAwgConfig({
        settings: baseSettings,
        address: 'wg.example.com',
        port: 51820,
        peerIndex: 5,
      }),
    ).toBe('');

    const link = genAwgLink({
      settings: baseSettings,
      address: 'wg.example.com',
      port: 51820,
      peerIndex: 0,
    });
    expect(new URL(link).searchParams.get('address')).toBe('10.8.0.2/32,fd86::2/128');

    const conf = genAwgConfig({
      settings: baseSettings,
      address: '2001:db8::1',
      port: 51820,
      peerIndex: 0,
      remark: 'alice',
    });
    expect(conf).toContain('Address = 10.8.0.2/32, fd86::2/128\n');
    expect(conf).toContain('Endpoint = [2001:db8::1]:51820');

    const injected = genAwgConfig({
      settings: baseSettings,
      address: 'wg.example.com',
      port: 51820,
      peerIndex: 0,
      remark: 'evil\nPostUp = id',
    });
    expect(injected).toBe('');
  });

  it('preserves bare IPv6 hosts in Reality target SNI, csqtt, qwdtt, wg/amneziawg configs, openflux, and wgo', () => {
    const vlessReality = {
      protocol: 'vless',
      port: 443,
      settings: { encryption: 'none', clients: [] },
      streamSettings: {
        network: 'tcp',
        security: 'reality',
        tcpSettings: { header: { type: 'none' } },
        realitySettings: {
          target: '[2001:db8::10]:443',
          serverNames: [],
          shortIds: ['abcd'],
          settings: {
            publicKey: 'pbk',
            fingerprint: 'chrome',
            serverName: '',
            spiderX: '',
            mldsa65Verify: '',
          },
        },
      },
    } as unknown as Inbound;
    const vlUrl = new URL(
      genVlessLink({ inbound: vlessReality, address: '2001:db8::1', clientId: 'uuid-1' }),
    );
    expect(vlUrl.searchParams.get('sni')).toBe('2001:db8::10');

    const trojanReality = { ...vlessReality, protocol: 'trojan' } as unknown as Inbound;
    const tjUrl = new URL(
      genTrojanLink({ inbound: trojanReality, address: '2001:db8::1', clientPassword: 'pw' }),
    );
    expect(tjUrl.searchParams.get('sni')).toBe('2001:db8::10');

    const qwdttInbound = {
      protocol: 'qwdtt',
      port: 56000,
      settings: { password: 'secret', listenAddr: ':56000' },
    } as unknown as Inbound;
    const qwUrl = new URL(genQwdttLink({ inbound: qwdttInbound, address: '2001:db8::2' }));
    expect(qwUrl.searchParams.get('peer')).toBe('[2001:db8::2]:56000');

    const csqttInbound = {
      protocol: 'csqtt',
      port: 46000,
      settings: { password: 'secret', subHost: '2001:db8::3', listenAddr: ':46000' },
    } as unknown as Inbound;
    const csqttBare = genCsqttLink({ inbound: csqttInbound });
    const csqttBracketed = genCsqttLink({
      inbound: {
        ...csqttInbound,
        settings: { password: 'secret', subHost: '[2001:db8::3]:46000', listenAddr: ':46000' },
      } as unknown as Inbound,
    });
    expect(csqttBare).toBe(csqttBracketed);

    const wgConf = genWireguardConfig({
      settings: {
        secretKey: '',
        mtu: 1420,
        dns: '1.1.1.1',
        peers: [{ privateKey: 'priv', publicKey: 'pub', allowedIPs: ['10.0.0.2/32'] }],
      } as unknown as WireguardInboundSettings,
      address: '2001:db8::4',
      port: 51820,
      peerIndex: 0,
    });
    expect(wgConf).toContain('Endpoint = [2001:db8::4]:51820');

    const amnConf = genAmneziaWGConfig({
      settings: {
        server: {
          publicKey: 'srvPub',
          mtu: 1420,
          jc: 4,
          jmin: 40,
          jmax: 70,
          s1: 15,
          s2: 20,
          s3: 10,
          s4: 10,
          h1: '1',
          h2: '2',
          h3: '3',
          h4: '4',
        },
        clients: [{ privateKey: 'priv', allowedIPs: ['10.0.0.2/32'] }],
      } as unknown as AmneziawgInboundSettings,
      address: '2001:db8::5',
      port: 51821,
      peerIndex: 0,
    });
    expect(amnConf).toContain('Endpoint = [2001:db8::5]:51821');

    const ofLink = encodeOpenfluxLink({
      secret: '0123456789abcdef',
      host: '2001:db8::6',
      port: 18445,
    });
    const ofB64 = ofLink.slice('openflux://v1/'.length).replace(/-/g, '+').replace(/_/g, '/');
    const ofPayload = JSON.parse(
      inflateRawSync(
        Buffer.from(ofB64 + '='.repeat((4 - (ofB64.length % 4)) % 4), 'base64'),
      ).toString('utf8'),
    );
    expect(ofPayload.transports[0].dial).toBe('[2001:db8::6]:18445');

    const preset = {
      id: 'p1',
      name: 'p',
      extPort: 51822,
      key: 'k1',
      masking: 'STUN',
      mediaSsrc: '',
      mediaPt: 0,
      mediaClock: 0,
      maxDummy: 4,
      idleTimeout: 300,
      clientWgLocalPort: 13255,
      isDefault: true,
    } as WgoPreset;
    expect(instanceSection(preset, '2001:db8::7')).toContain('target = [2001:db8::7]:51822');
    expect(clustermIni(preset, '2001:db8::7')).toContain('target = [2001:db8::7]:51822');
    expect(
      wgosocksClientConf('2001:db8::7', 51862, 'u', 'p', { key: 'k', masking: 'NONE' }),
    ).toContain('target = [2001:db8::7]:51862');
  });

  it('encodes non-ASCII subscription URLs for Shadowrocket without throwing', () => {
    const apps = buildSubApps({
      subUrl: 'https://пример.рф/sub/ключ',
      sId: 'ключ',
      subTitle: 'Подписка',
    });
    const rocket = apps.ios.find((a) => a.name === 'Shadowrocket');
    expect(rocket).toBeDefined();
    expect(rocket!.url.startsWith('shadowrocket://add/sub://')).toBe(true);
    const b64 = rocket!.url.slice('shadowrocket://add/sub://'.length).split('?')[0];
    expect(Buffer.from(b64, 'base64').toString('utf8')).toBe(
      'https://пример.рф/sub/ключ?flag=shadowrocket',
    );
  });
});
