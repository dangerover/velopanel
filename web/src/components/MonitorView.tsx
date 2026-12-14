import React, { useEffect, useState } from 'react'
import {
  Activity,
  ArrowDownCircle,
  ArrowUpCircle,
  Cpu,
  MemoryStick,
  Network,
  Pause,
  Play,
  Layers,
  Terminal,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { LiveMonitorReport, TrafficPoint } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function formatSpeed(bps: number): string {
  if (!bps || bps < 1024) return `${Math.max(0, bps || 0).toFixed(0)} B/s`
  if (bps < 1024 * 1024) return `${(bps / 1024).toFixed(1)} KB/s`
  if (bps < 1024 * 1024 * 1024) return `${(bps / (1024 * 1024)).toFixed(2)} MB/s`
  return `${(bps / (1024 * 1024 * 1024)).toFixed(2)} GB/s`
}

export function formatBytes(b: number): string {
  if (!b || b < 1024) return `${Math.max(0, b || 0)} B`
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`
  if (b < 1024 * 1024 * 1024) return `${(b / (1024 * 1024)).toFixed(1)} MB`
  if (b < 1024 * 1024 * 1024 * 1024) return `${(b / (1024 * 1024 * 1024)).toFixed(2)} GB`
  return `${(b / (1024 * 1024 * 1024 * 1024)).toFixed(2)} TB`
}

function TrafficChart({ points }: { points: TrafficPoint[] }) {
  const { tx } = useI18n()
  const width = 760
  const height = 180
  const padX = 10
  const padY = 14

  const data = points.length >= 2 ? points : [
    { time: '--', rx_bytes_sec: 0, tx_bytes_sec: 0, cpu_percent: 0, mem_percent: 0 },
    ...(points.length === 1 ? points : [{ time: '--', rx_bytes_sec: 0, tx_bytes_sec: 0, cpu_percent: 0, mem_percent: 0 }]),
  ]

  const maxVal = Math.max(
    10240, // at least 10 KB/s scale
    ...data.map((p) => Math.max(p.rx_bytes_sec, p.tx_bytes_sec)),
  )

  const buildPath = (getter: (p: TrafficPoint) => number) => {
    const stepX = (width - padX * 2) / Math.max(1, data.length - 1)
    return data
      .map((p, i) => {
        const x = padX + i * stepX
        const y = height - padY - (getter(p) / maxVal) * (height - padY * 2)
        return `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`
      })
      .join(' ')
  }

  const buildArea = (getter: (p: TrafficPoint) => number) => {
    const line = buildPath(getter)
    const stepX = (width - padX * 2) / Math.max(1, data.length - 1)
    const lastX = padX + (data.length - 1) * stepX
    return `${line} L${lastX.toFixed(1)},${height - padY} L${padX},${height - padY} Z`
  }

  const rxLine = buildPath((p) => p.rx_bytes_sec)
  const rxArea = buildArea((p) => p.rx_bytes_sec)
  const txLine = buildPath((p) => p.tx_bytes_sec)
  const txArea = buildArea((p) => p.tx_bytes_sec)

  return (
    <div className="relative">
      <div className="flex items-center justify-between text-[11px] text-slate-500 mb-2 font-mono">
        <span>{tx('Tavan', 'Peak')}: {formatSpeed(maxVal)}</span>
        <div className="flex items-center gap-4">
          <span className="inline-flex items-center gap-1.5 text-emerald-300">
            <span className="w-2.5 h-2.5 rounded-full bg-emerald-400" /> {tx('İndirme (RX)', 'Download (RX)')}
          </span>
          <span className="inline-flex items-center gap-1.5 text-cyan-300">
            <span className="w-2.5 h-2.5 rounded-full bg-cyan-400" /> {tx('Yükleme (TX)', 'Upload (TX)')}
          </span>
        </div>
      </div>
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-44 overflow-visible">
        <defs>
          <linearGradient id="rxGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#10b981" stopOpacity="0.35" />
            <stop offset="100%" stopColor="#10b981" stopOpacity="0.02" />
          </linearGradient>
          <linearGradient id="txGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.30" />
            <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.02" />
          </linearGradient>
        </defs>
        {[0.25, 0.5, 0.75, 1].map((g) => {
          const y = height - padY - g * (height - padY * 2)
          return (
            <line
              key={g}
              x1={padX}
              x2={width - padX}
              y1={y}
              y2={y}
              className="vp-chart-grid"
              stroke="#1a253b"
              strokeDasharray="4 4"
            />
          )
        })}
        <path d={rxArea} fill="url(#rxGrad)" />
        <path d={txArea} fill="url(#txGrad)" />
        <path d={rxLine} fill="none" className="vp-chart-rx" stroke="#34d399" strokeWidth="2.2" strokeLinejoin="round" />
        <path d={txLine} fill="none" className="vp-chart-tx" stroke="#22d3ee" strokeWidth="2.2" strokeLinejoin="round" />
      </svg>
      <div className="flex items-center justify-between text-[10px] font-mono text-slate-500 mt-1">
        <span>{data[0]?.time}</span>
        <span>{data[Math.floor(data.length / 2)]?.time}</span>
        <span>{data[data.length - 1]?.time}</span>
      </div>
    </div>
  )
}

const CAT_BADGE: Record<string, string> = {
  web: 'bg-amber-500/15 text-amber-300 border-amber-500/30',
  php: 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30',
  db: 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30',
  panel: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
  system: 'bg-slate-800 text-slate-400 border-slate-700',
}

export function MonitorView({ notify }: Props) {
  const { tx } = useI18n()
  const [data, setData] = useState<LiveMonitorReport | null>(null)
  const [live, setLive] = useState(true)
  const [sortBy, setSortBy] = useState<'cpu' | 'mem'>('mem')

  const load = async () => {
    try {
      const res = await api.liveMonitor()
      setData(res.monitor)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [])

  useEffect(() => {
    if (!live) return
    const id = setInterval(load, 2000)
    return () => clearInterval(id)
  }, [live])

  if (!data) {
    return (
      <div className="grid grid-cols-1 md:grid-cols-4 gap-4 animate-pulse">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="h-28 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
        ))}
      </div>
    )
  }

  const sortedProcesses = [...(data.top_processes || [])].sort((a, b) =>
    sortBy === 'cpu' ? b.cpu_percent - a.cpu_percent || b.mem_mb - a.mem_mb : b.mem_mb - a.mem_mb,
  )

  const maxSwMem = Math.max(32, ...(data.software || []).map((s) => s.mem_mb))

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold text-white flex items-center gap-2">
            <Activity className="w-5 h-5 text-emerald-400" /> {tx('Canlı Kaynak & Ağ Trafiği İzleme', 'Live Resource & Network Traffic Monitor')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Anlık indirme/yükleme hızları, yazılım bazlı CPU/RAM tüketimi ve aktif işlemler (2 sn aralıkla güncellenir)', 'Real-time download/upload speeds, per-software CPU/RAM usage, and top processes (updates every 2s)')}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#0f1623] border border-[#1e2b45] text-xs font-mono text-slate-300">
            <span className={`w-2 h-2 rounded-full ${live ? 'bg-emerald-400 animate-pulse' : 'bg-slate-500'}`} />
            {data.timestamp}
          </span>
          <button
            onClick={() => setLive((v) => !v)}
            className={`inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-semibold border transition ${
              live
                ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/35 hover:bg-emerald-500/25'
                : 'bg-[#161f30] text-slate-300 border-[#24334d] hover:text-white'
            }`}
          >
            {live ? <Pause className="w-3.5 h-3.5" /> : <Play className="w-3.5 h-3.5" />}
            {live ? tx('Canlı (Duraklat)', 'Live (Pause)') : tx('Devam Et', 'Resume')}
          </button>
        </div>
      </div>

      {/* Live 4 KPI Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <div className="bg-[#0f1623] border border-emerald-500/30 rounded-2xl p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Anlık İndirme (Download)', 'Live Download (RX)')}</span>
            <ArrowDownCircle className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-emerald-300 mt-2">
            {formatSpeed(data.rx_bytes_sec)}
          </div>
          <div className="text-[11px] text-slate-500 mt-1 font-mono">
            {tx('Toplam', 'Total')}: {formatBytes(data.rx_total_bytes)}
          </div>
        </div>

        <div className="bg-[#0f1623] border border-cyan-500/30 rounded-2xl p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Anlık Yükleme (Upload)', 'Live Upload (TX)')}</span>
            <ArrowUpCircle className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-cyan-300 mt-2">
            {formatSpeed(data.tx_bytes_sec)}
          </div>
          <div className="text-[11px] text-slate-500 mt-1 font-mono">
            {tx('Toplam', 'Total')}: {formatBytes(data.tx_total_bytes)}
          </div>
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Canlı CPU Kullanımı', 'Live CPU Usage')}</span>
            <Cpu className="w-4 h-4 text-amber-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white mt-2">
            {data.cpu_percent.toFixed(1)}%
          </div>
          <div className="w-full h-1.5 bg-[#161f30] rounded-full overflow-hidden mt-2">
            <div
              className="h-full bg-amber-400 rounded-full transition-all duration-500"
              style={{ width: `${Math.min(100, Math.max(2, data.cpu_percent))}%` }}
            />
          </div>
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Canlı RAM Kullanımı', 'Live RAM Usage')}</span>
            <MemoryStick className="w-4 h-4 text-indigo-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white mt-2">
            {data.mem_percent.toFixed(1)}%
          </div>
          <div className="text-[11px] text-slate-500 mt-1 font-mono">
            {(data.mem_used_mb / 1024).toFixed(2)} / {(data.mem_total_mb / 1024).toFixed(1)} GB
          </div>
        </div>
      </div>

      {/* Live Network Chart + Interface Stats */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <div className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <h3 className="text-sm font-bold text-white mb-3 flex items-center gap-2">
            <Network className="w-4 h-4 text-emerald-400" /> {tx('Canlı Ağ Trafiği Grafiği (İndirme / Yükleme)', 'Live Network Traffic Graph (Download / Upload)')}
          </h3>
          <TrafficChart points={data.history || []} />
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-3">
          <h3 className="text-sm font-bold text-white">{tx('Ağ Arayüzleri', 'Network Interfaces')}</h3>
          {(data.interfaces || []).length === 0 ? (
            <div className="text-xs text-slate-500 py-6 text-center">{tx('Arayüz verisi bekleniyor...', 'Waiting for interface stats...')}</div>
          ) : (
            <div className="space-y-2.5">
              {data.interfaces.map((iface) => (
                <div key={iface.name} className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="font-mono text-xs font-bold text-white">{iface.name}</span>
                    <span className="text-[10px] px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300">
                      {tx('Aktif', 'Active')}
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-2 text-xs font-mono">
                    <div>
                      <div className="text-[10px] text-slate-500">{tx('İndirme (RX)', 'Download (RX)')}</div>
                      <div className="text-emerald-300 font-semibold">{formatSpeed(iface.rx_bytes_sec)}</div>
                      <div className="text-[10px] text-slate-500">{formatBytes(iface.rx_total)}</div>
                    </div>
                    <div>
                      <div className="text-[10px] text-slate-500">{tx('Yükleme (TX)', 'Upload (TX)')}</div>
                      <div className="text-cyan-300 font-semibold">{formatSpeed(iface.tx_bytes_sec)}</div>
                      <div className="text-[10px] text-slate-500">{formatBytes(iface.tx_total)}</div>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Per-Software Resource Usage */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
        <div>
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Layers className="w-4 h-4 text-amber-400" /> {tx('Yazılım Bazlı Kaynak Kullanımı', 'Per-Software Resource Usage')}
          </h3>
          <p className="text-xs text-slate-400 mt-0.5">
            {tx('LiteSpeed, OpenLiteSpeed, MariaDB, LSPHP, PHP-FPM, VeloPanel ve sistem servislerinin anlık RAM ve CPU tüketimi', 'Live RAM and CPU consumption across LiteSpeed, OpenLiteSpeed, MariaDB, LSPHP, PHP-FPM, VeloPanel, and system services')}
          </p>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-[#090d16] text-slate-400 border-b border-[#1a253b]">
              <tr>
                <th className="py-2.5 px-4">{tx('Yazılım / Servis', 'Software / Service')}</th>
                <th className="py-2.5 px-4">{tx('Kullanıcı', 'User')}</th>
                <th className="py-2.5 px-4">{tx('Worker / Süreç', 'Workers / Procs')}</th>
                <th className="py-2.5 px-4">CPU %</th>
                <th className="py-2.5 px-4">{tx('RAM Kullanımı', 'RAM Usage')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1a253b]">
              {(data.software || []).map((sw) => (
                <tr key={sw.key} className="hover:bg-[#131c2e]">
                  <td className="py-3 px-4">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-white">{sw.name}</span>
                      <span
                        className={`text-[10px] uppercase px-1.5 py-0.5 rounded border ${
                          CAT_BADGE[sw.category] || CAT_BADGE.system
                        }`}
                      >
                        {sw.category}
                      </span>
                    </div>
                  </td>
                  <td className="py-3 px-4 font-mono text-slate-400">{sw.user}</td>
                  <td className="py-3 px-4 font-mono text-slate-300">{sw.instances} {tx('süreç', 'procs')}</td>
                  <td className="py-3 px-4 font-mono">
                    <span className={sw.cpu_percent >= 20 ? 'text-amber-300 font-bold' : 'text-slate-200'}>
                      {sw.cpu_percent.toFixed(1)}%
                    </span>
                  </td>
                  <td className="py-3 px-4 min-w-[210px]">
                    <div className="flex items-center justify-between font-mono text-[11px] mb-1">
                      <span className="text-emerald-300 font-semibold">{sw.mem_mb.toFixed(1)} MB</span>
                      <span className="text-slate-500">{sw.mem_percent.toFixed(2)}%</span>
                    </div>
                    <div className="w-full h-1.5 bg-[#161f30] rounded-full overflow-hidden">
                      <div
                        className="h-full bg-gradient-to-r from-emerald-400 to-cyan-400 rounded-full transition-all duration-500"
                        style={{ width: `${Math.min(100, Math.max(3, (sw.mem_mb / maxSwMem) * 100))}%` }}
                      />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Top Processes Table */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
        <div className="flex items-center justify-between flex-wrap gap-2">
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Terminal className="w-4 h-4 text-cyan-400" /> {tx('En Çok Kaynak Harcayan İşlemler (PID)', 'Top Resource Processes (PID)')}
          </h3>
          <div className="flex items-center gap-1.5">
            <button
              onClick={() => setSortBy('mem')}
              className={`px-3 py-1 rounded-lg text-xs font-semibold ${
                sortBy === 'mem'
                  ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/40'
                  : 'bg-[#090d16] text-slate-400'
              }`}
            >
              {tx("RAM'e Göre", 'By RAM')}
            </button>
            <button
              onClick={() => setSortBy('cpu')}
              className={`px-3 py-1 rounded-lg text-xs font-semibold ${
                sortBy === 'cpu'
                  ? 'bg-amber-500/20 text-amber-300 border border-amber-500/40'
                  : 'bg-[#090d16] text-slate-400'
              }`}
            >
              {tx("CPU'ya Göre", 'By CPU')}
            </button>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-[#090d16] text-slate-400 border-b border-[#1a253b]">
              <tr>
                <th className="py-2.5 px-3">PID</th>
                <th className="py-2.5 px-3">{tx('Kullanıcı', 'User')}</th>
                <th className="py-2.5 px-3">{tx('Yazılım', 'Process')}</th>
                <th className="py-2.5 px-3">CPU %</th>
                <th className="py-2.5 px-3">RAM</th>
                <th className="py-2.5 px-3">{tx('Komut', 'Command')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1a253b]">
              {sortedProcesses.map((p) => (
                <tr key={p.pid} className="hover:bg-[#131c2e]">
                  <td className="py-2.5 px-3 font-mono text-slate-400">{p.pid}</td>
                  <td className="py-2.5 px-3 font-mono text-slate-300">{p.user}</td>
                  <td className="py-2.5 px-3 font-semibold text-white whitespace-nowrap">{p.name}</td>
                  <td className="py-2.5 px-3 font-mono text-amber-300">{p.cpu_percent.toFixed(1)}%</td>
                  <td className="py-2.5 px-3 font-mono text-emerald-300 whitespace-nowrap">
                    {p.mem_mb.toFixed(1)} MB
                  </td>
                  <td className="py-2.5 px-3 font-mono text-[11px] text-slate-500 max-w-md truncate">
                    {p.command}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
