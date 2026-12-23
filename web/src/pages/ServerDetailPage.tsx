import { useEffect, useState } from 'react';
import { ArrowLeft, ArrowUpCircle, Box, CheckCircle2, HardDrive } from 'lucide-react';
import { api, type Agent, type ContainerStat, type MetricPoint } from '../lib/api';
import { fmtBytes, fmtPct, fmtUptime } from '../lib/format';
import { MetricCharts } from '../components/charts/MetricCharts';
import { Badge, Button, Card, ProgressBar } from '../components/ui/Primitives';

const RANGES = [
  { key: '1h', label: '1h' },
  { key: '24h', label: '24h' },
  { key: '7d', label: '7j' },
  { key: '30d', label: '30j' },
];

export function ServerDetailPage({
  agent,
  onBack,
  onOpenUpdates,
}: {
  agent: Agent;
  onBack: () => void;
  onOpenUpdates?: () => void;
}) {
  const [range, setRange] = useState('1h');
  const [points, setPoints] = useState<MetricPoint[]>([]);
  const [containers, setContainers] = useState<ContainerStat[]>([]);

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const [mRes, cRes] = await Promise.all([
          api.getMetrics(agent.id, range),
          api.getContainers(agent.id),
        ]);
        if (!active) return;
        setPoints(mRes.points || []);
        setContainers(cRes.containers || []);
      } catch {
        // ignore transient error
      }
    };
    load();
    const id = setInterval(load, 10000);
    return () => {
      active = false;
      clearInterval(id);
    };
  }, [agent.id, range]);

  const m = agent.latest;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3 min-w-0">
          <Button variant="ghost" size="sm" onClick={onBack}>
            <ArrowLeft className="h-4 w-4" />
            Retour
          </Button>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h1 className="text-xl sm:text-2xl font-bold tracking-tight truncate">{agent.name}</h1>
              <Badge tone={agent.status === 'online' ? 'ok' : 'err'}>
                {agent.status === 'online' ? 'En ligne' : 'Hors ligne'}
              </Badge>
            </div>
            <p className="text-xs text-zinc-500 truncate">
              {agent.hostname} · {agent.os} ({agent.arch}) · {agent.cpu_cores} cœurs · Uptime {fmtUptime(m?.uptime_sec)}
            </p>
          </div>
        </div>

        <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 p-1">
          {RANGES.map((r) => (
            <button
              key={r.key}
              type="button"
              onClick={() => setRange(r.key)}
              className={`px-3 py-1 rounded-md text-xs font-medium transition ${
                range === r.key
                  ? 'bg-violet-600 text-white'
                  : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
              }`}
            >
              {r.label}
            </button>
          ))}
        </div>
      </div>

      <MetricCharts points={points} range={range} />

      {/* Mises à jour système (OS) */}
      {agent.extensions?.os_updates && (
        <Card className="p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold flex items-center gap-2">
              {agent.extensions.os_updates.available > 0 ? (
                <ArrowUpCircle className="h-4 w-4 text-amber-500" />
              ) : (
                <CheckCircle2 className="h-4 w-4 text-emerald-500" />
              )}
              Mises à jour du système ({agent.extensions.os_updates.manager.toUpperCase()})
            </h3>
            <div className="flex items-center gap-2 flex-wrap">
              <Badge tone={agent.extensions.os_updates.available > 0 ? (agent.extensions.os_updates.security > 0 ? 'warn' : 'accent') : 'ok'}>
                {agent.extensions.os_updates.available > 0
                  ? `${agent.extensions.os_updates.available} paquet${agent.extensions.os_updates.available > 1 ? 's' : ''} à mettre à jour`
                  : 'Système à jour'}
              </Badge>
              {agent.extensions.os_updates.security > 0 && (
                <Badge tone="err">{agent.extensions.os_updates.security} sécurité</Badge>
              )}
              {agent.extensions.os_updates.reboot_required && (
                <Badge tone="err">Redémarrage requis</Badge>
              )}
              {onOpenUpdates && (
                <Button variant="default" size="sm" onClick={onOpenUpdates}>
                  Gérer
                </Button>
              )}
            </div>
          </div>
          {agent.extensions.os_updates.reboot_required &&
            agent.extensions.os_updates.reboot_packages &&
            agent.extensions.os_updates.reboot_packages.length > 0 && (
              <div className="text-xs text-amber-500">
                Redémarrage demandé par :{' '}
                <span className="font-mono">{agent.extensions.os_updates.reboot_packages.join(', ')}</span>
              </div>
            )}
          {agent.extensions.os_updates.packages && agent.extensions.os_updates.packages.length > 0 && (
            <div className="flex flex-wrap gap-1.5">
              {agent.extensions.os_updates.packages.map((pkg) => (
                <span key={pkg} className="rounded-md border border-zinc-200 dark:border-zinc-800 bg-zinc-100/70 dark:bg-zinc-900 px-2 py-0.5 text-xs font-mono text-zinc-700 dark:text-zinc-300">
                  {pkg}
                </span>
              ))}
              {agent.extensions.os_updates.available > agent.extensions.os_updates.packages.length && (
                <span className="text-xs text-zinc-500 self-center">
                  +{agent.extensions.os_updates.available - agent.extensions.os_updates.packages.length} autres
                </span>
              )}
            </div>
          )}
        </Card>
      )}

      {/* Partitions disques */}
      {m?.disks && m.disks.length > 0 && (
        <Card className="p-4 space-y-3">
          <h3 className="text-sm font-semibold flex items-center gap-2">
            <HardDrive className="h-4 w-4 text-violet-500" />
            Disques & partitions
          </h3>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {m.disks.map((d) => (
              <div key={d.mount} className="rounded-lg border border-zinc-200/70 dark:border-zinc-800 p-3 space-y-1.5">
                <div className="flex items-center justify-between text-xs">
                  <span className="font-mono font-medium truncate">{d.mount}</span>
                  <span className="font-semibold tabular-nums">{fmtPct(d.used_pct)}</span>
                </div>
                <ProgressBar value={d.used_pct} />
                <div className="text-[11px] text-zinc-500 tabular-nums">
                  {fmtBytes(d.used)} / {fmtBytes(d.total)} · {d.fs}
                </div>
              </div>
            ))}
          </div>
        </Card>
      )}

      {/* Conteneurs Docker */}
      <Card className="p-4 space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold flex items-center gap-2">
            <Box className="h-4 w-4 text-violet-500" />
            Conteneurs Docker ({containers.length})
          </h3>
        </div>
        {containers.length === 0 ? (
          <p className="text-xs text-zinc-500 py-4 text-center">Aucun conteneur remonté par cet agent.</p>
        ) : (
          <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
            {containers.map((c) => (
              <div key={c.id} className="py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className={`h-2 w-2 rounded-full ${c.state === 'running' ? 'bg-emerald-500' : 'bg-zinc-500'}`} />
                    <span className="font-medium text-sm truncate">{c.name}</span>
                    <Badge tone={c.state === 'running' ? 'ok' : 'neutral'}>{c.state}</Badge>
                    {c.health && <Badge tone={c.health === 'healthy' ? 'ok' : 'err'}>{c.health}</Badge>}
                  </div>
                  <p className="text-xs text-zinc-500 font-mono truncate mt-0.5">{c.image} · {c.status}</p>
                </div>
                <div className="flex items-center gap-4 text-xs tabular-nums text-zinc-500 shrink-0">
                  <span>CPU <b className="text-zinc-900 dark:text-zinc-100">{fmtPct(c.cpu_pct)}</b></span>
                  <span>RAM <b className="text-zinc-900 dark:text-zinc-100">{fmtBytes(c.mem_used)}</b></span>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
