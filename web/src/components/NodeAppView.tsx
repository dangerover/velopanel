import React, { useEffect, useState } from 'react'
import {
  Play,
  Square,
  RotateCw,
  Terminal,
  Package,
  Hammer,
  Save,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  Cpu,
  Network,
  KeyRound,
  FolderCode,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { NodeAppStatus, NodeConfig, Site } from '../types'

interface Props {
  site: Site
  onSiteUpdated?: (site: Site) => void
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function NodeAppView({ site, onSiteUpdated, notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<NodeAppStatus | null>(null)
  const [port, setPort] = useState<number>(site.node?.port || 3000)
  const [startCmd, setStartCmd] = useState<string>(site.node?.start_command || 'node server.js')
  const [appDir, setAppDir] = useState<string>(site.node?.app_dir || '')
  const [envVars, setEnvVars] = useState<string>(site.node?.env_vars || '')
  const [autoStart, setAutoStart] = useState<boolean>(site.node?.auto_start ?? true)
  const [logs, setLogs] = useState<string>('')
  const [npmOutput, setNpmOutput] = useState<string>('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [busyAction, setBusyAction] = useState<string>('')
  const [npmBusy, setNpmBusy] = useState<string>('')

  const loadAll = async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const [stRes, logRes] = await Promise.all([
        api.getNodeStatus(site.id),
        api.getNodeLogs(site.id, 150),
      ])
      setStatus(stRes.status)
      if (stRes.config && !silent) {
        setPort(stRes.config.port || 3000)
        setStartCmd(stRes.config.start_command || 'node server.js')
        setAppDir(stRes.config.app_dir || '')
        setEnvVars(stRes.config.env_vars || '')
        setAutoStart(stRes.config.auto_start ?? true)
      }
      setLogs(logRes.logs || '')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadAll()
  }, [site.id])

  const saveConfig = async (e: React.FormEvent, restartNow = true) => {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await api.updateNodeConfig(site.id, {
        enabled: true,
        port: Number(port),
        start_command: startCmd.trim(),
        app_dir: appDir.trim(),
        env_vars: envVars,
        auto_start: autoStart,
        restart_now: restartNow,
      })
      setStatus(res.status)
      if (onSiteUpdated && res.site) {
        onSiteUpdated(res.site)
      }
      const logRes = await api.getNodeLogs(site.id, 150)
      setLogs(logRes.logs || '')
      notify(
        tx(
          'Node.js yapılandırması, systemd servisi ve Reverse Proxy güncellendi!',
          'Node.js configuration, systemd service, and Reverse Proxy updated!',
        ),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const control = async (action: 'start' | 'stop' | 'restart') => {
    setBusyAction(action)
    try {
      const res = await api.controlNodeApp(site.id, action)
      setStatus(res.status)
      const logRes = await api.getNodeLogs(site.id, 150)
      setLogs(logRes.logs || '')
      notify(
        action === 'start'
          ? tx('Node.js uygulaması başlatıldı', 'Node.js app started')
          : action === 'stop'
            ? tx('Node.js uygulaması durduruldu', 'Node.js app stopped')
            : tx('Node.js uygulaması yeniden başlatıldı', 'Node.js app restarted'),
      )
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setBusyAction('')
    }
  }

  const runNPM = async (action: 'install' | 'ci' | 'build' | 'prune') => {
    setNpmBusy(action)
    setNpmOutput(tx(`npm ${action} çalıştırılıyor...`, `Running npm ${action}...`))
    try {
      const res = await api.runNodeNPM(site.id, action)
      setNpmOutput(res.output || tx('Komut başarıyla tamamlandı.', 'Command completed successfully.'))
      if (res.status) setStatus(res.status)
      notify(tx(`npm ${action} tamamlandı`, `npm ${action} completed`))
    } catch (err: any) {
      setNpmOutput(err.message)
      notify(err.message, 'err')
    } finally {
      setNpmBusy('')
    }
  }

  const CMD_TEMPLATES = [
    { label: 'Node (server.js)', cmd: 'node server.js' },
    { label: 'npm start', cmd: 'npm start' },
    { label: 'Next.js', cmd: `npx next start -H 127.0.0.1 -p ${port}` },
    { label: 'Nuxt 3', cmd: 'node .output/server/index.mjs' },
    { label: 'NestJS', cmd: 'node dist/main.js' },
  ]

  if (loading) {
    return (
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 text-xs text-slate-400">
        {tx('Node.js uygulama durumu yükleniyor...', 'Loading Node.js app status...')}
      </div>
    )
  }

  return (
    <div className="space-y-5">
      {/* Top Status & Controls Card */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-bold text-white flex items-center gap-2">
              <Cpu className="w-5 h-5 text-emerald-400" />
              {tx('Node.js Uygulama Yöneticisi (systemd + Reverse Proxy)', 'Node.js App Manager (systemd + Reverse Proxy)')}
            </h3>
            <p className="text-xs text-slate-400 mt-1">
              {tx(
                'Nginx, OpenLiteSpeed ve LiteSpeed Enterprise üzerinden tam WebSocket & AutoSSL destekli Reverse Proxy + otomatik systemd servis yönetimi.',
                'Managed systemd daemon behind Nginx, OpenLiteSpeed, or LiteSpeed Enterprise Reverse Proxy with full WebSocket & AutoSSL support.',
              )}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => control('start')}
              disabled={!!busyAction}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/35 text-emerald-300 text-xs font-semibold disabled:opacity-50"
            >
              <Play className="w-3.5 h-3.5" />
              {busyAction === 'start' ? tx('Başlatılıyor...', 'Starting...') : tx('Başlat', 'Start')}
            </button>
            <button
              type="button"
              onClick={() => control('restart')}
              disabled={!!busyAction}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-300 text-xs font-semibold disabled:opacity-50"
            >
              <RotateCw className={`w-3.5 h-3.5 ${busyAction === 'restart' ? 'animate-spin' : ''}`} />
              {busyAction === 'restart' ? tx('Yeniden Başlatılıyor...', 'Restarting...') : tx('Yeniden Başlat', 'Restart')}
            </button>
            <button
              type="button"
              onClick={() => control('stop')}
              disabled={!!busyAction}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 border border-rose-500/35 text-rose-300 text-xs font-semibold disabled:opacity-50"
            >
              <Square className="w-3.5 h-3.5" />
              {busyAction === 'stop' ? tx('Durduruluyor...', 'Stopping...') : tx('Durdur', 'Stop')}
            </button>
            <button
              type="button"
              onClick={() => loadAll(true)}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] border border-[#24334d] text-slate-300 text-xs font-medium"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              {tx('Yenile', 'Refresh')}
            </button>
          </div>
        </div>

        {/* Not in nodejs preset notice */}
        {site.preset !== 'nodejs' && (
          <div className="p-3.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-xs text-amber-200 flex items-start gap-2.5">
            <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
            <span>
              {tx(
                'Bu site şu an PHP/Statik modunda. Aşağıdan Node.js ayarlarını kaydettiğinizde site otomatik olarak Node.js Reverse Proxy moduna geçirilecektir.',
                'This site is currently in PHP/Static mode. Saving the Node.js settings below will automatically switch this site to Node.js Reverse Proxy mode.',
              )}
            </span>
          </div>
        )}

        {/* KPI Status Grid */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-[11px] text-slate-500">{tx('Servis Durumu', 'Service Status')}</div>
            <div className="mt-1 flex items-center gap-1.5 text-sm font-bold">
              {status?.active ? (
                <>
                  <CheckCircle2 className="w-4 h-4 text-emerald-400" />
                  <span className="text-emerald-300">{tx('Çalışıyor', 'Running')}</span>
                </>
              ) : (
                <>
                  <AlertTriangle className="w-4 h-4 text-amber-400" />
                  <span className="text-amber-300">{status?.state || tx('Durduruldu', 'Stopped')}</span>
                </>
              )}
            </div>
            <div className="text-[10px] font-mono text-slate-500 mt-1 truncate">{status?.service_name}</div>
          </div>

          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-[11px] text-slate-500">{tx('Reverse Proxy Portu', 'Reverse Proxy Port')}</div>
            <div className="mt-1 flex items-center gap-1.5 text-sm font-bold font-mono text-white">
              <Network className="w-4 h-4 text-cyan-400" />
              127.0.0.1:{status?.port || port}
            </div>
            <div className={`text-[10px] mt-1 font-medium ${status?.port_open ? 'text-emerald-400' : 'text-amber-400'}`}>
              {status?.port_open
                ? tx('Port dinleniyor (Hazır)', 'Port listening (Ready)')
                : tx('Port yanıt vermiyor', 'Port not listening')}
            </div>
          </div>

          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-[11px] text-slate-500">{tx('Node.js / npm Sürümü', 'Node.js / npm Version')}</div>
            <div className="mt-1 text-sm font-bold font-mono text-white">
              {status?.runtime?.installed ? status.runtime.node_version : tx('Kurulu Değil', 'Not Installed')}
            </div>
            <div className="text-[10px] font-mono text-slate-500 mt-1">
              npm {status?.runtime?.npm_version || '-'}
            </div>
          </div>

          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-[11px] text-slate-500">{tx('Bellek & PID', 'Memory & PID')}</div>
            <div className="mt-1 text-sm font-bold font-mono text-white">
              {status?.active ? `${status.memory_mb.toFixed(1)} MB` : '0 MB'}
            </div>
            <div className="text-[10px] font-mono text-slate-500 mt-1">
              PID: {status?.pid || '-'}
            </div>
          </div>
        </div>
      </div>

      {/* Package & Build Actions */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h4 className="text-sm font-bold text-white flex items-center gap-2">
              <Package className="w-4 h-4 text-cyan-400" />
              {tx('Paket & Derleme İşlemleri (npm)', 'Package & Build Actions (npm)')}
            </h4>
            <p className="text-xs text-slate-400 mt-0.5">
              {status?.has_package_json
                ? tx('package.json algılandı — komutlar güvenli şekilde www-data kullanıcısıyla çalıştırılır.', 'package.json detected — commands run safely as www-data.')
                : tx('Uygulama dizininde henüz package.json bulunamadı.', 'No package.json found in the application directory yet.')}
            </p>
          </div>
          {status?.scripts && status.scripts.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[10px] text-slate-500">scripts:</span>
              {status.scripts.map((sc) => (
                <span key={sc} className="text-[10px] font-mono px-2 py-0.5 rounded bg-[#131c2e] border border-[#1e2b45] text-cyan-300">
                  {sc}
                </span>
              ))}
            </div>
          )}
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => runNPM('install')}
            disabled={!!npmBusy || !status?.has_package_json}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/35 text-emerald-300 text-xs font-semibold disabled:opacity-45"
          >
            <Package className="w-3.5 h-3.5" />
            {npmBusy === 'install' ? tx('Kuruluyor...', 'Installing...') : 'npm install'}
          </button>
          <button
            type="button"
            onClick={() => runNPM('ci')}
            disabled={!!npmBusy || !status?.has_package_json}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] border border-[#1e2b45] text-slate-200 text-xs font-medium disabled:opacity-45"
          >
            {npmBusy === 'ci' ? tx('Çalışıyor...', 'Running...') : 'npm ci'}
          </button>
          <button
            type="button"
            onClick={() => runNPM('build')}
            disabled={!!npmBusy || !status?.has_package_json}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-300 text-xs font-semibold disabled:opacity-45"
          >
            <Hammer className="w-3.5 h-3.5" />
            {npmBusy === 'build' ? tx('Derleniyor...', 'Building...') : 'npm run build'}
          </button>
          <button
            type="button"
            onClick={() => runNPM('prune')}
            disabled={!!npmBusy || !status?.has_package_json}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] border border-[#1e2b45] text-slate-300 text-xs font-medium disabled:opacity-45"
          >
            {npmBusy === 'prune' ? tx('Temizleniyor...', 'Pruning...') : 'npm prune --omit=dev'}
          </button>
        </div>

        {npmOutput && (
          <pre className="p-3.5 rounded-xl bg-[#070a12] border border-[#1a253b] text-[11px] font-mono text-slate-300 max-h-56 overflow-auto whitespace-pre-wrap">
            {npmOutput}
          </pre>
        )}
      </div>

      {/* Node.js App Settings & Environment Variables */}
      <form onSubmit={(e) => saveConfig(e, true)} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
        <h4 className="text-sm font-bold text-white flex items-center gap-2">
          <FolderCode className="w-4 h-4 text-emerald-400" />
          {tx('Uygulama Yapılandırması & Ortam Değişkenleri (.env)', 'App Configuration & Environment Variables (.env)')}
        </h4>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <label className="block text-xs text-slate-400 mb-1.5">{tx('Uygulama Portu (127.0.0.1)', 'App Port (127.0.0.1)')}</label>
            <input
              type="number"
              required
              min={1024}
              max={65535}
              value={port}
              onChange={(e) => setPort(Number(e.target.value))}
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
            />
          </div>
          <div className="md:col-span-2">
            <label className="block text-xs text-slate-400 mb-1.5">{tx('Başlatma Komutu (Start Command)', 'Start Command')}</label>
            <input
              type="text"
              required
              value={startCmd}
              onChange={(e) => setStartCmd(e.target.value)}
              placeholder="node server.js"
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
            />
          </div>
        </div>

        {/* Quick Command Presets */}
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] text-slate-500 inline-flex items-center gap-1 mr-1">
            <Sparkles className="w-3 h-3 text-amber-400" />
            {tx('Hızlı Şablon:', 'Quick Preset:')}
          </span>
          {CMD_TEMPLATES.map((t) => (
            <button
              key={t.label}
              type="button"
              onClick={() => setStartCmd(t.cmd)}
              className="px-2.5 py-1 rounded-lg bg-[#090d16] hover:bg-[#1a253b] border border-[#1e2b45] text-[11px] text-slate-300 font-mono transition"
            >
              {t.label}
            </button>
          ))}
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className="block text-xs text-slate-400 mb-1.5">
              {tx('Uygulama Alt Dizini (opsiyonel, boş = site kökü)', 'App Subdirectory (optional, empty = site root)')}
            </label>
            <input
              type="text"
              value={appDir}
              onChange={(e) => setAppDir(e.target.value)}
              placeholder={tx('Örn: app veya boş bırakın', 'e.g. app or leave blank')}
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
            />
            <div className="text-[11px] text-slate-500 font-mono mt-1">
              {site.root_dir}{appDir.trim() ? `/${appDir.trim()}` : ''}
            </div>
          </div>

          <div className="flex items-center">
            <label className="flex items-center gap-2.5 text-xs text-slate-300 cursor-pointer select-none mt-4">
              <input
                type="checkbox"
                checked={autoStart}
                onChange={(e) => setAutoStart(e.target.checked)}
                className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
              />
              {tx('Sunucu yeniden başladığında uygulamayı otomatik başlat (systemd enable)', 'Auto-start application on server reboot (systemd enable)')}
            </label>
          </div>
        </div>

        <div>
          <label className="block text-xs text-slate-400 mb-1.5 flex items-center gap-1.5">
            <KeyRound className="w-3.5 h-3.5 text-amber-400" />
            {tx('Ortam Değişkenleri (.env — satır başına KEY=VALUE)', 'Environment Variables (.env — one KEY=VALUE per line)')}
          </label>
          <textarea
            rows={5}
            value={envVars}
            onChange={(e) => setEnvVars(e.target.value)}
            placeholder={`NODE_ENV=production\nPORT=${port}\nDATABASE_URL=mysql://user:pass@127.0.0.1:3306/dbname`}
            className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
          />
        </div>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs sm:text-sm transition shadow-lg shadow-emerald-500/20"
          >
            <Save className="w-4 h-4" />
            {saving
              ? tx('Kaydediliyor & Yeniden Başlatılıyor...', 'Saving & Restarting...')
              : tx('Kaydet, Proxy Güncelle & Yeniden Başlat', 'Save, Sync Proxy & Restart')}
          </button>
        </div>
      </form>

      {/* Live Application Console Logs */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-3">
        <div className="flex items-center justify-between">
          <h4 className="text-sm font-bold text-white flex items-center gap-2">
            <Terminal className="w-4 h-4 text-cyan-400" />
            {tx('Uygulama Konsol Logları (stdout / stderr)', 'Application Console Logs (stdout / stderr)')}
          </h4>
          <button
            type="button"
            onClick={async () => {
              const r = await api.getNodeLogs(site.id, 150)
              setLogs(r.logs || '')
            }}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#131c2e] hover:bg-[#1a253b] border border-[#1e2b45] text-xs text-slate-300"
          >
            <RefreshCw className="w-3.5 h-3.5" />
            {tx('Logları Yenile', 'Refresh Logs')}
          </button>
        </div>
        <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-[11px] font-mono text-slate-300 max-h-72 overflow-auto whitespace-pre-wrap">
          {logs || tx('Henüz uygulama logu yok.', 'No application logs yet.')}
        </pre>
      </div>
    </div>
  )
}
