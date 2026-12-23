import React, { useEffect, useState } from 'react'
import {
  Zap,
  Layers,
  Play,
  Square,
  RefreshCw,
  Trash2,
  Download,
  Terminal,
  CheckCircle2,
  XCircle,
  Save,
  Lock,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { CacheStatus } from '../types'

interface Props {
  preferred?: 'redis' | 'memcached'
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function CacheView({ notify, preferred }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<CacheStatus | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [redisMem, setRedisMem] = useState(256)
  const [redisPass, setRedisPass] = useState('')
  const [mcMem, setMcMem] = useState(256)

  const load = async (syncForms = false) => {
    try {
      const res = await api.cacheStatus()
      setStatus(res.cache)
      if (syncForms) {
        setRedisMem(res.cache.redis.max_memory_mb || 256)
        setMcMem(res.cache.memcached.max_memory_mb || 256)
      }
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load(true)
  }, [])

  useEffect(() => {
    if (!status?.install_running) return
    const id = setInterval(() => load(false), 2500)
    return () => clearInterval(id)
  }, [status?.install_running])

  const install = async (svc: 'redis' | 'memcached') => {
    setBusy(`install-${svc}`)
    try {
      const res = await api.installCache(svc)
      notify(res.message)
      await load(false)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(null)
    }
  }

  const control = async (svc: 'redis' | 'memcached', action: 'start' | 'stop' | 'restart' | 'flush') => {
    if (action === 'flush' && !window.confirm(tx(`${svc.toUpperCase()} önbelleğindeki tüm veriler temizlensin mi?`, `Flush all cached data in ${svc.toUpperCase()}?`))) {
      return
    }
    setBusy(`${svc}-${action}`)
    try {
      await api.controlCache(svc, action)
      notify(tx(`${svc.toUpperCase()}: ${action} tamamlandı`, `${svc.toUpperCase()}: ${action} completed`))
      await load(false)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(null)
    }
  }

  const saveConfig = async (svc: 'redis' | 'memcached') => {
    setBusy(`cfg-${svc}`)
    try {
      await api.updateCacheConfig({
        service: svc,
        max_memory_mb: svc === 'redis' ? redisMem : mcMem,
        password: svc === 'redis' ? redisPass.trim() : undefined,
      })
      notify(tx(`${svc.toUpperCase()} yapılandırması kaydedildi ve yeniden başlatıldı`, `${svc.toUpperCase()} config saved and restarted`))
      setRedisPass('')
      await load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(null)
    }
  }

  if (!status) {
    return (
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 animate-pulse">
        <div className="h-80 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
        <div className="h-80 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
      </div>
    )
  }

  const { redis, memcached } = status

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h2 className="text-xl font-bold text-white flex items-center gap-2">
            <Layers className="w-5 h-5 text-emerald-400" /> {tx('Önbellek Servisleri (Redis & Memcached)', 'Object Cache Services (Redis & Memcached)')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('WordPress, Laravel ve PHP uygulamalarınız için yüksek hızlı bellek içi önbellek motorlarını tek tıkla kurun ve yönetin.', 'Install and manage high-speed in-memory object caches for WordPress, Laravel, and PHP applications.')}
          </p>
        </div>
        <button
          onClick={() => load(true)}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-slate-200 border border-[#24334d] self-start sm:self-auto"
        >
          <RefreshCw className="w-3.5 h-3.5" /> {tx('Yenile', 'Refresh')}
        </button>
      </div>

      {/* Live Install Log */}
      {(status.install_running || status.install_log) && (
        <div className="bg-[#0f1623] border border-emerald-500/35 rounded-2xl p-5 space-y-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-emerald-300">
              <Terminal className="w-4 h-4" />
              {status.install_running
                ? tx(`${(status.install_service || '').toUpperCase()} kuruluyor...`, `Installing ${(status.install_service || '').toUpperCase()}...`)
                : tx('Son Kurulum Günlüğü', 'Last Install Log')}
            </span>
            {status.install_running && <RefreshCw className="w-3.5 h-3.5 text-emerald-400 animate-spin" />}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-56 overflow-auto whitespace-pre-wrap">
            {status.install_log || tx('Başlatılıyor...', 'Starting...')}
          </pre>
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* REDIS CARD */}
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5 flex flex-col justify-between">
          <div className="space-y-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-rose-500/15 text-rose-400 flex items-center justify-center">
                  <Zap className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-base font-bold text-white flex items-center gap-2">
                    Redis Server
                    {redis.version && <span className="text-xs font-mono text-slate-400">v{redis.version}</span>}
                  </h3>
                  <p className="text-xs font-mono text-slate-500">{redis.host}:{redis.port}</p>
                </div>
              </div>
              {!redis.installed ? (
                <span className="px-2.5 py-1 rounded-full bg-slate-800 text-slate-400 text-[11px] font-semibold">{tx('Kurulu Değil', 'Not Installed')}</span>
              ) : redis.active ? (
                <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-emerald-500/15 text-emerald-300 text-[11px] font-semibold">
                  <CheckCircle2 className="w-3.5 h-3.5" /> {tx('Aktif', 'Active')}
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-rose-500/15 text-rose-300 text-[11px] font-semibold">
                  <XCircle className="w-3.5 h-3.5" /> {tx('Durduruldu', 'Stopped')}
                </span>
              )}
            </div>

            {redis.installed ? (
              <>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-xs">
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('RAM Kullanımı', 'Memory Used')}</div>
                    <div className="font-mono font-bold text-white mt-0.5">{redis.used_memory_mb} MB</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('Anahtar (Keys)', 'Total Keys')}</div>
                    <div className="font-mono font-bold text-emerald-300 mt-0.5">{redis.total_keys}</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('İsabet Oranı', 'Hit Rate')}</div>
                    <div className="font-mono font-bold text-cyan-300 mt-0.5">{redis.hit_rate_percent}%</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('İstemci', 'Clients')}</div>
                    <div className="font-mono font-bold text-white mt-0.5">{redis.connected_clients}</div>
                  </div>
                </div>

                {/* PHP Extensions */}
                <div className="space-y-1.5">
                  <div className="text-[11px] text-slate-400 font-medium">{tx('Kurulu PHP Redis Eklentileri', 'Installed PHP Redis Extensions')}</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(redis.php_extensions || []).length > 0 ? (
                      (redis.php_extensions || []).map((p) => (
                        <span key={p} className="px-2 py-0.5 rounded-md bg-emerald-500/10 border border-emerald-500/25 text-emerald-300 font-mono text-[11px]">
                          {p}
                        </span>
                      ))
                    ) : (
                      <span className="text-xs text-slate-500">{tx('PHP eklentisi bulunamadı (Yeniden Kur ile ekleyebilirsiniz)', 'No PHP extension detected (use Reinstall to add)')}</span>
                    )}
                  </div>
                </div>

                {/* Config */}
                <div className="pt-3 border-t border-[#1a253b] grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-[11px] text-slate-400 mb-1">{tx('Max Bellek (MB)', 'Max Memory (MB)')}</label>
                    <input
                      type="number"
                      min={32}
                      max={65536}
                      value={redisMem}
                      onChange={(e) => setRedisMem(Number(e.target.value))}
                      className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] text-slate-400 mb-1 flex items-center gap-1">
                      <Lock className="w-3 h-3" /> {tx('Redis Şifresi (Opsiyonel)', 'Redis Password (Optional)')}
                    </label>
                    <input
                      type="password"
                      value={redisPass}
                      onChange={(e) => setRedisPass(e.target.value)}
                      placeholder={redis.password_set ? tx('Şifre aktif (değiştirmek için yazın)', 'Password set (enter to change)') : tx('Şifresiz (sadece localhost)', 'No password (localhost only)')}
                      className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                    />
                  </div>
                </div>
              </>
            ) : (
              <p className="text-xs text-slate-400">
                {tx('Redis kurulu değil. Tek tıkla redis-server ve tüm yüklü PHP sürümleri için php-redis eklentilerini kurabilirsiniz.', 'Redis is not installed yet. Click below to install redis-server and php-redis extensions for all PHP versions.')}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-3 border-t border-[#1a253b]">
            {!redis.installed ? (
              <button
                onClick={() => install('redis')}
                disabled={status.install_running || busy !== null}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs transition"
              >
                <Download className="w-4 h-4" /> {tx('Redis + PHP Eklentilerini Kur', 'Install Redis + PHP Extensions')}
              </button>
            ) : (
              <>
                <button onClick={() => saveConfig('redis')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs">
                  <Save className="w-3.5 h-3.5" /> {tx('Kaydet', 'Save')}
                </button>
                <button onClick={() => control('redis', 'restart')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs font-medium">
                  <RefreshCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
                </button>
                {redis.active ? (
                  <button onClick={() => control('redis', 'stop')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs font-medium">
                    <Square className="w-3.5 h-3.5" /> {tx('Durdur', 'Stop')}
                  </button>
                ) : (
                  <button onClick={() => control('redis', 'start')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-medium">
                    <Play className="w-3.5 h-3.5" /> {tx('Başlat', 'Start')}
                  </button>
                )}
                <button onClick={() => control('redis', 'flush')} disabled={busy !== null || !redis.active} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-xs font-medium">
                  <Trash2 className="w-3.5 h-3.5" /> {tx('Önbelleği Temizle', 'Flush All')}
                </button>
                <button onClick={() => install('redis')} disabled={status.install_running || busy !== null} className="inline-flex items-center gap-1 px-2.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-cyan-300 text-xs font-medium ml-auto">
                  <Download className="w-3.5 h-3.5" /> {tx('PHP Eklenti Eşitle', 'Sync PHP Ext')}
                </button>
              </>
            )}
          </div>
        </div>

        {/* MEMCACHED CARD */}
        <div style={{ order: preferred === 'memcached' ? -1 : undefined }} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-5 flex flex-col justify-between">
          <div className="space-y-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-cyan-500/15 text-cyan-400 flex items-center justify-center">
                  <Layers className="w-5 h-5" />
                </div>
                <div>
                  <h3 className="text-base font-bold text-white flex items-center gap-2">
                    Memcached
                    {memcached.version && <span className="text-xs font-mono text-slate-400">v{memcached.version}</span>}
                  </h3>
                  <p className="text-xs font-mono text-slate-500">{memcached.host}:{memcached.port}</p>
                </div>
              </div>
              {!memcached.installed ? (
                <span className="px-2.5 py-1 rounded-full bg-slate-800 text-slate-400 text-[11px] font-semibold">{tx('Kurulu Değil', 'Not Installed')}</span>
              ) : memcached.active ? (
                <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-emerald-500/15 text-emerald-300 text-[11px] font-semibold">
                  <CheckCircle2 className="w-3.5 h-3.5" /> {tx('Aktif', 'Active')}
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-rose-500/15 text-rose-300 text-[11px] font-semibold">
                  <XCircle className="w-3.5 h-3.5" /> {tx('Durduruldu', 'Stopped')}
                </span>
              )}
            </div>

            {memcached.installed ? (
              <>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-xs">
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('RAM Kullanımı', 'Memory Used')}</div>
                    <div className="font-mono font-bold text-white mt-0.5">{memcached.used_memory_mb} MB</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('Öğeler (Items)', 'Items')}</div>
                    <div className="font-mono font-bold text-emerald-300 mt-0.5">{memcached.curr_items}</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('İsabet Oranı', 'Hit Rate')}</div>
                    <div className="font-mono font-bold text-cyan-300 mt-0.5">{memcached.hit_rate_percent}%</div>
                  </div>
                  <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b]">
                    <div className="text-[10px] text-slate-500 uppercase">{tx('Bağlantı', 'Connections')}</div>
                    <div className="font-mono font-bold text-white mt-0.5">{memcached.connections}</div>
                  </div>
                </div>

                <div className="space-y-1.5">
                  <div className="text-[11px] text-slate-400 font-medium">{tx('Kurulu PHP Memcached Eklentileri', 'Installed PHP Memcached Extensions')}</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(memcached.php_extensions || []).length > 0 ? (
                      (memcached.php_extensions || []).map((p) => (
                        <span key={p} className="px-2 py-0.5 rounded-md bg-cyan-500/10 border border-cyan-500/25 text-cyan-300 font-mono text-[11px]">
                          {p}
                        </span>
                      ))
                    ) : (
                      <span className="text-xs text-slate-500">{tx('PHP eklentisi bulunamadı', 'No PHP extension detected')}</span>
                    )}
                  </div>
                </div>

                <div className="pt-3 border-t border-[#1a253b] max-w-xs">
                  <label className="block text-[11px] text-slate-400 mb-1">{tx('Max Bellek Limiti (MB)', 'Max Memory Limit (MB)')}</label>
                  <input
                    type="number"
                    min={32}
                    max={65536}
                    value={mcMem}
                    onChange={(e) => setMcMem(Number(e.target.value))}
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                  />
                </div>
              </>
            ) : (
              <p className="text-xs text-slate-400">
                {tx('Memcached kurulu değil. Tek tıkla memcached servisini ve tüm yüklü PHP sürümleri için php-memcached eklentilerini kurabilirsiniz.', 'Memcached is not installed yet. Click below to install memcached and php-memcached extensions for all PHP versions.')}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-3 border-t border-[#1a253b]">
            {!memcached.installed ? (
              <button
                onClick={() => install('memcached')}
                disabled={status.install_running || busy !== null}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 disabled:opacity-50 text-slate-950 font-semibold text-xs transition"
              >
                <Download className="w-4 h-4" /> {tx('Memcached + PHP Eklentilerini Kur', 'Install Memcached + PHP Extensions')}
              </button>
            ) : (
              <>
                <button onClick={() => saveConfig('memcached')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-xs">
                  <Save className="w-3.5 h-3.5" /> {tx('Kaydet', 'Save')}
                </button>
                <button onClick={() => control('memcached', 'restart')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs font-medium">
                  <RefreshCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
                </button>
                {memcached.active ? (
                  <button onClick={() => control('memcached', 'stop')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs font-medium">
                    <Square className="w-3.5 h-3.5" /> {tx('Durdur', 'Stop')}
                  </button>
                ) : (
                  <button onClick={() => control('memcached', 'start')} disabled={busy !== null} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-medium">
                    <Play className="w-3.5 h-3.5" /> {tx('Başlat', 'Start')}
                  </button>
                )}
                <button onClick={() => control('memcached', 'flush')} disabled={busy !== null || !memcached.active} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-xs font-medium">
                  <Trash2 className="w-3.5 h-3.5" /> {tx('Önbelleği Temizle', 'Flush All')}
                </button>
                <button onClick={() => install('memcached')} disabled={status.install_running || busy !== null} className="inline-flex items-center gap-1 px-2.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-cyan-300 text-xs font-medium ml-auto">
                  <Download className="w-3.5 h-3.5" /> {tx('PHP Eklenti Eşitle', 'Sync PHP Ext')}
                </button>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
