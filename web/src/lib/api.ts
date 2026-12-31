export interface DiskStat {
  mount: string;
  fs: string;
  total: number;
  used: number;
  used_pct: number;
}

export interface SystemMetrics {
  cpu_pct: number;
  mem_used: number;
  mem_total: number;
  mem_pct: number;
  swap_used: number;
  swap_total: number;
  load_1: number;
  load_5: number;
  load_15: number;
  uptime_sec: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_read_bps: number;
  disk_write_bps: number;
  disk_used_pct: number;
  disks?: DiskStat[];
}

export interface ContainerStat {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  health?: string;
  cpu_pct: number;
  mem_used: number;
  mem_limit: number;
  net_rx_bps: number;
  net_tx_bps: number;
  started_at: number;
}

export interface OSUpdatesInfo {
  available: number;
  security: number;
  autoremovable?: number;
  reboot_required: boolean;
  reboot_packages?: string[];
  manager: string;
  checked_at: number;
  packages?: string[];
}

export interface OSUpdateJob {
  id: string;
  agent_id: string;
  action: 'os_check' | 'os_upgrade' | 'os_reboot' | 'os_autoremove' | 'fail2ban_configure';
  status: 'running' | 'ok' | 'error';
  logs: string;
  error: string;
  started_at: number;
  finished_at?: number;
}

export type LogCategory = 'overview' | 'system' | 'security' | 'packages' | 'services';
export type LogLevel = 'crit' | 'err' | 'warn' | 'info' | 'debug';

export interface LogSource {
  id: string;
  name: string;
  category: LogCategory;
  kind: 'file' | 'journal' | 'aggregate' | 'hub';
  path?: string;
  description?: string;
  size_bytes?: number;
  modified_at?: number;
}

export interface LogEntry {
  ts?: string;
  level: LogLevel;
  service?: string;
  source?: string;
  message: string;
  raw?: string;
}

export interface LogSourcesResponse {
  journal_enabled: boolean;
  sources: LogSource[];
  collected_at: number;
}

export interface LogReadResponse {
  source_id: string;
  journal_enabled: boolean;
  entries: LogEntry[];
  total_matched: number;
  truncated: boolean;
  collected_at: number;
}

export interface Fail2banInfo {
  installed: boolean;
  active: boolean;
  status: 'active' | 'inactive' | 'not_installed';
  jails?: string[];
}

export interface Fail2banConfigParams {
  enabled: boolean;
  ssh_port?: number;
  maxretry?: number;
  findtime?: number;
  bantime?: number;
  ignore_lan: boolean;
  ignore_ips?: string[];
}

export interface FirewallRule {
  action: 'allow' | 'deny' | 'reject' | 'limit';
  port: string;
  proto: 'tcp' | 'udp' | 'any';
  source?: string;
  comment?: string;
}

export interface FirewallInfo {
  detected: boolean;
  active: boolean;
  backend: 'ufw' | 'firewalld' | 'nftables' | 'iptables' | 'none';
  status: 'active' | 'inactive' | 'not_installed';
  default_input: string;
  default_output: string;
  rules?: FirewallRule[];
}

export interface OpenPort {
  port: number;
  proto: 'tcp' | 'udp';
  bind: string;
  exposed: boolean;
  service: string;
  description: string;
  risk: 'safe' | 'warning' | 'danger';
  reason: string;
  firewall_state?: 'allowed' | 'blocked' | 'no_firewall' | 'local';
}

export interface SecurityInfo {
  fail2ban: Fail2banInfo;
  firewall?: FirewallInfo;
  ports: OpenPort[];
  danger_count: number;
  warning_count: number;
  exposed_count: number;
  checked_at: number;
}

export interface TempSensor {
  label: string;
  temp_c: number;
}

export interface SmartDisk {
  device: string;
  model?: string;
  health: 'PASSED' | 'FAILED' | 'UNKNOWN';
  temp_c?: number;
  power_on_hours?: number;
  reallocated?: number;
}

