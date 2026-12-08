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
  Clock,
  Activity as ActivityIcon,
  Plus,
  ArrowDownCircle,
  ArrowUpCircle,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Activity, LiveMonitorReport, MetricsResponse } from '../types'
import { formatBytes, formatSpeed } from './MonitorView'

interface Props {
  onNavigate: (tab: string) => void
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
      const [m, a, mon] = await Promise.all([api.metrics(), api.activities(), api.liveMonitor()])
      setData(m)
      setActivities(a.activities || [])
      setMonitor(mon.monitor)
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
          onClick={() => onNavigate('sites')}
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
            {(m.services || []).map((svc) => (
              <div
                key={svc.name}
                className="flex items-center justify-between px-3.5 py-2.5 rounded-xl bg-[#090d16] border border-[#1a253b]"
              >
                <div className="flex items-center gap-3">
                  <span
                    className={`w-2.5 h-2.5 rounded-full ${
                      svc.active ? 'bg-emerald-400 shadow-[0_0_8px_#34d399]' : 'bg-rose-500'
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
                      svc.active
                        ? 'bg-emerald-500/15 text-emerald-300'
                        : 'bg-rose-500/15 text-rose-300'
                    }`}
                  >
                    {svc.active ? tx('Çalışıyor', 'Running') : svc.status}
                  </span>
                  <button
                    onClick={() => restart(svc.name)}
                    disabled={restarting === svc.name}
                    title={tx('Yeniden Başlat', 'Restart')}
                    className="p-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 transition disabled:opacity-50"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${restarting === svc.name ? 'animate-spin' : ''}`} />
                  </button>
                </div>
              </div>
            ))}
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
