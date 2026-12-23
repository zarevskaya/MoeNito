import { useCallback, useEffect, useState } from 'react';
import { api, type Agent, type AuthStatus } from './lib/api';
import { useLiveStream, type LiveMetricsEvent, type OSJobLogEvent, type OSJobResultEvent } from './lib/sse';
import { AppShell, type NavKey } from './components/layout/AppShell';
import { AuthPage } from './pages/AuthPage';
import { DashboardPage } from './pages/DashboardPage';
import { ServerDetailPage } from './pages/ServerDetailPage';
import { UpdatesPage, type ActiveOSJobState } from './pages/UpdatesPage';
import { NodesPage } from './pages/NodesPage';
import { AlertsPage } from './pages/AlertsPage';
import { SettingsPage } from './pages/SettingsPage';

export function App() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [nav, setNav] = useState<NavKey>('dashboard');
  const [selectedAgentId, setSelectedAgentId] = useState<string | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [firingCount, setFiringCount] = useState(0);
  const [activeOSJob, setActiveOSJob] = useState<ActiveOSJobState | null>(null);
  const [dark, setDark] = useState(() => {
    const saved = localStorage.getItem('moenito.theme');
    return saved ? saved === 'dark' : true;
  });

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('moenito.theme', dark ? 'dark' : 'light');
  }, [dark]);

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
              last_seen_at: ev.ts,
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
    setActiveOSJob((prev) =>
      prev && prev.jobId === ev.job_id ? { ...prev, lines: [...prev.lines, ev.line] } : prev,
    );
  }, []);

  const onOSJobResult = useCallback((ev: OSJobResultEvent) => {
    setActiveOSJob((prev) =>
      prev && prev.jobId === ev.job_id
        ? { ...prev, status: ev.status, error: ev.error, osUpdates: ev.os_updates }
        : prev,
    );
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
          onSelectAgent={(id) => setSelectedAgentId(id)}
          onAddNode={() => setNav('nodes')}
        />
      ) : nav === 'updates' ? (
        <UpdatesPage
          agents={agents}
          activeJob={activeOSJob}
          onStartJob={(j) => setActiveOSJob(j)}
          onCloseJob={() => setActiveOSJob(null)}
        />
      ) : nav === 'nodes' ? (
        <NodesPage agents={agents} onChanged={loadAgents} />
      ) : nav === 'alerts' ? (
        <AlertsPage agents={agents} onRefresh={loadFiring} />
      ) : (
        <SettingsPage dark={dark} onToggleTheme={() => setDark((d) => !d)} />
      )}
    </AppShell>
  );
}

export default App;
