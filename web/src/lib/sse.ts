import { useEffect } from 'react';
import { api, type OSUpdatesInfo, type SecurityInfo, type SystemMetrics } from './api';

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
  onOSJobLog?: (events: OSJobLogEvent[]) => void,
  onOSJobResult?: (ev: OSJobResultEvent) => void,
  onReconnect?: () => void,
) {
  useEffect(() => {
    if (!enabled) return;
    let es: EventSource | null = null;
    let closed = false;
    let hadError = false;
    let consecutiveErrors = 0;
    let timer: ReturnType<typeof setTimeout> | null = null;

    let pendingMetrics = new Map<string, LiveMetricsEvent>();
    let flushTimer: ReturnType<typeof setTimeout> | null = null;
    const flushMetrics = () => {
      flushTimer = null;
      if (closed || document.hidden || pendingMetrics.size === 0) return;
      const batch = Array.from(pendingMetrics.values());
      pendingMetrics = new Map();
      requestAnimationFrame(() => {
        if (closed) return;
        for (const ev of batch) onMetrics(ev);
      });
    };

    let pendingLogs: OSJobLogEvent[] = [];
    let logFlushTimer: ReturnType<typeof setTimeout> | null = null;
    const flushLogs = () => {
      if (logFlushTimer) {
        clearTimeout(logFlushTimer);
        logFlushTimer = null;
      }
      if (closed || pendingLogs.length === 0) return;
      const batch = pendingLogs;
      pendingLogs = [];
      onOSJobLog?.(batch);
    };

    const connect = () => {
      if (closed) return;
      es = new EventSource('/api/v1/stream', { withCredentials: true });
      es.onopen = () => {
        consecutiveErrors = 0;
        if (hadError) {
          hadError = false;
          onReconnect?.();
        }
      };
      es.addEventListener('metrics', (e: MessageEvent) => {
        try {
          const parsed = JSON.parse(e.data) as LiveMetricsEvent;
          pendingMetrics.set(parsed.agent_id, parsed);
          if (!flushTimer) {
            flushTimer = setTimeout(flushMetrics, 1500);
          }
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
          pendingLogs.push(JSON.parse(e.data) as OSJobLogEvent);
          if (!logFlushTimer) {
            logFlushTimer = setTimeout(flushLogs, 50);
          }
        } catch {
          // ignore
        }
      });
      es.addEventListener('os_job_result', (e: MessageEvent) => {
        try {
          flushLogs();
          onOSJobResult?.(JSON.parse(e.data));
        } catch {
          // ignore
        }
      });
      es.onerror = () => {
        hadError = true;
        consecutiveErrors += 1;
        es?.close();
        if (closed) return;
        const schedule = () => {
          if (closed) return;
          const delay = Math.min(30000, 3000 * Math.pow(2, Math.min(consecutiveErrors - 1, 4)));
          timer = setTimeout(connect, delay);
        };
        if (consecutiveErrors >= 2) {
          api
            .authStatus()
            .then((st) => {
              if (closed) return;
              if (!st.authenticated) {
                window.dispatchEvent(new Event('moenito:unauthorized'));
                return;
              }
              schedule();
            })
            .catch(() => schedule());
        } else {
          schedule();
        }
      };
    };

    connect();
    return () => {
      closed = true;
      if (timer) clearTimeout(timer);
      if (flushTimer) clearTimeout(flushTimer);
      if (logFlushTimer) clearTimeout(logFlushTimer);
      es?.close();
    };
  }, [enabled, onMetrics, onStatus, onOSJobLog, onOSJobResult, onReconnect]);
}
