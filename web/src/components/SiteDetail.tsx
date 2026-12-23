import React, { useEffect, useState } from 'react'
import {
  ArrowLeft,
  Code2,
  ShieldCheck,
  FolderOpen,
  FileCode2,
  Terminal,
  ExternalLink,
  RefreshCw,
  Save,
  Trash2,
  Download,
  Lock,
  Clock,
  HardDriveUpload,
  Users,
  Database,
  Cpu,
  Mail,
  LogIn,
  Globe2,
  Archive,
  ArrowRightLeft,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Site } from '../types'
import { FileManager } from './FileManager'
import { CronJobsView } from './CronJobsView'
import { FTPView } from './FTPView'
import { PanelUsersView } from './PanelUsersView'
import { DatabasesView } from './DatabasesView'
import { NodeAppView } from './NodeAppView'
import { MailView } from './MailView'
import { DNSView } from './DNSView'
import { BackupsView } from './BackupsView'
import { SiteRedirectsPrivacyView } from './SiteRedirectsPrivacyView'

interface Props {
  site: Site
  onBack: () => void
  onUpdated: (site: Site) => void
  onOpenHostingPanel?: (site: Site) => void
  hostingPortLabel?: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const PHP_VERSIONS = ['8.6', '8.5', '8.4', '8.3', '8.2', '8.1', '7.4']

export function SiteDetail({ site: initialSite, onBack, onUpdated, onOpenHostingPanel, hostingPortLabel, notify }: Props) {
  const { tx } = useI18n()
  const [site, setSite] = useState<Site>(initialSite)
  const [tab, setTab] = useState<'general' | 'nodejs' | 'ssl' | 'dns' | 'mail' | 'backups' | 'files' | 'redirects' | 'databases' | 'ftp' | 'crons' | 'users' | 'nginx' | 'logs'>(
    initialSite.preset === 'nodejs' ? 'nodejs' : 'general',
  )

  // General form
  const [phpVer, setPhpVer] = useState(site.php_version)
  const [preset, setPreset] = useState<string>(site.preset)
  const [pubDir, setPubDir] = useState(site.public_subdir)
  const [aliases, setAliases] = useState((site.aliases || []).join(', '))
  const [savingGeneral, setSavingGeneral] = useState(false)
  const [installingWP, setInstallingWP] = useState(false)

  // SSL
  const [sslEmail, setSslEmail] = useState('')
  const [sslLoading, setSslLoading] = useState(false)

  // Nginx / OpenLiteSpeed / LiteSpeed VHost
  const [nginxCfg, setNginxCfg] = useState('')
  const [vhostEngine, setVhostEngine] = useState<'nginx' | 'openlitespeed' | 'litespeed'>('nginx')
  const [savingNginx, setSavingNginx] = useState(false)

  // Logs
  const [logType, setLogType] = useState<'error' | 'access'>('error')
  const [logs, setLogs] = useState('')

  const refreshSite = async () => {
    try {
      const res = await api.getSite(site.id)
      setSite(res.site)
      setPhpVer(res.site.php_version)
      setPreset(res.site.preset)
      setPubDir(res.site.public_subdir)
      setAliases((res.site.aliases || []).join(', '))
      onUpdated(res.site)
    } catch {}
  }

  useEffect(() => {
    refreshSite()
  }, [initialSite.id])

  useEffect(() => {
    if (tab === 'nginx') {
      api
        .getNginx(site.id)
        .then((r) => {
          setNginxCfg(r.config)
          setVhostEngine((r.engine as 'nginx' | 'openlitespeed' | 'litespeed') || 'nginx')
        })
        .catch((e) => notify(e.message, 'err'))
    }
    if (tab === 'logs') {
      loadLogs(logType)
    }
  }, [tab, logType])

  const loadLogs = async (kind: 'error' | 'access') => {
    try {
      const r = await api.getLogs(site.id, kind)
      setLogs(r.logs)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const saveGeneral = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingGeneral(true)
    try {
      const aliasList = aliases
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean)
      const res = await api.updateSite(site.id, {
        php_version: preset === 'static' || preset === 'nodejs' ? 'none' : phpVer,
        preset,
        public_subdir: pubDir,
        aliases: aliasList,
      })
      setSite(res.site)
      onUpdated(res.site)
      notify(tx('Site ayarları ve web sunucusu yapılandırması güncellendi!', 'Site settings and web server config updated!'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSavingGeneral(false)
    }
  }

  const quickSwitchPHP = async (ver: string) => {
    setPhpVer(ver)
    try {
      const res = await api.updateSite(site.id, { php_version: ver })
      setSite(res.site)
      onUpdated(res.site)
      notify(tx(`${site.domain} → PHP ${ver} aktif edildi`, `${site.domain} → PHP ${ver} enabled`))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const issueSSL = async () => {
    setSslLoading(true)
    try {
      const res = await api.issueSSL(site.id, sslEmail)
      setSite(res.site)
      onUpdated(res.site)
      notify(res.ssl?.message || tx("Let's Encrypt SSL kuruldu!", "Let's Encrypt SSL installed!"))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSslLoading(false)
    }
  }

  const toggleForceHTTPS = async () => {
    try {
      const res = await api.updateSite(site.id, { force_https: !site.force_https })
      setSite(res.site)
      onUpdated(res.site)
      notify(
        res.site.force_https
          ? tx('HTTP → HTTPS zorunlu yönlendirme açıldı', 'Force HTTP → HTTPS enabled')
          : tx('HTTPS yönlendirme kapatıldı', 'Force HTTPS disabled'),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const renewSSL = async () => {
    setSslLoading(true)
    try {
      const res = await api.renewSSL(site.id)
      setSite(res.site)
      onUpdated(res.site)
      notify(tx('SSL sertifikası yenilendi', 'SSL certificate renewed'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSslLoading(false)
    }
  }

  const removeSSL = async () => {
    if (!window.confirm(tx('Bu sitede HTTPS / SSL devre dışı bırakılsın mı?', 'Disable HTTPS / SSL for this site?'))) return
    try {
      const res = await api.removeSSL(site.id)
      setSite(res.site)
      onUpdated(res.site)
      notify(tx('SSL devre dışı bırakıldı', 'SSL disabled'))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const saveNginx = async () => {
    setSavingNginx(true)
    try {
      await api.saveNginx(site.id, nginxCfg, vhostEngine)
      notify(
        vhostEngine === 'litespeed'
          ? tx('LiteSpeed Enterprise VHost yapılandırması kaydedildi ve uygulandı!', 'LiteSpeed Enterprise VHost config saved & applied!')
          : vhostEngine === 'openlitespeed'
            ? tx('OpenLiteSpeed VHost yapılandırması kaydedildi ve uygulandı!', 'OpenLiteSpeed VHost config saved & applied!')
            : tx('Nginx yapılandırması doğrulandı (nginx -t) ve uygulandı!', 'Nginx config validated (nginx -t) & applied!'),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSavingNginx(false)
    }
  }

  const toggleLSCache = async () => {
    try {
      const res = await api.updateSite(site.id, { lscache_enabled: !site.lscache_enabled })
      setSite(res.site)
      onUpdated(res.site)
      notify(res.site.lscache_enabled ? tx('LSCache (LiteSpeed Cache) açıldı', 'LSCache enabled') : tx('LSCache kapatıldı', 'LSCache disabled'))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const installWP = async () => {
    if (!window.confirm(tx('WordPress son sürümü sitenin public dizinine indirilip kurulsun mu?', 'Download and install latest WordPress into the public directory?'))) return
    setInstallingWP(true)
    try {
      await api.installWordPress(site.id)
      notify(tx('WordPress başarıyla kuruldu! Siteyi açıp kurulumu tamamlayabilirsiniz.', 'WordPress installed! Open your site to complete setup.'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setInstallingWP(false)
    }
  }

  const tabs = [
    { id: 'general', label: tx('Genel & PHP', 'Overview & PHP'), icon: Code2 },
    { id: 'nodejs', label: 'Node.js App', icon: Cpu },
    { id: 'ssl', label: 'SSL / HTTPS', icon: ShieldCheck },
    { id: 'dns', label: tx('DNS Kayıtları', 'DNS Records'), icon: Globe2 },
    { id: 'mail', label: tx('E-posta', 'Email'), icon: Mail },
    { id: 'backups', label: tx('Yedeklemeler', 'Backups'), icon: Archive },
    { id: 'files', label: tx('Dosya Yöneticisi', 'File Manager'), icon: FolderOpen },
    { id: 'redirects', label: tx('Yönlendirme & Koruma', 'Redirects & Privacy'), icon: ArrowRightLeft },
    { id: 'databases', label: tx('Veritabanları', 'Databases'), icon: Database },
    { id: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), icon: HardDriveUpload },
    { id: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), icon: Clock },
    { id: 'users', label: tx('Hosting Hesabı', 'Hosting Accounts'), icon: Users },
    { id: 'nginx', label: 'VHost Config', icon: FileCode2 },
    { id: 'logs', label: tx('Loglar', 'Logs'), icon: Terminal },
  ] as const

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            className="p-2 rounded-xl bg-[#161f30] hover:bg-[#22304a] text-slate-300 transition"
          >
            <ArrowLeft className="w-4 h-4" />
          </button>
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <h2 className="text-lg font-bold text-white">{site.domain}</h2>
              {onOpenHostingPanel && (
                <button
                  type="button"
                  onClick={() => onOpenHostingPanel(site)}
                  className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-300 text-xs font-semibold transition"
                >
                  <LogIn className="w-3.5 h-3.5" /> VeloHost
                  {hostingPortLabel && <span className="font-mono text-[10px] opacity-80">{hostingPortLabel}</span>}
                </button>
              )}
              {site.preset === 'nodejs' ? (
                <span className="text-xs px-2 py-0.5 rounded-md bg-emerald-500/15 text-emerald-300 font-semibold font-mono">
                  Node.js :{site.node?.port || 3000}
                </span>
              ) : (
                <span className="text-xs px-2 py-0.5 rounded-md bg-indigo-500/15 text-indigo-300 font-semibold">
                  {site.php_version === 'none' ? tx('Statik', 'Static') : `PHP ${site.php_version}`}
                </span>
              )}
              {site.ssl_enabled && (
                <span className="text-xs px-2 py-0.5 rounded-md bg-emerald-500/15 text-emerald-300 font-semibold">
                  {tx('HTTPS Aktif', 'HTTPS Active')}
                </span>
              )}
            </div>
            <div className="text-xs font-mono text-slate-500 mt-0.5">
              {site.root_dir}/{site.public_subdir}
            </div>
          </div>
        </div>
        <a
          href={`${site.ssl_enabled ? 'https' : 'http'}://${site.domain}`}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-emerald-300 border border-[#24334d]"
        >
          {tx('Siteyi Ziyaret Et', 'Visit Site')} <ExternalLink className="w-3.5 h-3.5" />
        </a>
      </div>

      {/* Tabs */}
      <div className="flex items-center gap-1.5 overflow-x-auto pb-1">
        {tabs.map((t) => {
          const Icon = t.icon
          const active = tab === t.id
          return (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className={`inline-flex items-center gap-2 px-4 py-2.5 rounded-xl text-xs font-semibold whitespace-nowrap transition ${
                active
                  ? 'bg-emerald-500 text-slate-950 shadow-lg shadow-emerald-500/20'
                  : 'bg-[#0f1623] text-slate-400 hover:text-white border border-[#1e2b45]'
              }`}
            >
              <Icon className="w-3.5 h-3.5" /> {t.label}
            </button>
          )
        })}
      </div>

      {/* Tab Content */}
      {tab === 'nodejs' ? (
        <NodeAppView
          site={site}
          onSiteUpdated={(updated) => {
            setSite(updated)
            setPreset(updated.preset)
            setPhpVer(updated.php_version)
            onUpdated(updated)
          }}
          notify={notify}
        />
      ) : (
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 sm:p-6">
        {tab === 'general' && (
          <div className="space-y-6">
            {/* Instant Multi-PHP Switcher */}
            {preset !== 'static' && preset !== 'nodejs' && (
              <div>
                <h3 className="text-sm font-semibold text-white mb-2">{tx('Hızlı PHP Sürüm Değiştirici', 'Quick PHP Version Switcher')}</h3>
                <p className="text-xs text-slate-400 mb-3">
                  {tx('Tıkladığınız anda web sunucusu anında seçilen PHP sürümüne geçirilir.', 'Instantly switches this site to the selected PHP version.')}
                </p>
                <div className="flex flex-wrap gap-2">
                  {PHP_VERSIONS.map((v) => (
                    <button
                      key={v}
                      onClick={() => quickSwitchPHP(v)}
                      className={`px-4 py-2 rounded-xl text-sm font-bold border transition ${
                        site.php_version === v
                          ? 'bg-indigo-500 text-white border-indigo-400 shadow-lg shadow-indigo-500/25'
                          : 'bg-[#090d16] text-slate-300 border-[#1e2b45] hover:border-indigo-500/50'
                      }`}
                    >
                      PHP {v}
                    </button>
                  ))}
                </div>
              </div>
            )}

            <form onSubmit={saveGeneral} className="grid grid-cols-1 md:grid-cols-2 gap-4 pt-5 border-t border-[#1a253b]">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">Script / Preset</label>
                <select
                  value={preset}
                  onChange={(e) => setPreset(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                >
                  <option value="php">{tx('Genel PHP Script', 'General PHP Script')}</option>
                  <option value="wordpress">WordPress</option>
                  <option value="laravel">Laravel / Symfony</option>
                  <option value="mvc">{tx('CodeIgniter / Özel MVC', 'CodeIgniter / Custom MVC')}</option>
                  <option value="nodejs">Node.js (Reverse Proxy)</option>
                  <option value="static">{tx('Statik HTML / SPA', 'Static HTML / SPA')}</option>
                </select>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Document Root Alt Dizini', 'Document Root Subdirectory')}</label>
                <input
                  type="text"
                  value={pubDir}
                  onChange={(e) => setPubDir(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>

              <div className="md:col-span-2">
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx("Ek Domain / Alias'lar (virgülle ayırın)", 'Extra Domains / Aliases (comma separated)')}
                </label>
                <input
                  type="text"
                  value={aliases}
                  onChange={(e) => setAliases(e.target.value)}
                  placeholder="www.example.com, app.example.com"
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>

              <div className="md:col-span-2 flex items-center justify-between p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
                <div>
                  <div className="text-xs font-semibold text-white">LiteSpeed Cache (LSCache)</div>
                  <div className="text-[11px] text-slate-400">
                    {tx('OpenLiteSpeed / LiteSpeed Enterprise motoru aktifken sayfa düzeyinde sunucu önbelleğini etkinleştirir', 'Enables server-level page caching when OpenLiteSpeed or LiteSpeed Enterprise is active')}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={toggleLSCache}
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold transition ${
                    site.lscache_enabled || site.preset === 'wordpress'
                      ? 'bg-amber-500/20 text-amber-300 border border-amber-500/40'
                      : 'bg-slate-800 text-slate-400'
                  }`}
                >
                  {site.lscache_enabled || site.preset === 'wordpress' ? tx('Aktif', 'Active') : tx('Kapalı', 'Off')}
                </button>
              </div>

              <div className="md:col-span-2 flex flex-wrap items-center justify-between gap-3 pt-2">
                <button
                  type="button"
                  onClick={installWP}
                  disabled={installingWP}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/30 text-cyan-300 text-xs font-semibold transition"
                >
                  <Download className="w-3.5 h-3.5" />
                  {installingWP ? tx('WordPress İndiriliyor...', 'Downloading WordPress...') : tx('Tek Tıkla WordPress Kur', '1-Click Install WordPress')}
                </button>

                <button
                  type="submit"
                  disabled={savingGeneral}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition"
                >
                  <Save className="w-4 h-4" />
                  {savingGeneral ? tx('Kaydediliyor...', 'Saving...') : tx('Ayarları Uygula', 'Apply Settings')}
                </button>
              </div>
            </form>
          </div>
        )}

        {tab === 'ssl' && (
          <div className="space-y-5 max-w-2xl">
            <div className="flex items-start justify-between gap-4 p-4 rounded-xl bg-[#090d16] border border-[#1a253b]">
              <div>
                <div className="flex items-center gap-2">
                  <Lock className={`w-5 h-5 ${site.ssl_enabled ? 'text-emerald-400' : 'text-slate-500'}`} />
                  <h3 className="text-sm font-bold text-white">
                    {site.ssl_enabled ? tx("Let's Encrypt SSL Aktif", "Let's Encrypt SSL Active") : tx('SSL Sertifikası Kurulu Değil', 'No SSL Certificate Installed')}
                  </h3>
                </div>
                <p className="text-xs text-slate-400 mt-1">
                  {site.ssl_enabled
                    ? `${tx('Sağlayıcı', 'Issuer')}: ${site.ssl_issuer || "Let's Encrypt"} • ${tx('Bitiş Tarihi', 'Expires')}: ${site.ssl_expires_at || tx('Otomatik yenilenir', 'Auto-renews')}`
                    : tx("Ücretsiz Let's Encrypt SSL sertifikası almak için domain DNS A kaydının bu sunucu IP adresine yönlenmiş olması gerekir.", "Point your domain DNS A record to this server IP to issue a free Let's Encrypt SSL certificate.")}
                </p>
              </div>
            </div>

            {!site.ssl_enabled ? (
              <div className="space-y-3">
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">
                    {tx("Let's Encrypt Bildirim E-postası (Opsiyonel)", "Let's Encrypt Notification Email (Optional)")}
                  </label>
                  <input
                    type="email"
                    value={sslEmail}
                    onChange={(e) => setSslEmail(e.target.value)}
                    placeholder="admin@example.com"
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  />
                </div>
                <button
                  onClick={issueSSL}
                  disabled={sslLoading}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  <ShieldCheck className="w-4 h-4" />
                  {sslLoading ? tx('Sertifika Alınıyor (Certbot)...', 'Issuing Certificate (Certbot)...') : tx("Ücretsiz Let's Encrypt SSL Kur", "Issue Free Let's Encrypt SSL")}
                </button>
              </div>
            ) : (
              <div className="space-y-4">
                <div className="flex items-center justify-between p-4 rounded-xl bg-[#090d16] border border-[#1a253b]">
                  <div>
                    <div className="text-sm font-medium text-white">{tx('HTTP → HTTPS Zorunlu Yönlendirme', 'Force HTTP → HTTPS Redirect')}</div>
                    <div className="text-xs text-slate-400">{tx('Tüm HTTP isteklerini 301 ile HTTPS adresine yönlendirir', 'Redirects all HTTP traffic to HTTPS with 301 status')}</div>
                  </div>
                  <button
                    onClick={toggleForceHTTPS}
                    className={`px-3.5 py-1.5 rounded-lg text-xs font-semibold transition ${
                      site.force_https
                        ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/40'
                        : 'bg-slate-800 text-slate-400'
                    }`}
                  >
                    {site.force_https ? tx('Açık', 'On') : tx('Kapalı', 'Off')}
                  </button>
                </div>

                <div className="flex flex-wrap gap-2">
                  <button
                    onClick={renewSSL}
                    disabled={sslLoading}
                    className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-slate-200"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${sslLoading ? 'animate-spin' : ''}`} /> {tx('Sertifikayı Yenile', 'Renew Certificate')}
                  </button>
                  <button
                    onClick={removeSSL}
                    className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-xs font-semibold text-rose-300"
                  >
                    <Trash2 className="w-3.5 h-3.5" /> {tx("SSL'i Devre Dışı Bırak", 'Disable SSL')}
                  </button>
                </div>
              </div>
            )}
          </div>
        )}

        {tab === 'dns' && <DNSView isAdmin siteId={site.id} siteDomain={site.domain} notify={notify} />}

        {tab === 'backups' && <BackupsView isAdmin={false} siteId={site.id} siteDomain={site.domain} notify={notify} />}

        {tab === 'files' && <FileManager site={site} notify={notify} />}

        {tab === 'redirects' && (
          <SiteRedirectsPrivacyView
            site={site}
            onSiteUpdated={(updated) => {
              setSite(updated)
              onUpdated(updated)
            }}
            notify={notify}
          />
        )}

        {tab === 'databases' && <DatabasesView fixedSiteId={site.id} isAdmin notify={notify} />}

        {tab === 'mail' && <MailView isAdmin fixedDomain={site.domain} notify={notify} />}

        {tab === 'ftp' && <FTPView fixedSite={site} notify={notify} />}

        {tab === 'crons' && <CronJobsView fixedSite={site} notify={notify} />}

        {tab === 'users' && <PanelUsersView fixedSite={site} notify={notify} />}

        {tab === 'nginx' && (
          <div className="space-y-3">
            <div className="flex items-center justify-between flex-wrap gap-2">
              <p className="text-xs text-slate-400">
                {tx('Aktif motor', 'Active engine')}: <b className="text-white uppercase">{vhostEngine}</b>{' '}
                {vhostEngine === 'nginx' ? (
                  <>
                    — {tx('Kaydettiğinizde', 'Automatically validated via')} <code className="text-emerald-300">nginx -t</code> {tx('ile otomatik doğrulanır.', 'on save.')}
                  </>
                ) : (
                  <>
                    — {tx('LiteSpeed / OpenLiteSpeed VHost', 'LiteSpeed / OpenLiteSpeed VHost')} (<code className="text-amber-300">.htaccess</code> + LSPHP).
                  </>
                )}
              </p>
              <button
                onClick={saveNginx}
                disabled={savingNginx}
                className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs"
              >
                <Save className="w-3.5 h-3.5" /> {savingNginx ? tx('Uygulanıyor...', 'Applying...') : tx('Doğrula ve Kaydet', 'Validate & Save')}
              </button>
            </div>
            <textarea
              value={nginxCfg}
              onChange={(e) => setNginxCfg(e.target.value)}
              rows={20}
              spellCheck={false}
              className="w-full p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-emerald-100 font-mono text-xs leading-relaxed focus:outline-none focus:border-emerald-500"
            />
          </div>
        )}

        {tab === 'logs' && (
          <div className="space-y-3">
            <div className="flex items-center justify-between flex-wrap gap-2">
              <div className="flex items-center gap-2">
                <button
                  onClick={() => setLogType('error')}
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${
                    logType === 'error' ? 'bg-rose-500/20 text-rose-300 border border-rose-500/40' : 'bg-[#090d16] text-slate-400'
                  }`}
                >
                  Error Log
                </button>
                <button
                  onClick={() => setLogType('access')}
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${
                    logType === 'access' ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/40' : 'bg-[#090d16] text-slate-400'
                  }`}
                >
                  Access Log
                </button>
              </div>
              <div className="flex items-center gap-2">
                <button
                  onClick={() => loadLogs(logType)}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#161f30] text-xs text-slate-200"
                >
                  <RefreshCw className="w-3.5 h-3.5" /> {tx('Yenile', 'Refresh')}
                </button>
                <button
                  onClick={async () => {
                    await api.clearLogs(site.id, logType)
                    notify(tx('Log temizlendi', 'Log cleared'))
                    loadLogs(logType)
                  }}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-rose-500/15 text-xs text-rose-300"
                >
                  <Trash2 className="w-3.5 h-3.5" /> {tx('Temizle', 'Clear')}
                </button>
              </div>
            </div>
            <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-[420px] overflow-auto whitespace-pre-wrap">
              {logs || tx('(Log yükleniyor...)', '(Loading logs...)')}
            </pre>
          </div>
        )}
      </div>
      )}
    </div>
  )
}
