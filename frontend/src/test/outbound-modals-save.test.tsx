import { describe, expect, it, vi } from 'vitest';
import { act, fireEvent, screen } from '@testing-library/react';

import { sidecarOutboundsApi, type SidecarOutbound } from '@/api/sidecar-outbounds';
import { awgOutboundsApi, type AwgOutbound } from '@/api/awg-outbounds';
import { SidecarParseLinkSchema } from '@/schemas/sidecar-outbound';
import { SidecarOutboundFormModal } from '@/pages/xray/sidecar-outbounds/SidecarOutboundFormModal';
import { AwgOutboundFormModal } from '@/pages/xray/awg-outbounds/AwgOutboundFormModal';
import { Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

describe('SidecarOutboundFormModal & AwgOutboundFormModal save handling', () => {
  it('SidecarOutboundFormModal stays open on failed save and preserves advanced settings on success', async () => {
    const initialSettings = {
      socksPort: 10888,
      link: 'tt://user:pass@old.example.com:443?sni=edge.example.com',
      host: 'old.example.com',
      port: 443,
      user: 'user',
      pass: 'pass',
      sni: 'edge.example.com',
      alpn: 'h2',
      clientRandomPrefix: 'deadbeef',
      clientRandomAuthKey: 'authkey',
      mtu: 1280,
      multiplexing: 'HIGH',
      handshakeMode: 'HANDSHAKE_NO_WAIT',
      trafficPatternB64: 'YWJj',
    };
    const initial = {
      id: 7,
      protocol: 'trusttunnel' as const,
      tag: 'tt-out',
      remark: 'edge',
      enable: true,
      settings: JSON.stringify(initialSettings),
    };

    const updateSpy = vi
      .spyOn(sidecarOutboundsApi, 'update')
      .mockResolvedValueOnce(new Msg<SidecarOutbound>(false, 'validation failed', null))
      .mockResolvedValueOnce(new Msg(true, 'ok', initial));

    const onSaved = vi.fn();
    const onClose = vi.fn();

    renderWithProviders(
      <SidecarOutboundFormModal open initial={initial} onSaved={onSaved} onClose={onClose} />,
    );

    const saveBtn = document.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLElement;
    await act(async () => {
      fireEvent.click(saveBtn);
    });

    expect(updateSpy).toHaveBeenCalledTimes(1);
    expect(onSaved).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();

    // Manually edit Host; stale link must be cleared so backend does not overwrite the edit,
    // while advanced protocol fields survive intact.
    const hostInput = screen.getByDisplayValue('old.example.com');
    fireEvent.change(hostInput, { target: { value: 'new.example.com' } });

    await act(async () => {
      fireEvent.click(saveBtn);
    });

    expect(updateSpy).toHaveBeenCalledTimes(2);
    const savedPayload = updateSpy.mock.calls[1][0];
    const parsed = JSON.parse(savedPayload.settings) as Record<string, unknown>;
    expect(parsed.host).toBe('new.example.com');
    expect(parsed.link).toBe('');
    expect(parsed.sni).toBe('edge.example.com');
    expect(parsed.alpn).toBe('h2');
    expect(parsed.clientRandomPrefix).toBe('deadbeef');
    expect(parsed.clientRandomAuthKey).toBe('authkey');
    expect(parsed.mtu).toBe(1280);
    expect(parsed.multiplexing).toBe('HIGH');
    expect(parsed.handshakeMode).toBe('HANDSHAKE_NO_WAIT');
    expect(parsed.trafficPatternB64).toBe('YWJj');
    expect(parsed.socksPort).toBe(10888);
    expect(onSaved).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
    updateSpy.mockRestore();
  });

  it('SidecarOutboundFormModal clears stale protocol-specific keys when parsing a new link', async () => {
    const initial = {
      id: 8,
      protocol: 'trusttunnel' as const,
      tag: 'tt-out',
      remark: 'edge',
      enable: true,
      settings: JSON.stringify({
        link: 'tt://user:pass@old.example.com:443',
        host: 'old.example.com',
        port: 443,
        user: 'user',
        pass: 'pass',
        clientRandomPrefix: 'deadbeef',
        clientRandomAuthKey: 'old-auth',
        sni: 'old.example.com',
        legacyProtoOption: 'stale-value',
      }),
    };

    const parseSpy = vi.spyOn(sidecarOutboundsApi, 'parseLink').mockResolvedValueOnce(
      new Msg(
        true,
        'ok',
        SidecarParseLinkSchema.parse({
          protocol: 'trusttunnel',
          settings: {
            host: 'fresh.example.com',
            port: 8443,
            user: 'alice',
            pass: 'secret',
            clientRandomAuthKey: 'new-auth',
          },
        }),
      ),
    );
    const updateSpy = vi
      .spyOn(sidecarOutboundsApi, 'update')
      .mockResolvedValueOnce(new Msg(true, 'ok', initial));

    renderWithProviders(
      <SidecarOutboundFormModal open initial={initial} onSaved={vi.fn()} onClose={vi.fn()} />,
    );

    const linkBox = screen.getByDisplayValue('tt://user:pass@old.example.com:443');
    fireEvent.change(linkBox, {
      target: { value: 'tt://alice:secret@fresh.example.com:8443?auth=new-auth' },
    });

    const parseBtn = screen.getByRole('button', { name: /parse/i });
    await act(async () => {
      fireEvent.click(parseBtn);
    });
    expect(parseSpy).toHaveBeenCalledTimes(1);

    const saveBtn = document.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLElement;
    await act(async () => {
      fireEvent.click(saveBtn);
    });

    expect(updateSpy).toHaveBeenCalledTimes(1);
    const saved = JSON.parse(updateSpy.mock.calls[0][0].settings) as Record<string, unknown>;
    expect(saved.host).toBe('fresh.example.com');
    expect(saved.port).toBe(8443);
    expect(saved.clientRandomAuthKey).toBe('new-auth');
    expect(saved.clientRandomPrefix).toBe('');
    expect(saved.sni).toBe('');
    expect(saved.legacyProtoOption).toBeUndefined();

    parseSpy.mockRestore();
    updateSpy.mockRestore();
  });

  it('AwgOutboundFormModal stays open when backend returns success: false', async () => {
    const initial = {
      id: 3,
      tag: 'awg-out',
      remark: 'peer',
      enable: true,
      settings: JSON.stringify({
        privateKey: 'CKLAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEE=',
        publicKey: 'DGSYIcEKAUkA7HhzGSjxLZuV67BR3LeyU0BMLJzNVHQ=',
        address: '10.8.0.2/32',
        endpoint: '1.2.3.4:51820',
      }),
      created_at: 0,
      updated_at: 0,
    };

    const updateSpy = vi
      .spyOn(awgOutboundsApi, 'update')
      .mockResolvedValueOnce(new Msg<AwgOutbound>(false, 'invalid endpoint', null));

    const onSaved = vi.fn();
    const onClose = vi.fn();

    renderWithProviders(
      <AwgOutboundFormModal open initial={initial} onSaved={onSaved} onClose={onClose} />,
    );

    const saveBtn = document.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLElement;
    await act(async () => {
      fireEvent.click(saveBtn);
    });

    expect(updateSpy).toHaveBeenCalledTimes(1);
    expect(onSaved).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
    updateSpy.mockRestore();
  });
});
