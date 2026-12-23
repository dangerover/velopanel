import { serviceState, serviceTarget, type AdminTab, type Destination } from '../navigation'
import React, { useEffect, useState } from 'react'
import {
  Cpu,
  HardDrive,
  MemoryStick,
  Globe,
  ShieldCheck,
  Database,
  RefreshCw,
  Server,
  Settings,
  Clock,
  Activity as ActivityIcon,
  Plus,
  ArrowDownCircle,
  ArrowUpCircle,
  Info,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Activity, LiveMonitorReport, MetricsResponse } from '../types'
import { formatBytes, formatSpeed } from './MonitorView'

interface Props {
  onNavigate: (tab: AdminTab | Destination) => void
  notify: (msg: string, type?: 'ok' | 'err') => void
}

function formatUptime(sec: number, en: boolean) {
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (en) {
    if (d > 0) return `${d}d ${h}h ${m}m`
    if (h > 0) return `${h}h ${m}m`
    return `${m}m`
  }
  if (d > 0) return `${d}g ${h}s ${m}dk`
  if (h > 0) return `${h}s ${m}dk`
  return `${m}dk`
}

export function Dashboard({ onNavigate, notify }: Props) {
  const { lang, tx } = useI18n()
  const [data, setData] = useState<MetricsResponse | null>(null)
  const [monitor, setMonitor] = useState<LiveMonitorReport | null>(null)
  const [activities, setActivities] = useState<Activity[]>([])
  const [restarting, setRestarting] = useState<string | null>(null)

  const load = async () => {
    try {
      const [m, a, mon] = await Promise.allSettled([api.metrics(), api.activities(), api.liveMonitor()])
      if (a.status === 'fulfilled') setActivities(a.value.activities || [])
      if (mon.status === 'fulfilled') setMonitor(mon.value.monitor)
      if (m.status === 'rejected') throw m.reason
      setData(m.value)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
    const id = setInterval(load, 5000)
    return () => clearInterval(id)
  }, [])

  const restart = async (name: string) => {
    if (restarting || !window.confirm(tx(`${name} yeniden başlatılsın mı?`, `Restart ${name}?`))) return
    setRestarting(name)
    try {
      await api.restartService(name)
      notify(tx(`${name} yeniden başlatıldı`, `${name} restarted`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setRestarting(null)
    }
  }

  if (!data) {
    return (
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4 animate-pulse">
        {[1, 2, 3].map((i) => (
          <div key={i} className="h-32 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
        ))}
      </div>
    )
  }

  const { metrics: m, summary } = data

  const gauges = [
    {
      label: tx('CPU Yükü', 'CPU Load'),
      value: `${m.cpu_percent.toFixed(1)}%`,
      sub: `${m.cpu_cores} ${tx('Çekirdek', 'Cores')} • Load ${m.load_1.toFixed(2)}`,
      pct: m.cpu_percent,
      color: 'bg-cyan-400',
      icon: Cpu,
    },
    {
      label: tx('RAM Kullanımı', 'Memory Usage'),
      value: `${(m.mem_used_mb / 1024).toFixed(2)} / ${(m.mem_total_mb / 1024).toFixed(1)} GB`,
      sub: tx(`%${m.mem_percent.toFixed(1)} kullanımda`, `${m.mem_percent.toFixed(1)}% used`),
      pct: m.mem_percent,
      color: 'bg-emerald-400',
      icon: MemoryStick,
    },
    {
      label: tx('Disk Alanı', 'Disk Space'),
      value: `${m.disk_used_gb.toFixed(1)} / ${m.disk_total_gb.toFixed(1)} GB`,
      sub: tx(`%${m.disk_percent.toFixed(1)} dolu (/)`, `${m.disk_percent.toFixed(1)}% used (/)`),
      pct: m.disk_percent,
      color: 'bg-indigo-400',
      icon: HardDrive,
    },
  ]

  return (
    <div className="space-y-6">
      {/* Header Banner */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
        <div>
          <div className="flex items-center gap-2.5 flex-wrap">
            <h2 className="text-xl font-bold text-white">{m.hostname}</h2>
            <span className="text-xs font-mono px-2.5 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300 border border-emerald-500/30">
              {m.ip_address || '127.0.0.1'}
            </span>
            <button
              onClick={() => onNavigate('litespeed')}
              className={`text-xs font-semibold px-2.5 py-0.5 rounded-full border transition ${
                m.web_engine === 'litespeed'
                  ? 'bg-amber-500/15 text-amber-300 border-amber-500/35 hover:bg-amber-500/25'
                  : m.web_engine === 'openlitespeed'
                    ? 'bg-cyan-500/15 text-cyan-300 border-cyan-500/35 hover:bg-cyan-500/25'
                    : 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30 hover:bg-emerald-500/25'
              }`}
            >
              {m.web_engine === 'litespeed'
                ? 'LiteSpeed Enterprise'
                : m.web_engine === 'openlitespeed'
                  ? 'OpenLiteSpeed (Free)'
                  : 'Nginx + PHP-FPM'}
            </button>
          </div>
          <p className="text-xs text-slate-400 mt-1 flex items-center gap-3 flex-wrap">
            <span className="inline-flex items-center gap-1">
              <Server className="w-3.5 h-3.5" /> {m.os}
            </span>
            <span className="inline-flex items-center gap-1">
              <Clock className="w-3.5 h-3.5" /> Uptime: {formatUptime(m.uptime_seconds, lang === 'en')}
            </span>
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={load}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1d2940] text-xs font-medium text-slate-200 border border-[#24334d] transition"
          >
            <RefreshCw className="w-3.5 h-3.5" /> {tx('Yenile', 'Refresh')}
          </button>
          <button
            onClick={() => onNavigate('sites')}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-xs font-semibold text-slate-950 transition"
          >
            <Plus className="w-3.5 h-3.5" /> {tx('Yeni Site Ekle', 'Add New Site')}
          </button>
        </div>
      </div>

      {/* Quick Counters */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <button
          onClick={() => onNavigate('sites')}
          className="text-left bg-[#0f1623] hover:border-emerald-500/40 border border-[#1e2b45] rounded-2xl p-5 transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">{tx('Aktif Siteler', 'Active Sites')}</span>
            <Globe className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="text-3xl font-bold text-white mt-2">{summary.sites}</div>
          <div className="text-xs text-slate-500 mt-1">{tx('Nginx / OpenLiteSpeed / LiteSpeed sanal sunucular', 'Nginx / OpenLiteSpeed / LiteSpeed virtual hosts')}</div>
        </button>

        <button
          onClick={() => onNavigate('autossl')}
          className="text-left bg-[#0f1623] hover:border-cyan-500/40 border border-[#1e2b45] rounded-2xl p-5 transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">{tx('Aktif SSL Sertifikaları', 'Active SSL Certificates')}</span>
            <ShieldCheck className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="text-3xl font-bold text-white mt-2">{summary.ssl_sites}</div>
          <div className="text-xs text-slate-500 mt-1">{tx("Let's Encrypt otomatik HTTPS", "Let's Encrypt automated HTTPS")}</div>
        </button>

        <button
          onClick={() => onNavigate('databases')}
          className="text-left bg-[#0f1623] hover:border-indigo-500/40 border border-[#1e2b45] rounded-2xl p-5 transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">{tx('MariaDB Veritabanları', 'MariaDB Databases')}</span>
            <Database className="w-4 h-4 text-indigo-400" />
          </div>
          <div className="text-3xl font-bold text-white mt-2">{summary.databases}</div>
          <div className="text-xs text-slate-500 mt-1">{tx('Yüksek hızlı MySQL/MariaDB', 'High-speed MySQL/MariaDB')}</div>
        </button>
      </div>

      {/* Resource Gauges */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        {gauges.map((g) => {
          const Icon = g.icon
          return (
            <div key={g.label} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
              <div className="flex items-center justify-between mb-3">
                <span className="text-xs font-medium text-slate-400">{g.label}</span>
                <Icon className="w-4 h-4 text-slate-400" />
              </div>
              <div className="text-xl font-bold text-white">{g.value}</div>
              <div className="w-full h-2 bg-[#161f30] rounded-full overflow-hidden mt-3">
                <div
                  className={`h-full rounded-full transition-all duration-500 ${g.color}`}
                  style={{ width: `${Math.min(100, Math.max(2, g.pct))}%` }}
                />
              </div>
              <div className="text-xs text-slate-500 mt-2">{g.sub}</div>
            </div>
          )
        })}
      </div>

      {/* Server Information (CPU, RAM, Swap & System Hardware Specs) */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
        <div className="flex items-center justify-between flex-wrap gap-2">
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Info className="w-4 h-4 text-cyan-400" />
            {tx('Sunucu Bilgileri (İşlemci, RAM & Donanım)', 'Server Information (CPU, RAM & Hardware)')}
          </h3>
          <div className="flex items-center gap-2 text-[11px] font-mono text-slate-400">
            {m.arch && (
              <span className="px-2 py-0.5 rounded-md bg-[#090d16] border border-[#1a253b] text-slate-300">
                {m.arch}
              </span>
            )}
            {m.virtualization && (
              <span className="px-2 py-0.5 rounded-md bg-cyan-500/10 border border-cyan-500/25 text-cyan-300">
                {m.virtualization}
              </span>
            )}
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-4 text-xs">
          {/* Processor Specs */}
          <div className="p-4 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="font-semibold text-cyan-300 flex items-center gap-1.5">
                <Cpu className="w-4 h-4" /> {tx('İşlemci (CPU)', 'Processor (CPU)')}
              </span>
              <span className="font-mono text-[11px] text-slate-400">{m.cpu_cores} vCPU</span>
            </div>
            <div className="text-white font-semibold leading-snug break-words" title={m.cpu_model}>
              {m.cpu_model || `${m.cpu_cores}-Core ${m.arch || 'CPU'}`}
            </div>
            <div className="space-y-1.5 pt-2 border-t border-[#162035] text-[11px]">
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx('Çekirdek / Mimari', 'Cores / Arch')}</span>
                <span className="font-mono text-slate-200">
                  {m.cpu_cores} {tx('Çekirdek', 'Cores')} ({m.arch || 'x86_64'})
                </span>
              </div>
              {m.cpu_mhz ? (
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">{tx('Saat Hızı', 'Clock Speed')}</span>
                  <span className="font-mono text-slate-200">
                    {(m.cpu_mhz / 1000).toFixed(2)} GHz ({Math.round(m.cpu_mhz)} MHz)
                  </span>
                </div>
              ) : null}
              {m.cpu_cache && (
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">{tx('Önbellek (Cache)', 'CPU Cache')}</span>
                  <span className="font-mono text-slate-200">{m.cpu_cache}</span>
                </div>
              )}
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx('Yük Ortalaması', 'Load Average')}</span>
                <span className="font-mono text-emerald-300">
                  {m.load_1.toFixed(2)} / {m.load_5.toFixed(2)} / {m.load_15.toFixed(2)}
                </span>
              </div>
            </div>
          </div>

          {/* Memory & Swap Specs */}
          <div className="p-4 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="font-semibold text-emerald-300 flex items-center gap-1.5">
                <MemoryStick className="w-4 h-4" /> {tx('Bellek (RAM & Swap)', 'Memory (RAM & Swap)')}
              </span>
              <span className="font-mono text-[11px] text-slate-400">
                {(m.mem_total_mb / 1024).toFixed(2)} GB
              </span>
            </div>
            <div className="space-y-1.5 text-[11px]">
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx('Toplam RAM', 'Total RAM')}</span>
                <span className="font-mono text-white font-semibold">
                  {(m.mem_total_mb / 1024).toFixed(2)} GB ({m.mem_total_mb} MB)
                </span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx('Kullanılan / Boş', 'Used / Available')}</span>
                <span className="font-mono text-slate-200">
                  {(m.mem_used_mb / 1024).toFixed(2)} GB / {((m.mem_avail_mb ?? Math.max(0, m.mem_total_mb - m.mem_used_mb)) / 1024).toFixed(2)} GB
                </span>
              </div>
              {m.mem_cached_mb !== undefined && m.mem_cached_mb > 0 && (
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">{tx('Tampon / Önbellek', 'Buffers / Cached')}</span>
                  <span className="font-mono text-cyan-300">{(m.mem_cached_mb / 1024).toFixed(2)} GB</span>
                </div>
              )}
              <div className="pt-2 mt-1 border-t border-[#162035] space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">{tx('Swap Bellek', 'Swap Memory')}</span>
                  <span className="font-mono text-slate-200">
                    {m.swap_total_mb && m.swap_total_mb > 0
                      ? `${m.swap_used_mb ?? 0} MB / ${(m.swap_total_mb / 1024).toFixed(2)} GB (${(m.swap_percent ?? 0).toFixed(1)}%)`
                      : tx('Tanımlı Değil', 'Not Configured')}
                  </span>
                </div>
                {m.swap_total_mb && m.swap_total_mb > 0 ? (
                  <div className="w-full h-1.5 bg-[#161f30] rounded-full overflow-hidden">
                    <div
                      className="h-full bg-indigo-400 rounded-full"
                      style={{ width: `${Math.min(100, Math.max(2, m.swap_percent ?? 0))}%` }}
                    />
                  </div>
                ) : null}
              </div>
            </div>
          </div>

          {/* System, OS & Storage Specs */}
          <div className="p-4 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="font-semibold text-indigo-300 flex items-center gap-1.5">
                <Server className="w-4 h-4" /> {tx('Sistem & Depolama', 'System & Storage')}
              </span>
              {m.disk_fs && (
                <span className="font-mono text-[11px] text-slate-400 uppercase">{m.disk_fs}</span>
              )}
            </div>
            <div className="space-y-1.5 text-[11px]">
              <div className="flex items-center justify-between gap-2">
                <span className="text-slate-500 shrink-0">{tx('İşletim Sistemi', 'OS')}</span>
                <span className="text-white font-medium truncate" title={m.os}>{m.os}</span>
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-slate-500 shrink-0">{tx('Çekirdek (Kernel)', 'Kernel')}</span>
                <span className="font-mono text-slate-200 truncate" title={m.kernel}>{m.kernel}</span>
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-slate-500 shrink-0">IPv4</span>
                <span className="font-mono text-emerald-300">{m.ip_address || '127.0.0.1'}</span>
              </div>
              {m.ipv6_address && (
                <div className="flex items-center justify-between gap-2">
                  <span className="text-slate-500 shrink-0">IPv6</span>
                  <span className="font-mono text-slate-300 truncate" title={m.ipv6_address}>{m.ipv6_address}</span>
                </div>
              )}
              <div className="flex items-center justify-between gap-2">
                <span className="text-slate-500 shrink-0">{tx('Disk (Boş / Toplam)', 'Disk (Free / Total)')}</span>
                <span className="font-mono text-slate-200">
                  {(m.disk_free_gb ?? Math.max(0, m.disk_total_gb - m.disk_used_gb)).toFixed(1)} GB / {m.disk_total_gb.toFixed(1)} GB
                </span>
              </div>
              {m.timezone && (
                <div className="flex items-center justify-between gap-2">
                  <span className="text-slate-500 shrink-0">{tx('Saat Dilimi', 'Timezone')}</span>
                  <span className="font-mono text-slate-300">{m.timezone}</span>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Live Network Summary Strip */}
      {monitor && (
        <div
          onClick={() => onNavigate('monitor')}
          className="cursor-pointer bg-[#0f1623] hover:border-emerald-500/40 border border-[#1e2b45] rounded-2xl p-4 flex flex-wrap items-center justify-between gap-4 transition"
        >
          <div className="flex items-center gap-6 flex-wrap">
            <div className="flex items-center gap-2.5">
              <ArrowDownCircle className="w-5 h-5 text-emerald-400" />
              <div>
                <div className="text-[11px] text-slate-400">{tx('Anlık İndirme (RX)', 'Live Download (RX)')}</div>
                <div className="text-sm font-bold font-mono text-emerald-300">
                  {formatSpeed(monitor.rx_bytes_sec)}{' '}
                  <span className="text-[11px] font-normal text-slate-500">
                    ({formatBytes(monitor.rx_total_bytes)})
                  </span>
                </div>
              </div>
            </div>
            <div className="flex items-center gap-2.5">
              <ArrowUpCircle className="w-5 h-5 text-cyan-400" />
              <div>
                <div className="text-[11px] text-slate-400">{tx('Anlık Yükleme (TX)', 'Live Upload (TX)')}</div>
                <div className="text-sm font-bold font-mono text-cyan-300">
                  {formatSpeed(monitor.tx_bytes_sec)}{' '}
                  <span className="text-[11px] font-normal text-slate-500">
                    ({formatBytes(monitor.tx_total_bytes)})
                  </span>
                </div>
              </div>
            </div>
          </div>
          <span className="text-xs font-semibold text-emerald-400">
            {tx('Yazılım Kaynakları & Canlı Grafik →', 'Software Resources & Live Graph →')}
          </span>
        </div>
      )}

      {/* Services + Recent Activity */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <h3 className="text-sm font-semibold text-white mb-4 flex items-center gap-2">
            <Server className="w-4 h-4 text-emerald-400" /> {tx('Sunucu Servisleri', 'Server Services')}
          </h3>
          <div className="space-y-2.5">
            {(m.services || []).map((svc) => {
              const target = serviceTarget(svc.name)
              const standby = svc.unselected && svc.status === 'inactive'
              const stopped = svc.status === 'inactive' || svc.status === 'failed'
              const label = standby ? tx('Seçili değil', 'Not selected') : serviceState(svc.status, tx)
              const manage = tx(`${svc.label} ayarları`, `Manage ${svc.label}`)
              const restartLabel = tx(`${svc.name} yeniden başlat`, `Restart ${svc.name}`)
              return (
              <div
                key={svc.name}
                className="flex flex-wrap gap-2 items-center justify-between px-3.5 py-2.5 rounded-xl bg-[#090d16] border border-[#1a253b]"
              >
                <div className="flex items-center gap-3">
                  <span
                    className={`w-2.5 h-2.5 rounded-full ${
                      standby ? 'bg-slate-500' : svc.active ? 'bg-emerald-400' : stopped ? 'bg-rose-500' : 'bg-amber-400'
                    }`}
                  />
                  <div>
                    <div className="text-sm font-medium text-slate-100">{svc.label}</div>
                    <div className="text-[11px] text-slate-500 font-mono">{svc.name}</div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <span
                    className={`text-[11px] px-2 py-0.5 rounded-full font-medium ${
                      standby ? 'bg-slate-800 text-slate-400'
                        : svc.active ? 'bg-emerald-500/15 text-emerald-300'
                        : stopped ? 'bg-rose-500/15 text-rose-300' : 'bg-amber-500/15 text-amber-300'
                    }`}
                  >
                    {label}
                  </span>
                  {target && (
                    <button onClick={() => onNavigate(target)} aria-label={manage} title={manage}
                      className="p-2 rounded-lg bg-[#161f30] hover:text-emerald-300 text-slate-300">
                      <Settings className="w-4 h-4" />
                    </button>
                  )}
                  {!svc.unselected && (svc.active || stopped) && <button
                    onClick={() => restart(svc.name)}
                    disabled={!!restarting}
                    aria-label={restartLabel}
                    title={restartLabel}
                    className="p-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 transition disabled:opacity-50"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${restarting === svc.name ? 'animate-spin' : ''}`} />
                  </button>}
                </div>
              </div>
              )
            })}
          </div>
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <h3 className="text-sm font-semibold text-white mb-4 flex items-center gap-2">
            <ActivityIcon className="w-4 h-4 text-cyan-400" /> {tx('Son İşlemler', 'Recent Activity')}
          </h3>
          {activities.length === 0 ? (
            <div className="text-sm text-slate-500 py-8 text-center">{tx('Henüz işlem kaydı yok.', 'No activity logs yet.')}</div>
          ) : (
            <div className="space-y-2 max-h-[340px] overflow-y-auto pr-1">
              {activities.map((a) => (
                <div
                  key={a.id}
                  className="flex items-start justify-between gap-3 px-3 py-2.5 rounded-xl bg-[#090d16] border border-[#1a253b] text-xs"
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span
                        className={`w-1.5 h-1.5 rounded-full ${
                          a.status === 'ok' ? 'bg-emerald-400' : 'bg-rose-400'
                        }`}
                      />
                      <span className="font-semibold text-slate-200">{a.target}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-slate-800 text-slate-400 font-mono">
                        {a.action}
                      </span>
                    </div>
                    <div className="text-slate-400 mt-1">{a.detail}</div>
                  </div>
                  <span className="text-[10px] text-slate-500 whitespace-nowrap">
                    {new Date(a.created_at).toLocaleTimeString('tr-TR', {
                      hour: '2-digit',
                      minute: '2-digit',
                    })}
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
