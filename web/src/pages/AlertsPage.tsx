import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  CheckCircle2,
  ChevronDown,
  Clock,
  Copy,
  Filter,
  Globe,
  RotateCcw,
  Search,
  Server,
  Tag,
  Trash2,
  X,
} from 'lucide-react';
import { api, type Agent, type AlertEvent, type AlertEventCounts, type AlertRule, type HTTPProbe } from '../lib/api';
import { fmtAgo, fmtDateTime, fmtDuration } from '../lib/format';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';
import { MaintenanceWindowsCard } from '../components/MaintenanceWindowsCard';

interface MetricDef {
  key: AlertRule['metric'];
  label: string;
  desc: string;
  unit: string;
  binary?: boolean;
  fixedOp?: AlertRule['operator'];
  defaultOp: AlertRule['operator'];
  defaultThreshold: number;
  defaultForSec: number;
  defaultSeverity: 'auto' | 'warning' | 'critical';
  step?: string;
  min?: number;
  max?: number;
}

const SERVER_METRIC_DEFS: MetricDef[] = [
  {
    key: 'offline',
    label: 'Serveur hors ligne',
    desc: 'Alerte lorsque l’agent ne répond plus',
    unit: '',
    binary: true,
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 60,
    defaultSeverity: 'critical',
  },
  {
    key: 'cpu_pct',
    label: 'CPU',
    desc: 'Utilisation processeur globale',
    unit: '%',
    defaultOp: 'gt',
    defaultThreshold: 90,
    defaultForSec: 300,
    defaultSeverity: 'auto',
    step: '1',
    min: 1,
    max: 100,
  },
  {
    key: 'mem_pct',
    label: 'Mémoire (RAM)',
    desc: 'Pourcentage de RAM utilisée',
    unit: '%',
    defaultOp: 'gt',
    defaultThreshold: 90,
    defaultForSec: 300,
    defaultSeverity: 'auto',
    step: '1',
    min: 1,
    max: 100,
  },
  {
    key: 'disk_used_pct',
    label: 'Disque',
    desc: 'Espace disque occupé (partition la plus pleine)',
    unit: '%',
    defaultOp: 'gt',
    defaultThreshold: 85,
    defaultForSec: 300,
    defaultSeverity: 'auto',
    step: '1',
    min: 1,
    max: 100,
  },
  {
    key: 'temp_max',
    label: 'Température max',
    desc: 'Sonde thermique la plus élevée',
    unit: '°C',
    defaultOp: 'gt',
    defaultThreshold: 80,
    defaultForSec: 120,
    defaultSeverity: 'auto',
    step: '1',
    min: 20,
    max: 150,
  },
  {
    key: 'load_1',
    label: 'Load Average (1m)',
    desc: 'Charge système sur la dernière minute',
    unit: '',
    defaultOp: 'gt',
    defaultThreshold: 4,
    defaultForSec: 300,
    defaultSeverity: 'auto',
    step: '0.5',
    min: 0.1,
    max: 256,
  },
  {
    key: 'docker_unhealthy',
    label: 'Conteneurs Docker',
    desc: 'Conteneurs arrêtés ou en état unhealthy',
    unit: '',
    fixedOp: 'gt',
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 120,
    defaultSeverity: 'auto',
    step: '1',
    min: 0,
    max: 500,
  },
  {
    key: 'os_security_updates',
    label: 'MAJ de sécurité OS',
    desc: 'Paquets de sécurité en attente d’installation',
    unit: '',
    fixedOp: 'gt',
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 0,
    defaultSeverity: 'warning',
    step: '1',
    min: 0,
    max: 500,
  },
  {
    key: 'os_reboot_required',
    label: 'Redémarrage requis',
    desc: 'Le système demande un redémarrage (noyau / libs)',
    unit: '',
    binary: true,
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 0,
    defaultSeverity: 'warning',
  },
  {
    key: 'fail2ban_down',
    label: 'Fail2ban inactif',
    desc: 'Service Fail2ban arrêté ou absent',
    unit: '',
    binary: true,
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 60,
    defaultSeverity: 'critical',
  },
  {
    key: 'smart_failed',
    label: 'Disque SMART défaillant',
    desc: 'Disque en état SMART FAILED ou avec secteurs réalloués',
    unit: '',
    fixedOp: 'gt',
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 0,
    defaultSeverity: 'critical',
    step: '1',
    min: 0,
    max: 64,
  },
  {
    key: 'service_down',
    label: 'Service systemd arrêté',
    desc: 'Un ou plusieurs services système surveillés sont inactifs',
    unit: '',
    fixedOp: 'gt',
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 60,
    defaultSeverity: 'warning',
    step: '1',
    min: 0,
    max: 64,
  },
];

