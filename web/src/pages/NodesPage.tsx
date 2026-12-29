import React, { useEffect, useState } from 'react';
import {
  ArrowUpRight,
  Box,
  Check,
  CheckCircle2,
  Copy,
  Cpu,
  KeyRound,
  MemoryStick,
  Pencil,
  Plus,
  Server,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import { api, type Agent } from '../lib/api';
import { fmtAgo, fmtBytes, isVersionOutdated } from '../lib/format';
import { Badge, Button, Card, Input } from '../components/ui/Primitives';

export function NodesPage({
  agents,
  hubVersion,
  onChanged,
  onSelectAgent,
}: {
  agents: Agent[];
  hubVersion?: string;
  onChanged: () => void;
  onSelectAgent?: (id: string) => void;
}) {
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<{ id: string; name: string; token: string; compose: string } | null>(null);
  const [connectedNotice, setConnectedNotice] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState('');
  const [error, setError] = useState('');

  // Ferme automatiquement la fenêtre docker-compose dès que l'agent passe en ligne
  useEffect(() => {
    if (!created) return;
    const match = agents.find((a) => a.id === created.id);
    if (match && match.status === 'online') {
      setConnectedNotice(`Serveur « ${created.name} » connecté avec succès !`);
      setCreated(null);
    }
  }, [agents, created]);

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    setError('');
    try {
      const res = await api.createAgent(name.trim());
      setConnectedNotice(null);
      setCreated({ id: res.agent.id, name: res.agent.name, token: res.token, compose: res.compose_snippet });
      setName('');
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de créer le serveur');
    } finally {
      setBusy(false);
    }
  };

  const startRename = (a: Agent) => {
    setEditingId(a.id);
    setEditingName(a.name);
  };

  const commitRename = async (a: Agent) => {
    const next = editingName.trim();
    setEditingId(null);
    if (!next || next === a.name) return;
    setError('');
    try {
      await api.renameAgent(a.id, next);
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de renommer le serveur');
    }
  };

  const remove = async (a: Agent) => {
    if (!window.confirm(`Supprimer le serveur « ${a.name} » et son historique ?`)) return;
    setError('');
    try {
      await api.deleteAgent(a.id);
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer le serveur');
    }
  };

  const copyCompose = async () => {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(created.compose);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setError('Impossible de copier dans le presse-papiers');
    }
  };

  const onlineCount = agents.filter((a) => a.status === 'online').length;
  const totalCores = agents.reduce((acc, a) => acc + (a.cpu_cores || 0), 0);
  const totalMem = agents.reduce((acc, a) => acc + (a.mem_total || 0), 0);
  const updaterCount = agents.filter((a) => a.capabilities?.includes('os_upgrade')).length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Server className="h-6 w-6 text-violet-500" />
            Nœuds & Agents
          </h1>
          <p className="text-sm text-zinc-500 mt-0.5">
            Gérez votre parc de serveurs et déployez des agents légers authentifiés par token.
          </p>
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-600 dark:text-red-400 flex items-center justify-between gap-2">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')} className="hover:text-red-500 dark:hover:text-red-300">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Statistiques globales du parc */}
      {agents.length > 0 && (
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <Card className="p-4 flex items-center gap-3.5">
            <div className="h-10 w-10 rounded-xl bg-emerald-500/10 text-emerald-500 flex items-center justify-center shrink-0">
              <Server className="h-5 w-5" />
            </div>
            <div>
              <div className="text-xs text-zinc-500">Nœuds actifs</div>
              <div className="text-lg font-bold tabular-nums">
                {onlineCount} <span className="text-xs font-normal text-zinc-500">/ {agents.length}</span>
              </div>
            </div>
          </Card>

          <Card className="p-4 flex items-center gap-3.5">
            <div className="h-10 w-10 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
              <Cpu className="h-5 w-5" />
            </div>
            <div>
              <div className="text-xs text-zinc-500">Capacité totale</div>
              <div className="text-lg font-bold tabular-nums">
                {totalCores} cœurs <span className="text-xs font-normal text-zinc-500">· {fmtBytes(totalMem)}</span>
              </div>
            </div>
          </Card>

          <Card className="p-4 flex items-center gap-3.5">
            <div className="h-10 w-10 rounded-xl bg-sky-500/10 text-sky-500 flex items-center justify-center shrink-0">
              <ShieldCheck className="h-5 w-5" />
            </div>
            <div>
              <div className="text-xs text-zinc-500">Mises à jour OS actives</div>
              <div className="text-lg font-bold tabular-nums">
                {updaterCount} <span className="text-xs font-normal text-zinc-500">/ {agents.length}</span>
              </div>
            </div>
          </Card>
        </div>
      )}

      {/* Formulaire d'ajout */}
      <Card className="p-4 sm:p-5 border-dashed border-zinc-300 dark:border-zinc-800">
        <form onSubmit={add} className="flex flex-col sm:flex-row items-stretch sm:items-center gap-2.5">
          <div className="flex-1">
            <Input
              placeholder="Nom du nouveau serveur (ex. NAS-Maison, VPS-Prod, Raspberry…)"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </div>
          <Button type="submit" variant="primary" disabled={busy} className="shrink-0">
            <Plus className="h-4 w-4" />
            Ajouter un nœud
          </Button>
        </form>
      </Card>

      {connectedNotice && (
        <Card className="p-3.5 border-emerald-500/40 bg-emerald-500/10 flex items-center justify-between gap-2 text-sm text-emerald-600 dark:text-emerald-400">
          <span className="flex items-center gap-2 font-medium">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {connectedNotice}
          </span>
          <Button variant="ghost" size="sm" onClick={() => setConnectedNotice(null)}>
            <X className="h-3.5 w-3.5" />
          </Button>
        </Card>
      )}

      {created && (
        <Card className="p-5 border-violet-500/40 bg-violet-500/[0.03] space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">Agent « {created.name} » prêt — en attente de connexion…</h2>
              <p className="text-xs text-amber-500 mt-0.5">
                Le token n’est affiché qu’une seule fois. Cette fenêtre se fermera automatiquement dès la connexion.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Button variant="primary" size="sm" onClick={copyCompose}>
                {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? 'Copié !' : 'Copier docker-compose.yml'}
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setCreated(null)} title="Fermer">
                <X className="h-4 w-4" />
              </Button>
            </div>
          </div>
          <pre className="p-3.5 rounded-xl bg-zinc-950 text-zinc-200 text-xs font-mono overflow-x-auto border border-zinc-800">
            {created.compose}
          </pre>
        </Card>
      )}

      {/* Grille des nœuds */}
      {agents.length === 0 ? (
        <Card className="p-12 text-center space-y-2">
          <Server className="h-10 w-10 mx-auto text-zinc-400" />
          <p className="text-sm font-medium">Aucun nœud enregistré</p>
          <p className="text-xs text-zinc-500">Créez votre premier agent ci-dessus pour commencer le monitoring.</p>
        </Card>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {agents.map((a) => {
            const online = a.status === 'online';
            const isEditing = editingId === a.id;
            const hasDocker = a.capabilities?.includes('docker');
            const hasUpdater = a.capabilities?.includes('os_upgrade');

            return (
              <Card key={a.id} className="p-5 flex flex-col justify-between gap-4 hover:border-zinc-300 dark:hover:border-zinc-700 transition">
                <div className="space-y-3">
                  {/* En-tête carte */}
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-start gap-3 min-w-0 flex-1">
                      <div
                        className={`h-10 w-10 rounded-xl flex items-center justify-center shrink-0 ${
                          online
                            ? 'bg-violet-500/15 text-violet-500'
                            : 'bg-zinc-200/70 dark:bg-zinc-800 text-zinc-500'
                        }`}
                      >
                        <Server className="h-5 w-5" />
                      </div>
                      <div className="min-w-0 flex-1">
                        {isEditing ? (
                          <form
                            onSubmit={(e) => {
                              e.preventDefault();
                              void commitRename(a);
                            }}
                            className="flex items-center gap-1.5"
                          >
                            <Input
                              value={editingName}
                              onChange={(e) => setEditingName(e.target.value)}
                              autoFocus
                              onKeyDown={(e) => {
                                if (e.key === 'Escape') setEditingId(null);
                              }}
                              className="h-8 text-sm"
                            />
                            <Button type="submit" variant="primary" size="sm">
                              <Check className="h-3.5 w-3.5" />
                            </Button>
                            <Button type="button" variant="ghost" size="sm" onClick={() => setEditingId(null)}>
                              <X className="h-3.5 w-3.5" />
                            </Button>
                          </form>
                        ) : (
                          <div className="flex items-center gap-2 flex-wrap">
                            <span className="font-semibold text-base truncate">{a.name}</span>
                            <Badge tone={online ? 'ok' : a.status === 'offline' ? 'err' : 'warn'}>
                              <span
                                className={`h-1.5 w-1.5 rounded-full ${
                                  online ? 'bg-emerald-500' : a.status === 'offline' ? 'bg-red-500' : 'bg-amber-400'
                                }`}
                              />
                              {online ? 'En ligne' : a.status === 'offline' ? 'Hors ligne' : 'En attente'}
                            </Badge>
                          </div>
                        )}
                        <p className="text-xs text-zinc-500 truncate mt-0.5">
                          {a.hostname || 'En attente de connexion'}
                          {a.os ? ` · ${a.os}` : ''}
                          {a.arch ? ` (${a.arch})` : ''}
                        </p>
                      </div>
                    </div>

                    {a.agent_version && (
                      <div className="shrink-0 flex items-center gap-1.5">
                        {a.maintenance_until && a.maintenance_until > Math.floor(Date.now() / 1000) ? (
                          <Badge tone="warn">Silence</Badge>
                        ) : null}
                        {isVersionOutdated(a.agent_version, hubVersion) && (
                          <Badge tone="warn" >
                            MAJ v{hubVersion?.replace(/^v/i, '')}
                          </Badge>
                        )}
                        <span className="rounded-md bg-zinc-100 dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-800 px-2 py-0.5 text-[11px] font-mono text-zinc-500">
                          v{a.agent_version}
                        </span>
                      </div>
                    )}
                  </div>

                  {/* Specs & Capacités */}
                  <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 pt-1">
                    <div className="rounded-lg bg-zinc-100/70 dark:bg-zinc-900/70 px-3 py-2">
                      <div className="text-[10px] uppercase tracking-wider text-zinc-500 flex items-center gap-1">
                        <Cpu className="h-3 w-3" /> CPU
                      </div>
                      <div className="text-xs font-semibold mt-0.5 tabular-nums">
                        {a.cpu_cores ? `${a.cpu_cores} cœurs` : '—'}
                      </div>
                    </div>
                    <div className="rounded-lg bg-zinc-100/70 dark:bg-zinc-900/70 px-3 py-2">
                      <div className="text-[10px] uppercase tracking-wider text-zinc-500 flex items-center gap-1">
                        <MemoryStick className="h-3 w-3" /> Mémoire
                      </div>
                      <div className="text-xs font-semibold mt-0.5 tabular-nums">
                        {a.mem_total ? fmtBytes(a.mem_total) : '—'}
                      </div>
                    </div>
                    <div className="rounded-lg bg-zinc-100/70 dark:bg-zinc-900/70 px-3 py-2 col-span-2 sm:col-span-1">
                      <div className="text-[10px] uppercase tracking-wider text-zinc-500 flex items-center gap-1">
                        <KeyRound className="h-3 w-3" /> Token
                      </div>
                      <div className="text-xs font-mono font-medium mt-0.5 truncate text-zinc-600 dark:text-zinc-300">
                        {a.token_prefix}
                      </div>
                    </div>
                  </div>

                  {/* Badges capacités + noyau */}
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                    {hasDocker && (
                      <Badge tone="neutral">
                        <Box className="h-3 w-3" /> Docker
                      </Badge>
                    )}
                    {hasUpdater && (
                      <Badge tone="accent">
                        <ShieldCheck className="h-3 w-3" /> MàJ OS
                      </Badge>
                    )}
                    {a.kernel && (
                      <span className="text-zinc-500 font-mono truncate max-w-[220px]" title={a.kernel}>
                        Noyau {a.kernel}
                      </span>
                    )}
                  </div>
                </div>

                {/* Pied de carte : vu il y a + actions */}
                <div className="pt-3 border-t border-zinc-200/70 dark:border-zinc-800/80 flex flex-wrap items-center justify-between gap-2">
                  <span className="text-[11px] text-zinc-500">
                    Vu {fmtAgo(a.last_seen_at)}
                  </span>
                  <div className="flex items-center gap-1.5">
                    {onSelectAgent && (
                      <Button variant="default" size="sm" onClick={() => onSelectAgent(a.id)}>
                        <ArrowUpRight className="h-3.5 w-3.5" />
                        Ouvrir
                      </Button>
                    )}
                    <Button variant="ghost" size="sm" onClick={() => startRename(a)} title="Renommer">
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => remove(a)} title="Supprimer" className="hover:text-red-500">
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
