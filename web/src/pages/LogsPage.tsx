import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertOctagon,
  AlertTriangle,
  ArrowDown,
  Check,
  Copy,
  Cpu,
  Download,
  FileText,
  Info,
  Package,
  Pause,
  Play,
  RefreshCw,
  ScrollText,
  Search,
  Server,
  ServerCog,
  Shield,
  Terminal,
  Wifi,
  WrapText,
  X,
} from 'lucide-react';
import {
  api,
  type Agent,
  type LogCategory,
  type LogEntry,
  type LogLevel,
  type LogSource,
} from '../lib/api';
import { fmtAgo, fmtBytes } from '../lib/format';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

const CATEGORY_META: Record<
  LogCategory,
  { label: string; icon: React.ComponentType<{ className?: string }>; order: number }
> = {
  overview: { label: 'Vue rapide', icon: AlertOctagon, order: 0 },
  system: { label: 'Système & Noyau', icon: Cpu, order: 1 },
  security: { label: 'Sécurité & Accès', icon: Shield, order: 2 },
  packages: { label: 'Paquets & OS', icon: Package, order: 3 },
  services: { label: 'Services & Web', icon: ServerCog, order: 4 },
};

const LEVEL_STYLES: Record<
  LogLevel,
  { label: string; badge: string; row: string }
> = {
  crit: {
    label: 'CRIT',
    badge: 'bg-red-600/15 text-red-700 dark:text-red-300 border-red-500/35 font-semibold',
    row: 'bg-red-500/[0.06] dark:bg-red-500/[0.09]',
  },
  err: {
    label: 'ERR',
    badge: 'bg-red-500/12 text-red-600 dark:text-red-400 border-red-500/30 font-semibold',
    row: 'bg-red-500/[0.035] dark:bg-red-500/[0.055]',
  },
  warn: {
    label: 'WARN',
    badge: 'bg-amber-500/15 text-amber-700 dark:text-amber-300 border-amber-500/30 font-medium',
    row: 'bg-amber-500/[0.03] dark:bg-amber-500/[0.045]',
  },
  info: {
    label: 'INFO',
    badge: 'bg-sky-500/10 text-sky-700 dark:text-sky-300 border-sky-500/25',
    row: '',
  },
  debug: {
    label: 'DBG',
    badge: 'bg-zinc-500/10 text-zinc-600 dark:text-zinc-400 border-zinc-500/20',
    row: '',
  },
};

function highlightMatch(text: string, query: string): React.ReactNode {
  const q = query.trim();
  if (!q) return text;
  const escaped = q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const parts = text.split(new RegExp(`(${escaped})`, 'gi'));
  if (parts.length === 1) return text;
  const lower = q.toLowerCase();
  return parts.map((part, idx) =>
    part.toLowerCase() === lower ? (
      <mark
        key={idx}
        className="rounded px-0.5 bg-amber-300/60 dark:bg-amber-500/35 text-zinc-950 dark:text-amber-100"
      >
        {part}
      </mark>
    ) : (
      <React.Fragment key={idx}>{part}</React.Fragment>
    ),
  );
}

