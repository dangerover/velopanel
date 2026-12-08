import React, { useEffect, useState } from 'react'
import {
  ArrowUpCircle,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  Code2,
  Database,
  Flame,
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
    if (
      !window.confirm(
        tx(
          `"${label}" güncellemesi başlatılsın mı?\n\nYapılandırma dosyalarınız ve veritabanlarınız korunur; ilgili servis güncelleme sonunda otomatik yenilenir.`,
          `Start updating "${label}"?\n\nYour configuration files and databases are preserved; related services will automatically reload upon completion.`,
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
            <ArrowUpCircle className="w-5 h-5 text-emerald-400" /> {tx('Sistem & Paket Güncellemeleri', 'System & Stack Updates')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Multi-PHP, LSPHP, MariaDB, phpMyAdmin, OpenLiteSpeed, LiteSpeed Enterprise ve Nginx sürümlerini takip edin ve tek tıkla güncelleyin.', 'Track and upgrade Multi-PHP, LSPHP, MariaDB, phpMyAdmin, OpenLiteSpeed, LiteSpeed Enterprise, and Nginx with one click.')}
          </p>
          <div className="text-[11px] text-slate-500 mt-1.5 font-mono">
            {tx('Son denetim', 'Last checked')}: {report.checked_at}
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
              onClick={() => apply('all', tx('Tüm Bileşenler', 'All Components'))}
              disabled={report.updating || startingTarget !== null}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs transition"
            >
              <Download className="w-3.5 h-3.5" /> {tx('Tümünü Güncelle', 'Update All')} ({report.total_available})
            </button>
          )}
        </div>
      </div>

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
