import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, renderHook, screen, waitFor } from '@testing-library/react';

import { useInboundFallbacks } from '@/pages/inbounds/form/useInboundFallbacks';
import SystemHistoryModal from '@/pages/index/SystemHistoryModal';
import VpnConfBlock from '@/pages/sub/VpnConfBlock';
import { HttpUtil, Msg } from '@/utils';
import type { Status } from '@/models/status';

import { renderWithProviders } from './test-utils';

const vpnConfFromLinkMock = vi.fn<(link: string) => Promise<string>>();

vi.mock('@/lib/awg/vpnuri', () => ({
  vpnConfFromLink: (link: string) => vpnConfFromLinkMock(link),
}));

vi.mock('@/components/viz', () => ({
  Sparkline: ({ data }: { data: number[] }) => (
    <div data-testid="sparkline" data-points={JSON.stringify(data)} />
  ),
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe('async cancellation and stale-response guards (#39)', () => {
  afterEach(() => {
    vi.useRealTimers();
    cleanup();
    vi.restoreAllMocks();
    vpnConfFromLinkMock.mockReset();
  });

  it('useInboundFallbacks ignores stale response after switching inbounds', async () => {
    const firstReq = deferred<Msg>();
    const secondReq = deferred<Msg>();
    vi.spyOn(HttpUtil, 'get').mockImplementation((url: string) => {
      if (url.includes('/inbounds/1/fallbacks')) return firstReq.promise;
      return secondReq.promise;
    });

    const { result } = renderHook(() => useInboundFallbacks(null, []));

    let p1!: Promise<void>;
    let p2!: Promise<void>;
    act(() => {
      p1 = result.current.loadFallbacks(1);
      p2 = result.current.loadFallbacks(2);
    });

    await act(async () => {
      secondReq.resolve(new Msg(true, '', [{ childId: 20, dest: '2000', name: 'second' }]));
      await p2;
    });
    expect(result.current.fallbacks).toHaveLength(1);
    expect(result.current.fallbacks[0].dest).toBe('2000');

    // Now the stale response for inbound #1 resolves — it must be ignored.
    await act(async () => {
      firstReq.resolve(new Msg(true, '', [{ childId: 10, dest: '1000', name: 'stale' }]));
      await p1;
    });
    expect(result.current.fallbacks).toHaveLength(1);
    expect(result.current.fallbacks[0].dest).toBe('2000');
  });

  it('SystemHistoryModal advances when each slow poll finishes after the next starts', async () => {
    vi.useFakeTimers();
    const pending: Array<ReturnType<typeof deferred<Msg>>> = [];
    vi.spyOn(HttpUtil, 'get').mockImplementation(() => {
      const request = deferred<Msg>();
      pending.push(request);
      return request.promise;
    });
    renderWithProviders(<SystemHistoryModal open status={{} as Status} onClose={vi.fn()} />);
    for (const [index, value] of [11, 22, 33].entries()) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2000);
      });
      expect(pending).toHaveLength(index + 2);
      await act(async () => {
        pending[index].resolve(new Msg(true, '', [{ t: 1700000000 + index * 2, v: value }]));
      });
      expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe(
        JSON.stringify([value]),
      );
    }
  });

  it('SystemHistoryModal keeps a newer response when an older poll finishes last', async () => {
    vi.useFakeTimers();
    const first = deferred<Msg>();
    const second = deferred<Msg>();
    vi.spyOn(HttpUtil, 'get')
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    renderWithProviders(<SystemHistoryModal open status={{} as Status} onClose={vi.fn()} />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
      second.resolve(new Msg(true, '', [{ t: 1700000002, v: 22 }]));
    });
    expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe('[22]');
    await act(async () => {
      first.resolve(new Msg(true, '', [{ t: 1700000000, v: 11 }]));
    });
    expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe('[22]');
  });

  it('SystemHistoryModal discards stale polling responses after tab switch', async () => {
    vi.useFakeTimers();
    const cpuPoll = deferred<Msg>();
    let cpuCalls = 0;
    vi.spyOn(HttpUtil, 'get').mockImplementation((url: string) => {
      if (url.includes('/history/cpu/')) {
        cpuCalls += 1;
        if (cpuCalls === 1) {
          return Promise.resolve(new Msg(true, '', [{ t: 1700000000, v: 11 }]));
        }
        return cpuPoll.promise;
      }
      if (url.includes('/history/mem/')) {
        return Promise.resolve(new Msg(true, '', [{ t: 1700000010, v: 77 }]));
      }
      if (url.includes('/history/swap/')) {
        return Promise.resolve(new Msg(true, '', [{ t: 1700000010, v: 5 }]));
      }
      return Promise.resolve(new Msg(true, '', []));
    });

    renderWithProviders(<SystemHistoryModal open status={{} as Status} onClose={vi.fn()} />);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(cpuCalls).toBe(1);
    expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe('[11]');

    // Advance past the 2000ms poll interval so the in-flight cpuPoll actually fires.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(cpuCalls).toBe(2);

    // Switch tab to Memory / RAM while cpuPoll is still in flight.
    const tabs = screen.getAllByRole('tab');
    expect(tabs.length).toBeGreaterThan(1);
    await act(async () => {
      fireEvent.click(tabs[1]);
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(HttpUtil.get).toHaveBeenCalledWith(expect.stringContaining('/history/mem/'));
    expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe('[77]');

    // Resolve the stale cpuPoll promise — it must not overwrite the active Memory chart data.
    await act(async () => {
      cpuPoll.resolve(new Msg(true, '', [{ t: 1700000005, v: 99 }]));
      await Promise.resolve();
    });

    expect(tabs[1].getAttribute('aria-selected')).toBe('true');
    expect(screen.getByTestId('sparkline').getAttribute('data-points')).toBe('[77]');
  });

  it('VpnConfBlock clears stale config on link change and handles errors', async () => {
    const secondDecode = deferred<string>();
    vpnConfFromLinkMock
      .mockResolvedValueOnce('[Interface]\n# first-peer\nPrivateKey = aaa')
      .mockReturnValueOnce(secondDecode.promise)
      .mockRejectedValueOnce(new Error('corrupt link'));

    const { rerender, container } = renderWithProviders(
      <VpnConfBlock link="vpn://first" rowTitle="row" label="AWG-FIRST" />,
    );

    await waitFor(() => expect(container.textContent).toContain('AWG-FIRST'));

    // While the second link is still decoding, the first link's config must be hidden.
    rerender(<VpnConfBlock link="vpn://second" rowTitle="row" label="AWG-FIRST" />);
    expect(container.textContent).not.toContain('AWG-FIRST');

    // Resolving to empty keeps it hidden.
    await act(async () => {
      secondDecode.resolve('');
      await Promise.resolve();
    });
    expect(container.textContent).not.toContain('AWG-FIRST');

    // Rejected decode does not leak an unhandled rejection or render stale content.
    rerender(<VpnConfBlock link="vpn://broken" rowTitle="row" label="AWG-FIRST" />);
    await waitFor(() => expect(vpnConfFromLinkMock).toHaveBeenCalledTimes(3));
    expect(container.textContent).not.toContain('AWG-FIRST');
  });
});
