import React, { useEffect, useState } from 'react';
import {
  Bell,
  CheckCircle2,
  Database,
  KeyRound,
  Pause,
  Pencil,
  Play,
  Plus,
  Send,
  Trash2,
  X,
} from 'lucide-react';
import { api, type NotificationChannel } from '../lib/api';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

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

export function SettingsPage({ dark, onToggleTheme }: { dark: boolean; onToggleTheme: () => void }) {
  const [retention, setRetention] = useState({ raw_hours: 24, '5m_days': 7, '1h_days': 30 });
  const [channels, setChannels] = useState<NotificationChannel[]>([]);

  // Formulaire canal
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingHasSecret, setEditingHasSecret] = useState(false);
  const [kind, setKind] = useState<NotificationChannel['kind']>('gotify');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');
  const [priority, setPriority] = useState(6);
  const [events, setEvents] = useState<string[]>(['alert.triggered', 'alert.resolved', 'agent.offline']);
  const [saving, setSaving] = useState(false);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const load = async () => {
    const res = await api.getSettings();
    setRetention(res.retention);
    setChannels(res.channels || []);
  };

  useEffect(() => {
    void load();
  }, []);

  const resetForm = () => {
    setEditingId(null);
    setEditingHasSecret(false);
    setKind('gotify');
    setName('');
    setUrl('');
    setSecret('');
    setPriority(6);
    setEvents(['alert.triggered', 'alert.resolved', 'agent.offline']);
  };

  const startEdit = (c: NotificationChannel) => {
    const cfg = parseChannelConfig(c.config_json);
    setEditingId(c.id);
    setEditingHasSecret(c.has_secret);
    setKind(c.kind);
    setName(c.name);
    setUrl(cfg.url);
    setPriority(cfg.priority);
    setSecret('');
    // Normalise les anciens noms d'événements
    const normalized = (c.events || []).map((e) =>
      e === 'firing' ? 'alert.triggered' : e === 'resolved' ? 'alert.resolved' : e === 'offline' ? 'agent.offline' : e === 'online' ? 'agent.online' : e,
    );
    setEvents(normalized.length > 0 ? Array.from(new Set(normalized)) : ['alert.triggered', 'alert.resolved', 'agent.offline']);
    setFeedback(null);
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

  return (
    <div className="space-y-6 max-w-3xl">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Réglages</h1>
        <p className="text-sm text-zinc-500 mt-0.5">Apparence, politique de rétention SQLite et notifications (Gotify, ntfy, Webhook).</p>
      </div>

      <Card className="p-5 flex items-center justify-between gap-4">
        <div>
          <h2 className="text-sm font-semibold">Thème de l’interface</h2>
          <p className="text-xs text-zinc-500 mt-0.5">Mode sombre par défaut, basculable à tout moment.</p>
        </div>
        <Button onClick={onToggleTheme}>{dark ? 'Passer en mode clair' : 'Passer en mode sombre'}</Button>
      </Card>

      <Card className="p-5 space-y-2">
        <h2 className="text-sm font-semibold flex items-center gap-2">
          <Database className="h-4 w-4 text-violet-500" />
          Politique de rétention & Downsampling (SQLite WAL)
        </h2>
        <div className="grid grid-cols-3 gap-3 pt-2 text-center">
          <div className="rounded-lg border border-zinc-200 dark:border-zinc-800 p-3">
            <div className="text-lg font-bold">{retention.raw_hours} h</div>
            <div className="text-xs text-zinc-500">Brut (10 s)</div>
          </div>
          <div className="rounded-lg border border-zinc-200 dark:border-zinc-800 p-3">
            <div className="text-lg font-bold">{retention['5m_days']} j</div>
            <div className="text-xs text-zinc-500">Moyenne 5 min</div>
          </div>
          <div className="rounded-lg border border-zinc-200 dark:border-zinc-800 p-3">
            <div className="text-lg font-bold">{retention['1h_days']} j</div>
            <div className="text-xs text-zinc-500">Moyenne 1 h</div>
          </div>
        </div>
      </Card>

      <Card className="p-5 space-y-5">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <Bell className="h-4 w-4 text-violet-500" />
              Notifications (Gotify, ntfy, Webhook)
            </h2>
            <p className="text-xs text-zinc-500 mt-0.5">
              Les jetons sont chiffrés en AES-256-GCM en base. Configurez les seuils dans l’onglet Alertes.
            </p>
          </div>
          {editingId && (
            <Button variant="ghost" size="sm" onClick={resetForm}>
              <X className="h-3.5 w-3.5" />
              Annuler l’édition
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

        <form onSubmit={saveChannel} className="space-y-4 rounded-xl border border-zinc-200/80 dark:border-zinc-800 p-4 bg-zinc-50/50 dark:bg-zinc-900/40">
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

          {/* Choix des événements */}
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

          <div className="flex justify-end">
            <Button type="submit" variant="primary" disabled={saving}>
              <Plus className="h-4 w-4" />
              {saving ? 'Enregistrement…' : editingId ? 'Enregistrer les modifications' : 'Ajouter le canal'}
            </Button>
          </div>
        </form>

        {/* Liste des canaux */}
        {channels.length === 0 ? (
          <p className="text-xs text-zinc-500 text-center py-4">Aucun canal de notification configuré.</p>
        ) : (
          <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
            {channels.map((c) => {
              const cfg = parseChannelConfig(c.config_json);
              return (
                <div
                  key={c.id}
                  className={`py-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-3 ${
                    c.enabled ? '' : 'opacity-60'
                  }`}
                >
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
                    <div className="flex flex-wrap gap-1 pt-0.5">
                      {(c.events || []).map((ev) => (
                        <span
                          key={ev}
                          className="rounded bg-zinc-100 dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-600 dark:text-zinc-400"
                        >
                          {EVENT_LABELS[ev] || ev}
                        </span>
                      ))}
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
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
                      variant="ghost"
                      onClick={() => handleToggleEnabled(c)}
                      title={c.enabled ? 'Mettre en pause' : 'Activer'}
                    >
                      {c.enabled ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => startEdit(c)} title="Modifier">
                      <Pencil className="h-3.5 w-3.5" />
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
              );
            })}
          </div>
        )}
      </Card>
    </div>
  );
}
