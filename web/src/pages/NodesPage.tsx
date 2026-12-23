import React, { useState } from 'react';
import { Check, Copy, Pencil, Plus, Server, Trash2 } from 'lucide-react';
import { api, type Agent } from '../lib/api';
import { fmtAgo } from '../lib/format';
import { Badge, Button, Card, Input } from '../components/ui/Primitives';

export function NodesPage({ agents, onChanged }: { agents: Agent[]; onChanged: () => void }) {
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<{ name: string; token: string; compose: string } | null>(null);
  const [copied, setCopied] = useState(false);

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    try {
      const res = await api.createAgent(name.trim());
      setCreated({ name: res.agent.name, token: res.token, compose: res.compose_snippet });
      setName('');
      onChanged();
    } finally {
      setBusy(false);
    }
  };

  const rename = async (a: Agent) => {
    const next = window.prompt('Nouveau nom du serveur :', a.name);
    if (!next || next.trim() === a.name) return;
    await api.renameAgent(a.id, next.trim());
    onChanged();
  };

  const remove = async (a: Agent) => {
    if (!window.confirm(`Supprimer le serveur « ${a.name} » et son historique ?`)) return;
    await api.deleteAgent(a.id);
    onChanged();
  };

  const copyCompose = async () => {
    if (!created) return;
    await navigator.clipboard.writeText(created.compose);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Nœuds & Agents</h1>
        <p className="text-sm text-zinc-500 mt-0.5">Ajoutez vos serveurs et déployez l’agent léger avec son token unique.</p>
      </div>

      <Card className="p-4">
        <form onSubmit={add} className="flex flex-col sm:flex-row gap-2">
          <Input
            placeholder="Nom du serveur (ex. NAS-Maison, VPS-Prod…)"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
          <Button type="submit" variant="primary" disabled={busy} className="shrink-0">
            <Plus className="h-4 w-4" />
            Générer un agent
          </Button>
        </form>
      </Card>

      {created && (
        <Card className="p-5 border-violet-500/40 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">Agent « {created.name} » créé</h2>
              <p className="text-xs text-amber-500">Le token n’est affiché qu’une seule fois (stocké haché côté Hub).</p>
            </div>
            <Button variant="primary" size="sm" onClick={copyCompose}>
              {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? 'Copié !' : 'Copier docker-compose.yml'}
            </Button>
          </div>
          <pre className="p-3 rounded-lg bg-zinc-950 text-zinc-200 text-xs font-mono overflow-x-auto border border-zinc-800">
            {created.compose}
          </pre>
        </Card>
      )}

      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        {agents.length === 0 ? (
          <p className="p-8 text-center text-sm text-zinc-500">Aucun nœud enregistré.</p>
        ) : (
          agents.map((a) => (
            <div key={a.id} className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <div className="flex items-start gap-3 min-w-0">
                <Server className="h-5 w-5 text-violet-500 shrink-0 mt-0.5" />
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold text-sm">{a.name}</span>
                    <Badge tone={a.status === 'online' ? 'ok' : a.status === 'offline' ? 'err' : 'warn'}>
                      {a.status === 'online' ? 'En ligne' : a.status === 'offline' ? 'Hors ligne' : 'En attente'}
                    </Badge>
                    <span className="text-xs font-mono text-zinc-500">{a.token_prefix}</span>
                  </div>
                  <p className="text-xs text-zinc-500 mt-0.5 truncate">
                    {a.hostname || '—'} · {a.os || '—'} · vu {fmtAgo(a.last_seen_at)}
                  </p>
                </div>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                <Button variant="ghost" size="sm" onClick={() => rename(a)}>
                  <Pencil className="h-3.5 w-3.5" />
                  Renommer
                </Button>
                <Button variant="danger" size="sm" onClick={() => remove(a)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  Supprimer
                </Button>
              </div>
            </div>
          ))
        )}
      </Card>
    </div>
  );
}
