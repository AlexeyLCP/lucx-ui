import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';

import { getSharedWebSocketClient } from '@/api/websocket';
import { useWebSocketBridge } from '@/api/websocketBridge';

type ListenerMap = { listeners: Map<string, Set<(payload: unknown) => void>> };

describe('WebSocket per-topic debounce & CSRF 403 refresh race (#38)', () => {
  describe('useWebSocketBridge independent invalidation timers', () => {
    let originalWS: typeof WebSocket;

    beforeEach(() => {
      vi.useFakeTimers();
      originalWS = globalThis.WebSocket;
      class FakeWebSocket {
        static readonly CONNECTING = 0;
        static readonly OPEN = 1;
        static readonly CLOSING = 2;
        static readonly CLOSED = 3;
        readyState = FakeWebSocket.CONNECTING;
        addEventListener() {}
        removeEventListener() {}
        close() {}
        send() {}
      }
      globalThis.WebSocket = FakeWebSocket as unknown as typeof WebSocket;
    });

    afterEach(() => {
      vi.useRealTimers();
      globalThis.WebSocket = originalWS;
    });

    it('invalidates both inbounds and clients when both events arrive within 200ms', () => {
      const queryClient = new QueryClient();
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
      );

      const { unmount } = renderHook(() => useWebSocketBridge(), { wrapper });

      const client = getSharedWebSocketClient() as unknown as ListenerMap;
      const handlers = client.listeners.get('invalidate');
      expect(handlers && handlers.size).toBeGreaterThan(0);

      for (const h of handlers ?? []) h({ type: 'inbounds' });
      vi.advanceTimersByTime(50);
      for (const h of handlers ?? []) h({ type: 'clients' });

      vi.advanceTimersByTime(250);

      const invalidatedKeys = invalidateSpy.mock.calls.map(
        (call) => (call[0] as { queryKey?: string[] })?.queryKey,
      );
      expect(invalidatedKeys).toContainEqual(['inbounds']);
      expect(invalidatedKeys).toContainEqual(['clients']);

      unmount();
    });
  });

  describe('http-init CSRF 403 race protection', () => {
    let fetchMock: ReturnType<typeof vi.fn>;

    beforeEach(() => {
      vi.resetModules();
      document.head.innerHTML = '<meta name="csrf-token" content="stale-meta-tok">';
      delete (window as { X_UI_BASE_PATH?: string }).X_UI_BASE_PATH;
      fetchMock = vi.fn();
      vi.stubGlobal('fetch', fetchMock);
    });

    afterEach(() => {
      vi.unstubAllGlobals();
    });

    it('coalesces CSRF refresh on 403 and prevents concurrent requests from reusing stale meta token', async () => {
      const http = await import('@/api/http-init');
      http.setupHttp();

      let resolveCsrf!: (res: Response) => void;
      const csrfDeferred = new Promise<Response>((resolve) => {
        resolveCsrf = resolve;
      });
      let csrfCalls = 0;
      let refreshStarted!: () => void;
      const refreshing = new Promise<void>((resolve) => {
        refreshStarted = resolve;
      });
      const postTokens: string[] = [];

      fetchMock.mockImplementation((url: string, init?: RequestInit) => {
        if (url.endsWith('/csrf-token')) {
          csrfCalls += 1;
          refreshStarted();
          return csrfDeferred;
        }
        const tok = new Headers(init?.headers).get('X-CSRF-Token') ?? '';
        postTokens.push(tok);
        if (tok === 'stale-meta-tok') {
          return Promise.resolve(new Response('', { status: 403 }));
        }
        return Promise.resolve(
          new Response(JSON.stringify({ success: true, obj: {} }), {
            status: 200,
            headers: { 'content-type': 'application/json' },
          }),
        );
      });

      // First POST triggers 403 with stale-meta-tok and starts a single /csrf-token fetch.
      const req1 = http.httpRequest('POST', '/panel/api/a', { x: 1 });
      await refreshing;

      // Second POST starts while /csrf-token is still in flight — must await the
      // in-flight refresh instead of re-reading stale-meta-tok from <meta>.
      const req2 = http.httpRequest('POST', '/panel/api/b', { x: 2 });

      resolveCsrf(
        new Response(JSON.stringify({ success: true, obj: 'fresh-tok-2' }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        }),
      );

      const [r1, r2] = await Promise.all([req1, req2]);
      expect(r1.ok).toBe(true);
      expect(r2.ok).toBe(true);
      expect(csrfCalls).toBe(1);
      // Only req1's initial attempt used stale-meta-tok; req1's retry and req2 both used fresh-tok-2.
      expect(postTokens).toEqual(['stale-meta-tok', 'fresh-tok-2', 'fresh-tok-2']);
      expect(document.querySelector('meta[name="csrf-token"]')?.getAttribute('content')).toBe(
        'fresh-tok-2',
      );
    });
  });
});
