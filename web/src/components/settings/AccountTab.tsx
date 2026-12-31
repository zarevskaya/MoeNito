import React, { useState } from 'react';
import { Check, Copy, Lock, Smartphone } from 'lucide-react';
import { api } from '../../lib/api';
import { Badge, Button, Card, Input } from '../ui/Primitives';
import { OIDCCard } from './OIDCCard';

export function AccountTab({
  totpEnabled,
  onTotpChange,
}: {
  totpEnabled: boolean;
  onTotpChange: (enabled: boolean) => void;
}) {
  const [curPwd, setCurPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [confirmPwd, setConfirmPwd] = useState('');
  const [pwdBusy, setPwdBusy] = useState(false);
  const [pwdMsg, setPwdMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const [totpSetup, setTotpSetup] = useState<{ secret: string; uri: string } | null>(null);
  const [totpCode, setTotpCode] = useState('');
  const [totpDisablePwd, setTotpDisablePwd] = useState('');
  const [totpBusy, setTotpBusy] = useState(false);
  const [totpMsg, setTotpMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);
  const [copiedSecret, setCopiedSecret] = useState(false);
  const [backupCodes, setBackupCodes] = useState<string[] | null>(null);
  const [copiedBackups, setCopiedBackups] = useState(false);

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
      const res = await api.totpEnable(totpCode);
      onTotpChange(true);
      setTotpSetup(null);
      setTotpCode('');
      setBackupCodes(res.backup_codes && res.backup_codes.length > 0 ? res.backup_codes : null);
      setTotpMsg({ type: 'ok', text: 'Double authentification (2FA TOTP) activée ! Conservez bien vos codes de secours ci-dessous.' });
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
      onTotpChange(false);
      setTotpDisablePwd('');
      setTotpMsg({ type: 'ok', text: 'Double authentification désactivée.' });
    } catch (err) {
      setTotpMsg({ type: 'err', text: err instanceof Error ? err.message : 'Mot de passe incorrect' });
    } finally {
      setTotpBusy(false);
    }
  };

  return (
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

        {backupCodes && backupCodes.length > 0 && (
          <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs font-medium text-amber-700 dark:text-amber-300">
                Codes de secours 2FA (affichés une seule fois — chaque code est utilisable une seule fois) :
              </p>
              <Button
                type="button"
                variant="default"
                size="sm"
                onClick={() => {
                  void navigator.clipboard.writeText(backupCodes.join('\n'));
                  setCopiedBackups(true);
                  setTimeout(() => setCopiedBackups(false), 2000);
                }}
              >
                {copiedBackups ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                {copiedBackups ? 'Copié' : 'Copier tous les codes'}
              </Button>
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
              {backupCodes.map((c) => (
                <div key={c} className="rounded-lg bg-zinc-950 text-zinc-100 px-2.5 py-1.5 text-center font-mono text-xs select-all">
                  {c}
                </div>
              ))}
            </div>
          </div>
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

      <OIDCCard />
    </div>
  );
}
