import React, { useEffect, useState } from 'react'
import {
  Globe,
  Plus,
  ShieldCheck,
  ShieldAlert,
  Code2,
  ExternalLink,
  Trash2,
  X,
  Copy,
  Check,
  Settings,
  Eye,
  EyeOff,
  Sparkles,
  Cpu,
  LogIn,
  HardDrive,
  ArrowUpDown,
  RefreshCw,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Site } from '../types'

interface Props {
  onSelectSite: (site: Site) => void
  onOpenHostingPanel?: (site: Site) => void
  hostingPortLabel?: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const PHP_VERSIONS = ['8.6', '8.5', '8.4', '8.3', '8.2', '8.1', '7.4']

function formatBytes(bytes?: number): string {
  if (bytes === undefined || bytes === null || Number.isNaN(bytes)) return '—'
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let val = bytes / 1024
  let i = 0
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024
    i++
  }
  return `${val >= 100 ? val.toFixed(0) : val >= 10 ? val.toFixed(1) : val.toFixed(2)} ${units[i]}`
}

function generateStrongPassword(len = 14) {
  const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%'
  const arr = new Uint32Array(len)
  crypto.getRandomValues(arr)
  return Array.from(arr, (n) => chars[n % chars.length]).join('')
}

export function SitesView({ onSelectSite, onOpenHostingPanel, hostingPortLabel, notify }: Props) {
  const { tx } = useI18n()
  const PRESETS = [
    { id: 'php', label: tx('Genel PHP Script', 'General PHP Script'), desc: tx('Standart PHP uygulamaları (/public_html)', 'Standard PHP apps (/public_html)'), pub: 'public_html' },
    { id: 'wordpress', label: 'WordPress', desc: tx('WP kuralları + güvenlik + 1-tık kurulum', 'WP rules + security + 1-click install'), pub: 'public_html' },
    { id: 'laravel', label: 'Laravel / Symfony', desc: tx('Modern MVC yönlendirme (/public)', 'Modern MVC routing (/public)'), pub: 'public' },
    { id: 'mvc', label: tx('CodeIgniter / Özel MVC', 'CodeIgniter / Custom MVC'), desc: 'Front-controller index.php routing', pub: 'public_html' },
    { id: 'nodejs', label: 'Node.js (Reverse Proxy)', desc: tx('Next.js, Express, NestJS, Nuxt (systemd + WebSocket)', 'Next.js, Express, NestJS, Nuxt (systemd + WebSocket)'), pub: 'public_html' },
    { id: 'static', label: tx('Statik HTML / SPA', 'Static HTML / SPA'), desc: tx('PHP olmadan yüksek hızlı statik yayın', 'Ultra-fast static site without PHP'), pub: 'public_html' },
  ]
  const [sites, setSites] = useState<Site[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [showModal, setShowModal] = useState(false)
  const [createdDb, setCreatedDb] = useState<{ name: string; username: string; password: string; host: string } | null>(null)
  const [createdUser, setCreatedUser] = useState<{ username: string; password: string; domain: string } | null>(null)
  const [copied, setCopied] = useState(false)

  // Form
  const [domain, setDomain] = useState('')
  const [includeWWW, setIncludeWWW] = useState(true)
  const [preset, setPreset] = useState('php')
  const [isolated,setIsolated]=useState(false)
  const [phpVer, setPhpVer] = useState('8.5')
  const [pubDir, setPubDir] = useState('public_html')
  const [createDb, setCreateDb] = useState(true)
  const [dbPassword, setDbPassword] = useState('')
  const [createPanelUser, setCreatePanelUser] = useState(true)
  const [panelUsername, setPanelUsername] = useState('')
  const [panelPassword, setPanelPassword] = useState('')
  const [showPanelPass, setShowPanelPass] = useState(true)
  const [installWP, setInstallWP] = useState(false)
  const [nodePort, setNodePort] = useState('')
  const [nodeStartCmd, setNodeStartCmd] = useState('node server.js')
  const [nodeAppDir, setNodeAppDir] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const load = async (forceRefresh = false) => {
    if (forceRefresh) setRefreshing(true)
    else setLoading(true)
    try {
      const res = await api.listSites(forceRefresh)
      setSites(res.sites || [])
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }

  const totalDiskBytes = sites.reduce((acc, s) => acc + (s.disk_bytes || 0), 0)
  const totalBandwidthBytes = sites.reduce((acc, s) => acc + (s.bandwidth_bytes || 0), 0)

  useEffect(() => {
    load()
  }, [])

  const onPresetChange = (p: string) => {
    setPreset(p)
    const found = PRESETS.find((x) => x.id === p)
    if (found) setPubDir(found.pub)
    if (p !== 'wordpress') setInstallWP(false)
  }

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    try {
      const res = await api.createSite({
        domain: domain.trim().toLowerCase(),
        isolated,include_www: includeWWW,
        php_version: preset === 'static' || preset === 'nodejs' ? 'none' : phpVer,
        preset,
        public_subdir: pubDir,
        create_database: createDb,
        database_password: createDb && dbPassword.trim() ? dbPassword.trim() : undefined,
        create_panel_user: createPanelUser,
        panel_username: createPanelUser && panelUsername.trim() ? panelUsername.trim() : undefined,
        panel_password: createPanelUser && panelPassword.trim() ? panelPassword.trim() : undefined,
        install_wordpress: installWP,
        node_port: preset === 'nodejs' && nodePort.trim() ? Number(nodePort.trim()) : undefined,
        node_start_command: preset === 'nodejs' ? nodeStartCmd.trim() || 'node server.js' : undefined,
        node_app_dir: preset === 'nodejs' ? nodeAppDir.trim() : undefined,
      })
      notify(tx(`${res.site.domain} başarıyla oluşturuldu!`, `${res.site.domain} created successfully!`))
      setShowModal(false)
      setDomain('')
      setPanelUsername('')
      setPanelPassword('')
      setDbPassword('')
      setNodePort('')
      setNodeStartCmd('node server.js')
      setNodeAppDir('')
      if (res.database) {
        setCreatedDb(res.database)
      }
      if (res.panel_user) {
        setCreatedUser({ ...res.panel_user, domain: res.site.domain })
      }
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async (site: Site, e: React.MouseEvent) => {
    e.stopPropagation()
    const delFiles = window.confirm(
      tx(
        `"${site.domain}" sitesini silmek istiyor musunuz?\n\nTamam'a basarsanız web sunucusu yapılandırması ve site dosyaları (/var/www/${site.domain}) tamamen silinir.`,
        `Delete site "${site.domain}"?\n\nConfirming will permanently remove the web server vhost config and site files (/var/www/${site.domain}).`,
      ),
    )
    if (!delFiles) return
    try {
      await api.deleteSite(site.id, true)
      notify(tx(`${site.domain} silindi`, `${site.domain} deleted`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyDbInfo = () => {
    if (!createdDb) return
    navigator.clipboard.writeText(
      tx(
        `Host: ${createdDb.host}\nVeritabanı: ${createdDb.name}\nKullanıcı: ${createdDb.username}\nŞifre: ${createdDb.password}`,
        `Host: ${createdDb.host}\nDatabase: ${createdDb.name}\nUsername: ${createdDb.username}\nPassword: ${createdDb.password}`,
      ),
    )
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h2 className="text-xl font-bold text-white">{tx('Siteler & Domainler', 'Sites & Domains')}</h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Nginx / OpenLiteSpeed / LiteSpeed + Multi-PHP sanal sunucularınızı tek panelden yönetin', 'Manage Nginx / OpenLiteSpeed / LiteSpeed + Multi-PHP virtual hosts from one panel')}
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          {!loading && sites.length > 0 && (
            <>
              <div
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#0f1623] border border-[#1e2b45] text-xs text-slate-300"
                title={tx('Tüm domainlerin toplam disk kullanımı', 'Total disk usage across all domains')}
              >
                <HardDrive className="w-3.5 h-3.5 text-cyan-400" />
                <span>{tx('Disk', 'Disk')}:</span>
                <b className="font-mono text-white">{formatBytes(totalDiskBytes)}</b>
              </div>
              <div
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#0f1623] border border-[#1e2b45] text-xs text-slate-300"
                title={tx('Bu ay tüm domainlerin toplam trafik (bandwidth) kullanımı', 'Total monthly bandwidth across all domains')}
              >
                <ArrowUpDown className="w-3.5 h-3.5 text-emerald-400" />
                <span>{tx('Trafik (Ay)', 'Bandwidth (Mo)')}:</span>
                <b className="font-mono text-white">{formatBytes(totalBandwidthBytes)}</b>
              </div>
            </>
          )}
          <button
            type="button"
            disabled={refreshing}
            onClick={() => load(true)}
            title={tx('Disk ve trafik verilerini yenile', 'Refresh disk & bandwidth usage')}
            className="inline-flex items-center justify-center p-2.5 rounded-xl bg-[#0f1623] hover:bg-[#161f30] border border-[#1e2b45] text-slate-300 transition disabled:opacity-50"
          >
            <RefreshCw className={`w-4 h-4 ${refreshing ? 'animate-spin text-emerald-400' : ''}`} />
          </button>
          <button
            onClick={() => setShowModal(true)}
            className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition shadow-lg shadow-emerald-500/20"
          >
            <Plus className="w-4 h-4" /> {tx('Yeni Site Oluştur', 'Create New Site')}
          </button>
        </div>
      </div>

      {/* Created DB Credential Banner */}
      {createdDb && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1 text-sm">
            <div className="font-semibold text-emerald-300">
              {tx('Otomatik Veritabanı Oluşturuldu (Bu şifre yalnızca bir kez gösterilir)', 'Database Created Automatically (Password shown once)')}
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{createdDb.host}</b></span>
              <span>DB: <b>{createdDb.name}</b></span>
              <span>{tx('Kullanıcı', 'User')}: <b>{createdDb.username}</b></span>
              <span>{tx('Şifre', 'Password')}: <b className="text-emerald-300">{createdDb.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={copyDbInfo}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 text-xs font-medium"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? tx('Kopyalandı', 'Copied') : tx('Bilgileri Kopyala', 'Copy Credentials')}
            </button>
            <button
              onClick={() => setCreatedDb(null)}
              className="p-1.5 text-slate-400 hover:text-white"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* Created Panel User Credential Banner */}
      {createdUser && (
        <div className="bg-cyan-500/10 border border-cyan-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1 text-sm">
            <div className="font-semibold text-cyan-300">
              {tx('Site Müşteri Paneli Hesabı Oluşturuldu', 'Site Customer Panel Account Created')} ({createdUser.domain})
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>{tx('Adres', 'URL')}: <b>{window.location.origin}</b></span>
              <span>{tx('Kullanıcı', 'User')}: <b>{createdUser.username}</b></span>
              <span>{tx('Şifre', 'Password')}: <b className="text-cyan-300">{createdUser.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => {
                navigator.clipboard.writeText(
                  tx(
                    `Panel: ${window.location.origin}\nSite: ${createdUser.domain}\nKullanıcı: ${createdUser.username}\nŞifre: ${createdUser.password}`,
                    `Panel: ${window.location.origin}\nSite: ${createdUser.domain}\nUsername: ${createdUser.username}\nPassword: ${createdUser.password}`,
                  ),
                )
                notify(tx('Panel giriş bilgileri kopyalandı', 'Panel credentials copied'))
              }}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-cyan-500/20 hover:bg-cyan-500/30 text-cyan-200 text-xs font-medium"
            >
              <Copy className="w-3.5 h-3.5" /> {tx('Kopyala', 'Copy')}
            </button>
            <button onClick={() => setCreatedUser(null)} className="p-1.5 text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* Sites Grid */}
      {loading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4 animate-pulse">
          {[1, 2].map((i) => (
            <div key={i} className="h-36 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
          ))}
        </div>
      ) : sites.length === 0 ? (
        <div className="bg-[#0f1623] border border-dashed border-[#24334d] rounded-2xl p-12 text-center">
          <Globe className="w-10 h-10 text-slate-600 mx-auto mb-3" />
          <h3 className="text-base font-semibold text-white">{tx('Henüz hiç site eklenmemiş', 'No sites added yet')}</h3>
          <p className="text-sm text-slate-400 mt-1 max-w-md mx-auto">
            {tx('İlk PHP sitenizi, WordPress kurulumunuzu veya Laravel projenizi birkaç saniyede oluşturun.', 'Create your first PHP site, WordPress installation, or Laravel project in seconds.')}
          </p>
          <button
            onClick={() => setShowModal(true)}
            className="mt-5 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition"
          >
            <Plus className="w-4 h-4" /> {tx('İlk Siteyi Oluştur', 'Create First Site')}
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {sites.map((site) => (
            <div
              key={site.id}
              onClick={() => onSelectSite(site)}
              className="group cursor-pointer bg-[#0f1623] hover:bg-[#131c2e] border border-[#1e2b45] hover:border-emerald-500/40 rounded-2xl p-5 transition flex flex-col justify-between gap-4"
            >
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="w-2 h-2 rounded-full bg-emerald-400 shrink-0" />
                    <h3 className="text-base font-bold text-white truncate group-hover:text-emerald-300 transition">
                      {site.domain}
                    </h3>
                  </div>
                  <div className="text-xs text-slate-500 font-mono mt-1 truncate">
                    {site.root_dir}/{site.public_subdir}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <a
                    href={`${site.ssl_enabled ? 'https' : 'http'}://${site.domain}`}
                    target="_blank"
                    rel="noreferrer"
                    onClick={(e) => e.stopPropagation()}
                    className="p-2 rounded-lg bg-[#161f30] hover:bg-[#22304a] text-slate-300 transition"
                    title={tx('Siteyi Aç', 'Open Site')}
                  >
                    <ExternalLink className="w-3.5 h-3.5" />
                  </a>
                  <button
                    onClick={(e) => handleDelete(site, e)}
                    className="p-2 rounded-lg bg-[#161f30] hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition"
                    title={tx('Siteyi Sil', 'Delete Site')}
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2.5 px-3 py-2 rounded-xl bg-[#090d16] border border-[#1a253b]">
                <div className="flex items-center gap-2 min-w-0">
                  <HardDrive className={`w-3.5 h-3.5 shrink-0 ${(site.disk_bytes || 0) >= 1024 * 1024 * 1024 ? 'text-amber-400' : 'text-cyan-400'}`} />
                  <div className="min-w-0">
                    <div className="text-[10px] text-slate-500 leading-tight">{tx('Disk Kullanımı', 'Disk Usage')}</div>
                    <div className="text-xs font-mono font-semibold text-white truncate">{formatBytes(site.disk_bytes)}</div>
                  </div>
                </div>
                <div
                  className="flex items-center gap-2 min-w-0 border-l border-[#1a253b] pl-2.5"
                  title={site.requests ? tx(`Bu ay ${site.requests.toLocaleString()} istek`, `${site.requests.toLocaleString()} requests this month`) : undefined}
                >
                  <ArrowUpDown className="w-3.5 h-3.5 shrink-0 text-emerald-400" />
                  <div className="min-w-0">
                    <div className="text-[10px] text-slate-500 leading-tight">{tx('Bandwidth (Aylık)', 'Bandwidth (Monthly)')}</div>
                    <div className="text-xs font-mono font-semibold text-white truncate">{formatBytes(site.bandwidth_bytes)}</div>
                  </div>
                </div>
              </div>

              <div className="flex items-center justify-between flex-wrap gap-2 pt-3 border-t border-[#1a253b]">
                <div className="flex items-center gap-2 flex-wrap">
                  {site.preset === 'nodejs' ? (
                    <span className="inline-flex items-center gap-1 text-xs font-semibold px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-300 border border-emerald-500/30 font-mono">
                      <Cpu className="w-3.5 h-3.5" />
                      Node.js :{site.node?.port || 3000}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 text-xs font-semibold px-2.5 py-1 rounded-lg bg-indigo-500/15 text-indigo-300 border border-indigo-500/25">
                      <Code2 className="w-3.5 h-3.5" />
                      {site.php_version === 'none' ? tx('Statik', 'Static') : `PHP ${site.php_version}`}
                    </span>
                  )}
                  <span className="text-xs px-2.5 py-1 rounded-lg bg-slate-800/80 text-slate-300 capitalize">
                    {site.preset}
                  </span>
                  {site.ssl_enabled ? (
                    <span className="inline-flex items-center gap-1 text-xs font-medium px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-300 border border-emerald-500/25">
                      <ShieldCheck className="w-3.5 h-3.5" /> HTTPS
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 text-xs px-2.5 py-1 rounded-lg bg-amber-500/10 text-amber-300 border border-amber-500/20">
                      <ShieldAlert className="w-3.5 h-3.5" /> {tx('SSL Yok', 'No SSL')}
                    </span>
                  )}
                </div>

                <div className="flex items-center gap-2">
                  {onOpenHostingPanel && (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        onOpenHostingPanel(site)
                      }}
                      title={tx(
                        `Bu sitenin VeloHost Hosting Panelini (${hostingPortLabel || ':2082/:2083'}) aç`,
                        `Open this site's VeloHost Hosting Panel (${hostingPortLabel || ':2082/:2083'})`,
                      )}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-300 text-xs font-semibold transition"
                    >
                      <LogIn className="w-3.5 h-3.5" /> VeloHost
                      {hostingPortLabel && <span className="font-mono text-[10px] opacity-80">{hostingPortLabel}</span>}
                    </button>
                  )}
                  <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-400 group-hover:translate-x-0.5 transition">
                    <Settings className="w-3.5 h-3.5" /> {tx('Yönet', 'Manage')}
                  </span>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Create Site Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-lg shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">{tx('Yeni Site / Uygulama Oluştur', 'Create New Site / App')}</h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={handleCreate} className="p-6 space-y-4 max-h-[82vh] overflow-y-auto">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Alan Adı (Domain)', 'Domain Name')}</label>
                <input
                  type="text"
                  required
                  placeholder="example.com"
                  value={domain}
                  onChange={(e) => setDomain(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white focus:outline-none focus:border-emerald-500"
                />
                <label className="inline-flex items-center gap-2 mt-2 text-xs text-slate-400 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={includeWWW}
                    onChange={(e) => setIncludeWWW(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                  />
                  {tx(`www.${domain || 'example.com'} alias olarak eklensin`, `Include www.${domain || 'example.com'} as alias`)}
                </label>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Script / Framework Türü', 'Script / Framework Preset')}</label>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  {PRESETS.map((p) => (
                    <button
                      type="button"
                      key={p.id}
                      onClick={() => onPresetChange(p.id)}
                      className={`text-left p-3 rounded-xl border transition ${
                        preset === p.id
                          ? 'bg-emerald-500/10 border-emerald-500/50 text-white'
                          : 'bg-[#090d16] border-[#1e2b45] text-slate-300 hover:border-slate-600'
                      }`}
                    >
                      <div className="text-xs font-semibold">{p.label}</div>
                      <div className="text-[11px] text-slate-500 mt-0.5">{p.desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              {preset === 'nodejs' ? (
                <div className="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/30 space-y-3">
                  <div className="text-xs font-semibold text-emerald-300 flex items-center gap-1.5">
                    <Cpu className="w-3.5 h-3.5" />
                    {tx('Node.js Uygulama Ayarları (Reverse Proxy + systemd)', 'Node.js App Settings (Reverse Proxy + systemd)')}
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Port (boş = otomatik)', 'Port (blank = auto)')}</label>
                      <input
                        type="number"
                        min={1024}
                        max={65535}
                        value={nodePort}
                        onChange={(e) => setNodePort(e.target.value)}
                        placeholder="3000"
                        className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Başlatma Komutu', 'Start Command')}</label>
                      <input
                        type="text"
                        value={nodeStartCmd}
                        onChange={(e) => setNodeStartCmd(e.target.value)}
                        placeholder="node server.js"
                        className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                  </div>
                  <div>
                    <label className="block text-[11px] text-slate-400 mb-1">{tx('Uygulama Alt Dizini (opsiyonel)', 'App Subdirectory (optional)')}</label>
                    <input
                      type="text"
                      value={nodeAppDir}
                      onChange={(e) => setNodeAppDir(e.target.value)}
                      placeholder={tx('Boş bırakırsanız /var/www/<domain> kullanılır', 'Leave blank for /var/www/<domain>')}
                      className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                    />
                  </div>
                </div>
              ) : (
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('PHP Sürümü', 'PHP Version')}</label>
                    <select
                      value={phpVer}
                      disabled={preset === 'static'}
                      onChange={(e) => setPhpVer(e.target.value)}
                      className="w-full px-3 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white focus:outline-none focus:border-emerald-500 disabled:opacity-50"
                    >
                      {PHP_VERSIONS.map((v) => (
                        <option key={v} value={v}>
                          PHP {v} {v === '8.5' ? tx('(Önerilen)', '(Recommended)') : v === '8.2' ? tx('(Destek sonu 31.12.2026)', '(EOL 2026-12-31)') : ['8.1','7.4'].includes(v) ? tx('(Destek bitti)', '(EOL)') : ''}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Document Root Alt Dizini', 'Document Root Subdirectory')}</label>
                    <input
                      type="text"
                      value={pubDir}
                      onChange={(e) => setPubDir(e.target.value)}
                      className="w-full px-3 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white font-mono focus:outline-none focus:border-emerald-500"
                    />
                  </div>
                </div>
              )}

              <div className="space-y-3 pt-2 border-t border-[#1e2b45]">
                <label className="flex items-center gap-2.5 text-sm text-slate-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createDb}
                    onChange={(e) => setCreateDb(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                  />
                  {tx('Otomatik MariaDB veritabanı & kullanıcı oluştur', 'Automatically create MariaDB database & user')}
                </label>

                {createDb && (
                  <div className="pl-6">
                    <label className="block text-[11px] font-medium text-slate-400 mb-1">
                      {tx('Veritabanı Şifresi (Opsiyonel — boş bırakılırsa otomatik üretilir)', 'Database Password (Optional — auto-generated if blank)')}
                    </label>
                    <div className="flex gap-2">
                      <input
                        type="text"
                        minLength={dbPassword ? 6 : undefined}
                        value={dbPassword}
                        onChange={(e) => setDbPassword(e.target.value)}
                        placeholder={tx('En az 6 karakter veya boş bırakın...', 'Min 6 chars or leave blank...')}
                        className="flex-1 px-3 py-1.5 bg-[#090d16] border border-[#1e2b45] rounded-lg text-xs font-mono text-white focus:outline-none focus:border-emerald-500"
                      />
                      <button
                        type="button"
                        onClick={() => setDbPassword(generateStrongPassword(16))}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-[11px] text-emerald-300 font-medium shrink-0"
                      >
                        <Sparkles className="w-3 h-3" /> {tx('Üret', 'Generate')}
                      </button>
                    </div>
                  </div>
                )}

                <label className="flex items-center gap-2.5 text-sm text-emerald-200 cursor-pointer">
                  <input type="checkbox" checked={isolated} onChange={e=>setIsolated(e.target.checked)}/>
                  {tx('Ayrı Linux kullanıcısı ve uygulama havuzu (Nginx)','Dedicated Linux user and application pool (Nginx)')}
                </label>
                <label className="flex items-center gap-2.5 text-sm text-cyan-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createPanelUser}
                    onChange={(e) => setCreatePanelUser(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-cyan-500"
                  />
                  {tx('Bu site için müşteri paneli hesabı oluştur (Site bazlı yetki)', 'Create customer panel account for this site')}
                </label>

                {createPanelUser && (
                  <div className="pl-6 grid grid-cols-1 sm:grid-cols-2 gap-2.5 p-3 rounded-xl bg-[#090d16] border border-cyan-500/20">
                    <div>
                      <label className="block text-[11px] font-medium text-slate-400 mb-1">
                        {tx('Kullanıcı Adı (Opsiyonel)', 'Username (Optional)')}
                      </label>
                      <input
                        type="text"
                        value={panelUsername}
                        onChange={(e) => setPanelUsername(e.target.value)}
                        placeholder={domain ? domain.replace(/[^a-z0-9]/gi, '').slice(0, 14) : 'siteuser'}
                        className="w-full px-3 py-1.5 bg-[#0f1623] border border-[#1e2b45] rounded-lg text-xs font-mono text-white focus:outline-none focus:border-cyan-500"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-medium text-slate-400 mb-1">
                        {tx('Şifre (En az 6 karakter)', 'Password (Min 6 chars)')}
                      </label>
                      <div className="flex gap-1.5">
                        <div className="relative flex-1">
                          <input
                            type={showPanelPass ? 'text' : 'password'}
                            minLength={panelPassword ? 6 : undefined}
                            value={panelPassword}
                            onChange={(e) => setPanelPassword(e.target.value)}
                            placeholder={tx('Otomatik veya yazın...', 'Auto or type...')}
                            className="w-full pl-2.5 pr-8 py-1.5 bg-[#0f1623] border border-[#1e2b45] rounded-lg text-xs font-mono text-white focus:outline-none focus:border-cyan-500"
                          />
                          <button
                            type="button"
                            onClick={() => setShowPanelPass((v) => !v)}
                            className="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                            title={showPanelPass ? tx('Gizle', 'Hide') : tx('Göster', 'Show')}
                          >
                            {showPanelPass ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                          </button>
                        </div>
                        <button
                          type="button"
                          onClick={() => {
                            setPanelPassword(generateStrongPassword(14))
                            setShowPanelPass(true)
                          }}
                          className="inline-flex items-center gap-1 px-2 py-1.5 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 text-[11px] text-cyan-300 font-medium shrink-0"
                          title={tx('Güçlü şifre üret', 'Generate strong password')}
                        >
                          <Sparkles className="w-3 h-3" />
                        </button>
                      </div>
                    </div>
                  </div>
                )}

                {preset === 'wordpress' && (
                  <label className="flex items-center gap-2.5 text-sm text-emerald-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={installWP}
                      onChange={(e) => setInstallWP(e.target.checked)}
                      className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                    />
                    {tx('WordPress son sürümü otomatik indir ve kur', 'Automatically download & install latest WordPress')}
                  </label>
                )}
              </div>

              <div className="flex items-center justify-end gap-2 pt-3">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="px-4 py-2 rounded-xl bg-[#161f30] text-sm text-slate-300 hover:bg-[#1f2c44]"
                >
                  {tx('İptal', 'Cancel')}
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="px-5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  {submitting ? tx('Oluşturuluyor...', 'Creating...') : tx('Siteyi Oluştur', 'Create Site')}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