export interface ProcStat {
  pid: number;
  name: string;
  cpu_pct: number;
  mem_mb: number;
}

export interface ServiceStat {
  name: string;
  label: string;
  active: boolean;
}

export interface GPUStat {
  name: string;
  vendor: 'nvidia' | 'amd' | 'intel' | 'other';
  util_pct?: number;
  mem_used_mb?: number;
  mem_total_mb?: number;
  temp_c?: number;
  power_w?: number;
}

export interface RAIDArray {
  device: string;
  level: string;
  state: 'active' | 'degraded' | 'resyncing' | 'inactive';
  devices_active: number;
  devices_total: number;
  sync_pct?: number;
  details?: string;
}

export interface ZFSPool {
  name: string;
  state: string;
  size_bytes?: number;
  alloc_bytes?: number;
  free_bytes?: number;
  used_pct?: number;
}

export interface InsightsInfo {
  temps?: TempSensor[];
  max_temp_c?: number;
  smart?: SmartDisk[];
  gpus?: GPUStat[];
  raid?: RAIDArray[];
  zfs?: ZFSPool[];
  top_cpu?: ProcStat[];
  top_mem?: ProcStat[];
  services?: ServiceStat[];
  checked_at: number;
}

export type UIThemeMode = 'dark' | 'light' | 'system';
export type UIThemePreset =
  | 'graphite'
  | 'noir'
  | 'nuit'
  | 'moka'
  | 'catppuccin'
  | 'gruvbox'
  | 'nord'
  | 'tokyo'
  | 'dracula'
  | 'rose-pine'
  | 'forest';
export type UIAccentColor = 'auto' | 'violet' | 'blue' | 'emerald' | 'amber' | 'coral' | 'rose' | 'mono';
export type UIDensity = 'comfort' | 'compact';

export interface UIPreferences {
  instance_name: string;
  ui_theme: UIThemeMode;
  ui_bg: UIThemePreset;
  ui_accent: UIAccentColor;
  ui_density: UIDensity;
  ui_net_unit: 'bytes' | 'bits';
  ui_temp_unit: 'c' | 'f';
}

export interface SecurityModulesConfig {
  security_enabled: boolean;
  security_fail2ban: boolean;
  security_firewall: boolean;
  security_ports: boolean;
  insights_enabled: boolean;
  insights_temps: boolean;
  insights_processes: boolean;
  insights_services: boolean;
}

export interface AlertExclusions {
  disks?: string[];
  containers?: string[];
  services?: string[];
}

export interface Agent {
  id: string;
  name: string;
  token_prefix: string;
  hostname: string;
  os: string;
  arch: string;
  kernel: string;
  cpu_cores: number;
  mem_total: number;
  agent_version: string;
  capabilities: string[];
  status: 'pending' | 'online' | 'offline';
  last_seen_at: number;
  maintenance_until?: number;
  notes?: string;
  tags?: string[];
  alert_exclusions?: AlertExclusions;
  uptime_7d?: number;
  uptime_30d?: number;
  created_at: number;
  latest?: SystemMetrics;
  extensions?: {
    os_updates?: OSUpdatesInfo;
    security?: SecurityInfo;
    insights?: InsightsInfo;
    [key: string]: unknown;
  };
}

export interface MetricPoint {
  ts: number;
  cpu_pct: number;
  cpu_max?: number;
  mem_pct: number;
  mem_max?: number;
  mem_used: number;
  load_1: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_read_bps: number;
  disk_write_bps: number;
  disk_used_pct: number;
}

