import React, { useEffect, useState } from 'react';
import { Check, Copy, KeyRound, ShieldCheck } from 'lucide-react';
import { api, type OIDCConfig } from '../../lib/api';
import { Button, Card, Input } from '../ui/Primitives';

export function OIDCCard() {
  const [cfg, setCfg] = useState<OIDCConfig>({
    enabled: false,
    provider_name: 'SSO',
    issuer_url: '',
    client_id: '',
    has_secret: false,
    allowed_emails: '',
    scopes: 'openid email profile',
  });
  const [clientSecret, setClientSecret] = useState('');
  const [redirectURI, setRedirectURI] = useState('');
  const [copied, setCopied] = useState(false);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  useEffect(() => {
    void api
      .getOIDCConfig()
      .then((res) => {
        setCfg(res.config);
        setRedirectURI(res.redirect_uri);
      })
      .catch(() => {});
  }, []);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setFeedback(null);
    try {
      const res = await api.updateOIDCConfig({
        enabled: cfg.enabled,
        provider_name: cfg.provider_name,
        issuer_url: cfg.issuer_url,
        client_id: cfg.client_id,
        client_secret: clientSecret.trim() || undefined,
        allowed_emails: cfg.allowed_emails,
        scopes: cfg.scopes,
      });
      setCfg(res.config);
      setClientSecret('');
      setFeedback({ type: 'ok', text: 'Configuration SSO / OIDC enregistrée.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Enregistrement impossible' });
    } finally {
      setSaving(false);
    }
  };

  const copyRedirect = async () => {
    if (!redirectURI) return;
    await navigator.clipboard.writeText(redirectURI);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <Card className="p-5 space-y-4">
      <div className="flex items-center gap-3">
        <div className="h-9 w-9 rounded-xl bg-violet-500/10 text-violet-500 flex items-center justify-center shrink-0">
          <ShieldCheck className="h-4 w-4" />
        </div>
        <div>
          <h2 className="text-sm font-semibold">Authentification SSO / OIDC</h2>
          <p className="text-xs text-zinc-500">
            Connectez MoeNito à Authelia, Authentik, Pocket ID ou Keycloak (PKCE S256 + vérification JWKS).
          </p>
        </div>
      </div>

      {redirectURI && (
        <div className="rounded-xl border border-zinc-200/70 dark:border-zinc-800 bg-zinc-50/70 dark:bg-zinc-900/50 p-3 space-y-1 text-xs">
          <div className="text-[11px] text-zinc-500">URI de redirection (Callback URL) à déclarer dans votre fournisseur OIDC :</div>
          <div className="flex items-center gap-2">
            <code className="flex-1 font-mono text-[11px] break-all">{redirectURI}</code>
            <Button type="button" size="sm" variant="default" onClick={() => void copyRedirect()}>
              {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? 'Copié' : 'Copier'}
            </Button>
          </div>
        </div>
      )}

      <form onSubmit={save} className="space-y-3">
        <label className="flex items-center gap-2 text-xs font-medium cursor-pointer">
          <input
            type="checkbox"
            checked={cfg.enabled}
            onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })}
          />
          Activer la connexion SSO / OIDC sur l’écran de connexion
        </label>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Nom du fournisseur (bouton)</label>
            <Input
              value={cfg.provider_name}
              onChange={(e) => setCfg({ ...cfg, provider_name: e.target.value })}
              placeholder="Authelia / Authentik / Pocket ID"
            />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Issuer URL</label>
            <Input
              type="url"
              value={cfg.issuer_url}
              onChange={(e) => setCfg({ ...cfg, issuer_url: e.target.value })}
              placeholder="https://auth.exemple.fr"
              required={cfg.enabled}
            />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1">Client ID</label>
            <Input
              value={cfg.client_id}
              onChange={(e) => setCfg({ ...cfg, client_id: e.target.value })}
              placeholder="moenito"
              required={cfg.enabled}
            />
          </div>
          <div>
            <label className="block text-xs text-zinc-500 mb-1 flex items-center gap-1">
              <KeyRound className="h-3 w-3" /> Client Secret (chiffré AES-256, optionnel si PKCE public)
            </label>
            <Input
              type="password"
              value={clientSecret}
              onChange={(e) => setClientSecret(e.target.value)}
              placeholder={cfg.has_secret ? '•••••••• (laisser vide pour conserver)' : 'Secret client OIDC'}
            />
          </div>
          <div className="sm:col-span-2">
            <label className="block text-xs text-zinc-500 mb-1">
              Emails ou identifiants (<code>sub</code>) autorisés à administrer MoeNito (obligatoire, séparés par virgule)
            </label>
            <Input
              value={cfg.allowed_emails}
              onChange={(e) => setCfg({ ...cfg, allowed_emails: e.target.value })}
              placeholder="admin@exemple.fr"
              required={cfg.enabled}
            />
          </div>
        </div>

        {feedback && (
          <p className={`text-xs ${feedback.type === 'ok' ? 'text-emerald-500' : 'text-red-500'}`}>{feedback.text}</p>
        )}

        <Button type="submit" size="sm" variant="primary" disabled={saving}>
          {saving ? 'Enregistrement…' : 'Enregistrer OIDC'}
        </Button>
      </form>
    </Card>
  );
}
