export interface SitePermissions {
  mail?: boolean
  node?: boolean
  php: boolean
  ssl: boolean
  files: boolean
  databases: boolean
  ftp: boolean
  crons: boolean
  logs: boolean
  vhost: boolean
  dns?: boolean
  backups?: boolean
}

export interface PanelUser {
  id: string
  username: string
  site_id: string
  site_domain: string
  permissions: SitePermissions
  active: boolean
  created_at: string
}

export interface AuthMe {
  uses_root_password?: boolean
  authenticated: boolean
  username?: string
  role?: 'admin' | 'site'
  site_id?: string
  site_domain?: string
  permissions?: SitePermissions
  mode: 'linux' | 'mock'
  version: string
  panel_mode?: 'admin' | 'hosting'
  admin_port?: number
  admin_tls_port?: number
  hosting_port?: number
  hosting_tls_port?: number
}

export interface ServiceInfo {
  unselected?: boolean
  name: string
  label: string
  active: boolean
  status: string
}

export interface SystemMetrics {
  hostname: string
  os: string
  kernel: string
  arch?: string
  virtualization?: string
  timezone?: string
  ip_address: string
  ipv6_address?: string
  uptime_seconds: number
  cpu_model?: string
  cpu_cores: number
  cpu_mhz?: number
  cpu_cache?: string
  cpu_percent: number
  load_1: number
  load_5: number
  load_15: number
  mem_total_mb: number
  mem_used_mb: number
  mem_avail_mb?: number
  mem_cached_mb?: number
  mem_percent: number
  swap_total_mb?: number
  swap_used_mb?: number
  swap_percent?: number
  disk_total_gb: number
  disk_used_gb: number
  disk_free_gb?: number
  disk_percent: number
  disk_fs?: string
  mode: string
  web_engine?: 'nginx' | 'openlitespeed' | 'litespeed'
  services: ServiceInfo[]
}

export interface OpenLiteSpeedStatus {
  installed: boolean
  active: boolean
  web_engine: 'nginx' | 'openlitespeed' | 'litespeed'
  version: string
  webadmin_port: number
  quic_enabled: boolean
  lsphp_versions: string[]
  install_running: boolean
  install_log: string
}

export interface LiteSpeedStatus {
  nginx_status: string
  installed: boolean
  active: boolean
  web_engine: 'nginx' | 'openlitespeed' | 'litespeed'
  version: string
  edition: string
  license_status: string
  license_type: 'enterprise' | 'trial' | 'missing'
  serial_masked: string
  webadmin_port: number
  quic_enabled: boolean
  lsphp_versions: string[]
  install_running: boolean
  install_log: string
}

export interface MetricsResponse {
  metrics: SystemMetrics
  summary: {
    sites: number
    ssl_sites: number
    databases: number
  }
}

export interface NodeConfig {
  enabled: boolean
  port: number
  start_command: string
  app_dir: string
  env_vars: string
  auto_start: boolean
}

export interface NodeRuntimeInfo {
  installed: boolean
  node_version: string
  npm_version: string
  node_path: string
  npm_path: string
}

export interface NodeAppStatus {
  runtime: NodeRuntimeInfo
  service_name: string
  active: boolean
  state: string
  enabled: boolean
  pid: number
  memory_mb: number
  uptime?: string
  port: number
  port_open: boolean
  app_dir: string
  has_package_json: boolean
  scripts?: string[]
}

export interface SiteRedirect {
  id: string
  source_path: string
  target_url: string
  status_code: number
  preserve_path: boolean
  created_at: string
}

export interface ProtectedDir {
  id: string
  path: string
  label: string
  users: string[]
  created_at: string
}

export interface WebAppStatus {
  name: string
  installed: boolean
  version?: string
  port: number
  install_dir: string
  install_running: boolean
  install_log?: string
}

export interface Site {
  isolated?: boolean
  id: string
  domain: string
  aliases: string[]
  root_dir: string
  public_subdir: string
  php_version: string
  redirects?: SiteRedirect[]
  protected_dirs?: ProtectedDir[]
  preset: 'php' | 'wordpress' | 'laravel' | 'mvc' | 'static' | 'nodejs'
  ssl_enabled: boolean
  force_https: boolean
  ssl_expires_at?: string
  ssl_issuer?: string
  lscache_enabled?: boolean
  node?: NodeConfig
  disk_bytes?: number
  bandwidth_bytes?: number
  requests?: number
  status: string
  created_at: string
  updated_at: string
}

export interface PHPIni {
  memory_limit: string
  upload_max_filesize: string
  post_max_size: string
  max_execution_time: string
  max_input_vars: string
  display_errors: string
}

