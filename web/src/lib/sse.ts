import { useEffect } from 'react';
import type { OSUpdatesInfo, SecurityInfo, SystemMetrics } from './api';

export interface LiveMetricsEvent {
  agent_id: string;
  status: 'online' | 'offline';
  ts: number;
  system?: SystemMetrics;
  extensions?: { os_updates?: OSUpdatesInfo; security?: SecurityInfo; [key: string]: unknown };
  containers?: number;
}

export interface OSJobLogEvent {
  agent_id: string;
  job_id: string;
  line: string;
  ts: number;
}

export interface OSJobResultEvent {
  agent_id: string;
  job_id: string;
  status: 'ok' | 'error';
  error?: string;
  duration_ms: number;
  os_updates?: OSUpdatesInfo;
  security?: SecurityInfo;
  ts: number;
}

export function useLiveStream(
  enabled: boolean,
  onMetrics: (ev: LiveMetricsEvent) => void,
  onStatus?: (ev: { agent_id: string; status: 'online' | 'offline'; ts: number }) => void,
  onOSJobLog?: (ev: OSJobLogEvent) => void,
  onOSJobResult?: (ev: OSJobResultEvent) => void,
  onReconnect?: () => void,
) {
  useEffect(() => {
    if (!enabled) return;
    let es: EventSource | null = null;
    let closed = false;
    let hadError = false;
    let timer: ReturnType<typeof setTimeout> | null = null;

    const connect = () => {
      if (closed) return;
      es = new EventSource('/api/v1/stream', { withCredentials: true });
      es.onopen = () => {
        if (hadError) {
          hadError = false;
          onReconnect?.();
        }
      };
      es.addEventListener('metrics', (e: MessageEvent) => {
        try {
          onMetrics(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.addEventListener('status', (e: MessageEvent) => {
        try {
          onStatus?.(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.addEventListener('os_job_log', (e: MessageEvent) => {
        try {
          onOSJobLog?.(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.addEventListener('os_job_result', (e: MessageEvent) => {
        try {
          onOSJobResult?.(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.onerror = () => {
        hadError = true;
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
  }, [enabled, onMetrics, onStatus, onOSJobLog, onOSJobResult, onReconnect]);
}
