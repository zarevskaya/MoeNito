import { useEffect, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  ArrowUpCircle,
  Bell,
  BellOff,
  Box,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Cpu,
  Flame,
  Globe,
  HardDrive,
  History,
  Lock,
  Pencil,
  ScrollText,
  ServerCog,
  Settings2,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  StickyNote,
  Tag,
  Thermometer,
  X,
} from 'lucide-react';
import {
  api,
  type Agent,
  type ContainerStat,
  type Fail2banConfigParams,
  type MetricPoint,
  type OSUpdateJob,
  type SecurityModulesConfig,
} from '../lib/api';
import { fmtAgo, fmtBytes, fmtDateTime, fmtPct, fmtTemp, fmtUptime, isVersionOutdated } from '../lib/format';
import { MetricCharts } from '../components/charts/MetricCharts';
import { Fail2banModal } from '../components/Fail2banModal';
import { Badge, Button, Card, Input, ProgressBar } from '../components/ui/Primitives';

const RANGES = [
  { key: '1h', label: '1h' },
  { key: '24h', label: '24h' },
  { key: '7d', label: '7j' },
  { key: '30d', label: '30j' },
];

export function ServerDetailPage({
  agent,
  hubVersion,
  securityConfig,
  onBack,
  onAgentUpdated,
  onOpenUpdates,
  onOpenLogs,
  onOpenAlerts,
  onConfigureFail2ban,
}: {
  agent: Agent;
  hubVersion?: string;
  securityConfig: SecurityModulesConfig;
  onBack: () => void;
  onAgentUpdated?: () => void;
  onOpenUpdates?: () => void;
  onOpenLogs?: () => void;
  onOpenAlerts?: () => void;
  onConfigureFail2ban?: (agent: Agent, params: Fail2banConfigParams) => Promise<{ ok: boolean; error?: string }>;
}) {
  const [range, setRange] = useState('1h');
  const [points, setPoints] = useState<MetricPoint[]>([]);
  const [containers, setContainers] = useState<ContainerStat[]>([]);
  const [jobs, setJobs] = useState<OSUpdateJob[]>([]);
  const [loadError, setLoadError] = useState('');
  const [expandedJobId, setExpandedJobId] = useState<string | null>(null);
  const [showHistory, setShowHistory] = useState(false);
  const [portFilter, setPortFilter] = useState<'all' | 'risk' | 'exposed'>('all');
  const [showFwRules, setShowFwRules] = useState(false);
  const [f2bModalOpen, setF2bModalOpen] = useState(false);
  const [f2bBusy, setF2bBusy] = useState(false);
  const [f2bError, setF2bError] = useState('');
  const [snoozeOpen, setSnoozeOpen] = useState(false);
  const [snoozeBusy, setSnoozeBusy] = useState(false);
  const [editingMeta, setEditingMeta] = useState(false);
  const [notesDraft, setNotesDraft] = useState(agent.notes || '');
  const [tagsDraft, setTagsDraft] = useState((agent.tags || []).join(', '));
  const [exclDisksDraft, setExclDisksDraft] = useState((agent.alert_exclusions?.disks || []).join(', '));
  const [exclContainersDraft, setExclContainersDraft] = useState((agent.alert_exclusions?.containers || []).join(', '));
  const [metaBusy, setMetaBusy] = useState(false);

  useEffect(() => {
    setNotesDraft(agent.notes || '');
    setTagsDraft((agent.tags || []).join(', '));
    setExclDisksDraft((agent.alert_exclusions?.disks || []).join(', '));
    setExclContainersDraft((agent.alert_exclusions?.containers || []).join(', '));
  }, [agent.id, agent.notes, agent.tags, agent.alert_exclusions]);

  const inMaintenance = Boolean(agent.maintenance_until && agent.maintenance_until > Math.floor(Date.now() / 1000));
  const outdated = isVersionOutdated(agent.agent_version, hubVersion);

  const setMaintenance = async (durationMinutes: number) => {
    setSnoozeBusy(true);
    try {
      await api.setAgentMaintenance(agent.id, { duration_minutes: durationMinutes });
      setSnoozeOpen(false);
      onAgentUpdated?.();
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'Impossible de modifier le mode maintenance');
    } finally {
      setSnoozeBusy(false);
    }
  };

  const saveMeta = async (e: React.FormEvent) => {
    e.preventDefault();
    setMetaBusy(true);
    try {
      const splitList = (raw: string) =>
        raw
          .split(',')
          .map((t) => t.trim())
          .filter(Boolean);
      await api.updateAgentProfile(agent.id, {
        notes: notesDraft,
        tags: splitList(tagsDraft),
        alert_exclusions: {
          disks: splitList(exclDisksDraft),
          containers: splitList(exclContainersDraft),
        },
      });
      setEditingMeta(false);
      onAgentUpdated?.();
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'Impossible d’enregistrer les notes et tags');
    } finally {
      setMetaBusy(false);
    }
  };

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const [mRes, cRes, jRes] = await Promise.all([
          api.getMetrics(agent.id, range),
          api.getContainers(agent.id),
          api.listOSJobs(agent.id).catch(() => ({ jobs: [] })),
        ]);
        if (!active) return;
        setPoints(mRes.points || []);
        setContainers(cRes.containers || []);
        setJobs(jRes.jobs || []);
        setLoadError('');
      } catch (err) {
        if (!active) return;
        setLoadError(err instanceof Error ? err.message : 'Erreur de chargement des métriques');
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
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-xl sm:text-2xl font-bold tracking-tight truncate">{agent.name}</h1>
              <Badge tone={agent.status === 'online' ? 'ok' : 'err'}>
                {agent.status === 'online' ? 'En ligne' : 'Hors ligne'}
              </Badge>
              {inMaintenance && (
                <Badge tone="warn">
                  <BellOff className="h-3 w-3" />
                  Silence jusqu’à {fmtDateTime(agent.maintenance_until)}
                </Badge>
              )}
              {outdated && (
                <Badge tone="warn">
                  Agent v{agent.agent_version} → v{hubVersion?.replace(/^v/i, '')}
                </Badge>
              )}
              {agent.uptime_7d !== undefined && (
                <Badge tone={agent.uptime_7d >= 99 ? 'ok' : agent.uptime_7d >= 95 ? 'warn' : 'err'}>
                  Dispo 7j : {agent.uptime_7d.toFixed(1).replace('.', ',')} %
                  {agent.uptime_30d !== undefined ? ` · 30j : ${agent.uptime_30d.toFixed(1).replace('.', ',')} %` : ''}
                </Badge>
              )}
            </div>
            <p className="text-xs text-zinc-500 truncate mt-0.5">
              {agent.hostname} · {agent.os} ({agent.arch}) · {agent.cpu_cores} cœurs · Uptime {fmtUptime(m?.uptime_sec)}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <div className="relative">
            {inMaintenance ? (
              <Button variant="default" size="sm" disabled={snoozeBusy} onClick={() => void setMaintenance(0)}>
                <BellOff className="h-3.5 w-3.5 text-amber-500" />
                Arrêter le silence
              </Button>
            ) : (
              <>
                <Button variant="default" size="sm" disabled={snoozeBusy} onClick={() => setSnoozeOpen((v) => !v)}>
                  <BellOff className="h-3.5 w-3.5 text-zinc-500" />
                  Silence
                </Button>
                {snoozeOpen && (
                  <div className="absolute right-0 mt-1.5 w-44 rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 shadow-lg p-1.5 z-20 space-y-1 text-xs">
                    {[
                      { min: 30, label: '30 minutes' },
                      { min: 120, label: '2 heures' },
                      { min: 480, label: '8 heures' },
                      { min: 1440, label: '24 heures' },
                    ].map((opt) => (
                      <button
                        key={opt.min}
                        type="button"
                        onClick={() => void setMaintenance(opt.min)}
                        className="w-full text-left px-2.5 py-1.5 rounded-lg hover:bg-zinc-100 dark:hover:bg-zinc-800 transition"
                      >
                        Mettre en silence {opt.label}
                      </button>
                    ))}
                  </div>
                )}
              </>
            )}
          </div>
          {onOpenAlerts && (
            <Button variant="default" size="sm" onClick={onOpenAlerts}>
              <Bell className="h-4 w-4 text-violet-500" />
              Alertes
            </Button>
          )}
          {onOpenLogs && (
            <Button variant="default" size="sm" onClick={onOpenLogs}>
              <ScrollText className="h-4 w-4 text-violet-500" />
              Logs
            </Button>
          )}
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
      </div>

      {loadError && (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-600 dark:text-amber-300">
          Impossible de rafraîchir les métriques : {loadError}
        </div>
      )}

      {/* Notes & Tags */}
      <Card className="p-4">
        {editingMeta ? (
          <form onSubmit={saveMeta} className="space-y-3">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <div>
                <label className="block text-xs text-zinc-500 mb-1">Tags (séparés par des virgules, ex. NAS, Prod, Media)</label>
                <Input
                  value={tagsDraft}
                  onChange={(e) => setTagsDraft(e.target.value)}
                  placeholder="NAS, Prod, Homelab"
                />
              </div>
              <div>
                <label className="block text-xs text-zinc-500 mb-1">Notes / mémo (rôle, IP, matériel, lien utile…)</label>
                <Input
                  value={notesDraft}
                  onChange={(e) => setNotesDraft(e.target.value)}
                  placeholder="Ex. Serveur média 192.168.1.40 — Proxmox CT 104"
                />
              </div>
              <div>
                <label className="block text-xs text-zinc-500 mb-1">Disques exclus des alertes (points de montage)</label>
                <Input
                  value={exclDisksDraft}
                  onChange={(e) => setExclDisksDraft(e.target.value)}
                  placeholder="Ex. /mnt/backup, /srv/archive"
                />
              </div>
              <div>
                <label className="block text-xs text-zinc-500 mb-1">Conteneurs exclus des alertes Docker</label>
                <Input
                  value={exclContainersDraft}
                  onChange={(e) => setExclContainersDraft(e.target.value)}
                  placeholder="Ex. watchtower, backup-job"
                />
              </div>
            </div>
            <div className="flex items-center justify-end gap-2">
              <Button type="button" size="sm" variant="ghost" onClick={() => setEditingMeta(false)}>
                <X className="h-3.5 w-3.5" />
                Annuler
              </Button>
              <Button type="submit" size="sm" variant="primary" disabled={metaBusy}>
                <Check className="h-3.5 w-3.5" />
                Enregistrer
              </Button>
            </div>
          </form>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex items-center gap-2 flex-wrap min-w-0">
              <StickyNote className="h-4 w-4 text-violet-500 shrink-0" />
              {(agent.tags || []).map((t) => (
                <Badge key={t} tone="accent">
                  <Tag className="h-2.5 w-2.5" />
                  {t}
                </Badge>
              ))}
              {agent.notes ? (
                <span className="text-zinc-600 dark:text-zinc-300">{agent.notes}</span>
              ) : (agent.tags || []).length === 0 ? (
                <span className="text-zinc-500">Aucun tag ni note pour ce serveur.</span>
              ) : null}
            </div>
            <Button size="sm" variant="ghost" onClick={() => setEditingMeta(true)}>
              <Pencil className="h-3.5 w-3.5" />
              {agent.notes || (agent.tags || []).length > 0 ? 'Modifier' : 'Ajouter notes / tags'}
            </Button>
          </div>
        )}
      </Card>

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

      {/* Sécurité : Fail2ban, Pare-feu & Ports ouverts (optionnel dans Paramètres) */}
      {securityConfig.security_enabled &&
        (securityConfig.security_fail2ban || securityConfig.security_firewall || securityConfig.security_ports) &&
        agent.extensions?.security &&
        (() => {
          const sec = agent.extensions.security;
          const f2b = sec.fail2ban;
          const fw = sec.firewall;
          const fwRules = fw?.rules || [];
          const allPorts = sec.ports || [];
          const filteredPorts = allPorts.filter((p) => {
            if (portFilter === 'risk') return p.risk === 'danger' || p.risk === 'warning';
            if (portFilter === 'exposed') return p.exposed;
            return true;
          });

          const fwName =
            fw?.backend === 'ufw'
              ? 'UFW'
              : fw?.backend === 'firewalld'
                ? 'firewalld'
                : fw?.backend === 'nftables'
                  ? 'nftables'
                  : fw?.backend === 'iptables'
                    ? 'iptables'
                    : 'Pare-feu';

          return (
            <Card className="p-4 sm:p-5 space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-semibold flex items-center gap-2">
                  <Shield className="h-4 w-4 text-violet-500" />
                  Sécurité & Réseau
                </h3>
                {securityConfig.security_ports && (
                  <div className="flex items-center gap-1.5 flex-wrap">
                    {sec.danger_count > 0 && (
                      <Badge tone="err">
                        <ShieldAlert className="h-3 w-3" />
                        {sec.danger_count} dangereux
                      </Badge>
                    )}
                    {sec.warning_count > 0 && (
                      <Badge tone="warn">
                        <AlertTriangle className="h-3 w-3" />
                        {sec.warning_count} à surveiller
                      </Badge>
                    )}
                    {sec.danger_count === 0 && sec.warning_count === 0 && (
                      <Badge tone="ok">
                        <ShieldCheck className="h-3 w-3" />
                        RAS
                      </Badge>
                    )}
                  </div>
                )}
              </div>

              {/* Cartes Fail2ban & Pare-feu */}
              {(securityConfig.security_fail2ban || securityConfig.security_firewall) && (
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                  {/* Bloc Fail2ban */}
                  {securityConfig.security_fail2ban && (
                    <div
                      className={`rounded-xl border p-3.5 flex flex-col justify-between gap-3 ${
                        f2b.active
                          ? 'border-emerald-500/30 bg-emerald-500/5'
                          : f2b.installed
                            ? 'border-amber-500/35 bg-amber-500/5'
                            : 'border-zinc-200 dark:border-zinc-800 bg-zinc-50/60 dark:bg-zinc-900/40'
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-start gap-3 min-w-0">
                          {f2b.active ? (
                            <ShieldCheck className="h-5 w-5 text-emerald-500 shrink-0 mt-0.5" />
                          ) : f2b.installed ? (
                            <ShieldAlert className="h-5 w-5 text-amber-500 shrink-0 mt-0.5" />
                          ) : (
                            <ShieldOff className="h-5 w-5 text-zinc-400 shrink-0 mt-0.5" />
                          )}
                          <div className="min-w-0">
                            <div className="flex items-center gap-2 flex-wrap">
                              <span className="text-sm font-semibold">Fail2ban</span>
                              <Badge tone={f2b.active ? 'ok' : f2b.installed ? 'warn' : 'neutral'}>
                                {f2b.active ? 'Actif' : f2b.installed ? 'Inactif' : 'Non installé'}
                              </Badge>
                            </div>
                            <p className="text-xs text-zinc-500 mt-1">
                              {f2b.active
                                ? f2b.jails && f2b.jails.length > 0
                                  ? `Prisons actives : ${f2b.jails.join(', ')}`
                                  : 'Service fail2ban-server actif.'
                                : f2b.installed
                                  ? 'Installé mais le service est arrêté.'
                                  : 'Aucune protection anti-bruteforce détectée.'}
                            </p>
                          </div>
                        </div>
                      </div>
                      {onConfigureFail2ban && agent.status === 'online' && (
                        <div className="flex justify-end">
                          <Button
                            size="sm"
                            variant={f2b.active ? 'default' : 'primary'}
                            onClick={() => setF2bModalOpen(true)}
                          >
                            <Settings2 className="h-3.5 w-3.5" />
                            {f2b.active ? 'Configurer' : f2b.installed ? 'Activer & régler' : 'Installer & activer'}
                          </Button>
                        </div>
                      )}
                    </div>
                  )}

                  {/* Bloc Pare-feu */}
                  {securityConfig.security_firewall && (
                    <div
                      className={`rounded-xl border p-3.5 flex flex-col justify-between gap-3 ${
                        fw?.active
                          ? 'border-emerald-500/30 bg-emerald-500/5'
                          : fw?.detected
                            ? 'border-amber-500/35 bg-amber-500/5'
                            : 'border-zinc-200 dark:border-zinc-800 bg-zinc-50/60 dark:bg-zinc-900/40'
                      }`}
                    >
                      <div className="flex items-start gap-3 min-w-0">
                        <Flame
                          className={`h-5 w-5 shrink-0 mt-0.5 ${
                            fw?.active ? 'text-emerald-500' : fw?.detected ? 'text-amber-500' : 'text-zinc-400'
                          }`}
                        />
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2 flex-wrap">
                            <span className="text-sm font-semibold">{fwName}</span>
                            <Badge tone={fw?.active ? 'ok' : fw?.detected ? 'warn' : 'neutral'}>
                              {fw?.active ? 'Actif' : fw?.detected ? 'Inactif' : 'Non détecté'}
                            </Badge>
                            {fw?.active && fw.default_input && fw.default_input !== 'unknown' && (
                              <Badge tone={fw.default_input === 'allow' ? 'warn' : 'accent'}>
                                Entrée : {fw.default_input.toUpperCase()}
                              </Badge>
                            )}
                          </div>
                          <p className="text-xs text-zinc-500 mt-1">
                            {fw?.active
                              ? fwRules.length > 0
                                ? `${fwRules.length} règle${fwRules.length > 1 ? 's' : ''} entrante${fwRules.length > 1 ? 's' : ''} détectée${fwRules.length > 1 ? 's' : ''}.`
                                : 'Pare-feu actif (aucune règle explicite détectée).'
                              : fw?.detected
                                ? `${fwName} est installé mais désactivé.`
                                : 'Aucun pare-feu détecté (UFW, firewalld, nftables, iptables).'}
                          </p>
                        </div>
                      </div>

                      {fw?.active && fwRules.length > 0 && (
                        <div className="space-y-2">
                          <div className="flex justify-end">
                            <Button size="sm" variant="ghost" onClick={() => setShowFwRules((v) => !v)}>
                              {showFwRules ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
                              {showFwRules ? 'Masquer les règles' : `Voir les ${fwRules.length} règles`}
                            </Button>
                          </div>
                          {showFwRules && (
                            <div className="max-h-44 overflow-y-auto rounded-lg border border-zinc-200/70 dark:border-zinc-800 bg-white/70 dark:bg-zinc-950/60 divide-y divide-zinc-200/60 dark:divide-zinc-800/80 text-xs">
                              {fwRules.map((r, idx) => (
                                <div key={`${r.action}-${r.proto}-${r.port}-${idx}`} className="px-2.5 py-1.5 flex items-center justify-between gap-2">
                                  <div className="flex items-center gap-2 min-w-0">
                                    <Badge tone={r.action === 'allow' || r.action === 'limit' ? 'ok' : 'err'}>
                                      {r.action.toUpperCase()}
                                    </Badge>
                                    <span className="font-mono font-semibold">
                                      {r.port}/{r.proto.toUpperCase()}
                                    </span>
                                    {r.comment && <span className="text-zinc-500 truncate">({r.comment})</span>}
                                  </div>
                                  <span className="text-[11px] font-mono text-zinc-500 shrink-0">{r.source || 'Anywhere'}</span>
                                </div>
                              ))}
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              )}

              {/* Filtres & Liste Ports ouverts */}
              {securityConfig.security_ports && (
                <>
                  <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <div className="text-xs text-zinc-500">
                      {allPorts.length} port{allPorts.length > 1 ? 's' : ''} en écoute · {sec.exposed_count} exposé{sec.exposed_count > 1 ? 's' : ''} sur le réseau
                    </div>
                    <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-0.5 text-xs">
                      {[
                        { k: 'all', label: `Tous (${allPorts.length})` },
                        { k: 'risk', label: `Risques (${sec.danger_count + sec.warning_count})` },
                        { k: 'exposed', label: `Exposés (${sec.exposed_count})` },
                      ].map((opt) => (
                        <button
                          key={opt.k}
                          type="button"
                          onClick={() => setPortFilter(opt.k as 'all' | 'risk' | 'exposed')}
                          className={`px-2.5 py-1 rounded-md font-medium transition ${
                            portFilter === opt.k
                              ? 'bg-violet-600 text-white'
                              : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                          }`}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  </div>

                  {filteredPorts.length === 0 ? (
                    <p className="text-xs text-zinc-500 py-4 text-center">Aucun port dans cette catégorie.</p>
                  ) : (
                    <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
                      {filteredPorts.map((p) => (
                        <div
                          key={`${p.proto}:${p.port}:${p.bind}`}
                          className="py-2.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2"
                        >
                          <div className="min-w-0 space-y-0.5">
                            <div className="flex items-center gap-2 flex-wrap">
                              <span className="font-mono text-xs font-semibold px-2 py-0.5 rounded-md bg-zinc-100 dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-800">
                                {p.port}/{p.proto.toUpperCase()}
                              </span>
                              <span className="font-medium text-sm">{p.service}</span>
                              <span className="text-xs text-zinc-500">— {p.description}</span>
                            </div>
                            <p className="text-[11px] text-zinc-500">{p.reason}</p>
                          </div>

                          <div className="flex items-center gap-2 shrink-0 flex-wrap">
                            <span className="inline-flex items-center gap-1 text-[11px] font-mono text-zinc-500">
                              {p.exposed ? (
                                <Globe className="h-3 w-3 text-amber-500" />
                              ) : (
                                <Lock className="h-3 w-3 text-emerald-500" />
                              )}
                              {p.exposed ? p.bind : 'Local'}
                            </span>
                            {securityConfig.security_firewall && p.exposed && p.firewall_state && (
                              <Badge
                                tone={
                                  p.firewall_state === 'blocked'
                                    ? 'ok'
                                    : p.firewall_state === 'allowed'
                                      ? 'accent'
                                      : 'neutral'
                                }
                              >
                                {p.firewall_state === 'blocked'
                                  ? `Bloqué (${fwName})`
                                  : p.firewall_state === 'allowed'
                                    ? `Ouvert (${fwName})`
                                    : 'Sans pare-feu'}
                              </Badge>
                            )}
                            <Badge tone={p.risk === 'danger' ? 'err' : p.risk === 'warning' ? 'warn' : 'ok'}>
                              {p.risk === 'danger' ? 'Dangereux' : p.risk === 'warning' ? 'À surveiller' : 'OK'}
                            </Badge>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              )}
            </Card>
          );
        })()}

      {/* Historique des opérations (mises à jour OS, redémarrages, Fail2ban) */}
      {jobs.length > 0 && (
        <Card className="p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold flex items-center gap-2">
              <History className="h-4 w-4 text-violet-500" />
              Historique des opérations ({jobs.length})
            </h3>
            <Button size="sm" variant="ghost" onClick={() => setShowHistory((v) => !v)}>
              {showHistory ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
              {showHistory ? 'Masquer' : 'Afficher'}
            </Button>
          </div>
          {showHistory && (
            <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
              {jobs.map((j) => {
                const expanded = expandedJobId === j.id;
                const actionLabel =
                  j.action === 'os_check'
                    ? 'Vérification APT'
                    : j.action === 'os_upgrade'
                      ? 'Mise à jour OS'
                      : j.action === 'os_autoremove'
                        ? 'Nettoyage autoremove'
                        : j.action === 'fail2ban_configure'
                          ? 'Configuration Fail2ban'
                          : 'Redémarrage';
                return (
                  <div key={j.id} className="py-2.5 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <div className="flex items-center gap-2 flex-wrap">
                        <Badge tone={j.status === 'ok' ? 'ok' : j.status === 'running' ? 'accent' : 'err'}>
                          {j.status === 'ok' ? 'Succès' : j.status === 'running' ? 'En cours' : 'Erreur'}
                        </Badge>
                        <span className="font-semibold">{actionLabel}</span>
                        <span className="text-zinc-500">{fmtAgo(j.started_at)}</span>
                      </div>
                      {j.logs && (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => setExpandedJobId(expanded ? null : j.id)}
                        >
                          {expanded ? 'Masquer les logs' : 'Voir les logs'}
                        </Button>
                      )}
                    </div>
                    {j.error && <p className="text-xs text-red-500">{j.error}</p>}
                    {expanded && j.logs && (
                      <pre className="rounded-lg bg-zinc-950 text-zinc-200 p-3 text-[11px] font-mono overflow-x-auto max-h-60 whitespace-pre-wrap break-words">
                        {j.logs}
                      </pre>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </Card>
      )}

      {f2bModalOpen && onConfigureFail2ban && (
        <Fail2banModal
          agent={agent}
          busy={f2bBusy}
          error={f2bError}
          onClose={() => {
            setF2bError('');
            setF2bModalOpen(false);
          }}
          onSubmit={async (params) => {
            setF2bError('');
            setF2bBusy(true);
            const res = await onConfigureFail2ban(agent, params);
            setF2bBusy(false);
            if (res.ok) {
              setF2bModalOpen(false);
            } else {
              setF2bError(res.error || 'Échec de la configuration Fail2ban');
            }
          }}
        />
      )}

      {/* Santé matérielle : Températures, SMART, Top Processus & Services */}
      {securityConfig.insights_enabled &&
        agent.extensions?.insights &&
        (() => {
          const ins = agent.extensions.insights;
          const temps = ins.temps || [];
          const smart = ins.smart || [];
          const gpus = ins.gpus || [];
          const raid = ins.raid || [];
          const zfs = ins.zfs || [];
          const topCPU = ins.top_cpu || [];
          const topMem = ins.top_mem || [];
          const services = ins.services || [];

          const showTempBlock = securityConfig.insights_temps && (temps.length > 0 || smart.length > 0 || gpus.length > 0 || raid.length > 0 || zfs.length > 0);
          const showProcBlock = securityConfig.insights_processes && (topCPU.length > 0 || topMem.length > 0);
          const showSvcBlock = securityConfig.insights_services && services.length > 0;
          if (!showTempBlock && !showProcBlock && !showSvcBlock) return null;

          return (
            <div className="space-y-4">
              {showTempBlock && (
                <Card className="p-4 sm:p-5 space-y-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h3 className="text-sm font-semibold flex items-center gap-2">
                      <Thermometer className="h-4 w-4 text-rose-500" />
                      Températures & Santé SMART
                    </h3>
                    {ins.max_temp_c ? (
                      <Badge tone={ins.max_temp_c >= 80 ? 'err' : ins.max_temp_c >= 65 ? 'warn' : 'ok'}>
                        Max : {fmtTemp(ins.max_temp_c, 1)}
                      </Badge>
                    ) : null}
                  </div>

                  {temps.length > 0 && (
                    <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-2.5">
                      {temps.map((t) => (
                        <div
                          key={t.label}
                          className="rounded-lg border border-zinc-200/70 dark:border-zinc-800 px-3 py-2 flex items-center justify-between gap-2"
                        >
                          <span className="text-xs text-zinc-500 truncate" title={t.label}>
                            {t.label}
                          </span>
                          <span
                            className={`text-xs font-mono font-bold shrink-0 ${
                              t.temp_c >= 80
                                ? 'text-red-500'
                                : t.temp_c >= 65
                                  ? 'text-amber-500'
                                  : 'text-emerald-500'
                            }`}
                          >
                            {fmtTemp(t.temp_c, 1)}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}

                  {smart.length > 0 && (
                    <div className="space-y-2 pt-1">
                      <div className="text-xs font-medium text-zinc-500">Santé SMART disques</div>
                      <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
                        {smart.map((d) => (
                          <div key={d.device} className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                            <div className="min-w-0">
                              <span className="font-mono font-semibold">{d.device}</span>
                              {d.model && <span className="text-zinc-500 ml-2">{d.model}</span>}
                            </div>
                            <div className="flex items-center gap-2 flex-wrap">
                              {d.temp_c ? <span className="font-mono text-zinc-500">{d.temp_c}°C</span> : null}
                              {d.power_on_hours ? (
                                <span className="font-mono text-zinc-500">{Math.round(d.power_on_hours / 24)} j</span>
                              ) : null}
                              {d.reallocated && d.reallocated > 0 ? (
                                <Badge tone="warn">{d.reallocated} secteurs réalloués</Badge>
                              ) : null}
                              <Badge tone={d.health === 'PASSED' ? 'ok' : d.health === 'FAILED' ? 'err' : 'neutral'}>
                                {d.health}
                              </Badge>
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {gpus.length > 0 && (
                    <div className="space-y-2 pt-1">
                      <div className="text-xs font-medium text-zinc-500">GPU ({gpus.length})</div>
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                        {gpus.map((g, idx) => (
                          <div
                            key={`${g.name}-${idx}`}
                            className="rounded-xl border border-zinc-200/70 dark:border-zinc-800 px-3.5 py-2.5 space-y-1.5 text-xs"
                          >
                            <div className="flex items-center justify-between gap-2">
                              <span className="font-semibold truncate" title={g.name}>{g.name}</span>
                              <Badge tone="neutral">{g.vendor.toUpperCase()}</Badge>
                            </div>
                            <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-zinc-500">
                              {g.util_pct !== undefined && <span>Charge: <strong className="text-zinc-800 dark:text-zinc-200">{g.util_pct.toFixed(0)}%</strong></span>}
                              {g.mem_total_mb ? (
                                <span>VRAM: <strong className="text-zinc-800 dark:text-zinc-200">{Math.round(g.mem_used_mb || 0)}/{Math.round(g.mem_total_mb)} Mo</strong></span>
                              ) : null}
                              {g.temp_c ? <span>{fmtTemp(g.temp_c, 0)}</span> : null}
                              {g.power_w ? <span>{g.power_w.toFixed(0)} W</span> : null}
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {(raid.length > 0 || zfs.length > 0) && (
                    <div className="space-y-2 pt-1">
                      <div className="text-xs font-medium text-zinc-500">Stockage RAID & ZFS</div>
                      <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
                        {raid.map((r) => (
                          <div key={r.device} className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                            <div className="flex items-center gap-2">
                              <span className="font-mono font-semibold">/dev/{r.device}</span>
                              <span className="text-zinc-500 uppercase">{r.level}</span>
                              {r.details && <span className="font-mono text-[11px] text-zinc-500">{r.details}</span>}
                            </div>
                            <div className="flex items-center gap-2">
                              <span className="font-mono text-zinc-500">{r.devices_active}/{r.devices_total} disques</span>
                              {r.sync_pct !== undefined && r.sync_pct > 0 && (
                                <Badge tone="warn">Sync {r.sync_pct.toFixed(1)}%</Badge>
                              )}
                              <Badge tone={r.state === 'active' ? 'ok' : r.state === 'resyncing' ? 'warn' : 'err'}>
                                {r.state}
                              </Badge>
                            </div>
                          </div>
                        ))}
                        {zfs.map((z) => (
                          <div key={z.name} className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                            <div className="flex items-center gap-2">
                              <span className="font-mono font-semibold">ZFS · {z.name}</span>
                              {z.used_pct !== undefined && z.used_pct > 0 && (
                                <span className="font-mono text-zinc-500">{z.used_pct.toFixed(1)}% utilisé</span>
                              )}
                            </div>
                            <Badge tone={z.state === 'ONLINE' ? 'ok' : z.state === 'DEGRADED' ? 'warn' : 'err'}>
                              {z.state}
                            </Badge>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </Card>
              )}

              {showProcBlock && (
                <Card className="p-4 sm:p-5 space-y-3">
                  <h3 className="text-sm font-semibold flex items-center gap-2">
                    <Cpu className="h-4 w-4 text-sky-500" />
                    Top 5 Processus
                  </h3>
                  <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                    <div className="space-y-1.5">
                      <div className="text-xs font-medium text-zinc-500 flex items-center gap-1.5">
                        <Activity className="h-3.5 w-3.5 text-violet-500" /> Par CPU
                      </div>
                      <div className="divide-y divide-zinc-200/60 dark:divide-zinc-800/80 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
                        {topCPU.map((p) => (
                          <div key={`cpu-${p.pid}`} className="px-3 py-2 flex items-center justify-between gap-2 text-xs">
                            <div className="min-w-0 flex items-center gap-2">
                              <span className="font-mono text-[11px] text-zinc-500 w-12 shrink-0">#{p.pid}</span>
                              <span className="font-medium truncate">{p.name}</span>
                            </div>
                            <div className="flex items-center gap-3 font-mono shrink-0 tabular-nums">
                              <span className="font-semibold text-violet-500">{p.cpu_pct.toFixed(1)}%</span>
                              <span className="text-zinc-500 w-16 text-right">{p.mem_mb.toFixed(0)} Mo</span>
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>

                    <div className="space-y-1.5">
                      <div className="text-xs font-medium text-zinc-500 flex items-center gap-1.5">
                        <Activity className="h-3.5 w-3.5 text-sky-500" /> Par Mémoire (RAM)
                      </div>
                      <div className="divide-y divide-zinc-200/60 dark:divide-zinc-800/80 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
                        {topMem.map((p) => (
                          <div key={`mem-${p.pid}`} className="px-3 py-2 flex items-center justify-between gap-2 text-xs">
                            <div className="min-w-0 flex items-center gap-2">
                              <span className="font-mono text-[11px] text-zinc-500 w-12 shrink-0">#{p.pid}</span>
                              <span className="font-medium truncate">{p.name}</span>
                            </div>
                            <div className="flex items-center gap-3 font-mono shrink-0 tabular-nums">
                              <span className="text-zinc-500">{p.cpu_pct.toFixed(1)}%</span>
                              <span className="font-semibold text-sky-500 w-16 text-right">{p.mem_mb.toFixed(0)} Mo</span>
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                </Card>
              )}

              {showSvcBlock && (
                <Card className="p-4 space-y-3">
                  <h3 className="text-sm font-semibold flex items-center gap-2">
                    <ServerCog className="h-4 w-4 text-violet-500" />
                    Services système détectés ({services.length})
                  </h3>
                  <div className="flex flex-wrap gap-2">
                    {services.map((s) => (
                      <div
                        key={s.name}
                        className={`inline-flex items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs ${
                          s.active
                            ? 'border-emerald-500/30 bg-emerald-500/5 text-zinc-800 dark:text-zinc-100'
                            : 'border-red-500/30 bg-red-500/5 text-red-500'
                        }`}
                      >
                        <span className={`h-2 w-2 rounded-full ${s.active ? 'bg-emerald-500' : 'bg-red-500'}`} />
                        <span className="font-medium">{s.label}</span>
                      </div>
                    ))}
                  </div>
                </Card>
              )}
            </div>
          );
        })()}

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
