let netUnitPref: 'bytes' | 'bits' = 'bytes';
let tempUnitPref: 'c' | 'f' = 'c';

export function setFormatPrefs(prefs: { netUnit?: 'bytes' | 'bits'; tempUnit?: 'c' | 'f' }) {
  if (prefs.netUnit) netUnitPref = prefs.netUnit;
  if (prefs.tempUnit) tempUnitPref = prefs.tempUnit;
}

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
  if (n === undefined || n === null || !Number.isFinite(n)) {
    return netUnitPref === 'bits' ? '0 bit/s' : '0 o/s';
  }
  if (netUnitPref === 'bits') {
    const units = ['bit/s', 'Kbit/s', 'Mbit/s', 'Gbit/s'];
    let i = 0;
    let v = Math.max(0, n) * 8;
    while (v >= 1000 && i < units.length - 1) {
      v /= 1000;
      i++;
    }
    return `${v < 10 && i > 0 ? v.toFixed(1).replace('.', ',') : Math.round(v)} ${units[i]}`;
  }
  return `${fmtBytes(n)}/s`;
}

export function fmtTemp(c: number | undefined | null, decimals = 0): string {
  if (c === undefined || c === null || !Number.isFinite(c) || c <= 0) return '—';
  if (tempUnitPref === 'f') {
    const f = (c * 9) / 5 + 32;
    return `${f.toFixed(decimals)}°F`;
  }
  return `${c.toFixed(decimals)}°C`;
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

export function fmtDuration(sec: number | undefined | null): string {
  if (sec === undefined || sec === null || !Number.isFinite(sec) || sec < 0) return '—';
  const s = Math.floor(sec);
  if (s < 60) return `${s}s`;
  if (s < 3600) {
    const m = Math.floor(s / 60);
    const rem = s % 60;
    return rem > 0 ? `${m}m ${rem}s` : `${m} min`;
  }
  if (s < 86400) {
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    return m > 0 ? `${h}h ${m}m` : `${h} h`;
  }
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  return h > 0 ? `${d}j ${h}h` : `${d} j`;
}

export function fmtDateTime(ts: number | undefined | null): string {
  if (!ts) return '—';
  return new Date(ts * 1000).toLocaleString('fr-FR', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function parseSemver(v?: string | null): [number, number, number] | null {
  if (!v) return null;
  const m = v.trim().replace(/^v/i, '').match(/^(\d+)\.(\d+)\.(\d+)/);
  if (!m) return null;
  return [Number(m[1]), Number(m[2]), Number(m[3])];
}

export function isVersionOutdated(agentVer?: string | null, hubVer?: string | null): boolean {
  const a = parseSemver(agentVer);
  const h = parseSemver(hubVer);
  if (!a || !h) return false;
  if (a[0] !== h[0]) return a[0] < h[0];
  if (a[1] !== h[1]) return a[1] < h[1];
  return a[2] < h[2];
}
