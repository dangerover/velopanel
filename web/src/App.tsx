import React, { useEffect, useState } from 'react'
import {
  Zap,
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
} from 'lucide-react'
import { api } from './api'
import { useI18n, LangSwitch } from './i18n'
import { ThemeSwitch } from './theme'
import type { AuthMe, Site } from './types'
import { Login } from './components/Login'
import { Dashboard } from './components/Dashboard'
import { SitesView } from './components/SitesView'
import { SiteDetail } from './components/SiteDetail'
import { PhpManager } from './components/PhpManager'
import { DatabasesView } from './components/DatabasesView'
import { SettingsView } from './components/SettingsView'
import { LiteSpeedView } from './components/LiteSpeedView'
import { CronJobsView } from './components/CronJobsView'
import { UpdatesView } from './components/UpdatesView'
import { AutoSSLView } from './components/AutoSSLView'
import { MonitorView } from './components/MonitorView'
import { FTPView } from './components/FTPView'
import { PanelUsersView } from './components/PanelUsersView'
import { CustomerPanel } from './components/CustomerPanel'
import { DNSView } from './components/DNSView'
import { SecurityView } from './components/SecurityView'
import { BackupsView } from './components/BackupsView'
import { CacheView } from './components/CacheView'
import { MailView } from './components/MailView'

export default function App() {
  const { tx } = useI18n()
  const [auth, setAuth] = useState<AuthMe | null>(null)
  const [tab, setTab] = useState<'dashboard' | 'monitor' | 'sites' | 'dns' | 'mail' | 'cache' | 'backups' | 'security' | 'users' | 'ftp' | 'php' | 'litespeed' | 'autossl' | 'databases' | 'crons' | 'updates' | 'settings'>('dashboard')
  const [selectedSite, setSelectedSite] = useState<Site | null>(null)
  const [impersonatedSite, setImpersonatedSite] = useState<Site | null>(null)
  const [mobileMenu, setMobileMenu] = useState(false)
  const [toast, setToast] = useState<{ msg: string; type: 'ok' | 'err' } | null>(null)
  const [updateCount, setUpdateCount] = useState<number>(0)

  const notify = (msg: string, type: 'ok' | 'err' = 'ok') => {
    setToast({ msg, type })
    setTimeout(() => {
      setToast((cur) => (cur?.msg === msg ? null : cur))
    }, 4000)
  }

  useEffect(() => {
    api
      .me()
      .then((res) => {
        setAuth(res)
        if (res.authenticated && res.role === 'admin') {
          api.updatesStatus().then((u) => setUpdateCount(u.updates.total_available)).catch(() => {})
        }
      })
      .catch(() => setAuth({ authenticated: false, mode: 'mock', version: '1.0.0' }))
  }, [])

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
        onLogin={(nextAuth) => {
          setAuth(nextAuth)
          if (nextAuth.role === 'admin') {
            api.updatesStatus().then((u) => setUpdateCount(u.updates.total_available)).catch(() => {})
          }
        }}
      />
    )
  }

  // Dedicated Site Hosting Panel (non-root OR root admin 1-click switch into a site's hosting panel)
  if (auth.role === 'site' || impersonatedSite) {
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
          onReturnToAdmin={impersonatedSite ? () => setImpersonatedSite(null) : undefined}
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
    { id: 'dashboard', label: tx('Genel Bakış', 'Overview'), icon: LayoutDashboard },
    { id: 'monitor', label: tx('Canlı İzleme', 'Live Monitor'), icon: Activity },
    { id: 'sites', label: tx('Siteler & Domainler', 'Sites & Domains'), icon: Globe },
    { id: 'dns', label: tx('DNS Yönetimi', 'DNS Manager'), icon: Globe2 },
    { id: 'mail', label: tx('Email Sunucusu', 'Email Server'), icon: Mail },
    { id: 'cache', label: tx('Redis & Memcached', 'Redis & Memcached'), icon: Layers },
    { id: 'backups', label: tx('Yedeklemeler', 'Backups'), icon: Archive },
    { id: 'security', label: tx('Güvenlik Merkezi', 'Security Center'), icon: ShieldAlert },
    { id: 'users', label: tx('Panel Kullanıcıları', 'Panel Users'), icon: Users },
    { id: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), icon: HardDriveUpload },
    { id: 'autossl', label: 'AutoSSL', icon: ShieldCheck },
    { id: 'litespeed', label: tx('Web Sunucusu / LiteSpeed', 'Web Server / LiteSpeed'), icon: Flame },
    { id: 'php', label: 'Multi-PHP', icon: Code2 },
    { id: 'databases', label: tx('Veritabanları', 'Databases'), icon: Database },
    { id: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), icon: Clock },
    { id: 'updates', label: tx('Güncellemeler', 'Updates'), icon: ArrowUpCircle },
    { id: 'settings', label: tx('Ayarlar', 'Settings'), icon: Settings },
  ] as const

  const navigate = (next: string) => {
    setSelectedSite(null)
    setTab(next as any)
    setMobileMenu(false)
  }

  return (
    <div className="min-h-screen flex bg-[#090d16] text-slate-100">
      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 w-64 bg-[#0c1220] border-r border-[#1a253b] flex flex-col transition-transform lg:static lg:translate-x-0 ${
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

        <nav className="flex-1 p-3 space-y-1">
          {navItems.map((item) => {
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
              <div className="text-[10px] text-slate-500">{tx('Sunucu Yöneticisi', 'Server Administrator')}</div>
            </div>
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
          {tab === 'dashboard' && <Dashboard onNavigate={navigate} notify={notify} />}
          {tab === 'monitor' && <MonitorView notify={notify} />}
          {tab === 'sites' && !selectedSite && (
            <SitesView
              onSelectSite={(s) => setSelectedSite(s)}
              onOpenHostingPanel={(s) => setImpersonatedSite(s)}
              notify={notify}
            />
          )}
          {tab === 'sites' && selectedSite && (
            <SiteDetail
              site={selectedSite}
              onBack={() => setSelectedSite(null)}
              onUpdated={(s) => setSelectedSite(s)}
              onOpenHostingPanel={(s) => setImpersonatedSite(s)}
              notify={notify}
            />
          )}
          {tab === 'dns' && <DNSView isAdmin notify={notify} />}
          {tab === 'mail' && <MailView isAdmin notify={notify} />}
          {tab === 'cache' && <CacheView notify={notify} />}
          {tab === 'backups' && <BackupsView isAdmin notify={notify} />}
          {tab === 'security' && <SecurityView notify={notify} />}
          {tab === 'users' && <PanelUsersView notify={notify} />}
          {tab === 'ftp' && <FTPView notify={notify} />}
          {tab === 'autossl' && <AutoSSLView notify={notify} />}
          {tab === 'litespeed' && <LiteSpeedView notify={notify} />}
          {tab === 'php' && <PhpManager notify={notify} />}
          {tab === 'databases' && <DatabasesView isAdmin notify={notify} />}
          {tab === 'crons' && <CronJobsView notify={notify} />}
          {tab === 'updates' && <UpdatesView notify={notify} onCountChange={setUpdateCount} />}
          {tab === 'settings' && (
            <SettingsView
              username={auth.username || 'admin'}
              mode={auth.mode}
              version={auth.version}
              notify={notify}
            />
          )}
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
