import React from 'react';
import { Activity, ArrowUpCircle, Bell, Globe, LogOut, Moon, ScrollText, Server, Settings, Sun } from 'lucide-react';

export type NavKey = 'dashboard' | 'updates' | 'nodes' | 'logs' | 'alerts' | 'probes' | 'settings';

const NAV_ITEMS: { key: NavKey; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { key: 'dashboard', label: 'Tableau de bord', icon: Activity },
  { key: 'updates', label: 'Mises à jour', icon: ArrowUpCircle },
  { key: 'nodes', label: 'Nœuds', icon: Server },
  { key: 'logs', label: 'Logs', icon: ScrollText },
  { key: 'alerts', label: 'Alertes', icon: Bell },
  { key: 'probes', label: 'Sondes', icon: Globe },
  { key: 'settings', label: 'Paramètres', icon: Settings },
];

export function AppShell({
  active,
  onNav,
  dark,
  onToggleTheme,
  onLogout,
  version,
  instanceName,
  firingCount,
  updatesCount,
  children,
}: {
  active: NavKey;
  onNav: (k: NavKey) => void;
  dark: boolean;
  onToggleTheme: () => void;
  onLogout: () => void;
  version: string;
  instanceName: string;
  firingCount: number;
  updatesCount: number;
  children: React.ReactNode;
}) {
  const brand = instanceName.trim() || 'MoeNito';
  return (
    <div className="min-h-screen flex flex-col md:flex-row bg-zinc-50 dark:bg-zinc-950 text-zinc-900 dark:text-zinc-100">
      {/* Sidebar Desktop */}
      <aside className="hidden md:flex md:w-60 md:flex-col md:fixed md:inset-y-0 border-r border-zinc-200/80 dark:border-zinc-800/80 bg-white/95 dark:bg-zinc-950/95">
        <div className="flex items-center gap-2.5 px-5 py-5">
          <img src="/icon.svg" alt="MoeNito" className="h-8 w-8 rounded-lg" />
          <div className="min-w-0">
            <div className="font-bold tracking-tight text-base truncate">{brand}</div>
            <p className="text-[11px] text-zinc-500 truncate">Monitoring serveur</p>
          </div>
        </div>

        <nav className="flex-1 px-3 space-y-1">
          {NAV_ITEMS.map(({ key, label, icon: Icon }) => {
            const on = active === key;
            return (
              <button
                key={key}
                type="button"
                onClick={() => onNav(key)}
                className={`relative w-full flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition ${
                  on
                    ? 'bg-zinc-900/5 dark:bg-white/[0.075] text-zinc-900 dark:text-zinc-100 font-semibold'
                    : 'text-zinc-600 dark:text-zinc-400 hover:bg-zinc-900/[0.04] dark:hover:bg-white/[0.04] hover:text-zinc-900 dark:hover:text-zinc-100 font-medium'
                }`}
              >
                {on && <span className="absolute left-1 top-1/2 -translate-y-1/2 h-4 w-0.5 rounded-full bg-violet-500" />}
                <Icon className={`h-4 w-4 shrink-0 ${on ? 'text-violet-500' : ''}`} />
                <span className="truncate">{label}</span>
                {key === 'alerts' && firingCount > 0 && (
                  <span className="ml-auto rounded-full bg-red-500/20 text-red-500 px-2 py-0.5 text-[11px] font-semibold">
                    {firingCount}
                  </span>
                )}
                {key === 'updates' && updatesCount > 0 && (
                  <span className="ml-auto rounded-full bg-amber-500/20 text-amber-500 px-2 py-0.5 text-[11px] font-semibold">
                    {updatesCount}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        <div className="p-3 border-t border-zinc-200/80 dark:border-zinc-800/80 space-y-2">
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={onToggleTheme}
              className="flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs text-zinc-600 dark:text-zinc-400 hover:bg-zinc-200/60 dark:hover:bg-zinc-800/80"
            >
              {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
              {dark ? 'Clair' : 'Sombre'}
            </button>
            <button
              type="button"
              onClick={onLogout}
              title="Se déconnecter"
              className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs text-zinc-600 dark:text-zinc-400 hover:text-red-500 hover:bg-red-500/10"
            >
              <LogOut className="h-4 w-4" />
              Sortir
            </button>
          </div>
          <div className="text-center font-mono text-[10px] text-zinc-400 dark:text-zinc-600">v{version}</div>
        </div>
      </aside>

      {/* Topbar Mobile */}
      <header className="md:hidden sticky top-0 z-20 flex items-center justify-between px-4 py-3 border-b border-zinc-200/80 dark:border-zinc-800/80 bg-white/95 dark:bg-zinc-950/95">
        <div className="flex items-center gap-2 min-w-0">
          <img src="/icon.svg" alt={brand} className="h-7 w-7 rounded-lg shrink-0" />
          <span className="font-bold tracking-tight truncate">{brand}</span>
        </div>
        <div className="flex items-center gap-1">
          <button type="button" onClick={onToggleTheme} aria-label="Changer le thème" className="p-2 rounded-lg text-zinc-500 hover:bg-zinc-200/60 dark:hover:bg-zinc-800">
            {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </button>
          <button type="button" onClick={onLogout} aria-label="Se déconnecter" className="p-2 rounded-lg text-zinc-500 hover:text-red-500">
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Contenu principal */}
      <main className="flex-1 md:pl-60 pb-20 md:pb-8 min-w-0">
        <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8 py-5 sm:py-7 min-w-0">
          {children}
        </div>
      </main>

      {/* Bottom Bar Mobile */}
      <nav className="md:hidden fixed bottom-0 inset-x-0 z-20 border-t border-zinc-200/80 dark:border-zinc-800/80 bg-white/95 dark:bg-zinc-950/95 grid grid-cols-6 px-1 py-1.5">
        {NAV_ITEMS.map(({ key, label, icon: Icon }) => {
          const on = active === key;
          return (
            <button
              key={key}
              type="button"
              onClick={() => onNav(key)}
              className={`relative flex flex-col items-center justify-center gap-0.5 py-1 rounded-lg text-[10px] font-medium ${
                on ? 'text-violet-500' : 'text-zinc-500'
              }`}
            >
              <Icon className="h-5 w-5" />
              <span className="truncate max-w-full">{label.split(' ')[0]}</span>
              {key === 'alerts' && firingCount > 0 && (
                <span className="absolute top-0.5 right-3 h-2 w-2 rounded-full bg-red-500" />
              )}
              {key === 'updates' && updatesCount > 0 && (
                <span className="absolute top-0.5 right-3 h-2 w-2 rounded-full bg-amber-500" />
              )}
            </button>
          );
        })}
      </nav>
    </div>
  );
}
