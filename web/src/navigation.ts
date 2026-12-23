export type AdminTab =
  | 'dashboard' | 'monitor' | 'fleet'
  | 'sites' | 'plans' | 'users' | 'operations' | 'crons'
  | 'databases' | 'php' | 'litespeed' | 'cache' | 'mail' | 'dns' | 'ftp'
  | 'security' | 'autossl' | 'backups' | 'terminal' | 'updates' | 'settings'

export type Destination = {
  tab: AdminTab
  database?: 'mariadb' | 'postgresql'
  phpVersion?: string
  cache?: 'redis' | 'memcached'
  settings?: import('./components/SettingsView').SettingsSection
}

export function serviceTarget(unit: string): Destination | undefined {
  switch (unit) {
    case 'nginx':
    case 'openlitespeed':
    case 'lsws':
      return { tab: 'litespeed' }
    case 'mariadb':
    case 'postgresql':
      return { tab: 'databases', database: unit }
    case 'redis-server':
    case 'memcached':
      return { tab: 'cache', cache: unit === 'redis-server' ? 'redis' : unit }
    case 'postfix':
    case 'dovecot':
    case 'opendkim':
      return { tab: 'mail' }
    case 'bind9':
    case 'named':
      return { tab: 'dns' }
    case 'pure-ftpd':
      return { tab: 'ftp' }
    case 'fail2ban':
      return { tab: 'security' }
    default: {
      const php = /^php(\d+\.\d+)-fpm$/.exec(unit)
      return php ? { tab: 'php', phpVersion: php[1] } : undefined
    }
  }
}

export function serviceState(status: string, tx: (tr: string, en: string) => string) {
  switch (status) {
    case 'active': return tx('Çalışıyor', 'Running')
    case 'inactive': return tx('Durdu', 'Stopped')
    case 'failed': return tx('Hata', 'Failed')
    case 'activating': return tx('Başlatılıyor', 'Starting')
    case 'deactivating': return tx('Durduruluyor', 'Stopping')
    case 'refreshing':
    case 'reloading': return tx('Yenileniyor', 'Reloading')
    case 'maintenance': return tx('Bakımda', 'Maintenance')
    default: return tx('Bilinmiyor', 'Unknown')
  }
}
