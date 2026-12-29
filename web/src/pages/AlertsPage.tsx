import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Bell, Check, CheckCircle2, ChevronDown, Clock, Filter, Pencil, Plus, Search, Trash2, X } from 'lucide-react';
import { api, type Agent, type AlertEvent, type AlertEventCounts, type AlertRule, type HTTPProbe } from '../lib/api';
import { fmtAgo, fmtDateTime, fmtDuration } from '../lib/format';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

const SERVER_METRICS: Record<string, string> = {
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

const PROBE_METRICS: Record<string, string> = {
  probe_down: 'Sonde HTTP indisponible (Down)',
  probe_latency_ms: 'Latence sonde HTTP (ms)',
  probe_tls_expiry: 'Expiration certificat SSL (jours)',
};

const METRICS: Record<AlertRule['metric'], string> = {
  ...SERVER_METRICS,
  ...PROBE_METRICS,
} as Record<AlertRule['metric'], string>;

const OPERATORS: Record<AlertRule['operator'], string> = {
  gt: '>',
  gte: '≥',
  lt: '<',
  lte: '≤',
};

const BINARY_METRICS = new Set<AlertRule['metric']>(['offline', 'os_reboot_required', 'fail2ban_down', 'probe_down']);
const FIXED_GT_METRICS = new Set<AlertRule['metric']>(['docker_unhealthy', 'os_security_updates']);
const PROBE_METRIC_SET = new Set<AlertRule['metric']>(['probe_down', 'probe_latency_ms', 'probe_tls_expiry']);
const PAGE_SIZE = 50;

function isProbeTarget(target: string): boolean {
  return target === 'probes:all' || target.startsWith('probe:');
}

function isProbeMetric(m: AlertRule['metric']): boolean {
  return PROBE_METRIC_SET.has(m);
}

function defaultThresholdFor(m: AlertRule['metric']): string {
  if (m === 'temp_max') return '80';
  if (m === 'docker_unhealthy' || m === 'os_security_updates') return '0';
  if (m === 'cpu_pct' || m === 'mem_pct') return '90';
  if (m === 'disk_used_pct') return '85';
  if (m === 'load_1') return '4';
  if (m === 'probe_latency_ms') return '1000';
  if (m === 'probe_tls_expiry') return '14';
  return '0';
}

interface RuleDraft {
  target: string; // "" = Tous | "tag:<name>" | "<agent_id>" | "probes:all" | "probe:<id>"
  metric: AlertRule['metric'];
  operator: AlertRule['operator'];
  threshold: string;
  forSec: string;
  severity: 'auto' | 'warning' | 'critical';
  enabled: boolean;
}

function parseRuleTarget(target: string): { agent_id: string | null; probe_id: string | null; target_tag: string } {
  if (target === 'probes:all') {
    return { agent_id: null, probe_id: null, target_tag: '' };
  }
  if (target.startsWith('probe:')) {
    return { agent_id: null, probe_id: target.slice(6), target_tag: '' };
  }
  if (target.startsWith('tag:')) {
    return { agent_id: null, probe_id: null, target_tag: target.slice(4) };
  }
  return { agent_id: target || null, probe_id: null, target_tag: '' };
}

function ruleToTabKey(ru: AlertRule): string {
  if (isProbeMetric(ru.metric)) {
    return ru.probe_id ? `probe:${ru.probe_id}` : 'probes:all';
  }
  if (ru.agent_id) return ru.agent_id;
  if (ru.target_tag) return `tag:${ru.target_tag}`;
  return 'all';
}

export function AlertsPage({ agents, onRefresh }: { agents: Agent[]; onRefresh: () => void }) {
  const [rules, setRules] = useState<AlertRule[]>([]);
  const [probes, setProbes] = useState<HTTPProbe[]>([]);
  const [events, setEvents] = useState<AlertEvent[]>([]);
  const [totalEvents, setTotalEvents] = useState(0);
  const [counts, setCounts] = useState<AlertEventCounts>({ total: 0, firing: 0, resolved: 0 });
  const [loadingEvents, setLoadingEvents] = useState(false);

  // Formulaire de création
  const [target, setTarget] = useState('');
  const [metric, setMetric] = useState<AlertRule['metric']>('cpu_pct');
  const [operator, setOperator] = useState<AlertRule['operator']>('gt');
  const [threshold, setThreshold] = useState('90');
  const [forSec, setForSec] = useState('300');
  const [severity, setSeverity] = useState<'auto' | 'warning' | 'critical'>('auto');

  // Édition inline d'une règle & onglets par serveur
  const [activeRuleTab, setActiveRuleTab] = useState<string>('all');
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<RuleDraft | null>(null);
  const [confirmDeleteRuleId, setConfirmDeleteRuleId] = useState<string | null>(null);

  // Filtres historique
  const [stateFilter, setStateFilter] = useState<'' | 'firing' | 'resolved'>('');
  const [agentFilter, setAgentFilter] = useState('');
  const [metricFilter, setMetricFilter] = useState('');
  const [queryFilter, setQueryFilter] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [confirmPurge, setConfirmPurge] = useState<'resolved' | 'all' | null>(null);

  const [error, setError] = useState('');

  useEffect(() => {
    const t = setTimeout(() => setDebouncedQuery(queryFilter.trim()), 250);
    return () => clearTimeout(t);
  }, [queryFilter]);

  const loadRules = useCallback(async () => {
    const [r, p] = await Promise.all([api.listRules(), api.listProbes().catch(() => ({ probes: [] }))]);
    setRules(r.rules || []);
    setProbes(p.probes || []);
  }, []);

  const loadEvents = useCallback(
    async (offset = 0, append = false) => {
      setLoadingEvents(true);
      try {
        const res = await api.listAlertEvents({
          state: stateFilter || undefined,
          agent_id: agentFilter || undefined,
          metric: metricFilter || undefined,
          q: debouncedQuery || undefined,
          limit: PAGE_SIZE,
          offset,
        });
        setEvents((prev) => (append ? [...prev, ...(res.events || [])] : res.events || []));
        setTotalEvents(res.total ?? (res.events || []).length);
        if (res.counts) setCounts(res.counts);
      } finally {
        setLoadingEvents(false);
      }
    },
    [stateFilter, agentFilter, metricFilter, debouncedQuery],
  );

  const loadAll = useCallback(async () => {
    try {
      setError('');
      await Promise.all([loadRules(), loadEvents(0, false)]);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de charger les alertes');
    }
  }, [loadRules, loadEvents, onRefresh]);

  useEffect(() => {
    void loadRules().catch((err) => setError(err instanceof Error ? err.message : 'Impossible de charger les règles'));
  }, [loadRules]);

  useEffect(() => {
    void loadEvents(0, false).catch((err) =>
      setError(err instanceof Error ? err.message : 'Impossible de charger l’historique'),
    );
  }, [loadEvents]);

  const allTags = useMemo(() => {
    const set = new Set<string>();
    for (const a of agents) {
      for (const t of a.tags || []) set.add(t);
    }
    for (const ru of rules) {
      if (ru.target_tag) set.add(ru.target_tag);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b, 'fr', { sensitivity: 'base' }));
  }, [agents, rules]);

  const globalRules = useMemo(() => rules.filter((ru) => !isProbeMetric(ru.metric) && !ru.agent_id && !ru.target_tag), [rules]);

  const serverTabs = useMemo(() => {
    const countsByKey = new Map<string, { id: string; name: string; count: number; order: number }>();
    for (const ru of rules) {
      if (isProbeMetric(ru.metric)) {
        const k = ru.probe_id ? `probe:${ru.probe_id}` : 'probes:all';
        const cur = countsByKey.get(k);
        if (cur) cur.count++;
        else {
          const pName = ru.probe_id ? probes.find((p) => p.id === ru.probe_id)?.name || ru.probe_id : '';
          countsByKey.set(k, {
            id: k,
            name: ru.probe_id ? `Sonde : ${pName}` : 'Toutes les sondes',
            count: 1,
            order: ru.probe_id ? 3 : 2,
          });
        }
      } else if (ru.agent_id) {
        const cur = countsByKey.get(ru.agent_id);
        if (cur) cur.count++;
        else {
          countsByKey.set(ru.agent_id, {
            id: ru.agent_id,
            name: agents.find((a) => a.id === ru.agent_id)?.name || ru.agent_id,
            count: 1,
            order: 1,
          });
        }
      } else if (ru.target_tag) {
        const k = `tag:${ru.target_tag}`;
        const cur = countsByKey.get(k);
        if (cur) cur.count++;
        else {
          countsByKey.set(k, {
            id: k,
            name: `Tag : ${ru.target_tag}`,
            count: 1,
            order: 0,
          });
        }
      }
    }
    return Array.from(countsByKey.values()).sort((a, b) => {
      if (a.order !== b.order) return a.order - b.order;
      return a.name.localeCompare(b.name, 'fr', { sensitivity: 'base' });
    });
  }, [rules, agents, probes]);

  useEffect(() => {
    if (activeRuleTab !== 'all' && !serverTabs.some((t) => t.id === activeRuleTab)) {
      setActiveRuleTab('all');
    }
  }, [activeRuleTab, serverTabs]);

  const visibleRules = useMemo(
    () => (activeRuleTab === 'all' ? globalRules : rules.filter((ru) => ruleToTabKey(ru) === activeRuleTab)),
    [activeRuleTab, globalRules, rules],
  );

  const onTargetChange = (nextTarget: string) => {
    setTarget(nextTarget);
    if (isProbeTarget(nextTarget) && !isProbeMetric(metric)) {
      setMetric('probe_down');
      setOperator('gt');
      setThreshold('0');
      setForSec('60');
    } else if (!isProbeTarget(nextTarget) && isProbeMetric(metric)) {
      setMetric('cpu_pct');
      setOperator('gt');
      setThreshold('90');
      setForSec('300');
    }
  };

  const selectRuleTab = (tabId: string) => {
    setActiveRuleTab(tabId);
    onTargetChange(tabId === 'all' ? '' : tabId);
    setConfirmDeleteRuleId(null);
  };

  const onMetricChange = (next: AlertRule['metric']) => {
    setMetric(next);
    setThreshold(defaultThresholdFor(next));
    if (next === 'probe_tls_expiry') {
      setOperator('lte');
    } else if (BINARY_METRICS.has(next) || FIXED_GT_METRICS.has(next) || next === 'probe_latency_ms') {
      setOperator('gt');
    }
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      const parsed = parseRuleTarget(target);
      await api.createRule({
        agent_id: parsed.agent_id,
        probe_id: parsed.probe_id,
        target_tag: parsed.target_tag || undefined,
        metric,
        operator: BINARY_METRICS.has(metric) || FIXED_GT_METRICS.has(metric) ? 'gt' : operator,
        threshold: BINARY_METRICS.has(metric) ? 0 : Number(threshold) || 0,
        for_seconds: Math.max(0, Number(forSec) || 0),
        severity,
      });
      setActiveRuleTab(target || 'all');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de créer la règle');
    }
  };

  const startEdit = (ru: AlertRule) => {
    setConfirmDeleteRuleId(null);
    setEditingId(ru.id);
    setEditDraft({
      target: isProbeMetric(ru.metric)
        ? ru.probe_id
          ? `probe:${ru.probe_id}`
          : 'probes:all'
        : ru.agent_id
          ? ru.agent_id
          : ru.target_tag
            ? `tag:${ru.target_tag}`
            : '',
      metric: ru.metric,
      operator: ru.operator || 'gt',
      threshold: String(ru.threshold ?? 0),
      forSec: String(ru.for_seconds ?? 60),
      severity: ru.severity || 'auto',
      enabled: ru.enabled,
    });
  };

  const cancelEdit = () => {
    setEditingId(null);
    setEditDraft(null);
  };

  const saveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingId || !editDraft) return;
    setError('');
    try {
      const parsed = parseRuleTarget(editDraft.target);
      await api.updateRule(editingId, {
        agent_id: parsed.agent_id,
        probe_id: parsed.probe_id,
        target_tag: parsed.target_tag || undefined,
        metric: editDraft.metric,
        operator: BINARY_METRICS.has(editDraft.metric) || FIXED_GT_METRICS.has(editDraft.metric) ? 'gt' : editDraft.operator,
        threshold: BINARY_METRICS.has(editDraft.metric) ? 0 : Number(editDraft.threshold) || 0,
        for_seconds: Math.max(0, Number(editDraft.forSec) || 0),
        severity: editDraft.severity,
        enabled: editDraft.enabled,
      });
      const nextTab = editDraft.target || 'all';
      setEditingId(null);
      setEditDraft(null);
      setActiveRuleTab(nextTab);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de mettre à jour la règle');
    }
  };

  const toggleRule = async (ru: AlertRule) => {
    setError('');
    try {
      await api.toggleRule(ru.id, !ru.enabled);
      await loadRules();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de modifier la règle');
    }
  };

  const removeRule = async (ru: AlertRule) => {
    setError('');
    try {
      await api.deleteRule(ru.id);
      setConfirmDeleteRuleId(null);
      if (editingId === ru.id) cancelEdit();
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer la règle');
    }
  };

  const resolveEvent = async (ev: AlertEvent) => {
    setError('');
    try {
      await api.resolveAlertEvent(ev.id);
      await loadEvents(0, false);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de résoudre l’alerte');
    }
  };

  const deleteEvent = async (ev: AlertEvent) => {
    setError('');
    try {
      await api.deleteAlertEvent(ev.id);
      await loadEvents(0, false);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer l’événement');
    }
  };

  const purgeEvents = async (scope: 'resolved' | 'all') => {
    setError('');
    try {
      await api.purgeAlertEvents(scope);
      setConfirmPurge(null);
      await loadEvents(0, false);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de purger l’historique');
    }
  };

  const hasActiveFilters = Boolean(stateFilter || agentFilter || metricFilter || queryFilter);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Alertes & Seuils</h1>
        <p className="text-sm text-zinc-500 mt-0.5">
          Définissez et ajustez vos seuils de surveillance, puis suivez et gérez l’historique des déclenchements.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-600 dark:text-red-400 flex items-center justify-between gap-2">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')} className="hover:text-red-500 dark:hover:text-red-300">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Création d'une règle */}
      <Card className="p-4">
        <form onSubmit={create} className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-7 gap-3 items-end">
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Cible</label>
            <Select className="w-full" value={target} onChange={(e) => onTargetChange(e.target.value)}>
              <option value="">Tous les serveurs</option>
              {allTags.length > 0 && (
                <optgroup label="Par tag">
                  {allTags.map((t) => (
                    <option key={`tag:${t}`} value={`tag:${t}`}>
                      Tag : {t}
                    </option>
                  ))}
                </optgroup>
              )}
              <optgroup label="Serveurs">
                {agents.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </optgroup>
              <optgroup label="Sondes HTTP">
                <option value="probes:all">Toutes les sondes HTTP</option>
                {probes.map((p) => (
                  <option key={`probe:${p.id}`} value={`probe:${p.id}`}>
                    Sonde : {p.name}
                  </option>
                ))}
              </optgroup>
            </Select>
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Métrique</label>
            <Select className="w-full" value={metric} onChange={(e) => onMetricChange(e.target.value as AlertRule['metric'])}>
              {Object.entries(isProbeTarget(target) ? PROBE_METRICS : SERVER_METRICS).map(([k, lbl]) => (
                <option key={k} value={k}>
                  {lbl}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Condition</label>
            <Select
              className="w-full"
              disabled={BINARY_METRICS.has(metric) || FIXED_GT_METRICS.has(metric)}
              value={BINARY_METRICS.has(metric) || FIXED_GT_METRICS.has(metric) ? 'gt' : operator}
              onChange={(e) => setOperator(e.target.value as AlertRule['operator'])}
            >
              <option value="gt">&gt; Supérieur à</option>
              <option value="gte">≥ Supérieur ou égal</option>
              <option value="lt">&lt; Inférieur à</option>
              <option value="lte">≤ Inférieur ou égal</option>
            </Select>
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Seuil</label>
            <Input
              type="number"
              step="0.1"
              disabled={BINARY_METRICS.has(metric)}
              value={threshold}
              onChange={(e) => setThreshold(e.target.value)}
            />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Pendant (s)</label>
            <Input type="number" min="0" max="86400" value={forSec} onChange={(e) => setForSec(e.target.value)} />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Sévérité</label>
            <Select
              className="w-full"
              value={severity}
              onChange={(e) => setSeverity(e.target.value as 'auto' | 'warning' | 'critical')}
            >
              <option value="auto">Auto</option>
              <option value="warning">Avertissement</option>
              <option value="critical">Critique</option>
            </Select>
          </div>
          <Button type="submit" variant="primary" className="w-full">
            <Plus className="h-4 w-4" />
            Ajouter
          </Button>
        </form>
      </Card>

      {/* Règles configurées */}
      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 space-y-3">
          <div className="font-semibold text-sm flex items-center gap-2">
            <Bell className="h-4 w-4 text-violet-500" />
            Règles configurées ({rules.length})
          </div>
          <div className="flex items-center gap-1.5 flex-wrap">
            <button
              type="button"
              onClick={() => selectRuleTab('all')}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border ${
                activeRuleTab === 'all'
                  ? 'bg-violet-600 text-white border-violet-600'
                  : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
              }`}
            >
              Tous ({globalRules.length})
            </button>
            {serverTabs.map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => selectRuleTab(tab.id)}
                className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border ${
                  activeRuleTab === tab.id
                    ? 'bg-violet-600 text-white border-violet-600'
                    : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
                }`}
              >
                {tab.name} ({tab.count})
              </button>
            ))}
          </div>
        </div>
        {visibleRules.length === 0 ? (
          <p className="p-6 text-center text-xs text-zinc-500">
            {rules.length === 0
              ? 'Aucune règle configurée.'
              : 'Aucune règle globale dans « Tous » (consultez les onglets serveurs ci-dessus).'}
          </p>
        ) : (
          visibleRules.map((ru) => {
            const ruleTargetLabel = isProbeMetric(ru.metric)
              ? ru.probe_id
                ? `Sonde : ${probes.find((p) => p.id === ru.probe_id)?.name || ru.probe_id}`
                : 'Toutes les sondes HTTP'
              : ru.agent_id
                ? agents.find((a) => a.id === ru.agent_id)?.name || ru.agent_id
                : ru.target_tag
                  ? `Tag : ${ru.target_tag}`
                  : 'Tous les serveurs';
            const isEditing = editingId === ru.id && editDraft !== null;
            const isConfirmingDelete = confirmDeleteRuleId === ru.id;

            if (isEditing && editDraft) {
              const editIsBinary = BINARY_METRICS.has(editDraft.metric);
              const editFixedGt = editIsBinary || FIXED_GT_METRICS.has(editDraft.metric);
              const editTargetIsProbe = isProbeTarget(editDraft.target);
              return (
                <form key={ru.id} onSubmit={saveEdit} className="p-4 bg-zinc-50/70 dark:bg-zinc-900/50 space-y-3">
                  <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Cible</label>
                      <Select
                        className="w-full"
                        value={editDraft.target}
                        onChange={(e) => {
                          const nextTarget = e.target.value;
                          let nextMetric = editDraft.metric;
                          let nextThreshold = editDraft.threshold;
                          let nextOp = editDraft.operator;
                          if (isProbeTarget(nextTarget) && !isProbeMetric(nextMetric)) {
                            nextMetric = 'probe_down';
                            nextThreshold = '0';
                            nextOp = 'gt';
                          } else if (!isProbeTarget(nextTarget) && isProbeMetric(nextMetric)) {
                            nextMetric = 'cpu_pct';
                            nextThreshold = '90';
                            nextOp = 'gt';
                          }
                          setEditDraft({
                            ...editDraft,
                            target: nextTarget,
                            metric: nextMetric,
                            threshold: nextThreshold,
                            operator: nextOp,
                          });
                        }}
                      >
                        <option value="">Tous les serveurs</option>
                        {allTags.length > 0 && (
                          <optgroup label="Par tag">
                            {allTags.map((t) => (
                              <option key={`tag:${t}`} value={`tag:${t}`}>
                                Tag : {t}
                              </option>
                            ))}
                          </optgroup>
                        )}
                        <optgroup label="Serveurs">
                          {agents.map((a) => (
                            <option key={a.id} value={a.id}>
                              {a.name}
                            </option>
                          ))}
                        </optgroup>
                        <optgroup label="Sondes HTTP">
                          <option value="probes:all">Toutes les sondes HTTP</option>
                          {probes.map((p) => (
                            <option key={`probe:${p.id}`} value={`probe:${p.id}`}>
                              Sonde : {p.name}
                            </option>
                          ))}
                        </optgroup>
                      </Select>
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Métrique</label>
                      <Select
                        className="w-full"
                        value={editDraft.metric}
                        onChange={(e) => {
                          const next = e.target.value as AlertRule['metric'];
                          setEditDraft({
                            ...editDraft,
                            metric: next,
                            threshold: defaultThresholdFor(next),
                            operator:
                              next === 'probe_tls_expiry'
                                ? 'lte'
                                : BINARY_METRICS.has(next) || FIXED_GT_METRICS.has(next) || next === 'probe_latency_ms'
                                  ? 'gt'
                                  : editDraft.operator,
                          });
                        }}
                      >
                        {Object.entries(editTargetIsProbe ? PROBE_METRICS : SERVER_METRICS).map(([k, lbl]) => (
                          <option key={k} value={k}>
                            {lbl}
                          </option>
                        ))}
                      </Select>
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Condition</label>
                      <Select
                        className="w-full"
                        disabled={editFixedGt}
                        value={editFixedGt ? 'gt' : editDraft.operator}
                        onChange={(e) => setEditDraft({ ...editDraft, operator: e.target.value as AlertRule['operator'] })}
                      >
                        <option value="gt">&gt; Supérieur à</option>
                        <option value="gte">≥ Supérieur ou égal</option>
                        <option value="lt">&lt; Inférieur à</option>
                        <option value="lte">≤ Inférieur ou égal</option>
                      </Select>
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Seuil</label>
                      <Input
                        type="number"
                        step="0.1"
                        disabled={editIsBinary}
                        value={editDraft.threshold}
                        onChange={(e) => setEditDraft({ ...editDraft, threshold: e.target.value })}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Pendant (s)</label>
                      <Input
                        type="number"
                        min="0"
                        max="86400"
                        value={editDraft.forSec}
                        onChange={(e) => setEditDraft({ ...editDraft, forSec: e.target.value })}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-zinc-500 mb-1">Sévérité</label>
                      <Select
                        className="w-full"
                        value={editDraft.severity}
                        onChange={(e) =>
                          setEditDraft({ ...editDraft, severity: e.target.value as 'auto' | 'warning' | 'critical' })
                        }
                      >
                        <option value="auto">Auto</option>
                        <option value="warning">Avertissement</option>
                        <option value="critical">Critique</option>
                      </Select>
                    </div>
                  </div>
                  <div className="flex items-center justify-end gap-2">
                    <Button type="button" size="sm" variant="ghost" onClick={cancelEdit}>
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

            return (
              <div key={ru.id} className="p-4 flex flex-wrap items-center justify-between gap-2 text-sm">
                <div className={`flex items-center gap-2 flex-wrap ${ru.enabled ? '' : 'opacity-60'}`}>
                  <Badge tone="accent">{ruleTargetLabel}</Badge>
                  <span className="font-medium">{METRICS[ru.metric] || ru.metric}</span>
                  {!BINARY_METRICS.has(ru.metric) && (
                    <span className="font-mono text-xs text-zinc-500">
                      {OPERATORS[ru.operator] || '>'} {ru.threshold}
                    </span>
                  )}
                  <span className="text-xs text-zinc-500">pendant {fmtDuration(ru.for_seconds)}</span>
                  {ru.severity && ru.severity !== 'auto' && (
                    <Badge tone={ru.severity === 'critical' ? 'err' : 'warn'}>
                      {ru.severity === 'critical' ? 'Critique' : 'Avertissement'}
                    </Badge>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  <Button size="sm" variant={ru.enabled ? 'default' : 'ghost'} onClick={() => void toggleRule(ru)}>
                    {ru.enabled ? 'Active' : 'En pause'}
                  </Button>
                  <Button size="sm" variant="ghost" title="Modifier la règle" onClick={() => startEdit(ru)}>
                    <Pencil className="h-3.5 w-3.5" />
                  </Button>
                  {isConfirmingDelete ? (
                    <div className="flex items-center gap-1">
                      <Button size="sm" variant="danger" onClick={() => void removeRule(ru)}>
                        Confirmer
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setConfirmDeleteRuleId(null)}>
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  ) : (
                    <Button
                      size="sm"
                      variant="danger"
                      title="Supprimer la règle"
                      onClick={() => setConfirmDeleteRuleId(ru.id)}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>
            );
          })
        )}
      </Card>

      {/* Historique des alertes */}
      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-sm">Historique des alertes</span>
              <Badge tone={counts.firing > 0 ? 'err' : 'neutral'}>{counts.firing} en cours</Badge>
              <Badge tone="ok">{counts.resolved} résolue{counts.resolved > 1 ? 's' : ''}</Badge>
            </div>

            {counts.total > 0 && (
              <div className="flex items-center gap-2 flex-wrap">
                {confirmPurge ? (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="text-zinc-500">
                      {confirmPurge === 'all' ? 'Vider tout l’historique ?' : 'Supprimer toutes les résolues ?'}
                    </span>
                    <Button size="sm" variant="danger" onClick={() => void purgeEvents(confirmPurge)}>
                      Confirmer
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setConfirmPurge(null)}>
                      Annuler
                    </Button>
                  </div>
                ) : (
                  <>
                    {counts.resolved > 0 && (
                      <Button size="sm" variant="ghost" onClick={() => setConfirmPurge('resolved')}>
                        Nettoyer résolues
                      </Button>
                    )}
                    <Button size="sm" variant="danger" onClick={() => setConfirmPurge('all')}>
                      <Trash2 className="h-3.5 w-3.5" />
                      Tout vider
                    </Button>
                  </>
                )}
              </div>
            )}
          </div>

          {/* Barre de filtres */}
          <div className="flex flex-wrap items-center gap-2">
            <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 p-0.5 text-xs">
              {(
                [
                  ['', 'Toutes'],
                  ['firing', 'En cours'],
                  ['resolved', 'Résolues'],
                ] as const
              ).map(([val, label]) => (
                <button
                  key={val || 'all'}
                  type="button"
                  onClick={() => setStateFilter(val)}
                  className={`px-2.5 py-1 rounded-md transition ${
                    stateFilter === val
                      ? 'bg-violet-600 text-white font-medium'
                      : 'text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>

            <Select className="text-xs h-8" value={agentFilter} onChange={(e) => setAgentFilter(e.target.value)}>
              <option value="">Tous les serveurs</option>
              {agents.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>

            <Select className="text-xs h-8" value={metricFilter} onChange={(e) => setMetricFilter(e.target.value)}>
              <option value="">Toutes les métriques</option>
              {Object.entries(METRICS).map(([k, lbl]) => (
                <option key={k} value={k}>
                  {lbl}
                </option>
              ))}
            </Select>

            <div className="relative flex-1 min-w-[180px]">
              <Search className="h-3.5 w-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                className="pl-8 h-8 text-xs"
                placeholder="Rechercher un message ou serveur..."
                value={queryFilter}
                onChange={(e) => setQueryFilter(e.target.value)}
              />
            </div>

            {hasActiveFilters && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setStateFilter('');
                  setAgentFilter('');
                  setMetricFilter('');
                  setQueryFilter('');
                }}
              >
                <Filter className="h-3.5 w-3.5" />
                Réinitialiser
              </Button>
            )}
          </div>
        </div>

        {events.length === 0 ? (
          <p className="p-6 text-center text-xs text-zinc-500">
            {loadingEvents
              ? 'Chargement de l’historique...'
              : hasActiveFilters
                ? 'Aucun événement ne correspond aux filtres.'
                : 'Aucun événement enregistré.'}
          </p>
        ) : (
          <>
            {events.map((ev) => {
              const durationSec =
                ev.state === 'resolved' && ev.resolved_at
                  ? Math.max(0, ev.resolved_at - ev.triggered_at)
                  : Math.max(0, Math.floor(Date.now() / 1000) - ev.triggered_at);
              const metricLabel = METRICS[ev.metric as AlertRule['metric']] || ev.metric;

              return (
                <div key={ev.id} className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <Badge tone={ev.state === 'firing' ? (ev.severity === 'critical' ? 'err' : 'warn') : 'ok'}>
                        {ev.state === 'firing' ? 'En cours' : 'Résolue'}
                      </Badge>
                      <span className="font-medium text-sm">{ev.agent_name}</span>
                      <span className="text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 dark:bg-zinc-800 text-zinc-600 dark:text-zinc-400">
                        {metricLabel}
                      </span>
                    </div>
                    <p className="text-xs text-zinc-500 break-words">{ev.message}</p>
                    <div className="flex items-center gap-3 flex-wrap text-[11px] text-zinc-400">
                      <span title={fmtDateTime(ev.triggered_at)}>
                        Déclenchée {fmtAgo(ev.triggered_at)} ({fmtDateTime(ev.triggered_at)})
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <Clock className="h-3 w-3" />
                        {ev.state === 'resolved' ? `Durée : ${fmtDuration(durationSec)}` : `En cours depuis ${fmtDuration(durationSec)}`}
                      </span>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
                    {ev.state === 'firing' && (
                      <Button
                        size="sm"
                        variant="default"
                        title="Marquer cette alerte comme résolue"
                        onClick={() => void resolveEvent(ev)}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        Résoudre
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant="ghost"
                      title="Supprimer cet événement"
                      onClick={() => void deleteEvent(ev)}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-zinc-500 hover:text-red-500" />
                    </Button>
                  </div>
                </div>
              );
            })}

            {events.length < totalEvents && (
              <div className="p-3 text-center">
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={loadingEvents}
                  onClick={() => void loadEvents(events.length, true)}
                >
                  <ChevronDown className="h-3.5 w-3.5" />
                  {loadingEvents ? 'Chargement...' : `Voir plus (${totalEvents - events.length} restant${totalEvents - events.length > 1 ? 's' : ''})`}
                </Button>
              </div>
            )}
          </>
        )}
      </Card>
    </div>
  );
}
