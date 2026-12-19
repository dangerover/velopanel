import React, { useEffect, useState } from 'react'
import {
  ArrowUpCircle,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  Code2,
  Cpu,
  Database,
  Flame,
  HardDrive,
  Power,
  Server,
  Table2,
  Terminal,
  Download,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { ComponentUpdate, UpdatesReport } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
  onCountChange?: (count: number) => void
}

const ICONS: Record<string, React.ComponentType<{ className?: string }>> = {
  linux: HardDrive,
  kernel: Cpu,
  php: Code2,
  mariadb: Database,
  phpmyadmin: Table2,
  litespeed: Flame,
  nginx: Server,
}

export function UpdatesView({ notify, onCountChange }: Props) {
  const { tx } = useI18n()
  const [report, setReport] = useState<UpdatesReport | null>(null)
  const [checking, setChecking] = useState(false)
  const [startingTarget, setStartingTarget] = useState<string | null>(null)
  const [rebooting, setRebooting] = useState(false)
  const [shuttingDown, setShuttingDown] = useState(false)

  const load = async () => {
    try {
      const res = await api.updatesStatus()
      setReport(res.updates)
      onCountChange?.(res.updates.total_available)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [])

  // Auto-poll while an update is running
  useEffect(() => {
    if (!report?.updating) return
    const id = setInterval(load, 2500)
    return () => clearInterval(id)
  }, [report?.updating])

  const checkNow = async () => {
    setChecking(true)
    try {
      const res = await api.checkUpdates()
      setReport(res.updates)
      onCountChange?.(res.updates.total_available)
      notify(
        res.updates.total_available > 0
          ? tx(`${res.updates.total_available} bileşen için güncelleme bulundu!`, `Updates available for ${res.updates.total_available} component(s)!`)
          : tx('Tüm bileşenler güncel!', 'All components are up to date!'),
      )
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setChecking(false)
    }
  }

  const apply = async (target: string, label: string) => {
    const extraWarn =
      target === 'kernel' || target === 'all'
        ? tx(
            '\n\nNot: Yeni Linux çekirdeği (Kernel) kurulduktan sonra devreye girmesi için sunucuyu yeniden başlatmanız gerekebilir.',
            '\n\nNote: After installing a new Linux kernel, a server reboot may be required to activate it.',
          )
        : ''
    if (
      !window.confirm(
        tx(
          `"${label}" güncellemesi başlatılsın mı?\n\nYapılandırma dosyalarınız ve veritabanlarınız korunur; ilgili servisler güncelleme sonunda otomatik yenilenir.${extraWarn}`,
          `Start updating "${label}"?\n\nYour configuration files and databases are preserved; related services will automatically reload upon completion.${extraWarn}`,
        ),
      )
    ) {
      return
    }
    setStartingTarget(target)
    try {
      await api.applyUpdate(target)
      notify(tx(`${label} güncellemesi başlatıldı`, `Started updating ${label}`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setStartingTarget(null)
    }
  }

  const rebootServer = async () => {
    if (
      !window.confirm(
        tx(
          'Sunucu şimdi yeniden başlatılsın mı?\n\nTüm web siteleri ve panel yaklaşık 30-60 saniye boyunca geçici olarak erişilemez olacak, ardından yeni Kernel ile tekrar açılacaktır.',
          'Reboot the server now?\n\nAll websites and the panel will be briefly unavailable for ~30-60 seconds while the server boots into the new kernel.',
        ),
      )
    ) {
      return
    }
    setRebooting(true)
    try {
      const res = await api.systemPower('reboot')
      notify(res.message || tx('Sunucu yeniden başlatılıyor...', 'Server reboot initiated...'))
    } catch (e: any) {
      notify(e.message, 'err')
      setRebooting(false)
    }
  }

  const shutdownServer = async () => {
    if (
      !window.confirm(
        tx(
          'DİKKAT: Sunucu tamamen KAPATILSIN mı?\n\nSunucu kapandığında panel ve SSH erişimi kesilir; tekrar açmak için VPS / sunucu sağlayıcı panelinizi kullanmanız gerekir.',
          'WARNING: Power off (SHUTDOWN) the server now?\n\nPanel and SSH access will stop until you power the server back on from your VPS provider console.',
        ),
      )
    ) {
      return
    }
    setShuttingDown(true)
    try {
      const res = await api.systemPower('shutdown')
      notify(res.message || tx('Sunucu kapatılıyor...', 'Server shutdown initiated...'))
    } catch (e: any) {
      notify(e.message, 'err')
      setShuttingDown(false)
    }
  }

  if (!report) {
    return (
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4 animate-pulse">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="h-36 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
        ))}
      </div>
    )
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
        <div>
          <h2 className="text-xl font-bold text-white flex items-center gap-2">
            <ArrowUpCircle className="w-5 h-5 text-emerald-400" /> {tx('Sistem, Kernel & Paket Güncellemeleri', 'System, Kernel & Stack Updates')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx(
              'Linux OS, Linux Kernel, Multi-PHP (7.4–8.6), LSPHP, MariaDB, phpMyAdmin, LiteSpeed ve Nginx güncellemelerini tek tıkla yönetin.',
              'Track and upgrade Linux OS, Linux Kernel, Multi-PHP (7.4–8.6), LSPHP, MariaDB, phpMyAdmin, LiteSpeed, and Nginx with one click.',
            )}
          </p>
          <div className="flex flex-wrap items-center gap-2 mt-2 text-[11px] font-mono">
            <span className="text-slate-500">
              {tx('Son denetim', 'Last checked')}: {report.checked_at}
            </span>
            {report.os_pretty_name && (
              <span className="px-2 py-0.5 rounded-md bg-[#161f30] border border-[#24334d] text-slate-300">
                {report.os_pretty_name}
              </span>
            )}
            {report.running_kernel && (
              <span className="px-2 py-0.5 rounded-md bg-cyan-500/10 border border-cyan-500/30 text-cyan-300">
                Kernel {report.running_kernel}
              </span>
            )}
          </div>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <button
            onClick={checkNow}
            disabled={checking || report.updating}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] disabled:opacity-50 text-xs font-semibold text-slate-200 border border-[#24334d] transition"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${checking ? 'animate-spin' : ''}`} />
            {checking ? tx('Denetleniyor...', 'Checking...') : tx('Güncellemeleri Denetle', 'Check Updates')}
          </button>

          {report.total_available > 0 && (
            <button
              onClick={() => apply('all', tx('Tüm Sistem ve Bileşenler', 'All System & Stack Components'))}
              disabled={report.updating || startingTarget !== null}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs transition"
            >
              <Download className="w-3.5 h-3.5" /> {tx('Tümünü Güncelle', 'Update All')} ({report.total_available})
            </button>
          )}

          <button
            onClick={rebootServer}
            disabled={rebooting || shuttingDown || report.updating}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 disabled:opacity-50 text-xs font-semibold text-amber-300 border border-amber-500/35 transition"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${rebooting ? 'animate-spin' : ''}`} />
            {rebooting ? tx('Yeniden Başlatılıyor...', 'Rebooting...') : tx('Yeniden Başlat', 'Reboot')}
          </button>

          <button
            onClick={shutdownServer}
            disabled={rebooting || shuttingDown || report.updating}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 disabled:opacity-50 text-xs font-semibold text-rose-300 border border-rose-500/35 transition"
          >
            <Power className="w-3.5 h-3.5" />
            {shuttingDown ? tx('Kapatılıyor...', 'Shutting down...') : tx('Kapat', 'Shutdown')}
          </button>
        </div>
      </div>

      {/* Reboot Required Banner */}
      {report.reboot_required && (
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-rose-500/10 border border-rose-500/40 rounded-2xl p-4">
          <div className="flex items-start gap-3">
            <div className="w-10 h-10 rounded-xl bg-rose-500/20 text-rose-300 flex items-center justify-center shrink-0">
              <Power className="w-5 h-5" />
            </div>
            <div>
              <h3 className="text-sm font-bold text-rose-200">
                {tx('Yeniden Başlatma Gerekli (Yeni Kernel / Sistem Güncellemesi)', 'Reboot Required (New Kernel / System Libraries Installed)')}
              </h3>
              <p className="text-xs text-rose-200/80 mt-0.5">
                {tx(
                  'Yeni Linux çekirdeğinin veya güncellenen çekirdek kütüphanelerinin devreye girmesi için sunucunun yeniden başlatılması gerekiyor.',
                  'A new Linux kernel or core system library was installed and requires a server reboot to take effect.',
                )}
              </p>
              {report.reboot_packages && report.reboot_packages.length > 0 && (
                <div className="flex flex-wrap gap-1.5 mt-2">
                  {report.reboot_packages.map((p) => (
                    <span
                      key={p}
                      className="px-2 py-0.5 rounded-md bg-rose-950/60 border border-rose-500/30 font-mono text-[10px] text-rose-200"
                    >
                      {p}
                    </span>
                  ))}
                </div>
              )}
            </div>
          </div>

          <button
            onClick={rebootServer}
            disabled={rebooting || report.updating}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-rose-500 hover:bg-rose-400 disabled:opacity-50 text-white font-semibold text-xs shrink-0 transition"
          >
            <Power className="w-3.5 h-3.5" />
            {rebooting ? tx('Yeniden Başlatılıyor...', 'Rebooting...') : tx('Sunucuyu Yeniden Başlat', 'Reboot Server Now')}
          </button>
        </div>
      )}

      {/* Live Update Log */}
      {(report.updating || report.update_log) && (
        <div className="bg-[#0f1623] border border-amber-500/35 rounded-2xl p-5 space-y-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-amber-300">
              <Terminal className="w-4 h-4" />
              {report.updating
                ? tx(`Güncelleme uygulanıyor (${report.updating_target})...`, `Applying update (${report.updating_target})...`)
                : tx('Son Güncelleme İşlem Kaydı', 'Last Update Log')}
            </span>
            {report.updating && <RefreshCw className="w-3.5 h-3.5 text-amber-400 animate-spin" />}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-64 overflow-auto whitespace-pre-wrap">
            {report.update_log || tx('Başlatılıyor...', 'Starting...')}
          </pre>
        </div>
      )}

      {/* Component Cards */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {report.components.map((comp: ComponentUpdate) => {
          const Icon = ICONS[comp.id] || Server
          const canForce = comp.installed && (comp.id === 'litespeed' || comp.id === 'phpmyadmin')
          return (
            <div
              key={comp.id}
              className={`rounded-2xl p-5 border flex flex-col justify-between gap-4 transition ${
                comp.update_available
                  ? 'bg-amber-500/5 border-amber-500/40'
                  : 'bg-[#0f1623] border-[#1e2b45]'
              }`}
            >
              <div className="space-y-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <div
                      className={`w-10 h-10 rounded-xl flex items-center justify-center ${
                        comp.update_available
                          ? 'bg-amber-500/15 text-amber-400'
                          : 'bg-[#161f30] text-emerald-400'
                      }`}
                    >
                      <Icon className="w-5 h-5" />
                    </div>
                    <div>
                      <h3 className="text-sm font-bold text-white">{comp.name}</h3>
                      <p className="text-[11px] text-slate-400 mt-0.5">{comp.detail}</p>
                    </div>
                  </div>

                  {!comp.installed ? (
                    <span className="px-2.5 py-1 rounded-full bg-slate-800 text-slate-400 text-[11px] font-medium shrink-0">
                      {tx('Kurulu Değil', 'Not Installed')}
                    </span>
                  ) : comp.update_available ? (
                    <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-amber-500/20 text-amber-300 text-[11px] font-semibold shrink-0">
                      <AlertTriangle className="w-3 h-3" /> {tx('Güncelleme Var', 'Update Available')}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-emerald-500/15 text-emerald-300 text-[11px] font-semibold shrink-0">
                      <CheckCircle2 className="w-3 h-3" /> {tx('Güncel', 'Up to Date')}
                    </span>
                  )}
                </div>

                {comp.installed && (
                  <div className="grid grid-cols-2 gap-2.5 text-xs">
                    <div className="p-2.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
                      <div className="text-[10px] text-slate-500 uppercase">{tx('Mevcut Sürüm', 'Installed Version')}</div>
                      <div className="font-mono text-slate-200 mt-0.5 break-words">{comp.current_version || '—'}</div>
                    </div>
                    <div className="p-2.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
                      <div className="text-[10px] text-slate-500 uppercase">{tx('En Güncel', 'Latest Version')}</div>
                      <div
                        className={`font-mono mt-0.5 break-words ${
                          comp.update_available ? 'text-amber-300 font-semibold' : 'text-emerald-300'
                        }`}
                      >
                        {comp.latest_version || '—'}
                      </div>
                    </div>
                  </div>
                )}

                {comp.packages && comp.packages.length > 0 && (
                  <div className="p-2.5 rounded-xl bg-[#090d16] border border-[#1a253b] max-h-28 overflow-y-auto space-y-1">
                    {comp.packages.map((p) => (
                      <div key={p} className="text-[11px] font-mono text-amber-200/90">
                        {p}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {comp.installed && (comp.update_available || canForce) && (
                <div className="flex justify-end pt-2 border-t border-[#1a253b]">
                  <button
                    onClick={() => apply(comp.id, comp.name)}
                    disabled={report.updating || startingTarget !== null}
                    className={`inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-semibold transition disabled:opacity-50 ${
                      comp.update_available
                        ? 'bg-amber-500 hover:bg-amber-400 text-slate-950'
                        : 'bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 border border-[#24334d]'
                    }`}
                  >
                    <Download className="w-3.5 h-3.5" />
                    {comp.update_available
                      ? tx('Şimdi Güncelle', 'Update Now')
                      : comp.id === 'litespeed'
                        ? tx('LiteSpeed Sürümünü Yenile (lsup.sh)', 'Refresh LiteSpeed Release (lsup.sh)')
                        : tx('En Son Sürümü Yeniden Kur', 'Reinstall Latest Release')}
                  </button>
                </div>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