export interface AlertRule {
  id: string;
  agent_id: string | null;
  probe_id?: string | null;
  target_tag?: string;
  metric:
    | 'cpu_pct'
    | 'mem_pct'
    | 'disk_used_pct'
    | 'load_1'
    | 'offline'
    | 'temp_max'
    | 'docker_unhealthy'
    | 'os_security_updates'
    | 'os_reboot_required'
    | 'fail2ban_down'
    | 'smart_failed'
    | 'service_down'
    | 'probe_down'
    | 'probe_latency_ms'
    | 'probe_tls_expiry';
  operator: 'gt' | 'gte' | 'lt' | 'lte';
  threshold: number;
  for_seconds: number;
  severity?: 'auto' | 'warning' | 'critical';
  enabled: boolean;
  created_at: number;
}

export interface AlertEvent {
  id: number;
  rule_id?: string;
  agent_id: string;
  probe_id?: string;
  agent_name: string;
  severity: 'info' | 'warning' | 'critical';
  state: 'firing' | 'resolved';
  metric: string;
  value: number;
  threshold: number;
  message: string;
  triggered_at: number;
  resolved_at?: number;
}

export interface AlertEventCounts {
  total: number;
  firing: number;
  resolved: number;
}

export interface AlertEventsResponse {
  events: AlertEvent[];
  total: number;
  counts: AlertEventCounts;
}

export interface HTTPProbeCheck {
  id: number;
  probe_id: string;
  up: boolean;
  status_code: number;
  latency_ms: number;
  error?: string;
  checked_at: number;
}

export type ProbeKind = 'http' | 'tcp' | 'icmp' | 'dns';

export interface HTTPProbe {
  id: string;
  name: string;
  kind: ProbeKind;
  url: string;
  keyword?: string;
  dns_record_type?: string;
  header_keys?: string[];
  has_headers?: boolean;
  interval_sec: number;
  timeout_sec: number;
  expected_status: number;
  tls_warn_days: number;
  enabled: boolean;
  last_status: 'pending' | 'up' | 'down';
  last_code: number;
  last_latency_ms: number;
  last_error?: string;
  tls_expiry_at?: number;
  last_checked_at: number;
  uptime_24h?: number;
  recent_checks?: HTTPProbeCheck[];
  created_at: number;
  updated_at: number;
}

export interface NotificationChannel {
  id: string;
  kind: 'log' | 'gotify' | 'ntfy' | 'discord' | 'telegram' | 'webhook' | 'smtp';
  name: string;
  enabled: boolean;
  config_json: string;
  has_secret: boolean;
  events: string[];
}

export interface MaintenanceWindow {
  id: string;
  name: string;
  agent_id?: string | null;
  target_tag?: string;
  days_of_week: string;
  start_time: string;
  end_time: string;
  timezone: string;
  enabled: boolean;
  created_at: number;
  updated_at: number;
}

export interface APIToken {
  id: string;
  name: string;
  token_prefix: string;
  scopes: string;
  last_used_at: number;
  created_at: number;
}

export interface StatusPageConfig {
  enabled: boolean;
  title: string;
  description: string;
  agent_ids: string[];
  probe_ids: string[];
}

export interface PublicStatusResponse {
  title: string;
  description: string;
  overall: 'operational' | 'degraded';
  agents: {
    id: string;
    name: string;
    status: 'pending' | 'online' | 'offline';
    uptime_7d?: number;
    uptime_30d?: number;
    last_seen_at: number;
  }[];
  probes: {
    id: string;
    name: string;
    kind: string;
    status: 'pending' | 'up' | 'down';
    last_latency_ms: number;
    uptime_24h?: number;
    last_checked_at: number;
    recent_checks?: { up: boolean; latency_ms: number; checked_at: number }[];
  }[];
  generated_at: number;
}

export interface AuthStatus {
  needs_setup: boolean;
  setup_code_required?: boolean;
  authenticated: boolean;
  user?: { id: number; username: string };
  version: string;
  oidc_enabled?: boolean;
  oidc_provider_name?: string;
}

export interface OIDCConfig {
  enabled: boolean;
  provider_name: string;
  issuer_url: string;
  client_id: string;
  has_secret: boolean;
  allowed_emails: string;
  scopes: string;
}

