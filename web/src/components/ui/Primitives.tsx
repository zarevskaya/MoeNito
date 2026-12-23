import React from 'react';

export function Card({ className = '', children, onClick }: { className?: string; children: React.ReactNode; onClick?: () => void }) {
  return (
    <div
      onClick={onClick}
      className={`rounded-xl border border-zinc-200/80 bg-white/80 dark:border-zinc-800/90 dark:bg-zinc-900/70 backdrop-blur-sm ${onClick ? 'cursor-pointer transition hover:border-violet-500/40' : ''} ${className}`}
    >
      {children}
    </div>
  );
}

export function Button({
  variant = 'default',
  size = 'md',
  className = '',
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'default' | 'primary' | 'danger' | 'ghost';
  size?: 'sm' | 'md';
}) {
  const v = {
    default: 'border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 hover:bg-zinc-100 dark:hover:bg-zinc-800 text-zinc-900 dark:text-zinc-100',
    primary: 'bg-violet-600 hover:bg-violet-500 text-white border border-violet-500/50',
    danger: 'bg-red-500/15 hover:bg-red-500/25 text-red-500 dark:text-red-400 border border-red-500/30',
    ghost: 'hover:bg-zinc-200/60 dark:hover:bg-zinc-800/70 text-zinc-600 dark:text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-100',
  }[variant];
  const s = size === 'sm' ? 'h-8 px-3 text-xs gap-1.5' : 'h-9 px-3.5 text-sm gap-2';
  return (
    <button
      {...props}
      className={`inline-flex items-center justify-center rounded-lg font-medium transition disabled:opacity-50 disabled:pointer-events-none ${v} ${s} ${className}`}
    />
  );
}

export function Badge({
  tone = 'neutral',
  className = '',
  children,
}: {
  tone?: 'neutral' | 'ok' | 'warn' | 'err' | 'accent';
  className?: string;
  children: React.ReactNode;
}) {
  const t = {
    neutral: 'bg-zinc-100 text-zinc-700 border-zinc-200 dark:bg-zinc-800/80 dark:text-zinc-300 dark:border-zinc-700/70',
    ok: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
    warn: 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/25',
    err: 'bg-red-500/10 text-red-600 dark:text-red-400 border-red-500/25',
    accent: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/25',
  }[tone];
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium ${t} ${className}`}>
      {children}
    </span>
  );
}

export function ProgressBar({ value, className = '' }: { value: number; className?: string }) {
  const clamped = Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0));
  const color = clamped >= 90 ? 'bg-red-500' : clamped >= 75 ? 'bg-amber-500' : 'bg-gradient-to-r from-violet-500 to-cyan-400';
  return (
    <div className={`h-1.5 w-full overflow-hidden rounded-full bg-zinc-200 dark:bg-zinc-800 ${className}`}>
      <div className={`h-full rounded-full transition-all duration-300 ${color}`} style={{ width: `${clamped}%` }} />
    </div>
  );
}

export function Input({ className = '', ...props }: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...props}
      className={`h-9 w-full rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-950 px-3 text-sm text-zinc-900 dark:text-zinc-100 placeholder:text-zinc-400 dark:placeholder:text-zinc-500 focus:border-violet-500 focus:outline-none ${className}`}
    />
  );
}

export function Select({ className = '', ...props }: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      {...props}
      className={`h-9 rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-950 px-3 text-sm text-zinc-900 dark:text-zinc-100 focus:border-violet-500 focus:outline-none ${className}`}
    />
  );
}
