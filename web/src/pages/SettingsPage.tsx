import React, { useEffect, useState } from 'react';
import {
  Activity,
  Bell,
  Check,
  CheckCircle2,
  Cpu,
  Database,
  Flame,
  KeyRound,
  Lock,
  Monitor,
  Moon,
  Network,
  Palette,
  Pause,
  Pencil,
  Play,
  Plus,
  Send,
  ServerCog,
  Shield,
  ShieldCheck,
  Sliders,
  Sun,
  Thermometer,
  Trash2,
  X,
} from 'lucide-react';
import { AccountTab } from '../components/settings/AccountTab';
import { SystemBackupTab } from '../components/settings/SystemBackupTab';
import { IntegrationsTab } from '../components/settings/IntegrationsTab';
import {
  api,
  type NotificationChannel,
  type SecurityModulesConfig,
  type UIAccentColor,
  type UIDensity,
  type UIPreferences,
  type UIThemeMode,
  type UIThemePreset,
} from '../lib/api';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

type SettingsTab = 'general' | 'notifications' | 'integrations' | 'account' | 'system';

const EVENT_OPTIONS = [
  { key: 'alert.triggered', label: 'Alerte déclenchée', desc: 'Seuils serveurs (CPU, RAM, Disque, Docker…) et sondes HTTP/SSL (coupure, latence, certificat)' },
  { key: 'alert.resolved', label: 'Alerte résolue', desc: 'Retour à la normale d’une alerte serveur ou d’une sonde HTTP' },
  { key: 'agent.offline', label: 'Serveur hors ligne', desc: 'Perte de connexion avec un agent' },
  { key: 'agent.online', label: 'Serveur de retour en ligne', desc: 'Reconnexion d’un agent' },
];

const EVENT_LABELS: Record<string, string> = {
  'alert.triggered': 'Alerte',
  firing: 'Alerte',
  'alert.resolved': 'Résolue',
  resolved: 'Résolue',
  'agent.offline': 'Hors ligne',
  offline: 'Hors ligne',
  'agent.online': 'En ligne',
  online: 'En ligne',
};

function parseChannelConfig(raw: string): { url: string; priority: number; chat_id: string; min_severity: string } {
  try {
    const obj = JSON.parse(raw || '{}');
    return {
      url: typeof obj.url === 'string' ? obj.url : '',
      priority: typeof obj.priority === 'number' && obj.priority > 0 ? obj.priority : 6,
      chat_id: typeof obj.chat_id === 'string' ? obj.chat_id : '',
      min_severity: typeof obj.min_severity === 'string' ? obj.min_severity : '',
    };
  } catch {
    return { url: '', priority: 6, chat_id: '', min_severity: '' };
  }
}

