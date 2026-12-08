import type {
  Activity,
  AuthMe,
  AutoSSLStatusResponse,
  CronJob,
  DatabaseRecord,
  FileEntry,
  FTPAccount,
  FTPStatus,
  LiteSpeedStatus,
  LiveMonitorReport,
  MetricsResponse,
  OpenLiteSpeedStatus,
  PanelUser,
  PHPIni,
  PHPVersionInfo,
  Site,
  SitePermissions,
  UpdatesReport,
} from './types'

async function req<T>(url: string, init?: RequestInit): Promise<T> {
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
  login: (username: string, password: string) =>
    req<{
      username: string
      role: 'admin' | 'site'
      site_id?: string
      site_domain?: string
      permissions?: SitePermissions
      mode: 'linux' | 'mock'
      version: string
    }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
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

  listSites: () => req<{ sites: Site[] }>('/api/sites'),
  getSite: (id: string) => req<{ site: Site }>(`/api/sites/${encodeURIComponent(id)}`),
  createSite: (payload: {
    domain: string
    include_www: boolean
    php_version: string
    preset: string
    public_subdir?: string
    create_database: boolean
    install_wordpress: boolean
    create_panel_user?: boolean
    panel_username?: string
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
}