export interface PHPVersionInfo {
  version: string
  full_version?: string
  lsphp_version?: string
  installed: boolean
  active: boolean
  socket_path: string
  ini_path: string
  extensions: string[]
  settings: PHPIni
}

export interface FileEntry {
  name: string
  path: string
  is_dir: boolean
  size: number
  mode: string
  mod_time: string
}

export interface DatabaseRecord {
  id: string
  name: string
  username: string
  site_id?: string
  site_domain?: string
  size_mb: number
  tables: number
  created_at: string
}

export interface Activity {
  id: string
  action: string
  target: string
  status: 'ok' | 'error'
  detail: string
  created_at: string
}

export interface CronJob {
  id: string
  name: string
  site_id?: string
  site_domain?: string
  user: 'www-data' | 'root'
  schedule: string
  command: string
  enabled: boolean
  last_run_at?: string
  last_status?: 'ok' | 'error'
  last_output?: string
  created_at: string
  updated_at: string
}

export interface PHPInstallStatus {
  running: boolean
  version?: string
  log?: string
}

export interface ComponentUpdate {
  id: 'linux' | 'kernel' | 'php' | 'mariadb' | 'phpmyadmin' | 'litespeed' | 'nginx'
  name: string
  installed: boolean
  current_version: string
  latest_version: string
  update_available: boolean
  packages?: string[]
  detail?: string
}

export interface UpdatesReport {
  checked_at: string
  os_pretty_name?: string
  running_kernel?: string
  reboot_required?: boolean
  reboot_packages?: string[]
  total_available: number
  updating: boolean
  updating_target?: string
  update_log?: string
  components: ComponentUpdate[]
}

export interface AutoSSLSiteResult {
  domain: string
  action: 'issued' | 'renewed' | 'valid' | 'skipped_dns' | 'error'
  message: string
}

export interface AutoSSLStatusResponse {
  autossl: {
    enabled: boolean
    daily_hour: number
    daily_minute: number
    email: string
    auto_issue_new: boolean
    force_https_new: boolean
    last_run_at?: string
    last_status?: string
    last_log?: string
    last_results?: AutoSSLSiteResult[]
    next_run_at: string
    running: boolean
    total_sites: number
    ssl_active: number
    server_ip: string
  }
  sites: {
    id: string
    domain: string
    ssl_enabled: boolean
    force_https: boolean
    issuer: string
    expires_at: string
    days_left: number
  }[]
}

export interface NetInterfaceStat {
  name: string
  rx_bytes_sec: number
  tx_bytes_sec: number
  rx_total: number
  tx_total: number
}

export interface TrafficPoint {
  time: string
  rx_bytes_sec: number
  tx_bytes_sec: number
  cpu_percent: number
  mem_percent: number
}

export interface SoftwareUsage {
  name: string
  key: string
  category: 'web' | 'php' | 'db' | 'panel' | 'system'
  user: string
  instances: number
  cpu_percent: number
  mem_mb: number
  mem_percent: number
}

export interface ProcessUsage {
  pid: number
  user: string
  name: string
  command: string
  cpu_percent: number
  mem_mb: number
  mem_percent: number
}

export interface LiveMonitorReport {
  timestamp: string
  cpu_percent: number
  mem_used_mb: number
  mem_total_mb: number
  mem_percent: number
  rx_bytes_sec: number
  tx_bytes_sec: number
  rx_total_bytes: number
  tx_total_bytes: number
  interfaces: NetInterfaceStat[]
  history: TrafficPoint[]
  software: SoftwareUsage[]
  top_processes: ProcessUsage[]
}

export interface FTPStatus {
  installed: boolean
  active: boolean
  host: string
  port: number
  passive_range: string
  tls_enabled: boolean
}

export interface FTPAccount {
  id: string
  username: string
  site_id: string
  site_domain: string
  directory: string
  created_at: string
}

export interface DNSRecord {
  id: string
  type: 'A' | 'AAAA' | 'CNAME' | 'MX' | 'TXT' | 'NS' | 'SRV' | 'CAA'
  name: string
  value: string
  ttl: number
  priority?: number
}

export interface DNSZone {
  id: string
  domain: string
  site_id?: string
  primary_ns: string
  secondary_ns: string
  admin_email: string
  serial: number
  records: DNSRecord[]
  created_at: string
  updated_at: string
}

export interface DNSStatus {
  installed: boolean
  active: boolean
  version: string
  server_ip: string
  port53_open: boolean
  install_running: boolean
  install_log?: string
}

export interface FirewallRule {
  index: number
  to: string
  action: string
  from: string
}

export interface Fail2banJail {
  name: string
  currently_failed: number
  currently_banned: number
  total_banned: number
  banned_ips: string[]
}

export interface SecurityCheck {
  id: string
  title: string
  status: 'ok' | 'warn' | 'fail'
  detail: string
}

