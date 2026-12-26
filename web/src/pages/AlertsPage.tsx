import React, { useEffect, useState } from 'react';
import { Bell, Plus, Trash2, X } from 'lucide-react';
import { api, type Agent, type AlertEvent, type AlertRule } from '../lib/api';
import { fmtAgo } from '../lib/format';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

const METRICS: Record<AlertRule['metric'], string> = {
  cpu_pct: 'CPU (%)',
  mem_pct: 'RAM (%)',
  disk_used_pct: 'Disque (%)',
  load_1: 'Load Average (1m)',
  temp_max: 'Température max (°C)',
  offline: 'Serveur hors ligne',
  docker_unhealthy: 'Conteneurs Docker arrêtés / unhealthy',
  os_security_updates: 'Mises à jour de sécurité OS',
  os_reboot_required: 'Redémarrage système requis',
  fail2ban_down: 'Fail2ban inactif ou absent',
};

const BINARY_METRICS = new Set<AlertRule['metric']>(['offline', 'os_reboot_required', 'fail2ban_down']);

export function AlertsPage({ agents, onRefresh }: { agents: Agent[]; onRefresh: () => void }) {
  const [rules, setRules] = useState<AlertRule[]>([]);
  const [events, setEvents] = useState<AlertEvent[]>([]);
  const [agentId, setAgentId] = useState('');
  const [metric, setMetric] = useState<AlertRule['metric']>('cpu_pct');
  const [threshold, setThreshold] = useState('90');
  const [forSec, setForSec] = useState('300');
  const [error, setError] = useState('');

  const load = async () => {
    try {
      setError('');
      const [r, e] = await Promise.all([api.listRules(), api.listAlertEvents()]);
      setRules(r.rules || []);
      setEvents(e.events || []);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de charger les alertes');
    }
  };

  useEffect(() => {
    load();
  }, []);

  const onMetricChange = (next: AlertRule['metric']) => {
    setMetric(next);
    if (next === 'temp_max') setThreshold('80');
    else if (next === 'docker_unhealthy' || next === 'os_security_updates') setThreshold('0');
    else if (next === 'cpu_pct' || next === 'mem_pct') setThreshold('90');
    else if (next === 'disk_used_pct') setThreshold('85');
    else if (next === 'load_1') setThreshold('4');
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      await api.createRule({
        agent_id: agentId || null,
        metric,
        operator: 'gt',
        threshold: BINARY_METRICS.has(metric) ? 0 : Number(threshold) || 0,
        for_seconds: Number(forSec) || 60,
      });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de créer la règle');
    }
  };

  const toggleRule = async (ru: AlertRule) => {
    setError('');
    try {
      await api.toggleRule(ru.id, !ru.enabled);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de modifier la règle');
    }
  };

  const removeRule = async (ru: AlertRule) => {
    setError('');
    try {
      await api.deleteRule(ru.id);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer la règle');
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Alertes & Seuils</h1>
        <p className="text-sm text-zinc-500 mt-0.5">Définissez vos seuils de surveillance et consultez l’historique des déclenchements.</p>
      </div>

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-600 dark:text-red-400 flex items-center justify-between gap-2">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')} className="hover:text-red-500 dark:hover:text-red-300">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      <Card className="p-4">
        <form onSubmit={create} className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 items-end">
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Serveur</label>
            <Select className="w-full" value={agentId} onChange={(e) => setAgentId(e.target.value)}>
              <option value="">Tous les serveurs</option>
              {agents.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
            </Select>
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Métrique</label>
            <Select className="w-full" value={metric} onChange={(e) => onMetricChange(e.target.value as AlertRule['metric'])}>
              {Object.entries(METRICS).map(([k, lbl]) => <option key={k} value={k}>{lbl}</option>)}
            </Select>
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Seuil (&gt;)</label>
            <Input type="number" step="0.1" disabled={BINARY_METRICS.has(metric)} value={threshold} onChange={(e) => setThreshold(e.target.value)} />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Pendant (secondes)</label>
            <Input type="number" min="0" value={forSec} onChange={(e) => setForSec(e.target.value)} />
          </div>
          <Button type="submit" variant="primary" className="w-full">
            <Plus className="h-4 w-4" />
            Ajouter la règle
          </Button>
        </form>
      </Card>

      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 font-semibold text-sm flex items-center gap-2">
          <Bell className="h-4 w-4 text-violet-500" />
          Règles configurées ({rules.length})
        </div>
        {rules.length === 0 ? (
          <p className="p-6 text-center text-xs text-zinc-500">Aucune règle configurée.</p>
        ) : (
          rules.map((ru) => {
            const target = ru.agent_id ? (agents.find((a) => a.id === ru.agent_id)?.name || ru.agent_id) : 'Tous les serveurs';
            return (
              <div key={ru.id} className="p-4 flex flex-wrap items-center justify-between gap-2 text-sm">
                <div className="flex items-center gap-2 flex-wrap">
                  <Badge tone="accent">{target}</Badge>
                  <span className="font-medium">{METRICS[ru.metric] || ru.metric}</span>
                  {!BINARY_METRICS.has(ru.metric) && <span className="font-mono text-xs text-zinc-500">&gt; {ru.threshold}</span>}
                  <span className="text-xs text-zinc-500">pendant {ru.for_seconds}s</span>
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    size="sm"
                    variant={ru.enabled ? 'default' : 'ghost'}
                    onClick={() => void toggleRule(ru)}
                  >
                    {ru.enabled ? 'Active' : 'En pause'}
                  </Button>
                  <Button
                    size="sm"
                    variant="danger"
                    onClick={() => void removeRule(ru)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            );
          })
        )}
      </Card>

      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 font-semibold text-sm">Historique des alertes ({events.length})</div>
        {events.length === 0 ? (
          <p className="p-6 text-center text-xs text-zinc-500">Aucun événement enregistré.</p>
        ) : (
          events.map((ev) => (
            <div key={ev.id} className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-2">
              <div className="space-y-0.5 min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <Badge tone={ev.state === 'firing' ? (ev.severity === 'critical' ? 'err' : 'warn') : 'ok'}>
                    {ev.state === 'firing' ? 'En cours' : 'Résolue'}
                  </Badge>
                  <span className="font-medium text-sm">{ev.agent_name}</span>
                </div>
                <p className="text-xs text-zinc-500">{ev.message}</p>
              </div>
              <span className="text-xs text-zinc-500 shrink-0">{fmtAgo(ev.triggered_at)}</span>
            </div>
          ))
        )}
      </Card>
    </div>
  );
}
