import { useEffect, useRef, useState } from 'react';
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
  Terminal,
  X,
} from 'lucide-react';
import { api, type Agent, type OSUpdateJob, type OSUpdatesInfo } from '../lib/api';
import { Badge, Button, Card } from '../components/ui/Primitives';

export interface ActiveOSJobState {
  jobId: string;
  agentId: string;
  agentName: string;
  action: 'os_check' | 'os_upgrade' | 'os_reboot';
  status: 'running' | 'ok' | 'error';
  lines: string[];
  error?: string;
  osUpdates?: OSUpdatesInfo;
  startedAt: number;
}

export function UpdatesPage({
  agents,
  activeJob,
  onStartJob,
  onCloseJob,
}: {
  agents: Agent[];
  activeJob: ActiveOSJobState | null;
  onStartJob: (job: ActiveOSJobState) => void;
  onCloseJob: () => void;
}) {
  const [busyAgent, setBusyAgent] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState('');
  const [setupAgent, setSetupAgent] = useState<Agent | null>(null);
  const [copied, setCopied] = useState(false);
  const [rebootConfirm, setRebootConfirm] = useState<Agent | null>(null);
  const [rebootingAgent, setRebootingAgent] = useState<{ id: string; name: string; sawOffline: boolean } | null>(null);
  const [historyAgent, setHistoryAgent] = useState<Agent | null>(null);
  const [historyJobs, setHistoryJobs] = useState<OSUpdateJob[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);
  const logEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    logEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [activeJob?.lines.length]);

  // Suivi du retour en ligne après un redémarrage
  useEffect(() => {
    if (!rebootingAgent) return;
    const ag = agents.find((a) => a.id === rebootingAgent.id);
    if (!ag) return;
    if (ag.status === 'offline' && !rebootingAgent.sawOffline) {
      setRebootingAgent({ ...rebootingAgent, sawOffline: true });
    }
  }, [agents, rebootingAgent]);

  const installCmd = `curl -fsSL ${window.location.origin}/install-updater.sh | sudo sh`;

  const triggerAction = async (ag: Agent, action: 'os_check' | 'os_upgrade' | 'os_reboot') => {
    setErrorMsg('');
    setBusyAgent(ag.id);
    try {
      const res =
        action === 'os_check'
          ? await api.osCheck(ag.id)
          : action === 'os_upgrade'
            ? await api.osUpgrade(ag.id)
            : await api.osReboot(ag.id);

      if (action === 'os_reboot') {
        setRebootConfirm(null);
        setRebootingAgent({ id: ag.id, name: ag.name, sawOffline: false });
      }
      onStartJob({
        jobId: res.job.id,
        agentId: ag.id,
        agentName: ag.name,
        action,
        status: 'running',
        lines: [],
        startedAt: Date.now(),
      });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Erreur lors du lancement');
    } finally {
      setBusyAgent(null);
    }
  };

  const checkAll = async () => {
    setErrorMsg('');
    const eligible = agents.filter(
      (a) => a.status === 'online' && a.capabilities?.includes('os_upgrade'),
    );
    for (const ag of eligible) {
      try {
        await api.osCheck(ag.id);
      } catch {
        // continue with next
      }
    }
  };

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
  const activeUpdaters = agents.filter((a) => a.capabilities?.includes('os_upgrade')).length;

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

        {activeUpdaters > 0 && (
          <Button variant="default" size="sm" onClick={checkAll}>
            <RefreshCw className="h-4 w-4" />
            Tout vérifier
          </Button>
        )}
      </div>

      {errorMsg && (
        <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-400 flex items-center justify-between gap-2">
          <span>{errorMsg}</span>
          <button type="button" onClick={() => setErrorMsg('')} className="hover:text-red-300">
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
            <Button variant="ghost" size="sm" onClick={() => setRebootingAgent(null)}>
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
            const isJobRunning = activeJob?.agentId === ag.id && activeJob.status === 'running';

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
                    </div>
                    <p className="text-xs text-zinc-500 truncate">
                      {ag.hostname} · {ag.os || 'Linux'} ({ag.arch}) · Noyau {ag.kernel || '—'}
                    </p>
                  </div>

                  {/* Actions */}
                  <div className="flex items-center gap-2 flex-wrap">
                    {canUpgrade ? (
                      <>
                        <Button
                          variant="default"
                          size="sm"
                          disabled={!online || isJobRunning || busyAgent === ag.id}
                          onClick={() => triggerAction(ag, 'os_check')}
                        >
                          <RefreshCw className={`h-3.5 w-3.5 ${isJobRunning && activeJob?.action === 'os_check' ? 'animate-spin' : ''}`} />
                          Vérifier
                        </Button>
                        <Button
                          variant="primary"
                          size="sm"
                          disabled={!online || isJobRunning || busyAgent === ag.id || (upd ? upd.available === 0 : false)}
                          onClick={() => triggerAction(ag, 'os_upgrade')}
                        >
                          <Download className="h-3.5 w-3.5" />
                          Mettre à jour
                        </Button>
                        <Button
                          variant={upd?.reboot_required ? 'danger' : 'ghost'}
                          size="sm"
                          disabled={!online || isJobRunning || busyAgent === ag.id}
                          onClick={() => setRebootConfirm(ag)}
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
                      <Button variant="danger" size="sm" onClick={() => setRebootConfirm(ag)}>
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

      {/* Modale d'exécution en direct (console APT + proposition de reboot) */}
      {activeJob && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
          <Card className="w-full max-w-2xl max-h-[85vh] flex flex-col overflow-hidden shadow-2xl">
            <div className="flex items-center justify-between px-5 py-3.5 border-b border-zinc-200 dark:border-zinc-800">
              <div className="flex items-center gap-2.5 min-w-0">
                {activeJob.status === 'running' ? (
                  <RefreshCw className="h-4 w-4 text-violet-500 animate-spin shrink-0" />
                ) : activeJob.status === 'ok' ? (
                  <CheckCircle2 className="h-4 w-4 text-emerald-500 shrink-0" />
                ) : (
                  <AlertTriangle className="h-4 w-4 text-red-500 shrink-0" />
                )}
                <div className="min-w-0">
                  <h3 className="text-sm font-semibold truncate">
                    {activeJob.action === 'os_check'
                      ? 'Vérification des mises à jour'
                      : activeJob.action === 'os_upgrade'
                        ? 'Mise à jour du système'
                        : 'Redémarrage du serveur'}{' '}
                    · {activeJob.agentName}
                  </h3>
                </div>
              </div>
              <button
                type="button"
                onClick={onCloseJob}
                className="p-1 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto bg-zinc-950 text-zinc-200 font-mono text-[11.5px] leading-relaxed p-4 space-y-0.5 min-h-[220px]">
              {activeJob.lines.length === 0 ? (
                <div className="text-zinc-500">Connexion à moenito-updater…</div>
              ) : (
                activeJob.lines.map((line, i) => (
                  <div key={i} className="whitespace-pre-wrap break-words">
                    {line}
                  </div>
                ))
              )}
              <div ref={logEndRef} />
            </div>

            {activeJob.status === 'error' && activeJob.error && (
              <div className="px-5 py-3 bg-red-500/10 border-t border-red-500/30 text-xs text-red-400">
                Erreur : {activeJob.error}
              </div>
            )}

            {/* Proposition immédiate de reboot si requis après upgrade */}
            {activeJob.status === 'ok' && activeJob.osUpdates?.reboot_required && activeJob.action !== 'os_reboot' && (
              <div className="px-5 py-3.5 bg-amber-500/10 border-t border-amber-500/30 flex flex-wrap items-center justify-between gap-3">
                <div className="text-xs">
                  <div className="font-semibold text-amber-600 dark:text-amber-300">
                    Un redémarrage est nécessaire pour activer le nouveau noyau / les bibliothèques
                  </div>
                  {activeJob.osUpdates.reboot_packages && activeJob.osUpdates.reboot_packages.length > 0 && (
                    <div className="text-zinc-500 font-mono mt-0.5">
                      {activeJob.osUpdates.reboot_packages.join(', ')}
                    </div>
                  )}
                </div>
                <Button
                  variant="danger"
                  size="sm"
                  onClick={() => {
                    const ag = agents.find((a) => a.id === activeJob.agentId);
                    if (ag) {
                      onCloseJob();
                      setRebootConfirm(ag);
                    }
                  }}
                >
                  <Power className="h-3.5 w-3.5" />
                  Redémarrer maintenant
                </Button>
              </div>
            )}

            <div className="px-5 py-3 border-t border-zinc-200 dark:border-zinc-800 flex justify-end">
              <Button variant="default" size="sm" onClick={onCloseJob}>
                Fermer
              </Button>
            </div>
          </Card>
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

      {/* Confirmation de redémarrage */}
      {rebootConfirm && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
          <Card className="w-full max-w-md p-5 space-y-4 shadow-2xl">
            <div className="flex items-center gap-2.5 text-amber-500">
              <Power className="h-5 w-5" />
              <h3 className="text-sm font-semibold text-zinc-900 dark:text-zinc-100">
                Redémarrer « {rebootConfirm.name} » ?
              </h3>
            </div>
            <p className="text-xs text-zinc-500 leading-relaxed">
              Le serveur <strong className="text-zinc-900 dark:text-zinc-100">{rebootConfirm.hostname}</strong> va redémarrer immédiatement.
              Tous les services et conteneurs hébergés dessus seront momentanément interrompus (environ 30 à 90 secondes).
              Si MoeNito Hub tourne sur cette machine, l&apos;interface se reconnectera automatiquement.
            </p>
            <div className="flex justify-end gap-2">
              <Button variant="default" size="sm" onClick={() => setRebootConfirm(null)}>
                Annuler
              </Button>
              <Button
                variant="danger"
                size="sm"
                disabled={busyAgent === rebootConfirm.id}
                onClick={() => triggerAction(rebootConfirm, 'os_reboot')}
              >
                <Power className="h-3.5 w-3.5" />
                Confirmer le redémarrage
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
                        <pre className="mt-2 max-h-48 overflow-y-auto rounded-lg bg-zinc-950 p-2.5 font-mono text-[11px] text-zinc-300 whitespace-pre-wrap">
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