export interface SecurityReport {
  score: number
  ufw_installed: boolean
  ufw_active: boolean
  firewall_rules: FirewallRule[]
  fail2ban_installed: boolean
  fail2ban_active: boolean
  jails: Fail2banJail[]
  ssh_port: string
  ssh_password_auth: string
  ssh_permit_root: string
  unattended_upgrades: boolean
  sysctl_hardened: boolean
  initial_creds_present: boolean
  checks: SecurityCheck[]
  hardening_running: boolean
  hardening_log?: string
}

export interface RateLimitStats {
  locked_ips: string[]
  tracked_ips: number
  max_attempts: number
  window_minutes: number
  lockout_minutes: number
}

export interface BackupRecord {
  id: string
  scope: 'site' | 'full'
  site_id?: string
  site_domain: string
  filename: string
  file_path: string
  size_bytes: number
  includes_files: boolean
  includes_db: boolean
  includes_config: boolean
  database_names?: string[]
  trigger: 'manual' | 'scheduled'
  status: 'ok' | 'error'
  note?: string
  created_at: string
}

export interface RemoteSSHBackupConfig {
  enabled: boolean
  host: string
  port: number
  username: string
  auth_type: 'password' | 'key'
  password?: string
  private_key?: string
  has_password?: boolean
  has_private_key?: boolean
  remote_dir: string
  prune_previous: boolean
  remote_keep: number
  delete_local: boolean
  last_sync_at?: string
  last_sync_status?: string
  last_sync_message?: string
}

export interface RemoteSSHTestResult {
  ok: boolean
  hostname: string
  remote_dir: string
  disk_free: string
  existing_files: number
  message: string
}

export interface BackupScheduleConfig {
  enabled: boolean
  frequency: 'daily' | 'weekly'
  backups_per_week: number
  weekdays: number[]
  hour: number
  minute: number
  retention: number
  scope: 'sites' | 'full'
  include_files: boolean
  include_db: boolean
  remote_ssh: RemoteSSHBackupConfig
  last_run_at?: string
  last_status?: string
  last_log?: string
}

export interface BackupSchedulerProgress {
  running: boolean
  current_site?: string
  phase?: string
  completed: number
  total: number
  started_at?: string
  live_log?: string
}

export interface BackupStorageStats {
  dir: string
  used_bytes: number
  free_bytes: number
  file_count: number
}

export interface HostnameStatus {
  system_hostname: string
  server_ip: string
  domain: string
  dns_resolved_ips: string[]
  dns_ready: boolean
  ssl_enabled: boolean
  force_https: boolean
  ssl_issuer?: string
  ssl_expires_at?: string
  email?: string
  sync_pureftpd: boolean
  active_engine: string
  panel_https_url?: string
  panel_direct_https_url?: string
  panel_http_url?: string
  updated_at?: string
}


export interface RedisStatus {
  installed: boolean
  active: boolean
  version: string
  host: string
  port: number
  max_memory_mb: number
  used_memory_mb: number
  connected_clients: number
  total_keys: number
  hit_rate_percent: number
  uptime_seconds: number
  password_set: boolean
  php_extensions?: string[]
}

export interface MemcachedStatus {
  installed: boolean
  active: boolean
  version: string
  host: string
  port: number
  max_memory_mb: number
  used_memory_mb: number
  curr_items: number
  connections: number
  hit_rate_percent: number
  uptime_seconds: number
  php_extensions?: string[]
}

export interface CacheStatus {
  redis: RedisStatus
  memcached: MemcachedStatus
  install_running: boolean
  install_service?: string
  install_log?: string
}

export interface PostgresStatus {
  installed: boolean
  active: boolean
  version: string
  host: string
  port: number
  php_extensions?: string[]
  install_running: boolean
  install_log?: string
}

export interface PostgresDBRecord {
  id: string
  name: string
  username: string
  site_id?: string
  site_domain?: string
  size_mb: number
  created_at: string
}

export interface MailStatus {
  installed: boolean
  postfix_installed: boolean
  postfix_active: boolean
  postfix_version: string
  dovecot_installed: boolean
  dovecot_active: boolean
  dovecot_version: string
  opendkim_installed: boolean
  opendkim_active: boolean
  fail2ban_mail_jails: boolean
  mail_hostname: string
  server_ip: string
  queue_count: number
  tls_enabled: boolean
  install_running: boolean
  install_log?: string
}

export interface MailAccount {
  id: string
  email: string
  domain: string
  local_part: string
  quota_mb: number
  active: boolean
  created_at: string
}

export interface MailAlias {
  id: string
  source: string
  domain: string
  destination: string
  created_at: string
}

export interface MailDNSRecord {
  type: string
  name: string
  value: string
  priority?: number
  ttl: number
}
