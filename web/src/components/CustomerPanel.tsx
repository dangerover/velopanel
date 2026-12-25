import type { MailTab } from './MailView'
import React, { Suspense, useEffect, useState } from 'react'
import {
  Zap,
  Globe,
  Code2,
  ShieldCheck,
  FolderOpen,
  Database,
  HardDriveUpload,
  Clock,
  Terminal,
  FileCode2,
  KeyRound,
  LogOut,
  ExternalLink,
  Menu,
  X,
  Save,
  RefreshCw,
  Trash2,
  Download,
  Lock,
  Globe2,
  Archive,
  Cpu,
  Mail,
  ArrowLeft,
  ArrowRightLeft,
  Users,
  LayoutGrid,
  Search,
  Server,
} from 'lucide-react'
import { api } from '../api'
import { useI18n, LangSwitch } from '../i18n'
import { ThemeSwitch } from '../theme'
import type { AuthMe, Site } from '../types'
import { FileManager } from './FileManager'
import { AccountSecurity, Plans } from './HostingSuite'
import { DatabasesView } from './DatabasesView'
import { FTPView } from './FTPView'
import { CronJobsView } from './CronJobsView'
import { DNSView } from './DNSView'
import { BackupsView } from './BackupsView'
import { NodeAppView } from './NodeAppView'
import { MailView } from './MailView'
import { PanelUsersView } from './PanelUsersView'
import { SiteRedirectsPrivacyView } from './SiteRedirectsPrivacyView'

const TerminalView = React.lazy(() =>
  import('./TerminalView').then((m) => ({ default: m.TerminalView })),
)

