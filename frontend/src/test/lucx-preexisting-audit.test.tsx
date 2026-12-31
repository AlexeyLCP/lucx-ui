import { fireEvent, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeAll, describe, expect, it, vi } from 'vitest';

import ClientQrModal from '@/pages/clients/ClientQrModal';
import PluginManagerPage from '@/pages/plugins/PluginManagerPage';
import { canEnableSniffing } from '@/lib/xray/protocol-capabilities';
import type { ClientRecord, InboundOption } from '@/hooks/useClients';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

vi.mock('@/pages/inbounds/qr', () => ({
  QrPanel: ({ value }: { value: string }) => <div data-testid="qr-panel-value">{value}</div>,
}));

vi.mock('@/api/queries/useAllSettings', () => ({
  useAllSettings: () => ({ allSetting: {} }),
}));

beforeAll(async () => {
  const { readyI18n } = await import('@/i18n/react');
  await readyI18n('panel');
});

const WG_CLIENT: ClientRecord = {
  id: 1,
  email: 'alice@example.com',
  subId: 'alpha',
  inboundIds: [7],
  privateKey: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=',
  allowedIPs: '10.0.0.2/32',
};

const WG_INBOUND: InboundOption = {
  id: 7,
  enable: true,
  port: 51820,
  protocol: 'wireguard',
  remark: 'wg',
  ssMethod: '',
  tag: 'wg',
  tlsFlowCapable: false,
  wgPublicKey: 'BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=',
  nodeAddress: 'vpn.example.com',
  wgObfuscation: JSON.stringify({
    enabled: true,
    blockDirectPort: false,
    presets: [
      {
        id: 'p1',
        name: 'media',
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
      },
    ],
  }),
};

describe('pre-existing LucX audit bugs', () => {
  it('keeps obfuscated WireGuard QR panels when subscriptions are off', () => {
    renderWithProviders(
      <MemoryRouter>
        <ClientQrModal
          open
          client={WG_CLIENT}
          inboundsById={{ 7: WG_INBOUND }}
          subSettings={{
            enable: false,
            subURI: '',
            subJsonURI: '',
            subJsonEnable: false,
            publicHost: 'share.example.com',
          }}
          onOpenChange={() => {}}
        />
      </MemoryRouter>,
    );

    expect(screen.queryByText(/No shareable links/i)).toBeNull();
    expect(screen.getAllByText(/phobos:\/\//).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/target = vpn.example.com:51822/).length).toBeGreaterThan(0);
  });

  it('does not treat telemt or wgosocks as sniffing-capable', () => {
    expect(canEnableSniffing({ protocol: 'telemt' })).toBe(false);
    expect(canEnableSniffing({ protocol: 'wgosocks' })).toBe(false);
  });

  it('opens the plugin link dialog without navigating to #', async () => {
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', []));
    renderWithProviders(
      <MemoryRouter initialEntries={['/plugins']}>
        <PluginManagerPage />
      </MemoryRouter>,
    );

    const button = await screen.findByRole('button', {
      name: /install by link|Install from link/i,
    });
    expect(button.getAttribute('href')).toBeNull();
    fireEvent.click(button);
    expect(await screen.findByRole('dialog')).toBeTruthy();
  });
});
