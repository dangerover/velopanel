import React, { useEffect, useState } from 'react'
import {
  Flame,
  Zap,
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
import type { LiteSpeedStatus } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function LiteSpeedView({ notify }: Props) {
  const [status, setStatus] = useState<LiteSpeedStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [switching, setSwitching] = useState(false)

  // Install form
  const [installSerial, setInstallSerial] = useState('')
  const [adminPass, setAdminPass] = useState('')
  const [installLSPHP, setInstallLSPHP] = useState(true)
  const [startingInstall, setStartingInstall] = useState(false)

  // License management
  const [newSerial, setNewSerial] = useState('')
  const [licenseBusy, setLicenseBusy] = useState(false)
  const [cliOutput, setCliOutput] = useState('')

  const load = async () => {
    try {
      const res = await api.litespeedStatus()
      setStatus(res.litespeed)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  // Auto-poll while installation is running
  useEffect(() => {
    if (!status?.install_running) return
    const id = setInterval(load, 3000)
    return () => clearInterval(id)
  }, [status?.install_running])

  const switchEngine = async (engine: 'nginx' | 'litespeed') => {
    if (status?.web_engine === engine) return
    const label = engine === 'litespeed' ? 'LiteSpeed Enterprise' : 'Nginx + PHP-FPM'
    if (
      !window.confirm(
        `Aktif web sunucusunu "${label}" olarak değiştirmek istiyor musunuz?\n\nTüm mevcut sitelerinizin yapılandırması otomatik senkronize edilecek ve 80/443 portları yeni motora devredilecektir.`,
      )
    ) {
      return
    }
    setSwitching(true)
    try {
      await api.switchWebEngine(engine)
      notify(`Web sunucusu motoru ${label} olarak değiştirildi!`)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSwitching(false)
    }
  }

  const startInstall = async (e: React.FormEvent) => {
    e.preventDefault()
    setStartingInstall(true)
    try {
      await api.installLiteSpeed({
        serial: installSerial.trim() || 'TRIAL',
        admin_password: adminPass,
        install_lsphp: installLSPHP,
      })
      notify('LiteSpeed Enterprise kurulumu arka planda başlatıldı!')
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setStartingInstall(false)
    }
  }

  const applyLicense = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newSerial.trim()) return
    setLicenseBusy(true)
    setCliOutput('')
    try {
      const res = await api.applyLiteSpeedLicense(newSerial.trim())
      setCliOutput(res.output || 'Lisans kaydedildi.')
      setNewSerial('')
      notify('LiteSpeed Enterprise lisans anahtarı güncellendi!')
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
      setCliOutput(res.output || 'Lisans doğrulandı.')
      notify('Lisans sunucusu ile doğrulama tamamlandı')
      await load()
    } catch (err: any) {
      setCliOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setLicenseBusy(false)
    }
  }

  const migrateLicense = async () => {
    if (
      !window.confirm(
        'LiteSpeed Enterprise lisansını başka sunucuya taşımak için serbest bırakmak (lshttpd -m) istiyor musunuz?',
      )
    ) {
      return
    }
    setLicenseBusy(true)
    try {
      const res = await api.migrateLiteSpeedLicense()
      setCliOutput(res.output || 'Lisans taşıma işlemi tamamlandı.')
      notify('Lisans taşıma komutu çalıştırıldı')
      await load()
    } catch (err: any) {
      setCliOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setLicenseBusy(false)
    }
  }

  const control = async (action: 'start' | 'stop' | 'restart' | 'reload') => {
    try {
      await api.controlLiteSpeed(action)
      notify(`LiteSpeed ${action} komutu uygulandı`)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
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
            <Flame className="w-5 h-5 text-amber-400" /> Web Sunucusu & LiteSpeed Enterprise
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            Nginx + PHP-FPM ile ücretli LiteSpeed Web Server Enterprise (LSWS + LSPHP + LSCache + HTTP/3) arasında tek tıkla geçiş yapın
          </p>
        </div>
        <button
          onClick={load}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200 border border-[#24334d]"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${status.install_running ? 'animate-spin' : ''}`} /> Durumu Yenile
        </button>
      </div>

      {/* Engine Comparison & Switcher */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Nginx Card */}
        <div
          className={`rounded-2xl p-5 border transition flex flex-col justify-between gap-4 ${
            status.web_engine === 'nginx'
              ? 'bg-emerald-500/10 border-emerald-500/50 shadow-lg shadow-emerald-500/10'
              : 'bg-[#0f1623] border-[#1e2b45]'
          }`}
        >
          <div>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2.5">
                <div className="w-10 h-10 rounded-xl bg-emerald-500/15 text-emerald-400 flex items-center justify-center">
                  <Zap className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-base font-bold text-white">Nginx + PHP-FPM</h3>
                  <div className="text-xs text-slate-400">Açık Kaynak • Ultra Hafif</div>
                </div>
              </div>
              {status.web_engine === 'nginx' && (
                <span className="px-2.5 py-1 rounded-full bg-emerald-500/20 text-emerald-300 text-xs font-semibold">
                  Aktif Motor
                </span>
              )}
            </div>
            <ul className="mt-4 space-y-1.5 text-xs text-slate-300">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400" /> PHP 7.4, 8.1, 8.2, 8.3, 8.4 FPM desteği
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400" /> Ücretsiz, lisans gerektirmez, minimum RAM
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400" /> Laravel, WordPress ve özel PHP için yüksek hız
              </li>
            </ul>
          </div>

          <button
            disabled={status.web_engine === 'nginx' || switching}
            onClick={() => switchEngine('nginx')}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition disabled:opacity-50 bg-[#161f30] hover:bg-emerald-500 hover:text-slate-950 text-slate-200 border border-[#24334d]"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {status.web_engine === 'nginx' ? 'Şu An Aktif' : switching ? 'Geçiş Yapılıyor...' : "Nginx'e Geç"}
          </button>
        </div>

        {/* LiteSpeed Enterprise Card */}
        <div
          className={`rounded-2xl p-5 border transition flex flex-col justify-between gap-4 ${
            status.web_engine === 'litespeed'
              ? 'bg-amber-500/10 border-amber-500/50 shadow-lg shadow-amber-500/10'
              : 'bg-[#0f1623] border-[#1e2b45]'
          }`}
        >
          <div>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2.5">
                <div className="w-10 h-10 rounded-xl bg-amber-500/15 text-amber-400 flex items-center justify-center">
                  <Flame className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-base font-bold text-white">LiteSpeed Enterprise (LSWS)</h3>
                  <div className="text-xs text-amber-300/90">Ücretli Enterprise / 15 Gün Trial</div>
                </div>
              </div>
              {status.web_engine === 'litespeed' ? (
                <span className="px-2.5 py-1 rounded-full bg-amber-500/20 text-amber-300 text-xs font-semibold">
                  Aktif Motor
                </span>
              ) : (
                <span className="px-2.5 py-1 rounded-full bg-slate-800 text-slate-400 text-xs font-medium">
                  {status.installed ? 'Kurulu (Hazır)' : 'Kurulu Değil'}
                </span>
              )}
            </div>
            <ul className="mt-4 space-y-1.5 text-xs text-slate-300">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400" /> %100 cPanel / Apache <code className="text-amber-300">.htaccess</code> uyumluluğu (yeniden başlatmasız)
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400" /> Yerleşik <b>LSCache</b> (WordPress/WooCommerce) + <b>HTTP/3 QUIC</b>
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="w-3.5 h-3.5 text-amber-400" /> Yüksek hızlı <b>LSAPI / LSPHP</b> (7.4–8.4) + Enterprise DDoS koruması
              </li>
            </ul>
          </div>

          <button
            disabled={!status.installed || status.web_engine === 'litespeed' || switching}
            onClick={() => switchEngine('litespeed')}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition disabled:opacity-45 bg-amber-500 hover:bg-amber-400 text-slate-950"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {status.web_engine === 'litespeed'
              ? 'Şu An Aktif'
              : !status.installed
                ? 'Önce Aşağıdan Kurulum Yapın'
                : switching
                  ? 'Geçiş Yapılıyor...'
                  : "LiteSpeed Enterprise'a Geç"}
          </button>
        </div>
      </div>

      {/* Installer Panel (when not installed OR install is running) */}
      {(!status.installed || status.install_running) && (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
          <div>
            <h3 className="text-base font-bold text-white flex items-center gap-2">
              <Download className="w-4 h-4 text-amber-400" /> LiteSpeed Web Server Enterprise Kurulumu
            </h3>
            <p className="text-xs text-slate-400 mt-1">
              Ücretli Enterprise lisans anahtarınızı girebilir veya test etmek için resmi 15 günlük ücretsiz Enterprise Trial (<code className="text-amber-300">TRIAL</code>) ile kurulum yapabilirsiniz. Kurulum sırasında mevcut Nginx siteleriniz etkilenmez.
            </p>
          </div>

          {!status.install_running && (
            <form onSubmit={startInstall} className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  LiteSpeed Enterprise Lisans Anahtarı (Serial Key)
                </label>
                <div className="flex gap-2">
                  <input
                    type="text"
                    value={installSerial}
                    onChange={(e) => setInstallSerial(e.target.value)}
                    placeholder="XXXX-XXXX-XXXX-XXXX veya TRIAL"
                    className="flex-1 px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                  <button
                    type="button"
                    onClick={() => setInstallSerial('TRIAL')}
                    className="px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/30 text-amber-300 text-xs font-semibold whitespace-nowrap"
                  >
                    15 Gün Trial
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  WebAdmin Konsol Şifresi (Port 7080, kullanıcı: admin)
                </label>
                <input
                  type="password"
                  required
                  minLength={6}
                  value={adminPass}
                  onChange={(e) => setAdminPass(e.target.value)}
                  placeholder="En az 6 karakter güçlü şifre"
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
                  Resmi LiteSpeed reposundan LSPHP 7.4, 8.1, 8.2, 8.3 ve 8.4 paketlerini otomatik kur
                </label>

                <button
                  type="submit"
                  disabled={startingInstall}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  <Flame className="w-4 h-4" />
                  {startingInstall ? 'Başlatılıyor...' : 'LiteSpeed Enterprise Kurulumunu Başlat'}
                </button>
              </div>
            </form>
          )}

          {(status.install_running || status.install_log) && (
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="inline-flex items-center gap-2 font-semibold text-amber-300">
                  <Terminal className="w-4 h-4" />
                  {status.install_running ? 'Kurulum devam ediyor (otomatik güncellenir)...' : 'Son Kurulum Çıktısı'}
                </span>
              </div>
              <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-72 overflow-auto whitespace-pre-wrap">
                {status.install_log || 'Kurulum başlatılıyor...'}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Installed Enterprise License & Service Control */}
      {status.installed && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
          {/* License Management */}
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-base font-bold text-white flex items-center gap-2">
                  <KeyRound className="w-4 h-4 text-amber-400" /> Enterprise Lisans Yönetimi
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
                <span className="text-slate-400">Aktif Seri Anahtarı</span>
                <span className="font-mono text-amber-300 font-semibold">{status.serial_masked}</span>
              </div>
            )}

            <form onSubmit={applyLicense} className="space-y-3">
              <label className="block text-xs font-medium text-slate-400">
                Yeni Ücretli Enterprise Lisans Anahtarı Uygula / Yükselt (<code className="text-amber-300">lshttpd -r</code>)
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
                  Lisansı Uygula
                </button>
              </div>
            </form>

            <div className="flex flex-wrap gap-2 pt-2 border-t border-[#1a253b]">
              <button
                onClick={verifyLicense}
                disabled={licenseBusy}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200"
              >
                <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" /> Lisansı Doğrula (-V)
              </button>
              <button
                onClick={migrateLicense}
                disabled={licenseBusy}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-xs font-medium text-rose-300"
              >
                <MoveRight className="w-3.5 h-3.5" /> Lisansı Taşı / Serbest Bırak (-m)
              </button>
            </div>

            {cliOutput && (
              <pre className="p-3.5 rounded-xl bg-[#070a12] border border-[#1a253b] text-emerald-200 font-mono text-[11px] max-h-40 overflow-auto whitespace-pre-wrap">
                {cliOutput}
              </pre>
            )}
          </div>

          {/* Service Control, LSPHP & WebAdmin */}
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-white">Servis & LSPHP Durumu</h3>
              <span
                className={`px-2.5 py-1 rounded-full text-xs font-semibold ${
                  status.active ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
                }`}
              >
                {status.active ? 'Çalışıyor' : 'Durduruldu'}
              </span>
            </div>

            <div className="flex flex-wrap gap-2">
              <button
                onClick={() => control('start')}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-semibold"
              >
                <Play className="w-3.5 h-3.5" /> Başlat
              </button>
              <button
                onClick={() => control('reload')}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 text-xs font-semibold"
              >
                <RefreshCw className="w-3.5 h-3.5" /> Graceful Reload
              </button>
              <button
                onClick={() => control('restart')}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-xs font-semibold"
              >
                <RotateCw className="w-3.5 h-3.5" /> Yeniden Başlat
              </button>
              <button
                onClick={() => control('stop')}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs font-semibold"
              >
                <Square className="w-3.5 h-3.5" /> Durdur
              </button>
            </div>

            <div className="space-y-2 pt-3 border-t border-[#1a253b]">
              <div className="text-xs font-medium text-slate-400">Kurulu LSPHP (LSAPI) Sürümleri</div>
              <div className="flex flex-wrap gap-2">
                {(status.lsphp_versions || []).length === 0 ? (
                  <span className="text-xs text-slate-500">Henüz LSPHP paketi tespit edilmedi</span>
                ) : (
                  status.lsphp_versions.map((v) => (
                    <span
                      key={v}
                      className="px-2.5 py-1 rounded-lg bg-indigo-500/15 border border-indigo-500/30 text-indigo-300 text-xs font-mono font-semibold"
                    >
                      lsphp{v.replace('.', '')} (PHP {v})
                    </span>
                  ))
                )}
              </div>
            </div>

            <div className="pt-3 border-t border-[#1a253b] flex items-center justify-between flex-wrap gap-3">
              <div>
                <div className="text-xs font-semibold text-white">LiteSpeed WebAdmin Konsolu</div>
                <div className="text-[11px] text-slate-500">HTTP/3 QUIC (UDP 443) ve gelişmiş LSWS ayarları</div>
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