const PROBE_METRIC_DEFS: MetricDef[] = [
  {
    key: 'probe_down',
    label: 'Service indisponible (Down)',
    desc: 'Timeout, erreur réseau ou mauvais code HTTP',
    unit: '',
    binary: true,
    defaultOp: 'gt',
    defaultThreshold: 0,
    defaultForSec: 60,
    defaultSeverity: 'critical',
  },
  {
    key: 'probe_latency_ms',
    label: 'Latence HTTP',
    desc: 'Temps de réponse supérieur au seuil',
    unit: 'ms',
    defaultOp: 'gt',
    defaultThreshold: 1000,
    defaultForSec: 120,
    defaultSeverity: 'warning',
    step: '50',
    min: 10,
    max: 60000,
  },
  {
    key: 'probe_tls_expiry',
    label: 'Expiration certificat SSL',
    desc: 'Jours restants avant expiration du certificat TLS',
    unit: 'j',
    defaultOp: 'lte',
    defaultThreshold: 14,
    defaultForSec: 0,
    defaultSeverity: 'auto',
    step: '1',
    min: 1,
    max: 365,
  },
];

const ALL_METRIC_LABELS: Record<string, string> = Object.fromEntries(
  [...SERVER_METRIC_DEFS, ...PROBE_METRIC_DEFS].map((m) => [m.key, m.label]),
);

const PROBE_METRIC_SET = new Set<AlertRule['metric']>(PROBE_METRIC_DEFS.map((m) => m.key));

const DURATION_PRESETS = [
  { value: 0, label: 'Immédiat' },
  { value: 30, label: '30 s' },
  { value: 60, label: '1 min' },
  { value: 120, label: '2 min' },
  { value: 300, label: '5 min' },
  { value: 600, label: '10 min' },
  { value: 900, label: '15 min' },
  { value: 1800, label: '30 min' },
  { value: 3600, label: '1 h' },
];

const OPERATORS: Record<AlertRule['operator'], string> = {
  gt: '>',
  gte: '≥',
  lt: '<',
  lte: '≤',
};

const PAGE_SIZE = 50;

function isProbeTarget(target: string): boolean {
  return target === 'probes:all' || target.startsWith('probe:');
}

function isProbeMetric(m: AlertRule['metric']): boolean {
  return PROBE_METRIC_SET.has(m);
}

function parseTarget(target: string): { agent_id: string | null; probe_id: string | null; target_tag: string } {
  if (target === 'probes:all') return { agent_id: null, probe_id: null, target_tag: '' };
  if (target.startsWith('probe:')) return { agent_id: null, probe_id: target.slice(6), target_tag: '' };
  if (target.startsWith('tag:')) return { agent_id: null, probe_id: null, target_tag: target.slice(4) };
  if (target === 'all' || target === '') return { agent_id: null, probe_id: null, target_tag: '' };
  return { agent_id: target, probe_id: null, target_tag: '' };
}

function ruleMatchesExactTarget(ru: AlertRule, target: string): boolean {
  if (isProbeTarget(target)) {
    if (!isProbeMetric(ru.metric)) return false;
    if (target === 'probes:all') return !ru.probe_id;
    return ru.probe_id === target.slice(6);
  }
  if (isProbeMetric(ru.metric)) return false;
  if (target === 'all' || target === '') return !ru.agent_id && !ru.target_tag;
  if (target.startsWith('tag:')) return !ru.agent_id && ru.target_tag === target.slice(4);
  return ru.agent_id === target;
}

