import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  ArrowUpCircle,
  ArrowUpDown,
  Bell,
  BellOff,
  CheckCircle2,
  Columns3,
  Cpu,
  Download,
  Flame,
  HardDrive,
  LayoutGrid,
  List,
  MemoryStick,
  Network,
  Plus,
  Power,
  RefreshCw,
  Search,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  Sparkles,
  Terminal,
  Thermometer,
} from 'lucide-react';
import type { Agent, SecurityModulesConfig } from '../lib/api';
import type { ActiveOSJobState } from '../components/OSJobModal';
import { fmtBps, fmtBytes, fmtPct, fmtTemp, fmtUptime, isVersionOutdated } from '../lib/format';
import { Badge, Button, Card, Input, ProgressBar } from '../components/ui/Primitives';

type SortKey = 'name' | 'cpu' | 'mem' | 'disk' | 'net' | 'temp' | 'uptime';
type StatusFilter = 'all' | 'online' | 'offline';
type ViewMode = 'table' | 'grid';

interface DashboardColumns {
  summary: boolean;
  cpu: boolean;
  mem: boolean;
  disk: boolean;
  net: boolean;
  temp: boolean;
  security: boolean;
  os: boolean;
  uptime: boolean;
}

const DEFAULT_COLUMNS: DashboardColumns = {
  summary: true,
  cpu: true,
  mem: true,
  disk: true,
  net: true,
  temp: true,
  security: true,
  os: true,
  uptime: true,
};

const COLUMN_OPTIONS: { key: keyof DashboardColumns; label: string }[] = [
  { key: 'summary', label: 'Barre de synthèse' },
  { key: 'cpu', label: 'CPU' },
  { key: 'mem', label: 'Mémoire (RAM)' },
  { key: 'disk', label: 'Disque' },
  { key: 'net', label: 'Réseau' },
  { key: 'temp', label: 'Température' },
  { key: 'security', label: 'Sécurité (F2B / FW)' },
  { key: 'os', label: 'Mises à jour OS' },
  { key: 'uptime', label: 'Uptime' },
];

function loadSavedColumns(): DashboardColumns {
  try {
    const raw = localStorage.getItem('moenito.dashboard.columns');
    if (!raw) return DEFAULT_COLUMNS;
    return { ...DEFAULT_COLUMNS, ...JSON.parse(raw) };
  } catch {
    return DEFAULT_COLUMNS;
  }
}

function MeterCell({ value, sub }: { value: number; sub?: string }) {
  const clamped = Math.max(0, Math.min(100, value || 0));
  const barColor =
    clamped >= 90 ? 'bg-red-500' : clamped >= 75 ? 'bg-amber-500' : 'bg-emerald-500';
  return (
    <div className="min-w-[84px] max-w-[120px] space-y-1">
      <div className="flex items-baseline justify-between gap-1 text-xs tabular-nums">
        <span className="font-medium text-zinc-900 dark:text-zinc-100">{fmtPct(clamped)}</span>
        {sub && <span className="text-[10px] text-zinc-500 truncate">{sub}</span>}
      </div>
      <div className="h-1.5 w-full rounded-full bg-zinc-200 dark:bg-zinc-800 overflow-hidden">
        <div className={`h-full rounded-full transition-all duration-300 ${barColor}`} style={{ width: `${clamped}%` }} />
      </div>
    </div>
  );
}

