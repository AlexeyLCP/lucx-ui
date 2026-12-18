import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';

import { getSharedWebSocketClient } from '@/api/websocket';
import { keys } from '@/api/queryKeys';
import { isRecentLocalInvalidate } from '@/api/invalidationTracker';

type Handler = (payload: unknown) => void;
type InvalidateTopic = 'inbounds' | 'clients';

export function useWebSocketBridge() {
  const queryClient = useQueryClient();

  useEffect(() => {
    const client = getSharedWebSocketClient();
    const invalidateTimers = new Map<InvalidateTopic, number>();

    const onInvalidate: Handler = (payload) => {
      const p = payload as { type?: string } | undefined;
      if (!p || (p.type !== 'inbounds' && p.type !== 'clients')) return;
      const topic: InvalidateTopic = p.type;
      const existing = invalidateTimers.get(topic);
      if (existing != null) clearTimeout(existing);
      const timerId = window.setTimeout(() => {
        invalidateTimers.delete(topic);
        if (isRecentLocalInvalidate()) return;
        queryClient.invalidateQueries({ queryKey: [topic] });
      }, 200);
      invalidateTimers.set(topic, timerId);
    };

    const onOutbounds: Handler = (payload) => {
      if (!Array.isArray(payload)) return;
      queryClient.setQueryData(keys.xray.outboundsTraffic(), payload);
    };

    const onNodes: Handler = (payload) => {
      if (!Array.isArray(payload)) return;
      queryClient.setQueryData(keys.nodes.list(), payload);
    };

    const onInbounds: Handler = (payload) => {
      if (!Array.isArray(payload)) return;
      queryClient.setQueryData(keys.inbounds.slim(), payload);
    };

    client.on('invalidate', onInvalidate);
    client.on('outbounds', onOutbounds);
    client.on('nodes', onNodes);
    client.on('inbounds', onInbounds);
    client.connect();

    return () => {
      client.off('invalidate', onInvalidate);
      client.off('outbounds', onOutbounds);
      client.off('nodes', onNodes);
      client.off('inbounds', onInbounds);
      for (const timerId of invalidateTimers.values()) {
        clearTimeout(timerId);
      }
      invalidateTimers.clear();
    };
  }, [queryClient]);
}
