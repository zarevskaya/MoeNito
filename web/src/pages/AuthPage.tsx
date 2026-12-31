import React, { useState } from 'react';
import { Lock } from 'lucide-react';
import { api } from '../lib/api';
import { Button, Card, Input } from '../components/ui/Primitives';

export function AuthPage({
  needsSetup,
  setupCodeRequired = false,
  oidcEnabled = false,
  oidcProviderName = 'SSO',
  onSuccess,
}: {
  needsSetup: boolean;
  setupCodeRequired?: boolean;
  oidcEnabled?: boolean;
  oidcProviderName?: string;
  onSuccess: () => void;
}) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [setupCode, setSetupCode] = useState('');
  const [totpRequired, setTotpRequired] = useState(false);
  const [totpCode, setTotpCode] = useState('');
  const [error, setError] = useState(() => {
    if (typeof window === 'undefined') return '';
    const params = new URLSearchParams(window.location.search);
    const oidcErr = params.get('oidc_error');
    if (oidcErr) {
      params.delete('oidc_error');
      const next = params.toString();
      window.history.replaceState({}, '', window.location.pathname + (next ? `?${next}` : ''));
      return oidcErr;
    }
    return '';
  });
  const [loading, setLoading] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (needsSetup && password !== confirm) {
      setError('Les mots de passe ne correspondent pas.');
      return;
    }
    setLoading(true);
    try {
      if (needsSetup) {
        await api.setup(username, password, setupCodeRequired ? setupCode : undefined);
      } else {
        await api.login(username, password, totpRequired ? totpCode : undefined);
      }
      onSuccess();
    } catch (err) {
      const e2 = err as Error & { totpRequired?: boolean };
      if (e2.totpRequired) {
        setTotpRequired(true);
      }
      setError(e2.message || 'Erreur d’authentification');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4 bg-zinc-50 dark:bg-zinc-950">
      <Card className="w-full max-w-md p-6 sm:p-8 shadow-2xl">
        <div className="flex flex-col items-center text-center mb-6">
          <img src="/icon.svg" alt="MoeNito" className="h-12 w-12 rounded-xl mb-3" />
          <h1 className="text-xl font-bold tracking-tight">MoeNito</h1>
          <p className="text-sm text-zinc-500 mt-1">
            {needsSetup
              ? 'Créez votre compte administrateur unique pour démarrer.'
              : 'Connectez-vous pour accéder à vos serveurs.'}
          </p>
        </div>

        <form onSubmit={submit} className="space-y-4">
          {needsSetup && setupCodeRequired && (
            <div>
              <label className="block text-xs font-medium text-zinc-500 mb-1.5">
                Code d’installation <span className="text-zinc-400">(affiché dans les logs Docker)</span>
              </label>
              <Input
                placeholder="XXXX-XXXX"
                value={setupCode}
                onChange={(e) => setSetupCode(e.target.value.toUpperCase())}
                required
                autoFocus
                autoComplete="off"
                className="font-mono tracking-wider"
              />
            </div>
          )}
          <div>
            <label className="block text-xs font-medium text-zinc-500 mb-1.5">Identifiant</label>
            <Input
              placeholder="Nom d’utilisateur"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
              autoComplete="username"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-zinc-500 mb-1.5">
              Mot de passe {needsSetup && <span className="text-zinc-400">(10 caractères min.)</span>}
            </label>
            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              minLength={needsSetup ? 10 : 1}
              autoComplete={needsSetup ? 'new-password' : 'current-password'}
            />
          </div>
          {needsSetup && (
            <div>
              <label className="block text-xs font-medium text-zinc-500 mb-1.5">Confirmer le mot de passe</label>
              <Input type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required autoComplete="new-password" />
            </div>
          )}
          {!needsSetup && totpRequired && (
            <div>
              <label className="block text-xs font-medium text-zinc-500 mb-1.5">Code 2FA (6 chiffres ou code de secours)</label>
              <Input
                maxLength={16}
                placeholder="123456 ou XXXX-XXXX"
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value.toUpperCase().replace(/[^0-9A-Z-]/g, '').slice(0, 16))}
                required
                autoFocus
                autoComplete="one-time-code"
                className="font-mono"
              />
            </div>
          )}

          {error && <p className="text-xs text-red-500">{error}</p>}

          <Button type="submit" variant="primary" disabled={loading} className="w-full h-10">
            <Lock className="h-4 w-4" />
            {loading ? 'Veuillez patienter…' : needsSetup ? 'Initialiser MoeNito' : 'Connexion'}
          </Button>

          {!needsSetup && oidcEnabled && (
            <div className="pt-2 border-t border-zinc-200/70 dark:border-zinc-800">
              <a
                href="/api/v1/auth/oidc/login"
                className="w-full h-10 inline-flex items-center justify-center gap-2 rounded-lg border border-zinc-300 dark:border-zinc-700 hover:bg-zinc-100 dark:hover:bg-zinc-800 text-sm font-medium transition"
              >
                Se connecter avec {oidcProviderName || 'SSO'}
              </a>
            </div>
          )}
        </form>
      </Card>
    </div>
  );
}
