import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { QueryClient } from '@tanstack/react-query';

import RuleFormModal from '@/pages/xray/routing/RuleFormModal';
import { HttpUtil, Msg } from '@/utils';

import { listSelectOptions, renderWithProviders } from './test-utils';

describe('RuleFormModal numeric fields and IPv6 host CIDR (#37)', () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('coerces numeric port, sourcePort, and vlessRoute so editing and saving succeeds', async () => {
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', []));
    const onConfirm = vi.fn();
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 } },
    });

    renderWithProviders(
      <RuleFormModal
        open
        rule={{
          type: 'field',
          port: 443,
          sourcePort: 5353,
          vlessRoute: 100,
          outboundTag: 'direct',
        }}
        inboundTags={[]}
        outboundTags={['direct']}
        balancerTags={[]}
        onClose={vi.fn()}
        onConfirm={onConfirm}
      />,
      { queryClient },
    );

    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }));

    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onConfirm.mock.calls[0][0]).toMatchObject({
      port: '443',
      sourcePort: '5353',
      vlessRoute: '100',
      outboundTag: 'direct',
    });

    await queryClient.cancelQueries();
    queryClient.clear();
  });

  it('appends /128 rather than /32 to bare IPv6 tunnel hosts', async () => {
    vi.spyOn(HttpUtil, 'get').mockImplementation(async (url) => {
      if (String(url).includes('inbounds/options')) {
        return new Msg(true, '', [{ id: 1, protocol: 'awg', tag: 'awg-1' }]);
      }
      if (String(url).includes('clients/routingSuggestions')) {
        return new Msg(true, '', {
          clients: [{ email: 'v6peer', inboundIds: [1], allowedIPs: '10.8.0.2, fd86::2' }],
        });
      }
      return new Msg(true, '', []);
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });

    renderWithProviders(
      <RuleFormModal
        open
        rule={{
          type: 'field',
          sourceIP: ['fd86::2'],
          outboundTag: 'direct',
        }}
        inboundTags={[]}
        outboundTags={['direct']}
        balancerTags={[]}
        onClose={vi.fn()}
        onConfirm={vi.fn()}
      />,
      { queryClient },
    );

    await waitFor(() =>
      expect(queryClient.getQueryData(['routing', 'clientPickList', ''])).toHaveLength(1),
    );
    await waitFor(() => expect(queryClient.getQueryData(['inbounds', 'options'])).toBeTruthy());

    const labels = listSelectOptions('clientPick');
    expect(labels).toContain('v6peer · AWG · 10.8.0.2/32');
    expect(labels).toContain('v6peer · AWG · fd86::2/128');
    expect(labels).not.toContain('v6peer · AWG · fd86::2/32');

    await queryClient.cancelQueries();
    queryClient.clear();
  });
});