export interface ImportConfigResult {
  ok: boolean;
  settings_imported: number;
  agents_imported: number;
  agents_skipped: number;
  rules_imported: number;
  rules_skipped: number;
  channels_imported: number;
  channels_skipped: number;
  channels_need_secret: number;
}

async function req<T>(method: string, url: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'X-Requested-With': 'MoeNito' };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  const res = await fetch(url, {
    method,
    credentials: 'same-origin',
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (
      res.status === 401 &&
      !url.startsWith('/api/v1/auth/login') &&
      !url.startsWith('/api/v1/auth/password') &&
      !url.startsWith('/api/v1/auth/totp/')
    ) {
      window.dispatchEvent(new Event('moenito:unauthorized'));
    }
    const err = new Error(data.error || `Erreur HTTP ${res.status}`) as Error & { totpRequired?: boolean; status?: number };
    err.status = res.status;
    if (data.totp_required) err.totpRequired = true;
    throw err;
  }
  return data as T;
}

export const api = {
  authStatus: () => req<AuthStatus>('GET', '/api/v1/auth/status'),
  setup: (username: string, password: string, setup_code?: string) =>
    req('POST', '/api/v1/auth/setup', { username, password, ...(setup_code ? { setup_code } : {}) }),
  login: (username: string, password: string, totp_code?: string) =>
    req('POST', '/api/v1/auth/login', { username, password, ...(totp_code ? { totp_code } : {}) }),
  logout: () => req('POST', '/api/v1/auth/logout'),
  changePassword: (current_password: string, new_password: string) =>
    req<{ ok: boolean }>('POST', '/api/v1/auth/password', { current_password, new_password }),
  totpStatus: () => req<{ enabled: boolean }>('GET', '/api/v1/auth/totp/status'),
  totpSetup: () => req<{ secret: string; uri: string }>('POST', '/api/v1/auth/totp/setup'),
  totpEnable: (code: string) => req<{ ok: boolean; backup_codes?: string[] }>('POST', '/api/v1/auth/totp/enable', { code }),
  totpDisable: (password: string) => req<{ ok: boolean }>('POST', '/api/v1/auth/totp/disable', { password }),

  listAgents: () => req<{ agents: Agent[] }>('GET', '/api/v1/agents'),
  createAgent: (name: string) => req<{ agent: Agent; token: string; compose_snippet: string }>('POST', '/api/v1/agents', { name }),
  renameAgent: (id: string, name: string) => req('PATCH', `/api/v1/agents/${encodeURIComponent(id)}`, { name }),
  updateAgentProfile: (
    id: string,
    patch: { name?: string; notes?: string; tags?: string[]; alert_exclusions?: AlertExclusions },
  ) => req<{ ok: boolean }>('PATCH', `/api/v1/agents/${encodeURIComponent(id)}`, patch),
  setAgentMaintenance: (id: string, opts: { duration_minutes?: number; until?: number }) =>
    req<{ ok: boolean; maintenance_until: number }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/maintenance`, opts),
  deleteAgent: (id: string) => req('DELETE', `/api/v1/agents/${encodeURIComponent(id)}`),
  getMetrics: (id: string, range: string) => req<{ range: string; points: MetricPoint[] }>('GET', `/api/v1/agents/${encodeURIComponent(id)}/metrics?range=${encodeURIComponent(range)}`),
  getContainers: (id: string) => req<{ containers: ContainerStat[] }>('GET', `/api/v1/agents/${encodeURIComponent(id)}/containers`),
  osCheck: (id: string) => req<{ job: OSUpdateJob }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/os/check`),
  osUpgrade: (id: string) => req<{ job: OSUpdateJob }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/os/upgrade`),
  osAutoremove: (id: string) => req<{ job: OSUpdateJob }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/os/autoremove`),
  osReboot: (id: string) => req<{ job: OSUpdateJob }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/os/reboot`),
  configureFail2ban: (id: string, params: Fail2banConfigParams) =>
    req<{ job: OSUpdateJob }>('POST', `/api/v1/agents/${encodeURIComponent(id)}/security/fail2ban`, params),
  listOSJobs: (id: string) => req<{ jobs: OSUpdateJob[] }>('GET', `/api/v1/agents/${encodeURIComponent(id)}/os/jobs`),
  listLogSources: (id: string) => req<LogSourcesResponse>('GET', `/api/v1/agents/${encodeURIComponent(id)}/logs/sources`),
  readLogs: (
    id: string,
    opts: { source: string; lines?: number; level?: string; q?: string },
  ) => {
    const params = new URLSearchParams();
    params.set('source', opts.source);
    if (opts.lines) params.set('lines', String(opts.lines));
    if (opts.level) params.set('level', opts.level);
    if (opts.q) params.set('q', opts.q);
    return req<LogReadResponse>('GET', `/api/v1/agents/${encodeURIComponent(id)}/logs?${params.toString()}`);
  },

  listRules: () => req<{ rules: AlertRule[] }>('GET', '/api/v1/alerts/rules'),
  createRule: (payload: Omit<AlertRule, 'id' | 'enabled' | 'created_at'>) => req<AlertRule>('POST', '/api/v1/alerts/rules', payload),
  updateRule: (id: string, payload: Omit<AlertRule, 'id' | 'created_at'>) =>
    req<AlertRule>('PUT', `/api/v1/alerts/rules/${encodeURIComponent(id)}`, payload),
  toggleRule: (id: string, enabled: boolean) => req('PATCH', `/api/v1/alerts/rules/${encodeURIComponent(id)}`, { enabled }),
  deleteRule: (id: string) => req('DELETE', `/api/v1/alerts/rules/${encodeURIComponent(id)}`),
  listAlertEvents: (opts?: { state?: string; agent_id?: string; metric?: string; q?: string; limit?: number; offset?: number }) => {
    const params = new URLSearchParams();
    params.set('limit', String(opts?.limit ?? 50));
    if (opts?.offset) params.set('offset', String(opts.offset));
    if (opts?.state) params.set('state', opts.state);
    if (opts?.agent_id) params.set('agent_id', opts.agent_id);
    if (opts?.metric) params.set('metric', opts.metric);
    if (opts?.q) params.set('q', opts.q);
    return req<AlertEventsResponse>('GET', `/api/v1/alerts/events?${params.toString()}`);
  },
  resolveAlertEvent: (id: number) => req<{ ok: boolean; resolved: boolean }>('POST', `/api/v1/alerts/events/${id}/resolve`),
  deleteAlertEvent: (id: number) => req<{ ok: boolean; deleted: boolean }>('DELETE', `/api/v1/alerts/events/${id}`),
  purgeAlertEvents: (scope: 'resolved' | 'all') =>
    req<{ ok: boolean; deleted: number }>('DELETE', `/api/v1/alerts/events?scope=${encodeURIComponent(scope)}`),

  listProbes: () => req<{ probes: HTTPProbe[] }>('GET', '/api/v1/probes'),
  createProbe: (payload: {
    kind?: ProbeKind;
    name: string;
    url: string;
    keyword?: string;
    dns_record_type?: string;
    headers?: Record<string, string>;
    interval_sec: number;
    timeout_sec: number;
    expected_status: number;
    tls_warn_days: number;
  }) => req<HTTPProbe>('POST', '/api/v1/probes', payload),
  updateProbe: (
    id: string,
    payload: {
      kind?: ProbeKind;
      name: string;
      url: string;
      keyword?: string;
      dns_record_type?: string;
      headers?: Record<string, string>;
      interval_sec: number;
      timeout_sec: number;
      expected_status: number;
      tls_warn_days: number;
      enabled?: boolean;
    },
  ) => req<HTTPProbe>('PUT', `/api/v1/probes/${encodeURIComponent(id)}`, payload),
  deleteProbe: (id: string) => req<{ ok: boolean }>('DELETE', `/api/v1/probes/${encodeURIComponent(id)}`),
  checkProbeNow: (id: string) => req<HTTPProbe>('POST', `/api/v1/probes/${encodeURIComponent(id)}/check`),

  listMaintenanceWindows: () => req<{ windows: MaintenanceWindow[] }>('GET', '/api/v1/maintenance'),
  createMaintenanceWindow: (payload: {
    name: string;
    agent_id?: string | null;
    target_tag?: string;
    days_of_week: string;
    start_time: string;
    end_time: string;
    timezone?: string;
  }) => req<MaintenanceWindow>('POST', '/api/v1/maintenance', payload),
  updateMaintenanceWindow: (
    id: string,
    payload: {
      name: string;
      agent_id?: string | null;
      target_tag?: string;
      days_of_week: string;
      start_time: string;
      end_time: string;
      timezone?: string;
      enabled?: boolean;
    },
  ) => req<MaintenanceWindow>('PUT', `/api/v1/maintenance/${encodeURIComponent(id)}`, payload),
  deleteMaintenanceWindow: (id: string) => req<{ ok: boolean }>('DELETE', `/api/v1/maintenance/${encodeURIComponent(id)}`),

  listTokens: () => req<{ tokens: APIToken[] }>('GET', '/api/v1/tokens'),
  createToken: (name: string, scopes: string) =>
    req<{ token: string; record: APIToken }>('POST', '/api/v1/tokens', { name, scopes }),
  deleteToken: (id: string) => req<{ ok: boolean }>('DELETE', `/api/v1/tokens/${encodeURIComponent(id)}`),

  getStatusPageConfig: () => req<StatusPageConfig>('GET', '/api/v1/status-page/config'),
  updateStatusPageConfig: (cfg: StatusPageConfig) => req<StatusPageConfig>('PUT', '/api/v1/status-page/config', cfg),
  getPublicStatus: () => req<PublicStatusResponse>('GET', '/api/v1/public/status'),

  getOIDCConfig: () => req<{ config: OIDCConfig; redirect_uri: string }>('GET', '/api/v1/auth/oidc/config'),
  updateOIDCConfig: (payload: {
    enabled: boolean;
    provider_name: string;
    issuer_url: string;
    client_id: string;
    client_secret?: string;
    allowed_emails: string;
    scopes: string;
  }) => req<{ config: OIDCConfig; redirect_uri: string }>('PUT', '/api/v1/auth/oidc/config', payload),

  getSettings: () => req<{ settings: Record<string, unknown>; channels: NotificationChannel[]; retention: { raw_hours: number; '5m_days': number; '1h_days': number } }>('GET', '/api/v1/settings'),
  updateSettings: (patch: Record<string, unknown>) => req<{ ok: boolean }>('PUT', '/api/v1/settings', patch),
  downloadConfig: async (password: string) => {
    const res = await fetch('/api/v1/settings/export', {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'X-Requested-With': 'MoeNito',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ password }),
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `Erreur HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `moenito-backup-${new Date().toISOString().slice(0, 10)}.moenito`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
  importConfig: (password: string, backup: unknown) =>
    req<ImportConfigResult>('POST', '/api/v1/settings/import', { password, backup }),
  downloadBackup: async () => {
    const res = await fetch('/api/v1/settings/backup', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'X-Requested-With': 'MoeNito' },
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `Erreur HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `moenito-backup-${new Date().toISOString().slice(0, 10)}.db`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
  saveChannel: (ch: Partial<NotificationChannel> & { secret?: string }) => req<NotificationChannel>('POST', '/api/v1/notifications/channels', ch),
  testChannel: (id: string) => req<{ ok: boolean }>('POST', `/api/v1/notifications/channels/${encodeURIComponent(id)}/test`),
  deleteChannel: (id: string) => req('DELETE', `/api/v1/notifications/channels/${encodeURIComponent(id)}`),
};
