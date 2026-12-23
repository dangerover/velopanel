import type { AdminTab, Destination } from './navigation'
import React, { useEffect, useState } from 'react'
import {
  Zap, Boxes, Server,
  LayoutDashboard,
  Globe,
  Code2,
  Database,
  Settings,
  LogOut,
  Menu,
  X,
  CheckCircle2,
  AlertCircle,
  Flame,
  Clock,
  ArrowUpCircle,
  ShieldCheck,
  Activity,
  HardDriveUpload,
  Users,
  Globe2,
  ShieldAlert,
  Archive,
  Layers,
  Mail,
  ExternalLink,
  Terminal,
} from 'lucide-react'
import { api } from './api'
import { useI18n, LangSwitch } from './i18n'
import { ThemeSwitch } from './theme'
import type { AuthMe, Site } from './types'
import { Login } from './components/Login'
import { MonitorView } from './components/MonitorView'
import { Dashboard } from './components/Dashboard'
import { DatabasesView } from './components/DatabasesView'
import { CronJobsView } from './components/CronJobsView'
import { FTPView } from './components/FTPView'
import { PanelUsersView } from './components/PanelUsersView'
import { CustomerPanel } from './components/CustomerPanel'
import { DNSView } from './components/DNSView'
import { BackupsView } from './components/BackupsView'
import { AccountSecurity, Plans, AlertCenter, Audit } from './components/HostingSuite'
import { MailView } from './components/MailView'

const SitesView = React.lazy(() => import('./components/SitesView').then(m => ({ default: m.SitesView })))
const SettingsView = React.lazy(() => import('./components/SettingsView').then(m => ({ default: m.SettingsView })))
const LiteSpeedView = React.lazy(() => import('./components/LiteSpeedView').then(m => ({ default: m.LiteSpeedView })))
const UpdatesView = React.lazy(() => import('./components/UpdatesView').then(m => ({ default: m.UpdatesView })))
const AutoSSLView = React.lazy(() => import('./components/AutoSSLView').then(m => ({ default: m.AutoSSLView })))
const SecurityView = React.lazy(() => import('./components/SecurityView').then(m => ({ default: m.SecurityView })))
const CacheView = React.lazy(() => import('./components/CacheView').then(m => ({ default: m.CacheView })))
const Fleet = React.lazy(() => import('./components/Operations').then(m => ({ default: m.Fleet })))
const Operations = React.lazy(() => import('./components/Operations').then(m => ({ default: m.Operations })))
const PhpManager = React.lazy(() => import('./components/PhpManager').then(m => ({ default: m.PhpManager })))
const SiteDetail = React.lazy(() => import('./components/SiteDetail').then(m => ({ default: m.SiteDetail })))
const TerminalView = React.lazy(() => import('./components/TerminalView').then(m => ({ default: m.TerminalView })))

