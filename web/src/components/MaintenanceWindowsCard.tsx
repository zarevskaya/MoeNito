import React, { useCallback, useEffect, useState } from 'react';
import { CalendarClock, Plus, Trash2, X } from 'lucide-react';
import { api, type Agent, type MaintenanceWindow } from '../lib/api';
import { Badge, Button, Card, Input, Select } from './ui/Primitives';

const DAY_LABELS: { d: number; short: string }[] = [
  { d: 1, short: 'Lun' },
  { d: 2, short: 'Mar' },
  { d: 3, short: 'Mer' },
  { d: 4, short: 'Jeu' },
  { d: 5, short: 'Ven' },
  { d: 6, short: 'Sam' },
  { d: 0, short: 'Dim' },
];

export function MaintenanceWindowsCard({ agents }: { agents: Agent[] }) {
  const [windows, setWindows] = useState<MaintenanceWindow[]>([]);
  const [showForm, setShowForm] = useState(false);
  const [name, setName] = useState('');
  const [scope, setScope] = useState<'all' | 'agent' | 'tag'>('all');
  const [agentId, setAgentId] = useState('');
  const [targetTag, setTargetTag] = useState('');
  const [days, setDays] = useState<number[]>([0, 1, 2, 3, 4, 5, 6]);
  const [startTime, setStartTime] = useState('02:00');
  const [endTime, setEndTime] = useState('04:00');
  const [timezone, setTimezone] = useState(() => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC');
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const res = await api.listMaintenanceWindows();
      setWindows(res.windows || []);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const toggleDay = (d: number) => {
    setDays((cur) => (cur.includes(d) ? cur.filter((x) => x !== d) : [...cur, d].sort()));
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (days.length === 0) {
      setError('Sélectionnez au moins un jour.');
      return;
    }
    try {
      await api.createMaintenanceWindow({
        name: name.trim(),
        agent_id: scope === 'agent' && agentId ? agentId : null,
        target_tag: scope === 'tag' ? targetTag.trim() : '',
        days_of_week: days.join(','),
        start_time: startTime,
        end_time: endTime,
        timezone: timezone.trim() || 'UTC',
      });
      setName('');
      setShowForm(false);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Création impossible');
    }
  };

  const toggleEnabled = async (w: MaintenanceWindow) => {
    try {
      await api.updateMaintenanceWindow(w.id, {
        name: w.name,
        agent_id: w.agent_id ?? null,
        target_tag: w.target_tag || '',
        days_of_week: w.days_of_week,
        start_time: w.start_time,
        end_time: w.end_time,
        timezone: w.timezone,
        enabled: !w.enabled,
      });
      await load();
    } catch {
      // ignore
    }
  };

  const remove = async (id: string) => {
    try {
      await api.deleteMaintenanceWindow(id);
      await load();
    } catch {
      // ignore
    }
  };

  const formatDays = (raw: string) => {
    const set = new Set(raw.split(',').map((s) => Number(s.trim())));
    if (set.size === 7) return 'Tous les jours';
    return DAY_LABELS.filter((x) => set.has(x.d))
      .map((x) => x.short)
      .join(', ');
  };

  return (
    <Card className="p-4 sm:p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold flex items-center gap-2">
            <CalendarClock className="h-4 w-4 text-violet-500" />
            Maintenances planifiées ({windows.length})
          </h2>
          <p className="text-xs text-zinc-500 mt-0.5">
            Mettez automatiquement les alertes en silence pendant vos plages récurrentes (ex. sauvegardes nocturnes).
          </p>
        </div>
        <Button size="sm" variant={showForm ? 'ghost' : 'primary'} onClick={() => setShowForm((v) => !v)}>
          {showForm ? <X className="h-3.5 w-3.5" /> : <Plus className="h-3.5 w-3.5" />}
          {showForm ? 'Fermer' : 'Planifier une fenêtre'}
        </Button>
      </div>

      {error && (
        <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-500">{error}</div>
      )}

      {showForm && (
        <form onSubmit={create} className="rounded-xl border border-zinc-200/70 dark:border-zinc-800 p-3.5 space-y-3 bg-zinc-50/50 dark:bg-zinc-900/40">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div>
              <label className="block text-[11px] text-zinc-500 mb-1">Nom</label>
              <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Ex. Backup nocturne" required />
            </div>
            <div>
              <label className="block text-[11px] text-zinc-500 mb-1">Cible</label>
              <Select value={scope} onChange={(e) => setScope(e.target.value as 'all' | 'agent' | 'tag')}>
                <option value="all">Tous les serveurs</option>
                <option value="agent">Un serveur précis</option>
                <option value="tag">Serveurs par tag</option>
              </Select>
            </div>
            {scope === 'agent' && (
              <div>
                <label className="block text-[11px] text-zinc-500 mb-1">Serveur</label>
                <Select value={agentId} onChange={(e) => setAgentId(e.target.value)} required>
                  <option value="">Choisir…</option>
                  {agents.map((a) => (
                    <option key={a.id} value={a.id}>{a.name}</option>
                  ))}
                </Select>
              </div>
            )}
            {scope === 'tag' && (
              <div>
                <label className="block text-[11px] text-zinc-500 mb-1">Tag</label>
                <Input value={targetTag} onChange={(e) => setTargetTag(e.target.value)} placeholder="Ex. backup" required />
              </div>
            )}
            <div>
              <label className="block text-[11px] text-zinc-500 mb-1">Fuseau horaire</label>
              <Input value={timezone} onChange={(e) => setTimezone(e.target.value)} placeholder="Europe/Paris ou UTC" />
            </div>
          </div>

          <div className="flex flex-wrap items-end gap-3">
            <div>
              <label className="block text-[11px] text-zinc-500 mb-1">Début</label>
              <Input type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} required />
            </div>
            <div>
              <label className="block text-[11px] text-zinc-500 mb-1">Fin</label>
              <Input type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} required />
            </div>
            <div className="flex-1 min-w-[200px]">
              <label className="block text-[11px] text-zinc-500 mb-1">Jours actifs</label>
              <div className="flex flex-wrap gap-1">
                {DAY_LABELS.map((item) => {
                  const active = days.includes(item.d);
                  return (
                    <button
                      key={item.d}
                      type="button"
                      onClick={() => toggleDay(item.d)}
                      className={`px-2 py-1 rounded-md text-xs font-medium border transition ${
                        active
                          ? 'bg-violet-500 text-white border-violet-500'
                          : 'border-zinc-300 dark:border-zinc-700 text-zinc-500 hover:bg-zinc-100 dark:hover:bg-zinc-800'
                      }`}
                    >
                      {item.short}
                    </button>
                  );
                })}
              </div>
            </div>
            <Button type="submit" size="sm" variant="primary">
              Enregistrer
            </Button>
          </div>
        </form>
      )}

      {windows.length === 0 ? (
        <p className="text-xs text-zinc-500 text-center py-3">Aucune maintenance planifiée.</p>
      ) : (
        <div className="divide-y divide-zinc-200/70 dark:divide-zinc-800 rounded-xl border border-zinc-200/70 dark:border-zinc-800">
          {windows.map((w) => {
            const agName = w.agent_id ? agents.find((a) => a.id === w.agent_id)?.name || w.agent_id : null;
            return (
              <div key={w.id} className={`px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs ${w.enabled ? '' : 'opacity-60'}`}>
                <div className="space-y-0.5">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold">{w.name}</span>
                    <Badge tone="neutral">
                      {agName ? agName : w.target_tag ? `Tag : ${w.target_tag}` : 'Tous les serveurs'}
                    </Badge>
                    <span className="font-mono text-zinc-500">
                      {w.start_time} – {w.end_time} ({w.timezone})
                    </span>
                  </div>
                  <div className="text-[11px] text-zinc-500">{formatDays(w.days_of_week)}</div>
                </div>
                <div className="flex items-center gap-1.5">
                  <Button size="sm" variant={w.enabled ? 'default' : 'ghost'} onClick={() => void toggleEnabled(w)}>
                    {w.enabled ? 'Active' : 'En pause'}
                  </Button>
                  <Button size="sm" variant="danger" title="Supprimer" onClick={() => void remove(w.id)}>
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
