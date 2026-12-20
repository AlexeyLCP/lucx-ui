// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { describe, expect, it } from 'vitest';

import { formValuesToWirePayload, rawOutboundToFormValues } from '@/lib/xray/outbound-form-adapter';
import type { AmneziaWGOutboundFormSettings } from '@/schemas/forms/outbound-form';
import { Wireguard } from '@/utils';

// amneziawg outbound: lossless form->wire->form; payload stays a raw row.
describe('amneziawg outbound adapter', () => {
  const wire = {
    mtu: 1380,
    secretKey: '6Nn0ZB4C1Pj3TBEsXgLv7VdmSnYXGxS+HhVBDhvGgHE=',
    address: ['10.8.0.2/32'],
    listenPort: 40001,
    jc: 5,
    jmin: 40,
    jmax: 90,
    s1: 20,
    s2: 90,
    s3: 15,
    s4: 13,
    h1: '100-800',
    h2: '900-1600',
    h3: '1700-2400',
    h4: '2500-3200',
    i1: '<r 64>',
    contentPaddingAddition: '8-40',
    randomTrailers: true,
    disableCookies: false,
    peers: [
      {
        publicKey: 'Qk9fWqDqC7LzKpYvJq0m2b1tq8eF3uY6oPpRrSsTtUu=',
        presharedKey: 'cHNo',
        allowedIPs: ['0.0.0.0/0', '::/0'],
        endpoint: '203.0.113.7:51820',
        keepAlive: 25,
      },
    ],
  };

  it('hydrates defaults when the template omits optional keys', () => {
    const values = rawOutboundToFormValues({ protocol: 'amneziawg', tag: 'awg-x' });
    expect(values.protocol).toBe('amneziawg');
    const s = values.settings as AmneziaWGOutboundFormSettings;
    expect(s.mtu).toBe(0);
    expect(s.randomTrailers).toBe(false);
    expect(s.disableCookies).toBe(true);
    expect(s.peers).toEqual([]);
    expect(values.tag).toBe('awg-x');
  });

  // A blank MTU must reach the backend absent, not pinned to 1420: the Go
  // EffectiveMTU subtracts S4 from the default only when the field is unset.
  it('leaves a defaulted MTU out of the payload so the backend derives it', () => {
    const values = rawOutboundToFormValues({ protocol: 'amneziawg', tag: 'awg-x' });
    const payload = formValuesToWirePayload(values);
    expect((payload.settings as Record<string, unknown>).mtu).toBeUndefined();
  });

  it('round-trips wire -> form -> wire losslessly', () => {
    const values = rawOutboundToFormValues({ protocol: 'amneziawg', tag: 'awg-x', settings: wire });
    const payload = formValuesToWirePayload(values);
    expect(payload.protocol).toBe('amneziawg');
    expect(payload.tag).toBe('awg-x');
    // undefined-valued optionals are dropped by JSON semantics; compare the
    // meaningful fields directly.
    expect((payload.settings as Record<string, unknown>).mtu).toBe(1380);
    expect((payload.settings as Record<string, unknown>).listenPort).toBe(40001);
    expect((payload.settings as Record<string, unknown>).i1).toBe('<r 64>');
    expect((payload.settings as Record<string, unknown>).peers).toEqual(wire.peers);
    expect((payload.settings as Record<string, unknown>).disableCookies).toBe(false);
  });

  it('omits empty optional strings and zero listenPort from the payload', () => {
    const values = rawOutboundToFormValues({ protocol: 'amneziawg', settings: wire });
    const awg = values.settings as AmneziaWGOutboundFormSettings;
    awg.i1 = '';
    awg.listenPort = 0;
    const payload = formValuesToWirePayload(values);
    const s = payload.settings as Record<string, unknown>;
    expect(s.i1).toBeUndefined();
    expect(s.listenPort).toBeUndefined();
    // always-present booleans survive so a true->false edit is diffable
    expect(s.randomTrailers).toBe(true);
  });

  it('is included in every protocol-capability gate like wireguard (non-stream, non-mux)', () => {
    const values = rawOutboundToFormValues({
      protocol: 'amneziawg',
      settings: wire,
      streamSettings: { network: 'tcp', tcpSettings: {} },
    });
    const payload = formValuesToWirePayload(values);
    // Non-stream protocol keeps only sockopt; here there is none.
    expect(payload.streamSettings).toBeUndefined();
  });

  it('does not throw when hydrating out-of-range amneziawg fields or malformed wireguard keys', () => {
    const badAwg = rawOutboundToFormValues({
      protocol: 'amneziawg',
      tag: 'awg-bad',
      settings: { ...wire, s4: 99, jc: 500 },
    });
    const awgSettings = badAwg.settings as AmneziaWGOutboundFormSettings;
    expect(awgSettings.s4).toBe(99);
    expect(awgSettings.jc).toBe(500);

    const badWg = rawOutboundToFormValues({
      protocol: 'wireguard',
      tag: 'wg-bad',
      settings: { secretKey: 'not-valid-base64!!!' },
    });
    expect((badWg.settings as { secretKey: string; pubKey: string }).pubKey).toBe('');

    const shortWg = rawOutboundToFormValues({
      protocol: 'wireguard',
      tag: 'wg-short',
      settings: { secretKey: 'AAAA' },
    });
    expect((shortWg.settings as { secretKey: string; pubKey: string }).pubKey).toBe('');
  });
});

describe('Wireguard.derivePublicKey', () => {
  it('returns empty string for invalid, short, or non-32-byte keys and derives for valid 32-byte keys', () => {
    expect(Wireguard.derivePublicKey('')).toBe('');
    expect(Wireguard.derivePublicKey(null)).toBe('');
    expect(Wireguard.derivePublicKey('not-valid-base64!!!')).toBe('');
    expect(Wireguard.derivePublicKey('AAAA')).toBe('');
    expect(Wireguard.derivePublicKey(btoa('a'.repeat(31)))).toBe('');
    expect(Wireguard.derivePublicKey(btoa('a'.repeat(33)))).toBe('');

    const privateKey = 'dwdtCnMYpX08FsFyUbJmRd9ML4frwJkqsXf7pR25LCo=';
    const publicKey = 'hSDwCYkwp1R0i33ctD73Wg2/Og0mOBr066SpjqqbTmo=';
    expect(Wireguard.derivePublicKey(privateKey)).toBe(publicKey);
    expect(Wireguard.derivePublicKey(`  ${privateKey}  `)).toBe(publicKey);
  });
});