function ToggleSwitch({
  checked,
  disabled,
  onChange,
  label,
}: {
  checked: boolean;
  disabled?: boolean;
  onChange: (next: boolean) => void;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors focus:outline-none focus:ring-2 focus:ring-violet-500/40 disabled:opacity-50 ${
        checked ? 'bg-violet-600' : 'bg-zinc-300 dark:bg-zinc-700'
      }`}
    >
      <span
        className={`inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow transition-transform ${
          checked ? 'translate-x-[18px]' : 'translate-x-[3px]'
        }`}
      />
    </button>
  );
}

export function AlertsPage({
  agents,
  initialTarget,
  onRefresh,
}: {
  agents: Agent[];
  initialTarget?: string | null;
  onRefresh: () => void;
}) {
  const [rules, setRules] = useState<AlertRule[]>([]);
  const [probes, setProbes] = useState<HTTPProbe[]>([]);
  const [events, setEvents] = useState<AlertEvent[]>([]);
  const [totalEvents, setTotalEvents] = useState(0);
  const [counts, setCounts] = useState<AlertEventCounts>({ total: 0, firing: 0, resolved: 0 });
  const [loadingEvents, setLoadingEvents] = useState(false);

  // Sélections indépendantes pour le bloc Serveurs et le bloc Sondes HTTP & SSL
  const [selectedServerTarget, setSelectedServerTarget] = useState<string>(() =>
    initialTarget && !isProbeTarget(initialTarget) ? initialTarget : agents[0]?.id ?? 'all',
  );
  const [selectedProbeTarget, setSelectedProbeTarget] = useState<string>(() =>
    initialTarget && isProbeTarget(initialTarget) ? initialTarget : 'probes:all',
  );

  const [localThresholds, setLocalThresholds] = useState<Record<string, string>>({});
  const [busyKeys, setBusyKeys] = useState<Record<string, boolean>>({});
  const [savedKey, setSavedKey] = useState<string | null>(null);
  const [confirmApplyAll, setConfirmApplyAll] = useState(false);
  const [applyingAll, setApplyingAll] = useState(false);
  const [applyFeedback, setApplyFeedback] = useState('');

  const probesSectionRef = useRef<HTMLDivElement | null>(null);
  const debounceTimers = useRef<Record<string, number>>({});
  const savedTimer = useRef<number | null>(null);

  // Filtres historique
  const [stateFilter, setStateFilter] = useState<'' | 'firing' | 'resolved'>('');
  const [agentFilter, setAgentFilter] = useState('');
  const [metricFilter, setMetricFilter] = useState('');
  const [queryFilter, setQueryFilter] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [confirmPurge, setConfirmPurge] = useState<'resolved' | 'all' | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!initialTarget) return;
    if (isProbeTarget(initialTarget)) {
      setSelectedProbeTarget(initialTarget);
      requestAnimationFrame(() => {
        probesSectionRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      });
    } else {
      setSelectedServerTarget(initialTarget);
    }
  }, [initialTarget]);

  useEffect(() => {
    const t = setTimeout(() => setDebouncedQuery(queryFilter.trim()), 250);
    return () => clearTimeout(t);
  }, [queryFilter]);

  useEffect(() => {
    return () => {
      for (const id of Object.values(debounceTimers.current)) window.clearTimeout(id);
      if (savedTimer.current !== null) window.clearTimeout(savedTimer.current);
    };
  }, []);

  const flashSaved = (key: string) => {
    setSavedKey(key);
    if (savedTimer.current !== null) window.clearTimeout(savedTimer.current);
    savedTimer.current = window.setTimeout(() => setSavedKey(null), 1600);
  };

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

  useEffect(() => {
    void loadRules().catch((err) => setError(err instanceof Error ? err.message : 'Impossible de charger les règles'));
  }, [loadRules]);

  useEffect(() => {
    void loadEvents(0, false).catch((err) =>
      setError(err instanceof Error ? err.message : 'Impossible de charger l’historique'),
    );
  }, [loadEvents]);

  useEffect(() => {
    setConfirmApplyAll(false);
    setApplyFeedback('');
  }, [selectedServerTarget]);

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

  const activeCountForTarget = useCallback(
    (target: string) => rules.filter((ru) => ru.enabled && ruleMatchesExactTarget(ru, target)).length,
    [rules],
  );

  const serverRulesByMetric = useMemo(() => {
    const map = new Map<AlertRule['metric'], AlertRule>();
    for (const ru of rules) {
      if (ruleMatchesExactTarget(ru, selectedServerTarget) && !map.has(ru.metric)) {
        map.set(ru.metric, ru);
      }
    }
    return map;
  }, [rules, selectedServerTarget]);

  const globalServerRulesByMetric = useMemo(() => {
    const map = new Map<AlertRule['metric'], AlertRule>();
    if (selectedServerTarget === 'all') return map;
    for (const ru of rules) {
      if (ru.enabled && ruleMatchesExactTarget(ru, 'all') && !map.has(ru.metric)) {
        map.set(ru.metric, ru);
      }
    }
    return map;
  }, [rules, selectedServerTarget]);

  const probeRulesByMetric = useMemo(() => {
    const map = new Map<AlertRule['metric'], AlertRule>();
    for (const ru of rules) {
      if (ruleMatchesExactTarget(ru, selectedProbeTarget) && !map.has(ru.metric)) {
        map.set(ru.metric, ru);
      }
    }
    return map;
  }, [rules, selectedProbeTarget]);

  const globalProbeRulesByMetric = useMemo(() => {
    const map = new Map<AlertRule['metric'], AlertRule>();
    if (selectedProbeTarget === 'probes:all') return map;
    for (const ru of rules) {
      if (ru.enabled && ruleMatchesExactTarget(ru, 'probes:all') && !map.has(ru.metric)) {
        map.set(ru.metric, ru);
      }
    }
    return map;
  }, [rules, selectedProbeTarget]);

  const isSpecificServer = selectedServerTarget !== 'all' && !selectedServerTarget.startsWith('tag:');
  const selectedServerObj = isSpecificServer ? agents.find((a) => a.id === selectedServerTarget) ?? null : null;

  const setKeyBusy = (rowKey: string, busy: boolean) => {
    setBusyKeys((prev) => ({ ...prev, [rowKey]: busy }));
  };

  const handleToggleMetric = async (
    target: string,
    def: MetricDef,
    existing: AlertRule | undefined,
    inherited: AlertRule | undefined,
    nextEnabled: boolean,
  ) => {
    const rowKey = `${target}:${def.key}`;
    setError('');
    setKeyBusy(rowKey, true);
    try {
      if (existing) {
        await api.toggleRule(existing.id, nextEnabled);
      } else if (nextEnabled) {
        const parsed = parseTarget(target);
        await api.createRule({
          agent_id: parsed.agent_id,
          probe_id: parsed.probe_id,
          target_tag: parsed.target_tag || undefined,
          metric: def.key,
          operator: def.fixedOp ?? inherited?.operator ?? def.defaultOp,
          threshold: def.binary ? 0 : (inherited?.threshold ?? def.defaultThreshold),
          for_seconds: inherited?.for_seconds ?? def.defaultForSec,
          severity: inherited?.severity ?? def.defaultSeverity,
        });
      }
      await loadRules();
      flashSaved(rowKey);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de modifier cette alerte');
    } finally {
      setKeyBusy(rowKey, false);
    }
  };

  const saveRulePatch = async (
    target: string,
    def: MetricDef,
    ru: AlertRule,
    patch: Partial<{ operator: AlertRule['operator']; threshold: number; for_seconds: number; severity: 'auto' | 'warning' | 'critical' }>,
  ) => {
    const rowKey = `${target}:${def.key}`;
    setError('');
    setKeyBusy(rowKey, true);
    try {
      await api.updateRule(ru.id, {
        agent_id: ru.agent_id,
        probe_id: ru.probe_id ?? null,
        target_tag: ru.target_tag || undefined,
        metric: ru.metric,
        operator: def.fixedOp ?? patch.operator ?? ru.operator,
        threshold: def.binary ? 0 : (patch.threshold ?? ru.threshold),
        for_seconds: patch.for_seconds ?? ru.for_seconds,
        severity: patch.severity ?? ru.severity ?? 'auto',
        enabled: ru.enabled,
      });
      await loadRules();
      flashSaved(rowKey);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible d’enregistrer le seuil');
    } finally {
      setKeyBusy(rowKey, false);
    }
  };

  const handleThresholdInput = (target: string, def: MetricDef, ru: AlertRule, raw: string) => {
    const rowKey = `${target}:${def.key}`;
    setLocalThresholds((prev) => ({ ...prev, [rowKey]: raw }));
    if (debounceTimers.current[rowKey]) {
      window.clearTimeout(debounceTimers.current[rowKey]);
    }
    const parsed = Number(raw);
    if (raw.trim() === '' || Number.isNaN(parsed)) return;
    debounceTimers.current[rowKey] = window.setTimeout(() => {
      void saveRulePatch(target, def, ru, { threshold: parsed });
    }, 450);
  };

  const handleDeleteOverride = async (target: string, def: MetricDef, ru: AlertRule) => {
    const rowKey = `${target}:${def.key}`;
    setError('');
    setKeyBusy(rowKey, true);
    try {
      await api.deleteRule(ru.id);
      setLocalThresholds((prev) => {
        const next = { ...prev };
        delete next[rowKey];
        return next;
      });
      await loadRules();
      flashSaved(rowKey);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Impossible de supprimer la règle');
    } finally {
      setKeyBusy(rowKey, false);
    }
  };

  const applyToAllServers = async () => {
    if (!selectedServerObj) return;
    const sourceRules = Array.from(serverRulesByMetric.values());
    const others = agents.filter((a) => a.id !== selectedServerObj.id);
    if (sourceRules.length === 0 || others.length === 0) return;

    setApplyingAll(true);
    setError('');
    setApplyFeedback('');
    try {
      for (const ag of others) {
        for (const src of sourceRules) {
          const existing = rules.find((r) => r.agent_id === ag.id && r.metric === src.metric);
          if (existing) {
            await api.updateRule(existing.id, {
              agent_id: ag.id,
              probe_id: null,
              metric: src.metric,
              operator: src.operator,
              threshold: src.threshold,
              for_seconds: src.for_seconds,
              severity: src.severity || 'auto',
              enabled: src.enabled,
            });
          } else {
            await api.createRule({
              agent_id: ag.id,
              probe_id: null,
              metric: src.metric,
              operator: src.operator,
              threshold: src.threshold,
              for_seconds: src.for_seconds,
              severity: src.severity || 'auto',
            });
            if (!src.enabled) {
              const refreshed = await api.listRules();
              const created = (refreshed.rules || []).find((r) => r.agent_id === ag.id && r.metric === src.metric);
              if (created) await api.toggleRule(created.id, false);
            }
          }
        }
      }
      await loadRules();
      setConfirmApplyAll(false);
      setApplyFeedback(`Configuration appliquée à ${others.length} autre${others.length > 1 ? 's' : ''} serveur${others.length > 1 ? 's' : ''}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur lors de la copie sur tous les serveurs');
    } finally {
      setApplyingAll(false);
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

  const renderMetricRow = (
    target: string,
    def: MetricDef,
    targetRules: Map<AlertRule['metric'], AlertRule>,
    globalRules: Map<AlertRule['metric'], AlertRule>,
  ) => {
    const rowKey = `${target}:${def.key}`;
    const ru = targetRules.get(def.key);
    const inherited = !ru ? globalRules.get(def.key) : undefined;
    const isOn = Boolean(ru?.enabled);
    const isBusy = Boolean(busyKeys[rowKey]);
    const isSaved = savedKey === rowKey;
    const isGlobalScope = target === 'all' || target === 'probes:all';

    const currentThresholdStr =
      localThresholds[rowKey] !== undefined
        ? localThresholds[rowKey]
        : String(ru?.threshold ?? inherited?.threshold ?? def.defaultThreshold);
    const currentOp = def.fixedOp ?? ru?.operator ?? inherited?.operator ?? def.defaultOp;
    const currentForSec = ru?.for_seconds ?? inherited?.for_seconds ?? def.defaultForSec;
    const currentSeverity = (ru?.severity || inherited?.severity || def.defaultSeverity) as
      | 'auto'
      | 'warning'
      | 'critical';

    const durationOptions = DURATION_PRESETS.some((d) => d.value === currentForSec)
      ? DURATION_PRESETS
      : [...DURATION_PRESETS, { value: currentForSec, label: fmtDuration(currentForSec) }].sort(
          (a, b) => a.value - b.value,
        );

    return (
      <div
        key={rowKey}
        className={`px-4 py-3 flex flex-col lg:flex-row lg:items-center justify-between gap-3 transition-colors ${
          isOn ? 'bg-violet-500/[0.02]' : ''
        }`}
      >
        <div className="flex items-start sm:items-center gap-3 min-w-0">
          <ToggleSwitch
            checked={isOn}
            disabled={isBusy}
            label={`Activer l'alerte ${def.label}`}
            onChange={(next) => void handleToggleMetric(target, def, ru, inherited, next)}
          />
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <span className={`text-sm font-medium ${isOn ? 'text-zinc-900 dark:text-zinc-100' : 'text-zinc-600 dark:text-zinc-400'}`}>
                {def.label}
              </span>
              {inherited && (
                <span className="text-[10px] px-1.5 py-0.5 rounded bg-zinc-100 dark:bg-zinc-800 text-zinc-500">
                  Global{!def.binary ? ` : ${OPERATORS[inherited.operator]} ${inherited.threshold}${def.unit ? ` ${def.unit}` : ''}` : ''}
                </span>
              )}
              {ru && !ru.enabled && (
                <span className="text-[10px] px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-600 dark:text-amber-400">
                  En pause
                </span>
              )}
              {isSaved && (
                <span className="inline-flex items-center gap-1 text-[11px] text-emerald-600 dark:text-emerald-400">
                  <Check className="h-3 w-3" />
                  Enregistré
                </span>
              )}
            </div>
            <p className="text-xs text-zinc-500 truncate">{def.desc}</p>
          </div>
        </div>

        {ru && (
          <div className={`flex items-center gap-2 flex-wrap shrink-0 ${isOn ? '' : 'opacity-50'}`}>
            {!def.binary && (
              <div className="inline-flex items-center gap-1">
                {def.fixedOp ? (
                  <span className="text-xs font-mono text-zinc-500 px-1">{OPERATORS[def.fixedOp]}</span>
                ) : (
                  <Select
                    className="h-8 text-xs w-14 px-1.5 font-mono"
                    value={currentOp}
                    disabled={isBusy}
                    onChange={(e) =>
                      void saveRulePatch(target, def, ru, { operator: e.target.value as AlertRule['operator'] })
                    }
                  >
                    <option value="gt">&gt;</option>
                    <option value="gte">≥</option>
                    <option value="lt">&lt;</option>
                    <option value="lte">≤</option>
                  </Select>
                )}
                <div className="relative">
                  <Input
                    type="number"
                    step={def.step || '1'}
                    min={def.min}
                    max={def.max}
                    disabled={isBusy}
                    className={`h-8 text-xs w-24 tabular-nums ${def.unit ? 'pr-7' : ''}`}
                    value={currentThresholdStr}
                    onChange={(e) => handleThresholdInput(target, def, ru, e.target.value)}
                  />
                  {def.unit && (
                    <span className="absolute right-2 top-1/2 -translate-y-1/2 text-[11px] text-zinc-400 pointer-events-none">
                      {def.unit}
                    </span>
                  )}
                </div>
              </div>
            )}

            <div className="inline-flex items-center gap-1">
              <Clock className="h-3.5 w-3.5 text-zinc-400 shrink-0" />
              <Select
                className="h-8 text-xs w-28"
                value={String(currentForSec)}
                disabled={isBusy}
                onChange={(e) => void saveRulePatch(target, def, ru, { for_seconds: Number(e.target.value) })}
              >
                {durationOptions.map((d) => (
                  <option key={d.value} value={String(d.value)}>
                    {d.label}
                  </option>
                ))}
              </Select>
            </div>

            <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 p-0.5 text-[11px]">
              {(
                [
                  ['auto', 'Auto'],
                  ['warning', 'Avert.'],
                  ['critical', 'Critique'],
                ] as const
              ).map(([sev, lbl]) => {
                const active = currentSeverity === sev;
                const activeCls =
                  sev === 'critical'
                    ? 'bg-red-500/15 text-red-600 dark:text-red-400 font-medium'
                    : sev === 'warning'
                      ? 'bg-amber-500/15 text-amber-600 dark:text-amber-300 font-medium'
                      : 'bg-zinc-200/80 dark:bg-zinc-800 text-zinc-900 dark:text-zinc-100 font-medium';
                return (
                  <button
                    key={sev}
                    type="button"
                    disabled={isBusy}
                    onClick={() => void saveRulePatch(target, def, ru, { severity: sev })}
                    className={`px-2 py-1 rounded-md transition ${
                      active ? activeCls : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'
                    }`}
                  >
                    {lbl}
                  </button>
                );
              })}
            </div>

            <Button
              size="sm"
              variant="ghost"
              disabled={isBusy}
              title={isGlobalScope ? 'Supprimer cette règle globale' : 'Supprimer ce réglage personnalisé'}
              onClick={() => void handleDeleteOverride(target, def, ru)}
            >
              {isGlobalScope ? (
                <Trash2 className="h-3.5 w-3.5 text-zinc-400 hover:text-red-500" />
              ) : (
                <RotateCcw className="h-3.5 w-3.5 text-zinc-400 hover:text-red-500" />
              )}
            </Button>
          </div>
        )}
      </div>
    );
  };

  const hasActiveFilters = Boolean(stateFilter || agentFilter || metricFilter || queryFilter);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Alertes & Seuils</h1>
        <p className="text-sm text-zinc-500 mt-0.5">
          Configurez vos alertes par serveur ou par sonde HTTP — chaque réglage est enregistré automatiquement.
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

      {applyFeedback && (
        <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-2.5 text-xs text-emerald-600 dark:text-emerald-300 flex items-center justify-between gap-2">
          <span className="flex items-center gap-2">
            <Check className="h-3.5 w-3.5" />
            {applyFeedback}
          </span>
          <button type="button" onClick={() => setApplyFeedback('')}>
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {/* BLOC 1 : Alertes Serveurs (sélecteur + interrupteurs dans le même bloc) */}
      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <Server className="h-4 w-4 text-violet-500" />
              <span className="font-semibold text-sm">Alertes Serveurs</span>
              <Badge tone="neutral">
                {activeCountForTarget(selectedServerTarget)} active{activeCountForTarget(selectedServerTarget) > 1 ? 's' : ''}
              </Badge>
            </div>

            {isSpecificServer && agents.length > 1 && serverRulesByMetric.size > 0 && (
              <div className="flex items-center gap-2">
                {confirmApplyAll ? (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="text-zinc-500">
                      Copier sur les {agents.length - 1} autres serveurs ?
                    </span>
                    <Button size="sm" variant="primary" disabled={applyingAll} onClick={() => void applyToAllServers()}>
                      {applyingAll ? 'Copie…' : 'Confirmer'}
                    </Button>
                    <Button size="sm" variant="ghost" disabled={applyingAll} onClick={() => setConfirmApplyAll(false)}>
                      Annuler
                    </Button>
                  </div>
                ) : (
                  <Button size="sm" variant="default" onClick={() => setConfirmApplyAll(true)}>
                    <Copy className="h-3.5 w-3.5" />
                    Appliquer à tous les serveurs
                  </Button>
                )}
              </div>
            )}
          </div>

          <div className="flex items-center gap-1.5 flex-wrap">
            <button
              type="button"
              onClick={() => setSelectedServerTarget('all')}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border inline-flex items-center gap-1.5 ${
                selectedServerTarget === 'all'
                  ? 'bg-violet-600 text-white border-violet-600'
                  : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-300 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
              }`}
            >
              Tous les serveurs
              {activeCountForTarget('all') > 0 && (
                <span className={`px-1.5 rounded-full text-[10px] ${selectedServerTarget === 'all' ? 'bg-white/20 text-white' : 'bg-violet-500/15 text-violet-600 dark:text-violet-300'}`}>
                  {activeCountForTarget('all')}
                </span>
              )}
            </button>

            {agents.map((a) => {
              const cnt = activeCountForTarget(a.id);
              const isSelected = selectedServerTarget === a.id;
              return (
                <button
                  key={a.id}
                  type="button"
                  onClick={() => setSelectedServerTarget(a.id)}
                  className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border inline-flex items-center gap-1.5 ${
                    isSelected
                      ? 'bg-violet-600 text-white border-violet-600'
                      : 'border-zinc-200 dark:border-zinc-800 text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
                  }`}
                >
                  <span className={`h-1.5 w-1.5 rounded-full ${a.status === 'online' ? 'bg-emerald-400' : 'bg-zinc-400'}`} />
                  {a.name}
                  {cnt > 0 && (
                    <span className={`px-1.5 rounded-full text-[10px] ${isSelected ? 'bg-white/20 text-white' : 'bg-violet-500/15 text-violet-600 dark:text-violet-300'}`}>
                      {cnt}
                    </span>
                  )}
                </button>
              );
            })}

            {allTags.map((t) => {
              const k = `tag:${t}`;
              const cnt = activeCountForTarget(k);
              const isSelected = selectedServerTarget === k;
              return (
                <button
                  key={k}
                  type="button"
                  onClick={() => setSelectedServerTarget(k)}
                  className={`px-2.5 py-1.5 rounded-lg text-xs font-medium transition border inline-flex items-center gap-1.5 ${
                    isSelected
                      ? 'bg-violet-600 text-white border-violet-600'
                      : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
                  }`}
                >
                  <Tag className="h-3 w-3" />
                  {t}
                  {cnt > 0 && (
                    <span className={`px-1.5 rounded-full text-[10px] ${isSelected ? 'bg-white/20 text-white' : 'bg-violet-500/15 text-violet-600 dark:text-violet-300'}`}>
                      {cnt}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        {SERVER_METRIC_DEFS.map((def) =>
          renderMetricRow(selectedServerTarget, def, serverRulesByMetric, globalServerRulesByMetric),
        )}
      </Card>

      {/* BLOC 2 : Alertes Sondes HTTP & SSL (séparé, sélecteur + interrupteurs dans le même bloc) */}
      <div ref={probesSectionRef}>
        <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
          <div className="p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Globe className="h-4 w-4 text-violet-500" />
                <span className="font-semibold text-sm">Alertes Sondes HTTP & SSL</span>
                <Badge tone="neutral">
                  {activeCountForTarget(selectedProbeTarget)} active{activeCountForTarget(selectedProbeTarget) > 1 ? 's' : ''}
                </Badge>
              </div>
              <span className="text-[11px] text-zinc-500">
                Sans règle personnalisée, chaque sonde alerte automatiquement en cas de coupure ou SSL expirant.
              </span>
            </div>

            <div className="flex items-center gap-1.5 flex-wrap">
              <button
                type="button"
                onClick={() => setSelectedProbeTarget('probes:all')}
                className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border inline-flex items-center gap-1.5 ${
                  selectedProbeTarget === 'probes:all'
                    ? 'bg-violet-600 text-white border-violet-600'
                    : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-300 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
                }`}
              >
                Toutes les sondes
                {activeCountForTarget('probes:all') > 0 && (
                  <span className={`px-1.5 rounded-full text-[10px] ${selectedProbeTarget === 'probes:all' ? 'bg-white/20 text-white' : 'bg-violet-500/15 text-violet-600 dark:text-violet-300'}`}>
                    {activeCountForTarget('probes:all')}
                  </span>
                )}
              </button>

              {probes.map((p) => {
                const k = `probe:${p.id}`;
                const cnt = activeCountForTarget(k);
                const isSelected = selectedProbeTarget === k;
                return (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setSelectedProbeTarget(k)}
                    className={`px-3 py-1.5 rounded-lg text-xs font-medium transition border inline-flex items-center gap-1.5 ${
                      isSelected
                        ? 'bg-violet-600 text-white border-violet-600'
                        : 'border-zinc-200 dark:border-zinc-800 text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100/70 dark:hover:bg-zinc-800/60'
                    }`}
                  >
                    <span
                      className={`h-1.5 w-1.5 rounded-full ${
                        !p.enabled ? 'bg-zinc-400' : p.last_status === 'up' ? 'bg-emerald-400' : p.last_status === 'down' ? 'bg-red-500' : 'bg-amber-400'
                      }`}
                    />
                    {p.name}
                    {cnt > 0 && (
                      <span className={`px-1.5 rounded-full text-[10px] ${isSelected ? 'bg-white/20 text-white' : 'bg-violet-500/15 text-violet-600 dark:text-violet-300'}`}>
                        {cnt}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>

          {PROBE_METRIC_DEFS.map((def) =>
            renderMetricRow(selectedProbeTarget, def, probeRulesByMetric, globalProbeRulesByMetric),
          )}
        </Card>
      </div>

      {/* BLOC 3 : Historique des alertes */}
      <Card className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
        <div className="p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-sm">Historique des alertes</span>
              <Badge tone={counts.firing > 0 ? 'err' : 'neutral'}>{counts.firing} en cours</Badge>
              <Badge tone="ok">
                {counts.resolved} résolue{counts.resolved > 1 ? 's' : ''}
              </Badge>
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
              {Object.entries(ALL_METRIC_LABELS).map(([k, lbl]) => (
                <option key={k} value={k}>
                  {lbl}
                </option>
              ))}
            </Select>

            <div className="relative flex-1 min-w-[180px]">
              <Search className="h-3.5 w-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                className="pl-8 h-8 text-xs"
                placeholder="Rechercher un message, serveur ou sonde..."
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
              const metricLabel = ALL_METRIC_LABELS[ev.metric] || ev.metric;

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
                        {ev.state === 'resolved'
                          ? `Durée : ${fmtDuration(durationSec)}`
                          : `En cours depuis ${fmtDuration(durationSec)}`}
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
                  {loadingEvents
                    ? 'Chargement...'
                    : `Voir plus (${totalEvents - events.length} restant${totalEvents - events.length > 1 ? 's' : ''})`}
                </Button>
              </div>
            )}
          </>
        )}
      </Card>

      <MaintenanceWindowsCard agents={agents} />
    </div>
  );
}
