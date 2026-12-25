import type {
  Activity,
  AuthMe,
  AutoSSLStatusResponse,
  BackupRecord,
  BackupScheduleConfig,
  BackupSchedulerProgress,
  BackupStorageStats,
  CronJob,
  DatabaseRecord,
  DNSRecord,
  DNSStatus,
  DNSZone,
  FileEntry,
  FTPAccount,
  FTPStatus,
  HostnameStatus,
  LiteSpeedStatus,
  LiveMonitorReport,
  MetricsResponse,
  OpenLiteSpeedStatus,
  PanelUser,
  PHPIni,
  PHPVersionInfo,
  RateLimitStats,
  RemoteSSHTestResult,
  SecurityReport,
  Site,
  NodeConfig,
  NodeAppStatus,
  SitePermissions,
  UpdatesReport,
  CacheStatus,
  PostgresStatus,
  PostgresDBRecord,
  WebAppStatus,
  MailStatus,
  MailAccount,
  MailAlias,
  MailDNSRecord,
} from './types'

export async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: {
      ...(init?.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
      ...init?.headers,
    },
    ...init,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data?.error || `HTTP ${res.status}`)
  }
  return data as T
}

export const api = {
  me: () => req<AuthMe>('/api/auth/me'),
  login: (username: string, password: string, code?: string) =>
    req<{
      username: string
      uses_root_password?: boolean
      role: 'admin' | 'site'
      site_id?: string
      site_domain?: string
      permissions?: SitePermissions
      mode: 'linux' | 'mock'
      version: string
    }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password, code }),
    }),
  logout: () => req('/api/auth/logout', { method: 'POST' }),
  changePassword: (current_password: string, new_password: string) =>
    req('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_password }),
    }),

  metrics: () => req<MetricsResponse>('/api/system/metrics'),
  liveMonitor: () => req<{ monitor: LiveMonitorReport }>('/api/system/monitor'),
  restartService: (name: string) =>
    req(`/api/system/services/${encodeURIComponent(name)}/restart`, { method: 'POST' }),
  activities: () => req<{ activities: Activity[] }>('/api/system/activities'),

  listSites: (refresh = false) => req<{ sites: Site[] }>(refresh ? '/api/sites?refresh=1' : '/api/sites'),
  getSite: (id: string) => req<{ site: Site }>(`/api/sites/${encodeURIComponent(id)}`),
  createSite: (payload: {
    domain: string
    isolated?: boolean
    include_www: boolean
    php_version: string
    preset: string
    public_subdir?: string
    create_database: boolean
    database_password?: string
    install_wordpress: boolean
    create_panel_user?: boolean
    panel_username?: string
    panel_password?: string
    node_port?: number
    node_start_command?: string
    node_app_dir?: string
    node_env_vars?: string
  }) =>
    req<{
      site: Site
      database?: { name: string; username: string; password: string; host: string }
      panel_user?: { username: string; password: string }
      wordpress_installed?: boolean
      wordpress_warning?: string
      database_warning?: string
    }>('/api/sites', { method: 'POST', body: JSON.stringify(payload) }),
  updateSite: (
    id: string,
    payload: {
      php_version?: string
      preset?: string
      public_subdir?: string
      force_https?: boolean
      lscache_enabled?: boolean
      aliases?: string[]
    },
  ) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteSite: (id: string, deleteFiles: boolean) =>
    req(`/api/sites/${encodeURIComponent(id)}?delete_files=${deleteFiles}`, { method: 'DELETE' }),

  issueSSL: (id: string, email: string) =>
    req<{ site: Site; ssl: { message: string } }>(`/api/sites/${encodeURIComponent(id)}/ssl/issue`, {
      method: 'POST',
      body: JSON.stringify({ email }),
    }),
  renewSSL: (id: string) =>
    req<{ site: Site; ssl: { message: string } }>(`/api/sites/${encodeURIComponent(id)}/ssl/renew`, {
      method: 'POST',
    }),
  removeSSL: (id: string) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(id)}/ssl`, { method: 'DELETE' }),

  getNginx: (id: string, engine?: string) =>
    req<{ config: string; engine: string }>(
      `/api/sites/${encodeURIComponent(id)}/nginx${engine ? `?engine=${encodeURIComponent(engine)}` : ''}`,
    ),
  saveNginx: (id: string, config: string, engine?: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/nginx`, {
      method: 'PUT',
      body: JSON.stringify({ config, engine }),
    }),

  getLogs: (id: string, type: 'error' | 'access') =>
    req<{ logs: string }>(`/api/sites/${encodeURIComponent(id)}/logs?type=${type}&lines=200`),
  clearLogs: (id: string, type: 'error' | 'access') =>
    req(`/api/sites/${encodeURIComponent(id)}/logs?type=${type}`, { method: 'DELETE' }),

  installWordPress: (id: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/wordpress`, { method: 'POST' }),
  fixPermissions: (id: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/permissions`, { method: 'POST' }),

  // Node.js Application Manager
  getNodeStatus: (id: string) =>
    req<{ status: NodeAppStatus; config: NodeConfig; preset: string }>(
      `/api/sites/${encodeURIComponent(id)}/node/status`,
    ),
  updateNodeConfig: (
    id: string,
    payload: Partial<NodeConfig> & { restart_now?: boolean },
  ) =>
    req<{ ok: boolean; site: Site; config: NodeConfig; status: NodeAppStatus }>(
      `/api/sites/${encodeURIComponent(id)}/node/config`,
      { method: 'PUT', body: JSON.stringify(payload) },
    ),
  controlNodeApp: (id: string, action: 'start' | 'stop' | 'restart') =>
    req<{ ok: boolean; status: NodeAppStatus }>(`/api/sites/${encodeURIComponent(id)}/node/control`, {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
  runNodeNPM: (id: string, action: 'install' | 'ci' | 'build' | 'prune') =>
    req<{ ok: boolean; output: string; status: NodeAppStatus; error?: string }>(
      `/api/sites/${encodeURIComponent(id)}/node/npm`,
      { method: 'POST', body: JSON.stringify({ action }) },
    ),
  getNodeLogs: (id: string, lines = 150) =>
    req<{ logs: string }>(`/api/sites/${encodeURIComponent(id)}/node/logs?lines=${lines}`),

  // Files
  listFiles: (id: string, path: string) =>
    req<{ path: string; files: FileEntry[] }>(
      `/api/sites/${encodeURIComponent(id)}/files?path=${encodeURIComponent(path)}`,
    ),
  readFile: (id: string, path: string) =>
    req<{ path: string; content: string; size: number }>(
      `/api/sites/${encodeURIComponent(id)}/files/read?path=${encodeURIComponent(path)}`,
    ),
  writeFile: (id: string, path: string, content: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/files/write`, {
      method: 'POST',
      body: JSON.stringify({ path, content }),
    }),
  mkdir: (id: string, path: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/files/mkdir`, {
      method: 'POST',
      body: JSON.stringify({ path }),
    }),
  uploadFile: (id: string, dirPath: string, file: File) => {
    const fd = new FormData()
    fd.append('path', dirPath)
    fd.append('file', file)
    return req<{ filename: string }>(`/api/sites/${encodeURIComponent(id)}/files/upload`, {
      method: 'POST',
      body: fd,
    })
  },
  unzipFile: (id: string, path: string) =>
    req<{ message: string }>(`/api/sites/${encodeURIComponent(id)}/files/unzip`, {
      method: 'POST',
      body: JSON.stringify({ path }),
    }),
  deleteFile: (id: string, path: string) =>
    req(`/api/sites/${encodeURIComponent(id)}/files?path=${encodeURIComponent(path)}`, {
      method: 'DELETE',
    }),

  // PHP
  listPHP: () => req<{ versions: PHPVersionInfo[] }>('/api/php'),
  phpInstallStatus: () => req<{ status: { running: boolean; version?: string; log?: string } }>('/api/php/install-status'),
  installPHP: (version: string) =>
    req<{ ok: boolean; message: string }>(`/api/php/${encodeURIComponent(version)}/install`, { method: 'POST' }),
  updatePHPIni: (version: string, ini: PHPIni) =>
    req(`/api/php/${encodeURIComponent(version)}/ini`, {
      method: 'PUT',
      body: JSON.stringify(ini),
    }),
  restartPHP: (version: string) =>
    req(`/api/php/${encodeURIComponent(version)}/restart`, { method: 'POST' }),

  // Databases
  listDatabases: (siteId?: string) =>
    req<{ databases: DatabaseRecord[] }>(
      `/api/databases${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`,
    ),
  createDatabase: (payload: { name: string; username?: string; password?: string; site_id?: string }) =>
    req<{ database: DatabaseRecord; password: string; host: string }>('/api/databases', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteDatabase: (id: string) =>
    req(`/api/databases/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  changeDatabasePassword: (id: string, password?: string) =>
    req<{ ok: boolean; name: string; username: string; password: string; host: string }>(
      `/api/databases/${encodeURIComponent(id)}/password`,
      { method: 'PUT', body: JSON.stringify({ password }) },
    ),
  assignDatabaseSite: (id: string, site_id: string) =>
    req<{ ok: boolean }>(`/api/databases/${encodeURIComponent(id)}/site`, {
      method: 'PUT',
      body: JSON.stringify({ site_id }),
    }),
  phpMyAdminStatus: () => req<{ installed: boolean; port: number; path: string }>('/api/phpmyadmin/status'),

  // LiteSpeed Enterprise, OpenLiteSpeed & Web Engine
  litespeedStatus: () =>
    req<{ litespeed: LiteSpeedStatus; openlitespeed: OpenLiteSpeedStatus }>('/api/litespeed/status'),
  installOpenLiteSpeed: (payload: { admin_password: string; install_lsphp: boolean }) =>
    req<{ ok: boolean; message: string }>('/api/openlitespeed/install', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  controlOpenLiteSpeed: (action: 'start' | 'stop' | 'restart' | 'reload') =>
    req('/api/openlitespeed/control', { method: 'POST', body: JSON.stringify({ action }) }),
  installLiteSpeed: (payload: { serial: string; admin_password: string; install_lsphp: boolean }) =>
    req<{ ok: boolean; message: string }>('/api/litespeed/install', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  applyLiteSpeedLicense: (serial: string) =>
    req<{ ok: boolean; output: string }>('/api/litespeed/license/apply', {
      method: 'POST',
      body: JSON.stringify({ serial }),
    }),
  verifyLiteSpeedLicense: () =>
    req<{ ok: boolean; output: string }>('/api/litespeed/license/verify', { method: 'POST' }),
  migrateLiteSpeedLicense: () =>
    req<{ ok: boolean; output: string }>('/api/litespeed/license/migrate', { method: 'POST' }),
  controlLiteSpeed: (action: 'start' | 'stop' | 'restart' | 'reload') =>
    req('/api/litespeed/control', { method: 'POST', body: JSON.stringify({ action }) }),
  switchWebEngine: (engine: 'nginx' | 'openlitespeed' | 'litespeed') =>
    req<{ ok: boolean; web_engine: 'nginx' | 'openlitespeed' | 'litespeed' }>('/api/webserver/switch', {
      method: 'POST',
      body: JSON.stringify({ engine }),
    }),

  // Cron Jobs
  listCrons: (siteId?: string) =>
    req<{ crons: CronJob[] }>(`/api/crons${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`),
  createCron: (payload: {
    name: string
    site_id?: string
    user: 'www-data' | 'root'
    schedule: string
    command: string
    enabled?: boolean
  }) => req<{ cron: CronJob }>('/api/crons', { method: 'POST', body: JSON.stringify(payload) }),
  updateCron: (
    id: string,
    payload: {
      name?: string
      site_id?: string
      user?: 'www-data' | 'root'
      schedule?: string
      command?: string
      enabled?: boolean
    },
  ) => req<{ cron: CronJob }>(`/api/crons/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteCron: (id: string) => req(`/api/crons/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  runCronNow: (id: string) =>
    req<{ ok: boolean; output: string; error?: string; cron: CronJob }>(
      `/api/crons/${encodeURIComponent(id)}/run`,
      { method: 'POST' },
    ),
  getCronLog: (id: string) => req<{ log: string }>(`/api/crons/${encodeURIComponent(id)}/log`),

  // Updates
  updatesStatus: () => req<{ updates: UpdatesReport }>('/api/updates/status'),
  checkUpdates: () => req<{ updates: UpdatesReport }>('/api/updates/check', { method: 'POST' }),
  applyUpdate: (target: string) =>
    req<{ ok: boolean; message: string }>('/api/updates/apply', {
      method: 'POST',
      body: JSON.stringify({ target }),
    }),
  rebootSystem: () =>
    req<{ ok: boolean; message: string }>('/api/updates/reboot', {
      method: 'POST',
    }),
  systemPower: (action: 'reboot' | 'shutdown') =>
    req<{ ok: boolean; action: string; message: string }>('/api/system/power', {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
  changeRootPassword: (current_panel_password: string, new_root_password: string) =>
    req<{ ok: boolean; message: string }>('/api/system/root-password', {
      method: 'POST',
      body: JSON.stringify({ current_panel_password, new_root_password }),
    }),

  // AutoSSL
  autoSSLStatus: () => req<AutoSSLStatusResponse>('/api/autossl/status'),
  updateAutoSSLConfig: (payload: {
    enabled?: boolean
    daily_hour?: number
    daily_minute?: number
    email?: string
    auto_issue_new?: boolean
    force_https_new?: boolean
  }) => req<{ ok: boolean; next_run_at: string }>('/api/autossl/config', { method: 'PUT', body: JSON.stringify(payload) }),
  runAutoSSLNow: () => req<{ ok: boolean; message: string }>('/api/autossl/run', { method: 'POST' }),

  // FTP Accounts
  listFTP: (siteId?: string) =>
    req<{ status: FTPStatus; accounts: FTPAccount[] }>(
      `/api/ftp${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`,
    ),
  createFTP: (payload: { username: string; password?: string; site_id: string; scope?: 'public' | 'root' }) =>
    req<{ account: FTPAccount; password: string; host: string; port: number }>('/api/ftp', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  changeFTPPassword: (id: string, password?: string) =>
    req<{ ok: boolean; username: string; password: string }>(`/api/ftp/${encodeURIComponent(id)}/password`, {
      method: 'PUT',
      body: JSON.stringify({ password }),
    }),
  deleteFTP: (id: string) => req(`/api/ftp/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // Site Panel Users (Admin only)
  listPanelUsers: (siteId?: string) =>
    req<{ users: PanelUser[] }>(`/api/users${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`),
  createPanelUser: (payload: {
    username: string
    password?: string
    site_id: string
    permissions: SitePermissions
  }) => req<{ user: PanelUser; password: string }>('/api/users', { method: 'POST', body: JSON.stringify(payload) }),
  updatePanelUser: (
    id: string,
    payload: { password?: string; permissions?: SitePermissions; active?: boolean },
  ) => req<{ user: PanelUser; password?: string }>(`/api/users/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  }),
  deletePanelUser: (id: string) => req(`/api/users/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // DNS Management (BIND9)
  dnsStatus: () => req<{ status: DNSStatus; zones: DNSZone[] }>('/api/dns/status'),
  installDNS: () => req<{ ok: boolean; message: string }>('/api/dns/install', { method: 'POST' }),
  controlDNS: (action: 'start' | 'stop' | 'restart' | 'reload') =>
    req<{ ok: boolean }>('/api/dns/control', { method: 'POST', body: JSON.stringify({ action }) }),
  createDNSZone: (payload: {
    domain: string
    site_id?: string
    server_ip?: string
    primary_ns?: string
    secondary_ns?: string
    admin_email?: string
  }) => req<{ zone: DNSZone }>('/api/dns/zones', { method: 'POST', body: JSON.stringify(payload) }),
  deleteDNSZone: (id: string) => req(`/api/dns/zones/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  addDNSRecord: (zoneId: string, record: Omit<DNSRecord, 'id'>) =>
    req<{ zone: DNSZone; record: DNSRecord }>(`/api/dns/zones/${encodeURIComponent(zoneId)}/records`, {
      method: 'POST',
      body: JSON.stringify(record),
    }),
  updateDNSRecord: (zoneId: string, recId: string, record: Omit<DNSRecord, 'id'>) =>
    req<{ zone: DNSZone; record: DNSRecord }>(
      `/api/dns/zones/${encodeURIComponent(zoneId)}/records/${encodeURIComponent(recId)}`,
      { method: 'PUT', body: JSON.stringify(record) },
    ),
  deleteDNSRecord: (zoneId: string, recId: string) =>
    req<{ zone: DNSZone }>(
      `/api/dns/zones/${encodeURIComponent(zoneId)}/records/${encodeURIComponent(recId)}`,
      { method: 'DELETE' },
    ),
  lookupDNS: (domain: string, type: string, server: string) =>
    req<{ output: string }>(
      `/api/dns/lookup?domain=${encodeURIComponent(domain)}&type=${encodeURIComponent(type)}&server=${encodeURIComponent(server)}`,
    ),

  // Security Center
  securityStatus: () => req<{ security: SecurityReport; auth_stats: RateLimitStats }>('/api/security/status'),
  addFirewallRule: (payload: { port: string; proto: string; action: 'allow' | 'deny' | 'limit'; from_ip?: string }) =>
    req<{ ok: boolean }>('/api/security/firewall', { method: 'POST', body: JSON.stringify(payload) }),
  deleteFirewallRule: (index: number) => req<{ ok: boolean }>(`/api/security/firewall/${index}`, { method: 'DELETE' }),
  banIP: (ip: string, jail: string) =>
    req<{ ok: boolean }>('/api/security/ban', { method: 'POST', body: JSON.stringify({ ip, jail }) }),
  unbanIP: (ip: string, jail: string) =>
    req<{ ok: boolean }>('/api/security/unban', { method: 'POST', body: JSON.stringify({ ip, jail }) }),
  hardenSecurity: () => req<{ ok: boolean; log: string }>('/api/security/harden', { method: 'POST' }),

  // Backup & Restore Manager
  listBackups: (siteId?: string) =>
    req<{
      backups: BackupRecord[]
      storage: BackupStorageStats
      schedule?: BackupScheduleConfig
      scheduler_running?: boolean
      scheduler_progress?: BackupSchedulerProgress
      next_run_at?: string
    }>(`/api/backups${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`),
  createBackup: (payload: {
    scope: 'site' | 'full'
    site_id?: string
    include_files: boolean
    include_db: boolean
    note?: string
    upload_remote?: boolean
  }) =>
    req<{
      backup: BackupRecord
      remote_error?: string
      remote_result?: { remote_path: string; size_bytes: number; pruned_files: string[]; message: string }
    }>('/api/backups', { method: 'POST', body: JSON.stringify(payload) }),
  restoreBackup: (id: string, payload: { restore_files: boolean; restore_db: boolean; db_name?: string }) =>
    req<{ ok: boolean; log: string }>(`/api/backups/${encodeURIComponent(id)}/restore`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  uploadAndRestoreBackup: (
    formData: FormData,
    onProgress?: (pct: number, loaded: number, total: number) => void,
  ): Promise<{ ok: boolean; backup?: BackupRecord; log: string }> =>
    new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.open('POST', '/api/backups/upload-restore', true)
      xhr.withCredentials = true
      xhr.upload.onprogress = (ev) => {
        if (onProgress && ev.lengthComputable && ev.total > 0) {
          onProgress(Math.min(100, Math.round((ev.loaded / ev.total) * 100)), ev.loaded, ev.total)
        }
      }
      xhr.onload = () => {
        let data: any = {}
        try {
          data = JSON.parse(xhr.responseText || '{}')
        } catch {}
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data)
        } else {
          reject(new Error(data.error || `HTTP ${xhr.status}`))
        }
      }
      xhr.onerror = () => reject(new Error('Network error while uploading backup'))
      xhr.send(formData)
    }),
  listRemoteSSHBackups: () =>
    req<{ files: { filename: string; size_bytes: number; modified_at: string }[]; host: string; remote_dir: string }>(
      '/api/backups/remote/list',
    ),
  restoreRemoteSSHBackup: (payload: {
    filename: string
    action: 'restore' | 'pull'
    scope: 'site' | 'full'
    site_id?: string
    restore_files: boolean
    restore_db: boolean
    keep_local: boolean
  }) =>
    req<{ ok: boolean; log: string }>('/api/backups/remote/restore', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteBackup: (id: string) => req<{ ok: boolean }>(`/api/backups/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  updateBackupSchedule: (payload: Partial<BackupScheduleConfig>) =>
    req<{ ok: boolean; schedule: BackupScheduleConfig; next_run_at: string }>('/api/backups/schedule', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  runScheduledBackup: () => req<{ ok: boolean; message: string }>('/api/backups/run-scheduled', { method: 'POST' }),
  stopScheduledBackup: () => req<{ ok: boolean; message: string }>('/api/backups/stop-scheduled', { method: 'POST' }),
  testRemoteSSHBackup: (payload: {
    host: string
    port: number
    username: string
    auth_type: 'password' | 'key'
    password?: string
    private_key?: string
    remote_dir: string
  }) =>
    req<{ result: RemoteSSHTestResult }>('/api/backups/remote/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  // Server Hostname & Panel SSL
  getHostname: () => req<{ hostname: HostnameStatus; managed_zones: string[] }>('/api/system/hostname'),
  updateHostname: (payload: {
    domain: string
    force_https?: boolean
    sync_pureftpd?: boolean
    email?: string
    auto_add_dns?: boolean
  }) => req<{ hostname: HostnameStatus; dns_added?: string }>('/api/system/hostname', {
    method: 'PUT',
    body: JSON.stringify(payload),
  }),
  issueHostnameSSL: (payload: { email?: string; sync_pureftpd?: boolean }) =>
    req<{ hostname: HostnameStatus; ssl: { enabled: boolean; issuer: string; expires_at: string; message: string } }>(
      '/api/system/hostname/ssl/issue',
      { method: 'POST', body: JSON.stringify(payload) },
    ),
  renewHostnameSSL: () =>
    req<{ hostname: HostnameStatus; ssl: { enabled: boolean; issuer: string; expires_at: string; message: string } }>(
      '/api/system/hostname/ssl/renew',
      { method: 'POST' },
    ),
  removeHostnameSSL: () => req<{ hostname: HostnameStatus }>('/api/system/hostname/ssl', { method: 'DELETE' }),

  // Cache Services (Redis & Memcached)
  cacheStatus: () => req<{ cache: CacheStatus }>('/api/cache/status'),
  installCache: (service: 'redis' | 'memcached') =>
    req<{ ok: boolean; message: string }>('/api/cache/install', {
      method: 'POST',
      body: JSON.stringify({ service }),
    }),
  controlCache: (service: 'redis' | 'memcached', action: 'start' | 'stop' | 'restart' | 'flush') =>
    req<{ ok: boolean }>('/api/cache/control', {
      method: 'POST',
      body: JSON.stringify({ service, action }),
    }),
  updateCacheConfig: (payload: { service: 'redis' | 'memcached'; max_memory_mb: number; password?: string }) =>
    req<{ ok: boolean }>('/api/cache/config', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  // PostgreSQL Server & Databases
  postgresStatus: () => req<{ postgres: PostgresStatus }>('/api/postgres/status'),
  installPostgres: () => req<{ ok: boolean; message: string }>('/api/postgres/install', { method: 'POST' }),
  controlPostgres: (action: 'start' | 'stop' | 'restart') =>
    req<{ ok: boolean }>('/api/postgres/control', {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
  listPostgresDBs: (siteId?: string) =>
    req<{ databases: PostgresDBRecord[] }>(
      `/api/postgres/databases${siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''}`,
    ),
  createPostgresDB: (payload: { name: string; username?: string; password?: string; site_id?: string }) =>
    req<{ database: PostgresDBRecord; password: string; host: string; port: number }>('/api/postgres/databases', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  changePostgresPassword: (id: string, password?: string) =>
    req<{ ok: boolean; name: string; username: string; password: string; host: string; port: number }>(
      `/api/postgres/databases/${encodeURIComponent(id)}/password`,
      { method: 'PUT', body: JSON.stringify({ password }) },
    ),
  deletePostgresDB: (id: string) =>
    req(`/api/postgres/databases/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // Email Server (Postfix + Dovecot + OpenDKIM)
  mailStatus: () => req<{ mail: MailStatus }>('/api/mail/status'),
  installMail: (hostname?: string) =>
    req<{ ok: boolean; message: string }>('/api/mail/install', {
      method: 'POST',
      body: JSON.stringify({ hostname: hostname || '' }),
    }),
  controlMail: (action: 'start' | 'stop' | 'restart' | 'flush_queue') =>
    req<{ ok: boolean }>('/api/mail/control', {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
  listMailAccounts: (domain?: string) =>
    req<{ accounts: MailAccount[]; aliases: MailAlias[]; domains?: string[] }>(
      `/api/mail/accounts${domain ? `?domain=${encodeURIComponent(domain)}` : ''}`,
    ),
  createMailAccount: (payload: { local_part: string; domain: string; password: string; quota_mb?: number }) =>
    req<{ account: MailAccount }>('/api/mail/accounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateMailAccount: (id: string, payload: { password?: string; active?: boolean }) =>
    req<{ ok: boolean }>(`/api/mail/accounts/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteMailAccount: (id: string) =>
    req(`/api/mail/accounts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  createMailAlias: (source: string, destination: string) =>
    req<{ alias: MailAlias }>('/api/mail/aliases', {
      method: 'POST',
      body: JSON.stringify({ source, destination }),
    }),
  deleteMailAlias: (id: string) =>
    req(`/api/mail/aliases/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  mailDomainDNS: (domain: string) =>
    req<{ domain: string; server_ip: string; has_bind_zone: boolean; records: MailDNSRecord[] }>(
      `/api/mail/dns/${encodeURIComponent(domain)}`,
    ),
  applyMailDomainDNS: (domain: string) =>
    req<{ ok: boolean; records_applied: number }>(`/api/mail/dns/${encodeURIComponent(domain)}/apply`, {
      method: 'POST',
    }),

  // Built-in Web Apps: Webmail (SnappyMail :8082) & Adminer (PostgreSQL/MySQL :8083)
  webmailStatus: () => req<{ webmail: WebAppStatus }>('/api/webmail/status'),
  installWebmail: () => req<{ ok: boolean; message: string }>('/api/webmail/install', { method: 'POST' }),
  adminerStatus: () => req<{ adminer: WebAppStatus }>('/api/adminer/status'),
  installAdminer: () => req<{ ok: boolean; message: string }>('/api/adminer/install', { method: 'POST' }),

  // Site Redirects (301/302) & Directory Privacy (.htpasswd)
  addSiteRedirect: (
    siteId: string,
    payload: { source_path: string; target_url: string; status_code: number; preserve_path: boolean },
  ) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(siteId)}/redirects`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteSiteRedirect: (siteId: string, rid: string) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(siteId)}/redirects/${encodeURIComponent(rid)}`, {
      method: 'DELETE',
    }),
  upsertProtectedDir: (
    siteId: string,
    payload: { path: string; label?: string; username: string; password: string },
  ) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(siteId)}/protected-dirs`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteProtectedDir: (siteId: string, did: string) =>
    req<{ site: Site }>(`/api/sites/${encodeURIComponent(siteId)}/protected-dirs/${encodeURIComponent(did)}`, {
      method: 'DELETE',
    }),
  deleteProtectedDirUser: (siteId: string, did: string, username: string) =>
    req<{ site: Site }>(
      `/api/sites/${encodeURIComponent(siteId)}/protected-dirs/${encodeURIComponent(did)}/users/${encodeURIComponent(username)}`,
      { method: 'DELETE' },
    ),
}
