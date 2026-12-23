import { useEffect } from 'react';
import type { OSUpdatesInfo, SystemMetrics } from './api';

export interface LiveMetricsEvent {
  agent_id: string;
  status: 'online' | 'offline';
  ts: number;
  system?: SystemMetrics;
  extensions?: { os_updates?: OSUpdatesInfo; [key: string]: unknown };
  containers?: number;
}

export function useLiveStream(
  enabled: boolean,
  onMetrics: (ev: LiveMetricsEvent) => void,
  onStatus?: (ev: { agent_id: string; status: 'online' | 'offline'; ts: number }) => void,
) {
  useEffect(() => {
    if (!enabled) return;
    let es: EventSource | null = null;
    let closed = false;
    let timer: ReturnType<typeof setTimeout> | null = null;

    const connect = () => {
      if (closed) return;
      es = new EventSource('/api/v1/stream', { withCredentials: true });
      es.addEventListener('metrics', (e: MessageEvent) => {
        try {
          onMetrics(JSON.parse(e.data));
        } catch {
          // ignore malformed frame
        }
      });
      es.addEventListener('status', (e: MessageEvent) => {
        try {
          onStatus?.(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.onerror = () => {
        es?.close();
        if (!closed) {
          timer = setTimeout(connect, 3000);
        }
      };
    };

    connect();
    return () => {
      closed = true;
      if (timer) clearTimeout(timer);
      es?.close();
    };
  }, [enabled, onMetrics, onStatus]);
}
