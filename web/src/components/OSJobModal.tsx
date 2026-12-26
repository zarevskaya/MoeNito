import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { AlertTriangle, ArrowDown, CheckCircle2, Power, RefreshCw, X } from 'lucide-react';
import type { Agent, OSUpdatesInfo } from '../lib/api';
import { Button, Card } from './ui/Primitives';

// eslint-disable-next-line no-control-regex
const ANSI_ESCAPE_RE = /\x1b\[[0-9;?]*[ -/]*[@-~]/g;

function sanitizeLogLine(line: string): string {
  const cleaned = line.replace(ANSI_ESCAPE_RE, '');
  if (!cleaned.includes('\r')) return cleaned;
  const parts = cleaned.split('\r');
  for (let i = parts.length - 1; i >= 0; i--) {
    if (parts[i].length > 0) return parts[i];
  }
  return '';
}

export interface ActiveOSJobState {
  jobId: string;
  agentId: string;
  agentName: string;
  action: 'os_check' | 'os_upgrade' | 'os_reboot' | 'os_autoremove' | 'fail2ban_configure';
  status: 'running' | 'ok' | 'error';
  lines: string[];
  error?: string;
  osUpdates?: OSUpdatesInfo;
  startedAt: number;
}

export function OSJobModal({
  job,
  onClose,
  onRequestReboot,
}: {
  job: ActiveOSJobState;
  onClose: () => void;
  onRequestReboot: (agentId: string) => void;
}) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const stickToBottomRef = useRef(true);
  const [showScrollBottom, setShowScrollBottom] = useState(false);

  const logText = useMemo(
    () => job.lines.map(sanitizeLogLine).join('\n'),
    [job.lines],
  );

  // Réinitialise le suivi automatique quand on change de job
  useEffect(() => {
    stickToBottomRef.current = true;
    setShowScrollBottom(false);
  }, [job.jobId]);

  const handleScroll = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    const atBottom = distanceFromBottom <= 32;
    stickToBottomRef.current = atBottom;
    setShowScrollBottom(!atBottom);
  }, []);

  const scrollToBottom = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    stickToBottomRef.current = true;
    setShowScrollBottom(false);
    el.scrollTop = el.scrollHeight;
  }, []);

  useLayoutEffect(() => {
    if (!stickToBottomRef.current) return;
    const el = scrollRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
  }, [logText]);

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4">
      <Card className="w-full max-w-2xl h-[min(85vh,640px)] max-h-[85vh] flex flex-col overflow-hidden shadow-2xl">
        <div className="shrink-0 flex items-center justify-between px-5 py-3.5 border-b border-zinc-200 dark:border-zinc-800">
          <div className="flex items-center gap-2.5 min-w-0">
            {job.status === 'running' ? (
              <RefreshCw className="h-4 w-4 text-violet-500 animate-spin shrink-0" />
            ) : job.status === 'ok' ? (
              <CheckCircle2 className="h-4 w-4 text-emerald-500 shrink-0" />
            ) : (
              <AlertTriangle className="h-4 w-4 text-red-500 shrink-0" />
            )}
            <h3 className="text-sm font-semibold truncate">
              {job.action === 'os_check'
                ? 'Vérification des mises à jour'
                : job.action === 'os_upgrade'
                  ? 'Mise à jour du système'
                  : job.action === 'os_autoremove'
                    ? 'Nettoyage des paquets obsolètes'
                    : job.action === 'fail2ban_configure'
                      ? 'Configuration Fail2ban'
                      : 'Redémarrage du serveur'}{' '}
              · {job.agentName}
            </h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="relative flex-1 min-h-0 overflow-hidden bg-zinc-950">
          <div
            ref={scrollRef}
            onScroll={handleScroll}
            style={{ overflowAnchor: 'none' }}
            className="h-full w-full overflow-y-auto overflow-x-hidden overscroll-contain p-4 text-zinc-200 font-mono text-[11.5px] leading-relaxed"
          >
            {job.lines.length === 0 ? (
              <div className="text-zinc-500">Connexion à moenito-updater…</div>
            ) : (
              <pre className="m-0 font-mono whitespace-pre-wrap break-words [overflow-wrap:anywhere]">
                {logText}
              </pre>
            )}
          </div>
          {showScrollBottom && (
            <button
              type="button"
              onClick={scrollToBottom}
              className="absolute bottom-3 right-4 inline-flex items-center gap-1.5 rounded-full bg-zinc-800/95 hover:bg-zinc-700 text-zinc-100 border border-zinc-700 px-3 py-1.5 text-[11px] font-sans font-medium shadow-lg transition"
            >
              <ArrowDown className="h-3.5 w-3.5" />
              Suivre en direct
            </button>
          )}
        </div>

        {job.status === 'ok' && !job.osUpdates?.reboot_required && job.action !== 'os_reboot' && (
          <div className="shrink-0 px-5 py-3 bg-emerald-500/10 border-t border-emerald-500/30 text-xs text-emerald-600 dark:text-emerald-400 flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>
              {job.action === 'os_check'
                ? job.osUpdates && job.osUpdates.available > 0
                  ? `Vérification terminée : ${job.osUpdates.available} paquet${job.osUpdates.available > 1 ? 's' : ''} disponible${job.osUpdates.available > 1 ? 's' : ''}.`
                  : 'Vérification terminée : le système est à jour.'
                : job.action === 'os_autoremove'
                  ? 'Nettoyage (apt autoremove) terminé avec succès.'
                  : job.action === 'fail2ban_configure'
                    ? 'Configuration de Fail2ban appliquée avec succès.'
                    : 'Mise à jour système terminée avec succès.'}
            </span>
          </div>
        )}

        {job.status === 'error' && job.error && (
          <div className="shrink-0 px-5 py-3 bg-red-500/10 border-t border-red-500/30 text-xs text-red-600 dark:text-red-400">
            Erreur : {job.error}
          </div>
        )}

        {job.status === 'ok' && job.osUpdates?.reboot_required && job.action !== 'os_reboot' && (
          <div className="shrink-0 px-5 py-3.5 bg-amber-500/10 border-t border-amber-500/30 flex flex-wrap items-center justify-between gap-3">
            <div className="text-xs">
              <div className="font-semibold text-amber-600 dark:text-amber-300">
                Un redémarrage est nécessaire pour activer le nouveau noyau / les bibliothèques
              </div>
              {job.osUpdates.reboot_packages && job.osUpdates.reboot_packages.length > 0 && (
                <div className="text-zinc-500 font-mono mt-0.5">
                  {job.osUpdates.reboot_packages.join(', ')}
                </div>
              )}
            </div>
            <Button variant="danger" size="sm" onClick={() => onRequestReboot(job.agentId)}>
              <Power className="h-3.5 w-3.5" />
              Redémarrer maintenant
            </Button>
          </div>
        )}

        <div className="shrink-0 px-5 py-3 border-t border-zinc-200 dark:border-zinc-800 flex items-center justify-between gap-2">
          <span className="text-[11px] text-zinc-500 tabular-nums">
            {job.lines.length > 0 ? `${job.lines.length} ligne${job.lines.length > 1 ? 's' : ''}` : ''}
          </span>
          <Button variant="default" size="sm" onClick={onClose}>
            Fermer
          </Button>
        </div>
      </Card>
    </div>
  );
}

export function RebootConfirmModal({
  agent,
  busy,
  onCancel,
  onConfirm,
}: {
  agent: Agent;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <Card className="w-full max-w-md p-5 space-y-4 shadow-2xl">
        <div className="flex items-center gap-2.5 text-amber-500">
          <Power className="h-5 w-5" />
          <h3 className="text-sm font-semibold text-zinc-900 dark:text-zinc-100">
            Redémarrer « {agent.name} » ?
          </h3>
        </div>
        <p className="text-xs text-zinc-500 leading-relaxed">
          Le serveur <strong className="text-zinc-900 dark:text-zinc-100">{agent.hostname}</strong> va redémarrer immédiatement.
          Tous les services et conteneurs hébergés dessus seront momentanément interrompus (environ 30 à 90 secondes).
          Si MoeNito Hub tourne sur cette machine, l&apos;interface se reconnectera automatiquement.
        </p>
        <div className="flex justify-end gap-2">
          <Button variant="default" size="sm" onClick={onCancel}>
            Annuler
          </Button>
          <Button variant="danger" size="sm" disabled={busy} onClick={onConfirm}>
            <Power className="h-3.5 w-3.5" />
            Confirmer le redémarrage
          </Button>
        </div>
      </Card>
    </div>
  );
}
