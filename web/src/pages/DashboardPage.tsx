import { ArrowUpCircle, Cpu, HardDrive, MemoryStick, Network, Plus, Server } from 'lucide-react';
import type { Agent } from '../lib/api';
import { fmtBps, fmtBytes, fmtPct, fmtUptime } from '../lib/format';
import { Badge, Button, Card, ProgressBar } from '../components/ui/Primitives';

export function DashboardPage({
  agents,
  onSelectAgent,
  onAddNode,
}: {
  agents: Agent[];
  onSelectAgent: (id: string) => void;
  onAddNode: () => void;
}) {
  const online = agents.filter((a) => a.status === 'online').length;
  const offline = agents.filter((a) => a.status === 'offline').length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Tableau de bord</h1>
          <p className="text-sm text-zinc-500 mt-0.5">
            {agents.length === 0
              ? 'Aucun serveur configuré'
              : `${online} en ligne · ${offline} hors ligne · ${agents.length} total`}
          </p>
        </div>
        <Button variant="primary" onClick={onAddNode}>
          <Plus className="h-4 w-4" />
          Ajouter un serveur
        </Button>
      </div>

      {agents.length === 0 ? (
        <Card className="p-10 text-center space-y-3">
          <Server className="h-10 w-10 mx-auto text-zinc-400" />
          <h2 className="text-base font-semibold">Déployez votre premier agent</h2>
          <p className="text-sm text-zinc-500 max-w-md mx-auto">
            Ajoutez un serveur dans l’onglet Nœuds pour générer son token unique et son fichier <code className="font-mono">docker-compose.yml</code>.
          </p>
          <Button variant="primary" onClick={onAddNode}>
            <Plus className="h-4 w-4" />
            Ajouter un serveur
          </Button>
        </Card>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {agents.map((a) => {
            const m = a.latest;
            const tone = a.status === 'online' ? 'ok' : a.status === 'offline' ? 'err' : 'warn';
            const statusLabel = a.status === 'online' ? 'En ligne' : a.status === 'offline' ? 'Hors ligne' : 'En attente';
            return (
              <Card key={a.id} onClick={() => onSelectAgent(a.id)} className="p-5 flex flex-col gap-4">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className={`h-2.5 w-2.5 rounded-full shrink-0 ${a.status === 'online' ? 'bg-emerald-500' : a.status === 'offline' ? 'bg-red-500' : 'bg-amber-400'}`} />
                      <h2 className="font-semibold text-base truncate">{a.name}</h2>
                    </div>
                    <p className="text-xs text-zinc-500 truncate mt-0.5">
                      {a.hostname || 'En attente de connexion'}{a.os ? ` · ${a.os}` : ''}
                    </p>
                  </div>
                  <Badge tone={tone}>{statusLabel}</Badge>
                </div>

                {m ? (
                  <>
                    <div className="space-y-3">
                      <div className="space-y-1">
                        <div className="flex items-center justify-between text-xs">
                          <span className="flex items-center gap-1.5 text-zinc-500"><Cpu className="h-3.5 w-3.5" /> CPU ({a.cpu_cores || '?'} cœurs)</span>
                          <span className="font-semibold tabular-nums">{fmtPct(m.cpu_pct)}</span>
                        </div>
                        <ProgressBar value={m.cpu_pct} />
                      </div>

                      <div className="space-y-1">
                        <div className="flex items-center justify-between text-xs">
                          <span className="flex items-center gap-1.5 text-zinc-500"><MemoryStick className="h-3.5 w-3.5" /> RAM</span>
                          <span className="font-semibold tabular-nums">{fmtBytes(m.mem_used)} / {fmtBytes(m.mem_total)} ({fmtPct(m.mem_pct)})</span>
                        </div>
                        <ProgressBar value={m.mem_pct} />
                      </div>

                      <div className="space-y-1">
                        <div className="flex items-center justify-between text-xs">
                          <span className="flex items-center gap-1.5 text-zinc-500"><HardDrive className="h-3.5 w-3.5" /> Disque max</span>
                          <span className="font-semibold tabular-nums">{fmtPct(m.disk_used_pct)}</span>
                        </div>
                        <ProgressBar value={m.disk_used_pct} />
                      </div>
                    </div>

                    <div className="pt-3 border-t border-zinc-200/70 dark:border-zinc-800/80 flex flex-wrap items-center justify-between gap-2 text-xs text-zinc-500 tabular-nums">
                      <span className="flex items-center gap-1"><Network className="h-3.5 w-3.5" /> ↓ {fmtBps(m.net_rx_bps)} · ↑ {fmtBps(m.net_tx_bps)}</span>
                      <span>Load {m.load_1.toFixed(2)} · Up {fmtUptime(m.uptime_sec)}</span>
                    </div>
                    {a.extensions?.os_updates && (a.extensions.os_updates.available > 0 || a.extensions.os_updates.reboot_required) && (
                      <div className="flex flex-wrap items-center gap-1.5">
                        {a.extensions.os_updates.available > 0 && (
                          <Badge tone={a.extensions.os_updates.security > 0 ? 'warn' : 'accent'}>
                            <ArrowUpCircle className="h-3 w-3" />
                            {a.extensions.os_updates.available} MàJ OS
                            {a.extensions.os_updates.security > 0 ? ` (${a.extensions.os_updates.security} sécu)` : ''}
                          </Badge>
                        )}
                        {a.extensions.os_updates.reboot_required && (
                          <Badge tone="err">Redémarrage requis</Badge>
                        )}
                      </div>
                    )}
                  </>
                ) : (
                  <p className="text-xs text-zinc-500 py-4 text-center">En attente des premières métriques…</p>
                )}
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
