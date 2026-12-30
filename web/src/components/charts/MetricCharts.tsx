import { useEffect, useState } from 'react';
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import type { MetricPoint } from '../../lib/api';
import { fmtBps, fmtPct, fmtTime } from '../../lib/format';
import { Card } from '../ui/Primitives';

function readChartTheme() {
  if (typeof document === 'undefined') {
    return { isDark: true, accentColor: '#8b5cf6' };
  }
  const root = document.documentElement;
  const isDark = root.classList.contains('dark');
  const styles = getComputedStyle(root);
  const accentText = styles.getPropertyValue('--accent-text').trim();
  const accent500 = styles.getPropertyValue('--accent-500').trim();
  const accentColor = accentText || accent500 || '#8b5cf6';
  return { isDark, accentColor };
}

function useChartTheme() {
  const [theme, setTheme] = useState(readChartTheme);

  useEffect(() => {
    const sync = () => setTheme(readChartTheme());
    sync();
    const observer = new MutationObserver(sync);
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class', 'data-accent', 'data-bg'],
    });
    return () => observer.disconnect();
  }, []);

  return theme;
}

function ChartCard({ title, subtitle, children }: { title: string; subtitle?: string; children: React.ReactNode }) {
  return (
    <Card className="p-4">
      <div className="flex items-baseline justify-between gap-2 mb-3">
        <h3 className="text-sm font-semibold">{title}</h3>
        {subtitle && <span className="text-xs text-zinc-500 tabular-nums">{subtitle}</span>}
      </div>
      <div className="h-52 w-full min-w-0">{children}</div>
    </Card>
  );
}

export function MetricCharts({ points, range }: { points: MetricPoint[]; range: string }) {
  const { isDark, accentColor } = useChartTheme();
  const data = points.map((p) => ({
    ...p,
    label: fmtTime(p.ts, range),
  }));

  const last = points[points.length - 1];

  const tooltipContentStyle = isDark
    ? { backgroundColor: '#18181b', border: '1px solid #27272a', borderRadius: 10, fontSize: 12, color: '#f4f4f5' }
    : { backgroundColor: '#ffffff', border: '1px solid #e4e4e7', borderRadius: 10, fontSize: 12, color: '#18181b' };
  const tooltipLabelStyle = { color: isDark ? '#a1a1aa' : '#52525b', marginBottom: 2 };
  const tooltipItemStyle = { color: isDark ? '#f4f4f5' : '#18181b' };
  const gridStroke = isDark ? 'rgba(148,163,184,0.12)' : 'rgba(148,163,184,0.22)';

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <ChartCard title="Processeur (CPU)" subtitle={last ? fmtPct(last.cpu_pct) : '—'}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data}>
            <defs>
              <linearGradient id="cpuG" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor={accentColor} stopOpacity={0.35} />
                <stop offset="95%" stopColor={accentColor} stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis dataKey="label" tick={{ fontSize: 11, fill: '#71717a' }} minTickGap={28} />
            <YAxis domain={[0, 100]} tick={{ fontSize: 11, fill: '#71717a' }} unit="%" width={38} />
            <Tooltip
              contentStyle={tooltipContentStyle}
              labelStyle={tooltipLabelStyle}
              itemStyle={tooltipItemStyle}
              formatter={(v: number) => [fmtPct(v), 'CPU']}
            />
            <Area type="monotone" dataKey="cpu_pct" stroke={accentColor} strokeWidth={2} fill="url(#cpuG)" isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </ChartCard>

      <ChartCard title="Mémoire (RAM)" subtitle={last ? fmtPct(last.mem_pct) : '—'}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data}>
            <defs>
              <linearGradient id="memG" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="#06b6d4" stopOpacity={0.35} />
                <stop offset="95%" stopColor="#06b6d4" stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis dataKey="label" tick={{ fontSize: 11, fill: '#71717a' }} minTickGap={28} />
            <YAxis domain={[0, 100]} tick={{ fontSize: 11, fill: '#71717a' }} unit="%" width={38} />
            <Tooltip
              contentStyle={tooltipContentStyle}
              labelStyle={tooltipLabelStyle}
              itemStyle={tooltipItemStyle}
              formatter={(v: number) => [fmtPct(v), 'RAM']}
            />
            <Area type="monotone" dataKey="mem_pct" stroke="#06b6d4" strokeWidth={2} fill="url(#memG)" isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </ChartCard>

      <ChartCard title="Réseau (Rx / Tx)" subtitle={last ? `↓ ${fmtBps(last.net_rx_bps)} · ↑ ${fmtBps(last.net_tx_bps)}` : '—'}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data}>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis dataKey="label" tick={{ fontSize: 11, fill: '#71717a' }} minTickGap={28} />
            <YAxis tick={{ fontSize: 11, fill: '#71717a' }} tickFormatter={(v) => fmtBps(v)} width={68} />
            <Tooltip
              contentStyle={tooltipContentStyle}
              labelStyle={tooltipLabelStyle}
              itemStyle={tooltipItemStyle}
              formatter={(v: number, name: string) => [fmtBps(v), name === 'net_rx_bps' ? 'Réception' : 'Émission']}
            />
            <Area type="monotone" dataKey="net_rx_bps" stroke="#10b981" strokeWidth={2} fill="#10b981" fillOpacity={0.14} isAnimationActive={false} />
            <Area type="monotone" dataKey="net_tx_bps" stroke="#f59e0b" strokeWidth={2} fill="#f59e0b" fillOpacity={0.12} isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </ChartCard>

      <ChartCard title="Disques (Lecture / Écriture)" subtitle={last ? `R ${fmtBps(last.disk_read_bps)} · W ${fmtBps(last.disk_write_bps)}` : '—'}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data}>
            <CartesianGrid strokeDasharray="3 3" stroke={gridStroke} />
            <XAxis dataKey="label" tick={{ fontSize: 11, fill: '#71717a' }} minTickGap={28} />
            <YAxis tick={{ fontSize: 11, fill: '#71717a' }} tickFormatter={(v) => fmtBps(v)} width={68} />
            <Tooltip
              contentStyle={tooltipContentStyle}
              labelStyle={tooltipLabelStyle}
              itemStyle={tooltipItemStyle}
              formatter={(v: number, name: string) => [fmtBps(v), name === 'disk_read_bps' ? 'Lecture' : 'Écriture']}
            />
            <Area type="monotone" dataKey="disk_read_bps" stroke="#3b82f6" strokeWidth={2} fill="#3b82f6" fillOpacity={0.14} isAnimationActive={false} />
            <Area type="monotone" dataKey="disk_write_bps" stroke="#ec4899" strokeWidth={2} fill="#ec4899" fillOpacity={0.12} isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </ChartCard>
    </div>
  );
}