export function LogsPage({
  agents,
  initialAgentId,
  onSelectAgentForLogs,
}: {
  agents: Agent[];
  initialAgentId?: string | null;
  onSelectAgentForLogs?: (id: string) => void;
}) {
  const sortedAgents = useMemo(() => {
    return [...agents].sort((a, b) => {
      if (a.status === 'online' && b.status !== 'online') return -1;
      if (a.status !== 'online' && b.status === 'online') return 1;
      return a.name.localeCompare(b.name, 'fr');
    });
  }, [agents]);

  const [selectedAgentId, setSelectedAgentId] = useState<string>(() => {
    if (initialAgentId && agents.some((a) => a.id === initialAgentId)) return initialAgentId;
    return sortedAgents[0]?.id ?? '';
  });

  useEffect(() => {
    if (initialAgentId && agents.some((a) => a.id === initialAgentId)) {
      setSelectedAgentId(initialAgentId);
    }
  }, [initialAgentId, agents]);

  useEffect(() => {
    if (!selectedAgentId && sortedAgents.length > 0) {
      setSelectedAgentId(sortedAgents[0].id);
    } else if (selectedAgentId && !agents.some((a) => a.id === selectedAgentId) && sortedAgents.length > 0) {
      setSelectedAgentId(sortedAgents[0].id);
    }
  }, [selectedAgentId, sortedAgents, agents]);

  const selectedAgent = useMemo(
    () => agents.find((a) => a.id === selectedAgentId) ?? null,
    [agents, selectedAgentId],
  );

  const [sources, setSources] = useState<LogSource[]>([]);
  const [journalEnabled, setJournalEnabled] = useState<boolean>(false);
  const [sourcesLoading, setSourcesLoading] = useState(false);
  const [sourcesError, setSourcesError] = useState('');
  const [selectedSourceId, setSelectedSourceId] = useState<string>('');

  const [entries, setEntries] = useState<LogEntry[]>([]);
  const [totalMatched, setTotalMatched] = useState(0);
  const [truncated, setTruncated] = useState(false);
  const [collectedAt, setCollectedAt] = useState<number>(0);
  const [logsLoading, setLogsLoading] = useState(false);
  const [logsError, setLogsError] = useState('');

  const [levelFilter, setLevelFilter] = useState<'all' | 'error' | 'warn' | 'info'>('all');
  const [serviceFilter, setServiceFilter] = useState<string>('');
  const [searchInput, setSearchInput] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [lineCount, setLineCount] = useState<number>(300);
  const [live, setLive] = useState<boolean>(false);
  const [livePausedByScroll, setLivePausedByScroll] = useState<boolean>(false);
  const [wrap, setWrap] = useState<boolean>(true);
  const [copied, setCopied] = useState<boolean>(false);
  const [expandedIdx, setExpandedIdx] = useState<number | null>(null);

  const viewerRef = useRef<HTMLDivElement | null>(null);
  const stickBottomRef = useRef<boolean>(true);

  useEffect(() => {
    const id = setTimeout(() => setDebouncedQuery(searchInput.trim()), 350);
    return () => clearTimeout(id);
  }, [searchInput]);

  const handleSelectAgent = (id: string) => {
    setSelectedAgentId(id);
    setSelectedSourceId('');
    setEntries([]);
    setServiceFilter('');
    setExpandedIdx(null);
    setLive(false);
    setLivePausedByScroll(false);
    onSelectAgentForLogs?.(id);
  };

  // Chargement des sources disponibles pour le serveur sélectionné (y compris historique Hub si hors ligne)
  const loadSources = useCallback(async () => {
    if (!selectedAgent) {
      setSources([]);
      setSourcesError('');
      setSourcesLoading(false);
      return;
    }
    setSourcesLoading(true);
    setSourcesError('');
    try {
      const res = await api.listLogSources(selectedAgent.id);
      const list = res.sources || [];
      setSources(list);
      setJournalEnabled(Boolean(res.journal_enabled));
      setSelectedSourceId((prev) => {
        if (prev && list.some((s) => s.id === prev)) return prev;
        return list[0]?.id ?? '';
      });
    } catch (err) {
      setSources([]);
      setSourcesError(err instanceof Error ? err.message : 'Impossible de lister les logs');
    } finally {
      setSourcesLoading(false);
    }
  }, [selectedAgent]);

  useEffect(() => {
    void loadSources();
  }, [loadSources]);

  const isHubSource = selectedSourceId.startsWith('hub:');

  const loadLogs = useCallback(
    async (silent = false) => {
      if (!selectedAgent || !selectedSourceId) {
        return;
      }
      if (!isHubSource && selectedAgent.status !== 'online') {
        return;
      }
      if (!silent) setLogsLoading(true);
      setLogsError('');
      try {
        const res = await api.readLogs(selectedAgent.id, {
          source: selectedSourceId,
          lines: lineCount,
          level: levelFilter === 'all' ? '' : levelFilter,
          q: debouncedQuery,
        });
        setEntries(res.entries || []);
        setTotalMatched(res.total_matched || 0);
        setTruncated(Boolean(res.truncated));
        setCollectedAt(res.collected_at || Math.floor(Date.now() / 1000));
      } catch (err) {
        setLogsError(err instanceof Error ? err.message : 'Erreur de lecture des logs');
      } finally {
        if (!silent) setLogsLoading(false);
      }
    },
    [selectedAgent, selectedSourceId, isHubSource, lineCount, levelFilter, debouncedQuery],
  );

  useEffect(() => {
    setExpandedIdx(null);
    void loadLogs(false);
  }, [loadLogs]);

  // Mode Live (auto-refresh toutes les 3 secondes, Option A)
  useEffect(() => {
    if (!live || livePausedByScroll || !selectedAgent || !selectedSourceId) {
      return;
    }
    if (!isHubSource && selectedAgent.status !== 'online') {
      return;
    }
    const id = setInterval(() => {
      void loadLogs(true);
    }, 3000);
    return () => clearInterval(id);
  }, [live, livePausedByScroll, selectedAgent, selectedSourceId, isHubSource, loadLogs]);

  // Auto-scroll vers le bas à l'arrivée de nouvelles entrées si l'utilisateur est en bas
  useEffect(() => {
    const el = viewerRef.current;
    if (!el || !stickBottomRef.current) return;
    el.scrollTop = el.scrollHeight;
  }, [entries]);

  const handleViewerScroll = () => {
    const el = viewerRef.current;
    if (!el) return;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
    stickBottomRef.current = atBottom;
    if (live) {
      if (!atBottom && !livePausedByScroll) {
        setLivePausedByScroll(true);
      } else if (atBottom && livePausedByScroll) {
        setLivePausedByScroll(false);
      }
    }
  };

  const scrollToBottom = () => {
    const el = viewerRef.current;
    if (!el) return;
    stickBottomRef.current = true;
    el.scrollTop = el.scrollHeight;
    setLivePausedByScroll(false);
  };

  // Groupement des sources par catégorie
  const groupedSources = useMemo(() => {
    const map = new Map<LogCategory, LogSource[]>();
    for (const s of sources) {
      const cat: LogCategory = s.category in CATEGORY_META ? s.category : 'system';
      const arr = map.get(cat) || [];
      arr.push(s);
      map.set(cat, arr);
    }
    return Array.from(map.entries()).sort(
      (a, b) => CATEGORY_META[a[0]].order - CATEGORY_META[b[0]].order,
    );
  }, [sources]);

  const selectedSource = useMemo(
    () => sources.find((s) => s.id === selectedSourceId) ?? null,
    [sources, selectedSourceId],
  );

  // Compteurs de sévérité sur les entrées reçues
  const levelCounts = useMemo(() => {
    let err = 0;
    let warn = 0;
    let info = 0;
    for (const e of entries) {
      if (e.level === 'crit' || e.level === 'err') err++;
      else if (e.level === 'warn') warn++;
      else info++;
    }
    return { err, warn, info, all: entries.length };
  }, [entries]);

  // Filtrage additionnel côté client (filtre par service cliqué + recherche instantanée)
  const visibleEntries = useMemo(() => {
    const q = searchInput.trim().toLowerCase();
    return entries.filter((e) => {
      if (serviceFilter && (e.service || '').toLowerCase() !== serviceFilter.toLowerCase()) {
        return false;
      }
      if (q) {
        return (
          e.message.toLowerCase().includes(q) ||
          (e.service || '').toLowerCase().includes(q) ||
          (e.source || '').toLowerCase().includes(q) ||
          (e.ts || '').toLowerCase().includes(q)
        );
      }
      return true;
    });
  }, [entries, serviceFilter, searchInput]);

  const formatPlainText = () =>
    visibleEntries
      .map((e) => {
        if (e.raw) return e.raw;
        return [e.ts, `[${(e.level || 'info').toUpperCase()}]`, e.service ? `${e.service}:` : '', e.message]
          .filter(Boolean)
          .join(' ');
      })
      .join('\n');

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(formatPlainText());
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore
    }
  };

  const handleDownload = () => {
    const content = formatPlainText();
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    const safeAgent = (selectedAgent?.name || 'serveur').replace(/[^a-zA-Z0-9_-]+/g, '-');
    const safeSrc = (selectedSource?.id || 'logs').replace(/[^a-zA-Z0-9_-]+/g, '-');
    a.href = url;
    a.download = `${safeAgent}-${safeSrc}-${new Date().toISOString().slice(0, 10)}.log`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const supportsLogs = !selectedAgent || !selectedAgent.capabilities?.length || selectedAgent.capabilities.includes('logs');

  return (
    <div className="space-y-5">
      {/* En-tête */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <ScrollText className="h-6 w-6 text-violet-500" />
            Logs système
          </h1>
          <p className="text-xs sm:text-sm text-zinc-500 dark:text-zinc-400 mt-0.5">
            Consultation à la demande des journaux système, sécurité, paquets et services par serveur.
          </p>
        </div>

        {/* Sélecteur rapide de serveur */}
        {sortedAgents.length > 0 && (
          <div className="flex items-center gap-2 flex-wrap">
            {sortedAgents.map((ag) => {
              const active = ag.id === selectedAgentId;
              const online = ag.status === 'online';
              return (
                <button
                  key={ag.id}
                  type="button"
                  onClick={() => handleSelectAgent(ag.id)}
                  className={`inline-flex items-center gap-2 rounded-lg border px-3 py-1.5 text-xs font-medium transition ${
                    active
                      ? 'border-violet-500/60 bg-violet-500/10 text-violet-700 dark:text-violet-300'
                      : 'border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 text-zinc-700 dark:text-zinc-300 hover:border-zinc-300 dark:hover:border-zinc-700'
                  }`}
                >
                  <span
                    className={`h-2 w-2 rounded-full ${
                      online ? 'bg-emerald-500' : 'bg-zinc-400 dark:bg-zinc-600'
                    }`}
                  />
                  <span className="truncate max-w-[140px]">{ag.name}</span>
                </button>
              );
            })}
          </div>
        )}
      </div>

      {sortedAgents.length === 0 ? (
        <Card className="p-10 text-center space-y-2">
          <Server className="h-8 w-8 text-zinc-400 mx-auto" />
          <p className="text-sm font-medium">Aucun serveur enregistré</p>
          <p className="text-xs text-zinc-500">
            Ajoutez un nœud depuis l&apos;onglet Nœuds pour consulter ses logs système.
          </p>
        </Card>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
          {/* Colonne gauche : Catégories & Sources du serveur */}
          <Card className="lg:col-span-3 p-3 space-y-4">
            <div className="flex items-center justify-between gap-2 px-1">
              <div className="min-w-0">
                <div className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
                  Sources détectées
                </div>
                {selectedAgent && (
                  <div className="text-[11px] text-zinc-500 truncate mt-0.5">
                    {selectedAgent.hostname} · {selectedAgent.os}
                  </div>
                )}
              </div>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => void loadSources()}
                disabled={sourcesLoading || !selectedAgent}
                title="Actualiser la liste des sources"
                className="h-7 w-7 p-0"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${sourcesLoading ? 'animate-spin' : ''}`} />
              </Button>
            </div>

            {selectedAgent?.status !== 'online' && (
              <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 p-2.5 text-[11px] text-amber-700 dark:text-amber-300">
                Serveur hors ligne : l&apos;historique des connexions (Hub) reste consultable ci-dessous.
              </div>
            )}

            {selectedAgent?.status === 'online' && !supportsLogs && (
              <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 p-2.5 text-[11px] text-amber-700 dark:text-amber-300 space-y-0.5">
                <div className="font-semibold">Agent à mettre à jour</div>
                <p>
                  Mettez à jour l&apos;agent en v0.9+ pour consulter les fichiers <code className="font-mono">/var/log</code>.
                </p>
              </div>
            )}

            {sourcesLoading && sources.length === 0 ? (
              <div className="space-y-2 px-1 py-4 text-xs text-zinc-500">
                Découverte des journaux système…
              </div>
            ) : sourcesError ? (
              <div className="rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-600 dark:text-red-400">
                {sourcesError}
              </div>
            ) : groupedSources.length === 0 ? (
              <div className="rounded-lg border border-zinc-200 dark:border-zinc-800 p-3 text-xs text-zinc-500 space-y-1.5">
                <p>Aucun fichier de log lisible trouvé dans <code className="font-mono">/var/log</code>.</p>
                <p>
                  Sur Debian 12 / 13 sans rsyslog, installez ou mettez à jour{' '}
                  <code className="font-mono">moenito-updater</code> pour activer <code className="font-mono">journalctl</code>.
                </p>
              </div>
            ) : (
              <div className="space-y-4">
                {groupedSources.map(([cat, list]) => {
                  const meta = CATEGORY_META[cat];
                  const Icon = meta.icon;
                  return (
                    <div key={cat} className="space-y-1">
                      <div className="flex items-center gap-1.5 px-1.5 text-[11px] font-semibold uppercase tracking-wider text-zinc-500 dark:text-zinc-400">
                        <Icon className="h-3.5 w-3.5 text-violet-500" />
                        <span>{meta.label}</span>
                        <span className="ml-auto text-[10px] font-normal text-zinc-400">{list.length}</span>
                      </div>
                      <div className="space-y-0.5">
                        {list.map((src) => {
                          const on = src.id === selectedSourceId;
                          return (
                            <button
                              key={src.id}
                              type="button"
                              onClick={() => {
                                setSelectedSourceId(src.id);
                                setServiceFilter('');
                                setExpandedIdx(null);
                                stickBottomRef.current = true;
                              }}
                              className={`w-full text-left rounded-lg px-2.5 py-2 transition flex items-start justify-between gap-2 ${
                                on
                                  ? 'bg-violet-500/12 text-violet-700 dark:text-violet-200 font-medium border border-violet-500/30'
                                  : 'hover:bg-zinc-100 dark:hover:bg-zinc-800/70 text-zinc-700 dark:text-zinc-300 border border-transparent'
                              }`}
                            >
                              <div className="min-w-0">
                                <div className="text-xs truncate flex items-center gap-1.5">
                                  {src.kind === 'hub' ? (
                                    <Wifi className="h-3 w-3 shrink-0 text-emerald-500" />
                                  ) : src.kind === 'journal' ? (
                                    <Terminal className="h-3 w-3 shrink-0 text-violet-500" />
                                  ) : src.kind === 'aggregate' ? (
                                    <AlertTriangle className="h-3 w-3 shrink-0 text-amber-500" />
                                  ) : (
                                    <FileText className="h-3 w-3 shrink-0 text-zinc-400" />
                                  )}
                                  <span className="truncate">{src.name}</span>
                                </div>
                                {src.path && (
                                  <div className="text-[10px] font-mono text-zinc-400 dark:text-zinc-500 truncate mt-0.5">
                                    {src.path}
                                  </div>
                                )}
                              </div>
                              {src.size_bytes ? (
                                <span className="text-[10px] font-mono text-zinc-400 shrink-0 mt-0.5">
                                  {fmtBytes(src.size_bytes)}
                                </span>
                              ) : src.kind === 'hub' ? (
                                <span className="text-[9px] uppercase tracking-wide rounded px-1 py-0.5 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 shrink-0">
                                  hub
                                </span>
                              ) : src.kind === 'journal' ? (
                                <span className="text-[9px] uppercase tracking-wide rounded px-1 py-0.5 bg-violet-500/10 text-violet-600 dark:text-violet-300 shrink-0">
                                  systemd
                                </span>
                              ) : null}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}

                {!journalEnabled && selectedAgent?.status === 'online' && (
                  <div className="rounded-lg border border-sky-500/25 bg-sky-500/10 p-2.5 text-[11px] text-sky-700 dark:text-sky-300 flex items-start gap-2">
                    <Info className="h-3.5 w-3.5 shrink-0 mt-0.5" />
                    <div>
                      <span className="font-medium">Astuce Debian 12/13 :</span> mettez à jour{' '}
                      <code className="font-mono">moenito-updater</code> pour débloquer les journaux{' '}
                      <code className="font-mono">journalctl</code> (noyau, SSH, erreurs systemd).
                    </div>
                  </div>
                )}
              </div>
            )}
          </Card>

          {/* Colonne droite : Visionneuse de logs */}
          <Card className="lg:col-span-9 flex flex-col overflow-hidden">
            {/* Barre d'en-tête de la source */}
            <div className="p-3.5 border-b border-zinc-200/80 dark:border-zinc-800/80 flex flex-wrap items-center justify-between gap-2.5">
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <h2 className="text-sm font-semibold truncate">
                    {selectedSource?.name || 'Sélectionnez une source'}
                  </h2>
                  {selectedSource?.path && (
                    <span className="text-[11px] font-mono text-zinc-500 dark:text-zinc-400 truncate">
                      {selectedSource.path}
                    </span>
                  )}
                  {collectedAt > 0 && (
                    <span className="text-[11px] text-zinc-400">
                      · mis à jour {fmtAgo(collectedAt)}
                    </span>
                  )}
                </div>
                {selectedSource?.description && (
                  <p className="text-xs text-zinc-500 dark:text-zinc-400 mt-0.5 truncate">
                    {selectedSource.description}
                  </p>
                )}
              </div>

              <div className="flex items-center gap-1.5 flex-wrap">
                <Button
                  size="sm"
                  variant={live ? 'primary' : 'default'}
                  disabled={!selectedSourceId || (!isHubSource && selectedAgent?.status !== 'online')}
                  onClick={() => {
                    if (live) {
                      setLive(false);
                      setLivePausedByScroll(false);
                    } else {
                      stickBottomRef.current = true;
                      setLivePausedByScroll(false);
                      setLive(true);
                    }
                  }}
                  title="Rafraîchissement automatique toutes les 3 secondes"
                >
                  {live ? (
                    <>
                      <Pause className="h-3.5 w-3.5" />
                      <span>{livePausedByScroll ? 'Live (pause)' : 'Live 3s'}</span>
                      {!livePausedByScroll && (
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-300 animate-pulse" />
                      )}
                    </>
                  ) : (
                    <>
                      <Play className="h-3.5 w-3.5" />
                      <span>Live</span>
                    </>
                  )}
                </Button>

                <Button
                  size="sm"
                  variant="default"
                  onClick={() => void loadLogs(false)}
                  disabled={logsLoading || !selectedSourceId || (!isHubSource && selectedAgent?.status !== 'online')}
                  title="Rafraîchir maintenant"
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${logsLoading ? 'animate-spin' : ''}`} />
                </Button>

                <Button
                  size="sm"
                  variant={wrap ? 'default' : 'ghost'}
                  onClick={() => setWrap((w) => !w)}
                  title={wrap ? 'Désactiver le retour à la ligne' : 'Activer le retour à la ligne'}
                >
                  <WrapText className="h-3.5 w-3.5" />
                </Button>

                <Button
                  size="sm"
                  variant="default"
                  onClick={() => void handleCopy()}
                  disabled={visibleEntries.length === 0}
                  title="Copier les lignes affichées"
                >
                  {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                </Button>

                <Button
                  size="sm"
                  variant="default"
                  onClick={handleDownload}
                  disabled={visibleEntries.length === 0}
                  title="Télécharger en .log"
                >
                  <Download className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>

            {/* Barre de filtres */}
            <div className="px-3.5 py-2.5 border-b border-zinc-200/80 dark:border-zinc-800/80 bg-zinc-50/70 dark:bg-zinc-950/50 flex flex-wrap items-center gap-2">
              {/* Filtres de sévérité */}
              <div className="inline-flex rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 p-0.5 text-xs">
                {(
                  [
                    { key: 'all', label: 'Tous', count: levelCounts.all },
                    { key: 'error', label: 'Erreurs', count: levelCounts.err },
                    { key: 'warn', label: 'Avert.', count: levelCounts.warn },
                    { key: 'info', label: 'Info', count: levelCounts.info },
                  ] as const
                ).map((item) => {
                  const active = levelFilter === item.key;
                  return (
                    <button
                      key={item.key}
                      type="button"
                      onClick={() => setLevelFilter(item.key)}
                      className={`px-2.5 py-1 rounded-md font-medium transition inline-flex items-center gap-1.5 ${
                        active
                          ? 'bg-violet-600 text-white'
                          : 'text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100'
                      }`}
                    >
                      <span>{item.label}</span>
                      {item.count > 0 && (
                        <span
                          className={`text-[10px] font-mono px-1 rounded ${
                            active
                              ? 'bg-white/20 text-white'
                              : item.key === 'error'
                                ? 'bg-red-500/15 text-red-600 dark:text-red-400'
                                : item.key === 'warn'
                                  ? 'bg-amber-500/15 text-amber-700 dark:text-amber-300'
                                  : 'bg-zinc-200/80 dark:bg-zinc-800 text-zinc-600 dark:text-zinc-400'
                          }`}
                        >
                          {item.count}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>

              {/* Recherche */}
              <div className="relative flex-1 min-w-[180px]">
                <Search className="h-3.5 w-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  value={searchInput}
                  onChange={(e) => setSearchInput(e.target.value)}
                  placeholder="Filtrer par texte, IP, utilisateur, service…"
                  className="h-8 pl-8 pr-7 text-xs"
                />
                {searchInput && (
                  <button
                    type="button"
                    onClick={() => setSearchInput('')}
                    className="absolute right-2 top-1/2 -translate-y-1/2 text-zinc-400 hover:text-zinc-700 dark:hover:text-zinc-200"
                    aria-label="Effacer la recherche"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>

              {/* Profondeur */}
              <Select
                value={String(lineCount)}
                onChange={(e) => setLineCount(Number(e.target.value))}
                className="h-8 text-xs"
                aria-label="Nombre de lignes"
              >
                <option value="100">100 lignes</option>
                <option value="250">250 lignes</option>
                <option value="500">500 lignes</option>
                <option value="1000">1 000 lignes</option>
              </Select>

              {/* Chip filtre service actif */}
              {serviceFilter && (
                <Badge tone="accent" className="gap-1">
                  <span>service: {serviceFilter}</span>
                  <button
                    type="button"
                    onClick={() => setServiceFilter('')}
                    className="hover:opacity-75"
                    aria-label="Retirer le filtre service"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </Badge>
              )}
            </div>

            {/* Zone d'affichage des lignes */}
            <div className="relative">
              {logsError ? (
                <div className="p-6 text-center text-xs text-red-600 dark:text-red-400">
                  {logsError}
                </div>
              ) : !isHubSource && selectedAgent?.status !== 'online' ? (
                <div className="p-10 text-center text-xs text-zinc-500">
                  Sélectionnez la source « Connexions &amp; Déconnexions » pour voir la cause, ou un serveur en ligne pour ses fichiers système.
                </div>
              ) : !selectedSourceId ? (
                <div className="p-10 text-center text-xs text-zinc-500">
                  Sélectionnez une catégorie de log à gauche.
                </div>
              ) : logsLoading && entries.length === 0 ? (
                <div className="p-10 text-center text-xs text-zinc-500">
                  Chargement des logs…
                </div>
              ) : visibleEntries.length === 0 ? (
                <div className="p-10 text-center space-y-1.5">
                  <p className="text-sm font-medium text-zinc-700 dark:text-zinc-300">
                    Aucune entrée correspondante
                  </p>
                  <p className="text-xs text-zinc-500">
                    Essayez d&apos;élargir le filtre de sévérité, d&apos;effacer la recherche ou d&apos;augmenter le nombre de lignes.
                  </p>
                </div>
              ) : (
                <div
                  ref={viewerRef}
                  onScroll={handleViewerScroll}
                  className="max-h-[65vh] min-h-[380px] overflow-auto font-mono text-[12px] leading-relaxed divide-y divide-zinc-100 dark:divide-zinc-800/60 bg-white dark:bg-zinc-950/70"
                >
                  {visibleEntries.map((entry, idx) => {
                    const style = LEVEL_STYLES[entry.level] || LEVEL_STYLES.info;
                    const expanded = expandedIdx === idx;
                    return (
                      <div
                        key={idx}
                        onClick={() => setExpandedIdx(expanded ? null : idx)}
                        className={`px-3 py-1.5 cursor-pointer hover:bg-zinc-100/80 dark:hover:bg-zinc-800/50 transition-colors ${style.row}`}
                      >
                        <div className={`flex items-start gap-2 ${wrap ? '' : 'whitespace-nowrap'}`}>
                          {entry.ts && (
                            <span className="text-[11px] text-zinc-400 dark:text-zinc-500 shrink-0 select-none tabular-nums">
                              {entry.ts}
                            </span>
                          )}
                          <span
                            className={`inline-flex items-center justify-center rounded border px-1.5 py-0 text-[10px] leading-4 shrink-0 select-none ${style.badge}`}
                          >
                            {style.label}
                          </span>
                          {entry.source && (
                            <span className="inline-flex items-center rounded bg-zinc-200/70 dark:bg-zinc-800 text-zinc-600 dark:text-zinc-300 px-1.5 py-0 text-[10px] leading-4 shrink-0">
                              {entry.source}
                            </span>
                          )}
                          {entry.service && (
                            <button
                              type="button"
                              onClick={(ev) => {
                                ev.stopPropagation();
                                setServiceFilter((cur) => (cur === entry.service ? '' : entry.service || ''));
                              }}
                              title="Cliquer pour filtrer sur ce service"
                              className={`inline-flex items-center rounded px-1.5 py-0 text-[10px] leading-4 shrink-0 transition ${
                                serviceFilter === entry.service
                                  ? 'bg-violet-600 text-white'
                                  : 'bg-violet-500/10 text-violet-700 dark:text-violet-300 hover:bg-violet-500/20'
                              }`}
                            >
                              {entry.service}
                            </button>
                          )}
                          <span
                            className={`text-zinc-800 dark:text-zinc-200 min-w-0 ${
                              wrap ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'
                            }`}
                          >
                            {highlightMatch(entry.message, searchInput)}
                          </span>
                        </div>
                        {expanded && (
                          <div className="mt-2 rounded-lg border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-2.5 text-[11px] text-zinc-600 dark:text-zinc-300 whitespace-pre-wrap break-all">
                            {entry.raw || entry.message}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}

              {livePausedByScroll && live && (
                <button
                  type="button"
                  onClick={scrollToBottom}
                  className="absolute bottom-3 right-4 inline-flex items-center gap-1.5 rounded-full bg-violet-600 hover:bg-violet-500 text-white px-3 py-1.5 text-xs font-medium shadow-lg transition"
                >
                  <ArrowDown className="h-3.5 w-3.5" />
                  Reprendre le suivi en bas
                </button>
              )}
            </div>

            {/* Pied de page stats */}
            <div className="px-3.5 py-2 border-t border-zinc-200/80 dark:border-zinc-800/80 bg-zinc-50/70 dark:bg-zinc-950/50 flex flex-wrap items-center justify-between gap-2 text-[11px] text-zinc-500">
              <div>
                {visibleEntries.length} ligne{visibleEntries.length > 1 ? 's' : ''} affichée{visibleEntries.length > 1 ? 's' : ''}
                {truncated && totalMatched > visibleEntries.length
                  ? ` (sur ${totalMatched} correspondances récentes)`
                  : ''}
              </div>
              <div className="text-zinc-400">
                Astuce : cliquez sur un badge de service pour filtrer, ou sur une ligne pour voir le brut.
              </div>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
