import {
  ArrowUpCircle,
  Bell,
  CheckCircle2,
  Cpu,
  Download,
  Flame,
  HardDrive,
  MemoryStick,
  Network,
  Plus,
  Power,
  RefreshCw,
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
import { fmtBps, fmtBytes, fmtPct, fmtUptime } from '../lib/format';
import { Badge, Button, Card, ProgressBar } from '../components/ui/Primitives';

export function DashboardPage({
  agents,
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
        <div className="flex flex-wrap items-center gap-2">
          {activeUpdaters.length > 0 && (
            <Button variant="default" size="sm" disabled={anyJobRunning} onClick={onCheckAll}>
              <RefreshCw className={`h-4 w-4 ${anyJobRunning ? 'animate-spin' : ''}`} />
              Tout vérifier
            </Button>
          )}
          {upgradableAgents.length > 0 && (
            <Button variant="primary" size="sm" disabled={anyJobRunning} onClick={onUpgradeAll}>
              <Download className="h-4 w-4" />
              Tout mettre à jour ({upgradableAgents.length})
            </Button>
          )}
          <Button variant="default" size="sm" onClick={onAddNode}>
            <Plus className="h-4 w-4" />
            Ajouter un serveur
          </Button>
        </div>
      </div>

      {/* Cartes de synthèse globale */}
      {agents.length > 0 && (
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <Card className="p-4 flex items-center gap-3">
            <div className={`h-10 w-10 rounded-xl flex items-center justify-center shrink-0 ${offline > 0 ? 'bg-red-500/10 text-red-500' : 'bg-emerald-500/10 text-emerald-500'}`}>
              <Server className="h-5 w-5" />
            </div>
            <div className="min-w-0">
              <div className="text-[11px] font-medium text-zinc-500">Serveurs</div>
              <div className="text-base font-bold tabular-nums">
                {online} <span className="text-xs font-normal text-zinc-500">/ {agents.length} en ligne</span>
              </div>
            </div>
          </Card>

          {securityConfig.security_enabled && (
            <Card className="p-4 flex items-center gap-3">
              <div className={`h-10 w-10 rounded-xl flex items-center justify-center shrink-0 ${totalDangerPorts > 0 ? 'bg-red-500/10 text-red-500' : 'bg-violet-500/10 text-violet-500'}`}>
                {totalDangerPorts > 0 ? <ShieldAlert className="h-5 w-5" /> : <Shield className="h-5 w-5" />}
              </div>
              <div className="min-w-0">
                <div className="text-[11px] font-medium text-zinc-500">Sécurité</div>
                <div className="text-xs font-semibold flex flex-wrap items-center gap-x-2 gap-y-0.5 mt-0.5">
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
                    <span className="text-red-500">
                      {totalDangerPorts} risque{totalDangerPorts > 1 ? 's' : ''}
                    </span>
                  )}
                </div>
              </div>
            </Card>
          )}

          <Card onClick={onOpenUpdates} className="p-4 flex items-center gap-3">
            <div className={`h-10 w-10 rounded-xl flex items-center justify-center shrink-0 ${totalReboots > 0 || totalSecurity > 0 ? 'bg-amber-500/10 text-amber-500' : totalUpdates > 0 ? 'bg-violet-500/10 text-violet-500' : 'bg-emerald-500/10 text-emerald-500'}`}>
              {totalUpdates > 0 || totalReboots > 0 ? <ArrowUpCircle className="h-5 w-5" /> : <CheckCircle2 className="h-5 w-5" />}
            </div>
            <div className="min-w-0">
              <div className="text-[11px] font-medium text-zinc-500">Mises à jour OS</div>
              <div className="text-sm font-bold truncate">
                {totalUpdates > 0
                  ? `${totalUpdates} paquet${totalUpdates > 1 ? 's' : ''}`
                  : totalReboots > 0
                    ? `${totalReboots} reboot`
                    : 'Tout est à jour'}
              </div>
            </div>
          </Card>

          <Card onClick={firingCount > 0 ? onOpenAlerts : onOpenSettings} className="p-4 flex items-center gap-3">
            <div className={`h-10 w-10 rounded-xl flex items-center justify-center shrink-0 ${firingCount > 0 ? 'bg-red-500/10 text-red-500' : 'bg-sky-500/10 text-sky-500'}`}>
              <Bell className="h-5 w-5" />
            </div>
            <div className="min-w-0">
              <div className="text-[11px] font-medium text-zinc-500">Alertes & Notifs</div>
              <div className="text-xs font-semibold mt-0.5 truncate">
                {firingCount > 0 ? (
                  <span className="text-red-500">{firingCount} alerte{firingCount > 1 ? 's' : ''} active{firingCount > 1 ? 's' : ''}</span>
                ) : (
                  <span className="text-emerald-500">Aucune alerte</span>
                )}
                <span className="text-zinc-500 font-normal"> · {activeChannelsCount} canal{activeChannelsCount > 1 ? 'aux' : ''}</span>
              </div>
            </div>
          </Card>
        </div>
      )}

      {/* Bandeau synthétique Mises à jour & Redémarrages */}
      {agents.length > 0 && (totalUpdates > 0 || totalReboots > 0) && (
        <Card className={`p-4 border ${totalReboots > 0 || totalSecurity > 0 ? 'border-amber-500/35 bg-amber-500/5' : 'border-violet-500/30 bg-violet-500/5'}`}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-3 min-w-0">
              <div className={`p-2 rounded-xl shrink-0 ${totalReboots > 0 ? 'bg-amber-500/15 text-amber-500' : 'bg-violet-500/15 text-violet-500'}`}>
                <ArrowUpCircle className="h-5 w-5" />
              </div>
              <div className="min-w-0">
                <div className="text-sm font-semibold flex items-center gap-2 flex-wrap">
                  {totalUpdates > 0 && (
                    <span>
                      {totalUpdates} mise{totalUpdates > 1 ? 's' : ''} à jour OS disponible{totalUpdates > 1 ? 's' : ''}
                    </span>
                  )}
                  {totalSecurity > 0 && <Badge tone="err">{totalSecurity} sécurité</Badge>}
                  {totalReboots > 0 && (
                    <Badge tone="warn">
                      {totalReboots} redémarrage{totalReboots > 1 ? 's' : ''} requis
                    </Badge>
                  )}
                </div>
                <p className="text-xs text-zinc-500 mt-0.5">
                  Mettez à jour un serveur indépendamment depuis sa carte ou lancez tout d&apos;un coup.
                </p>
              </div>
            </div>
            <div className="flex items-center gap-2 flex-wrap">
              {upgradableAgents.length > 0 && (
                <Button variant="primary" size="sm" disabled={anyJobRunning} onClick={onUpgradeAll}>
                  <Download className="h-3.5 w-3.5" />
                  Tout mettre à jour ({upgradableAgents.length})
                </Button>
              )}
              <Button variant="default" size="sm" onClick={onOpenUpdates}>
                Détails
              </Button>
            </div>
          </div>
        </Card>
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
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {agents.map((a) => {
            const m = a.latest;
            const upd = a.extensions?.os_updates;
            const canUpgrade = a.status === 'online' && a.capabilities?.includes('os_upgrade');
            const job = jobsByAgent[a.id];
            const isRunning = job?.status === 'running';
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

                    {/* Micro-pilules Sécurité & Matériel (optionnelles selon Paramètres) */}
                    {(() => {
                      const sec = a.extensions?.security;
                      const ins = a.extensions?.insights;
                      const showF2B = securityConfig.security_enabled && securityConfig.security_fail2ban && sec?.fail2ban;
                      const showFW = securityConfig.security_enabled && securityConfig.security_firewall && sec?.firewall;
                      const showDanger = securityConfig.security_enabled && securityConfig.security_ports && (sec?.danger_count || 0) > 0;
                      const showTemp = securityConfig.insights_enabled && securityConfig.insights_temps && (ins?.max_temp_c || 0) > 0;
                      const smartFailed = securityConfig.insights_enabled && securityConfig.insights_temps && (ins?.smart || []).some((d) => d.health === 'FAILED');

                      if (!showF2B && !showFW && !showDanger && !showTemp && !smartFailed) return null;

                      const fwLabel =
                        sec?.firewall?.backend === 'ufw'
                          ? 'UFW'
                          : sec?.firewall?.backend === 'firewalld'
                            ? 'firewalld'
                            : sec?.firewall?.backend === 'nftables'
                              ? 'nftables'
                              : sec?.firewall?.backend === 'iptables'
                                ? 'iptables'
                                : 'Pare-feu';

                      return (
                        <div className="flex flex-wrap items-center gap-1.5">
                          {showF2B && sec?.fail2ban && (
                            <span
                              className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium ${
                                sec.fail2ban.active
                                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                                  : sec.fail2ban.installed
                                    ? 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                                    : 'border-zinc-200 dark:border-zinc-800 bg-zinc-100/60 dark:bg-zinc-900 text-zinc-500'
                              }`}
                            >
                              {sec.fail2ban.active ? (
                                <ShieldCheck className="h-3 w-3" />
                              ) : (
                                <ShieldOff className="h-3 w-3" />
                              )}
                              Fail2ban {sec.fail2ban.active ? 'OK' : sec.fail2ban.installed ? 'inactif' : 'off'}
                            </span>
                          )}
                          {showFW && sec?.firewall && (
                            <span
                              className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium ${
                                sec.firewall.active
                                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                                  : sec.firewall.detected
                                    ? 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                                    : 'border-zinc-200 dark:border-zinc-800 bg-zinc-100/60 dark:bg-zinc-900 text-zinc-500'
                              }`}
                            >
                              <Flame className="h-3 w-3" />
                              {sec.firewall.active ? `${fwLabel} actif` : sec.firewall.detected ? `${fwLabel} inactif` : 'Sans pare-feu'}
                            </span>
                          )}
                          {showDanger && sec && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-red-500/35 bg-red-500/10 px-2 py-0.5 text-[11px] font-medium text-red-500">
                              <ShieldAlert className="h-3 w-3" />
                              {sec.danger_count} port{sec.danger_count > 1 ? 's' : ''} à risque
                            </span>
                          )}
                          {showTemp && ins?.max_temp_c && (
                            <span
                              className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-mono font-medium ${
                                ins.max_temp_c >= 80
                                  ? 'border-red-500/35 bg-red-500/10 text-red-500'
                                  : ins.max_temp_c >= 65
                                    ? 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                                    : 'border-zinc-200 dark:border-zinc-800 bg-zinc-100/60 dark:bg-zinc-900 text-zinc-600 dark:text-zinc-300'
                              }`}
                            >
                              <Thermometer className="h-3 w-3" />
                              {ins.max_temp_c.toFixed(0)}°C
                            </span>
                          )}
                          {smartFailed && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-red-500/35 bg-red-500/10 px-2 py-0.5 text-[11px] font-semibold text-red-500">
                              SMART !
                            </span>
                          )}
                        </div>
                      );
                    })()}

                    {/* Pied de carte : état OS + actions rapides indépendantes */}
                    {(upd || isRunning) && (
                      <div
                        className="pt-2.5 border-t border-zinc-200/60 dark:border-zinc-800/70 flex flex-wrap items-center justify-between gap-2"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="flex flex-wrap items-center gap-1.5">
                          {isRunning ? (
                            <Badge tone="accent">
                              <RefreshCw className="h-3 w-3 animate-spin" />
                              {job.action === 'os_check' ? 'Vérification…' : job.action === 'os_upgrade' ? 'Mise à jour…' : 'Redémarrage…'}
                            </Badge>
                          ) : upd && upd.available > 0 ? (
                            <Badge tone={upd.security > 0 ? 'warn' : 'accent'}>
                              <ArrowUpCircle className="h-3 w-3" />
                              {upd.available} MàJ
                              {upd.security > 0 ? ` (${upd.security} sécu)` : ''}
                            </Badge>
                          ) : upd ? (
                            <Badge tone="ok">
                              <CheckCircle2 className="h-3 w-3" />
                              OS à jour
                            </Badge>
                          ) : null}
                          {upd?.reboot_required && (
                            <Badge tone="err">Reboot requis</Badge>
                          )}
                        </div>

                        <div className="flex items-center gap-1.5">
                          {isRunning && (
                            <Button variant="ghost" size="sm" onClick={() => onOpenJobModal(a.id)}>
                              <Terminal className="h-3.5 w-3.5" />
                              Logs
                            </Button>
                          )}
                          {!isRunning && canUpgrade && upd && upd.available > 0 && (
                            <Button
                              variant="primary"
                              size="sm"
                              onClick={() => onStartAction(a, 'os_upgrade', true)}
                            >
                              <Download className="h-3.5 w-3.5" />
                              Mettre à jour
                            </Button>
                          )}
                          {!isRunning && canUpgrade && upd && upd.available === 0 && (upd.autoremovable || 0) > 0 && (
                            <Button
                              variant="default"
                              size="sm"
                              onClick={() => onStartAction(a, 'os_autoremove', true)}
                              title="Nettoyer les anciens paquets (apt autoremove)"
                            >
                              <Sparkles className="h-3.5 w-3.5" />
                              Nettoyer ({upd.autoremovable})
                            </Button>
                          )}
                          {!isRunning && canUpgrade && upd?.reboot_required && (
                            <Button
                              variant="danger"
                              size="sm"
                              onClick={() => onRequestReboot(a)}
                            >
                              <Power className="h-3.5 w-3.5" />
                              Reboot
                            </Button>
                          )}
                        </div>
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