interface Props {
  auth: AuthMe
  sites?: Site[]
  onSwitchSite?: (site: Site) => void
  onReturnToAdmin?: () => void
  adminUrl?: string
  onLogout: () => void
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const PHP_VERSIONS = ['8.6', '8.5', '8.4', '8.3', '8.2', '8.1', '7.4']

export function CustomerPanel({ auth, sites, onSwitchSite, onReturnToAdmin, adminUrl, onLogout, notify }: Props) {
  const { tx } = useI18n()
  const perms = auth.permissions || {
    php: false,
    ssl: false,
    files: false,
    databases: false,
    ftp: false,
    crons: false,
    logs: false,
    vhost: false,
    dns: false,
    backups: false,
  }

  const allowNode=perms.node ?? perms.php
  const allowMail=perms.mail ?? true
  const [site, setSite] = useState<Site | null>(null)
  const [mobileMenu, setMobileMenu] = useState(false)
  const [mailTab, setMailTab] = useState<MailTab>('accounts')
  const openMail = (target: MailTab) => {
    setMailTab(target)
    setTab('mail')
  }
  const openGeneral = (target: string) => {
    setTab('overview')
    requestAnimationFrame(() => document.getElementById(target)?.focus())
  }
  const [engine, setEngine] = useState<'mariadb' | 'postgresql'>('mariadb')
  const [redirectsSubTab, setRedirectsSubTab] = useState<'redirects' | 'privacy'>('redirects')
  const [toolSearch, setToolSearch] = useState('')

  const defaultTab = 'tools'
  const [tab, setTab] = useState<string>(defaultTab)

  // PHP/Site form
  const [preset, setPreset] = useState('php')
  const [pubDir, setPubDir] = useState('public_html')
  const [aliases, setAliases] = useState('')
  const [savingGen, setSavingGen] = useState(false)
  const [installingWP, setInstallingWP] = useState(false)

  // SSL
  const [sslEmail, setSslEmail] = useState('')
  const [sslBusy, setSslBusy] = useState(false)

  // VHost
  const [vhostCfg, setVhostCfg] = useState('')
  const [vhostEngine, setVhostEngine] = useState('litespeed')
  const [savingVhost, setSavingVhost] = useState(false)

  // Logs
  const [logType, setLogType] = useState<'error' | 'access'>('error')
  const [logs, setLogs] = useState('')

  // Password
  const [curPass, setCurPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [confirmPass, setConfirmPass] = useState('')
  const [savingPass, setSavingPass] = useState(false)

  const loadSite = async () => {
    if (!auth.site_id) return
    try {
      const res = await api.getSite(auth.site_id)
      setSite(res.site)
      setPreset(res.site.preset)
      setPubDir(res.site.public_subdir)
      setAliases((res.site.aliases || []).join(', '))
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    loadSite()
  }, [auth.site_id])

  useEffect(() => {
    if (!site) return
    if (tab === 'vhost' && perms.vhost) {
      api
        .getNginx(site.id)
        .then((r) => {
          setVhostCfg(r.config)
          setVhostEngine(r.engine || 'litespeed')
        })
        .catch((e) => notify(e.message, 'err'))
    }
    if (tab === 'logs' && perms.logs) {
      api
        .getLogs(site.id, logType)
        .then((r) => setLogs(r.logs))
        .catch((e) => notify(e.message, 'err'))
    }
  }, [tab, logType, site?.id])

  const isAdminMode = Boolean(onReturnToAdmin || adminUrl || auth.role === 'admin')
  const hostingPort = auth.hosting_port || 2082
  const hostingTlsPort = auth.hosting_tls_port || 2083
  const hostName = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1'
  const pmaUrl = `http://${hostName}:8081`
  const webmailUrl = `http://${hostName}:8082`
  const adminerUrl = `http://${hostName}:8083/?pgsql=127.0.0.1`
  const canRedirects = Boolean(isAdminMode || perms.php || perms.vhost)
  const canPrivacy = Boolean(isAdminMode || perms.files || perms.vhost)
  const canRedirectsPrivacy = canRedirects || canPrivacy
  const canTerminal = Boolean(isAdminMode || (site?.isolated && perms.files))

  if (!site) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-[#090d16] text-slate-400 text-sm">
        {tx('Hosting paneli yükleniyor...', 'Loading hosting panel...')}
      </div>
    )
  }

  const navItems = [
    { id: 'tools', label: tx('VeloHost Araçları', 'VeloHost Tools'), icon: LayoutGrid },
    ...(perms.php ? [{ id: 'overview', label: tx('Genel & PHP', 'Overview & PHP'), icon: Code2 }] : []),
    ...(allowNode ? [{ id: 'nodejs', label: 'Node.js App', icon: Cpu }] : []),
    ...(perms.ssl ? [{ id: 'ssl', label: 'SSL / HTTPS', icon: ShieldCheck }] : []),
    ...(canRedirectsPrivacy ? [{ id: 'redirects', label: tx('Yönlendirme & Koruma', 'Redirects & Privacy'), icon: ArrowRightLeft }] : []),
    ...(perms.dns ? [{ id: 'dns', label: tx('DNS Kayıtları', 'DNS Records'), icon: Globe2 }] : []),
    ...(allowMail ? [{ id: 'mail', label: tx('E-posta Hesapları', 'Email Accounts'), icon: Mail }] : []),
    ...(perms.backups ? [{ id: 'backups', label: tx('Yedeklemeler', 'Backups'), icon: Archive }] : []),
    ...(perms.files ? [{ id: 'files', label: tx('Dosya Yöneticisi', 'File Manager'), icon: FolderOpen }] : []),
    ...(perms.databases ? [{ id: 'databases', label: tx('Veritabanları', 'Databases'), icon: Database }] : []),
    ...(perms.ftp ? [{ id: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), icon: HardDriveUpload }] : []),
    ...(perms.crons ? [{ id: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), icon: Clock }] : []),
    ...(canTerminal ? [{ id: 'terminal', label: tx('Web Terminali', 'Web Terminal'), icon: Terminal }] : []),
    ...(perms.logs ? [{ id: 'logs', label: tx('Loglar', 'Logs'), icon: FileCode2 }] : []),
    ...(perms.vhost ? [{ id: 'vhost', label: 'VHost Config', icon: FileCode2 }] : []),
    ...(isAdminMode ? [{ id: 'users', label: tx('Hosting Hesapları', 'Hosting Accounts'), icon: Users }] : []),
    ...(!isAdminMode ? [{ id: 'password', label: tx('Şifre ve Güvenlik', 'Password & Security'), icon: KeyRound }] : []),
  ]

  type ToolCard = {
    id: string
    label: string
    desc: string
    icon: any
    color: string
    action: () => void
  }

  const toolGroups: { title: string; items: ToolCard[] }[] = [
    {
      title: tx('Dosyalar & Yedekleme', 'Files & Backups'),
      items: [
        ...(perms.files
          ? [{ id: 'files', label: tx('Dosya Yöneticisi', 'File Manager'), desc: tx('Dosya yükle, düzenle, ZIP aç', 'Upload, edit code, unzip'), icon: FolderOpen, color: 'text-amber-400 bg-amber-500/15 border-amber-500/25', action: () => setTab('files') }]
          : []),
        ...(perms.ftp
          ? [{ id: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), desc: tx('Pure-FTPd / FTPS kullanıcıları', 'Pure-FTPd / FTPS accounts'), icon: HardDriveUpload, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => setTab('ftp') }]
          : []),
        ...(perms.backups
          ? [{ id: 'backups', label: tx('Yedekleme & Geri Yükleme', 'Backup & Restore'), desc: tx('Site dosyaları + DB yedeği al', 'Archive & restore files + DB'), icon: Archive, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => setTab('backups') }]
          : []),
      ],
    },
    {
      title: tx('Veritabanları', 'Databases'),
      items: [
        ...(perms.databases
          ? [
              { id: 'mysql', label: tx('MySQL / MariaDB', 'MySQL / MariaDB'), desc: tx('Veritabanı, kullanıcı, SQL dışa aktarma', 'Databases, users, SQL export'), icon: Database, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => { setEngine('mariadb'); setTab('databases') } },
              { id: 'postgres', label: 'PostgreSQL', desc: tx('PostgreSQL DB & rol yönetimi', 'PostgreSQL DB & role management'), icon: Database, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => { setEngine('postgresql'); setTab('databases') } },
              { id: 'pma', label: 'phpMyAdmin', desc: tx('Web tabanlı MySQL arayüzü (:8081)', 'Web MySQL administration (:8081)'), icon: ExternalLink, color: 'text-indigo-400 bg-indigo-500/15 border-indigo-500/25', action: () => window.open(pmaUrl, '_blank', 'noreferrer') },
              { id: 'adminer', label: 'Adminer (PostgreSQL)', desc: tx('PostgreSQL & MySQL web istemcisi (:8083)', 'PostgreSQL & MySQL web client (:8083)'), icon: ExternalLink, color: 'text-sky-400 bg-sky-500/15 border-sky-500/25', action: () => window.open(adminerUrl, '_blank', 'noreferrer') },
            ]
          : []),
      ],
    },
    {
      title: tx('Alan Adları, DNS & Güvenlik', 'Domains, DNS & Security'),
      items: [
        ...(perms.dns
          ? [{ id: 'dns', label: tx('DNS Bölge Editörü', 'DNS Zone Editor'), desc: tx('A, AAAA, CNAME, MX, TXT, NS kayıtları', 'A, AAAA, CNAME, MX, TXT, NS records'), icon: Globe2, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => setTab('dns') }]
          : []),
        ...(perms.ssl
          ? [{ id: 'ssl', label: 'SSL / TLS (AutoSSL)', desc: tx("Ücretsiz Let's Encrypt & HTTPS Zorunlu", "Free Let's Encrypt & Force HTTPS"), icon: ShieldCheck, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => setTab('ssl') }]
          : []),
        ...(perms.php
          ? [{ id: 'aliases', label: tx('Alias & Document Root', 'Aliases & Document Root'), desc: tx('Ek domainler ve kök dizin ayarları', 'Addon aliases & public directory'), icon: Globe, color: 'text-indigo-400 bg-indigo-500/15 border-indigo-500/25', action: () => openGeneral('site-aliases') }]
          : []),
        ...(canRedirects
          ? [{ id: 'redirects_tool', label: tx('Yönlendirmeler (301/302)', 'Redirects (301/302)'), desc: tx('URL & dizin yönlendirme kuralları', 'URL & path redirect rules'), icon: ArrowRightLeft, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => { setRedirectsSubTab('redirects'); setTab('redirects') } }]
          : []),
        ...(canPrivacy
          ? [{ id: 'privacy_tool', label: tx('Dizin Koruma (.htpasswd)', 'Directory Privacy (.htpasswd)'), desc: tx('Klasörleri HTTP şifresiyle kilitle', 'Password-protect directories via HTTP Basic Auth'), icon: Lock, color: 'text-amber-400 bg-amber-500/15 border-amber-500/25', action: () => { setRedirectsSubTab('privacy'); setTab('redirects') } }]
          : []),
        ...(perms.vhost
          ? [{ id: 'vhost', label: 'VHost Config', desc: tx('LiteSpeed / OpenLiteSpeed / Nginx config', 'LiteSpeed / OpenLiteSpeed / Nginx config'), icon: FileCode2, color: 'text-amber-400 bg-amber-500/15 border-amber-500/25', action: () => setTab('vhost') }]
          : []),
      ],
    },
    {
      title: tx('E-posta', 'Email'),
      items: !allowMail ? [] : [
        { id: 'mail', label: tx('E-posta Hesapları', 'Email Accounts'), desc: tx(`@${site.domain} posta kutuları, IMAP/SMTP`, `@${site.domain} mailboxes, IMAP/SMTP`), icon: Mail, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => openMail('accounts') },
        { id: 'webmail', label: tx('Webmail (SnappyMail)', 'Webmail (SnappyMail)'), desc: tx('Tarayıcıdan e-posta oku ve gönder (:8082)', 'Browser webmail client (:8082)'), icon: ExternalLink, color: 'text-sky-400 bg-sky-500/15 border-sky-500/25', action: () => window.open(webmailUrl, '_blank', 'noreferrer') },
        { id: 'mail_alias', label: tx('Yönlendirmeler', 'Forwarders'), desc: tx('E-posta adreslerini yönlendir', 'Forward incoming mail'), icon: Mail, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => openMail('aliases') },
        { id: 'mail_dns', label: tx('E-posta DNS Kayıtları', 'Email DNS Records'), desc: 'MX, SPF, DKIM, DMARC', icon: ShieldCheck, color: 'text-indigo-400 bg-indigo-500/15 border-indigo-500/25', action: () => openMail('dns') },
      ],
    },
    {
      title: tx('Yazılım & Performans', 'Software & Performance'),
      items: [
        ...(allowNode?[{ id: 'nodejs', label: tx('Node.js Uygulaması', 'Node.js App Manager'), desc: tx('Reverse Proxy, systemd, npm & loglar', 'Reverse Proxy, systemd, npm & logs'), icon: Cpu, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => setTab('nodejs') }]:[]),
        ...(perms.php && preset !== 'static' && preset !== 'nodejs'
          ? [
              { id: 'php', label: tx('Multi-PHP Sürüm Seçici', 'Multi-PHP Selector'), desc: tx('PHP 7.4 – 8.6 anlık geçiş & LSCache', 'Instant PHP 7.4 – 8.6 & LSCache'), icon: Code2, color: 'text-indigo-400 bg-indigo-500/15 border-indigo-500/25', action: () => openGeneral('site-php') },
            ] : []),
        ...(perms.php && perms.files
          ? [
              { id: 'wp', label: tx('1-Tık WordPress', '1-Click WordPress'), desc: tx('Son sürüm WordPress hızlı kurulum', 'Latest WordPress instant installer'), icon: Download, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => openGeneral('install-wordpress') },
            ]
          : []),
      ],
    },
    {
      title: tx('Gelişmiş & Hesap', 'Advanced & Account'),
      items: [
        ...(perms.crons
          ? [{ id: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), desc: tx('Zamanlanmış PHP, Laravel, WP-Cron görevleri', 'Scheduled PHP, Laravel, WP-Cron tasks'), icon: Clock, color: 'text-amber-400 bg-amber-500/15 border-amber-500/25', action: () => setTab('crons') }]
          : []),
        ...(canTerminal
          ? [{ id: 'terminal', label: tx('Web Terminali (SSH)', 'Web Terminal (Shell)'), desc: tx('Tarayıcı içinde canlı interaktif bash konsolu', 'Interactive live bash shell in browser'), icon: Terminal, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => setTab('terminal') }]
          : []),
        ...(perms.logs
          ? [{ id: 'logs', label: tx('Hata & Erişim Logları', 'Error & Access Logs'), desc: tx('Canlı web sunucusu log inceleme', 'Live web server log viewer'), icon: FileCode2, color: 'text-rose-400 bg-rose-500/15 border-rose-500/25', action: () => setTab('logs') }]
          : []),
        ...(isAdminMode
          ? [{ id: 'users', label: tx('Hosting Hesapları', 'Hosting Accounts'), desc: tx('Bu siteye erişen panel kullanıcıları', 'Panel accounts assigned to this site'), icon: Users, color: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/25', action: () => setTab('users') }]
          : [{ id: 'password', label: tx('Şifre & Güvenlik', 'Password & Security'), desc: tx('Panel parolası ve 2FA', 'Panel password and MFA'), icon: KeyRound, color: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/25', action: () => setTab('password') }]),
      ],
    },
  ]
    .map((g) => ({
      ...g,
      items: g.items.filter((it) => {
        if (it.id==='wp'&&!perms.files) return false
        if (!toolSearch.trim()) return true
        const q = toolSearch.toLowerCase()
        return it.label.toLowerCase().includes(q) || it.desc.toLowerCase().includes(q) || g.title.toLowerCase().includes(q)
      }),
    }))
    .filter((g) => g.items.length > 0)

  const quickPHP = async (ver: string) => {
    try {
      const res = await api.updateSite(site.id, { php_version: ver })
      setSite(res.site)
      notify(tx(`PHP ${ver} aktif edildi`, `PHP ${ver} activated`))
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const saveGeneral = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingGen(true)
    try {
      const res = await api.updateSite(site.id, {
        php_version: preset === 'static' || preset === 'nodejs' ? 'none' : site.php_version === 'none' ? '8.3' : site.php_version,
        preset,
        public_subdir: pubDir,
        aliases: aliases
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
      })
      setSite(res.site)
      notify(tx('Hosting ayarları güncellendi!', 'Hosting settings updated!'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSavingGen(false)
    }
  }

  const toggleLSCache = async () => {
    try {
      const res = await api.updateSite(site.id, { lscache_enabled: !site.lscache_enabled })
      setSite(res.site)
      notify(res.site.lscache_enabled ? tx('LSCache (LiteSpeed Cache) açıldı', 'LSCache enabled') : tx('LSCache kapatıldı', 'LSCache disabled'))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const refreshLogs = async () => {
    try {
      const r = await api.getLogs(site.id, logType)
      setLogs(r.logs)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const changePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (newPass !== confirmPass) {
      notify(tx('Yeni şifreler eşleşmiyor', 'New passwords do not match'), 'err')
      return
    }
    setSavingPass(true)
    try {
      await api.changePassword(curPass, newPass)
      notify(tx('Şifreniz başarıyla güncellendi!', 'Password updated successfully!'))
      setCurPass('')
      setNewPass('')
      setConfirmPass('')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSavingPass(false)
    }
  }

  return (
    <div className="min-h-screen flex bg-[#090d16] text-slate-100">
      {/* Site Customer Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 w-64 bg-[#0c1220] border-r border-[#1a253b] flex flex-col transition-transform lg:static lg:translate-x-0 ${
          mobileMenu ? 'translate-x-0' : '-translate-x-full'
        }`}
      >
        <div className="h-16 px-5 flex items-center justify-between border-b border-[#1a253b]">
          <button
            type="button"
            onClick={() => {
              setTab(defaultTab)
              setMobileMenu(false)
            }}
            title={tx('Anasayfaya Dön', 'Back to Overview')}
            className="flex items-center gap-2.5 min-w-0 text-left group cursor-pointer focus:outline-none"
          >
            <div className="w-8 h-8 rounded-xl bg-gradient-to-br from-cyan-400 to-emerald-500 text-slate-950 flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform">
              <Zap className="w-4 h-4 stroke-[2.5]" />
            </div>
            <div className="min-w-0">
              <div className="text-sm font-bold text-white group-hover:text-cyan-300 transition-colors truncate">{site.domain}</div>
              <div className="text-[10px] text-cyan-400 font-mono">VeloHost :{hostingPort}/:{hostingTlsPort}</div>
            </div>
          </button>
          <button onClick={() => setMobileMenu(false)} className="lg:hidden text-slate-400">
            <X className="w-5 h-5" />
          </button>
        </div>

        {(onReturnToAdmin || adminUrl) && (
          <div className="p-3 pb-0">
            {adminUrl ? (
              <a
                href={adminUrl}
                className="w-full flex items-center justify-center gap-2 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/35 text-emerald-300 text-xs font-semibold transition"
              >
                <ArrowLeft className="w-3.5 h-3.5" /> {tx('VeloPanel Yönetim', 'VeloPanel Admin')}
              </a>
            ) : (
              <button
                type="button"
                onClick={onReturnToAdmin}
                className="w-full flex items-center justify-center gap-2 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/35 text-emerald-300 text-xs font-semibold transition"
              >
                <ArrowLeft className="w-3.5 h-3.5" /> {tx('VeloPanel Yönetim', 'VeloPanel Admin')}
              </button>
            )}
          </div>
        )}

        <nav className="flex-1 p-3 space-y-1">
          {navItems.map((item) => {
            const Icon = item.icon
            const active = tab === item.id
            return (
              <button
                key={item.id}
                onClick={() => {
                  if (item.id === 'mail') setMailTab('accounts')
                  setTab(item.id)
                  setMobileMenu(false)
                }}
                className={`w-full flex items-center gap-3 px-3.5 py-2.5 rounded-xl text-sm font-medium transition ${
                  active
                    ? 'bg-cyan-500/15 text-cyan-300 border border-cyan-500/25'
                    : 'text-slate-400 hover:text-slate-100 hover:bg-[#131c2e]'
                }`}
              >
                <Icon className="w-4 h-4" />
                <span>{item.label}</span>
              </button>
            )
          })}
        </nav>

        <div className="p-3 border-t border-[#1a253b] space-y-2">
          <div className="flex items-center justify-between px-2">
            <span className="text-[11px] text-slate-500 font-medium">{tx('Tema', 'Theme')}</span>
            <ThemeSwitch compact />
          </div>
          <div className="flex items-center justify-between px-2">
            <span className="text-[11px] text-slate-500 font-medium">{tx('Dil / Language', 'Language')}</span>
            <LangSwitch compact />
          </div>
          <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="min-w-0">
              <div className="text-xs font-semibold text-white truncate">{auth.username}</div>
              <div className="text-[10px] text-cyan-400">
                {isAdminMode ? tx('Root Admin • Hosting', 'Root Admin • Hosting') : tx('Hosting Kullanıcısı', 'Hosting User')}
              </div>
            </div>
            <button
              onClick={onLogout}
              title={tx('Çıkış Yap', 'Sign Out')}
              className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </div>
      </aside>

      <div className="flex-1 flex flex-col min-w-0">
        <header className="h-14 px-4 sm:px-6 flex items-center justify-between gap-2 bg-[#0c1220] border-b border-[#1a253b]">
          <div className="flex items-center gap-2.5 min-w-0">
            <button onClick={() => setMobileMenu(true)} className="lg:hidden p-1.5 text-slate-300">
              <Menu className="w-5 h-5" />
            </button>
            <Globe className="w-4 h-4 text-emerald-400 shrink-0" />
            {sites && sites.length > 1 && onSwitchSite ? (
              <select
                value={site.id}
                onChange={(e) => {
                  const next = sites.find((s) => s.id === e.target.value)
                  if (next) onSwitchSite(next)
                }}
                className="bg-[#090d16] border border-[#24334d] rounded-lg px-2.5 py-1 text-xs sm:text-sm font-bold text-white max-w-[220px] truncate focus:outline-none focus:border-cyan-500"
              >
                {sites.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.domain}
                  </option>
                ))}
              </select>
            ) : (
              <span className="font-bold text-sm text-white truncate">{site.domain}</span>
            )}
            {site.preset === 'nodejs' ? (
              <span className="hidden sm:inline-block text-xs px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-semibold font-mono">
                Node.js :{site.node?.port || 3000}
              </span>
            ) : (
              <span className="hidden sm:inline-block text-xs px-2 py-0.5 rounded bg-indigo-500/15 text-indigo-300 font-semibold">
                {site.php_version === 'none' ? tx('Statik', 'Static') : `PHP ${site.php_version}`}
              </span>
            )}
            {site.ssl_enabled && (
              <span className="hidden sm:inline-block text-xs px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-semibold">
                HTTPS
              </span>
            )}
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {adminUrl ? (
              <a
                href={adminUrl}
                className="hidden sm:inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-xs font-semibold text-emerald-300 border border-emerald-500/35"
              >
                <ArrowLeft className="w-3.5 h-3.5" /> {tx('VeloPanel Yönetim', 'VeloPanel Admin')}
              </a>
            ) : onReturnToAdmin ? (
              <button
                type="button"
                onClick={onReturnToAdmin}
                className="hidden sm:inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-xs font-semibold text-emerald-300 border border-emerald-500/35"
              >
                <ArrowLeft className="w-3.5 h-3.5" /> {tx('VeloPanel Yönetim', 'VeloPanel Admin')}
              </button>
            ) : null}
            <a
              href={`${site.ssl_enabled ? 'https' : 'http'}://${site.domain}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-emerald-300 border border-[#24334d]"
            >
              {tx('Siteyi Aç', 'Open Site')} <ExternalLink className="w-3.5 h-3.5" />
            </a>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6 lg:p-8 max-w-6xl w-full mx-auto">
          {tab === 'tools' && (
            <div className="grid grid-cols-1 xl:grid-cols-4 gap-6">
              <div className="xl:col-span-3 space-y-5">
                {!isAdminMode&&<Plans customer/>}
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                  <div>
                    <h1 className="text-xl font-bold text-white flex items-center gap-2">
                      <LayoutGrid className="w-5 h-5 text-cyan-400" />
                      {tx('VeloHost Araçları', 'VeloHost Tools')} — <span className="text-cyan-300">{site.domain}</span>
                    </h1>
                    <p className="text-xs text-slate-400 mt-0.5">
                      {tx('VeloHost ile tüm domain, dosya, veritabanı, e-posta, DNS ve yazılım araçları tek ekranda.', 'All domain, file, database, email, DNS, and software tools in one VeloHost dashboard.')}
                    </p>
                  </div>
                  <div className="relative w-full sm:w-64">
                    <Search className="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
                    <input
                      type="text"
                      value={toolSearch}
                      onChange={(e) => setToolSearch(e.target.value)}
                      placeholder={tx('Araç ara (FTP, SSL, DNS...)', 'Search tools (FTP, SSL, DNS...)')}
                      className="w-full pl-9 pr-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs text-white focus:outline-none focus:border-cyan-500"
                    />
                  </div>
                </div>

                {toolGroups.map((group) => (
                  <div key={group.title} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-3.5">
                    <h2 className="text-xs font-bold uppercase tracking-wider text-slate-400 border-b border-[#1a253b] pb-2">
                      {group.title}
                    </h2>
                    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                      {group.items.map((item) => {
                        const Icon = item.icon
                        return (
                          <button
                            key={item.id}
                            type="button"
                            onClick={item.action}
                            className="group text-left p-3.5 rounded-xl bg-[#090d16] hover:bg-[#131c2e] border border-[#1a253b] hover:border-cyan-500/40 transition flex items-start gap-3"
                          >
                            <div className={`w-9 h-9 rounded-xl border flex items-center justify-center shrink-0 ${item.color}`}>
                              <Icon className="w-4 h-4" />
                            </div>
                            <div className="min-w-0">
                              <div className="text-xs font-bold text-white group-hover:text-cyan-300 transition truncate">
                                {item.label}
                              </div>
                              <div className="text-[11px] text-slate-400 mt-0.5 line-clamp-2">{item.desc}</div>
                            </div>
                          </button>
                        )
                      })}
                    </div>
                  </div>
                ))}
              </div>

              {/* Right-hand VeloHost Account Information Sidebar */}
              <div className="space-y-4">
                <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
                  <div className="flex items-center gap-2 border-b border-[#1a253b] pb-3">
                    <Server className="w-4 h-4 text-cyan-400" />
                    <h3 className="text-xs font-bold uppercase tracking-wider text-white">
                      {tx('Genel Hosting Bilgileri', 'General Information')}
                    </h3>
                  </div>
                  <div className="space-y-3 text-xs">
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Birincil Alan Adı', 'Primary Domain')}</div>
                      <div className="font-mono font-semibold text-white mt-0.5 break-all">{site.domain}</div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Kullanıcı', 'Current User')}</div>
                      <div className="font-mono text-cyan-300 mt-0.5">{auth.username}</div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Özel Hosting Portu', 'Dedicated Hosting Port')}</div>
                      <div className="font-mono text-emerald-300 mt-0.5">HTTP :{hostingPort} • HTTPS :{hostingTlsPort}</div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Ana Dizin (Document Root)', 'Document Root')}</div>
                      <div className="font-mono text-slate-300 text-[11px] mt-0.5 break-all">
                        {site.root_dir}/{site.public_subdir}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Çalışma Ortamı', 'Runtime / Preset')}</div>
                      <div className="font-semibold text-indigo-300 mt-0.5">
                        {site.preset === 'nodejs'
                          ? `Node.js (:${site.node?.port || 3000})`
                          : site.php_version === 'none'
                            ? tx('Statik HTML', 'Static HTML')
                            : `PHP ${site.php_version} • ${site.preset}`}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">{tx('Disk / Aylık Bandwidth', 'Disk / Monthly Bandwidth')}</div>
                      <div className="font-mono text-cyan-300 mt-0.5">
                        {(() => {
                          const fmt = (b?: number) => {
                            if (b === undefined || b === null) return '—'
                            if (b < 1024) return `${b} B`
                            const u = ['KB', 'MB', 'GB', 'TB']
                            let v = b / 1024
                            let i = 0
                            while (v >= 1024 && i < u.length - 1) { v /= 1024; i++ }
                            return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${u[i]}`
                          }
                          return `${fmt(site.disk_bytes)} • ${fmt(site.bandwidth_bytes)}`
                        })()}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px] text-slate-500">SSL / HTTPS</div>
                      <div className={`font-semibold mt-0.5 ${site.ssl_enabled ? 'text-emerald-300' : 'text-amber-300'}`}>
                        {site.ssl_enabled ? tx("Let's Encrypt Aktif", "Let's Encrypt Active") : tx('Kurulu Değil', 'Not Installed')}
                      </div>
                    </div>
                    {(site.aliases || []).length > 0 && (
                      <div>
                        <div className="text-[11px] text-slate-500">{tx('Alias Domainler', 'Aliases')}</div>
                        <div className="font-mono text-[11px] text-slate-300 mt-0.5 break-all">
                          {(site.aliases || []).join(', ')}
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </div>
          )}
          {tab === 'nodejs' && allowNode && (
            <NodeAppView
              site={site}
              onSiteUpdated={(updated) => {
                setSite(updated)
                setPreset(updated.preset)
              }}
              notify={notify}
            />
          )}
          {tab === 'overview' && perms.php && (
            <div className="space-y-5">
              {/* Quick Hosting Info Bar */}
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
                  <div className="text-[11px] text-slate-400">{tx('Document Root', 'Document Root')}</div>
                  <div className="text-xs font-mono text-white mt-1 truncate">{site.root_dir}/{site.public_subdir}</div>
                </div>
                <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
                  <div className="text-[11px] text-slate-400">{tx('Çalışma Ortamı', 'Runtime')}</div>
                  <div className="text-xs font-semibold text-emerald-300 mt-1">
                    {site.preset === 'nodejs'
                      ? `Node.js (Port :${site.node?.port || 3000})`
                      : site.php_version === 'none'
                        ? tx('Statik HTML / SPA', 'Static HTML / SPA')
                        : `PHP ${site.php_version} (${site.preset})`}
                  </div>
                </div>
                <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
                  <div className="text-[11px] text-slate-400">{tx('SSL / HTTPS Durumu', 'SSL / HTTPS Status')}</div>
                  <div className={`text-xs font-semibold mt-1 ${site.ssl_enabled ? 'text-emerald-300' : 'text-amber-300'}`}>
                    {site.ssl_enabled
                      ? `${tx('Aktif', 'Active')}${site.force_https ? ` • ${tx('HTTPS Zorunlu', 'Force HTTPS')}` : ''}`
                      : tx('Kurulu Değil', 'Not Installed')}
                  </div>
                </div>
              </div>

              <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-6">
              {preset !== 'static' && preset !== 'nodejs' && (
                <div>
                  <h2 id="site-php" tabIndex={-1} className="text-base font-bold text-white mb-2">{tx('Hızlı PHP Sürüm Değiştirici', 'Quick PHP Version Switcher')}</h2>
                  <div className="flex flex-wrap gap-2">
                    {PHP_VERSIONS.map((v) => (
                      <button
                        key={v}
                        onClick={() => quickPHP(v)}
                        className={`px-4 py-2 rounded-xl text-sm font-bold border transition ${
                          site.php_version === v
                            ? 'bg-indigo-500 text-white border-indigo-400'
                            : 'bg-[#090d16] text-slate-300 border-[#1e2b45] hover:border-indigo-500/50'
                        }`}
                      >
                        PHP {v}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              <form onSubmit={saveGeneral} className="grid grid-cols-1 md:grid-cols-2 gap-4 pt-4 border-t border-[#1a253b]">
                <div>
                  <label className="block text-xs text-slate-400 mb-1.5">{tx('Script / Preset', 'Script / Preset')}</label>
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
                  <label className="block text-xs text-slate-400 mb-1.5">{tx('Document Root Alt Dizini', 'Document Root Subdirectory')}</label>
                  <input
                    type="text"
                    value={pubDir}
                    onChange={(e) => setPubDir(e.target.value)}
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
                <div className="md:col-span-2">
                  <label className="block text-xs text-slate-400 mb-1.5">{tx('Alias Domainler (virgülle)', 'Domain Aliases (comma-separated)')}</label>
                  <input
                    type="text"
                    id="site-aliases" value={aliases}
                    onChange={(e) => setAliases(e.target.value)}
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
                <div className="md:col-span-2 flex items-center justify-between flex-wrap gap-3 pt-2">
                  {perms.files ? (
                    <button
                      type="button"
                      id="install-wordpress" disabled={installingWP}
                      onClick={async () => {
                        if (!window.confirm(tx('WordPress son sürümü kurulsun mu?', 'Install latest WordPress?'))) return
                        setInstallingWP(true)
                        try {
                          await api.installWordPress(site.id)
                          notify(tx('WordPress kuruldu!', 'WordPress installed!'))
                        } catch (e: any) {
                          notify(e.message, 'err')
                        } finally {
                          setInstallingWP(false)
                        }
                      }}
                      className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-cyan-500/15 text-cyan-300 border border-cyan-500/30 text-xs font-semibold"
                    >
                      <Download className="w-3.5 h-3.5" />
                      {installingWP ? tx('Kuruluyor...', 'Installing...') : tx('Tek Tıkla WordPress Kur', '1-Click WordPress Install')}
                    </button>
                  ) : (
                    <div />
                  )}
                  <button
                    type="submit"
                    disabled={savingGen}
                    className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
                  >
                    <Save className="w-4 h-4" /> {savingGen ? tx('Kaydediliyor...', 'Saving...') : tx('Ayarları Kaydet', 'Save Settings')}
                  </button>
                </div>
              </form>
              </div>
            </div>
          )}

          {tab === 'ssl' && perms.ssl && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5 max-w-2xl">
              <div className="flex items-center gap-2">
                <Lock className={`w-5 h-5 ${site.ssl_enabled ? 'text-emerald-400' : 'text-slate-500'}`} />
                <h2 className="text-base font-bold text-white">
                  {site.ssl_enabled ? tx("Let's Encrypt SSL Aktif", "Let's Encrypt SSL Active") : tx('SSL Sertifikası Kurulu Değil', 'SSL Certificate Not Installed')}
                </h2>
              </div>
              {!site.ssl_enabled ? (
                <div className="space-y-3">
                  <input
                    type="email"
                    value={sslEmail}
                    onChange={(e) => setSslEmail(e.target.value)}
                    placeholder={tx('E-posta (opsiyonel)', 'Email (optional)')}
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  />
                  <button
                    disabled={sslBusy}
                    onClick={async () => {
                      setSslBusy(true)
                      try {
                        const r = await api.issueSSL(site.id, sslEmail)
                        setSite(r.site)
                        notify(tx("Let's Encrypt SSL kuruldu!", "Let's Encrypt SSL issued!"))
                      } catch (e: any) {
                        notify(e.message, 'err')
                      } finally {
                        setSslBusy(false)
                      }
                    }}
                    className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
                  >
                    <ShieldCheck className="w-4 h-4" /> {sslBusy ? tx('Alınıyor...', 'Issuing...') : tx('Ücretsiz SSL Kur', 'Issue Free SSL')}
                  </button>
                </div>
              ) : (
                <div className="space-y-4">
                  <div className="text-xs text-slate-400">
                    {tx('Sağlayıcı', 'Issuer')}: <b className="text-white">{site.ssl_issuer || "Let's Encrypt"}</b> • {tx('Bitiş Tarihi', 'Expires')}: <b className="text-white font-mono">{site.ssl_expires_at || tx('Otomatik', 'Automatic')}</b>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <button
                      onClick={async () => {
                        const r = await api.updateSite(site.id, { force_https: !site.force_https })
                        setSite(r.site)
                        notify(r.site.force_https ? tx('HTTPS zorunlu açıldı', 'Force HTTPS enabled') : tx('HTTPS zorunlu kapatıldı', 'Force HTTPS disabled'))
                      }}
                      className="px-4 py-2 rounded-xl bg-emerald-500/15 text-emerald-300 text-xs font-semibold border border-emerald-500/30"
                    >
                      {tx('HTTPS Zorunlu', 'Force HTTPS')}: {site.force_https ? tx('Açık', 'On') : tx('Kapalı', 'Off')}
                    </button>
                    <button
                      disabled={sslBusy}
                      onClick={async () => {
                        setSslBusy(true)
                        try {
                          const r = await api.renewSSL(site.id)
                          setSite(r.site)
                          notify(tx('SSL yenilendi', 'SSL renewed'))
                        } catch (e: any) {
                          notify(e.message, 'err')
                        } finally {
                          setSslBusy(false)
                        }
                      }}
                      className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-[#161f30] text-xs text-slate-200"
                    >
                      <RefreshCw className={`w-3.5 h-3.5 ${sslBusy ? 'animate-spin' : ''}`} /> {tx('Yenile', 'Renew')}
                    </button>
                    <button
                      onClick={async () => {
                        if (!window.confirm(tx('Bu sitede HTTPS / SSL devre dışı bırakılsın mı?', 'Disable HTTPS / SSL for this site?'))) return
                        try {
                          const r = await api.removeSSL(site.id)
                          setSite(r.site)
                          notify(tx('SSL devre dışı bırakıldı', 'SSL disabled'))
                        } catch (e: any) {
                          notify(e.message, 'err')
                        }
                      }}
                      className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-xs font-semibold text-rose-300"
                    >
                      <Trash2 className="w-3.5 h-3.5" /> {tx("SSL'i Devre Dışı Bırak", 'Disable SSL')}
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}

          {tab === 'redirects' && canRedirectsPrivacy && (
            <SiteRedirectsPrivacyView
              key={`${site.id}-${redirectsSubTab}`}
              site={site}
              initialSubTab={redirectsSubTab}
              canRedirects={canRedirects}
              canPrivacy={canPrivacy}
              onSiteUpdated={(updated) => setSite(updated)}
              notify={notify}
            />
          )}

          {tab === 'terminal' && canTerminal && (
            <Suspense
              fallback={
                <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 text-sm text-slate-400">
                  {tx('Web Terminali yükleniyor...', 'Loading Web Terminal...')}
                </div>
              }
            >
              <TerminalView siteId={site.id} siteDomain={site.domain} />
            </Suspense>
          )}

          {tab === 'files' && perms.files && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
              <FileManager site={site} notify={notify} />
            </div>
          )}

          {tab === 'databases' && perms.databases && (
            <DatabasesView initialEngine={engine} fixedSiteId={site.id} isAdmin={isAdminMode} notify={notify} />
          )}

          {tab === 'mail' && allowMail && (
            <MailView initialTab={mailTab} isAdmin={isAdminMode} fixedDomain={site.domain} notify={notify} />
          )}

          {tab === 'ftp' && perms.ftp && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
              <FTPView fixedSite={site} notify={notify} />
            </div>
          )}

          {tab === 'crons' && perms.crons && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
              <CronJobsView fixedSite={site} isSiteUser={!isAdminMode} notify={notify} />
            </div>
          )}

          {tab === 'users' && isAdminMode && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
              <PanelUsersView fixedSite={site} notify={notify} />
            </div>
          )}

          {tab === 'logs' && perms.logs && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-3">
              <div className="flex items-center justify-between flex-wrap gap-2">
                <div className="flex gap-2">
                  <button
                    onClick={() => setLogType('error')}
                    className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${
                      logType === 'error' ? 'bg-rose-500/20 text-rose-300' : 'bg-[#090d16] text-slate-400'
                    }`}
                  >
                    Error Log
                  </button>
                  <button
                    onClick={() => setLogType('access')}
                    className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${
                      logType === 'access' ? 'bg-cyan-500/20 text-cyan-300' : 'bg-[#090d16] text-slate-400'
                    }`}
                  >
                    Access Log
                  </button>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    onClick={refreshLogs}
                    className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#161f30] text-xs text-slate-200"
                  >
                    <RefreshCw className="w-3.5 h-3.5" /> {tx('Yenile', 'Refresh')}
                  </button>
                  <button
                    onClick={async () => {
                      await api.clearLogs(site.id, logType)
                      setLogs(tx('(Log temizlendi)', '(Log cleared)'))
                      notify(tx('Log temizlendi', 'Log cleared'))
                    }}
                    className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-rose-500/15 text-xs text-rose-300"
                  >
                    <Trash2 className="w-3.5 h-3.5" /> {tx('Temizle', 'Clear')}
                  </button>
                </div>
              </div>
              <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] max-h-[450px] overflow-auto whitespace-pre-wrap">
                {logs}
              </pre>
            </div>
          )}

          {tab === 'vhost' && perms.vhost && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-3">
              <div className="flex items-center justify-between">
                <span className="text-xs text-slate-400">
                  {tx('Aktif Motor', 'Active Engine')}: <b className="text-white uppercase">{vhostEngine}</b>
                </span>
                <button
                  disabled={savingVhost}
                  onClick={async () => {
                    setSavingVhost(true)
                    try {
                      await api.saveNginx(site.id, vhostCfg, vhostEngine)
                      notify(tx('VHost yapılandırması kaydedildi!', 'VHost configuration saved!'))
                    } catch (e: any) {
                      notify(e.message, 'err')
                    } finally {
                      setSavingVhost(false)
                    }
                  }}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-500 text-slate-950 font-semibold text-xs"
                >
                  <Save className="w-3.5 h-3.5" /> {tx('Kaydet', 'Save')}
                </button>
              </div>
              <textarea
                value={vhostCfg}
                onChange={(e) => setVhostCfg(e.target.value)}
                rows={18}
                spellCheck={false}
                className="w-full p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-emerald-100 font-mono text-xs"
              />
            </div>
          )}

          {tab === 'dns' && perms.dns && (
            <DNSView isAdmin={false} siteId={site.id} siteDomain={site.domain} notify={notify} />
          )}

          {tab === 'backups' && perms.backups && (
            <BackupsView isAdmin={false} siteId={site.id} siteDomain={site.domain} notify={notify} />
          )}

          {tab === 'password' && <AccountSecurity/>}
          {tab === 'password' && (
            <form
              onSubmit={changePassword}
              className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4 max-w-md"
            >
              <h2 className="text-base font-bold text-white flex items-center gap-2">
                <KeyRound className="w-4 h-4 text-emerald-400" /> {tx('Panel Şifremi Değiştir', 'Change Panel Password')}
              </h2>
              <input
                type="password"
                required
                value={curPass}
                onChange={(e) => setCurPass(e.target.value)}
                placeholder={tx('Mevcut Şifre', 'Current Password')}
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
              />
              <input
                type="password"
                required
                minLength={8}
                value={newPass}
                onChange={(e) => setNewPass(e.target.value)}
                placeholder={tx('Yeni Şifre (en az 8 karakter)', 'New Password (min 8 characters)')}
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
              />
              <input
                type="password"
                required
                minLength={8}
                value={confirmPass}
                onChange={(e) => setConfirmPass(e.target.value)}
                placeholder={tx('Yeni Şifre (Tekrar)', 'Confirm New Password')}
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
              />
              <button
                type="submit"
                disabled={savingPass}
                className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
              >
                <Save className="w-4 h-4" /> {savingPass ? tx('Güncelleniyor...', 'Updating...') : tx('Şifreyi Güncelle', 'Update Password')}
              </button>
            </form>
          )}
        </main>
      </div>
    </div>
  )
}
