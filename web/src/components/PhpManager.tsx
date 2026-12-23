import React, { useEffect, useState } from 'react'
import { Code2, RefreshCw, Save, CheckCircle2, XCircle, Cpu, Download, Terminal } from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { PHPIni, PHPInstallStatus, PHPVersionInfo } from '../types'

interface Props {
  initialVersion?: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function PhpManager({ initialVersion, notify }: Props) {
  const { tx } = useI18n()
  const [versions, setVersions] = useState<PHPVersionInfo[]>([])
  const [selected, setSelected] = useState<string>(initialVersion || '8.3')
  const [ini, setIni] = useState<PHPIni | null>(null)
  const [saving, setSaving] = useState(false)
  const [restarting, setRestarting] = useState(false)
  const [installStatus, setInstallStatus] = useState<PHPInstallStatus | null>(null)
  const [installingVer, setInstallingVer] = useState<string | null>(null)

  const load = async () => {
    try {
      const [res, instRes] = await Promise.all([api.listPHP(), api.phpInstallStatus()])
      const list = res.versions || []
      setVersions(list)
      setInstallStatus(instRes.status)
      const cur = list.find((v) => v.version === selected && v.installed) || list.find((v) => v.installed)
      if (cur) {
        setSelected(cur.version)
        setIni(cur.settings)
      }
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [])

  // Auto-poll while a PHP version is being installed
  useEffect(() => {
    if (!installStatus?.running) return
    const id = setInterval(async () => {
      try {
        const res = await api.phpInstallStatus()
        setInstallStatus(res.status)
        if (!res.status.running) {
          await load()
        }
      } catch {
        // ignore transient poll error
      }
    }, 2500)
    return () => clearInterval(id)
  }, [installStatus?.running])

  const selectVersion = (v: PHPVersionInfo) => {
    setSelected(v.version)
    setIni({ ...v.settings })
  }

  const installVersion = async (ver: string) => {
    if (
      !window.confirm(
        tx(
          `PHP ${ver} (FPM + CLI + yaygın eklentiler ve varsa LSPHP) sunucuya kurulsun mu?`,
          `Install PHP ${ver} (FPM + CLI + common extensions and LSPHP if applicable) on this server?`,
        ),
      )
    ) {
      return
    }
    setInstallingVer(ver)
    try {
      await api.installPHP(ver)
      notify(tx(`PHP ${ver} kurulumu başlatıldı!`, `PHP ${ver} installation started!`))
      const st = await api.phpInstallStatus()
      setInstallStatus(st.status)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setInstallingVer(null)
    }
  }

  const saveIni = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!ini) return
    setSaving(true)
    try {
      await api.updatePHPIni(selected, ini)
      notify(tx(`PHP ${selected} php.ini kaydedildi ve FPM yeniden başlatıldı!`, `PHP ${selected} php.ini saved and FPM restarted!`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const restartFpm = async (ver: string) => {
    setRestarting(true)
    try {
      await api.restartPHP(ver)
      notify(tx(`php${ver}-fpm yeniden başlatıldı`, `php${ver}-fpm restarted`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setRestarting(false)
    }
  }

  const activeInfo = versions.find((v) => v.version === selected)

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-bold text-white">{tx('Multi-PHP Yönetimi (7.4 – 8.6)', 'Multi-PHP Manager (7.4 – 8.6)')}</h2>
        <p className="text-xs text-slate-400 mt-1">
          {tx(
            'Her PHP sürümünü tek tıkla kurun, FPM havuzunu, bellek ve yükleme limitlerini bağımsız yönetin',
            'Install any PHP version with one click and independently configure FPM pools, memory limits, and upload limits',
          )}
        </p>
      </div>

      {/* Live PHP Installation Log */}
      {installStatus && (installStatus.running || installStatus.log) && (
        <div className="bg-[#0f1623] border border-emerald-500/35 rounded-2xl p-5 space-y-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-emerald-300">
              <Terminal className="w-4 h-4" />
              {installStatus.running
                ? tx(`PHP ${installStatus.version} kuruluyor...`, `Installing PHP ${installStatus.version}...`)
                : tx(`PHP ${installStatus.version || ''} Kurulum Günlüğü`, `PHP ${installStatus.version || ''} Install Log`)}
            </span>
            {installStatus.running && <RefreshCw className="w-3.5 h-3.5 text-emerald-400 animate-spin" />}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-56 overflow-auto whitespace-pre-wrap">
            {installStatus.log || tx('Başlatılıyor...', 'Starting...')}
          </pre>
        </div>
      )}

      {/* Version Cards */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-7 gap-3">
        {versions.map((v) => {
          const isNew = v.version === '8.5' || v.version === '8.6'
          const isInstallingThis = installStatus?.running && installStatus.version === v.version
          return (
            <div
              key={v.version}
              onClick={() => v.installed && selectVersion(v)}
              className={`text-left p-4 rounded-2xl border transition flex flex-col justify-between gap-2 ${
                selected === v.version && v.installed
                  ? 'bg-indigo-500/15 border-indigo-400 shadow-lg shadow-indigo-500/15'
                  : v.installed
                    ? 'bg-[#0f1623] border-[#1e2b45] hover:border-slate-600 cursor-pointer'
                    : 'bg-[#0f1623]/70 border-[#1e2b45]/80'
              }`}
            >
              <div>
                <div className="flex items-center justify-between gap-1">
                  <span className="text-base font-bold text-white flex items-center gap-1.5">
                    PHP {v.version}
                    {isNew && (
                      <span className="px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[9px] font-bold uppercase">
                        {tx('Yeni', 'New')}
                      </span>
                    )}
                  </span>
                  {v.installed ? (
                    v.active ? (
                      <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />
                    ) : (
                      <XCircle className="w-4 h-4 text-rose-400 shrink-0" />
                    )
                  ) : null}
                </div>
                <div className="text-[11px] text-slate-400 mt-1.5">
                  {!v.installed ? tx('Kurulu değil', 'Not installed') : v.active ? tx('FPM Aktif', 'FPM Active') : tx('Durduruldu', 'Stopped')}
                </div>
                {v.installed && (
                  <div className="mt-1 space-y-0.5">
                    {v.full_version && (
                      <div className="text-[11px] font-mono text-emerald-300 font-semibold">
                        v{v.full_version}
                      </div>
                    )}
                    {v.lsphp_version && (
                      <div className="text-[10px] font-mono text-cyan-300">
                        LSPHP {v.lsphp_version}
                      </div>
                    )}
                    <div className="text-[10px] font-mono text-slate-500">
                      {v.extensions?.length || 0} {tx('eklenti', 'extensions')}
                    </div>
                  </div>
                )}
              </div>

              {!v.installed && (
                <button
                  type="button"
                  disabled={installStatus?.running || installingVer !== null}
                  onClick={(e) => {
                    e.stopPropagation()
                    installVersion(v.version)
                  }}
                  className="mt-1 inline-flex items-center justify-center gap-1 px-2.5 py-1.5 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/35 text-emerald-300 text-[11px] font-semibold disabled:opacity-50 transition"
                >
                  {isInstallingThis ? (
                    <>
                      <RefreshCw className="w-3 h-3 animate-spin" /> {tx('Kuruluyor...', 'Installing...')}
                    </>
                  ) : (
                    <>
                      <Download className="w-3 h-3" /> {tx('Kur', 'Install')}
                    </>
                  )}
                </button>
              )}
            </div>
          )
        })}
      </div>

      {activeInfo && activeInfo.installed && ini && (
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          {/* php.ini Editor */}
          <form
            onSubmit={saveIni}
            className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5"
          >
            <div className="flex items-center justify-between flex-wrap gap-2">
              <div>
                <h3 className="text-base font-bold text-white flex items-center gap-2 flex-wrap">
                  <Code2 className="w-4 h-4 text-indigo-400" /> PHP {activeInfo.full_version || activeInfo.version}
                  {activeInfo.lsphp_version && (
                    <span className="px-2 py-0.5 rounded-md bg-cyan-500/15 border border-cyan-500/30 text-cyan-300 text-[11px] font-mono">
                      LSPHP {activeInfo.lsphp_version}
                    </span>
                  )}
                  — {tx('php.ini Ayarları', 'php.ini Settings')}
                </h3>
                <p className="text-[11px] font-mono text-slate-500 mt-0.5">{activeInfo.ini_path}</p>
              </div>
              <div className="flex items-center gap-2 flex-wrap">
                <button
                  type="button"
                  onClick={() => installVersion(activeInfo.version)}
                  disabled={installStatus?.running || installingVer !== null}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-xs font-medium text-emerald-300 disabled:opacity-50"
                >
                  <Download className="w-3.5 h-3.5" /> {tx('Güncelle / Yenile', 'Update / Reinstall')}
                </button>
                <button
                  type="button"
                  onClick={() => restartFpm(activeInfo.version)}
                  disabled={restarting}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200"
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${restarting ? 'animate-spin' : ''}`} /> {tx('FPM Yeniden Başlat', 'Restart FPM')}
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">memory_limit</label>
                <input
                  type="text"
                  value={ini.memory_limit}
                  onChange={(e) => setIni({ ...ini, memory_limit: e.target.value })}
                  placeholder="256M"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">upload_max_filesize</label>
                <input
                  type="text"
                  value={ini.upload_max_filesize}
                  onChange={(e) => setIni({ ...ini, upload_max_filesize: e.target.value })}
                  placeholder="64M"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">post_max_size</label>
                <input
                  type="text"
                  value={ini.post_max_size}
                  onChange={(e) => setIni({ ...ini, post_max_size: e.target.value })}
                  placeholder="64M"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">max_execution_time ({tx('sn', 'sec')})</label>
                <input
                  type="text"
                  value={ini.max_execution_time}
                  onChange={(e) => setIni({ ...ini, max_execution_time: e.target.value })}
                  placeholder="120"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">max_input_vars</label>
                <input
                  type="text"
                  value={ini.max_input_vars}
                  onChange={(e) => setIni({ ...ini, max_input_vars: e.target.value })}
                  placeholder="3000"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">display_errors</label>
                <select
                  value={ini.display_errors}
                  onChange={(e) => setIni({ ...ini, display_errors: e.target.value })}
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                >
                  <option value="Off">{tx('Off (Üretim Önerilen)', 'Off (Production Recommended)')}</option>
                  <option value="On">{tx('On (Geliştirme)', 'On (Development)')}</option>
                </select>
              </div>
            </div>

            <div className="flex justify-end pt-2">
              <button
                type="submit"
                disabled={saving}
                className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
              >
                <Save className="w-4 h-4" />
                {saving ? tx('Uygulanıyor...', 'Applying...') : tx('Ayarları Kaydet ve FPM Yenile', 'Save Settings & Restart FPM')}
              </button>
            </div>
          </form>

          {/* Extensions list */}
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6">
            <h3 className="text-sm font-bold text-white flex items-center gap-2 mb-3">
              <Cpu className="w-4 h-4 text-emerald-400" /> {tx('Kurulu Eklentiler', 'Installed Extensions')} ({activeInfo.extensions?.length || 0})
            </h3>
            <p className="text-[11px] font-mono text-slate-500 mb-3 truncate">{activeInfo.socket_path}</p>
            <div className="flex flex-wrap gap-1.5 max-h-[300px] overflow-y-auto">
              {(activeInfo.extensions || []).map((ext) => (
                <span
                  key={ext}
                  className="text-[11px] font-mono px-2 py-0.5 rounded-md bg-[#090d16] border border-[#1a253b] text-slate-300"
                >
                  {ext}
                </span>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
