import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Bell,
  Check,
  CheckCircle2,
  ExternalLink,
  Globe,
  Lock,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  ShieldAlert,
  Trash2,
  X,
  XCircle,
} from 'lucide-react';
import { api, type HTTPProbe } from '../lib/api';
import { fmtAgo, fmtDateTime } from '../lib/format';
import { Badge, Button, Card, Input } from '../components/ui/Primitives';

interface ProbeDraft {
  name: string;
  url: string;
  intervalSec: string;
  timeoutSec: string;
  expectedStatus: string;
  tlsWarnDays: string;
  enabled: boolean;
}

export function ProbesPage({ onOpenAlerts }: { onOpenAlerts?: () => void }) {
  const [probes, setProbes] = useState<HTTPProbe[]>([]);
  const [loading, setLoading] = useState(false);
  const [checkingId, setCheckingId] = useState<string | null>(null);
  const [testFeedback, setTestFeedback] = useState<{ id: string; ok: boolean; text: string } | null>(null);
  const testFeedbackTimer = useRef<number | null>(null);
  const [error, setError] = useState('');

  // Formulaire de création
  const [name, setName] = useState('');
  const [url, setUrl] = useState('https://');
  const [intervalSec, setIntervalSec] = useState('60');
  const [timeoutSec, setTimeoutSec] = useState('10');
  const [expectedStatus, setExpectedStatus] = useState('200');
  const [tlsWarnDays, setTlsWarnDays] = useState('14');

  // Édition inline
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<ProbeDraft | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listProbes();
      setProbes(res.probes || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de charger les sondes');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), 15000);
    return () => {
      clearInterval(id);
      if (testFeedbackTimer.current !== null) {
        window.clearTimeout(testFeedbackTimer.current);
      }
    };
  }, [load]);

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      await api.createProbe({
        name: name.trim(),
        url: url.trim(),
        interval_sec: Math.max(15, Number(intervalSec) || 60),
        timeout_sec: Math.max(2, Number(timeoutSec) || 10),
        expected_status: Math.max(0, Number(expectedStatus) || 0),
        tls_warn_days: Math.max(0, Number(tlsWarnDays) || 14),
      });
      setName('');
      setUrl('https://');
      await load();
      setTimeout(() => void load(), 2000);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de créer la sonde');
    }
  };

  const startEdit = (p: HTTPProbe) => {
    setConfirmDeleteId(null);
    setEditingId(p.id);
    setEditDraft({
      name: p.name,
      url: p.url,
      intervalSec: String(p.interval_sec),
      timeoutSec: String(p.timeout_sec),
      expectedStatus: String(p.expected_status),
      tlsWarnDays: String(p.tls_warn_days),
      enabled: p.enabled,
    });
  };

  const saveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingId || !editDraft) return;
    setError('');
    try {
      await api.updateProbe(editingId, {
        name: editDraft.name.trim(),
        url: editDraft.url.trim(),
        interval_sec: Math.max(15, Number(editDraft.intervalSec) || 60),
        timeout_sec: Math.max(2, Number(editDraft.timeoutSec) || 10),
        expected_status: Math.max(0, Number(editDraft.expectedStatus) || 0),
        tls_warn_days: Math.max(0, Number(editDraft.tlsWarnDays) || 14),
        enabled: editDraft.enabled,
      });
      setEditingId(null);
      setEditDraft(null);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de mettre à jour la sonde');
    }
  };

  const toggleProbe = async (p: HTTPProbe) => {
    setError('');
    try {
      await api.updateProbe(p.id, {
        name: p.name,
        url: p.url,
        interval_sec: p.interval_sec,
        timeout_sec: p.timeout_sec,
        expected_status: p.expected_status,
        tls_warn_days: p.tls_warn_days,
        enabled: !p.enabled,
      });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de modifier la sonde');
    }
  };

  const removeProbe = async (id: string) => {
    setError('');
    try {
      await api.deleteProbe(id);
      setConfirmDeleteId(null);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer la sonde');
    }
  };

  const checkNow = async (id: string) => {
    setCheckingId(id);
    setError('');
    if (testFeedbackTimer.current !== null) {
      window.clearTimeout(testFeedbackTimer.current);
      testFeedbackTimer.current = null;
    }
    try {
      const updated = await api.checkProbeNow(id);
      await load();
      const now = Math.floor(Date.now() / 1000);
      const ok = updated.last_status === 'up';
      let text: string;
      if (ok) {
        const parts = [`HTTP ${updated.last_code}`, `${updated.last_latency_ms} ms`];
        if (updated.tls_expiry_at) {
          const days = Math.floor((updated.tls_expiry_at - now) / 86400);
          parts.push(days >= 0 ? `SSL ${days}j` : 'SSL expiré');
        }
        text = `Test réussi · ${parts.join(' · ')}`;
      } else {
        text = `Échec du test · ${updated.last_error || (updated.last_code > 0 ? `HTTP ${updated.last_code}` : 'Hors ligne')}`;
      }
      setTestFeedback({ id, ok, text });
      testFeedbackTimer.current = window.setTimeout(() => {
        setTestFeedback((cur) => (cur?.id === id ? null : cur));
      }, 6000);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Échec du test');
    } finally {
      setCheckingId(null);
    }
  };

  const nowSec = Math.floor(Date.now() / 1000);
  const upCount = probes.filter((p) => p.enabled && p.last_status === 'up').length;
  const downCount = probes.filter((p) => p.enabled && p.last_status === 'down').length;
  const tlsWarnCount = probes.filter((p) => {
    if (!p.tls_expiry_at || p.tls_warn_days <= 0) return false;
    return Math.floor((p.tls_expiry_at - nowSec) / 86400) <= p.tls_warn_days;
  }).length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Sondes HTTP & SSL</h1>
          <p className="text-sm text-zinc-500 mt-0.5">
            Surveillez la disponibilité, le temps de réponse et l’expiration des certificats TLS de vos services web.
          </p>
        </div>
        <div className="flex items-center gap-2">
          {onOpenAlerts && (
            <Button size="sm" variant="default" onClick={onOpenAlerts}>
              <Bell className="h-3.5 w-3.5" />
              Règles d’alerte
            </Button>
          )}
          <Button size="sm" variant="default" disabled={loading} onClick={() => void load()}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Actualiser
          </Button>
        </div>
      </div>

      <div className="rounded-xl border border-violet-500/20 bg-violet-500/5 px-4 py-2.5 text-xs text-zinc-600 dark:text-zinc-300 flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-2">
          <Bell className="h-3.5 w-3.5 text-violet-500 shrink-0" />
          <span>
            <strong>Notifications automatiques :</strong> chaque sonde active alerte en cas de coupure (HTTP), retour en ligne ou certificat SSL expirant. Pour ajuster le délai avant alerte ou surveiller la latence, créez une règle ciblant une sonde dans <strong>Alertes</strong>.
          </span>
        </span>
      </div>

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-600 dark:text-red-400 flex items-center justify-between gap-2">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')} className="hover:text-red-500">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Synthèse */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Card className="p-3.5 flex items-center gap-3">
          <div className="h-9 w-9 rounded-lg bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
            <Globe className="h-4 w-4" />
          </div>
          <div>
            <div className="text-[11px] text-zinc-500">Sondes</div>
            <div className="text-sm font-bold tabular-nums">{probes.length}</div>
          </div>
        </Card>
        <Card className="p-3.5 flex items-center gap-3">
          <div className="h-9 w-9 rounded-lg bg-emerald-500/10 text-emerald-500 flex items-center justify-center shrink-0">
            <CheckCircle2 className="h-4 w-4" />
          </div>
          <div>
            <div className="text-[11px] text-zinc-500">En ligne</div>
            <div className="text-sm font-bold tabular-nums text-emerald-500">{upCount}</div>
          </div>
        </Card>
        <Card className="p-3.5 flex items-center gap-3">
          <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${downCount > 0 ? 'bg-red-500/10 text-red-500' : 'bg-zinc-200/60 dark:bg-zinc-800 text-zinc-500'}`}>
            <XCircle className="h-4 w-4" />
          </div>
          <div>
            <div className="text-[11px] text-zinc-500">Indisponibles</div>
            <div className={`text-sm font-bold tabular-nums ${downCount > 0 ? 'text-red-500' : ''}`}>{downCount}</div>
          </div>
        </Card>
        <Card className="p-3.5 flex items-center gap-3">
          <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${tlsWarnCount > 0 ? 'bg-amber-500/10 text-amber-500' : 'bg-emerald-500/10 text-emerald-500'}`}>
            {tlsWarnCount > 0 ? <ShieldAlert className="h-4 w-4" /> : <Lock className="h-4 w-4" />}
          </div>
          <div>
            <div className="text-[11px] text-zinc-500">Certificats SSL</div>
            <div className="text-sm font-bold tabular-nums">
              {tlsWarnCount > 0 ? <span className="text-amber-500">{tlsWarnCount} bientôt expiré(s)</span> : 'OK'}
            </div>
          </div>
        </Card>
      </div>

      {/* Formulaire d'ajout */}
      <Card className="p-4">
        <form onSubmit={create} className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-7 gap-3 items-end">
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Nom</label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Ex. Nextcloud" required />
          </div>
          <div className="lg:col-span-2">
            <label className="block text-xs text-zinc-500 mb-1">URL (HTTP / HTTPS)</label>
            <Input type="url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://cloud.exemple.fr" required />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Intervalle (s)</label>
            <Input type="number" min="15" max="86400" value={intervalSec} onChange={(e) => setIntervalSec(e.target.value)} />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Code HTTP (0 = 2xx/3xx)</label>
            <Input type="number" min="0" max="599" value={expectedStatus} onChange={(e) => setExpectedStatus(e.target.value)} />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Alerte SSL (jours)</label>
            <Input type="number" min="0" max="365" value={tlsWarnDays} onChange={(e) => setTlsWarnDays(e.target.value)} />
          </div>
          <Button type="submit" variant="primary" className="w-full">
            <Plus className="h-4 w-4" />
            Ajouter
          </Button>
        </form>
      </Card>

      {/* Liste des sondes */}
      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 font-semibold text-sm flex items-center gap-2">
          <Globe className="h-4 w-4 text-violet-500" />
          Sondes configurées ({probes.length})
        </div>
        {probes.length === 0 ? (
          <p className="p-8 text-center text-xs text-zinc-500">
            Aucune sonde HTTP configurée. Ajoutez une URL ci-dessus pour surveiller un service web et son certificat SSL.
          </p>
        ) : (
          probes.map((p) => {
            const isEditing = editingId === p.id && editDraft !== null;
            if (isEditing && editDraft) {
              return (
                <form key={p.id} onSubmit={saveEdit} className="p-4 bg-zinc-50/70 dark:bg-zinc-900/50 space-y-3">
                  <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Nom</label>
                      <Input value={editDraft.name} onChange={(e) => setEditDraft({ ...editDraft, name: e.target.value })} required />
                    </div>
                    <div className="lg:col-span-2">
                      <label className="block text-[11px] text-zinc-500 mb-1">URL</label>
                      <Input type="url" value={editDraft.url} onChange={(e) => setEditDraft({ ...editDraft, url: e.target.value })} required />
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Intervalle (s)</label>
                      <Input type="number" min="15" value={editDraft.intervalSec} onChange={(e) => setEditDraft({ ...editDraft, intervalSec: e.target.value })} />
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Code attendu</label>
                      <Input type="number" min="0" max="599" value={editDraft.expectedStatus} onChange={(e) => setEditDraft({ ...editDraft, expectedStatus: e.target.value })} />
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Alerte SSL (j)</label>
                      <Input type="number" min="0" max="365" value={editDraft.tlsWarnDays} onChange={(e) => setEditDraft({ ...editDraft, tlsWarnDays: e.target.value })} />
                    </div>
                  </div>
                  <div className="flex items-center justify-end gap-2">
                    <Button type="button" size="sm" variant="ghost" onClick={() => { setEditingId(null); setEditDraft(null); }}>
                      <X className="h-3.5 w-3.5" />
                      Annuler
                    </Button>
                    <Button type="submit" size="sm" variant="primary">
                      <Check className="h-3.5 w-3.5" />
                      Enregistrer
                    </Button>
                  </div>
                </form>
              );
            }

            const tlsDays = p.tls_expiry_at ? Math.floor((p.tls_expiry_at - nowSec) / 86400) : null;
            const checks = p.recent_checks || [];

            return (
              <div key={p.id} className="p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-3">
                <div className={`space-y-1.5 min-w-0 flex-1 ${p.enabled ? '' : 'opacity-60'}`}>
                  <div className="flex items-center gap-2 flex-wrap">
                    <Badge tone={p.last_status === 'up' ? 'ok' : p.last_status === 'down' ? 'err' : 'neutral'}>
                      {p.last_status === 'up' ? 'En ligne' : p.last_status === 'down' ? 'Hors ligne' : 'En attente'}
                    </Badge>
                    <span className="font-semibold text-sm">{p.name}</span>
                    <a
                      href={p.url}
                      target="_blank"
                      rel="noreferrer"
                      className="text-xs text-zinc-500 hover:text-violet-500 inline-flex items-center gap-1 truncate max-w-xs"
                    >
                      {p.url}
                      <ExternalLink className="h-3 w-3 shrink-0" />
                    </a>
                    {p.last_code > 0 && (
                      <span className="font-mono text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 dark:bg-zinc-800 text-zinc-600 dark:text-zinc-400">
                        HTTP {p.last_code}
                      </span>
                    )}
                    {p.last_checked_at > 0 && (
                      <span className="font-mono text-[11px] text-zinc-500">{p.last_latency_ms} ms</span>
                    )}
                    {p.uptime_24h !== undefined && (
                      <Badge tone={p.uptime_24h >= 99 ? 'ok' : p.uptime_24h >= 95 ? 'warn' : 'err'}>
                        24h : {p.uptime_24h.toFixed(1).replace('.', ',')} %
                      </Badge>
                    )}
                    {tlsDays !== null && (
                      <Badge tone={tlsDays <= 3 ? 'err' : tlsDays <= p.tls_warn_days ? 'warn' : 'ok'}>
                        <Lock className="h-2.5 w-2.5" />
                        SSL {tlsDays >= 0 ? `${tlsDays}j` : 'expiré'}
                      </Badge>
                    )}
                  </div>

                  {p.last_error && <p className="text-xs text-red-500 truncate">{p.last_error}</p>}

                  {testFeedback?.id === p.id && (
                    <div
                      className={`inline-flex items-center gap-1.5 text-xs font-medium px-2 py-0.5 rounded-md ${
                        testFeedback.ok
                          ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                          : 'bg-red-500/10 text-red-600 dark:text-red-400'
                      }`}
                    >
                      {testFeedback.ok ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0" /> : <XCircle className="h-3.5 w-3.5 shrink-0" />}
                      <span>{testFeedback.text}</span>
                    </div>
                  )}

                  {/* Mini sparkbar façon Uptime Kuma */}
                  <div className="flex items-center gap-2">
                    <div className="flex items-center gap-0.5 h-4">
                      {checks.length === 0 ? (
                        <span className="text-[11px] text-zinc-400">En attente du premier test…</span>
                      ) : (
                        checks.map((c) => (
                          <span
                            key={c.id}
                            title={`${fmtDateTime(c.checked_at)} — ${c.up ? `OK (HTTP ${c.status_code}, ${c.latency_ms} ms)` : c.error || 'Hors ligne'}`}
                            className={`w-1.5 h-3.5 rounded-sm ${c.up ? 'bg-emerald-500' : 'bg-red-500'}`}
                          />
                        ))
                      )}
                    </div>
                    {p.last_checked_at > 0 && (
                      <span className="text-[11px] text-zinc-400">Vérifié {fmtAgo(p.last_checked_at)}</span>
                    )}
                  </div>
                </div>

                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    size="sm"
                    variant="default"
                    disabled={checkingId === p.id}
                    title="Tester maintenant"
                    onClick={() => void checkNow(p.id)}
                  >
                    {checkingId === p.id ? (
                      <RefreshCw className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Play className="h-3.5 w-3.5" />
                    )}
                    {checkingId === p.id ? 'Test…' : 'Tester'}
                  </Button>
                  <Button size="sm" variant={p.enabled ? 'default' : 'ghost'} onClick={() => void toggleProbe(p)}>
                    {p.enabled ? 'Active' : 'En pause'}
                  </Button>
                  <Button size="sm" variant="ghost" title="Modifier" onClick={() => startEdit(p)}>
                    <Pencil className="h-3.5 w-3.5" />
                  </Button>
                  {confirmDeleteId === p.id ? (
                    <div className="flex items-center gap-1">
                      <Button size="sm" variant="danger" onClick={() => void removeProbe(p.id)}>
                        Confirmer
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setConfirmDeleteId(null)}>
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  ) : (
                    <Button size="sm" variant="danger" title="Supprimer" onClick={() => setConfirmDeleteId(p.id)}>
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>
            );
          })
        )}
      </Card>
    </div>
  );
}
