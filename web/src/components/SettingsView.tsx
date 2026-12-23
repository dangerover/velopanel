import { AccountSecurity } from './HostingSuite'
import React, { useEffect, useState } from 'react'
import {
  Shield,
  KeyRound,
  Server,
  Save,
  Languages,
  Globe,
  ShieldCheck,
  ShieldAlert,
  RefreshCw,
  ExternalLink,
  CheckCircle2,
  AlertTriangle,
  Trash2,
  Lock,
  SunMoon,
  Power,
  Terminal,
  Copy,
  Eye,
  EyeOff,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n, LangSwitch } from '../i18n'
import { useTheme, ThemeSwitch } from '../theme'
import type { HostnameStatus } from '../types'

export type SettingsSection = 'account' | 'system' | 'appearance' | 'hostname'

interface Props {
  section: SettingsSection
  setSection: (section: SettingsSection) => void
  usesRootPassword: boolean
  adminPort: number
  adminTlsPort: number
  username: string
  mode: 'linux' | 'mock'
  version: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function SettingsView({ username, mode, version, notify, section, setSection, usesRootPassword, adminPort, adminTlsPort }: Props) {
  const { tx } = useI18n()
  const sections = [
    ['hostname', tx('Hostname ve Panel SSL', 'Hostname & Panel SSL')],
    ['account', tx('Şifre ve Güvenlik', 'Password & Security')],
    ['appearance', tx('Görünüm ve Dil', 'Appearance & Language')],
    ['system', tx('Sistem ve Güç', 'System & Power')],
  ] as const
  const { preference, resolved } = useTheme()

  // Hostname & Panel SSL state
  const [hostStatus, setHostStatus] = useState<HostnameStatus | null>(null)
  const [managedZones, setManagedZones] = useState<string[]>([])
  const [hostDomain, setHostDomain] = useState('')
  const [hostEmail, setHostEmail] = useState('')
  const [syncPureFTPd, setSyncPureFTPd] = useState(true)
  const [forceHTTPS, setForceHTTPS] = useState(true)
  const [autoAddDNS, setAutoAddDNS] = useState(true)
  const [hostLoading, setHostLoading] = useState(false)
  const [hostSaving, setHostSaving] = useState(false)
  const [sslBusy, setSslBusy] = useState(false)

  // Admin password state
  const [curPass, setCurPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [confirmPass, setConfirmPass] = useState('')
  const [saving, setSaving] = useState(false)

  // Linux root password state
  const [rootPanelPass, setRootPanelPass] = useState('')
  const [rootNewPass, setRootNewPass] = useState('')
  const [rootConfirmPass, setRootConfirmPass] = useState('')
  const [showRootPass, setShowRootPass] = useState(false)
  const [savingRoot, setSavingRoot] = useState(false)

  // Server power state
  const [powerBusy, setPowerBusy] = useState<'reboot' | 'shutdown' | null>(null)

  const loadHostname = async () => {
    setHostLoading(true)
    try {
      const res = await api.getHostname()
      setHostStatus(res.hostname)
      setManagedZones(res.managed_zones || [])
      setHostDomain(res.hostname.domain || '')
      setHostEmail(res.hostname.email || '')
      setSyncPureFTPd(res.hostname.domain ? res.hostname.sync_pureftpd : true)
      setForceHTTPS(res.hostname.ssl_enabled ? res.hostname.force_https : true)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setHostLoading(false)
    }
  }

  useEffect(() => {
    if (section === 'hostname' && !hostStatus) loadHostname()
  }, [section])

  const cleanDomain = hostDomain.trim().toLowerCase()
  const matchingZone = managedZones.find((z) => cleanDomain.endsWith('.' + z.toLowerCase()))

  const saveHostname = async (e: React.FormEvent) => {
    e.preventDefault()
    setHostSaving(true)
    try {
      const res = await api.updateHostname({
        domain: cleanDomain,
        force_https: hostStatus?.ssl_enabled ? forceHTTPS : undefined,
        sync_pureftpd: syncPureFTPd,
        email: hostEmail.trim(),
        auto_add_dns: Boolean(matchingZone && autoAddDNS),
      })
      setHostStatus(res.hostname)
      const dnsMsg = res.dns_added
        ? tx(` (DNS A kaydı eklendi: ${res.dns_added})`, ` (DNS A record added: ${res.dns_added})`)
        : ''
      notify(
        cleanDomain
          ? tx(`Sunucu hostname "${cleanDomain}" alan adına bağlandı!${dnsMsg}`, `Server hostname bound to "${cleanDomain}"!${dnsMsg}`)
          : tx('Hostname domain bağlantısı kaldırıldı', 'Hostname domain binding removed'),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setHostSaving(false)
    }
  }

  const issueSSL = async () => {
    if (!cleanDomain) {
      notify(tx('Önce bir hostname alan adı girip kaydedin', 'Enter and save a hostname domain first'), 'err')
      return
    }
    setSslBusy(true)
    try {
      // Save domain binding first if user edited the input without saving
      if (hostStatus?.domain !== cleanDomain) {
        await api.updateHostname({
          domain: cleanDomain,
          sync_pureftpd: syncPureFTPd,
          email: hostEmail.trim(),
          auto_add_dns: Boolean(matchingZone && autoAddDNS),
        })
      }
      const res = await api.issueHostnameSSL({
        email: hostEmail.trim(),
        sync_pureftpd: syncPureFTPd,
      })
      setHostStatus(res.hostname)
      setForceHTTPS(res.hostname.force_https)
      notify(
        tx(
          `Hostname için Let's Encrypt SSL kuruldu! Panel artık https://${res.hostname.domain} ve :${adminTlsPort} üzerinden erişilebilir.`,
          `Let's Encrypt SSL issued for hostname! Panel is now live at https://${res.hostname.domain} and :${adminTlsPort}.`,
        ),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSslBusy(false)
    }
  }

  const renewSSL = async () => {
    setSslBusy(true)
    try {
      const res = await api.renewHostnameSSL()
      setHostStatus(res.hostname)
      notify(tx('Hostname SSL sertifikası yenilendi', 'Hostname SSL certificate renewed'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSslBusy(false)
    }
  }

  const removeSSL = async () => {
    if (!window.confirm(tx('Hostname SSL sertifikası devre dışı bırakılsın mı?', 'Disable SSL for the server hostname?'))) {
      return
    }
    setSslBusy(true)
    try {
      const res = await api.removeHostnameSSL()
      setHostStatus(res.hostname)
      notify(tx('Hostname SSL devre dışı bırakıldı', 'Hostname SSL disabled'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSslBusy(false)
    }
  }

  const toggleForceHTTPS = async () => {
    if (!hostStatus?.domain) return
    setHostSaving(true)
    try {
      const next = !hostStatus.force_https
      const res = await api.updateHostname({
        domain: hostStatus.domain,
        force_https: next,
        sync_pureftpd: syncPureFTPd,
      })
      setHostStatus(res.hostname)
      setForceHTTPS(res.hostname.force_https)
      notify(next ? tx('HTTPS zorunlu yönlendirme açıldı', 'Force HTTPS enabled') : tx('HTTPS zorunlu yönlendirme kapatıldı', 'Force HTTPS disabled'))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setHostSaving(false)
    }
  }

  const submitPassword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (newPass !== confirmPass) {
      notify(tx('Yeni şifreler eşleşmiyor', 'New passwords do not match'), 'err')
      return
    }
    setSaving(true)
    try {
      await api.changePassword(curPass, newPass)
      notify(tx('Yönetici şifresi güncellendi (eski oturumlar geçersiz kılındı)!', 'Admin password updated (older sessions invalidated)!'))
      setCurPass('')
      setNewPass('')
      setConfirmPass('')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const generateRootPassword = () => {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*_-'
    const arr = new Uint32Array(18)
    window.crypto.getRandomValues(arr)
    const gen = Array.from(arr, (n) => chars[n % chars.length]).join('')
    setRootNewPass(gen)
    setRootConfirmPass(gen)
    setShowRootPass(true)
  }

  const submitRootPassword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (rootNewPass !== rootConfirmPass) {
      notify(tx('Yeni root şifreleri eşleşmiyor', 'New root passwords do not match'), 'err')
      return
    }
    if (
      !window.confirm(
        tx(
          'Linux sunucu "root" (SSH) şifresi değiştirilsin mi?\n\nYeni şifreyi güvenli bir yere kaydettiğinizden emin olun.',
          'Change the Linux server "root" (SSH) password?\n\nMake sure you have saved the new password securely.',
        ),
      )
    ) {
      return
    }
    setSavingRoot(true)
    try {
      await api.changeRootPassword(rootPanelPass, rootNewPass)
      notify(tx('Linux sunucu root şifresi güncellendi!', 'Linux server root password updated!'))
      setRootPanelPass('')
      setRootNewPass('')
      setRootConfirmPass('')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSavingRoot(false)
    }
  }

  const triggerPower = async (action: 'reboot' | 'shutdown') => {
    const msg =
      action === 'reboot'
        ? tx(
            'Sunucu şimdi YENİDEN BAŞLATILSIN mı?\n\nTüm siteler ve panel yaklaşık 30-60 saniye erişilemez olacaktır.',
            'REBOOT the server now?\n\nAll websites and the panel will be briefly unavailable for ~30-60 seconds.',
          )
        : tx(
            'DİKKAT: Sunucu tamamen KAPATILSIN mı?\n\nSunucu kapandığında panel ve SSH erişimi kesilir; tekrar açmak için VPS sağlayıcı panelini kullanmanız gerekir.',
            'WARNING: Power off (SHUTDOWN) the server completely?\n\nPanel and SSH access will terminate until you turn it back on from your VPS provider console.',
          )
    if (!window.confirm(msg)) return
    setPowerBusy(action)
    try {
      const res = await api.systemPower(action)
      notify(res.message)
    } catch (err: any) {
      notify(err.message, 'err')
      setPowerBusy(null)
    }
  }

  return (
    <div className="space-y-6 max-w-4xl">
      <h2 className="text-xl font-bold text-white">{tx('Ayarlar', 'Settings')}</h2>
      <nav aria-label={tx('Ayar bölümleri', 'Settings sections')} className="flex flex-wrap gap-2">
        {sections.map(([id, label]) => (
          <button key={id} aria-pressed={section === id} onClick={() => setSection(id)}
            className={`rounded-xl px-3 py-2 text-sm font-semibold border transition ${
              section === id ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/40' : 'bg-[#0f1623] text-slate-300 border-[#1e2b45] hover:text-white'
            }`}>
            {label}
          </button>
        ))}
      </nav>

      {section === 'hostname' && <>
      {/* Server Hostname & Panel SSL Card */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-bold text-white flex items-center gap-2">
              <Globe className="w-5 h-5 text-emerald-400" />
              {tx('Sunucu Hostname & Panel SSL', 'Server Hostname & Panel SSL')}
            </h3>
            <p className="text-xs text-slate-400 mt-1">
              {tx(
                'Sunucu hostname adresini bir alan adına (örn. panel.domain.com) bağlayın ve tek tıkla Let\'s Encrypt SSL kurun. Nginx, OpenLiteSpeed, LiteSpeed Enterprise (:443), doğrudan HTTPS ve FTPS ile tam uyumludur.',
                'Bind your server hostname to a domain (e.g. panel.domain.com) and issue Let\'s Encrypt SSL with one click. Works seamlessly across Nginx, OpenLiteSpeed, LiteSpeed Enterprise (:443), direct HTTPS, and FTPS.',
              )}
            </p>
          </div>
          <button
            type="button"
            onClick={loadHostname}
            disabled={hostLoading}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-300 self-start sm:self-auto"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${hostLoading ? 'animate-spin' : ''}`} />
            {tx('Durumu Yenile', 'Refresh Status')}
          </button>
        </div>

        {/* Status Summary Grid */}
        {hostStatus && (
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
            <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
              <div className="text-slate-500">{tx('Sistem Hostname', 'OS Hostname')}</div>
              <div className="text-white font-mono font-semibold mt-1 truncate" title={hostStatus.system_hostname}>
                {hostStatus.system_hostname || '—'}
              </div>
              <div className="text-[11px] text-slate-500 font-mono mt-0.5">
                IP: {hostStatus.server_ip || '—'} • {hostStatus.active_engine.toUpperCase()}
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
              <div className="text-slate-500">{tx('DNS Durumu', 'DNS Status')}</div>
              {!hostStatus.domain ? (
                <div className="text-slate-400 font-medium mt-1">{tx('Alan adı tanımlı değil', 'No domain bound')}</div>
              ) : hostStatus.dns_ready ? (
                <div className="inline-flex items-center gap-1.5 text-emerald-300 font-semibold mt-1">
                  <CheckCircle2 className="w-3.5 h-3.5" /> {tx('DNS Hazır', 'DNS Ready')}
                </div>
              ) : (
                <div className="inline-flex items-center gap-1.5 text-amber-300 font-semibold mt-1">
                  <AlertTriangle className="w-3.5 h-3.5" /> {tx('A Kaydı Bekleniyor', 'Waiting for A Record')}
                </div>
              )}
              {hostStatus.domain && (
                <div className="text-[11px] text-slate-500 font-mono mt-0.5 truncate">
                  {hostStatus.dns_resolved_ips?.length > 0
                    ? `${tx('Çözümlenen', 'Resolved')}: ${hostStatus.dns_resolved_ips.join(', ')}`
                    : `${hostStatus.domain} → ${hostStatus.server_ip}`}
                </div>
              )}
            </div>

            <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
              <div className="text-slate-500">{tx('Panel SSL Sertifikası', 'Panel SSL Certificate')}</div>
              {hostStatus.ssl_enabled ? (
                <>
                  <div className="inline-flex items-center gap-1.5 text-emerald-300 font-semibold mt-1">
                    <ShieldCheck className="w-3.5 h-3.5" /> {tx("Let's Encrypt Aktif", "Let's Encrypt Active")}
                  </div>
                  <div className="text-[11px] text-slate-500 font-mono mt-0.5">
                    {tx('Bitiş', 'Expires')}: {hostStatus.ssl_expires_at || tx('Otomatik', 'Auto')}
                  </div>
                </>
              ) : (
                <>
                  <div className="inline-flex items-center gap-1.5 text-amber-300 font-semibold mt-1">
                    <ShieldAlert className="w-3.5 h-3.5" /> {tx('SSL Kurulu Değil', 'SSL Not Installed')}
                  </div>
                  <div className="text-[11px] text-slate-500 mt-0.5">
                    {tx(`HTTP :${adminPort} üzerinden erişim`, `Accessible via HTTP :${adminPort}`)}
                  </div>
                </>
              )}
            </div>
          </div>
        )}

        {/* Active HTTPS URLs Banner */}
        {hostStatus?.domain && hostStatus.ssl_enabled && (
          <div className="p-4 rounded-xl bg-emerald-500/10 border border-emerald-500/30 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="space-y-1 text-xs">
              <div className="font-semibold text-emerald-300 flex items-center gap-1.5">
                <Lock className="w-3.5 h-3.5" />
                {tx('Güvenli Panel Erişim Adresleri (HTTPS)', 'Secure Panel Access URLs (HTTPS)')}
              </div>
              <div className="flex flex-wrap items-center gap-3 font-mono text-slate-200">
                <a
                  href={`https://${hostStatus.domain}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 text-emerald-300 hover:underline"
                >
                  https://{hostStatus.domain} <ExternalLink className="w-3 h-3" />
                </a>
                <span className="text-slate-600">|</span>
                <a
                  href={`https://${hostStatus.domain}:${adminTlsPort}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 text-cyan-300 hover:underline"
                >
                  https://{hostStatus.domain}:{adminTlsPort} <ExternalLink className="w-3 h-3" />
                </a>
              </div>
            </div>
            <div className="flex items-center gap-2 flex-wrap">
              <button
                type="button"
                onClick={toggleForceHTTPS}
                disabled={hostSaving}
                className="px-3 py-1.5 rounded-lg bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 text-xs font-semibold"
              >
                {tx('HTTPS Zorunlu', 'Force HTTPS')}: {hostStatus.force_https ? tx('Açık', 'On') : tx('Kapalı', 'Off')}
              </button>
              <button
                type="button"
                onClick={renewSSL}
                disabled={sslBusy}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs font-medium"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${sslBusy ? 'animate-spin' : ''}`} /> {tx('Yenile', 'Renew')}
              </button>
              <button
                type="button"
                onClick={removeSSL}
                disabled={sslBusy}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs font-medium"
              >
                <Trash2 className="w-3.5 h-3.5" /> {tx('SSL Kaldır', 'Remove SSL')}
              </button>
            </div>
          </div>
        )}

        {/* Configure Hostname Form */}
        <form onSubmit={saveHostname} className="space-y-4 pt-2 border-t border-[#1a253b]">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {tx('Hostname Alan Adı (FQDN)', 'Hostname Domain (FQDN)')}
              </label>
              <input
                type="text"
                value={hostDomain}
                onChange={(e) => setHostDomain(e.target.value)}
                placeholder="panel.example.com"
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white focus:outline-none focus:border-emerald-500"
              />
              <p className="text-[11px] text-slate-500 mt-1">
                {tx(
                  `Barındırılan sitelerle çakışmaması için alt alan adı kullanın (örn. panel.domain.com → A kaydı: ${hostStatus?.server_ip || 'IP'}).`,
                  `Use a dedicated subdomain to avoid colliding with hosted sites (e.g. panel.domain.com → A record: ${hostStatus?.server_ip || 'IP'}).`,
                )}
              </p>
            </div>

            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {tx("Let's Encrypt E-posta (Opsiyonel)", "Let's Encrypt Email (Optional)")}
              </label>
              <input
                type="email"
                value={hostEmail}
                onChange={(e) => setHostEmail(e.target.value)}
                placeholder="admin@example.com"
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white focus:outline-none focus:border-emerald-500"
              />
              <p className="text-[11px] text-slate-500 mt-1">
                {tx('Sertifika yenileme bildirimleri ve AutoSSL için kullanılır.', 'Used for certificate expiry notices and AutoSSL renewals.')}
              </p>
            </div>
          </div>

          <div className="space-y-2">
            {matchingZone && (
              <label className="flex items-center gap-2.5 text-xs text-cyan-200 cursor-pointer">
                <input
                  type="checkbox"
                  checked={autoAddDNS}
                  onChange={(e) => setAutoAddDNS(e.target.checked)}
                  className="rounded border-slate-600 bg-slate-900 text-cyan-500"
                />
                {tx(
                  `BIND9 DNS bölgesine ("${matchingZone}") otomatik A kaydı ekle (${cleanDomain} → ${hostStatus?.server_ip || ''})`,
                  `Automatically create DNS A record in BIND9 zone "${matchingZone}" (${cleanDomain} → ${hostStatus?.server_ip || ''})`,
                )}
              </label>
            )}

            <label className="flex items-center gap-2.5 text-xs text-slate-300 cursor-pointer">
              <input
                type="checkbox"
                checked={syncPureFTPd}
                onChange={(e) => setSyncPureFTPd(e.target.checked)}
                className="rounded border-slate-600 bg-slate-900 text-emerald-500"
              />
              {tx(
                'SSL sertifikasını Pure-FTPd (FTPS) servisiyle otomatik senkronize et',
                'Automatically sync hostname SSL certificate to Pure-FTPd (FTPS)',
              )}
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-3 pt-1">
            <button
              type="submit"
              disabled={hostSaving}
              className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] border border-[#24334d] text-white font-semibold text-xs sm:text-sm transition"
            >
              <Save className="w-4 h-4 text-emerald-400" />
              {hostSaving ? tx('Kaydediliyor...', 'Saving...') : tx('Hostname Bağla & Kaydet', 'Bind & Save Hostname')}
            </button>

            <button
              type="button"
              onClick={issueSSL}
              disabled={sslBusy || !cleanDomain}
              className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-45 text-slate-950 font-semibold text-xs sm:text-sm transition shadow-lg shadow-emerald-500/20"
            >
              <ShieldCheck className="w-4 h-4" />
              {sslBusy
                ? tx('SSL Kuruluyor...', 'Issuing SSL...')
                : hostStatus?.ssl_enabled && hostStatus.domain === cleanDomain
                  ? tx('SSL Yeniden Doğrula', 'Re-issue SSL')
                  : tx("Hostname'e Ücretsiz SSL Kur", 'Issue Free Hostname SSL')}
            </button>
          </div>
        </form>
      </div>

      </>}
      {section === 'appearance' && <>
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <SunMoon className="w-4 h-4 text-amber-400" />
            {tx('Görünüm & Tema (Gündüz / Gece)', 'Appearance & Theme (Light / Dark)')}
          </h3>
          <p className="text-xs text-slate-400 mt-1">
            {preference === 'system'
              ? tx(
                  `Sistem ayarlarına göre otomatik seçiliyor (Şu an aktif: ${resolved === 'light' ? 'Gündüz Modu' : 'Gece Modu'}).`,
                  `Automatically follows your OS theme (Currently active: ${resolved === 'light' ? 'Light Mode' : 'Dark Mode'}).`,
                )
              : tx(
                  'Otomatik (Sistem), Gündüz veya Gece modu arasında anında geçiş yapabilirsiniz.',
                  'Switch instantaneously between Auto (System), Light, and Dark modes.',
                )}
          </p>
        </div>
        <ThemeSwitch />
      </div>

      {/* Language Selector */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 flex items-center justify-between gap-4">
        <div>
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Languages className="w-4 h-4 text-cyan-400" />
            {tx('Arayüz Dili', 'Interface Language')}
          </h3>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Türkçe ve İngilizce arasında anında geçiş yapabilirsiniz.', 'Switch instantaneously between Turkish and English.')}
          </p>
        </div>
        <LangSwitch />
      </div>

      </>}
      {section === 'account' && <AccountSecurity />}
      {section === 'account' && !usesRootPassword && (
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
            <div>
              <h3 className="text-sm font-bold text-white flex items-center gap-2">
                <KeyRound className="w-4 h-4 text-emerald-400" /> {tx('Panel Yönetici Şifresi Değiştir', 'Change Panel Admin Password')} ({username})
              </h3>
              <p className="text-xs text-slate-400 mt-1">
                {tx('Bu değişiklik yalnızca panel girişinizi etkiler.', 'This changes only your panel login.')}
              </p>
            </div>
            <form onSubmit={submitPassword} className="space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Mevcut Panel Şifresi', 'Current Panel Password')}</label>
                <input
                  type="password"
                  required
                  value={curPass}
                  onChange={(e) => setCurPass(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Yeni Şifre (en az 8 karakter)', 'New Password (min 8 chars)')}</label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={newPass}
                  onChange={(e) => setNewPass(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Yeni Şifre (Tekrar)', 'Confirm New Password')}</label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={confirmPass}
                  onChange={(e) => setConfirmPass(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>
              <button
                type="submit"
                disabled={saving}
                className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
              >
                <Save className="w-4 h-4" /> {saving ? tx('Güncelleniyor...', 'Updating...') : tx('Panel Şifresini Güncelle', 'Update Panel Password')}
              </button>
            </form>
          </div>
        )}

      {mode === 'linux' && section === (usesRootPassword ? 'account' : 'system') && (
        <div className="bg-[#0f1623] border border-amber-500/30 rounded-2xl p-6 space-y-4">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h3 className="text-sm font-bold text-white flex items-center gap-2">
                <Terminal className="w-4 h-4 text-amber-400" /> {usesRootPassword
                  ? tx('Linux root şifresi (SSH ve Panel)', 'Linux root password (SSH & Panel)')
                  : tx('Linux root şifresi (SSH)', 'Linux root password (SSH)')}
              </h3>
              <p className="text-xs text-slate-400 mt-1">
                {usesRootPassword ? tx(
                  'Yönetici panel girişi doğrudan Linux root hesabıyla senkronizedir. Bu şifreyi değiştirdiğinizde hem SSH hem de VeloPanel root giriş şifresi güncellenir.',
                  'Admin panel login authenticates directly against Linux root. Updating this changes both SSH and VeloPanel root passwords.',
                ) : tx('Panel yönetici şifreniz ayrı kalır.', 'Your panel administrator password stays separate.')}
              </p>
            </div>
            <button
              type="button"
              onClick={generateRootPassword}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-cyan-300 border border-[#24334d] shrink-0"
            >
              <Sparkles className="w-3.5 h-3.5" /> {tx('Şifre Üret', 'Generate')}
            </button>
          </div>
          <form onSubmit={submitRootPassword} className="space-y-4">
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {tx('Mevcut Linux root Şifresi', 'Current Linux root Password')}
              </label>
              <input
                type="password"
                required
                value={rootPanelPass}
                onChange={(e) => setRootPanelPass(e.target.value)}
                placeholder={tx('Doğrulama için mevcut root şifreniz', 'Current root password for confirmation')}
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {tx('Yeni Linux root Şifresi (en az 8 karakter)', 'New Linux root Password (min 8 chars)')}
              </label>
              <div className="relative flex items-center gap-1.5">
                <input
                  type={showRootPass ? 'text' : 'password'}
                  required
                  minLength={8}
                  maxLength={128}
                  value={rootNewPass}
                  onChange={(e) => setRootNewPass(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white pr-20"
                />
                <div className="absolute right-2 flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => setShowRootPass((v) => !v)}
                    className="p-1.5 rounded-lg text-slate-400 hover:text-white"
                    title={showRootPass ? tx('Gizle', 'Hide') : tx('Göster', 'Show')}
                  >
                    {showRootPass ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                  {rootNewPass && (
                    <button
                      type="button"
                      onClick={() => {
                        navigator.clipboard?.writeText(rootNewPass)
                        notify(tx('Yeni root şifresi panoya kopyalandı', 'New root password copied to clipboard'))
                      }}
                      className="p-1.5 rounded-lg text-slate-400 hover:text-emerald-300"
                      title={tx('Kopyala', 'Copy')}
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                  )}
                </div>
              </div>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {tx('Yeni Linux root Şifresi (Tekrar)', 'Confirm New Linux root Password')}
              </label>
              <input
                type={showRootPass ? 'text' : 'password'}
                required
                minLength={8}
                maxLength={128}
                value={rootConfirmPass}
                onChange={(e) => setRootConfirmPass(e.target.value)}
                className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
              />
            </div>
            <button
              type="submit"
              disabled={savingRoot}
              className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
            >
              <KeyRound className="w-4 h-4" /> {savingRoot ? tx('Değiştiriliyor...', 'Updating...') : tx('Linux root Şifresini Değiştir', 'Change Linux root Password')}
            </button>
          </form>
        </div>
      )}

      {section === 'system' && <>
      <div className="bg-[#0f1623] border border-rose-500/30 rounded-2xl p-6 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Power className="w-4 h-4 text-rose-400" /> {tx('Sunucu Güç Yönetimi (Yeniden Başlat / Kapat)', 'Server Power Controls (Reboot / Shutdown)')}
          </h3>
          <p className="text-xs text-slate-400 mt-1">
            {tx(
              'Çekirdek (Kernel) güncellemeleri sonrası sunucuyu güvenle yeniden başlatabilir veya sunucuyu tamamen kapatabilirsiniz.',
              'Safely reboot the server after kernel updates or power off the server completely.',
            )}
          </p>
        </div>
        <div className="flex items-center gap-2.5 flex-wrap shrink-0">
          <button
            type="button"
            disabled={powerBusy !== null}
            onClick={() => triggerPower('reboot')}
            className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs sm:text-sm transition"
          >
            <RefreshCw className={`w-4 h-4 ${powerBusy === 'reboot' ? 'animate-spin' : ''}`} />
            {powerBusy === 'reboot' ? tx('Yeniden Başlatılıyor...', 'Rebooting...') : tx('Sunucuyu Yeniden Başlat', 'Reboot Server')}
          </button>
          <button
            type="button"
            disabled={powerBusy !== null}
            onClick={() => triggerPower('shutdown')}
            className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-rose-600 hover:bg-rose-500 disabled:opacity-50 text-white font-semibold text-xs sm:text-sm transition"
          >
            <Power className="w-4 h-4" />
            {powerBusy === 'shutdown' ? tx('Kapatılıyor...', 'Shutting Down...') : tx('Sunucuyu Kapat', 'Shutdown Server')}
          </button>
        </div>
      </div>

      {/* System Info */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-3">
        <h3 className="text-sm font-bold text-white flex items-center gap-2">
          <Server className="w-4 h-4 text-cyan-400" /> {tx('VeloPanel Sistem Bilgisi', 'VeloPanel System Info')}
        </h3>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">{tx('Panel Sürümü', 'Panel Version')}</div>
            <div className="text-white font-semibold mt-1">VeloPanel v{version}</div>
          </div>
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">{tx('Çalışma Modu', 'Execution Mode')}</div>
            <div className="text-emerald-300 font-semibold mt-1 uppercase">{mode}</div>
          </div>
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">{tx('Mimari', 'Architecture')}</div>
            <div className="text-white font-semibold mt-1">Go Single-Binary + React</div>
          </div>
        </div>
        <div className="flex items-start gap-2.5 text-xs text-slate-400 pt-2">
          <Shield className="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
          <span>
            {tx(
              'Güvenlik önerisi: Gelişmiş güvenlik duvarı, Fail2ban ve sunucu sıkılaştırma ayarları için sol menüden Güvenlik Merkezi sekmesini kullanın.',
              'Security tip: Open the Security Center from the sidebar to manage UFW firewall rules, Fail2ban jails, and one-click server hardening.',
            )}
          </span>
        </div>
      </div>
      </>}
    </div>
  )
}
