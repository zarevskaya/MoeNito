import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import {
  api,
  type Agent,
  type AuthStatus,
  type Fail2banConfigParams,
  type SecurityModulesConfig,
  type UIAccentColor,
  type UIDensity,
  type UIPreferences,
  type UIThemeMode,
  type UIThemePreset,
} from './lib/api';
import { setFormatPrefs } from './lib/format';
import { useLiveStream, type LiveMetricsEvent, type OSJobLogEvent, type OSJobResultEvent } from './lib/sse';
import { AppShell, type NavKey } from './components/layout/AppShell';
import { OSJobModal, RebootConfirmModal, type ActiveOSJobState } from './components/OSJobModal';
import { AuthPage } from './pages/AuthPage';
import { DashboardPage } from './pages/DashboardPage';

const ServerDetailPage = lazy(() => import('./pages/ServerDetailPage').then((m) => ({ default: m.ServerDetailPage })));
const UpdatesPage = lazy(() => import('./pages/UpdatesPage').then((m) => ({ default: m.UpdatesPage })));
const NodesPage = lazy(() => import('./pages/NodesPage').then((m) => ({ default: m.NodesPage })));
const LogsPage = lazy(() => import('./pages/LogsPage').then((m) => ({ default: m.LogsPage })));
const AlertsPage = lazy(() => import('./pages/AlertsPage').then((m) => ({ default: m.AlertsPage })));
const ProbesPage = lazy(() => import('./pages/ProbesPage').then((m) => ({ default: m.ProbesPage })));
const SettingsPage = lazy(() => import('./pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));
const StatusPage = lazy(() => import('./pages/StatusPage').then((m) => ({ default: m.StatusPage })));

export function App() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [nav, setNav] = useState<NavKey>('dashboard');
  const [selectedAgentId, setSelectedAgentId] = useState<string | null>(null);
  const [logsAgentId, setLogsAgentId] = useState<string | null>(null);
  const [alertsTarget, setAlertsTarget] = useState<string | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [firingCount, setFiringCount] = useState(0);
  const [activeChannelsCount, setActiveChannelsCount] = useState(0);
  const [jobsByAgent, setJobsByAgent] = useState<Record<string, ActiveOSJobState>>({});
  const [modalJobAgentId, setModalJobAgentId] = useState<string | null>(null);
  const [osError, setOSError] = useState('');
  const [rebootConfirm, setRebootConfirm] = useState<Agent | null>(null);
  const [rebootBusy, setRebootBusy] = useState(false);
  const [rebootingAgent, setRebootingAgent] = useState<{ id: string; name: string; sawOffline: boolean } | null>(null);
  const [securityConfig, setSecurityConfig] = useState<SecurityModulesConfig>({
    security_enabled: true,
    security_fail2ban: true,
    security_firewall: true,
    security_ports: true,
    insights_enabled: true,
    insights_temps: true,
    insights_processes: true,
    insights_services: true,
  });
  const [uiPrefs, setUIPrefs] = useState<UIPreferences>(() => {
    try {
      const saved = localStorage.getItem('moenito.ui');
      if (saved) {
        return {
          instance_name: 'MoeNito',
          ui_theme: 'dark',
          ui_bg: 'graphite',
          ui_accent: 'auto',
          ui_density: 'comfort',
          ui_net_unit: 'bytes',
          ui_temp_unit: 'c',
          ...JSON.parse(saved),
        };
      }
    } catch {
      // ignore
    }
    const oldTheme = localStorage.getItem('moenito.theme');
    return {
      instance_name: 'MoeNito',
      ui_theme: oldTheme === 'light' ? 'light' : 'dark',
      ui_bg: 'graphite',
      ui_accent: 'auto',
      ui_density: 'comfort',
      ui_net_unit: 'bytes',
      ui_temp_unit: 'c',
    };
  });

  const [systemDark, setSystemDark] = useState(() =>
    typeof window !== 'undefined' && window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)').matches : true,
  );

  useEffect(() => {
    if (!window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  const dark = uiPrefs.ui_theme === 'system' ? systemDark : uiPrefs.ui_theme === 'dark';

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    document.documentElement.setAttribute('data-mode', dark ? 'dark' : 'light');
    document.documentElement.dataset.bg = uiPrefs.ui_bg || 'graphite';
    document.documentElement.dataset.accent = uiPrefs.ui_accent || 'auto';
    document.documentElement.dataset.density = uiPrefs.ui_density;
    document.title = uiPrefs.instance_name.trim() || 'MoeNito';
    const themeMeta = document.querySelector('meta[name="theme-color"]');
    if (themeMeta) {
      const bg = getComputedStyle(document.documentElement).getPropertyValue('--mo-bg').trim();
      themeMeta.setAttribute('content', bg || (dark ? '#09090b' : '#fafafa'));
    }
    setFormatPrefs({ netUnit: uiPrefs.ui_net_unit, tempUnit: uiPrefs.ui_temp_unit });
    localStorage.setItem('moenito.ui', JSON.stringify(uiPrefs));
    localStorage.setItem('moenito.theme', dark ? 'dark' : 'light');
  }, [dark, uiPrefs]);

  const toggleDarkQuick = useCallback(() => {
    const nextTheme: UIThemeMode = dark ? 'light' : 'dark';
    setUIPrefs((prev) => ({ ...prev, ui_theme: nextTheme }));
    void api.updateSettings({ ui_theme: nextTheme }).catch(() => {});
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

  const clearSessionState = useCallback(() => {
    setSelectedAgentId(null);
    setAgents([]);
    setJobsByAgent({});
    setFiringCount(0);
    setActiveChannelsCount(0);
    setModalJobAgentId(null);
    setRebootingAgent(null);
    setRebootConfirm(null);
  }, []);

  useEffect(() => {
    const onUnauthorized = () => {
      clearSessionState();
      setAuth((prev) => ({
        needs_setup: prev?.needs_setup ?? false,
        authenticated: false,
        version: prev?.version ?? 'dev',
      }));
    };
    window.addEventListener('moenito:unauthorized', onUnauthorized);
    return () => window.removeEventListener('moenito:unauthorized', onUnauthorized);
  }, [clearSessionState]);

  const loadAuth = useCallback(async () => {
    try {
      const st = await api.authStatus();
      setAuth(st);
    } catch {
      setAuth({ needs_setup: false, authenticated: false, version: 'dev' });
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

  const loadSettings = useCallback(async () => {
    try {
      const res = await api.getSettings();
      const s = res.settings || {};
      const asBool = (k: string) => (typeof s[k] === 'boolean' ? (s[k] as boolean) : true);
      setActiveChannelsCount((res.channels || []).filter((c) => c.enabled).length);
      setSecurityConfig({
        security_enabled: asBool('security_enabled'),
        security_fail2ban: asBool('security_fail2ban'),
        security_firewall: asBool('security_firewall'),
        security_ports: asBool('security_ports'),
        insights_enabled: asBool('insights_enabled'),
        insights_temps: asBool('insights_temps'),
        insights_processes: asBool('insights_processes'),
        insights_services: asBool('insights_services'),
      });
      const validBgs: UIThemePreset[] = ['graphite', 'noir', 'nuit', 'moka', 'catppuccin', 'gruvbox', 'nord', 'tokyo', 'dracula', 'rose-pine', 'forest'];
      const validAccents: UIAccentColor[] = ['auto', 'violet', 'blue', 'emerald', 'amber', 'coral', 'rose', 'mono'];
      setUIPrefs((prev) => ({
        instance_name: typeof s.instance_name === 'string' && s.instance_name.trim() ? s.instance_name : prev.instance_name,
        ui_theme: s.ui_theme === 'dark' || s.ui_theme === 'light' || s.ui_theme === 'system' ? (s.ui_theme as UIThemeMode) : prev.ui_theme,
        ui_bg: validBgs.includes(s.ui_bg as UIThemePreset) ? (s.ui_bg as UIThemePreset) : prev.ui_bg,
        ui_accent: validAccents.includes(s.ui_accent as UIAccentColor) ? (s.ui_accent as UIAccentColor) : prev.ui_accent,
        ui_density: s.ui_density === 'comfort' || s.ui_density === 'compact' ? (s.ui_density as UIDensity) : prev.ui_density,
        ui_net_unit: s.ui_net_unit === 'bytes' || s.ui_net_unit === 'bits' ? s.ui_net_unit : prev.ui_net_unit,
        ui_temp_unit: s.ui_temp_unit === 'c' || s.ui_temp_unit === 'f' ? s.ui_temp_unit : prev.ui_temp_unit,
      }));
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
    loadSettings();
  }, [auth?.authenticated, loadAgents, loadFiring, loadSettings]);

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

  const onOSJobLog = useCallback((events: OSJobLogEvent[]) => {
    if (events.length === 0) return;
    const MAX_LOG_LINES = 5000;
    setJobsByAgent((prev) => {
      const grouped = new Map<string, string[]>();
      for (const ev of events) {
        const cur = prev[ev.agent_id];
        if (!cur || cur.jobId !== ev.job_id) continue;
        let arr = grouped.get(ev.agent_id);
        if (!arr) {
          arr = [];
          grouped.set(ev.agent_id, arr);
        }
        arr.push(ev.line);
      }
      if (grouped.size === 0) return prev;
      const next = { ...prev };
      for (const [agentId, added] of grouped) {
        const cur = next[agentId];
        const combined = cur.lines.concat(added);
        next[agentId] = {
          ...cur,
          lines: combined.length > MAX_LOG_LINES ? combined.slice(-MAX_LOG_LINES) : combined,
        };
      }
      return next;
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
    if (ev.os_updates || ev.security) {
      setAgents((prev) =>
        prev.map((a) =>
          a.id === ev.agent_id
            ? {
                ...a,
                extensions: {
                  ...(a.extensions || {}),
                  ...(ev.os_updates ? { os_updates: ev.os_updates } : {}),
                  ...(ev.security ? { security: ev.security } : {}),
                },
              }
            : a,
        ),
      );
    }
  }, []);

  const onReconnect = useCallback(() => {
    void loadAgents();
    void loadFiring();
  }, [loadAgents, loadFiring]);

  useLiveStream(!!auth?.authenticated, onMetrics, onStatus, onOSJobLog, onOSJobResult, onReconnect);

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

  const configureFail2ban = useCallback(async (ag: Agent, params: Fail2banConfigParams) => {
    setOSError('');
    try {
      const res = await api.configureFail2ban(ag.id, params);
      setJobsByAgent((prev) => ({
        ...prev,
        [ag.id]: {
          jobId: res.job.id,
          agentId: ag.id,
          agentName: ag.name,
          action: 'fail2ban_configure',
          status: 'running',
          lines: [],
          startedAt: Date.now(),
        },
      }));
      setModalJobAgentId(ag.id);
      return { ok: true };
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'erreur';
      setOSError(`${ag.name} : ${msg}`);
      return { ok: false, error: msg };
    }
  }, []);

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
    setOSError('');
    await Promise.all(eligible.map((ag) => startOSAction(ag, 'os_upgrade', false)));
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

  if (typeof window !== 'undefined' && window.location.pathname === '/status') {
    return (
      <Suspense fallback={<div className="min-h-screen flex items-center justify-center text-sm text-zinc-500">Chargement…</div>}>
        <StatusPage />
      </Suspense>
    );
  }

  if (!auth) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-zinc-50 dark:bg-zinc-950 text-zinc-500 dark:text-zinc-400 text-sm">
        Chargement de MoeNito…
      </div>
    );
  }

  if (auth.needs_setup || !auth.authenticated) {
    return (
      <AuthPage
        needsSetup={auth.needs_setup}
        setupCodeRequired={Boolean(auth.setup_code_required)}
        oidcEnabled={Boolean(auth.oidc_enabled)}
        oidcProviderName={auth.oidc_provider_name || 'SSO'}
        onSuccess={loadAuth}
      />
    );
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
      onToggleTheme={toggleDarkQuick}
      onLogout={async () => {
        try {
          await api.logout();
        } catch {
          // ignore network error on logout
        } finally {
          clearSessionState();
          loadAuth();
        }
      }}
      version={auth.version || 'dev'}
      instanceName={uiPrefs.instance_name}
      firingCount={firingCount}
      updatesCount={updatesCount}
    >
      <Suspense fallback={<div className="py-16 text-center text-xs text-zinc-500">Chargement…</div>}>
        {selectedAgent ? (
          <ServerDetailPage
            agent={selectedAgent}
            hubVersion={auth.version}
            securityConfig={securityConfig}
            onBack={() => setSelectedAgentId(null)}
            onAgentUpdated={() => void loadAgents()}
            onOpenUpdates={() => {
              setSelectedAgentId(null);
              setNav('updates');
            }}
            onOpenLogs={() => {
              setLogsAgentId(selectedAgent.id);
              setSelectedAgentId(null);
              setNav('logs');
            }}
            onOpenAlerts={() => {
              setAlertsTarget(selectedAgent.id);
              setSelectedAgentId(null);
              setNav('alerts');
            }}
            onConfigureFail2ban={configureFail2ban}
          />
        ) : nav === 'dashboard' ? (
          <DashboardPage
            agents={agents}
            hubVersion={auth.version}
            jobsByAgent={jobsByAgent}
            securityConfig={securityConfig}
            firingCount={firingCount}
            activeChannelsCount={activeChannelsCount}
            onSelectAgent={(id) => setSelectedAgentId(id)}
            onAddNode={() => setNav('nodes')}
            onOpenUpdates={() => setNav('updates')}
            onOpenAlerts={() => setNav('alerts')}
            onOpenSettings={() => setNav('settings')}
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
          <NodesPage
            agents={agents}
            hubVersion={auth.version}
            onChanged={loadAgents}
            onSelectAgent={(id) => setSelectedAgentId(id)}
          />
        ) : nav === 'logs' ? (
          <LogsPage
            agents={agents}
            initialAgentId={logsAgentId}
            onSelectAgentForLogs={(id) => setLogsAgentId(id)}
          />
        ) : nav === 'alerts' ? (
          <AlertsPage agents={agents} initialTarget={alertsTarget} onRefresh={loadFiring} />
        ) : nav === 'probes' ? (
          <ProbesPage
            onOpenAlerts={() => {
              setAlertsTarget('probes:all');
              setNav('alerts');
            }}
          />
        ) : (
          <SettingsPage
            uiPrefs={uiPrefs}
            onUIPrefsChange={setUIPrefs}
            securityConfig={securityConfig}
            onSecurityConfigChange={setSecurityConfig}
            onConfigImported={() => {
              void loadAgents();
              void loadSettings();
              void loadFiring();
            }}
            version={auth.version || '1.2.0'}
          />
        )}
      </Suspense>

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
