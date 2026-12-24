import React, { useRef, useState } from 'react';
import { Database, Download, Lock, Upload } from 'lucide-react';
import { api } from '../../lib/api';
import { Button, Card, Input } from '../ui/Primitives';

export function SystemBackupTab({
  retention,
  version,
  onReload,
  onConfigImported,
}: {
  retention: { raw_hours: number; '5m_days': number; '1h_days': number };
  version: string;
  onReload: () => Promise<void>;
  onConfigImported?: () => void;
}) {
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

  return (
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
                await onReload();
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
  );
}