export function DashboardPage({
  agents,
  hubVersion,
  jobsByAgent,
  securityConfig,
  firingCount,
  activeChannelsCount,
  onSelectAgent,
  onAddNode,
  onOpenUpdates,
  onOpenAlerts,
  onOpenSettings,
  onCheckAll,
  onUpgradeAll,
  onStartAction,
  onRequestReboot,
  onOpenJobModal,
}: {
  agents: Agent[];
  hubVersion?: string;
  jobsByAgent: Record<string, ActiveOSJobState>;
  securityConfig: SecurityModulesConfig;
  firingCount: number;
  activeChannelsCount: number;
  onSelectAgent: (id: string) => void;
  onAddNode: () => void;
  onOpenUpdates: () => void;
  onOpenAlerts: () => void;
  onOpenSettings: () => void;
  onCheckAll: () => void;
  onUpgradeAll: () => void;
  onStartAction: (ag: Agent, action: 'os_check' | 'os_upgrade' | 'os_autoremove', openModal?: boolean) => void;
  onRequestReboot: (ag: Agent) => void;
  onOpenJobModal: (agentId: string) => void;
}) {
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [tagFilter, setTagFilter] = useState<string>('');
  const [viewMode, setViewMode] = useState<ViewMode>(() => {
    const saved = localStorage.getItem('moenito.dashboard.view');
    return saved === 'grid' ? 'grid' : 'table';
  });
  const [sortKey, setSortKey] = useState<SortKey>('name');
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('asc');
  const [columns, setColumns] = useState<DashboardColumns>(loadSavedColumns);
  const [colMenuOpen, setColMenuOpen] = useState(false);
  const colMenuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    localStorage.setItem('moenito.dashboard.view', viewMode);
  }, [viewMode]);

  useEffect(() => {
    localStorage.setItem('moenito.dashboard.columns', JSON.stringify(columns));
  }, [columns]);

  useEffect(() => {
    if (!colMenuOpen) return;
    const onDocClick = (e: MouseEvent) => {
      if (colMenuRef.current && !colMenuRef.current.contains(e.target as Node)) {
        setColMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    return () => document.removeEventListener('mousedown', onDocClick);
  }, [colMenuOpen]);

  const toggleColumn = (key: keyof DashboardColumns) => {
    setColumns((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  const toggleSort = (key: SortKey) => {
    if (sortKey === key) {
      setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortKey(key);
      setSortDir(key === 'name' ? 'asc' : 'desc');
    }
  };

  const online = agents.filter((a) => a.status === 'online').length;
  const offline = agents.filter((a) => a.status === 'offline').length;

  const upgradableAgents = agents.filter(
    (a) =>
      a.status === 'online' &&
      a.capabilities?.includes('os_upgrade') &&
      (a.extensions?.os_updates?.available || 0) > 0,
  );
  const activeUpdaters = agents.filter(
    (a) => a.status === 'online' && a.capabilities?.includes('os_upgrade'),
  );
  const totalUpdates = agents.reduce((acc, a) => acc + (a.extensions?.os_updates?.available || 0), 0);
  const totalSecurity = agents.reduce((acc, a) => acc + (a.extensions?.os_updates?.security || 0), 0);
  const totalReboots = agents.filter((a) => a.extensions?.os_updates?.reboot_required).length;
  const anyJobRunning = Object.values(jobsByAgent).some((j) => j.status === 'running');

  const secAgents = agents.filter((a) => a.status === 'online' && a.extensions?.security);
  const f2bActiveCount = secAgents.filter((a) => a.extensions?.security?.fail2ban?.active).length;
  const fwActiveCount = secAgents.filter((a) => a.extensions?.security?.firewall?.active).length;
  const totalDangerPorts = secAgents.reduce((acc, a) => acc + (a.extensions?.security?.danger_count || 0), 0);

  const showTempCol = columns.temp && securityConfig.insights_enabled && securityConfig.insights_temps;
  const showSecCol =
    columns.security &&
    securityConfig.security_enabled &&
    (securityConfig.security_fail2ban || securityConfig.security_firewall || securityConfig.security_ports);

  const allTags = useMemo(() => {
    const set = new Set<string>();
    for (const a of agents) {
      for (const t of a.tags || []) set.add(t);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b, 'fr', { sensitivity: 'base' }));
  }, [agents]);

  const filteredAgents = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = agents.filter((a) => {
      if (statusFilter === 'online' && a.status !== 'online') return false;
      if (statusFilter === 'offline' && a.status === 'online') return false;
      if (tagFilter && !(a.tags || []).includes(tagFilter)) return false;
      if (!q) return true;
      return (
        a.name.toLowerCase().includes(q) ||
        (a.hostname || '').toLowerCase().includes(q) ||
        (a.os || '').toLowerCase().includes(q) ||
        (a.notes || '').toLowerCase().includes(q) ||
        (a.tags || []).some((t) => t.toLowerCase().includes(q))
      );
    });

    const sorted = [...list].sort((a, b) => {
      let va: number | string = 0;
      let vb: number | string = 0;
      switch (sortKey) {
        case 'name':
          va = a.name.toLowerCase();
          vb = b.name.toLowerCase();
          break;
        case 'cpu':
          va = a.latest?.cpu_pct ?? -1;
          vb = b.latest?.cpu_pct ?? -1;
          break;
        case 'mem':
          va = a.latest?.mem_pct ?? -1;
          vb = b.latest?.mem_pct ?? -1;
          break;
        case 'disk':
          va = a.latest?.disk_used_pct ?? -1;
          vb = b.latest?.disk_used_pct ?? -1;
          break;
        case 'net':
          va = (a.latest?.net_rx_bps ?? 0) + (a.latest?.net_tx_bps ?? 0);
          vb = (b.latest?.net_rx_bps ?? 0) + (b.latest?.net_tx_bps ?? 0);
          break;
        case 'temp':
          va = a.extensions?.insights?.max_temp_c ?? -1;
          vb = b.extensions?.insights?.max_temp_c ?? -1;
          break;
        case 'uptime':
          va = a.latest?.uptime_sec ?? -1;
          vb = b.latest?.uptime_sec ?? -1;
          break;
      }
      if (va < vb) return sortDir === 'asc' ? -1 : 1;
      if (va > vb) return sortDir === 'asc' ? 1 : -1;
      return 0;
    });
    return sorted;
  }, [agents, query, statusFilter, sortKey, sortDir]);

  const SortIcon = ({ col }: { col: SortKey }) => {
    if (sortKey !== col) return <ArrowUpDown className="h-3 w-3 opacity-35" />;
    return sortDir === 'asc' ? <ArrowUp className="h-3 w-3 text-violet-500" /> : <ArrowDown className="h-3 w-3 text-violet-500" />;
  };

  const renderSecurityPills = (a: Agent) => {
    const sec = a.extensions?.security;
    if (!sec) return <span className="text-xs text-zinc-400">—</span>;
    const fwLabel =
      sec.firewall?.backend === 'ufw'
        ? 'UFW'
        : sec.firewall?.backend === 'firewalld'
          ? 'firewalld'
          : sec.firewall?.backend === 'nftables'
            ? 'nft'
            : sec.firewall?.backend === 'iptables'
              ? 'ipt'
              : 'FW';

    return (
      <div className="flex flex-wrap items-center gap-1">
        {securityConfig.security_fail2ban && sec.fail2ban && (
          <span
            title={`Fail2ban : ${sec.fail2ban.active ? 'actif' : sec.fail2ban.installed ? 'inactif' : 'non installé'}`}
            className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium border ${
              sec.fail2ban.active
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                : sec.fail2ban.installed
                  ? 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                  : 'border-zinc-200 dark:border-zinc-800 text-zinc-400'
            }`}
          >
            {sec.fail2ban.active ? <ShieldCheck className="h-3 w-3" /> : <ShieldOff className="h-3 w-3" />}
            F2B
          </span>
        )}
        {securityConfig.security_firewall && sec.firewall && (
          <span
            title={`${fwLabel} : ${sec.firewall.active ? 'actif' : sec.firewall.detected ? 'inactif' : 'non détecté'}`}
            className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium border ${
              sec.firewall.active
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                : sec.firewall.detected
                  ? 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                  : 'border-zinc-200 dark:border-zinc-800 text-zinc-400'
            }`}
          >
            <Flame className="h-3 w-3" />
            {fwLabel}
          </span>
        )}
        {securityConfig.security_ports && sec.danger_count > 0 && (
          <span
            title={`${sec.danger_count} port(s) exposé(s) à risque`}
            className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[11px] font-medium border border-red-500/35 bg-red-500/10 text-red-500"
          >
            <ShieldAlert className="h-3 w-3" />
            {sec.danger_count}
          </span>
        )}
      </div>
    );
  };

  const renderOSActions = (a: Agent, compact = false) => {
    const upd = a.extensions?.os_updates;
    const canUpgrade = a.status === 'online' && a.capabilities?.includes('os_upgrade');
    const job = jobsByAgent[a.id];
    const isRunning = job?.status === 'running';

    if (!upd && !isRunning) return <span className="text-xs text-zinc-400">—</span>;

    return (
      <div className="flex flex-wrap items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
        {isRunning ? (
          <button
            type="button"
            onClick={() => onOpenJobModal(a.id)}
            className="inline-flex items-center gap-1 rounded-md border border-violet-500/40 bg-violet-500/10 px-2 py-0.5 text-[11px] font-medium text-violet-500 hover:bg-violet-500/20 transition"
          >
            <RefreshCw className="h-3 w-3 animate-spin" />
            {compact ? 'En cours' : 'Voir logs'}
          </button>
        ) : upd && upd.available > 0 ? (
          canUpgrade ? (
            <button
              type="button"
              onClick={() => onStartAction(a, 'os_upgrade', true)}
              title="Mettre à jour ce serveur"
              className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium transition ${
                upd.security > 0
                  ? 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400 hover:bg-amber-500/20'
                  : 'border-violet-500/40 bg-violet-500/10 text-violet-600 dark:text-violet-300 hover:bg-violet-500/20'
              }`}
            >
              <Download className="h-3 w-3" />
              {upd.available} MàJ
            </button>
          ) : (
            <Badge tone={upd.security > 0 ? 'warn' : 'accent'}>{upd.available} MàJ</Badge>
          )
        ) : upd ? (
          <span className="inline-flex items-center gap-1 text-[11px] font-medium text-emerald-500">
            <CheckCircle2 className="h-3.5 w-3.5" />
            {compact ? 'OK' : 'À jour'}
          </span>
        ) : null}

        {!isRunning && canUpgrade && upd && upd.available === 0 && (upd.autoremovable || 0) > 0 && (
          <button
            type="button"
            onClick={() => onStartAction(a, 'os_autoremove', true)}
            title="Nettoyer les paquets obsolètes (apt autoremove)"
            className="inline-flex items-center gap-1 rounded-md border border-zinc-200 dark:border-zinc-700 px-1.5 py-0.5 text-[11px] text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100"
          >
            <Sparkles className="h-3 w-3" />
            {upd.autoremovable}
          </button>
        )}

        {!isRunning && upd?.reboot_required && (
          canUpgrade ? (
            <button
              type="button"
              onClick={() => onRequestReboot(a)}
              title="Redémarrage requis — cliquer pour redémarrer"
              className="inline-flex items-center gap-1 rounded-md border border-red-500/40 bg-red-500/10 px-1.5 py-0.5 text-[11px] font-medium text-red-500 hover:bg-red-500/20 transition"
            >
              <Power className="h-3 w-3" />
              Reboot
            </button>
          ) : (
            <Badge tone="err">Reboot</Badge>
          )
        )}
      </div>
    );
  };

  return (
    <div className="space-y-5">
      {/* En-tête */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Tous les serveurs</h1>
          <p className="text-xs text-zinc-500 mt-0.5">
            {agents.length === 0
              ? 'Aucun serveur configuré'
              : `${online} en ligne · ${offline} hors ligne · ${agents.length} total`}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {activeUpdaters.length > 0 && (
            <Button variant="default" size="sm" disabled={anyJobRunning} onClick={onCheckAll}>
              <RefreshCw className={`h-3.5 w-3.5 ${anyJobRunning ? 'animate-spin' : ''}`} />
              Vérifier MàJ
            </Button>
          )}
          {upgradableAgents.length > 0 && (
            <Button variant="primary" size="sm" disabled={anyJobRunning} onClick={onUpgradeAll}>
              <Download className="h-3.5 w-3.5" />
              Tout mettre à jour ({upgradableAgents.length})
            </Button>
          )}
          <Button variant="default" size="sm" onClick={onAddNode}>
            <Plus className="h-3.5 w-3.5" />
            Ajouter un serveur
          </Button>
        </div>
      </div>

      {/* Cartes de synthèse globale (activable dans Colonnes) */}
      {agents.length > 0 && columns.summary && (
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <Card className="p-3.5 flex items-center gap-3">
            <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${offline > 0 ? 'bg-red-500/10 text-red-500' : 'bg-emerald-500/10 text-emerald-500'}`}>
              <Server className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <div className="text-[11px] text-zinc-500">Serveurs</div>
              <div className="text-sm font-bold tabular-nums">
                {online} <span className="text-xs font-normal text-zinc-500">/ {agents.length} en ligne</span>
              </div>
            </div>
          </Card>

          {securityConfig.security_enabled && (
            <Card className="p-3.5 flex items-center gap-3">
              <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${totalDangerPorts > 0 ? 'bg-red-500/10 text-red-500' : 'bg-violet-500/10 text-violet-500'}`}>
                {totalDangerPorts > 0 ? <ShieldAlert className="h-4 w-4" /> : <Shield className="h-4 w-4" />}
              </div>
              <div className="min-w-0">
                <div className="text-[11px] text-zinc-500">Sécurité</div>
                <div className="text-xs font-semibold flex flex-wrap items-center gap-x-2 mt-0.5">
                  {securityConfig.security_fail2ban && (
                    <span className={f2bActiveCount === secAgents.length && secAgents.length > 0 ? 'text-emerald-500' : 'text-zinc-700 dark:text-zinc-200'}>
                      F2B {f2bActiveCount}/{secAgents.length}
                    </span>
                  )}
                  {securityConfig.security_firewall && (
                    <span className={fwActiveCount === secAgents.length && secAgents.length > 0 ? 'text-emerald-500' : 'text-zinc-700 dark:text-zinc-200'}>
                      FW {fwActiveCount}/{secAgents.length}
                    </span>
                  )}
                  {securityConfig.security_ports && totalDangerPorts > 0 && (
                    <span className="text-red-500">{totalDangerPorts} risque{totalDangerPorts > 1 ? 's' : ''}</span>
                  )}
                </div>
              </div>
            </Card>
          )}

          <Card onClick={onOpenUpdates} className="p-3.5 flex items-center gap-3">
            <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${totalReboots > 0 || totalSecurity > 0 ? 'bg-amber-500/10 text-amber-500' : totalUpdates > 0 ? 'bg-violet-500/10 text-violet-500' : 'bg-emerald-500/10 text-emerald-500'}`}>
              {totalUpdates > 0 || totalReboots > 0 ? <ArrowUpCircle className="h-4 w-4" /> : <CheckCircle2 className="h-4 w-4" />}
            </div>
            <div className="min-w-0">
              <div className="text-[11px] text-zinc-500">Mises à jour OS</div>
              <div className="text-xs font-bold truncate mt-0.5">
                {totalUpdates > 0
                  ? `${totalUpdates} paquet${totalUpdates > 1 ? 's' : ''}${totalSecurity > 0 ? ` · ${totalSecurity} sécu` : ''}`
                  : totalReboots > 0
                    ? `${totalReboots} reboot requis`
                    : 'Tout est à jour'}
              </div>
            </div>
          </Card>

          <Card onClick={firingCount > 0 ? onOpenAlerts : onOpenSettings} className="p-3.5 flex items-center gap-3">
            <div className={`h-9 w-9 rounded-lg flex items-center justify-center shrink-0 ${firingCount > 0 ? 'bg-red-500/10 text-red-500' : 'bg-sky-500/10 text-sky-500'}`}>
              <Bell className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <div className="text-[11px] text-zinc-500">Alertes & Notifs</div>
              <div className="text-xs font-semibold truncate mt-0.5">
                {firingCount > 0 ? (
                  <span className="text-red-500">{firingCount} alerte{firingCount > 1 ? 's' : ''}</span>
                ) : (
                  <span className="text-emerald-500">RAS</span>
                )}
                <span className="text-zinc-500 font-normal"> · {activeChannelsCount} canal{activeChannelsCount > 1 ? 'aux' : ''}</span>
              </div>
            </div>
          </Card>
        </div>
      )}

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
        <div className="space-y-3">
          {/* Barre d'outils façon Beszel : recherche, filtre statut, sélecteur de colonnes, bascule Tableau/Cartes */}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2 flex-1 min-w-[200px]">
              <div className="relative flex-1 max-w-xs">
                <Search className="h-3.5 w-3.5 text-zinc-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filtrer les serveurs…"
                  className="pl-8 h-8 text-xs"
                />
              </div>
              <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 p-0.5 text-xs">
                {(
                  [
                    { k: 'all', label: `Tous (${agents.length})` },
                    { k: 'online', label: `En ligne (${online})` },
                    { k: 'offline', label: `Hors ligne (${offline})` },
                  ] as { k: StatusFilter; label: string }[]
                ).map((opt) => (
                  <button
                    key={opt.k}
                    type="button"
                    onClick={() => setStatusFilter(opt.k)}
                    className={`px-2.5 py-1 rounded-md font-medium transition ${
                      statusFilter === opt.k
                        ? 'bg-violet-500/15 text-violet-600 dark:text-violet-300'
                        : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
              {allTags.length > 0 && (
                <div className="inline-flex items-center gap-1 flex-wrap text-xs">
                  <button
                    type="button"
                    onClick={() => setTagFilter('')}
                    className={`px-2 py-1 rounded-md border transition ${
                      tagFilter === ''
                        ? 'bg-violet-600 text-white border-violet-600 font-medium'
                        : 'border-zinc-200 dark:border-zinc-800 text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                    }`}
                  >
                    Tous tags
                  </button>
                  {allTags.map((t) => (
                    <button
                      key={t}
                      type="button"
                      onClick={() => setTagFilter(tagFilter === t ? '' : t)}
                      className={`px-2 py-1 rounded-md border transition ${
                        tagFilter === t
                          ? 'bg-violet-600 text-white border-violet-600 font-medium'
                          : 'border-zinc-200 dark:border-zinc-800 text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                      }`}
                    >
                      {t}
                    </button>
                  ))}
                </div>
              )}
            </div>

            <div className="flex items-center gap-2">
              {/* Menu Colonnes / Options */}
              <div className="relative" ref={colMenuRef}>
                <Button
                  variant="default"
                  size="sm"
                  onClick={() => setColMenuOpen((o) => !o)}
                  title="Choisir les colonnes et options affichées"
                >
                  <Columns3 className="h-3.5 w-3.5" />
                  Colonnes
                </Button>
                {colMenuOpen && (
                  <div className="absolute right-0 mt-1.5 w-56 rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-950 shadow-xl p-2 z-30 space-y-0.5">
                    <div className="px-2 py-1 text-[11px] font-semibold text-zinc-500 uppercase tracking-wider">
                      Affichage du tableau
                    </div>
                    {COLUMN_OPTIONS.map((opt) => (
                      <label
                        key={opt.key}
                        className="flex items-center justify-between gap-2 px-2 py-1.5 rounded-lg hover:bg-zinc-100 dark:hover:bg-zinc-900 cursor-pointer text-xs"
                      >
                        <span>{opt.label}</span>
                        <input
                          type="checkbox"
                          checked={columns[opt.key]}
                          onChange={() => toggleColumn(opt.key)}
                          className="rounded accent-violet-600"
                        />
                      </label>
                    ))}
                  </div>
                )}
              </div>

              {/* Bascule Tableau / Cartes (visible sur desktop ; sur mobile on affiche toujours les cartes) */}
              <div className="hidden md:inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 p-0.5">
                <button
                  type="button"
                  onClick={() => setViewMode('table')}
                  title="Vue tableau (style Beszel)"
                  className={`p-1.5 rounded-md transition ${
                    viewMode === 'table'
                      ? 'bg-violet-500/15 text-violet-600 dark:text-violet-300'
                      : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                  }`}
                >
                  <List className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  onClick={() => setViewMode('grid')}
                  title="Vue cartes"
                  className={`p-1.5 rounded-md transition ${
                    viewMode === 'grid'
                      ? 'bg-violet-500/15 text-violet-600 dark:text-violet-300'
                      : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                  }`}
                >
                  <LayoutGrid className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          </div>

          {/* VUE TABLEAU (Desktop, style Beszel) */}
          {viewMode === 'table' && (
            <Card className="hidden md:block overflow-hidden">
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse">
                  <thead>
                    <tr className="border-b border-zinc-200/80 dark:border-zinc-800 bg-zinc-50/70 dark:bg-zinc-900/50 text-[11px] font-medium text-zinc-500">
                      <th className="py-2.5 pl-4 pr-3">
                        <button type="button" onClick={() => toggleSort('name')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                          Système <SortIcon col="name" />
                        </button>
                      </th>
                      {columns.cpu && (
                        <th className="py-2.5 px-3">
                          <button type="button" onClick={() => toggleSort('cpu')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            CPU <SortIcon col="cpu" />
                          </button>
                        </th>
                      )}
                      {columns.mem && (
                        <th className="py-2.5 px-3">
                          <button type="button" onClick={() => toggleSort('mem')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            Mémoire <SortIcon col="mem" />
                          </button>
                        </th>
                      )}
                      {columns.disk && (
                        <th className="py-2.5 px-3">
                          <button type="button" onClick={() => toggleSort('disk')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            Disque <SortIcon col="disk" />
                          </button>
                        </th>
                      )}
                      {columns.net && (
                        <th className="py-2.5 px-3">
                          <button type="button" onClick={() => toggleSort('net')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            Réseau <SortIcon col="net" />
                          </button>
                        </th>
                      )}
                      {showTempCol && (
                        <th className="py-2.5 px-3">
                          <button type="button" onClick={() => toggleSort('temp')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            Temp. <SortIcon col="temp" />
                          </button>
                        </th>
                      )}
                      {showSecCol && <th className="py-2.5 px-3">Sécurité</th>}
                      {columns.os && <th className="py-2.5 px-3">OS</th>}
                      {columns.uptime && (
                        <th className="py-2.5 pl-3 pr-4 text-right">
                          <button type="button" onClick={() => toggleSort('uptime')} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
                            Uptime <SortIcon col="uptime" />
                          </button>
                        </th>
                      )}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-200/70 dark:divide-zinc-800/80 text-xs">
                    {filteredAgents.length === 0 ? (
                      <tr>
                        <td colSpan={9} className="py-8 text-center text-zinc-500">
                          Aucun serveur ne correspond à ce filtre.
                        </td>
                      </tr>
                    ) : (
                      filteredAgents.map((a) => {
                        const m = a.latest;
                        const maxTemp = a.extensions?.insights?.max_temp_c;
                        const dot =
                          a.status === 'online'
                            ? 'bg-emerald-500'
                            : a.status === 'offline'
                              ? 'bg-red-500'
                              : 'bg-amber-400';

                        return (
                          <tr
                            key={a.id}
                            onClick={() => onSelectAgent(a.id)}
                            className="cursor-pointer hover:bg-zinc-50 dark:hover:bg-zinc-900/60 transition-colors"
                          >
                            <td className="py-3 pl-4 pr-3">
                              <div className="flex items-center gap-2.5 min-w-[140px]">
                                <span className={`h-2 w-2 rounded-full shrink-0 ${dot}`} />
                                <div className="min-w-0">
                                  <div className="flex items-center gap-1.5 flex-wrap">
                                    <span className="font-semibold text-sm text-zinc-900 dark:text-zinc-100 truncate">
                                      {a.name}
                                    </span>
                                    {a.maintenance_until && a.maintenance_until > Math.floor(Date.now() / 1000) ? (
                                      <span title="Mode maintenance (alertes en silence)" className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-medium bg-amber-500/15 text-amber-600 dark:text-amber-300">
                                        <BellOff className="h-2.5 w-2.5" />
                                        Silence
                                      </span>
                                    ) : null}
                                    {isVersionOutdated(a.agent_version, hubVersion) && (
                                      <span title={`Agent v${a.agent_version} < Hub v${hubVersion}`} className="rounded px-1.5 py-0.5 text-[10px] font-medium bg-amber-500/15 text-amber-600 dark:text-amber-300">
                                        MAJ
                                      </span>
                                    )}
                                    {(a.tags || []).slice(0, 2).map((t) => (
                                      <span key={t} className="rounded px-1.5 py-0.5 text-[10px] bg-violet-500/10 text-violet-600 dark:text-violet-300">
                                        {t}
                                      </span>
                                    ))}
                                  </div>
                                  <div className="text-[11px] text-zinc-500 truncate">
                                    {a.hostname || 'En attente'}{a.os ? ` · ${a.os}` : ''}
                                  </div>
                                </div>
                              </div>
                            </td>
                            {columns.cpu && (
                              <td className="py-3 px-3">
                                {m ? <MeterCell value={m.cpu_pct} sub={a.cpu_cores ? `${a.cpu_cores}c` : undefined} /> : <span className="text-zinc-400">—</span>}
                              </td>
                            )}
                            {columns.mem && (
                              <td className="py-3 px-3">
                                {m ? <MeterCell value={m.mem_pct} sub={fmtBytes(m.mem_used)} /> : <span className="text-zinc-400">—</span>}
                              </td>
                            )}
                            {columns.disk && (
                              <td className="py-3 px-3">
                                {m ? <MeterCell value={m.disk_used_pct} /> : <span className="text-zinc-400">—</span>}
                              </td>
                            )}
                            {columns.net && (
                              <td className="py-3 px-3 font-mono text-[11px] text-zinc-600 dark:text-zinc-400 whitespace-nowrap tabular-nums">
                                {m ? (
                                  <div>
                                    <div>↓ {fmtBps(m.net_rx_bps)}</div>
                                    <div className="text-zinc-500">↑ {fmtBps(m.net_tx_bps)}</div>
                                  </div>
                                ) : (
                                  '—'
                                )}
                              </td>
                            )}
                            {showTempCol && (
                              <td className="py-3 px-3 font-mono whitespace-nowrap tabular-nums">
                                {maxTemp ? (
                                  <span
                                    className={`inline-flex items-center gap-1 font-medium ${
                                      maxTemp >= 80 ? 'text-red-500' : maxTemp >= 65 ? 'text-amber-500' : 'text-zinc-600 dark:text-zinc-300'
                                    }`}
                                  >
                                    <Thermometer className="h-3 w-3" />
                                    {fmtTemp(maxTemp, 0)}
                                  </span>
                                ) : (
                                  <span className="text-zinc-400">—</span>
                                )}
                              </td>
                            )}
                            {showSecCol && <td className="py-3 px-3">{renderSecurityPills(a)}</td>}
                            {columns.os && <td className="py-3 px-3">{renderOSActions(a, true)}</td>}
                            {columns.uptime && (
                              <td className="py-3 pl-3 pr-4 text-right font-mono text-[11px] text-zinc-500 whitespace-nowrap tabular-nums">
                                {m ? fmtUptime(m.uptime_sec) : '—'}
                              </td>
                            )}
                          </tr>
                        );
                      })
                    )}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {/* VUE CARTES (toujours active sur mobile, ou sélectionnée manuellement sur desktop) */}
          <div className={`${viewMode === 'table' ? 'md:hidden' : ''} grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4`}>
            {filteredAgents.length === 0 ? (
              <Card className="p-6 text-center text-xs text-zinc-500 md:col-span-2 xl:col-span-3">
                Aucun serveur ne correspond à ce filtre.
              </Card>
            ) : (
              filteredAgents.map((a) => {
                const m = a.latest;
                const job = jobsByAgent[a.id];
                const isRunning = job?.status === 'running';
                const maxTemp = a.extensions?.insights?.max_temp_c;
                const tone = a.status === 'online' ? 'ok' : a.status === 'offline' ? 'err' : 'warn';
                const statusLabel = a.status === 'online' ? 'En ligne' : a.status === 'offline' ? 'Hors ligne' : 'En attente';

                return (
                  <Card key={a.id} onClick={() => onSelectAgent(a.id)} className="p-4 flex flex-col gap-3.5">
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
                        <div className="space-y-2.5">
                          {columns.cpu && (
                            <div className="space-y-1">
                              <div className="flex items-center justify-between text-xs">
                                <span className="flex items-center gap-1.5 text-zinc-500"><Cpu className="h-3.5 w-3.5" /> CPU ({a.cpu_cores || '?'} cœurs)</span>
                                <span className="font-semibold tabular-nums">{fmtPct(m.cpu_pct)}</span>
                              </div>
                              <ProgressBar value={m.cpu_pct} />
                            </div>
                          )}

                          {columns.mem && (
                            <div className="space-y-1">
                              <div className="flex items-center justify-between text-xs">
                                <span className="flex items-center gap-1.5 text-zinc-500"><MemoryStick className="h-3.5 w-3.5" /> RAM</span>
                                <span className="font-semibold tabular-nums">{fmtBytes(m.mem_used)} / {fmtBytes(m.mem_total)} ({fmtPct(m.mem_pct)})</span>
                              </div>
                              <ProgressBar value={m.mem_pct} />
                            </div>
                          )}

                          {columns.disk && (
                            <div className="space-y-1">
                              <div className="flex items-center justify-between text-xs">
                                <span className="flex items-center gap-1.5 text-zinc-500"><HardDrive className="h-3.5 w-3.5" /> Disque</span>
                                <span className="font-semibold tabular-nums">{fmtPct(m.disk_used_pct)}</span>
                              </div>
                              <ProgressBar value={m.disk_used_pct} />
                            </div>
                          )}
                        </div>

                        {(columns.net || columns.uptime || showTempCol) && (
                          <div className="pt-2.5 border-t border-zinc-200/70 dark:border-zinc-800/80 flex flex-wrap items-center justify-between gap-2 text-xs text-zinc-500 tabular-nums">
                            {columns.net && (
                              <span className="flex items-center gap-1"><Network className="h-3.5 w-3.5" /> ↓ {fmtBps(m.net_rx_bps)} · ↑ {fmtBps(m.net_tx_bps)}</span>
                            )}
                            <div className="flex items-center gap-2 ml-auto">
                              {showTempCol && maxTemp ? (
                                <span className={`inline-flex items-center gap-0.5 font-mono ${maxTemp >= 80 ? 'text-red-500' : maxTemp >= 65 ? 'text-amber-500' : ''}`}>
                                  <Thermometer className="h-3 w-3" /> {fmtTemp(maxTemp, 0)}
                                </span>
                              ) : null}
                              {columns.uptime && <span>Up {fmtUptime(m.uptime_sec)}</span>}
                            </div>
                          </div>
                        )}

                        {(showSecCol || columns.os) && (
                          <div className="pt-2.5 border-t border-zinc-200/60 dark:border-zinc-800/70 flex flex-wrap items-center justify-between gap-2">
                            {showSecCol && renderSecurityPills(a)}
                            {columns.os && (
                              <div className="ml-auto flex items-center gap-1.5">
                                {isRunning && (
                                  <Button variant="ghost" size="sm" onClick={(e) => { e.stopPropagation(); onOpenJobModal(a.id); }}>
                                    <Terminal className="h-3.5 w-3.5" />
                                  </Button>
                                )}
                                {renderOSActions(a, false)}
                              </div>
                            )}
                          </div>
                        )}
                      </>
                    ) : (
                      <div className="py-5 text-center text-xs text-zinc-500">
                        En attente des premières métriques de l’agent…
                      </div>
                    )}
                  </Card>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}
