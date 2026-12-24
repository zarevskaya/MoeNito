import React, { useEffect, useRef, useState } from 'react';
import {
  Activity,
  Bell,
  Check,
  CheckCircle2,
  Copy,
  Cpu,
  Database,
  Download,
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
  Smartphone,
  Sun,
  Thermometer,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import {
  api,
  type NotificationChannel,
  type SecurityModulesConfig,
  type UIAccentColor,
  type UIDensity,
  type UIPreferences,
  type UIThemeMode,
} from '../lib/api';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

type SettingsTab = 'general' | 'notifications' | 'account' | 'system';

const EVENT_OPTIONS = [
  { key: 'alert.triggered', label: 'Alerte déclenchée', desc: 'CPU, RAM, Disque ou Load au-dessus du seuil' },
  { key: 'alert.resolved', label: 'Alerte résolue', desc: 'Retour à la normale après une alerte' },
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

function parseChannelConfig(raw: string): { url: string; priority: number } {
  try {
    const obj = JSON.parse(raw || '{}');
    return {
      url: typeof obj.url === 'string' ? obj.url : '',
      priority: typeof obj.priority === 'number' && obj.priority > 0 ? obj.priority : 6,
    };
  } catch {
    return { url: '', priority: 6 };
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

const ACCENT_PALETTES: { key: UIAccentColor; label: string; swatch: string }[] = [
  { key: 'violet', label: 'Violet', swatch: '#7c3aed' },
  { key: 'blue', label: 'Bleu', swatch: '#2563eb' },
  { key: 'emerald', label: 'Émeraude', swatch: '#059669' },
  { key: 'amber', label: 'Ambre', swatch: '#d97706' },
  { key: 'rose', label: 'Corail', swatch: '#e11d48' },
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
  const [exportBusy, setExportBusy] = useState(false);
  const [importBusy, setImportBusy] = useState(false);
  const [backupBusy, setBackupBusy] = useState(false);
  const [backupErr, setBackupErr] = useState('');
  const [backupMsg, setBackupMsg] = useState('');
  const [showExportForm, setShowExportForm] = useState(false);
  const [exportPwd, setExportPwd] = useState('');
  const [exportPwdConfirm, setExportPwdConfirm] = useState('');
  const [pendingImport, setPendingImport] = useState<{ name: string; parsed: unknown } | null>(null);
  const [importPwd, setImportPwd] = useState('');
  const importInputRef = useRef<HTMLInputElement | null>(null);
  const [instanceNameDraft, setInstanceNameDraft] = useState(uiPrefs.instance_name);

  useEffect(() => {
    setInstanceNameDraft(uiPrefs.instance_name);
  }, [uiPrefs.instance_name]);

  const updateUIPref = async <K extends keyof UIPreferences>(key: K, value: UIPreferences[K]) => {
    const next: UIPreferences = { ...uiPrefs, [key]: value };
    onUIPrefsChange(next);
    setUISavedMsg('');
    try {
      await api.updateSettings({ [key]: value });
      setUISavedMsg('Enregistré');
      setTimeout(() => setUISavedMsg(''), 1800);
    } catch {
      // keep local preference even if offline
    }
  };

  // Compte & 2FA
  const [curPwd, setCurPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [confirmPwd, setConfirmPwd] = useState('');
  const [pwdBusy, setPwdBusy] = useState(false);
  const [pwdMsg, setPwdMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);
  const [totpEnabled, setTotpEnabled] = useState(false);
  const [totpSetup, setTotpSetup] = useState<{ secret: string; uri: string } | null>(null);
  const [totpCode, setTotpCode] = useState('');
  const [totpDisablePwd, setTotpDisablePwd] = useState('');
  const [totpBusy, setTotpBusy] = useState(false);
  const [totpMsg, setTotpMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);
  const [copiedSecret, setCopiedSecret] = useState(false);

  // Formulaire canal
  const [showChannelForm, setShowChannelForm] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingHasSecret, setEditingHasSecret] = useState(false);
  const [kind, setKind] = useState<NotificationChannel['kind']>('gotify');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');
  const [priority, setPriority] = useState(6);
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
    setPriority(cfg.priority);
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
    if (kind !== 'log' && !url.trim()) {
      setFeedback({ type: 'err', text: 'Veuillez indiquer l’URL du serveur.' });
      return;
    }
    if (kind === 'gotify' && !editingHasSecret && !secret.trim()) {
      setFeedback({ type: 'err', text: 'Le jeton d’application Gotify est requis.' });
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
          url: url.trim(),
          ...(kind === 'gotify' ? { priority } : {}),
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
        : 'https://exemple.fr/webhook';

  const secretPlaceholder =
    kind === 'gotify'
      ? editingHasSecret
        ? '•••••••• (laisser vide pour conserver le jeton)'
        : 'Jeton d’application Gotify (ex. A1b2C3d4…)'
      : editingHasSecret
        ? '•••••••• (laisser vide pour conserver)'
        : 'Token Bearer (optionnel)';

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwdMsg(null);
    if (newPwd.length < 10) {
      setPwdMsg({ type: 'err', text: 'Le nouveau mot de passe doit contenir au moins 10 caractères.' });
      return;
    }
    if (newPwd !== confirmPwd) {
      setPwdMsg({ type: 'err', text: 'La confirmation ne correspond pas.' });
      return;
    }
    setPwdBusy(true);
    try {
      await api.changePassword(curPwd, newPwd);
      setCurPwd('');
      setNewPwd('');
      setConfirmPwd('');
      setPwdMsg({ type: 'ok', text: 'Mot de passe mis à jour. Les autres sessions ont été déconnectées.' });
    } catch (err) {
      setPwdMsg({ type: 'err', text: err instanceof Error ? err.message : 'Modification impossible' });
    } finally {
      setPwdBusy(false);
    }
  };

  const handleStartTOTP = async () => {
    setTotpMsg(null);
    setTotpBusy(true);
    try {
      const res = await api.totpSetup();
      setTotpSetup(res);
      setTotpCode('');
    } catch (err) {
      setTotpMsg({ type: 'err', text: err instanceof Error ? err.message : 'Erreur setup 2FA' });
    } finally {
      setTotpBusy(false);
    }
  };

  const handleEnableTOTP = async (e: React.FormEvent) => {
    e.preventDefault();
    setTotpMsg(null);
    setTotpBusy(true);
    try {
      await api.totpEnable(totpCode);
      setTotpEnabled(true);
      setTotpSetup(null);
      setTotpCode('');
      setTotpMsg({ type: 'ok', text: 'Double authentification (2FA TOTP) activée !' });
    } catch (err) {
      setTotpMsg({ type: 'err', text: err instanceof Error ? err.message : 'Code invalide' });
    } finally {
      setTotpBusy(false);
    }
  };

  const handleDisableTOTP = async (e: React.FormEvent) => {
    e.preventDefault();
    setTotpMsg(null);
    setTotpBusy(true);
    try {
      await api.totpDisable(totpDisablePwd);
      setTotpEnabled(false);
      setTotpDisablePwd('');
      setTotpMsg({ type: 'ok', text: 'Double authentification désactivée.' });
    } catch (err) {
      setTotpMsg({ type: 'err', text: err instanceof Error ? err.message : 'Mot de passe incorrect' });
    } finally {
      setTotpBusy(false);
    }
  };

  const tabs: { key: SettingsTab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
    { key: 'general', label: 'Général & Modules', icon: Sliders },
    { key: 'notifications', label: 'Notifications', icon: Bell },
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

              {/* Couleur d'accent */}
              <div className="md:col-span-2 space-y-2">
                <label className="block text-xs font-medium text-zinc-500">Couleur d’accent</label>
                <div className="flex flex-wrap gap-2">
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
                Canaux de notification (Gotify, ntfy, Webhook)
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
                  <div className={kind === 'gotify' ? 'sm:col-span-2' : 'sm:col-span-3'}>
                    <label className="block text-xs font-medium text-zinc-500 mb-1">URL du serveur</label>
                    <Input type="url" placeholder={urlPlaceholder} value={url} onChange={(e) => setUrl(e.target.value)} required />
                  </div>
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
                  <div className="sm:col-span-3">
                    <label className="block text-xs font-medium text-zinc-500 mb-1 flex items-center gap-1.5">
                      <KeyRound className="h-3.5 w-3.5" />
                      {kind === 'gotify' ? 'Jeton d’application Gotify' : 'Jeton Bearer (optionnel)'}
                    </label>
                    <Input
                      type="password"
                      placeholder={secretPlaceholder}
                      value={secret}
                      onChange={(e) => setSecret(e.target.value)}
                      required={kind === 'gotify' && !editingHasSecret}
                    />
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
                  Configurer Gotify, ntfy ou Webhook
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
                        {cfg.url && (
                          <div className="text-xs font-mono text-zinc-500 truncate">{cfg.url}</div>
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

      {/* ONGLET 3 : COMPTE & 2FA */}
      {tab === 'account' && (
        <div className="space-y-5">
          <Card className="p-5 space-y-4">
            <div className="flex items-center gap-3">
              <div className="h-9 w-9 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
                <Lock className="h-4 w-4" />
              </div>
              <div>
                <h2 className="text-sm font-semibold">Changer le mot de passe administrateur</h2>
                <p className="text-xs text-zinc-500 mt-0.5">
                  Haché avec Argon2id. Les autres sessions actives seront automatiquement fermées.
                </p>
              </div>
            </div>

            {pwdMsg && (
              <div
                className={`rounded-xl border px-3.5 py-2.5 text-xs ${
                  pwdMsg.type === 'ok'
                    ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                    : 'border-red-500/40 bg-red-500/10 text-red-500'
                }`}
              >
                {pwdMsg.text}
              </div>
            )}

            <form onSubmit={handleChangePassword} className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Mot de passe actuel</label>
                <Input type="password" value={curPwd} onChange={(e) => setCurPwd(e.target.value)} required autoComplete="current-password" />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Nouveau (10 car. min.)</label>
                <Input type="password" value={newPwd} onChange={(e) => setNewPwd(e.target.value)} required minLength={10} autoComplete="new-password" />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Confirmer</label>
                <Input type="password" value={confirmPwd} onChange={(e) => setConfirmPwd(e.target.value)} required minLength={10} autoComplete="new-password" />
              </div>
              <div className="sm:col-span-3 flex justify-end">
                <Button type="submit" variant="primary" disabled={pwdBusy}>
                  {pwdBusy ? 'Mise à jour…' : 'Mettre à jour le mot de passe'}
                </Button>
              </div>
            </form>
          </Card>

          <Card className="p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="h-9 w-9 rounded-xl bg-emerald-500/10 text-emerald-500 flex items-center justify-center shrink-0">
                  <Smartphone className="h-4 w-4" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <h2 className="text-sm font-semibold">Double authentification (2FA TOTP)</h2>
                    <Badge tone={totpEnabled ? 'ok' : 'neutral'}>{totpEnabled ? 'Activée' : 'Désactivée'}</Badge>
                  </div>
                  <p className="text-xs text-zinc-500 mt-0.5">
                    Compatible Aegis, Bitwarden, Authy, Google Authenticator. Recommandé si MoeNito est exposé sur Internet.
                  </p>
                </div>
              </div>
              {!totpEnabled && !totpSetup && (
                <Button variant="primary" size="sm" disabled={totpBusy} onClick={() => void handleStartTOTP()}>
                  Activer la 2FA
                </Button>
              )}
            </div>

            {totpMsg && (
              <div
                className={`rounded-xl border px-3.5 py-2.5 text-xs ${
                  totpMsg.type === 'ok'
                    ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                    : 'border-red-500/40 bg-red-500/10 text-red-500'
                }`}
              >
                {totpMsg.text}
              </div>
            )}

            {totpSetup && !totpEnabled && (
              <form onSubmit={handleEnableTOTP} className="space-y-3 rounded-xl border border-zinc-200 dark:border-zinc-800 p-4 bg-zinc-50/50 dark:bg-zinc-900/40">
                <p className="text-xs text-zinc-500">
                  Ajoutez cette clé secrète dans votre application d’authentification (TOTP, 6 chiffres, 30s), puis saisissez le code généré :
                </p>
                <div className="flex items-center gap-2 rounded-lg bg-zinc-950 text-zinc-100 px-3 py-2 font-mono text-xs">
                  <span className="flex-1 break-all select-all">{totpSetup.secret}</span>
                  <button
                    type="button"
                    onClick={() => {
                      void navigator.clipboard.writeText(totpSetup.secret);
                      setCopiedSecret(true);
                      setTimeout(() => setCopiedSecret(false), 2000);
                    }}
                    className="text-zinc-400 hover:text-white shrink-0"
                    title="Copier la clé"
                  >
                    {copiedSecret ? <Check className="h-4 w-4 text-emerald-400" /> : <Copy className="h-4 w-4" />}
                  </button>
                </div>
                <div className="flex flex-wrap items-end gap-3">
                  <div className="w-44">
                    <label className="block text-xs font-medium text-zinc-500 mb-1">Code à 6 chiffres</label>
                    <Input
                      inputMode="numeric"
                      maxLength={6}
                      placeholder="123456"
                      value={totpCode}
                      onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                      required
                    />
                  </div>
                  <Button type="submit" variant="primary" size="sm" disabled={totpBusy}>
                    Confirmer & activer
                  </Button>
                  <Button type="button" variant="ghost" size="sm" onClick={() => setTotpSetup(null)}>
                    Annuler
                  </Button>
                </div>
              </form>
            )}

            {totpEnabled && (
              <form onSubmit={handleDisableTOTP} className="flex flex-wrap items-end gap-3 pt-2 border-t border-zinc-200/70 dark:border-zinc-800">
                <div className="w-64">
                  <label className="block text-xs font-medium text-zinc-500 mb-1">Mot de passe pour désactiver la 2FA</label>
                  <Input
                    type="password"
                    value={totpDisablePwd}
                    onChange={(e) => setTotpDisablePwd(e.target.value)}
                    required
                  />
                </div>
                <Button type="submit" variant="danger" size="sm" disabled={totpBusy}>
                  Désactiver la 2FA
                </Button>
              </form>
            )}
          </Card>
        </div>
      )}

      {/* ONGLET 4 : STOCKAGE & BACKUP */}
      {tab === 'system' && (
        <div className="space-y-5">
          <Card className="p-5 space-y-3">
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <Lock className="h-4 w-4 text-violet-500" />
              Export & Sauvegarde MoeNito
            </h2>
            <p className="text-xs text-zinc-500">
              Exportez une sauvegarde chiffrée (AES-256-GCM + Argon2id) contenant vos serveurs, règles d’alerte, réglages et secrets des canaux, ou téléchargez une copie complète à chaud de la base SQLite.
            </p>
            <div className="flex flex-wrap gap-2.5 pt-1">
              <Button
                variant="default"
                size="sm"
                disabled={exportBusy}
                onClick={() => {
                  setBackupErr('');
                  setBackupMsg('');
                  setPendingImport(null);
                  setImportPwd('');
                  setShowExportForm((v) => !v);
                }}
              >
                <Download className="h-3.5 w-3.5" />
                Exporter la config chiffrée (.moenito)
              </Button>
              <input
                ref={importInputRef}
                type="file"
                accept=".moenito,.json,application/json"
                className="hidden"
                onChange={async (e) => {
                  const file = e.target.files?.[0];
                  e.target.value = '';
                  if (!file) return;
                  setBackupErr('');
                  setBackupMsg('');
                  setShowExportForm(false);
                  setExportPwd('');
                  setExportPwdConfirm('');
                  try {
                    const text = await file.text();
                    const parsed = JSON.parse(text) as { format?: string };
                    if (!parsed || parsed.format !== 'moenito-backup-v1') {
                      throw new Error('Fichier de sauvegarde chiffré MoeNito invalide.');
                    }
                    setPendingImport({ name: file.name, parsed });
                    setImportPwd('');
                  } catch (err) {
                    setBackupErr(err instanceof Error ? err.message : 'Le fichier sélectionné n’est pas une sauvegarde chiffrée valide.');
                  }
                }}
              />
              <Button
                variant="default"
                size="sm"
                disabled={importBusy}
                onClick={() => importInputRef.current?.click()}
              >
                <Upload className="h-3.5 w-3.5" />
                Restaurer une sauvegarde (.moenito)
              </Button>
              <Button
                variant="primary"
                size="sm"
                disabled={backupBusy}
                onClick={async () => {
                  setBackupErr('');
                  setBackupMsg('');
                  setBackupBusy(true);
                  try {
                    await api.downloadBackup();
                  } catch (err) {
                    setBackupErr(err instanceof Error ? err.message : 'Sauvegarde impossible');
                  } finally {
                    setBackupBusy(false);
                  }
                }}
              >
                <Database className="h-3.5 w-3.5" />
                {backupBusy ? 'Préparation…' : 'Sauvegarder la base (.db)'}
              </Button>
            </div>

            {showExportForm && (
              <form
                className="rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50/60 dark:bg-zinc-900/40 p-4 space-y-3"
                onSubmit={async (e) => {
                  e.preventDefault();
                  setBackupErr('');
                  setBackupMsg('');
                  if (exportPwd.length < 8) {
                    setBackupErr('Le mot de passe de sauvegarde doit contenir au moins 8 caractères.');
                    return;
                  }
                  if (exportPwd !== exportPwdConfirm) {
                    setBackupErr('Les deux mots de passe ne correspondent pas.');
                    return;
                  }
                  setExportBusy(true);
                  try {
                    await api.downloadConfig(exportPwd);
                    setShowExportForm(false);
                    setExportPwd('');
                    setExportPwdConfirm('');
                    setBackupMsg('Sauvegarde chiffrée téléchargée. Conservez ce mot de passe en lieu sûr.');
                  } catch (err) {
                    setBackupErr(err instanceof Error ? err.message : 'Export impossible');
                  } finally {
                    setExportBusy(false);
                  }
                }}
              >
                <p className="text-xs text-zinc-500">
                  Choisissez un mot de passe (min. 8 caractères) pour chiffrer la sauvegarde. Il sera indispensable pour la restaurer.
                </p>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-zinc-500 mb-1">Mot de passe de chiffrement</label>
                    <Input
                      type="password"
                      autoComplete="new-password"
                      minLength={8}
                      value={exportPwd}
                      onChange={(e) => setExportPwd(e.target.value)}
                      required
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-zinc-500 mb-1">Confirmer le mot de passe</label>
                    <Input
                      type="password"
                      autoComplete="new-password"
                      minLength={8}
                      value={exportPwdConfirm}
                      onChange={(e) => setExportPwdConfirm(e.target.value)}
                      required
                    />
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button type="submit" variant="primary" size="sm" disabled={exportBusy}>
                    <Lock className="h-3.5 w-3.5" />
                    {exportBusy ? 'Chiffrement…' : 'Chiffrer & télécharger'}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setShowExportForm(false);
                      setExportPwd('');
                      setExportPwdConfirm('');
                    }}
                  >
                    Annuler
                  </Button>
                </div>
              </form>
            )}

            {pendingImport && (
              <form
                className="rounded-xl border border-zinc-200 dark:border-zinc-800 bg-zinc-50/60 dark:bg-zinc-900/40 p-4 space-y-3"
                onSubmit={async (e) => {
                  e.preventDefault();
                  setBackupErr('');
                  setBackupMsg('');
                  setImportBusy(true);
                  try {
                    const res = await api.importConfig(importPwd, pendingImport.parsed);
                    await load();
                    onConfigImported?.();
                    setPendingImport(null);
                    setImportPwd('');
                    const parts = [
                      `${res.agents_imported ?? 0} serveur(s)`,
                      `${res.settings_imported} réglage(s)`,
                      `${res.rules_imported} règle(s) d’alerte`,
                      `${res.channels_imported} canal(aux)`,
                    ];
                    const notes: string[] = [];
                    if ((res.agents_skipped ?? 0) > 0) {
                      notes.push(`${res.agents_skipped} serveur(s) ignoré(s) (déjà présent ou invalide)`);
                    }
                    if (res.rules_skipped > 0) {
                      notes.push(`${res.rules_skipped} règle(s) ignorée(s) (agent absent sur ce Hub)`);
                    }
                    if (res.channels_need_secret > 0) {
                      notes.push(`${res.channels_need_secret} canal(aux) nécessitent de ressaisir leur jeton secret`);
                    }
                    setBackupMsg(
                      `Configuration restaurée : ${parts.join(', ')}.${notes.length > 0 ? ' ' + notes.join(' ; ') + '.' : ''}`,
                    );
                  } catch (err) {
                    setBackupErr(err instanceof Error ? err.message : 'Restauration impossible');
                  } finally {
                    setImportBusy(false);
                  }
                }}
              >
                <p className="text-xs text-zinc-500">
                  Fichier sélectionné : <span className="font-mono font-medium text-zinc-700 dark:text-zinc-200">{pendingImport.name}</span>
                </p>
                <div className="max-w-sm">
                  <label className="block text-xs font-medium text-zinc-500 mb-1">Mot de passe de déchiffrement</label>
                  <Input
                    type="password"
                    autoComplete="current-password"
                    value={importPwd}
                    onChange={(e) => setImportPwd(e.target.value)}
                    required
                  />
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button type="submit" variant="primary" size="sm" disabled={importBusy}>
                    <Upload className="h-3.5 w-3.5" />
                    {importBusy ? 'Déchiffrement…' : 'Déchiffrer & restaurer'}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setPendingImport(null);
                      setImportPwd('');
                    }}
                  >
                    Annuler
                  </Button>
                </div>
              </form>
            )}

            {backupMsg && <p className="text-xs text-emerald-600 dark:text-emerald-400">{backupMsg}</p>}
            {backupErr && <p className="text-xs text-red-500">{backupErr}</p>}
          </Card>

          <Card className="p-5 space-y-3">
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <Database className="h-4 w-4 text-violet-500" />
              Historique des mesures
            </h2>
            <p className="text-xs text-zinc-500">
              Pour garder une base rapide et légère, MoeNito conserve les mesures détaillées pendant {retention.raw_hours} h, puis les résume automatiquement.
            </p>
            <div className="grid grid-cols-3 gap-3 pt-1 text-center">
              <div className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="text-xl font-bold">{retention.raw_hours} h</div>
                <div className="text-xs text-zinc-500 mt-0.5">Détail complet</div>
              </div>
              <div className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="text-xl font-bold">{retention['5m_days']} j</div>
                <div className="text-xs text-zinc-500 mt-0.5">Moyenne 5 min</div>
              </div>
              <div className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3.5 bg-zinc-50/50 dark:bg-zinc-900/30">
                <div className="text-xl font-bold">{retention['1h_days']} j</div>
                <div className="text-xs text-zinc-500 mt-0.5">Moyenne 1 h</div>
              </div>
            </div>
          </Card>

          <Card className="p-5 space-y-2">
            <h2 className="text-sm font-semibold">À propos de MoeNito</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1 text-xs">
              <div className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3 flex items-center justify-between">
                <span className="text-zinc-500">Version du Hub</span>
                <span className="font-mono font-semibold">v{version}</span>
              </div>
              <div className="rounded-xl border border-zinc-200 dark:border-zinc-800 p-3 flex items-center justify-between">
                <span className="text-zinc-500">Stockage local</span>
                <span className="font-mono font-semibold">SQLite intégré</span>
              </div>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
