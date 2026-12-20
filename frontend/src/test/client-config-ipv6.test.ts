import { describe, expect, it } from 'vitest';
import { buildAwgClientConfig, buildWireguardClientConfig } from '@/pages/clients/wireguardConfig';
import { buildAmneziaWGClientConfig } from '@/pages/clients/amneziawgConfig';
import type { ClientRecord, InboundOption } from '@/hooks/useClients';

const sampleClient = {
  id: 1,
  email: 'ipv6-user',
  privateKey: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=',
  publicKey: 'BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=',
  allowedIPs: '10.0.0.2/32',
  inboundIds: [1],
} as unknown as ClientRecord;

describe('client config IPv6 endpoint bracketing', () => {
  it.each(['2001:db8::10', '[2001:db8::10]'])('formats WireGuard endpoint %s', (host) => {
    const inbound = {
      id: 1,
      tag: 'wg-in',
      protocol: 'wireguard',
      port: 51820,
      wgPublicKey: 'CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC=',
    } as unknown as InboundOption;

    const conf = buildWireguardClientConfig(sampleClient, inbound, host, '', '', {
      dest: host,
      port: 51820,
      remark: '',
      forceTls: 'same',
    });
    expect(conf).toContain('Endpoint = [2001:db8::10]:51820');
  });

  it('brackets bare IPv6 host in buildAwgClientConfig', () => {
    const inbound = {
      id: 2,
      tag: 'awg-in',
      protocol: 'awg',
      port: 51821,
      awgPublicKey: 'CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC=',
    } as unknown as InboundOption;

    const conf = buildAwgClientConfig(sampleClient, inbound, '2001:db8::20', '', undefined, {
      dest: '2001:db8::20',
      port: 51821,
      remark: '',
      forceTls: 'same',
    });
    expect(conf).toContain('Endpoint = [2001:db8::20]:51821');
  });

  it('brackets bare IPv6 host in buildAmneziaWGClientConfig', () => {
    const inbound = {
      id: 3,
      tag: 'amnezia-in',
      protocol: 'amneziawg',
      port: 51822,
      awgServer: {
        publicKey: 'CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC=',
        mtu: 1420,
      },
    } as unknown as InboundOption;

    const conf = buildAmneziaWGClientConfig(sampleClient, inbound, '2001:db8::30', '', '', {
      dest: '2001:db8::30',
      port: 51822,
      remark: '',
      forceTls: 'same',
    });
    expect(conf).toContain('Endpoint = [2001:db8::30]:51822');
  });
});
