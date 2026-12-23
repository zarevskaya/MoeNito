import React, { useState } from 'react';
import { Check, Copy, Shield, ShieldCheck, ShieldOff, Terminal, X } from 'lucide-react';
import type { Agent, Fail2banConfigParams } from '../lib/api';
import { Badge, Button, Card, Input } from './ui/Primitives';

function guessSSHPort(agent: Agent): number {
  const ports = agent.extensions?.security?.ports || [];
  const ssh = ports.find((p) => p.proto === 'tcp' && (p.port === 22 || p.service.toLowerCase().includes('ssh')));
  return ssh ? ssh.port : 22;
}

export function Fail2banModal({
  agent,
  busy,
  error,
  onClose,
  onSubmit,
}: {
  agent: Agent;
  busy: boolean;
  error?: string;
  onClose: () => void;
  onSubmit: (params: Fail2banConfigParams) => void;
}) {
  const hasUpdater = agent.capabilities?.includes('os_upgrade') ?? false;
  const f2b = agent.extensions?.security?.fail2ban;

  const [preset, setPreset] = useState<'balanced' | 'strict' | 'custom'>('balanced');
  const [sshPort, setSSHPort] = useState(() => guessSSHPort(agent));
  const [maxretry, setMaxretry] = useState(5);
  const [findtime, setFindtime] = useState(10);
  const [bantime, setBantime] = useState(60);
  const [ignoreLAN, setIgnoreLAN] = useState(true);
  const [extraIPs, setExtraIPs] = useState('');
  const [copiedCmd, setCopiedCmd] = useState(false);

  const installCmd = `curl -fsSL ${window.location.origin}/install-updater.sh | sudo sh`;

  const applyPreset = (p: 'balanced' | 'strict') => {
    setPreset(p);
    if (p === 'balanced') {
      setMaxretry(5);
      setFindtime(10);
      setBantime(60);
    } else {
      setMaxretry(3);
      setFindtime(10);
      setBantime(1440);
    }
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const parsedIPs = extraIPs
      .split(/[\s,;]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    onSubmit({
      enabled: true,
      ssh_port: sshPort,
      maxretry,
      findtime,
      bantime,
      ignore_lan: ignoreLAN,
      ignore_ips: parsedIPs.length > 0 ? parsedIPs : undefined,
    });
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <Card className="w-full max-w-lg max-h-[90vh] overflow-y-auto shadow-2xl">
        <div className="flex items-center justify-between px-5 py-4 border-b border-zinc-200 dark:border-zinc-800">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="h-8 w-8 rounded-lg bg-violet-500/15 text-violet-500 flex items-center justify-center shrink-0">
              <Shield className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <h3 className="text-sm font-semibold truncate">
                {f2b?.installed ? 'Configurer Fail2ban' : 'Installer & activer Fail2ban'} · {agent.name}
              </h3>
              <p className="text-[11px] text-zinc-500 truncate">
                Protection anti-bruteforce SSH via <span className="font-mono">/etc/fail2ban/jail.d/moenito.local</span>
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {!hasUpdater ? (
          <div className="p-5 space-y-4">
            <div className="rounded-xl border border-amber-500/35 bg-amber-500/5 p-4 space-y-2">
              <div className="text-xs font-semibold text-amber-600 dark:text-amber-300 flex items-center gap-2">
                <Terminal className="h-4 w-4" />
                Service hôte moenito-updater requis
              </div>
              <p className="text-xs text-zinc-500 leading-relaxed">
                Pour installer ou configurer Fail2ban en toute sécurité sans donner de privilèges root au conteneur agent,
                installez le micro-service <span className="font-mono">moenito-updater</span> sur ce serveur :
              </p>
              <div className="flex items-center gap-2 rounded-lg bg-zinc-950 text-zinc-200 px-3 py-2 font-mono text-[11px]">
                <span className="truncate flex-1">{installCmd}</span>
                <button
                  type="button"
                  onClick={() => {
                    void navigator.clipboard.writeText(installCmd);
                    setCopiedCmd(true);
                    setTimeout(() => setCopiedCmd(false), 2000);
                  }}
                  className="text-zinc-400 hover:text-white shrink-0"
                  title="Copier"
                >
                  {copiedCmd ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
                </button>
              </div>
            </div>
            <div className="flex justify-end">
              <Button variant="default" size="sm" onClick={onClose}>
                Fermer
              </Button>
            </div>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="p-5 space-y-4">
            {/* Profils rapides */}
            <div className="space-y-1.5">
              <label className="block text-xs font-medium text-zinc-500">Profil rapide</label>
              <div className="grid grid-cols-2 gap-2.5">
                <button
                  type="button"
                  onClick={() => applyPreset('balanced')}
                  className={`rounded-xl border p-3 text-left transition ${
                    preset === 'balanced'
                      ? 'border-violet-500 bg-violet-500/10'
                      : 'border-zinc-200 dark:border-zinc-800 hover:border-zinc-300 dark:hover:border-zinc-700'
                  }`}
                >
                  <div className="flex items-center justify-between gap-1">
                    <span className="text-xs font-semibold">Équilibré</span>
                    <Badge tone="accent">Recommandé</Badge>
                  </div>
                  <p className="text-[11px] text-zinc-500 mt-1">5 essais / 10 min → ban 1h</p>
                </button>
                <button
                  type="button"
                  onClick={() => applyPreset('strict')}
                  className={`rounded-xl border p-3 text-left transition ${
                    preset === 'strict'
                      ? 'border-violet-500 bg-violet-500/10'
                      : 'border-zinc-200 dark:border-zinc-800 hover:border-zinc-300 dark:hover:border-zinc-700'
                  }`}
                >
                  <div className="text-xs font-semibold">Strict</div>
                  <p className="text-[11px] text-zinc-500 mt-1">3 essais / 10 min → ban 24h</p>
                </button>
              </div>
            </div>

            {/* Paramètres détaillés */}
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Port SSH</label>
                <Input
                  type="number"
                  min={1}
                  max={65535}
                  value={sshPort}
                  onChange={(e) => setSSHPort(Math.max(1, Math.min(65535, Number(e.target.value) || 22)))}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Tentatives max (maxretry)</label>
                <Input
                  type="number"
                  min={2}
                  max={20}
                  value={maxretry}
                  onChange={(e) => {
                    setPreset('custom');
                    setMaxretry(Math.max(2, Math.min(20, Number(e.target.value) || 5)));
                  }}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Fenêtre d’analyse (min)</label>
                <Input
                  type="number"
                  min={1}
                  max={1440}
                  value={findtime}
                  onChange={(e) => {
                    setPreset('custom');
                    setFindtime(Math.max(1, Math.min(1440, Number(e.target.value) || 10)));
                  }}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-500 mb-1">Durée du ban (min)</label>
                <Input
                  type="number"
                  min={5}
                  max={43200}
                  value={bantime}
                  onChange={(e) => {
                    setPreset('custom');
                    setBantime(Math.max(5, Math.min(43200, Number(e.target.value) || 60)));
                  }}
                  required
                />
              </div>
            </div>

            {/* Anti auto-ban */}
            <label className="flex items-start gap-2.5 rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-3 cursor-pointer">
              <input
                type="checkbox"
                checked={ignoreLAN}
                onChange={(e) => setIgnoreLAN(e.target.checked)}
                className="mt-0.5 rounded accent-emerald-600"
              />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-emerald-600 dark:text-emerald-400">
                  Protéger mon réseau local (anti-auto-bannissement)
                </div>
                <p className="text-[11px] text-zinc-500 mt-0.5">
                  Ajoute automatiquement <span className="font-mono">127.0.0.1/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16</span> dans <span className="font-mono">ignoreip</span>.
                </p>
              </div>
            </label>

            <div>
              <label className="block text-xs font-medium text-zinc-500 mb-1">
                IPs ou sous-réseaux supplémentaires à ignorer (optionnel)
              </label>
              <Input
                placeholder="Ex. 100.64.0.0/10, 203.0.113.42"
                value={extraIPs}
                onChange={(e) => setExtraIPs(e.target.value)}
              />
            </div>

            {error && (
              <div className="rounded-xl border border-red-500/40 bg-red-500/10 px-3.5 py-2.5 text-xs text-red-500">
                {error}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-zinc-200 dark:border-zinc-800">
              <div>
                {f2b?.active && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    className="text-red-500 hover:text-red-400"
                    onClick={() => onSubmit({ enabled: false, ignore_lan: true })}
                  >
                    <ShieldOff className="h-3.5 w-3.5" />
                    Désactiver Fail2ban
                  </Button>
                )}
              </div>
              <div className="flex items-center gap-2">
                <Button type="button" variant="default" size="sm" onClick={onClose}>
                  Annuler
                </Button>
                <Button type="submit" variant="primary" size="sm" disabled={busy}>
                  <ShieldCheck className="h-3.5 w-3.5" />
                  {f2b?.installed ? 'Appliquer & redémarrer' : 'Installer & activer'}
                </Button>
              </div>
            </div>
          </form>
        )}
      </Card>
    </div>
  );
}
