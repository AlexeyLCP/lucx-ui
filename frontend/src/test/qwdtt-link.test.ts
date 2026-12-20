// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { describe, it, expect } from 'vitest';
import { genQwdttLink, genOlcrtcLink, genInboundLinks, genLink } from '@/lib/xray/inbound-link';
import type { Inbound } from '@/schemas/api/inbound';

function qwdttInbound(over: Record<string, unknown> = {}): Inbound {
  return {
    protocol: 'qwdtt',
    port: 56000,
    listen: '',
    settings: {
      listenAddr: '0.0.0.0:56000',
      wgPort: 56001,
      password: 'secret',
      dns: '8.8.8.8',
      subHost: '1.2.3.4:56000',
      vkHashes: 'h1,h2',
      workers: 16,
      clientPort: 9000,
      ...((over.settings as object) || {}),
    },
    streamSettings: {},
    sniffing: {},
    ...over,
  } as unknown as Inbound;
}

describe('genQwdttLink', () => {
  it('builds qwdtt:// from subHost', () => {
    const link = genQwdttLink({ inbound: qwdttInbound(), remark: 'Home' });
    expect(link.startsWith('qwdtt://config?')).toBe(true);
    expect(link).toContain('peer=1.2.3.4%3A56000');
    expect(link).toContain('pass=secret');
    expect(link).toContain('name=Home');
    expect(link).toContain('hashes=h1%2Ch2');
    expect(link.includes('\n')).toBe(false);
    expect(link).not.toMatch(/(?:^|[\r\n])wdtt:\/\//);
  });

  it('falls back to address:port when subHost empty', () => {
    const ib = qwdttInbound({
      settings: { subHost: '', password: 'x', listenAddr: '0.0.0.0:56000' },
    });
    const link = genQwdttLink({ inbound: ib, address: '9.9.9.9', remark: 'r' });
    expect(link).toContain('peer=9.9.9.9%3A56000');
  });

  it('returns empty without password', () => {
    const ib = qwdttInbound({ settings: { password: '', subHost: '1.1.1.1:56000' } });
    expect(genQwdttLink({ inbound: ib })).toBe('');
  });

  it('genInboundLinks and genLink dispatch', () => {
    const ib = qwdttInbound();
    expect(genInboundLinks({ inbound: ib, remark: 'e2e', fallbackHostname: 'x' })).toContain(
      'qwdtt://',
    );
    expect(genLink({ inbound: ib, address: '1.2.3.4', client: {}, remark: 'e2e' })).toContain(
      'qwdtt://',
    );
  });
});

describe('genOlcrtcLink', () => {
  it('builds olcrtc://', () => {
    const ib = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      settings: {
        provider: 'jitsi',
        roomId: 'https://meet.jit.si/r',
        cryptoKey: 'a'.repeat(64),
        transport: 'datachannel',
      },
      streamSettings: {},
      sniffing: {},
    } as unknown as Inbound;
    const link = genOlcrtcLink({ inbound: ib });
    expect(link).toBe(`olcrtc://jitsi?datachannel@https://meet.jit.si/r#${'a'.repeat(64)}`);
  });

  it('builds olcrtc:// for salutejazz', () => {
    const ib = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      settings: {
        provider: 'salutejazz',
        roomId: 'https://salutejazz.ru/r',
        cryptoKey: 'a'.repeat(64),
        transport: 'datachannel',
      },
      streamSettings: {},
      sniffing: {},
    } as unknown as Inbound;
    expect(genOlcrtcLink({ inbound: ib })).toBe(
      `olcrtc://salutejazz?datachannel@https://salutejazz.ru/r#${'a'.repeat(64)}`,
    );
  });

  it('builds olcrtc:// for dion and ktalk', () => {
    const key = 'a'.repeat(64);
    const dion = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      settings: {
        provider: 'dion',
        roomId: 'https://dion.vc/event/abc-def-ghi',
        cryptoKey: key,
        transport: 'vp8channel',
        vp8Fps: 60,
        vp8Batch: 64,
      },
      streamSettings: {},
      sniffing: {},
    } as unknown as Inbound;
    expect(genOlcrtcLink({ inbound: dion })).toBe(
      `olcrtc://dion?vp8channel<vp8-fps=60&vp8-batch=64>@https://dion.vc/event/abc-def-ghi#${key}`,
    );

    const ktalk = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      settings: {
        provider: 'ktalk',
        roomId: 'https://acme.ktalk.ru/room',
        cryptoKey: key,
        transport: 'datachannel',
      },
      streamSettings: {},
      sniffing: {},
    } as unknown as Inbound;
    expect(genOlcrtcLink({ inbound: ktalk })).toBe(
      `olcrtc://ktalk?datachannel@https://acme.ktalk.ru/room#${key}`,
    );

    const vkteams = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      settings: {
        provider: 'vkteams',
        roomId: 'https://calls.myteam.mail.ru/join/abc123',
        cryptoKey: key,
        transport: 'vp8channel',
        vp8Fps: 30,
        vp8Batch: 64,
      },
      streamSettings: {},
      sniffing: {},
    } as unknown as Inbound;
    expect(genOlcrtcLink({ inbound: vkteams })).toBe(
      `olcrtc://vkteams?vp8channel<vp8-fps=30&vp8-batch=64>@https://calls.myteam.mail.ru/join/abc123#${key}`,
    );
  });

  it('builds seichannel and videochannel payloads', () => {
    const key = 'a'.repeat(64);
    const base = {
      protocol: 'olcrtc',
      port: 0,
      listen: '',
      streamSettings: {},
      sniffing: {},
    };
    const sei = genOlcrtcLink({
      inbound: {
        ...base,
        settings: {
          provider: 'jitsi',
          roomId: 'r',
          cryptoKey: key,
          transport: 'seichannel',
          seiFps: 30,
          seiBatch: 64,
          seiFrag: 900,
          seiAck: 2000,
        },
      } as unknown as Inbound,
    });
    expect(sei).toBe(`olcrtc://jitsi?seichannel<fps=30&batch=64&frag=900&ack-ms=2000>@r#${key}`);
    const video = genOlcrtcLink({
      inbound: {
        ...base,
        settings: {
          provider: 'telemost',
          roomId: 'r',
          cryptoKey: key,
          transport: 'videochannel',
          videoW: 1080,
          videoH: 1080,
          videoFps: 30,
          videoCodec: 'qrcode',
        },
      } as unknown as Inbound,
    });
    expect(video).toBe(
      `olcrtc://telemost?videochannel<video-w=1080&video-h=1080&video-fps=30&video-codec=qrcode>@r#${key}`,
    );
  });
});
