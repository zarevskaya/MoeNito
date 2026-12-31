import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, ExternalLink, Globe, KeyRound, Plus, Trash2 } from 'lucide-react';
import { api, type Agent, type APIToken, type HTTPProbe, type StatusPageConfig } from '../../lib/api';
import { fmtAgo } from '../../lib/format';
import { Badge, Button, Card, Input, Select } from '../ui/Primitives';

export function IntegrationsTab() {
  const [tokens, setTokens] = useState<APIToken[]>([]);
  const [tokName, setTokName] = useState('');
  const [tokScopes, setTokScopes] = useState('read,metrics');
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const [statusCfg, setStatusCfg] = useState<StatusPageConfig>({
    enabled: false,
    title: '',
    description: '',
    agent_ids: [],
    probe_ids: [],
  });
  const [agents, setAgents] = useState<Agent[]>([]);
  const [probes, setProbes] = useState<HTTPProbe[]>([]);
  const [savingStatus, setSavingStatus] = useState(false);
  const [feedback, setFeedback] = useState('');

  const load = useCallback(async () => {
    try {
      const [tRes, sRes, aRes, pRes] = await Promise.all([
        api.listTokens(),
        api.getStatusPageConfig(),
        api.listAgents(),
        api.listProbes(),
      ]);
      setTokens(tRes.tokens || []);
      setStatusCfg(sRes);
      setAgents(aRes.agents || []);
      setProbes(pRes.probes || []);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const createToken = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!tokName.trim()) return;
    try {
      const res = await api.createToken(tokName.trim(), tokScopes);
      setCreatedToken(res.token);
      setTokName('');
      await load();
    } catch {
      // ignore
    }
  };

  const deleteToken = async (id: string) => {
    await api.deleteToken(id);
    await load();
  };

  const toggleID = (list: string[], id: string) =>
    list.includes(id) ? list.filter((x) => x !== id) : [...list, id];

  const saveStatusPage = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingStatus(true);
    setFeedback('');
    try {
      const updated = await api.updateStatusPageConfig(statusCfg);
      setStatusCfg(updated);
      setFeedback('Page de statut enregistrée.');
      setTimeout(() => setFeedback(''), 3000);
    } finally {
      setSavingStatus(false);
    }
  };

  const copyToken = async () => {
    if (!createdToken) return;
    await navigator.clipboard.writeText(createdToken);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="space-y-5">
      {/* Page de statut publique */}
      <Card className="p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-3">
            <div className="h-9 w-9 rounded-xl bg-emerald-500/10 text-emerald-500 flex items-center justify-center shrink-0">
              <Globe className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold">Page de statut publique</h2>
              <p className="text-xs text-zinc-500">
                Vue lecture seule sans connexion (<code>/status</code>). Aucune IP, URL interne ou donnée système sensible n’est exposée.
              </p>
            </div>
          </div>
          {statusCfg.enabled && (
            <a
              href="/status"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 text-xs font-medium text-violet-500 hover:underline"
            >
              Ouvrir /status <ExternalLink className="h-3.5 w-3.5" />
            </a>
          )}
        </div>

        <form onSubmit={saveStatusPage} className="space-y-4">
          <label className="flex items-center gap-2 text-xs font-medium cursor-pointer">
            <input
              type="checkbox"
              checked={statusCfg.enabled}
              onChange={(e) => setStatusCfg({ ...statusCfg, enabled: e.target.checked })}
            />
            Activer la page de statut publique
          </label>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-xs text-zinc-500 mb-1">Titre</label>
              <Input
                value={statusCfg.title}
                onChange={(e) => setStatusCfg({ ...statusCfg, title: e.target.value })}
                placeholder="Statut de mes services"
              />
            </div>
            <div>
              <label className="block text-xs text-zinc-500 mb-1">Description (optionnelle)</label>
              <Input
                value={statusCfg.description}
                onChange={(e) => setStatusCfg({ ...statusCfg, description: e.target.value })}
                placeholder="Disponibilité en temps réel"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-zinc-500">Serveurs affichés</div>
              <div className="max-h-36 overflow-y-auto rounded-lg border border-zinc-200/70 dark:border-zinc-800 p-2 space-y-1">
                {agents.length === 0 ? (
                  <p className="text-xs text-zinc-400">Aucun serveur</p>
                ) : (
                  agents.map((a) => (
                    <label key={a.id} className="flex items-center gap-2 text-xs cursor-pointer">
                      <input
                        type="checkbox"
                        checked={statusCfg.agent_ids.includes(a.id)}
                        onChange={() => setStatusCfg({ ...statusCfg, agent_ids: toggleID(statusCfg.agent_ids, a.id) })}
                      />
                      <span>{a.name}</span>
                    </label>
                  ))
                )}
              </div>
            </div>
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-zinc-500">Sondes affichées</div>
              <div className="max-h-36 overflow-y-auto rounded-lg border border-zinc-200/70 dark:border-zinc-800 p-2 space-y-1">
                {probes.length === 0 ? (
                  <p className="text-xs text-zinc-400">Aucune sonde</p>
                ) : (
                  probes.map((p) => (
                    <label key={p.id} className="flex items-center gap-2 text-xs cursor-pointer">
                      <input
                        type="checkbox"
                        checked={statusCfg.probe_ids.includes(p.id)}
                        onChange={() => setStatusCfg({ ...statusCfg, probe_ids: toggleID(statusCfg.probe_ids, p.id) })}
                      />
                      <span>{p.name}</span>
                    </label>
                  ))
                )}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <Button type="submit" size="sm" variant="primary" disabled={savingStatus}>
              Enregistrer
            </Button>
            {feedback && <span className="text-xs text-emerald-500">{feedback}</span>}
          </div>
        </form>
      </Card>

      {/* Tokens API lecture seule & Prometheus /metrics */}
      <Card className="p-5 space-y-4">
        <div className="flex items-center gap-3">
          <div className="h-9 w-9 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
            <KeyRound className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold">Tokens API lecture seule & Prometheus</h2>
            <p className="text-xs text-zinc-500">
              Pour intégrer MoeNito à <strong>Prometheus / Grafana</strong> (<code>GET /metrics</code>) ou <strong>Homepage / Dashy</strong> (<code>GET /api/v1/readonly/summary</code>).
            </p>
          </div>
        </div>

        <form onSubmit={createToken} className="grid grid-cols-1 sm:grid-cols-4 gap-2 items-end">
          <div className="sm:col-span-2">
            <label className="block text-xs text-zinc-500 mb-1">Nom du token</label>
            <Input value={tokName} onChange={(e) => setTokName(e.target.value)} placeholder="Ex. Prometheus ou Homepage" required />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Permissions</label>
            <Select value={tokScopes} onChange={(e) => setTokScopes(e.target.value)}>
              <option value="read,metrics">Lecture + /metrics</option>
              <option value="metrics">Prometheus /metrics uniquement</option>
              <option value="read">Résumé JSON (/readonly/summary)</option>
            </Select>
          </div>
          <Button type="submit" variant="primary" className="w-full">
            <Plus className="h-4 w-4" /> Créer
          </Button>
        </form>

        {createdToken && (
          <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 space-y-2 text-xs">
            <div className="font-semibold text-amber-600 dark:text-amber-400">
              Copiez ce token maintenant — il ne sera plus affiché ensuite :
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 font-mono bg-black/10 dark:bg-black/30 px-2.5 py-1.5 rounded break-all">{createdToken}</code>
              <Button size="sm" variant="default" onClick={() => void copyToken()}>
                {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? 'Copié' : 'Copier'}
              </Button>
            </div>
          </div>
        )}

        <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
          {tokens.length === 0 ? (
            <p className="p-4 text-center text-xs text-zinc-500">Aucun token API configuré.</p>
          ) : (
            tokens.map((t) => (
              <div key={t.id} className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="space-y-0.5">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold">{t.name}</span>
                    <code className="font-mono text-[11px] text-zinc-500">{t.token_prefix}…</code>
                    <Badge tone="neutral">{t.scopes}</Badge>
                  </div>
                  <div className="text-[11px] text-zinc-400">
                    {t.last_used_at > 0 ? `Utilisé ${fmtAgo(t.last_used_at)}` : 'Jamais utilisé'}
                  </div>
                </div>
                <Button size="sm" variant="danger" onClick={() => void deleteToken(t.id)}>
                  <Trash2 className="h-3.5 w-3.5" /> Révoquer
                </Button>
              </div>
            ))
          )}
        </div>
      </Card>
    </div>
  );
}
