import { screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import InboundInfoModal from '@/pages/inbounds/info/InboundInfoModal';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

const inbound = {
  id: 9,
  address: 'panel.example.com',
  port: 443,
  listen: '',
  protocol: 'qwdtt',
  remark: 'Home qWDTT',
  enable: true,
  settings: { clients: [] },
  streamSettings: { network: 'tcp', security: 'none' },
  sniffing: {},
};

describe('InboundInfoModal single-credential tunnels', () => {
  afterEach(() => vi.restoreAllMocks());

  it('shows the share URI on the inbound tab when the tunnel has no clients', async () => {
    const link = 'qwdtt://config?name=Home&peer=1.2.3.4%3A56000&pass=x';
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', [link]));

    renderWithProviders(<InboundInfoModal open onClose={vi.fn()} dbInbound={inbound} />);

    await waitFor(() => expect(screen.getByText(link)).toBeTruthy());
  });
});
