import { useCallback, useEffect, useState } from 'react';
import { api, type Agent, type AuthStatus } from './lib/api';
import { useLiveStream, type LiveMetricsEvent, type OSJobLogEvent, type OSJobResultEvent } from './lib/sse';
import { AppShell, type NavKey } from './components/layout/AppShell';
import { OSJobModal, RebootConfirmModal, type ActiveOSJobState } from './components/OSJobModal';
import { AuthPage } from './pages/AuthPage';
import { DashboardPage } from './pages/DashboardPage';
import { ServerDetailPage } from './pages/ServerDetailPage';
import { UpdatesPage } from './pages/UpdatesPage';
import { NodesPage } from './pages/NodesPage';
import { AlertsPage } from './pages/AlertsPage';
import { SettingsPage } from './pages/SettingsPage';

export function App() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [nav, setNav] = useState<NavKey>('dashboard');
  const [selectedAgentId, setSelectedAgentId] = useState<string | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [firingCount, setFiringCount] = useState(0);
  const [jobsByAgent, setJobsByAgent] = useState<Record<string, ActiveOSJobState>>({});
  const [modalJobAgentId, setModalJobAgentId] = useState<string | null>(null);
  const [osError, setOSError] = useState('');
  const [rebootConfirm, setRebootConfirm] = useState<Agent | null>(null);
  const [rebootBusy, setRebootBusy] = useState(false);
  const [rebootingAgent, setRebootingAgent] = useState<{ id: string; name: string; sawOffline: boolean } | null>(null);
  const [dark, setDark] = useState(() => {
    const saved = localStorage.getItem('moenito.theme');
    return saved ? saved === 'dark' : true;
  });

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('moenito.theme', dark ? 'dark' : 'light');
  }, [dark]);

  // Suivi du retour en ligne après un redémarrage
  useEffect(() => {
    if (!rebootingAgent) return;
    const ag = agents.find((a) => a.id === rebootingAgent.id);
    if (!ag) return;
    if (ag.status === 'offline' && !rebootingAgent.sawOffline) {
      setRebootingAgent({ ...rebootingAgent, sawOffline: true });
    }
  }, [agents, rebootingAgent]);

  const loadAuth = useCallback(async () => {
    try {
      const st = await api.authStatus();
      setAuth(st);
    } catch {
      setAuth({ needs_setup: false, authenticated: false, version: '0.1.0' });
    }
  }, []);

  const loadAgents = useCallback(async () => {
    try {
      const res = await api.listAgents();
      setAgents(res.agents || []);
    } catch {
      // ignore
    }
  }, []);

  const loadFiring = useCallback(async () => {
    try {
      const res = await api.listAlertEvents();
      setFiringCount((res.events || []).filter((e) => e.state === 'firing').length);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    loadAuth();
  }, [loadAuth]);

  useEffect(() => {
    if (!auth?.authenticated) return;
    loadAgents();
    loadFiring();
  }, [auth?.authenticated, loadAgents, loadFiring]);

  const onMetrics = useCallback((ev: LiveMetricsEvent) => {
    setAgents((prev) =>
      prev.map((a) =>
        a.id === ev.agent_id
          ? {
              ...a,
              status: 'online',
              last_seen_at: ev.ts || a.last_seen_at,
              latest: ev.system ?? a.latest,
              extensions: ev.extensions ?? a.extensions,
            }
          : a,
      ),
    );
  }, []);

  const onStatus = useCallback((ev: { agent_id: string; status: 'online' | 'offline'; ts: number }) => {
    setAgents((prev) =>
      prev.map((a) => (a.id === ev.agent_id ? { ...a, status: ev.status, last_seen_at: ev.ts } : a)),
    );
  }, []);

  const onOSJobLog = useCallback((ev: OSJobLogEvent) => {
    setJobsByAgent((prev) => {
      const cur = prev[ev.agent_id];
      if (!cur || cur.jobId !== ev.job_id) return prev;
      return { ...prev, [ev.agent_id]: { ...cur, lines: [...cur.lines, ev.line] } };
    });
  }, []);

  const onOSJobResult = useCallback((ev: OSJobResultEvent) => {
    setJobsByAgent((prev) => {
      const cur = prev[ev.agent_id];
      if (!cur || cur.jobId !== ev.job_id) return prev;
      return {
        ...prev,
        [ev.agent_id]: {
          ...cur,
          status: ev.status,
          error: ev.error,
          osUpdates: ev.os_updates,
        },
      };
    });
    if (ev.os_updates) {
      setAgents((prev) =>
        prev.map((a) =>
          a.id === ev.agent_id
            ? { ...a, extensions: { ...(a.extensions || {}), os_updates: ev.os_updates } }
            : a,
        ),
      );
    }
  }, []);

  useLiveStream(!!auth?.authenticated, onMetrics, onStatus, onOSJobLog, onOSJobResult);

  // Secours polling 2.5s tant qu'un job OS tourne : garantit la fin même si une frame SSE est manquée
  useEffect(() => {
    const running = Object.values(jobsByAgent).filter((j) => j.status === 'running');
    if (running.length === 0) return;
    const id = setInterval(async () => {
      for (const rj of running) {
        try {
          const res = await api.listOSJobs(rj.agentId);
          const match = (res.jobs || []).find((j) => j.id === rj.jobId);
          if (match && match.status !== 'running') {
            const logLines = match.logs ? match.logs.split('\n').filter((l) => l.length > 0) : rj.lines;
            setJobsByAgent((prev) => {
              const cur = prev[rj.agentId];
              if (!cur || cur.jobId !== rj.jobId || cur.status !== 'running') return prev;
              return {
                ...prev,
                [rj.agentId]: {
                  ...cur,
                  status: match.status,
                  error: match.error || undefined,
                  lines: logLines.length > cur.lines.length ? logLines : cur.lines,
                },
              };
            });
            void loadAgents();
          }
        } catch {
          // ignore
        }
      }
    }, 2500);
    return () => clearInterval(id);
  }, [jobsByAgent, loadAgents]);

  const startOSAction = useCallback(
    async (ag: Agent, action: 'os_check' | 'os_upgrade' | 'os_reboot' | 'os_autoremove', openModal = true) => {
      setOSError('');
      try {
        const res =
          action === 'os_check'
            ? await api.osCheck(ag.id)
            : action === 'os_upgrade'
              ? await api.osUpgrade(ag.id)
              : action === 'os_autoremove'
                ? await api.osAutoremove(ag.id)
                : await api.osReboot(ag.id);

        setJobsByAgent((prev) => ({
          ...prev,
          [ag.id]: {
            jobId: res.job.id,
            agentId: ag.id,
            agentName: ag.name,
            action,
            status: 'running',
            lines: [],
            startedAt: Date.now(),
          },
        }));
        if (openModal) {
          setModalJobAgentId(ag.id);
        }
        return true;
      } catch (err) {
        setOSError(`${ag.name} : ${err instanceof Error ? err.message : 'erreur'}`);
        return false;
      }
    },
    [],
  );

  const checkAllOS = useCallback(async () => {
    setOSError('');
    const eligible = agents.filter(
      (a) => a.status === 'online' && a.capabilities?.includes('os_upgrade'),
    );
    if (eligible.length === 0) return;
    await Promise.all(eligible.map((ag) => startOSAction(ag, 'os_check', false)));
    if (eligible.length === 1) {
      setModalJobAgentId(eligible[0].id);
    }
  }, [agents, startOSAction]);

  const upgradeAllOS = useCallback(async () => {
    const eligible = agents.filter(
      (a) =>
        a.status === 'online' &&
        a.capabilities?.includes('os_upgrade') &&
        (a.extensions?.os_updates?.available || 0) > 0,
    );
    if (eligible.length === 0) return;
    const names = eligible.map((a) => a.name).join(', ');
    if (!window.confirm(`Lancer la mise à jour système sur ${eligible.length} serveur${eligible.length > 1 ? 's' : ''} (${names}) ?`)) {
      return;
    }
    setOSError('');
    await Promise.all(eligible.map((ag) => startOSAction(ag, 'os_upgrade', false)));
    setNav('updates');
    setSelectedAgentId(null);
    if (eligible.length === 1) {
      setModalJobAgentId(eligible[0].id);
    }
  }, [agents, startOSAction]);

  const confirmReboot = useCallback(async () => {
    if (!rebootConfirm) return;
    const ag = rebootConfirm;
    setRebootBusy(true);
    const ok = await startOSAction(ag, 'os_reboot', true);
    setRebootBusy(false);
    setRebootConfirm(null);
    if (ok) {
      setRebootingAgent({ id: ag.id, name: ag.name, sawOffline: false });
    }
  }, [rebootConfirm, startOSAction]);

  if (!auth) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-zinc-950 text-zinc-400 text-sm">
        Chargement de MoeNito…
      </div>
    );
  }

  if (auth.needs_setup || !auth.authenticated) {
    return <AuthPage needsSetup={auth.needs_setup} onSuccess={loadAuth} />;
  }

  const selectedAgent = selectedAgentId ? agents.find((a) => a.id === selectedAgentId) ?? null : null;
  const modalJob = modalJobAgentId ? jobsByAgent[modalJobAgentId] ?? null : null;
  const updatesCount = agents.filter(
    (a) => (a.extensions?.os_updates?.available || 0) > 0 || a.extensions?.os_updates?.reboot_required,
  ).length;

  return (
    <AppShell
      active={nav}
      onNav={(k) => {
        setNav(k);
        setSelectedAgentId(null);
      }}
      dark={dark}
      onToggleTheme={() => setDark((d) => !d)}
      onLogout={async () => {
        await api.logout();
        setSelectedAgentId(null);
        loadAuth();
      }}
      version={auth.version || '0.1.0'}
      firingCount={firingCount}
      updatesCount={updatesCount}
    >
      {selectedAgent ? (
        <ServerDetailPage
          agent={selectedAgent}
          onBack={() => setSelectedAgentId(null)}
          onOpenUpdates={() => {
            setSelectedAgentId(null);
            setNav('updates');
          }}
        />
      ) : nav === 'dashboard' ? (
        <DashboardPage
          agents={agents}
          jobsByAgent={jobsByAgent}
          onSelectAgent={(id) => setSelectedAgentId(id)}
          onAddNode={() => setNav('nodes')}
          onOpenUpdates={() => setNav('updates')}
          onCheckAll={() => void checkAllOS()}
          onUpgradeAll={() => void upgradeAllOS()}
          onStartAction={(ag, action, open) => void startOSAction(ag, action, open)}
          onRequestReboot={(ag) => setRebootConfirm(ag)}
          onOpenJobModal={(id) => setModalJobAgentId(id)}
        />
      ) : nav === 'updates' ? (
        <UpdatesPage
          agents={agents}
          jobsByAgent={jobsByAgent}
          errorMsg={osError}
          onClearError={() => setOSError('')}
          rebootingAgent={rebootingAgent}
          onClearRebooting={() => setRebootingAgent(null)}
          onStartAction={(ag, action, open) => void startOSAction(ag, action, open)}
          onCheckAll={() => void checkAllOS()}
          onUpgradeAll={() => void upgradeAllOS()}
          onRequestReboot={(ag) => setRebootConfirm(ag)}
          onOpenJobModal={(id) => setModalJobAgentId(id)}
        />
      ) : nav === 'nodes' ? (
        <NodesPage agents={agents} onChanged={loadAgents} />
      ) : nav === 'alerts' ? (
        <AlertsPage agents={agents} onRefresh={loadFiring} />
      ) : (
        <SettingsPage dark={dark} onToggleTheme={() => setDark((d) => !d)} />
      )}

      {modalJob && (
        <OSJobModal
          job={modalJob}
          onClose={() => setModalJobAgentId(null)}
          onRequestReboot={(agentId) => {
            const ag = agents.find((a) => a.id === agentId);
            setModalJobAgentId(null);
            if (ag) setRebootConfirm(ag);
          }}
        />
      )}

      {rebootConfirm && (
        <RebootConfirmModal
          agent={rebootConfirm}
          busy={rebootBusy}
          onCancel={() => setRebootConfirm(null)}
          onConfirm={() => void confirmReboot()}
        />
      )}
    </AppShell>
  );
}

export default App;
