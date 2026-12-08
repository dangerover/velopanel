import React, { useEffect, useState } from 'react'
import { Code2, RefreshCw, Save, CheckCircle2, XCircle, Cpu } from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { PHPIni, PHPVersionInfo } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function PhpManager({ notify }: Props) {
  const { tx } = useI18n()
  const [versions, setVersions] = useState<PHPVersionInfo[]>([])
  const [selected, setSelected] = useState<string>('8.3')
  const [ini, setIni] = useState<PHPIni | null>(null)
  const [saving, setSaving] = useState(false)
  const [restarting, setRestarting] = useState(false)

  const load = async () => {
    try {
      const res = await api.listPHP()
      const list = res.versions || []
      setVersions(list)
      const cur = list.find((v) => v.version === selected) || list.find((v) => v.installed)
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

  const selectVersion = (v: PHPVersionInfo) => {
    setSelected(v.version)
    setIni({ ...v.settings })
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
        <h2 className="text-xl font-bold text-white">{tx('Multi-PHP Yönetimi', 'Multi-PHP Manager')}</h2>
        <p className="text-xs text-slate-400 mt-1">
          {tx('Her PHP sürümünün FPM havuzunu, bellek ve yükleme limitlerini bağımsız yönetin', 'Independently configure FPM pools, memory limits, and upload limits for each PHP version')}
        </p>
      </div>

      {/* Version Cards */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
        {versions.map((v) => (
          <button
            key={v.version}
            disabled={!v.installed}
            onClick={() => selectVersion(v)}
            className={`text-left p-4 rounded-2xl border transition ${
              selected === v.version
                ? 'bg-indigo-500/15 border-indigo-400 shadow-lg shadow-indigo-500/15'
                : 'bg-[#0f1623] border-[#1e2b45] hover:border-slate-600'
            } ${!v.installed ? 'opacity-45 cursor-not-allowed' : ''}`}
          >
            <div className="flex items-center justify-between">
              <span className="text-base font-bold text-white">PHP {v.version}</span>
              {v.active ? (
                <CheckCircle2 className="w-4 h-4 text-emerald-400" />
              ) : (
                <XCircle className="w-4 h-4 text-rose-400" />
              )}
            </div>
            <div className="text-[11px] text-slate-400 mt-1.5">
              {!v.installed ? tx('Kurulu değil', 'Not installed') : v.active ? tx('FPM Aktif', 'FPM Active') : tx('Durduruldu', 'Stopped')}
            </div>
            {v.installed && (
              <div className="text-[10px] font-mono text-slate-500 mt-1">
                {v.extensions?.length || 0} {tx('eklenti', 'extensions')}
              </div>
            )}
          </button>
        ))}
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
                <h3 className="text-base font-bold text-white flex items-center gap-2">
                  <Code2 className="w-4 h-4 text-indigo-400" /> PHP {activeInfo.version} — {tx('php.ini Ayarları', 'php.ini Settings')}
                </h3>
                <p className="text-[11px] font-mono text-slate-500 mt-0.5">{activeInfo.ini_path}</p>
              </div>
              <button
                type="button"
                onClick={() => restartFpm(activeInfo.version)}
                disabled={restarting}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${restarting ? 'animate-spin' : ''}`} /> {tx('FPM Yeniden Başlat', 'Restart FPM')}
              </button>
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