export default function App() {
  const { tx } = useI18n()
  const [auth, setAuth] = useState<AuthMe | null>(null)
  const [destination, setDestination] = useState<Destination>({ tab: 'dashboard' })
  const { tab } = destination
  const [selectedSite, setSelectedSite] = useState<Site | null>(null)
  const [impersonatedSite, setImpersonatedSite] = useState<Site | null>(null)
  const [hostingSites, setHostingSites] = useState<Site[]>([])
  const [hostingLoading, setHostingLoading] = useState(false)
  const [mobileMenu, setMobileMenu] = useState(false)
  const [toast, setToast] = useState<{ msg: string; type: 'ok' | 'err' } | null>(null)
  const [updateCount, setUpdateCount] = useState<number>(0)

  const isHttps = typeof window !== 'undefined' && window.location.protocol === 'https:'
  const hostName = typeof window !== 'undefined' ? window.location.hostname : 'localhost'
  const adminPort = auth?.admin_port || 8080
  const adminTlsPort = auth?.admin_tls_port || 8443
  const hostingPort = auth?.hosting_port || 2082
  const hostingTlsPort = auth?.hosting_tls_port || 2083
  const activeHostingPort = isHttps ? hostingTlsPort : hostingPort
  const hostingPortLabel = `:${activeHostingPort}`

  const buildHostingUrl = (siteId?: string) =>
    `${isHttps ? 'https' : 'http'}://${hostName}:${activeHostingPort}/${siteId ? `?site=${encodeURIComponent(siteId)}` : ''}`

  const buildAdminUrl = () =>
    `${isHttps ? 'https' : 'http'}://${hostName}:${isHttps ? adminTlsPort : adminPort}/`

  const openDedicatedHostingPanel = (site?: Site) => {
    window.open(buildHostingUrl(site?.id), '_blank', 'noopener')
  }

  const notify = (msg: string, type: 'ok' | 'err' = 'ok') => {
    setToast({ msg, type })
    setTimeout(() => {
      setToast((cur) => (cur?.msg === msg ? null : cur))
    }, 4000)
  }

  useEffect(() => {
    if (auth?.panel_mode === 'hosting') {
      document.title = impersonatedSite?.domain
        ? `VeloHost — ${impersonatedSite.domain}`
        : auth?.site_domain
          ? `VeloHost — ${auth.site_domain}`
          : 'VeloHost — Hosting Panel'
    } else {
      document.title = 'VeloPanel — Server Control Panel'
    }
  }, [auth?.panel_mode, auth?.site_domain, impersonatedSite?.domain])

  useEffect(() => {
    api
      .me()
      .then((res) => {
        setAuth(res)
        if (res.authenticated && res.role === 'admin' && res.panel_mode !== 'hosting') {
          api.updatesStatus().then((u) => setUpdateCount(u.updates.total_available)).catch(() => {})
        }
      })
      .catch(() => setAuth({ authenticated: false, mode: 'mock', version: '1.0.0' }))
  }, [])

  // On dedicated Hosting Panel port (:2082/:2083), when logged in as root admin, load all sites so root can switch any domain
  useEffect(() => {
    if (!auth?.authenticated || auth.role !== 'admin' || auth.panel_mode !== 'hosting') return
    setHostingLoading(true)
    api
      .listSites()
      .then((res) => {
        const list = res.sites || []
        setHostingSites(list)
        if (list.length > 0) {
          const params = new URLSearchParams(window.location.search)
          const qSite = params.get('site') || ''
          const match = list.find((s) => s.id === qSite || s.domain.toLowerCase() === qSite.toLowerCase()) || list[0]
          setImpersonatedSite(match)
        } else {
          setImpersonatedSite(null)
        }
      })
      .catch((e: any) => notify(e.message, 'err'))
      .finally(() => setHostingLoading(false))
  }, [auth?.authenticated, auth?.role, auth?.panel_mode])

  const logout = async () => {
    await api.logout()
    setAuth((a) => (a ? { ...a, authenticated: false } : null))
    setSelectedSite(null)
    setImpersonatedSite(null)
  }

  if (!auth) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-[#090d16] text-slate-400 text-sm">
        {tx('VeloPanel yükleniyor...', 'Loading VeloPanel...')}
      </div>
    )
  }

  if (!auth.authenticated) {
    return (
      <Login
        mode={auth.mode}
        version={auth.version}
        panelMode={auth.panel_mode}
        adminPort={adminPort}
        adminTlsPort={adminTlsPort}
        hostingPort={hostingPort}
        hostingTlsPort={hostingTlsPort}
        onLogin={(nextAuth) => {
          setAuth(nextAuth)
          if (nextAuth.role === 'admin' && nextAuth.panel_mode !== 'hosting') {
            api.updatesStatus().then((u) => setUpdateCount(u.updates.total_available)).catch(() => {})
          }
        }}
      />
    )
  }

  if(auth.role==='admin' && (auth as any).mfa_required) return <main className="mx-auto max-w-2xl py-10 px-4"><AccountSecurity/><button onClick={()=>location.reload()}>{tx('Kurulumu tamamladım, devam et','Finished setup, continue')}</button><button className="ml-4" onClick={logout}>{tx('Çıkış','Sign out')}</button></main>

  // Dedicated Hosting Panel Port (:2082/:2083) OR site user session
  const onHostingPort = auth.panel_mode === 'hosting'
  if (auth.role === 'site' || onHostingPort || impersonatedSite) {
    if (onHostingPort && auth.role === 'admin' && hostingLoading) {
      return (
        <div className="min-h-screen flex items-center justify-center bg-[#090d16] text-slate-400 text-sm">
          {tx('Hosting paneli ve domainler yükleniyor...', 'Loading hosting panel and domains...')}
        </div>
      )
    }
    if (onHostingPort && auth.role === 'admin' && !impersonatedSite) {
      return (
        <div className="min-h-screen flex items-center justify-center bg-[#090d16] text-slate-200 p-6">
          <div className="max-w-md w-full bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 text-center space-y-4">
            <Globe className="w-10 h-10 text-cyan-400 mx-auto" />
            <h2 className="text-lg font-bold text-white">{tx('Henüz Barındırılan Domain Yok', 'No Hosted Domains Yet')}</h2>
            <p className="text-xs text-slate-400">
              {tx(
                'VeloHost Hosting Panelini kullanmak için önce VeloPanel Yönetim ekranından en az bir domain oluşturun.',
                'Create at least one domain in VeloPanel Admin before using the VeloHost Hosting Panel.',
              )}
            </p>
            <div className="flex items-center justify-center gap-2 pt-2">
              <a
                href={buildAdminUrl()}
                className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs"
              >
                {tx('VeloPanel Yönetim', 'Open VeloPanel Admin')} <ExternalLink className="w-3.5 h-3.5" />
              </a>
              <button
                onClick={logout}
                className="px-4 py-2 rounded-xl bg-[#161f30] text-slate-300 text-xs font-medium"
              >
                {tx('Çıkış Yap', 'Sign Out')}
              </button>
            </div>
          </div>
        </div>
      )
    }

    const panelAuth: AuthMe = impersonatedSite
      ? {
          ...auth,
          site_id: impersonatedSite.id,
          site_domain: impersonatedSite.domain,
          permissions: {
            php: true,
            ssl: true,
            files: true,
            databases: true,
            ftp: true,
            crons: true,
            logs: true,
            vhost: true,
            dns: true,
            backups: true,
          },
        }
      : auth
    return (
      <>
        <CustomerPanel
          auth={panelAuth}
          sites={onHostingPort && auth.role === 'admin' ? hostingSites : undefined}
          onSwitchSite={
            onHostingPort && auth.role === 'admin'
              ? (next) => {
                  setImpersonatedSite(next)
                  try {
                    const u = new URL(window.location.href)
                    u.searchParams.set('site', next.id)
                    window.history.replaceState({}, '', u.toString())
                  } catch {}
                }
              : undefined
          }
          onReturnToAdmin={!onHostingPort && impersonatedSite ? () => setImpersonatedSite(null) : undefined}
          adminUrl={onHostingPort && auth.role === 'admin' ? buildAdminUrl() : undefined}
          onLogout={logout}
          notify={notify}
        />
        {toast && (
          <div
            className={`fixed bottom-5 right-5 z-50 flex items-center gap-2.5 px-4 py-3 rounded-xl border shadow-2xl text-sm font-medium max-w-md ${
              toast.type === 'ok'
                ? 'bg-[#0f1623] border-emerald-500/40 text-emerald-200'
                : 'bg-[#0f1623] border-rose-500/40 text-rose-200'
            }`}
          >
            {toast.type === 'ok' ? (
              <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />
            ) : (
              <AlertCircle className="w-4 h-4 text-rose-400 shrink-0" />
            )}
            <span>{toast.msg}</span>
          </div>
        )}
      </>
    )
  }

  const navItems = [
    { id: 'fleet', label: tx('Sunucu İzleme', 'Server Fleet'), icon: Server },
    { id: 'plans', label: tx('Paketler ve Bayiler','Plans & Resellers'), icon: Layers },
    { id: 'operations', label: tx('Uygulama Araçları','App Tools'), icon: Boxes },
    { id: 'dashboard', label: tx('Genel Bakış', 'Overview'), icon: LayoutDashboard },
    { id: 'monitor', label: tx('Canlı İzleme', 'Live Monitor'), icon: Activity },
    { id: 'sites', label: tx('Siteler & Domainler', 'Sites & Domains'), icon: Globe },
    { id: 'dns', label: tx('DNS Yönetimi', 'DNS Manager'), icon: Globe2 },
    { id: 'mail', label: tx('E-posta Sunucusu', 'Email Server'), icon: Mail },
    { id: 'cache', label: tx('Redis & Memcached', 'Redis & Memcached'), icon: Layers },
    { id: 'backups', label: tx('Yedeklemeler', 'Backups'), icon: Archive },
    { id: 'security', label: tx('Güvenlik Merkezi', 'Security Center'), icon: ShieldAlert },
    { id: 'users', label: tx('Panel Kullanıcıları', 'Panel Users'), icon: Users },
    { id: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), icon: HardDriveUpload },
    { id: 'autossl', label: 'AutoSSL', icon: ShieldCheck },
    { id: 'litespeed', label: tx('Web Sunucusu', 'Web Server'), icon: Flame },
    { id: 'php', label: 'Multi-PHP', icon: Code2 },
    { id: 'databases', label: tx('Veritabanları', 'Databases'), icon: Database },
    { id: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), icon: Clock },
    { id: 'terminal', label: tx('Web Terminali', 'Web Terminal'), icon: Terminal },
    { id: 'updates', label: tx('Güncellemeler', 'Updates'), icon: ArrowUpCircle },
    { id: 'settings', label: tx('Ayarlar', 'Settings'), icon: Settings },
  ] as const

  const groups = [
    [tx('Genel Bakış','Overview'), ['dashboard','monitor','fleet']],
    [tx('Hosting','Hosting'), ['sites','plans','users','operations','crons']],
    [tx('Servisler','Services'), ['litespeed','php','databases','cache','mail','dns','ftp']],
    [tx('Güvenlik ve Yedekleme','Protection'), ['security','autossl','backups']],
    [tx('Sistem','System'), ['terminal','updates','settings']],
  ] as const satisfies readonly (readonly [string, readonly AdminTab[]])[]
  const navigate = (next: AdminTab | Destination) => {
    setSelectedSite(null)
    setDestination(typeof next === 'string' ? { tab: next } : next)
    setMobileMenu(false)
    window.scrollTo(0, 0)
  }

  return (
    <div className="min-h-screen flex bg-[#090d16] text-slate-100">
      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 w-64 bg-[#0c1220] border-r border-[#1a253b] flex flex-col transition-transform lg:sticky lg:top-0 lg:h-screen lg:translate-x-0 ${
          mobileMenu ? 'translate-x-0' : '-translate-x-full'
        }`}
      >
        <div className="h-16 px-5 flex items-center justify-between border-b border-[#1a253b]">
          <button
            type="button"
            onClick={() => navigate('dashboard')}
            title={tx('Anasayfaya Dön', 'Back to Dashboard')}
            className="flex items-center gap-2.5 text-left group cursor-pointer focus:outline-none"
          >
            <div className="w-8 h-8 rounded-xl bg-gradient-to-br from-emerald-400 to-cyan-500 text-slate-950 flex items-center justify-center shadow-md shadow-emerald-500/20 group-hover:scale-105 transition-transform">
              <Zap className="w-4 h-4 stroke-[2.5]" />
            </div>
            <div>
              <div className="text-sm font-bold text-white group-hover:text-emerald-300 transition-colors leading-none">VeloPanel</div>
              <div className="text-[10px] text-emerald-400 font-mono mt-0.5">
                v{auth.version} • {auth.mode}
              </div>
            </div>
          </button>
          <button onClick={() => setMobileMenu(false)} className="lg:hidden text-slate-400">
            <X className="w-5 h-5" />
          </button>
        </div>

        <nav className="flex-1 p-3 overflow-y-auto">
          {groups.map(([title,ids])=><details key={title} open className="mb-2">
          <summary className="cursor-pointer text-[10px] tracking-widest uppercase font-bold text-slate-500 p-2">{title}</summary>
          {ids.map(id=>navItems.find(i=>i.id===id)!).map((item) => {
            const Icon = item.icon
            const active = tab === item.id
            return (
              <button
                key={item.id}
                onClick={() => navigate(item.id)}
                className={`w-full flex items-center gap-3 px-3.5 py-2.5 rounded-xl text-sm font-medium transition ${
                  active
                    ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/25'
                    : 'text-slate-400 hover:text-slate-100 hover:bg-[#131c2e]'
                }`}
              >
                <Icon className="w-4 h-4" />
                <span className="flex-1 text-left">{item.label}</span>
                {item.id === 'updates' && updateCount > 0 && (
                  <span className="px-1.5 py-0.5 rounded-full bg-amber-500 text-slate-950 text-[10px] font-bold leading-none">
                    {updateCount}
                  </span>
                )}
              </button>
            )
          })}</details>)}
        </nav>

        <div className="p-3 border-t border-[#1a253b] space-y-2">
          <a
            href={buildHostingUrl()}
            target="_blank"
            rel="noopener noreferrer"
            className="w-full flex items-center justify-between px-3 py-2 rounded-xl bg-cyan-500/10 hover:bg-cyan-500/20 border border-cyan-500/30 text-cyan-300 text-xs font-semibold transition"
          >
            <span className="inline-flex items-center gap-2">
              <Layers className="w-3.5 h-3.5" /> VeloHost
            </span>
            <span className="inline-flex items-center gap-1 font-mono text-[10px] opacity-90">
              {hostingPortLabel} <ExternalLink className="w-3 h-3" />
            </span>
          </a>
          <div className="flex items-center justify-between px-2">
            <span className="text-[11px] text-slate-500 font-medium">{tx('Tema', 'Theme')}</span>
            <ThemeSwitch compact />
          </div>
          <div className="flex items-center justify-between px-2">
            <span className="text-[11px] text-slate-500 font-medium">{tx('Dil / Language', 'Language')}</span>
            <LangSwitch compact />
          </div>
          <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <button onClick={() => navigate({ tab: 'settings', settings: 'account' })} className="min-w-0 text-left group">
              <div className="text-xs font-semibold text-white truncate">{auth.username}</div>
              <div className="text-[11px] text-slate-400 group-hover:text-emerald-300">{tx('Şifre ve Güvenlik', 'Password & Security')}</div>
            </button>
            <button
              onClick={logout}
              title={tx('Çıkış Yap', 'Sign Out')}
              className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Content */}
      <div className="flex-1 flex flex-col min-w-0">
        <header className="lg:hidden h-14 px-4 flex items-center justify-between bg-[#0c1220] border-b border-[#1a253b]">
          <button onClick={() => setMobileMenu(true)} className="p-2 text-slate-300">
            <Menu className="w-5 h-5" />
          </button>
          <button
            type="button"
            onClick={() => navigate('dashboard')}
            className="font-bold text-sm text-white hover:text-emerald-300 transition-colors inline-flex items-center gap-1.5"
          >
            <Zap className="w-4 h-4 text-emerald-400" />
            VeloPanel
          </button>
          <div className="flex items-center gap-1.5">
            <ThemeSwitch compact />
            <LangSwitch compact />
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6 lg:p-8 max-w-7xl w-full mx-auto">
          <React.Suspense fallback={<div role="status" className="text-slate-400 text-sm">{tx('Yükleniyor…','Loading…')}</div>}>
          {tab === 'dashboard' && <><AlertCenter/><Dashboard onNavigate={navigate} notify={notify} /></>}
          {tab === 'operations' && <Operations/>}
          {tab === 'plans' && <Plans/>}
          {tab === 'fleet' && <Fleet/>}
          {tab === 'monitor' && <MonitorView notify={notify} />}
          {tab === 'sites' && !selectedSite && (
            <SitesView
              onSelectSite={(s) => setSelectedSite(s)}
              onOpenHostingPanel={(s) => openDedicatedHostingPanel(s)}
              hostingPortLabel={hostingPortLabel}
              notify={notify}
            />
          )}
          {tab === 'sites' && selectedSite && (
            <SiteDetail
              site={selectedSite}
              onBack={() => setSelectedSite(null)}
              onUpdated={(s) => setSelectedSite(s)}
              onOpenHostingPanel={(s) => openDedicatedHostingPanel(s)}
              hostingPortLabel={hostingPortLabel}
              notify={notify}
            />
          )}
          {tab === 'dns' && <DNSView isAdmin notify={notify} />}
          {tab === 'mail' && <MailView isAdmin notify={notify} />}
          {tab === 'cache' && <CacheView preferred={destination.cache} notify={notify} />}
          {tab === 'backups' && <BackupsView isAdmin notify={notify} />}
          {tab === 'security' && (
            <div className="space-y-5">
              <button className="text-sm text-cyan-300 hover:underline" onClick={() => navigate({ tab: 'settings', settings: 'account' })}>
                {tx('Hesap güvenliği, 2FA ve oturumlar', 'Account security, MFA and sessions')} →
              </button>
              <SecurityView notify={notify} />
              <Audit />
            </div>
          )}
          {tab === 'users' && <PanelUsersView notify={notify} />}
          {tab === 'ftp' && <FTPView notify={notify} />}
          {tab === 'autossl' && <AutoSSLView notify={notify} />}
          {tab === 'litespeed' && <LiteSpeedView notify={notify} />}
          {tab === 'php' && <PhpManager initialVersion={destination.phpVersion} notify={notify} />}
          {tab === 'databases' && <DatabasesView initialEngine={destination.database} isAdmin notify={notify} />}
          {tab === 'crons' && <CronJobsView notify={notify} />}
          {tab === 'terminal' && <TerminalView />}
          {tab === 'updates' && <UpdatesView notify={notify} onCountChange={setUpdateCount} />}
          {tab === 'settings' && (
            <SettingsView
              adminPort={adminPort}
              adminTlsPort={adminTlsPort}
              section={destination.settings || 'hostname'}
              setSection={(settings) => navigate({ tab: 'settings', settings })}
              usesRootPassword={!!auth.uses_root_password}
              username={auth.username || 'admin'}
              mode={auth.mode}
              version={auth.version}
              notify={notify}
            />
          )}
          </React.Suspense>
        </main>
      </div>

      {/* Toast Notification */}
      {toast && (
        <div
          className={`fixed bottom-5 right-5 z-50 flex items-center gap-2.5 px-4 py-3 rounded-xl border shadow-2xl text-sm font-medium max-w-md ${
            toast.type === 'ok'
              ? 'bg-[#0f1623] border-emerald-500/40 text-emerald-200'
              : 'bg-[#0f1623] border-rose-500/40 text-rose-200'
          }`}
        >
          {toast.type === 'ok' ? (
            <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />
          ) : (
            <AlertCircle className="w-4 h-4 text-rose-400 shrink-0" />
          )}
          <span>{toast.msg}</span>
        </div>
      )}
    </div>
  )
}
