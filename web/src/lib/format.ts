export function fmtBytes(n: number | undefined | null): string {
  if (n === undefined || n === null || !Number.isFinite(n)) return '—';
  const units = ['o', 'Ko', 'Mo', 'Go', 'To'];
  let i = 0;
  let v = Math.max(0, n);
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v < 10 && i > 0 ? v.toFixed(1).replace('.', ',') : Math.round(v)} ${units[i]}`;
}

export function fmtBps(n: number | undefined | null): string {
  if (n === undefined || n === null || !Number.isFinite(n)) return '0 o/s';
  return `${fmtBytes(n)}/s`;
}

export function fmtPct(n: number | undefined | null): string {
  if (n === undefined || n === null || !Number.isFinite(n)) return '—';
  return `${n < 10 ? n.toFixed(1).replace('.', ',') : Math.round(n)} %`;
}

export function fmtUptime(sec: number | undefined | null): string {
  if (!sec || sec <= 0) return '—';
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}j ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m} min`;
}

export function fmtTime(ts: number, range: string): string {
  const d = new Date(ts * 1000);
  if (range === '1h' || range === '24h') {
    return d.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
  }
  return d.toLocaleDateString('fr-FR', { day: '2-digit', month: 'short', hour: '2-digit' });
}

export function fmtAgo(ts: number | undefined | null): string {
  if (!ts) return 'jamais';
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - ts);
  if (diff < 60) return `il y a ${diff}s`;
  if (diff < 3600) return `il y a ${Math.floor(diff / 60)} min`;
  if (diff < 86400) return `il y a ${Math.floor(diff / 3600)} h`;
  return `il y a ${Math.floor(diff / 86400)} j`;
}
