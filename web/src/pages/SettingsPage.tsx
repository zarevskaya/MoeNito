import React, { useEffect, useState } from 'react';
import { Bell, Database, Plus, Trash2 } from 'lucide-react';
import { api, type NotificationChannel } from '../lib/api';
import { Badge, Button, Card, Input, Select } from '../components/ui/Primitives';

export function SettingsPage({ dark, onToggleTheme }: { dark: boolean; onToggleTheme: () => void }) {
  const [retention, setRetention] = useState({ raw_hours: 24, '5m_days': 7, '1h_days': 30 });
  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [kind, setKind] = useState<NotificationChannel['kind']>('gotify');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');

  const load = async () => {
    const res = await api.getSettings();
    setRetention(res.retention);
    setChannels(res.channels || []);
  };

  useEffect(() => {
    load();
  }, []);

  const addChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    await api.saveChannel({
      kind,
      name: name.trim(),
      enabled: true,
      config_json: JSON.stringify({ url: url.trim() }),
      events: ['firing', 'resolved', 'offline'],
    });
    setName('');
    setUrl('');
    load();
  };

  return (
    <div className="space-y-6 max-w-3xl">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Réglages</h1>
        <p className="text-sm text-zinc-500 mt-0.5">Apparence, politique de rétention SQLite et canaux de notification.</p>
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

      <Card className="p-5 space-y-4">
        <div>
          <h2 className="text-sm font-semibold flex items-center gap-2">
            <Bell className="h-4 w-4 text-violet-500" />
            Canaux de notification (Event Bus)
          </h2>
          <p className="text-xs text-zinc-500 mt-0.5">
            En v1, le notifier interne journalise et archive chaque alerte en base. Cette table est prête pour brancher Gotify, ntfy ou un Webhook.
          </p>
        </div>

        <form onSubmit={addChannel} className="grid grid-cols-1 sm:grid-cols-4 gap-2">
          <Select value={kind} onChange={(e) => setKind(e.target.value as NotificationChannel['kind'])}>
            <option value="gotify">Gotify</option>
            <option value="ntfy">ntfy</option>
            <option value="webhook">Webhook</option>
            <option value="log">Log interne</option>
          </Select>
          <Input placeholder="Nom (ex. Mon Gotify)" value={name} onChange={(e) => setName(e.target.value)} required />
          <Input placeholder="https://gotify.exemple.fr" value={url} onChange={(e) => setUrl(e.target.value)} />
          <Button type="submit" variant="primary">
            <Plus className="h-4 w-4" />
            Ajouter
          </Button>
        </form>

        <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800">
          {channels.map((c) => (
            <div key={c.id} className="py-3 flex items-center justify-between gap-2 text-sm">
              <div className="flex items-center gap-2">
                <Badge tone="accent">{c.kind}</Badge>
                <span className="font-medium">{c.name}</span>
              </div>
              <Button size="sm" variant="danger" onClick={async () => { await api.deleteChannel(c.id); load(); }}>
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
