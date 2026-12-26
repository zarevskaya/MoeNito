import { useState } from 'react';
import {
  AlertTriangle,
  ArrowUpCircle,
  Check,
  CheckCircle2,
  Copy,
  Download,
  History,
  Power,
  RefreshCw,
  Server,
  ShieldAlert,
  Sparkles,
  Terminal,
  X,
} from 'lucide-react';
import { api, type Agent, type OSUpdateJob } from '../lib/api';
import type { ActiveOSJobState } from '../components/OSJobModal';
import { Badge, Button, Card } from '../components/ui/Primitives';

export function UpdatesPage({
  agents,
  jobsByAgent,
  errorMsg,
  onClearError,
  rebootingAgent,
  onClearRebooting,
  onStartAction,
  onCheckAll,
  onUpgradeAll,
  onRequestReboot,
  onOpenJobModal,
}: {
  agents: Agent[];
  jobsByAgent: Record<string, ActiveOSJobState>;
  errorMsg: string;
  onClearError: () => void;
  rebootingAgent: { id: string; name: string; sawOffline: boolean } | null;
  onClearRebooting: () => void;
  onStartAction: (ag: Agent, action: 'os_check' | 'os_upgrade' | 'os_autoremove', openModal?: boolean) => void;
  onCheckAll: () => void;
  onUpgradeAll: () => void;
  onRequestReboot: (ag: Agent) => void;
  onOpenJobModal: (agentId: string) => void;
}) {
  const [setupAgent, setSetupAgent] = useState<Agent | null>(null);
  const [copied, setCopied] = useState(false);
  const [historyAgent, setHistoryAgent] = useState<Agent | null>(null);
  const [historyJobs, setHistoryJobs] = useState<OSUpdateJob[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);

  const installCmd = `curl -fsSL ${window.location.origin}/install-updater.sh | sudo sh`;

  const openHistory = async (ag: Agent) => {
    setHistoryAgent(ag);
    setHistoryLoading(true);
    try {
      const res = await api.listOSJobs(ag.id);
      setHistoryJobs(res.jobs || []);
    } catch {
      setHistoryJobs([]);
    } finally {
      setHistoryLoading(false);
    }
  };

  const copyInstall = async () => {
    try {
      await navigator.clipboard.writeText(installCmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // ignore
    }
  };

  const rebootedBackOnline =
    rebootingAgent &&
    rebootingAgent.sawOffline &&
    agents.find((a) => a.id === rebootingAgent.id)?.status === 'online';

  const totalUpdates = agents.reduce((acc, a) => acc + (a.extensions?.os_updates?.available || 0), 0);
  const totalReboots = agents.filter((a) => a.extensions?.os_updates?.reboot_required).length;
  const activeUpdaters = agents.filter(
    (a) => a.status === 'online' && a.capabilities?.includes('os_upgrade'),
  );
  const upgradableAgents = activeUpdaters.filter((a) => (a.extensions?.os_updates?.available || 0) > 0);
  const runningCount = Object.values(jobsByAgent).filter((j) => j.status === 'running').length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight flex items-center gap-2">
            <ArrowUpCircle className="h-6 w-6 text-violet-500" />
            Mises à jour système
          </h1>
          <p className="text-xs sm:text-sm text-zinc-500 mt-0.5">
            {totalUpdates > 0
              ? `${totalUpdates} paquet${totalUpdates > 1 ? 's' : ''} en attente`
              : 'Tous les serveurs semblent à jour'}
            {totalReboots > 0 && ` · ${totalReboots} redémarrage${totalReboots > 1 ? 's' : ''} requis`}
          </p>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {activeUpdaters.length > 0 && (
            <Button variant="default" size="sm" disabled={runningCount > 0} onClick={onCheckAll}>
              <RefreshCw className={`h-4 w-4 ${runningCount > 0 ? 'animate-spin' : ''}`} />
              {runningCount > 0 ? `En cours (${runningCount})…` : 'Tout vérifier'}
            </Button>
          )}
          {upgradableAgents.length > 0 && (
            <Button variant="primary" size="sm" disabled={runningCount > 0} onClick={onUpgradeAll}>
              <Download className="h-4 w-4" />
              Tout mettre à jour ({upgradableAgents.length})
            </Button>
          )}
        </div>
      </div>

      {errorMsg && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-600 dark:text-red-400 flex items-center justify-between gap-2">
          <span>{errorMsg}</span>
          <button type="button" onClick={onClearError} className="hover:text-red-500 dark:hover:text-red-300">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Bandeau de suivi de redémarrage */}
      {rebootingAgent && (
        <Card className={`p-4 border ${rebootedBackOnline ? 'border-emerald-500/40 bg-emerald-500/10' : 'border-amber-500/40 bg-amber-500/10'}`}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 text-sm">
              {rebootedBackOnline ? (
                <CheckCircle2 className="h-5 w-5 text-emerald-500 shrink-0" />
              ) : (
                <RefreshCw className="h-5 w-5 text-amber-500 animate-spin shrink-0" />
              )}
              <div>
                <div className="font-semibold">
                  {rebootedBackOnline
                    ? `Serveur « ${rebootingAgent.name} » de nouveau en ligne !`
                    : `Redémarrage de « ${rebootingAgent.name} » en cours…`}
                </div>
                <p className="text-xs text-zinc-500">
                  {rebootedBackOnline
                    ? 'Le redémarrage est terminé et l’agent est reconnecté.'
                    : rebootingAgent.sawOffline
                      ? 'Serveur hors ligne, en attente de reconnexion de l’agent…'
                      : 'Signal de redémarrage envoyé, arrêt des services en cours…'}
                </p>
              </div>
            </div>
            <Button variant="ghost" size="sm" onClick={onClearRebooting}>
              Fermer
            </Button>
          </div>
        </Card>
      )}

      {/* Cartes par serveur */}
      {agents.length === 0 ? (
        <Card className="p-10 text-center text-sm text-zinc-500">
          Aucun serveur enregistré. Ajoutez un nœud pour suivre ses mises à jour système.
        </Card>
      ) : (
        <div className="grid grid-cols-1 gap-4">
          {agents.map((ag) => {
            const upd = ag.extensions?.os_updates;
            const canUpgrade = ag.capabilities?.includes('os_upgrade');
            const online = ag.status === 'online';
            const job = jobsByAgent[ag.id];
            const isJobRunning = job?.status === 'running';

            return (
              <Card key={ag.id} className="p-4 sm:p-5 space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex items-center gap-2 flex-wrap">
                      <Server className="h-4 w-4 text-violet-500 shrink-0" />
                      <span className="font-semibold text-base truncate">{ag.name}</span>
                      <Badge tone={online ? 'ok' : 'err'}>
                        {online ? 'En ligne' : 'Hors ligne'}
                      </Badge>
                      {canUpgrade ? (
                        <Badge tone="accent">Mises à jour actives</Badge>
                      ) : (
                        <Badge tone="neutral">Lecture seule</Badge>
                      )}
                      {isJobRunning && (
                        <Badge tone="warn">
                          <RefreshCw className="h-3 w-3 animate-spin" />
                          {job.action === 'os_check' ? 'Vérification…' : job.action === 'os_upgrade' ? 'Mise à jour…' : 'Redémarrage…'}
                        </Badge>
                      )}
                    </div>
                    <p className="text-xs text-zinc-500 truncate">
                      {ag.hostname} · {ag.os || 'Linux'} ({ag.arch}) · Noyau {ag.kernel || '—'}
                    </p>
                  </div>

                  {/* Actions */}
                  <div className="flex items-center gap-2 flex-wrap">
                    {job && (
                      <Button variant="ghost" size="sm" onClick={() => onOpenJobModal(ag.id)}>
                        <Terminal className="h-3.5 w-3.5" />
                        Logs
                      </Button>
                    )}
                    {canUpgrade ? (
                      <>
                        <Button
                          variant="default"
                          size="sm"
                          disabled={!online || isJobRunning}
                          onClick={() => onStartAction(ag, 'os_check', true)}
                        >
                          <RefreshCw className={`h-3.5 w-3.5 ${isJobRunning && job?.action === 'os_check' ? 'animate-spin' : ''}`} />
                          Vérifier
                        </Button>
                        <Button
                          variant="primary"
                          size="sm"
                          disabled={!online || isJobRunning || (upd ? upd.available === 0 : false)}
                          onClick={() => onStartAction(ag, 'os_upgrade', true)}
                        >
                          <Download className="h-3.5 w-3.5" />
                          Mettre à jour
                        </Button>
                        {upd && (upd.autoremovable || 0) > 0 && (
                          <Button
                            variant="default"
                            size="sm"
                            disabled={!online || isJobRunning}
                            onClick={() => onStartAction(ag, 'os_autoremove', true)}
                            title="Supprimer les anciens noyaux et dépendances inutilisées (apt autoremove)"
                          >
                            <Sparkles className="h-3.5 w-3.5" />
                            Nettoyer ({upd.autoremovable})
                          </Button>
                        )}
                        <Button
                          variant={upd?.reboot_required ? 'danger' : 'ghost'}
                          size="sm"
                          disabled={!online || isJobRunning}
                          onClick={() => onRequestReboot(ag)}
                          title="Redémarrer le serveur"
                        >
                          <Power className="h-3.5 w-3.5" />
                          Redémarrer
                        </Button>
                        <Button variant="ghost" size="sm" onClick={() => openHistory(ag)} title="Historique">
                          <History className="h-3.5 w-3.5" />
                        </Button>
                      </>
                    ) : (
                      <Button variant="default" size="sm" onClick={() => setSetupAgent(ag)}>
                        <Terminal className="h-3.5 w-3.5" />
                        Activer les mises à jour
                      </Button>
                    )}
                  </div>
                </div>

                {/* Bandeau Reboot requis */}
                {upd?.reboot_required && (
                  <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-start gap-2.5 min-w-0">
                      <AlertTriangle className="h-4 w-4 text-amber-500 shrink-0 mt-0.5" />
                      <div className="text-xs min-w-0">
                        <div className="font-semibold text-amber-600 dark:text-amber-300">
                          Redémarrage recommandé pour appliquer les mises à jour système
                        </div>
                        {upd.reboot_packages && upd.reboot_packages.length > 0 && (
                          <div className="text-zinc-600 dark:text-zinc-400 mt-0.5 truncate">
                            Paquets concernés : <span className="font-mono">{upd.reboot_packages.join(', ')}</span>
                          </div>
                        )}
                      </div>
                    </div>
                    {canUpgrade && online && (
                      <Button variant="danger" size="sm" onClick={() => onRequestReboot(ag)}>
                        <Power className="h-3.5 w-3.5" />
                        Redémarrer maintenant
                      </Button>
                    )}
                  </div>
                )}

                {/* Résumé paquets */}
                {upd ? (
                  <div className="space-y-2">
                    <div className="flex items-center gap-2 flex-wrap text-xs">
                      {upd.available > 0 ? (
                        <Badge tone={upd.security > 0 ? 'warn' : 'accent'}>
                          {upd.available} paquet{upd.available > 1 ? 's' : ''} disponible{upd.available > 1 ? 's' : ''} ({upd.manager.toUpperCase()})
                        </Badge>
                      ) : (
                        <Badge tone="ok">
                          <CheckCircle2 className="h-3 w-3 mr-1 inline" />
                          Système à jour
                        </Badge>
                      )}
                      {upd.security > 0 && (
                        <Badge tone="err">
                          <ShieldAlert className="h-3 w-3 mr-1 inline" />
                          {upd.security} sécurité
                        </Badge>
                      )}
                    </div>

                    {upd.packages && upd.packages.length > 0 && (
                      <div className="flex flex-wrap gap-1.5">
                        {upd.packages.map((pkg) => (
                          <span
                            key={pkg}
                            className="rounded-md border border-zinc-200 dark:border-zinc-800 bg-zinc-100/70 dark:bg-zinc-900 px-2 py-0.5 text-[11px] font-mono text-zinc-700 dark:text-zinc-300"
                          >
                            {pkg}
                          </span>
                        ))}
                        {upd.available > upd.packages.length && (
                          <span className="text-xs text-zinc-500 self-center">
                            +{upd.available - upd.packages.length} autres
                          </span>
                        )}
                      </div>
                    )}
                  </div>
                ) : (
                  <p className="text-xs text-zinc-500">Aucune information APT remontée pour ce serveur.</p>
                )}
              </Card>
            );
          })}
        </div>
      )}

      {/* Modale d'activation moenito-updater (1 commande) */}
      {setupAgent && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
          <Card className="w-full max-w-xl p-5 space-y-4 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">
                Activer les mises à jour OS sur « {setupAgent.name} »
              </h3>
              <button
                type="button"
                onClick={() => setSetupAgent(null)}
                className="p-1 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <p className="text-xs text-zinc-500 leading-relaxed">
              Pour garder le conteneur <code className="font-mono">moenito-agent</code> 100 % isolé et non-privilégié,
              installez le micro-service systemd <code className="font-mono">moenito-updater</code> sur l&apos;hôte
              (liste blanche stricte : <code className="font-mono">apt-get update</code>, <code className="font-mono">apt-get upgrade -y</code>, <code className="font-mono">systemctl reboot</code>) :
            </p>

            <div className="space-y-2">
              <div className="text-xs font-medium">1. Exécutez cette commande sur le serveur :</div>
              <div className="flex items-center gap-2 rounded-xl bg-zinc-950 border border-zinc-800 p-3">
                <code className="flex-1 text-xs font-mono text-emerald-400 break-all">{installCmd}</code>
                <Button variant="default" size="sm" onClick={copyInstall}>
                  {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                  {copied ? 'Copié' : 'Copier'}
                </Button>
              </div>
            </div>

            <div className="space-y-1.5">
              <div className="text-xs font-medium">
                2. Vérifiez que le <code className="font-mono">docker-compose.yml</code> de l&apos;agent contient le volume :
              </div>
              <pre className="rounded-xl bg-zinc-950 border border-zinc-800 p-3 text-xs font-mono text-zinc-300 overflow-x-auto">
{`    volumes:
      - /run/moenito:/run/moenito`}
              </pre>
              <p className="text-[11px] text-zinc-500">
                Puis relancez <code className="font-mono">docker compose up -d</code>. Le serveur passera automatiquement en mode « Mises à jour actives ».
              </p>
            </div>

            <div className="flex justify-end pt-1">
              <Button variant="primary" size="sm" onClick={() => setSetupAgent(null)}>
                Compris
              </Button>
            </div>
          </Card>
        </div>
      )}

      {/* Historique des opérations OS */}
      {historyAgent && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
          <Card className="w-full max-w-2xl max-h-[80vh] flex flex-col overflow-hidden shadow-2xl">
            <div className="flex items-center justify-between px-5 py-3.5 border-b border-zinc-200 dark:border-zinc-800">
              <h3 className="text-sm font-semibold">Historique OS · {historyAgent.name}</h3>
              <button
                type="button"
                onClick={() => setHistoryAgent(null)}
                className="p-1 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto p-5 space-y-3">
              {historyLoading ? (
                <p className="text-xs text-zinc-500 text-center py-6">Chargement…</p>
              ) : historyJobs.length === 0 ? (
                <p className="text-xs text-zinc-500 text-center py-6">Aucune opération enregistrée.</p>
              ) : (
                historyJobs.map((j) => (
                  <div key={j.id} className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3 space-y-1.5 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <Badge tone={j.status === 'ok' ? 'ok' : j.status === 'error' ? 'err' : 'accent'}>
                          {j.status === 'ok' ? 'Succès' : j.status === 'error' ? 'Erreur' : 'En cours'}
                        </Badge>
                        <span className="font-medium">
                          {j.action === 'os_check' ? 'Vérification' : j.action === 'os_upgrade' ? 'Mise à jour' : 'Redémarrage'}
                        </span>
                      </div>
                      <span className="text-zinc-500">
                        {new Date(j.started_at * 1000).toLocaleString('fr-FR')}
                      </span>
                    </div>
                    {j.error && <div className="text-red-400">{j.error}</div>}
                    {j.logs && (
                      <details className="pt-1">
                        <summary className="cursor-pointer text-zinc-500 hover:text-zinc-300">Voir le journal</summary>
                        <pre className="mt-2 max-h-48 overflow-y-auto overflow-x-hidden rounded-lg bg-zinc-950 p-2.5 font-mono text-[11px] text-zinc-300 whitespace-pre-wrap break-words [overflow-wrap:anywhere]">
                          {j.logs}
                        </pre>
                      </details>
                    )}
                  </div>
                ))
              )}
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