function ToggleSwitch({
  checked,
  disabled,
  onChange,
}: {
  checked: boolean;
  disabled?: boolean;
  onChange: (next: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors focus:outline-none focus:ring-2 focus:ring-violet-500/40 disabled:opacity-40 ${
        checked ? 'bg-violet-600' : 'bg-zinc-300 dark:bg-zinc-700'
      }`}
    >
      <span
        className={`inline-block h-4 w-4 transform rounded-full bg-white shadow transition-transform ${
          checked ? 'translate-x-6' : 'translate-x-1'
        }`}
      />
    </button>
  );
}

const THEME_PRESETS: {
  key: UIThemePreset;
  label: string;
  desc: string;
  dark: { bg: string; card: string; border: string; accent: string };
  light: { bg: string; card: string; border: string; accent: string };
}[] = [
  { key: 'graphite', label: 'Graphite', desc: 'Ardoise d’origine', dark: { bg: '#09090b', card: '#18181b', border: '#27272a', accent: '#8b5cf6' }, light: { bg: '#fafafa', card: '#ffffff', border: '#e4e4e7', accent: '#7c3aed' } },
  { key: 'noir', label: 'OLED Noir pur', desc: 'Contraste maximal', dark: { bg: '#000000', card: '#0a0a0c', border: '#1f1f26', accent: '#8b5cf6' }, light: { bg: '#ffffff', card: '#fafafa', border: '#d4d4d8', accent: '#7c3aed' } },
  { key: 'nuit', label: 'Nuit polaire', desc: 'Bleu nocturne', dark: { bg: '#070b14', card: '#0d1526', border: '#1e2d4a', accent: '#38bdf8' }, light: { bg: '#edf2f9', card: '#ffffff', border: '#c5d5eb', accent: '#0284c7' } },
  { key: 'moka', label: 'Moka Café', desc: 'Brun chaud & crème', dark: { bg: '#140f0c', card: '#1f1713', border: '#3b2c24', accent: '#d4915e' }, light: { bg: '#f6f0e9', card: '#fffbf6', border: '#dcccbd', accent: '#a46234' } },
  { key: 'catppuccin', label: 'Catppuccin', desc: 'Mocha / Latte', dark: { bg: '#181825', card: '#1e1e2e', border: '#383a50', accent: '#cba6f7' }, light: { bg: '#eff1f5', card: '#ffffff', border: '#ccd0da', accent: '#8839ef' } },
  { key: 'gruvbox', label: 'Gruvbox', desc: 'Terreux & ambré', dark: { bg: '#1d2021', card: '#282828', border: '#46413d', accent: '#fabd2f' }, light: { bg: '#fbf1c7', card: '#fdf6d7', border: '#d9c89e', accent: '#b57614' } },
  { key: 'nord', label: 'Nord', desc: 'Arctique & glacier', dark: { bg: '#242933', card: '#2e3440', border: '#465064', accent: '#88c0d0' }, light: { bg: '#eceff4', card: '#f8fafc', border: '#c9d2e0', accent: '#5e81ac' } },
  { key: 'tokyo', label: 'Tokyo Night', desc: 'Néon / Jour', dark: { bg: '#16161e', card: '#1a1b26', border: '#333954', accent: '#7aa2f7' }, light: { bg: '#e1e2e7', card: '#f4f5f9', border: '#c0c4d4', accent: '#2e7de9' } },
  { key: 'dracula', label: 'Dracula', desc: 'Violet & magenta', dark: { bg: '#21222c', card: '#282a36', border: '#44475a', accent: '#bd93f9' }, light: { bg: '#f6f5fa', card: '#ffffff', border: '#d5d0e6', accent: '#7c3aed' } },
  { key: 'rose-pine', label: 'Rosé Pine', desc: 'Velours & aube', dark: { bg: '#15131f', card: '#1f1d2e', border: '#3b3754', accent: '#ebbcba' }, light: { bg: '#faf4ed', card: '#fffaf3', border: '#e0d3c6', accent: '#c96f6b' } },
  { key: 'forest', label: 'Everforest', desc: 'Vert forêt doux', dark: { bg: '#1a2023', card: '#232a2e', border: '#3f4b50', accent: '#a7c080' }, light: { bg: '#fdf6e3', card: '#fffbf0', border: '#ded5bc', accent: '#6e9438' } },
];

const ACCENT_PALETTES: { key: Exclude<UIAccentColor, 'auto'>; label: string; swatch: string }[] = [
  { key: 'violet', label: 'Violet', swatch: '#7c3aed' },
  { key: 'blue', label: 'Bleu', swatch: '#2563eb' },
  { key: 'emerald', label: 'Émeraude', swatch: '#059669' },
  { key: 'amber', label: 'Ambre', swatch: '#d97706' },
  { key: 'coral', label: 'Corail chaud', swatch: '#f97316' },
  { key: 'rose', label: 'Rose', swatch: '#e11d48' },
  { key: 'mono', label: 'Monochrome', swatch: '#52525b' },
];

export function SettingsPage({
  uiPrefs,
  onUIPrefsChange,
  securityConfig,
  onSecurityConfigChange,
  onConfigImported,
  version,
}: {
  uiPrefs: UIPreferences;
  onUIPrefsChange: (next: UIPreferences) => void;
  securityConfig: SecurityModulesConfig;
  onSecurityConfigChange: (next: SecurityModulesConfig) => void;
  onConfigImported?: () => void;
  version: string;
}) {
  const [tab, setTab] = useState<SettingsTab>('general');
  const [retention, setRetention] = useState({ raw_hours: 24, '5m_days': 7, '1h_days': 30 });
  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [savingSec, setSavingSec] = useState(false);
  const [secSavedMsg, setSecSavedMsg] = useState('');
  const [uiSavedMsg, setUISavedMsg] = useState('');
  const [instanceNameDraft, setInstanceNameDraft] = useState(uiPrefs.instance_name);

  useEffect(() => {
    setInstanceNameDraft(uiPrefs.instance_name);
  }, [uiPrefs.instance_name]);

  const updateUIPrefs = async (patch: Partial<UIPreferences>) => {
    const next: UIPreferences = { ...uiPrefs, ...patch };
    onUIPrefsChange(next);
    setUISavedMsg('');
    try {
      await api.updateSettings(patch);
      setUISavedMsg('Enregistré');
      setTimeout(() => setUISavedMsg(''), 1800);
    } catch {
      // keep local preference even if offline
    }
  };

  const updateUIPref = async <K extends keyof UIPreferences>(key: K, value: UIPreferences[K]) => {
    await updateUIPrefs({ [key]: value });
  };

  // Compte & 2FA
  const [totpEnabled, setTotpEnabled] = useState(false);

  // Formulaire canal
  const [showChannelForm, setShowChannelForm] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingHasSecret, setEditingHasSecret] = useState(false);
  const [kind, setKind] = useState<NotificationChannel['kind']>('gotify');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [chatId, setChatId] = useState('');
  const [smtpHost, setSmtpHost] = useState('');
  const [smtpPort, setSmtpPort] = useState(587);
  const [smtpUser, setSmtpUser] = useState('');
  const [smtpFrom, setSmtpFrom] = useState('');
  const [smtpTo, setSmtpTo] = useState('');
  const [smtpTls, setSmtpTls] = useState<'starttls' | 'tls' | 'none'>('starttls');
  const [secret, setSecret] = useState('');
  const [priority, setPriority] = useState(6);
  const [minSeverity, setMinSeverity] = useState('');
  const [events, setEvents] = useState<string[]>(['alert.triggered', 'alert.resolved', 'agent.offline', 'agent.online']);
  const [saving, setSaving] = useState(false);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const load = async () => {
    const [res, totpRes] = await Promise.all([api.getSettings(), api.totpStatus().catch(() => ({ enabled: false }))]);
    setRetention(res.retention);
    setChannels(res.channels || []);
    setTotpEnabled(totpRes.enabled);
  };

  useEffect(() => {
    void load();
  }, []);

  const updateSecOption = async (key: keyof SecurityModulesConfig, value: boolean) => {
    const next: SecurityModulesConfig = { ...securityConfig, [key]: value };
    onSecurityConfigChange(next);
    setSavingSec(true);
    setSecSavedMsg('');
    try {
      await api.updateSettings({ [key]: value });
      setSecSavedMsg('Préférence enregistrée');
      setTimeout(() => setSecSavedMsg(''), 2000);
    } catch {
      // revert on error
      onSecurityConfigChange(securityConfig);
    } finally {
      setSavingSec(false);
    }
  };

  const resetForm = () => {
    setShowChannelForm(false);
    setEditingId(null);
    setEditingHasSecret(false);
    setKind('gotify');
    setName('');
    setUrl('');
    setChatId('');
    setSmtpHost('');
    setSmtpPort(587);
    setSmtpUser('');
    setSmtpFrom('');
    setSmtpTo('');
    setSmtpTls('starttls');
    setSecret('');
    setPriority(6);
    setEvents(['alert.triggered', 'alert.resolved', 'agent.offline', 'agent.online']);
  };

  const normalizeEvents = (raw?: string[]) => {
    const normalized = (raw || []).map((e) =>
      e === 'firing' ? 'alert.triggered' : e === 'resolved' ? 'alert.resolved' : e === 'offline' ? 'agent.offline' : e === 'online' ? 'agent.online' : e,
    );
    return normalized.length > 0 ? Array.from(new Set(normalized)) : ['alert.triggered', 'alert.resolved', 'agent.offline', 'agent.online'];
  };

  const startEdit = (c: NotificationChannel) => {
    const cfg = parseChannelConfig(c.config_json);
    setShowChannelForm(true);
    setEditingId(c.id);
    setEditingHasSecret(c.has_secret);
    setKind(c.kind);
    setName(c.name);
    setUrl(cfg.url);
    setChatId(cfg.chat_id);
    try {
      const rawCfg = JSON.parse(c.config_json || '{}');
      setSmtpHost(rawCfg.smtp_host || '');
      setSmtpPort(Number(rawCfg.smtp_port) || 587);
      setSmtpUser(rawCfg.smtp_user || '');
      setSmtpFrom(rawCfg.smtp_from || '');
      setSmtpTo(rawCfg.smtp_to || '');
      setSmtpTls(rawCfg.smtp_tls || 'starttls');
    } catch {
      setSmtpHost('');
    }
    setPriority(cfg.priority);
    setMinSeverity(cfg.min_severity);
    setSecret('');
    setEvents(normalizeEvents(c.events));
    setFeedback(null);
  };

  const handleToggleChannelEvent = async (c: NotificationChannel, eventKey: string) => {
    setFeedback(null);
    const current = normalizeEvents(c.events);
    const has = current.includes(eventKey);
    const next = has ? current.filter((k) => k !== eventKey) : [...current, eventKey];
    if (next.length === 0) {
      setFeedback({ type: 'err', text: 'Un canal doit écouter au moins un événement.' });
      return;
    }
    try {
      await api.saveChannel({
        id: c.id,
        kind: c.kind,
        name: c.name,
        enabled: c.enabled,
        config_json: c.config_json,
        events: next,
      });
      setChannels((prev) => prev.map((ch) => (ch.id === c.id ? { ...ch, events: next } : ch)));
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Enregistrement impossible' });
    }
  };

  const toggleEvent = (key: string) => {
    setEvents((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));
  };

  const saveChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    if (!name.trim()) return;
    if (kind !== 'log' && kind !== 'telegram' && kind !== 'smtp' && !url.trim()) {
      setFeedback({ type: 'err', text: 'Veuillez indiquer l’URL du serveur.' });
      return;
    }
    if (kind === 'smtp' && (!smtpHost.trim() || !smtpFrom.trim() || !smtpTo.trim())) {
      setFeedback({ type: 'err', text: 'Hôte SMTP, expéditeur et destinataire sont requis.' });
      return;
    }
    if (kind === 'telegram' && !chatId.trim()) {
      setFeedback({ type: 'err', text: 'Veuillez indiquer l’identifiant de chat Telegram (chat_id).' });
      return;
    }
    if ((kind === 'gotify' || kind === 'telegram') && !editingHasSecret && !secret.trim()) {
      setFeedback({
        type: 'err',
        text: kind === 'telegram' ? 'Le jeton de bot Telegram est requis.' : 'Le jeton d’application Gotify est requis.',
      });
      return;
    }
    if (events.length === 0) {
      setFeedback({ type: 'err', text: 'Sélectionnez au moins un événement à notifier.' });
      return;
    }
    setSaving(true);
    try {
      await api.saveChannel({
        id: editingId || undefined,
        kind,
        name: name.trim(),
        enabled: true,
        config_json: JSON.stringify({
          ...(kind === 'telegram'
            ? { chat_id: chatId.trim() }
            : kind === 'smtp'
              ? {
                  smtp_host: smtpHost.trim(),
                  smtp_port: smtpPort,
                  smtp_user: smtpUser.trim(),
                  smtp_from: smtpFrom.trim(),
                  smtp_to: smtpTo.trim(),
                  smtp_tls: smtpTls,
                }
              : { url: url.trim() }),
          ...(kind === 'gotify' ? { priority } : {}),
          ...(minSeverity ? { min_severity: minSeverity } : {}),
        }),
        secret: secret.trim() || undefined,
        events,
      });
      setFeedback({
        type: 'ok',
        text: editingId ? `Canal « ${name.trim()} » mis à jour.` : `Canal « ${name.trim()} » ajouté.`,
      });
      resetForm();
      await load();
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Enregistrement impossible' });
    } finally {
      setSaving(false);
    }
  };

  const handleToggleEnabled = async (c: NotificationChannel) => {
    setFeedback(null);
    try {
      await api.saveChannel({
        id: c.id,
        kind: c.kind,
        name: c.name,
        enabled: !c.enabled,
        config_json: c.config_json,
        events: c.events,
      });
      await load();
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Erreur' });
    }
  };

  const handleTest = async (c: NotificationChannel) => {
    setFeedback(null);
    setTestingId(c.id);
    try {
      await api.testChannel(c.id);
      setFeedback({ type: 'ok', text: `Notification de test envoyée sur « ${c.name} » !` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Échec du test' });
    } finally {
      setTestingId(null);
    }
  };

  const urlPlaceholder =
    kind === 'gotify'
      ? 'https://gotify.exemple.fr'
      : kind === 'ntfy'
        ? 'https://ntfy.sh/mon-topic'
        : kind === 'discord'
          ? 'https://discord.com/api/webhooks/...'
          : 'https://exemple.fr/webhook';

  const secretPlaceholder =
    kind === 'gotify'
      ? editingHasSecret
        ? '•••••••• (laisser vide pour conserver le jeton)'
        : 'Jeton d’application Gotify (ex. A1b2C3d4…)'
      : kind === 'telegram'
        ? editingHasSecret
          ? '•••••••• (laisser vide pour conserver le jeton)'
          : 'Jeton du bot Telegram (ex. 123456:ABC-DEF…)'
        : editingHasSecret
          ? '•••••••• (laisser vide pour conserver)'
          : 'Token Bearer (optionnel)';

  const tabs: { key: SettingsTab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
    { key: 'general', label: 'Général & Modules', icon: Sliders },
    { key: 'notifications', label: 'Notifications', icon: Bell },
    { key: 'integrations', label: 'Statut & API', icon: KeyRound },
    { key: 'account', label: 'Compte & 2FA', icon: Lock },
    { key: 'system', label: 'Stockage & Backup', icon: Database },
  ];

  return (
    <div className="space-y-6 max-w-4xl">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Paramètres</h1>
        <p className="text-sm text-zinc-500 mt-0.5">
          Personnalisez l’apparence, activez les modules de sécurité optionnels et configurez vos notifications.
        </p>
      </div>

      {/* Onglets de navigation */}
      <div className="inline-flex flex-wrap gap-1 rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white/80 dark:bg-zinc-900/70 p-1">
        {tabs.map((t) => {
          const Icon = t.icon;
          const active = tab === t.key;
          return (
            <button
              key={t.key}
              type="button"
              onClick={() => setTab(t.key)}
              className={`inline-flex items-center gap-2 rounded-lg px-3.5 py-2 text-xs font-medium transition ${
                active
                  ? 'bg-violet-600 text-white shadow-sm'
                  : 'text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100 hover:bg-zinc-100 dark:hover:bg-zinc-800/70'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {t.label}
            </button>
          );
        })}
      </div>

      {/* ONGLET 1 : GÉNÉRAL & MODULES */}
      {tab === 'general' && (
        <div className="space-y-5">
          {/* Personnalisation de l'interface */}
          <Card className="p-5 space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-3">
                <div className="h-9 w-9 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
                  <Palette className="h-4 w-4" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <h2 className="text-sm font-semibold">Personnalisation de l’interface</h2>
                    {uiSavedMsg && (
                      <span className="inline-flex items-center gap-1 text-[11px] text-emerald-500">
                        <CheckCircle2 className="h-3 w-3" /> {uiSavedMsg}
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-zinc-500 mt-0.5">
                    Adaptez le thème, la couleur d’accent, la densité et les unités à votre goût.
                  </p>
                </div>
              </div>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-4 pt-1 border-t border-zinc-200/70 dark:border-zinc-800">
              {/* Thème */}
              <div className="space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Thème</label>
                <div className="inline-flex w-full rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-1 text-xs">
                  {(
                    [
                      { k: 'dark', label: 'Sombre', icon: Moon },
                      { k: 'light', label: 'Clair', icon: Sun },
                      { k: 'system', label: 'Auto', icon: Monitor },
                    ] as { k: UIThemeMode; label: string; icon: React.ComponentType<{ className?: string }> }[]
                  ).map((opt) => {
                    const Icon = opt.icon;
                    const active = uiPrefs.ui_theme === opt.k;
                    return (
                      <button
                        key={opt.k}
                        type="button"
                        onClick={() => void updateUIPref('ui_theme', opt.k)}
                        className={`flex-1 inline-flex items-center justify-center gap-1.5 py-1.5 rounded-lg font-medium transition ${
                          active
                            ? 'bg-violet-600 text-white shadow-sm'
                            : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                        }`}
                      >
                        <Icon className="h-3.5 w-3.5" />
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Densité */}
              <div className="space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Densité d’affichage</label>
                <div className="inline-flex w-full rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-1 text-xs">
                  {(
                    [
                      { k: 'comfort', label: 'Confort (aéré)' },
                      { k: 'compact', label: 'Compact (dense)' },
                    ] as { k: UIDensity; label: string }[]
                  ).map((opt) => {
                    const active = uiPrefs.ui_density === opt.k;
                    return (
                      <button
                        key={opt.k}
                        type="button"
                        onClick={() => void updateUIPref('ui_density', opt.k)}
                        className={`flex-1 py-1.5 rounded-lg font-medium transition ${
                          active
                            ? 'bg-violet-600 text-white shadow-sm'
                            : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                        }`}
                      >
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Thème visuel (11 thèmes Sombre & Clair) */}
              <div className="md:col-span-2 space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <label className="block text-xs font-medium text-zinc-500">Thème visuel</label>
                  <span className="text-[11px] text-zinc-500">
                    11 thèmes complets adaptés aux modes Sombre et Clair
                  </span>
                </div>
                {(() => {
                  const isDarkMode = document.documentElement.classList.contains('dark');
                  const modeKey = isDarkMode ? 'dark' : 'light';
                  const curBg = uiPrefs.ui_bg || 'graphite';
                  return (
                    <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-2">
                      {THEME_PRESETS.map((t) => {
                        const active = curBg === t.key;
                        const pal = t[modeKey];
                        return (
                          <button
                            key={t.key}
                            type="button"
                            onClick={() => void updateUIPrefs({ ui_bg: t.key, ui_accent: 'auto' })}
                            className={`flex flex-col gap-1.5 rounded-xl border p-2.5 text-left transition ${
                              active
                                ? 'border-violet-500 bg-violet-500/10 text-zinc-900 dark:text-zinc-100'
                                : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:border-zinc-300 dark:hover:border-zinc-700'
                            }`}
                          >
                            <div
                              className="flex h-8 w-full items-end gap-1.5 rounded-lg border p-1.5"
                              style={{ backgroundColor: pal.bg, borderColor: pal.border }}
                            >
                              <div
                                className="flex h-4 flex-1 items-center rounded-sm border px-1"
                                style={{ backgroundColor: pal.card, borderColor: pal.border }}
                              >
                                <span
                                  className="h-1 w-1/2 rounded-full opacity-75"
                                  style={{ backgroundColor: pal.accent }}
                                />
                              </div>
                              <span
                                className="h-2.5 w-2.5 shrink-0 rounded-full"
                                style={{ backgroundColor: pal.accent }}
                              />
                            </div>
                            <div className="flex items-center justify-between gap-1">
                              <div className="min-w-0">
                                <div className="truncate text-xs font-semibold text-zinc-900 dark:text-zinc-100">{t.label}</div>
                                <div className="truncate text-[10px] text-zinc-500">{t.desc}</div>
                              </div>
                              {active && <Check className="h-3.5 w-3.5 shrink-0 text-violet-500" />}
                            </div>
                          </button>
                        );
                      })}
                    </div>
                  );
                })()}
              </div>

              {/* Couleur d'accent */}
              <div className="md:col-span-2 space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Couleur d’accent</label>
                {(() => {
                  const isDarkMode = document.documentElement.classList.contains('dark');
                  const curTheme = THEME_PRESETS.find((t) => t.key === (uiPrefs.ui_bg || 'graphite')) ?? THEME_PRESETS[0];
                  const autoSwatch = curTheme[isDarkMode ? 'dark' : 'light'].accent;
                  const isAuto = !uiPrefs.ui_accent || uiPrefs.ui_accent === 'auto';
                  return (
                    <>
                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          onClick={() => void updateUIPref('ui_accent', 'auto')}
                          className={`inline-flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                            isAuto
                              ? 'border-violet-500 bg-violet-500/10 text-zinc-900 dark:text-zinc-100'
                              : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:border-zinc-300 dark:hover:border-zinc-700'
                          }`}
                        >
                          <span
                            className="h-3.5 w-3.5 rounded-full flex items-center justify-center shrink-0"
                            style={{ backgroundColor: autoSwatch }}
                          >
                            {isAuto && <Check className="h-2.5 w-2.5 text-white" />}
                          </span>
                          Du thème (auto)
                        </button>
                        {ACCENT_PALETTES.map((p) => {
                          const active = uiPrefs.ui_accent === p.key;
                          return (
                            <button
                              key={p.key}
                              type="button"
                              onClick={() => void updateUIPref('ui_accent', p.key)}
                              className={`inline-flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                                active
                                  ? 'border-violet-500 bg-violet-500/10 text-zinc-900 dark:text-zinc-100'
                                  : 'border-zinc-200 dark:border-zinc-800 text-zinc-600 dark:text-zinc-400 hover:border-zinc-300 dark:hover:border-zinc-700'
                              }`}
                            >
                              <span
                                className="h-3.5 w-3.5 rounded-full flex items-center justify-center shrink-0"
                                style={{ backgroundColor: p.swatch }}
                              >
                                {active && <Check className="h-2.5 w-2.5 text-white" />}
                              </span>
                              {p.label}
                            </button>
                          );
                        })}
                      </div>
                      <p className="text-[11px] text-zinc-500">
                        {isAuto
                          ? `Utilise automatiquement la couleur signature du thème ${curTheme.label}.`
                          : `Surcharge personnalisée active — la palette du thème ${curTheme.label} reste préservée.`}
                      </p>
                    </>
                  );
                })()}
              </div>

              {/* Nom de l'instance */}
              <div className="space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Nom de l’instance</label>
                <div className="flex gap-2">
                  <Input
                    value={instanceNameDraft}
                    onChange={(e) => setInstanceNameDraft(e.target.value)}
                    placeholder="MoeNito"
                    maxLength={32}
                  />
                  <Button
                    type="button"
                    size="sm"
                    variant="default"
                    disabled={instanceNameDraft.trim() === uiPrefs.instance_name}
                    onClick={() => void updateUIPref('instance_name', instanceNameDraft.trim() || 'MoeNito')}
                  >
                    OK
                  </Button>
                </div>
              </div>

              {/* Unités */}
              <div className="space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Unités (Réseau & Température)</label>
                <div className="grid grid-cols-2 gap-2">
                  <div className="inline-flex rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-1 text-xs">
                    {(['bytes', 'bits'] as const).map((u) => (
                      <button
                        key={u}
                        type="button"
                        onClick={() => void updateUIPref('ui_net_unit', u)}
                        className={`flex-1 py-1 rounded-lg font-medium transition ${
                          uiPrefs.ui_net_unit === u
                            ? 'bg-violet-600 text-white'
                            : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                        }`}
                      >
                        {u === 'bytes' ? 'Mo/s' : 'Mbit/s'}
                      </button>
                    ))}
                  </div>
                  <div className="inline-flex rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 p-1 text-xs">
                    {(['c', 'f'] as const).map((u) => (
                      <button
                        key={u}
                        type="button"
                        onClick={() => void updateUIPref('ui_temp_unit', u)}
                        className={`flex-1 py-1 rounded-lg font-medium transition ${
                          uiPrefs.ui_temp_unit === u
                            ? 'bg-violet-600 text-white'
                            : 'text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100'
                        }`}
                      >
                        {u === 'c' ? '°C' : '°F'}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </div>
          </Card>

          <Card className="p-5 space-y-5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex items-start gap-3">
                <div className="h-9 w-9 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0 mt-0.5">
                  <Shield className="h-4 w-4" />
                </div>
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <h2 className="text-sm font-semibold">Module Sécurité & Audit réseau</h2>
                    <Badge tone={securityConfig.security_enabled ? 'ok' : 'neutral'}>
                      {securityConfig.security_enabled ? 'Activé' : 'Désactivé'}
                    </Badge>
                    {secSavedMsg && (
                      <span className="inline-flex items-center gap-1 text-[11px] text-emerald-500">
                        <CheckCircle2 className="h-3 w-3" /> {secSavedMsg}
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-zinc-500 mt-0.5">
                    Affiché uniquement dans la vue détaillée de chaque serveur pour garder le tableau de bord épuré.
                  </p>
                </div>
              </div>
              <ToggleSwitch
                checked={securityConfig.security_enabled}
                disabled={savingSec}
                onChange={(v) => void updateSecOption('security_enabled', v)}
              />
            </div>

            <div
              className={`space-y-2.5 pt-2 border-t border-zinc-200/70 dark:border-zinc-800 transition-opacity ${
                securityConfig.security_enabled ? 'opacity-100' : 'opacity-45 pointer-events-none'
              }`}
            >
              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <ShieldCheck className="h-4 w-4 text-emerald-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Fail2ban (détection & configuration)</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Détecte l’état de Fail2ban et ses prisons, et permet d’installer/configurer une protection SSH basique depuis l’UI.
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.security_fail2ban}
                  disabled={!securityConfig.security_enabled || savingSec}
                  onChange={(v) => void updateSecOption('security_fail2ban', v)}
                />
              </div>

              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <Flame className="h-4 w-4 text-amber-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Pare-feu (UFW, firewalld, nftables, iptables)</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Détecte le pare-feu actif, la politique entrante et les règles de ports autorisés ou bloqués en lecture seule.
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.security_firewall}
                  disabled={!securityConfig.security_enabled || savingSec}
                  onChange={(v) => void updateSecOption('security_firewall', v)}
                />
              </div>

              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <Network className="h-4 w-4 text-violet-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Ports ouverts & évaluation des risques</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Liste les ports TCP/UDP en écoute, identifie le service associé et signale les ports exposés à risque.
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.security_ports}
                  disabled={!securityConfig.security_enabled || savingSec}
                  onChange={(v) => void updateSecOption('security_ports', v)}
                />
              </div>
            </div>
          </Card>

          <Card className="p-5 space-y-5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex items-start gap-3">
                <div className="h-9 w-9 rounded-xl bg-emerald-500/10 text-emerald-500 flex items-center justify-center shrink-0 mt-0.5">
                  <Activity className="h-4 w-4" />
                </div>
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <h2 className="text-sm font-semibold">Module Matériel, Processus & Services</h2>
                    <Badge tone={securityConfig.insights_enabled ? 'ok' : 'neutral'}>
                      {securityConfig.insights_enabled ? 'Activé' : 'Désactivé'}
                    </Badge>
                  </div>
                  <p className="text-xs text-zinc-500 mt-0.5">
                    Indicateurs avancés dans la vue détaillée de chaque serveur (100 % lecture seule).
                  </p>
                </div>
              </div>
              <ToggleSwitch
                checked={securityConfig.insights_enabled}
                disabled={savingSec}
                onChange={(v) => void updateSecOption('insights_enabled', v)}
              />
            </div>

            <div
              className={`space-y-2.5 pt-2 border-t border-zinc-200/70 dark:border-zinc-800 transition-opacity ${
                securityConfig.insights_enabled ? 'opacity-100' : 'opacity-45 pointer-events-none'
              }`}
            >
              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <Thermometer className="h-4 w-4 text-rose-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Températures & Santé SMART des disques</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Sondes matérielles CPU/NVMe via sysfs + état SMART disques (si smartmontools + moenito-updater sont installés).
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.insights_temps}
                  disabled={!securityConfig.insights_enabled || savingSec}
                  onChange={(v) => void updateSecOption('insights_temps', v)}
                />
              </div>

              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <Cpu className="h-4 w-4 text-sky-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Top 5 Processus (CPU & RAM)</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Identifie immédiatement les processus les plus gourmands sans passer par SSH.
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.insights_processes}
                  disabled={!securityConfig.insights_enabled || savingSec}
                  onChange={(v) => void updateSecOption('insights_processes', v)}
                />
              </div>

              <div className="flex items-center justify-between gap-4 rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="flex items-start gap-3 min-w-0">
                  <ServerCog className="h-4 w-4 text-violet-500 shrink-0 mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-xs font-semibold">Services système clés (systemd)</div>
                    <p className="text-[11px] text-zinc-500 mt-0.5">
                      Pastilles d’état actif/inactif pour Docker, SSH, Nginx, Samba, NetBird, PostgreSQL, etc.
                    </p>
                  </div>
                </div>
                <ToggleSwitch
                  checked={securityConfig.insights_services}
                  disabled={!securityConfig.insights_enabled || savingSec}
                  onChange={(v) => void updateSecOption('insights_services', v)}
                />
              </div>
            </div>
          </Card>
        </div>
      )}

      {/* ONGLET 2 : NOTIFICATIONS */}
      {tab === 'notifications' && (
        <Card className="p-5 space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold flex items-center gap-2">
                <Bell className="h-4 w-4 text-violet-500" />
                Canaux de notification (Gotify, ntfy, Discord, Telegram, Webhook)
              </h2>
              <p className="text-xs text-zinc-500 mt-0.5">
                Les jetons sont chiffrés en AES-256-GCM en base. Cliquez directement sur les événements d’un canal pour les activer/désactiver.
              </p>
            </div>
            {showChannelForm ? (
              <Button variant="ghost" size="sm" onClick={resetForm}>
                <X className="h-3.5 w-3.5" />
                Fermer
              </Button>
            ) : (
              <Button
                variant="primary"
                size="sm"
                onClick={() => {
                  resetForm();
                  setShowChannelForm(true);
                  setFeedback(null);
                }}
              >
                <Plus className="h-4 w-4" />
                Ajouter un canal
              </Button>
            )}
          </div>

          {feedback && (
            <div
              className={`rounded-xl border px-3.5 py-2.5 text-xs flex items-center justify-between gap-2 ${
                feedback.type === 'ok'
                  ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                  : 'border-red-500/40 bg-red-500/10 text-red-500'
              }`}
            >
              <span className="flex items-center gap-2">
                {feedback.type === 'ok' && <CheckCircle2 className="h-4 w-4 shrink-0" />}
                {feedback.text}
              </span>
              <button type="button" onClick={() => setFeedback(null)}>
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          )}

          {showChannelForm && (
            <form onSubmit={saveChannel} className="space-y-4 rounded-xl border border-violet-500/30 p-4 bg-zinc-50/70 dark:bg-zinc-900/50">
              <div className="text-xs font-semibold text-violet-500">
                {editingId ? `Modifier le canal « ${name} »` : 'Nouveau canal de notification'}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-zinc-500 mb-1">Type de canal</label>
                  <Select value={kind} onChange={(e) => setKind(e.target.value as NotificationChannel['kind'])}>
                    <option value="gotify">Gotify</option>
                    <option value="ntfy">ntfy</option>
                    <option value="discord">Discord (Webhook)</option>
                    <option value="telegram">Telegram (Bot)</option>
                    <option value="smtp">Email (SMTP)</option>
                    <option value="webhook">Webhook JSON</option>
                    <option value="log">Log interne</option>
                  </Select>
                </div>
                <div>
                  <label className="block text-xs font-medium text-zinc-500 mb-1">Nom du canal</label>
                  <Input placeholder="Ex. Mon Gotify" value={name} onChange={(e) => setName(e.target.value)} required />
                </div>
              </div>

              {kind !== 'log' && (
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                  {kind === 'telegram' ? (
                    <div className="sm:col-span-3">
                      <label className="block text-xs font-medium text-zinc-500 mb-1">Chat ID Telegram</label>
                      <Input placeholder="Ex. 123456789 ou -1001234567890" value={chatId} onChange={(e) => setChatId(e.target.value)} required />
                    </div>
                  ) : kind === 'smtp' ? (
                    <>
                      <div className="sm:col-span-2">
                        <label className="block text-xs font-medium text-zinc-500 mb-1">Serveur SMTP</label>
                        <Input placeholder="smtp.exemple.fr" value={smtpHost} onChange={(e) => setSmtpHost(e.target.value)} required />
                      </div>
                      <div>
                        <label className="block text-xs font-medium text-zinc-500 mb-1">Port</label>
                        <Input type="number" min={1} max={65535} value={smtpPort} onChange={(e) => setSmtpPort(Number(e.target.value) || 587)} required />
                      </div>
                      <div>
                        <label className="block text-xs font-medium text-zinc-500 mb-1">Chiffrement</label>
                        <Select value={smtpTls} onChange={(e) => setSmtpTls(e.target.value as 'starttls' | 'tls' | 'none')}>
                          <option value="starttls">STARTTLS (587)</option>
                          <option value="tls">TLS implicite (465)</option>
                          <option value="none">Aucun (relais local)</option>
                        </Select>
                      </div>
                      <div className="sm:col-span-2">
                        <label className="block text-xs font-medium text-zinc-500 mb-1">Utilisateur SMTP (optionnel)</label>
                        <Input placeholder="alertes@exemple.fr" value={smtpUser} onChange={(e) => setSmtpUser(e.target.value)} />
                      </div>
                      <div className="sm:col-span-3 grid grid-cols-1 sm:grid-cols-2 gap-3">
                        <div>
                          <label className="block text-xs font-medium text-zinc-500 mb-1">Expéditeur (From)</label>
                          <Input placeholder="MoeNito <alertes@exemple.fr>" value={smtpFrom} onChange={(e) => setSmtpFrom(e.target.value)} required />
                        </div>
                        <div>
                          <label className="block text-xs font-medium text-zinc-500 mb-1">Destinataire(s) (séparés par virgule)</label>
                          <Input placeholder="admin@exemple.fr" value={smtpTo} onChange={(e) => setSmtpTo(e.target.value)} required />
                        </div>
                      </div>
                    </>
                  ) : (
                    <div className={kind === 'gotify' ? 'sm:col-span-2' : 'sm:col-span-3'}>
                      <label className="block text-xs font-medium text-zinc-500 mb-1">
                        {kind === 'discord' ? 'URL du Webhook Discord' : 'URL du serveur'}
                      </label>
                      <Input type="url" placeholder={urlPlaceholder} value={url} onChange={(e) => setUrl(e.target.value)} required />
                    </div>
                  )}
                  {kind === 'gotify' && (
                    <div>
                      <label className="block text-xs font-medium text-zinc-500 mb-1">Priorité (1–10)</label>
                      <Input
                        type="number"
                        min={1}
                        max={10}
                        value={priority}
                        onChange={(e) => setPriority(Math.max(1, Math.min(10, Number(e.target.value) || 5)))}
                      />
                    </div>
                  )}
                  {kind !== 'discord' && (
                    <div className="sm:col-span-3">
                      <label className="block text-xs font-medium text-zinc-500 mb-1 flex items-center gap-1.5">
                        <KeyRound className="h-3.5 w-3.5" />
                        {kind === 'gotify'
                          ? 'Jeton d’application Gotify'
                          : kind === 'telegram'
                            ? 'Jeton de bot Telegram'
                            : kind === 'smtp'
                              ? 'Mot de passe SMTP (chiffré AES-256)'
                              : 'Jeton Bearer (optionnel)'}
                      </label>
                      <Input
                        type="password"
                        placeholder={secretPlaceholder}
                        value={secret}
                        onChange={(e) => setSecret(e.target.value)}
                        required={(kind === 'gotify' || kind === 'telegram') && !editingHasSecret}
                      />
                    </div>
                  )}
                  <div className="sm:col-span-3">
                    <label className="block text-xs font-medium text-zinc-500 mb-1">Sévérité minimale des alertes</label>
                    <Select className="w-full" value={minSeverity} onChange={(e) => setMinSeverity(e.target.value)}>
                      <option value="">Toutes (info, avertissement, critique)</option>
                      <option value="warning">Avertissement et Critique uniquement</option>
                      <option value="critical">Critique uniquement</option>
                    </Select>
                  </div>
                </div>
              )}

              <div className="space-y-2">
                <div className="text-xs font-medium text-zinc-500">Être alerté pour :</div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  {EVENT_OPTIONS.map((opt) => {
                    const checked = events.includes(opt.key);
                    return (
                      <label
                        key={opt.key}
                        className={`flex items-start gap-2.5 rounded-lg border p-2.5 cursor-pointer transition text-xs ${
                          checked
                            ? 'border-violet-500/50 bg-violet-500/10'
                            : 'border-zinc-200 dark:border-zinc-800 hover:border-zinc-300 dark:hover:border-zinc-700'
                        }`}
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleEvent(opt.key)}
                          className="mt-0.5 rounded accent-violet-600"
                        />
                        <div className="min-w-0">
                          <div className="font-medium">{opt.label}</div>
                          <div className="text-[11px] text-zinc-500">{opt.desc}</div>
                        </div>
                      </label>
                    );
                  })}
                </div>
              </div>

              <div className="flex justify-end gap-2">
                <Button type="button" variant="default" size="sm" onClick={resetForm}>
                  Annuler
                </Button>
                <Button type="submit" variant="primary" size="sm" disabled={saving}>
                  <Plus className="h-4 w-4" />
                  {saving ? 'Enregistrement…' : editingId ? 'Enregistrer les modifications' : 'Ajouter le canal'}
                </Button>
              </div>
            </form>
          )}

          {channels.length === 0 ? (
            <div className="rounded-xl border border-dashed border-zinc-300 dark:border-zinc-800 p-6 text-center space-y-2">
              <p className="text-xs text-zinc-500">Aucun canal de notification configuré pour le moment.</p>
              {!showChannelForm && (
                <Button
                  variant="default"
                  size="sm"
                  onClick={() => {
                    resetForm();
                    setShowChannelForm(true);
                  }}
                >
                  <Plus className="h-3.5 w-3.5" />
                  Configurer Gotify, ntfy, Discord, Telegram ou Webhook
                </Button>
              )}
            </div>
          ) : (
            <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
              {channels.map((c) => {
                const cfg = parseChannelConfig(c.config_json);
                const activeEvs = normalizeEvents(c.events);
                return (
                  <div
                    key={c.id}
                    className={`py-4 flex flex-col gap-3 ${c.enabled ? '' : 'opacity-60'}`}
                  >
                    <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                      <div className="min-w-0 space-y-1">
                        <div className="flex items-center gap-2 flex-wrap">
                          <Badge tone="accent">{c.kind.toUpperCase()}</Badge>
                          <span className="font-semibold text-sm">{c.name}</span>
                          {!c.enabled && <Badge tone="neutral">En pause</Badge>}
                          {c.has_secret && (
                            <span className="inline-flex items-center gap-1 text-[11px] text-emerald-500">
                              <KeyRound className="h-3 w-3" /> Jeton configuré
                            </span>
                          )}
                        </div>
                        {(cfg.url || cfg.chat_id) && (
                          <div className="text-xs font-mono text-zinc-500 truncate">
                            {cfg.url || `Chat ID: ${cfg.chat_id}`}
                          </div>
                        )}
                      </div>

                      <div className="flex items-center gap-1.5 shrink-0 flex-wrap">
                        <Button
                          size="sm"
                          variant="default"
                          disabled={testingId === c.id}
                          onClick={() => handleTest(c)}
                          title="Envoyer une notification de test"
                        >
                          <Send className="h-3.5 w-3.5" />
                          {testingId === c.id ? 'Test…' : 'Tester'}
                        </Button>
                        <Button
                          size="sm"
                          variant="default"
                          onClick={() => startEdit(c)}
                          title="Modifier ce canal"
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          Modifier
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => handleToggleEnabled(c)}
                          title={c.enabled ? 'Mettre en pause' : 'Activer'}
                        >
                          {c.enabled ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="hover:text-red-500"
                          title="Supprimer"
                          onClick={async () => {
                            await api.deleteChannel(c.id);
                            if (editingId === c.id) resetForm();
                            await load();
                          }}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </div>

                    {/* Événements cliquables avec sauvegarde instantanée */}
                    <div className="flex flex-wrap gap-1.5">
                      {EVENT_OPTIONS.map((opt) => {
                        const on = activeEvs.includes(opt.key);
                        return (
                          <button
                            key={opt.key}
                            type="button"
                            onClick={() => void handleToggleChannelEvent(c, opt.key)}
                            className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11px] font-medium transition ${
                              on
                                ? 'border-violet-500/50 bg-violet-500/15 text-violet-600 dark:text-violet-300'
                                : 'border-zinc-200 dark:border-zinc-800 bg-transparent text-zinc-400 hover:text-zinc-600 dark:hover:text-zinc-300'
                            }`}
                            title={on ? `Désactiver : ${opt.label}` : `Activer : ${opt.label}`}
                          >
                            <span className={`h-1.5 w-1.5 rounded-full ${on ? 'bg-violet-500' : 'bg-zinc-400/50'}`} />
                            {EVENT_LABELS[opt.key] || opt.label}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </Card>
      )}

      {tab === 'integrations' && <IntegrationsTab />}

      {/* ONGLET 3 : COMPTE & 2FA */}
      {tab === 'account' && (
        <AccountTab totpEnabled={totpEnabled} onTotpChange={setTotpEnabled} />
      )}

      {/* ONGLET 4 : STOCKAGE & BACKUP */}
      {tab === 'system' && (
        <SystemBackupTab
          retention={retention}
          version={version}
          onReload={load}
          onConfigImported={onConfigImported}
        />
      )}
    </div>
  );
}
