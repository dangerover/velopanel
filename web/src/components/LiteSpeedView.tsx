import { serviceState } from '../navigation'
import React, { useEffect, useState } from 'react'
import {
  Flame,
  Zap,
  Wind,
  KeyRound,
  CheckCircle2,
  ShieldCheck,
  RefreshCw,
  ArrowRightLeft,
  ExternalLink,
  Terminal,
  Download,
  Play,
  Square,
  RotateCw,
  MoveRight,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { LiteSpeedStatus, OpenLiteSpeedStatus } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function LiteSpeedView({ notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<LiteSpeedStatus | null>(null)
  const [ols, setOls] = useState<OpenLiteSpeedStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [switching, setSwitching] = useState(false)

  // Enterprise Install form
  const [installSerial, setInstallSerial] = useState('')
  const [adminPass, setAdminPass] = useState('')
  const [installLSPHP, setInstallLSPHP] = useState(true)
  const [startingInstall, setStartingInstall] = useState(false)

  // OpenLiteSpeed Install form
  const [olsAdminPass, setOlsAdminPass] = useState('')
  const [olsInstallLSPHP, setOlsInstallLSPHP] = useState(true)
  const [startingOls, setStartingOls] = useState(false)

  // Enterprise License management
  const [newSerial, setNewSerial] = useState('')
  const [licenseBusy, setLicenseBusy] = useState(false)
  const [cliOutput, setCliOutput] = useState('')

  const load = async () => {
    try {
      const res = await api.litespeedStatus()
      setStatus(res.litespeed)
      setOls(res.openlitespeed)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  useEffect(() => {
    if (!status?.install_running && !ols?.install_running) return
    const id = setInterval(load, 3000)
    return () => clearInterval(id)
  }, [status?.install_running, ols?.install_running])

  const switchEngine = async (engine: 'nginx' | 'openlitespeed' | 'litespeed') => {
    if (status?.web_engine === engine) return
    const labels = {
      nginx: 'Nginx + PHP-FPM',
      openlitespeed: tx('OpenLiteSpeed (Ücretsiz)', 'OpenLiteSpeed (Free)'),
      litespeed: 'LiteSpeed Enterprise',
    }
    const label = labels[engine]
    if (
      !window.confirm(
        tx(
          `Aktif web sunucusunu "${label}" olarak değiştirmek istiyor musunuz?\n\nTüm mevcut siteleriniz ve phpMyAdmin otomatik senkronize edilecek ve 80/443/8081 portları yeni motora devredilecektir.`,
          `Switch active web server engine to "${label}"?\n\nAll existing sites and phpMyAdmin will sync automatically and ports 80/443/8081 will switch to the new engine.`,
        ),
      )
    ) {
      return
    }
    setSwitching(true)
    try {
      await api.switchWebEngine(engine)
      notify(tx(`Web sunucusu motoru ${label} olarak değiştirildi!`, `Web server switched to ${label}!`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSwitching(false)
    }
  }

  const startInstallEnterprise = async (e: React.FormEvent) => {
    e.preventDefault()
    setStartingInstall(true)
    try {
      await api.installLiteSpeed({
        serial: installSerial.trim() || 'TRIAL',
        admin_password: adminPass,
        install_lsphp: installLSPHP,
      })
      notify(tx('LiteSpeed Enterprise kurulumu arka planda başlatıldı!', 'LiteSpeed Enterprise installation started in background!'))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setStartingInstall(false)
    }
  }

  const startInstallOLS = async (e: React.FormEvent) => {
    e.preventDefault()
    setStartingOls(true)
    try {
      await api.installOpenLiteSpeed({
        admin_password: olsAdminPass,
        install_lsphp: olsInstallLSPHP,
      })
      notify(tx('OpenLiteSpeed kurulumu arka planda başlatıldı!', 'OpenLiteSpeed installation started in background!'))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setStartingOls(false)
    }
  }

  const applyLicense = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newSerial.trim()) return
    setLicenseBusy(true)
    setCliOutput('')
    try {
      const res = await api.applyLiteSpeedLicense(newSerial.trim())
      setCliOutput(res.output || tx('Lisans kaydedildi.', 'License registered.'))
      setNewSerial('')
      notify(tx('LiteSpeed Enterprise lisans anahtarı güncellendi!', 'LiteSpeed Enterprise license key updated!'))
      await load()
    } catch (err: any) {
      setCliOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setLicenseBusy(false)
    }
  }

  const verifyLicense = async () => {
    setLicenseBusy(true)
    try {
      const res = await api.verifyLiteSpeedLicense()
      setCliOutput(res.output || tx('Lisans doğrulandı.', 'License verified.'))
      notify(tx('Lisans doğrulama tamamlandı', 'License verification complete'))
      await load()
    } catch (err: any) {
      setCliOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setLicenseBusy(false)
    }
  }

  const migrateLicense = async () => {
    if (!window.confirm(tx('LiteSpeed Enterprise lisansını başka sunucuya taşımak için serbest bırakmak istiyor musunuz?', 'Release LiteSpeed Enterprise license to migrate to another server?'))) {
      return
    }
    setLicenseBusy(true)
    try {
      const res = await api.migrateLiteSpeedLicense()
      setCliOutput(res.output || tx('Lisans taşıma tamamlandı.', 'License migration complete.'))
      notify(tx('Lisans taşıma komutu çalıştırıldı', 'License migration command executed'))
      await load()
    } catch (err: any) {
      setCliOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setLicenseBusy(false)
    }
  }

  const renderState = (state: string | null) => state && (
    <span className={`text-xs ${state === 'active' ? 'text-emerald-300' : 'text-slate-400'}`}>
      {serviceState(state, tx)}
    </span>
  )
  const [controlling, setControlling] = useState(false)
  const controlLS = async (action: 'start' | 'stop' | 'restart' | 'reload') => {
    if (controlling || switching) return
    if ((action === 'stop' || action === 'restart') && !confirm(tx('Web servisi kısa süreliğine kesilebilir. Devam edilsin mi?', 'This may interrupt web traffic. Continue?'))) return
    setControlling(true)
    try {
      await api.controlLiteSpeed(action)
      notify(tx(`LiteSpeed Enterprise ${action} uygulandı`, `LiteSpeed Enterprise ${action} applied`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setControlling(false)
    }
  }

  const controlOLS = async (action: 'start' | 'stop' | 'restart' | 'reload') => {
    if (controlling || switching) return
    if ((action === 'stop' || action === 'restart') && !confirm(tx('Web servisi kısa süreliğine kesilebilir. Devam edilsin mi?', 'This may interrupt web traffic. Continue?'))) return
    setControlling(true)
    try {
      await api.controlOpenLiteSpeed(action)
      notify(tx(`OpenLiteSpeed ${action} uygulandı`, `OpenLiteSpeed ${action} applied`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setControlling(false)
    }
  }

  if (loading || !status) {
    return <div className="h-48 rounded-2xl bg-[#0f1623] border border-[#1e2b45] animate-pulse" />
  }

  const webAdminHost = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1'

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h2 className="text-xl font-bold text-white flex items-center gap-2">
            <Flame className="w-5 h-5 text-amber-400" /> {tx('Web Sunucusu Motorları (Nginx • OpenLiteSpeed • Enterprise)', 'Web Server Engines (Nginx • OpenLiteSpeed • Enterprise)')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Nginx + PHP-FPM, ücretsiz OpenLiteSpeed ve ücretli LiteSpeed Enterprise arasında tek tıkla geçiş yapın', 'Switch seamlessly between Nginx + PHP-FPM, free OpenLiteSpeed, and LiteSpeed Enterprise')}
          </p>
        </div>
        <button
          onClick={load}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200 border border-[#24334d]"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${status.install_running || ols?.install_running ? 'animate-spin' : ''}`} />{' '}
          {tx('Durumu Yenile', 'Refresh Status')}
        </button>
      </div>

      {/* 3-Engine Switcher Cards */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        {/* 1. Nginx */}
        <div
          className={`rounded-2xl p-5 border transition flex flex-col justify-between gap-4 ${
            status.web_engine === 'nginx'
              ? 'bg-emerald-500/10 border-emerald-500/50 shadow-lg shadow-emerald-500/10'
              : 'bg-[#0f1623] border-[#1e2b45]'
          }`}
        >
          <div>
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2.5">
                <div className="w-10 h-10 rounded-xl bg-emerald-500/15 text-emerald-400 flex items-center justify-center shrink-0">
                  <Zap className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-sm font-bold text-white">Nginx + PHP-FPM</h3>
                  {renderState(status.nginx_status)}
                  <div className="text-[11px] text-slate-400">{tx('Açık Kaynak • Ultra Hafif', 'Open Source • Ultra Lightweight')}</div>
                </div>
              </div>
              {status.web_engine === 'nginx' && (
                <span className="px-2 py-0.5 rounded-full bg-emerald-500/20 text-emerald-300 text-[11px] font-semibold">
                  {tx('Seçili', 'Selected')}
                </span>
              )}
            </div>
            <ul className="mt-4 space-y-1.5 text-xs text-slate-300">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400 shrink-0" /> {tx('PHP 7.4–8.6 FPM desteği', 'PHP 7.4–8.6 FPM support')}
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400 shrink-0" /> {tx('Ücretsiz, minimum RAM', 'Free, minimal RAM footprint')}
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400 shrink-0" /> {tx('Laravel & özel PHP için ideal', 'Ideal for Laravel & custom PHP')}
              </li>
            </ul>
          </div>

          <button
            disabled={status.web_engine === 'nginx' || switching || controlling}
            onClick={() => switchEngine('nginx')}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition disabled:opacity-50 bg-[#161f30] hover:bg-emerald-500 hover:text-slate-950 text-slate-200 border border-[#24334d]"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {status.web_engine === 'nginx' ? tx('Seçili web sunucusu', 'Selected web server') : switching ? tx('Geçiliyor...', 'Switching...') : tx("Nginx'e Geç", 'Switch to Nginx')}
          </button>
        </div>

        {/* 2. OpenLiteSpeed (Free) */}
        <div
          className={`rounded-2xl p-5 border transition flex flex-col justify-between gap-4 ${
            status.web_engine === 'openlitespeed'
              ? 'bg-cyan-500/10 border-cyan-500/50 shadow-lg shadow-cyan-500/10'
              : 'bg-[#0f1623] border-[#1e2b45]'
          }`}
        >
          <div>
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2.5">
                <div className="w-10 h-10 rounded-xl bg-cyan-500/15 text-cyan-400 flex items-center justify-center shrink-0">
                  <Wind className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-sm font-bold text-white">OpenLiteSpeed</h3>
                  {renderState(ols?.installed ? (ols.active ? 'active' : 'inactive') : null)}
                  <div className="text-[11px] text-cyan-300/90">{tx('Ücretsiz • Açık Kaynak • Lisanssız', 'Free • Open Source • No License')}</div>
                </div>
              </div>
              {status.web_engine === 'openlitespeed' ? (
                <span className="px-2 py-0.5 rounded-full bg-cyan-500/20 text-cyan-300 text-[11px] font-semibold">
                  {tx('Seçili', 'Selected')}
                </span>
              ) : (
                <span className="px-2 py-0.5 rounded-full bg-slate-800 text-slate-400 text-[11px]">
                  {ols?.installed ? tx('Kurulu', 'Installed') : tx('Kurulu Değil', 'Not Installed')}
                </span>
              )}
            </div>
            <ul className="mt-4 space-y-1.5 text-xs text-slate-300">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-cyan-400 shrink-0" /> {tx('Ücretsiz', 'Free')} <b>LSCache</b> + <b>HTTP/3 QUIC</b>
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-cyan-400 shrink-0" /> {tx('Yüksek hızlı', 'High-speed')} <b>LSAPI / LSPHP</b> (8.1–8.6)
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-cyan-400 shrink-0" /> Rewrite <code className="text-cyan-300">.htaccess</code> + WebAdmin :7081
              </li>
            </ul>
          </div>

          <button
            disabled={!ols?.installed || status.web_engine === 'openlitespeed' || switching || controlling}
            onClick={() => switchEngine('openlitespeed')}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition disabled:opacity-45 bg-cyan-500 hover:bg-cyan-400 text-slate-950"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {status.web_engine === 'openlitespeed'
              ? tx('Seçili web sunucusu', 'Selected web server')
              : !ols?.installed
                ? tx('Önce Aşağıdan Kurun', 'Install Below First')
                : switching
                  ? tx('Geçiliyor...', 'Switching...')
                  : tx("OpenLiteSpeed'e Geç", 'Switch to OpenLiteSpeed')}
          </button>
        </div>

        {/* 3. LiteSpeed Enterprise */}
        <div
          className={`rounded-2xl p-5 border transition flex flex-col justify-between gap-4 ${
            status.web_engine === 'litespeed'
              ? 'bg-amber-500/10 border-amber-500/50 shadow-lg shadow-amber-500/10'
              : 'bg-[#0f1623] border-[#1e2b45]'
          }`}
        >
          <div>
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2.5">
                <div className="w-10 h-10 rounded-xl bg-amber-500/15 text-amber-400 flex items-center justify-center shrink-0">
                  <Flame className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-sm font-bold text-white">LiteSpeed Enterprise</h3>
                  {renderState(status.installed ? (status.active ? 'active' : 'inactive') : null)}
                  <div className="text-[11px] text-amber-300/90">{tx('Ücretli Lisans / 15 Gün Trial', 'Paid License / 15-Day Trial')}</div>
                </div>
              </div>
              {status.web_engine === 'litespeed' ? (
                <span className="px-2 py-0.5 rounded-full bg-amber-500/20 text-amber-300 text-[11px] font-semibold">
                  {tx('Seçili', 'Selected')}
                </span>
              ) : (
                <span className="px-2 py-0.5 rounded-full bg-slate-800 text-slate-400 text-[11px]">
                  {status.installed ? tx('Kurulu', 'Installed') : tx('Kurulu Değil', 'Not Installed')}
                </span>
              )}
            </div>
            <ul className="mt-4 space-y-1.5 text-xs text-slate-300">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400 shrink-0" /> {tx('%100 Apache', '100% Apache')} <code className="text-amber-300">.htaccess</code> {tx('uyumu', 'compatibility')}
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400 shrink-0" /> {tx('Kurumsal', 'Enterprise')} <b>LSCache</b> + <b>HTTP/3</b> + ModSecurity
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400 shrink-0" /> {tx('Lisans yönetimi', 'License CLI')} (`-r/-V/-m`) + WebAdmin :7080
              </li>
            </ul>
          </div>

          <button
            disabled={!status.installed || status.web_engine === 'litespeed' || switching || controlling}
            onClick={() => switchEngine('litespeed')}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition disabled:opacity-45 bg-amber-500 hover:bg-amber-400 text-slate-950"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {status.web_engine === 'litespeed'
              ? tx('Seçili web sunucusu', 'Selected web server')
              : !status.installed
                ? tx('Önce Aşağıdan Kurun', 'Install Below First')
                : switching
                  ? tx('Geçiliyor...', 'Switching...')
                  : tx("LiteSpeed Enterprise'a Geç", 'Switch to LiteSpeed Enterprise')}
          </button>
        </div>
      </div>

      {/* OpenLiteSpeed Install / Management Card */}
      {ols && (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-base font-bold text-white flex items-center gap-2">
                <Wind className="w-4 h-4 text-cyan-400" /> {tx('OpenLiteSpeed (Ücretsiz) Yönetimi', 'OpenLiteSpeed (Free) Management')}
              </h3>
              <p className="text-xs text-slate-400 mt-0.5">
                {ols.installed
                  ? `${ols.version || 'OpenLiteSpeed'} • ${tx('İzole /usr/local/ols kurulumu • Lisans gerektirmez', 'Isolated /usr/local/ols install • No license required')}`
                  : tx('LiteSpeed Enterprise kurulumunu etkilemeden /usr/local/ols dizinine izole kurulur.', 'Installs cleanly in /usr/local/ols side-by-side without touching LiteSpeed Enterprise.')}
              </p>
            </div>
            {ols.installed && (
              <div className="flex items-center gap-2">
                <span
                  className={`px-2.5 py-1 rounded-full text-xs font-semibold ${
                    ols.active ? 'bg-cyan-500/15 text-cyan-300' : 'bg-slate-800 text-slate-400'
                  }`}
                >
                  {ols.active ? tx('Çalışıyor', 'Running') : tx('Hazır (Durduruldu)', 'Ready (Stopped)')}
                </span>
                <a
                  href={`https://${webAdminHost}:${ols.webadmin_port || 7081}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-cyan-300 border border-[#24334d]"
                >
                  OLS WebAdmin (:{ols.webadmin_port || 7081}) <ExternalLink className="w-3.5 h-3.5" />
                </a>
              </div>
            )}
          </div>

          {!ols.installed && !ols.install_running && (
            <form onSubmit={startInstallOLS} className="flex flex-wrap items-end gap-3">
              <div className="flex-1 min-w-[220px]">
                <label className="block text-xs text-slate-400 mb-1.5">{tx('OLS WebAdmin Şifresi (Port 7081, kullanıcı: admin)', 'OLS WebAdmin Password (Port 7081, user: admin)')}</label>
                <input
                  type="password"
                  required
                  minLength={6}
                  value={olsAdminPass}
                  onChange={(e) => setOlsAdminPass(e.target.value)}
                  placeholder={tx('En az 6 karakter', 'Min 6 characters')}
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>
              <label className="inline-flex items-center gap-2 text-xs text-slate-300 pb-2.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={olsInstallLSPHP}
                  onChange={(e) => setOlsInstallLSPHP(e.target.checked)}
                  className="rounded border-slate-600 bg-slate-900 text-cyan-500"
                />
                {tx('LSPHP paketlerini kontrol et/kur', 'Check/install LSPHP packages')}
              </label>
              <button
                type="submit"
                disabled={startingOls}
                className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-xs"
              >
                <Download className="w-4 h-4" /> {startingOls ? tx('Başlatılıyor...', 'Starting...') : tx('OpenLiteSpeed Kur', 'Install OpenLiteSpeed')}
              </button>
            </form>
          )}

          {ols.installed && (
            <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-[#1a253b]">
              <div className="flex flex-wrap gap-2">
                <button
                  disabled={switching || controlling || status.web_engine !== 'openlitespeed' || !!ols?.active}
                  onClick={() => controlOLS('start')}
                  className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 text-emerald-300 text-xs font-semibold"
                >
                  <Play className="w-3.5 h-3.5" /> {tx('Başlat', 'Start')}
                </button>
                <button
                  disabled={switching || controlling || status.web_engine !== 'openlitespeed' || !ols?.active}
                  onClick={() => controlOLS('reload')}
                  className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-cyan-500/15 text-cyan-300 text-xs font-semibold"
                >
                  <RefreshCw className="w-3.5 h-3.5" /> Reload
                </button>
                <button
                  disabled={switching || controlling || status.web_engine !== 'openlitespeed' || !ols?.active}
                  onClick={() => controlOLS('restart')}
                  className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-amber-500/15 text-amber-300 text-xs font-semibold"
                >
                  <RotateCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
                </button>
                <button
                  disabled={switching || controlling || !ols?.active}
                  onClick={() => controlOLS('stop')}
                  className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-rose-500/15 text-rose-300 text-xs font-semibold"
                >
                  <Square className="w-3.5 h-3.5" /> {tx('Durdur', 'Stop')}
                </button>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {(ols.lsphp_versions || []).map((v) => (
                  <span
                    key={v}
                    className="px-2 py-0.5 rounded bg-indigo-500/15 border border-indigo-500/25 text-indigo-300 text-[11px] font-mono"
                  >
                    lsphp{v.replace('.', '')}
                  </span>
                ))}
              </div>
            </div>
          )}

          {(ols.install_running || ols.install_log) && (
            <pre className="p-3.5 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] max-h-56 overflow-auto whitespace-pre-wrap">
              {ols.install_log || tx('Kurulum başlatılıyor...', 'Starting installation...')}
            </pre>
          )}
        </div>
      )}

      {/* Enterprise Installer Panel */}
      {(!status.installed || status.install_running) && (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
          <div>
            <h3 className="text-base font-bold text-white flex items-center gap-2">
              <Download className="w-4 h-4 text-amber-400" /> {tx('LiteSpeed Web Server Enterprise Kurulumu', 'LiteSpeed Web Server Enterprise Installer')}
            </h3>
            <p className="text-xs text-slate-400 mt-1">
              {tx('Ücretli Enterprise lisans anahtarınızı girebilir veya 15 günlük ücretsiz Enterprise Trial', 'Enter your paid Enterprise serial key or start with the official 15-day Enterprise Trial')} (<code className="text-amber-300">TRIAL</code>).
            </p>
          </div>

          {!status.install_running && (
            <form onSubmit={startInstallEnterprise} className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('Enterprise Lisans Anahtarı (Serial Key)', 'Enterprise License Serial Key')}
                </label>
                <div className="flex gap-2">
                  <input
                    type="text"
                    value={installSerial}
                    onChange={(e) => setInstallSerial(e.target.value)}
                    placeholder={tx('XXXX-XXXX-XXXX-XXXX veya TRIAL', 'XXXX-XXXX-XXXX-XXXX or TRIAL')}
                    className="flex-1 px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                  <button
                    type="button"
                    onClick={() => setInstallSerial('TRIAL')}
                    className="px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/30 text-amber-300 text-xs font-semibold whitespace-nowrap"
                  >
                    {tx('15 Gün Trial', '15-Day Trial')}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('WebAdmin Şifresi (Port 7080, kullanıcı: admin)', 'WebAdmin Password (Port 7080, user: admin)')}
                </label>
                <input
                  type="password"
                  required
                  minLength={6}
                  value={adminPass}
                  onChange={(e) => setAdminPass(e.target.value)}
                  placeholder={tx('En az 6 karakter', 'Min 6 characters')}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                />
              </div>

              <div className="md:col-span-2 flex flex-wrap items-center justify-between gap-4 pt-1">
                <label className="inline-flex items-center gap-2.5 text-sm text-slate-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={installLSPHP}
                    onChange={(e) => setInstallLSPHP(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-amber-500"
                  />
                  {tx('Resmi LiteSpeed reposundan LSPHP paketlerini kur', 'Install LSPHP packages from official LiteSpeed repository')}
                </label>

                <button
                  type="submit"
                  disabled={startingInstall}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  <Flame className="w-4 h-4" />
                  {startingInstall ? tx('Başlatılıyor...', 'Starting...') : tx('LiteSpeed Enterprise Kur', 'Install LiteSpeed Enterprise')}
                </button>
              </div>
            </form>
          )}

          {(status.install_running || status.install_log) && (
            <div className="space-y-2">
              <div className="text-xs font-semibold text-amber-300 flex items-center gap-2">
                <Terminal className="w-4 h-4" />
                {status.install_running ? tx('Kurulum devam ediyor...', 'Installation in progress...') : tx('Son Kurulum Çıktısı', 'Last Installation Output')}
              </div>
              <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] max-h-64 overflow-auto whitespace-pre-wrap">
                {status.install_log || tx('Başlatılıyor...', 'Starting...')}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Installed Enterprise License & Service Control */}
      {status.installed && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-base font-bold text-white flex items-center gap-2">
                  <KeyRound className="w-4 h-4 text-amber-400" /> {tx('Enterprise Lisans Yönetimi', 'Enterprise License Management')}
                </h3>
                <p className="text-xs text-slate-400 mt-1">{status.version || 'LiteSpeed Enterprise'}</p>
              </div>
              <span
                className={`px-2.5 py-1 rounded-full text-xs font-semibold ${
                  status.license_type === 'enterprise'
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : status.license_type === 'trial'
                      ? 'bg-amber-500/15 text-amber-300'
                      : 'bg-rose-500/15 text-rose-300'
                }`}
              >
                {status.license_status}
              </span>
            </div>

            {status.serial_masked && (
              <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b] flex items-center justify-between text-xs">
                <span className="text-slate-400">{tx('Aktif Seri Anahtarı', 'Active Serial Key')}</span>
                <span className="font-mono text-amber-300 font-semibold">{status.serial_masked}</span>
              </div>
            )}

            <form onSubmit={applyLicense} className="space-y-3">
              <label className="block text-xs font-medium text-slate-400">
                {tx('Ücretli Enterprise Lisans Anahtarı Uygula / Yükselt', 'Apply / Upgrade Enterprise License Key')} (<code className="text-amber-300">lshttpd -r</code>)
              </label>
              <div className="flex gap-2">
                <input
                  type="text"
                  required
                  value={newSerial}
                  onChange={(e) => setNewSerial(e.target.value)}
                  placeholder="XXXX-XXXX-XXXX-XXXX"
                  className="flex-1 px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
                <button
                  type="submit"
                  disabled={licenseBusy}
                  className="px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs whitespace-nowrap"
                >
                  {tx('Lisansı Uygula', 'Apply License')}
                </button>
              </div>
            </form>

            <div className="flex flex-wrap gap-2 pt-2 border-t border-[#1a253b]">
              <button
                onClick={verifyLicense}
                disabled={licenseBusy}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200"
              >
                <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" /> {tx('Lisansı Doğrula (-V)', 'Verify License (-V)')}
              </button>
              <button
                onClick={migrateLicense}
                disabled={licenseBusy}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-xs font-medium text-rose-300"
              >
                <MoveRight className="w-3.5 h-3.5" /> {tx('Lisansı Taşı (-m)', 'Migrate License (-m)')}
              </button>
            </div>

            {cliOutput && (
              <pre className="p-3.5 rounded-xl bg-[#070a12] border border-[#1a253b] text-emerald-200 font-mono text-[11px] max-h-40 overflow-auto whitespace-pre-wrap">
                {cliOutput}
              </pre>
            )}
          </div>

          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-white">{tx('Enterprise Servis & LSPHP', 'Enterprise Service & LSPHP')}</h3>
              <span
                className={`px-2.5 py-1 rounded-full text-xs font-semibold ${
                  status.active ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
                }`}
              >
                {status.active ? tx('Çalışıyor', 'Running') : tx('Durduruldu', 'Stopped')}
              </span>
            </div>

            <div className="flex flex-wrap gap-2">
              <button
                disabled={switching || controlling || status.web_engine !== 'litespeed' || !!status?.active}
                onClick={() => controlLS('start')}
                className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-500/15 text-emerald-300 text-xs font-semibold"
              >
                <Play className="w-3.5 h-3.5" /> {tx('Başlat', 'Start')}
              </button>
              <button
                disabled={switching || controlling || status.web_engine !== 'litespeed' || !status?.active}
                onClick={() => controlLS('reload')}
                className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-cyan-500/15 text-cyan-300 text-xs font-semibold"
              >
                <RefreshCw className="w-3.5 h-3.5" /> Graceful Reload
              </button>
              <button
                disabled={switching || controlling || status.web_engine !== 'litespeed' || !status?.active}
                onClick={() => controlLS('restart')}
                className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-amber-500/15 text-amber-300 text-xs font-semibold"
              >
                <RotateCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
              </button>
              <button
                disabled={switching || controlling || !status?.active}
                onClick={() => controlLS('stop')}
                className="disabled:opacity-40 disabled:cursor-not-allowed inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-rose-500/15 text-rose-300 text-xs font-semibold"
              >
                <Square className="w-3.5 h-3.5" /> {tx('Durdur', 'Stop')}
              </button>
            </div>

            <div className="space-y-2 pt-3 border-t border-[#1a253b]">
              <div className="text-xs font-medium text-slate-400">{tx('Kurulu LSPHP (LSAPI) Sürümleri', 'Installed LSPHP (LSAPI) Versions')}</div>
              <div className="flex flex-wrap gap-2">
                {(status.lsphp_versions || []).map((v) => (
                  <span
                    key={v}
                    className="px-2.5 py-1 rounded-lg bg-indigo-500/15 border border-indigo-500/30 text-indigo-300 text-xs font-mono font-semibold"
                  >
                    lsphp{v.replace('.', '')} (PHP {v})
                  </span>
                ))}
              </div>
            </div>

            <div className="pt-3 border-t border-[#1a253b] flex items-center justify-between flex-wrap gap-3">
              <div>
                <div className="text-xs font-semibold text-white">{tx('Enterprise WebAdmin Konsolu', 'Enterprise WebAdmin Console')}</div>
                <div className="text-[11px] text-slate-500">{tx('HTTP/3 QUIC (UDP 443) ve gelişmiş LSWS ayarları', 'HTTP/3 QUIC (UDP 443) and advanced LSWS settings')}</div>
              </div>
              <a
                href={`https://${webAdminHost}:${status.webadmin_port || 7080}`}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-amber-300 border border-[#24334d]"
              >
                WebAdmin (:{status.webadmin_port || 7080}) <ExternalLink className="w-3.5 h-3.5" />
              </a>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
