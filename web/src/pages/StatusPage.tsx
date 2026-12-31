import { useCallback, useEffect, useState } from 'react';
import { CheckCircle2, Globe, RefreshCw, Server, XCircle } from 'lucide-react';
import { api, type PublicStatusResponse } from '../lib/api';
import { fmtAgo } from '../lib/format';
import { Badge, Card } from '../components/ui/Primitives';

export function StatusPage() {
  const [data, setData] = useState<PublicStatusResponse | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.getPublicStatus();
      setData(res);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Page de statut indisponible');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), 30000);
    return () => clearInterval(id);
  }, [load]);

  return (
    <div className="min-h-screen bg-zinc-50 dark:bg-zinc-950 text-zinc-900 dark:text-zinc-100 px-4 py-10">
      <div className="max-w-3xl mx-auto space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">{data?.title || 'Statut des services'}</h1>
            {data?.description && <p className="text-sm text-zinc-500 mt-1">{data.description}</p>}
          </div>
          <button
            type="button"
            onClick={() => void load()}
            disabled={loading}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-200 dark:border-zinc-800 px-3 py-1.5 text-xs font-medium hover:bg-zinc-100 dark:hover:bg-zinc-900"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Actualiser
          </button>
        </div>

        {error ? (
          <Card className="p-8 text-center space-y-2">
            <XCircle className="h-8 w-8 text-zinc-400 mx-auto" />
            <div className="text-sm font-semibold">{error}</div>
            <p className="text-xs text-zinc-500">Cette page de statut publique n’est pas activée sur cette instance.</p>
          </Card>
        ) : data ? (
          <>
            <Card
              className={`p-4 flex items-center gap-3 border ${
                data.overall === 'operational'
                  ? 'border-emerald-500/30 bg-emerald-500/5'
                  : 'border-amber-500/30 bg-amber-500/5'
              }`}
            >
              {data.overall === 'operational' ? (
                <CheckCircle2 className="h-6 w-6 text-emerald-500 shrink-0" />
              ) : (
                <XCircle className="h-6 w-6 text-amber-500 shrink-0" />
              )}
              <div>
                <div className="text-sm font-semibold">
                  {data.overall === 'operational'
                    ? 'Tous les systèmes sont opérationnels'
                    : 'Incident ou dégradation en cours'}
                </div>
                <div className="text-xs text-zinc-500">Mis à jour {fmtAgo(data.generated_at)}</div>
              </div>
            </Card>

            {data.agents.length > 0 && (
              <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
                <div className="p-4 text-sm font-semibold flex items-center gap-2">
                  <Server className="h-4 w-4 text-violet-500" />
                  Serveurs ({data.agents.length})
                </div>
                {data.agents.map((a) => (
                  <div key={a.id} className="px-4 py-3 flex flex-wrap items-center justify-between gap-2 text-sm">
                    <span className="font-medium">{a.name}</span>
                    <div className="flex items-center gap-2">
                      {a.uptime_7d !== undefined && (
                        <span className="text-xs font-mono text-zinc-500">7j : {a.uptime_7d.toFixed(1)}%</span>
                      )}
                      {a.uptime_30d !== undefined && (
                        <span className="text-xs font-mono text-zinc-500">30j : {a.uptime_30d.toFixed(1)}%</span>
                      )}
                      <Badge tone={a.status === 'online' ? 'ok' : a.status === 'offline' ? 'err' : 'neutral'}>
                        {a.status === 'online' ? 'En ligne' : a.status === 'offline' ? 'Hors ligne' : 'En attente'}
                      </Badge>
                    </div>
                  </div>
                ))}
              </Card>
            )}

            {data.probes.length > 0 && (
              <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
                <div className="p-4 text-sm font-semibold flex items-center gap-2">
                  <Globe className="h-4 w-4 text-violet-500" />
                  Services & Sondes ({data.probes.length})
                </div>
                {data.probes.map((p) => (
                  <div key={p.id} className="px-4 py-3 space-y-1.5">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                      <span className="font-medium">{p.name}</span>
                      <div className="flex items-center gap-2">
                        {p.uptime_24h !== undefined && (
                          <span className="text-xs font-mono text-zinc-500">24h : {p.uptime_24h.toFixed(1)}%</span>
                        )}
                        {p.last_checked_at > 0 && (
                          <span className="text-xs font-mono text-zinc-500">{p.last_latency_ms} ms</span>
                        )}
                        <Badge tone={p.status === 'up' ? 'ok' : p.status === 'down' ? 'err' : 'neutral'}>
                          {p.status === 'up' ? 'Opérationnel' : p.status === 'down' ? 'Incident' : 'En attente'}
                        </Badge>
                      </div>
                    </div>
                    {p.recent_checks && p.recent_checks.length > 0 && (
                      <div className="flex items-center gap-0.5 h-3.5">
                        {p.recent_checks.map((c, idx) => (
                          <span
                            key={idx}
                            className={`flex-1 max-w-2 h-3 rounded-sm ${c.up ? 'bg-emerald-500' : 'bg-red-500'}`}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </Card>
            )}
          </>
        ) : null}

        <div className="text-center text-[11px] text-zinc-400">Propulsé par MoeNito</div>
      </div>
    </div>
  );
}
