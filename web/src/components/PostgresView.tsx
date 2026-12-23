import React, { useEffect, useState } from 'react'
import {
  Database,
  Plus,
  Trash2,
  Copy,
  Check,
  X,
  KeyRound,
  Download,
  RefreshCw,
  Terminal,
  CheckCircle2,
  XCircle,
  Play,
  Square,
  Sparkles,
  ExternalLink,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { PostgresDBRecord, PostgresStatus, Site, WebAppStatus } from '../types'

interface Props {
  sites: Site[]
  fixedSiteId?: string
  isAdmin?: boolean
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function PostgresView({ sites, fixedSiteId, isAdmin = true, notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<PostgresStatus | null>(null)
  const [adminer, setAdminer] = useState<WebAppStatus | null>(null)
  const [dbs, setDbs] = useState<PostgresDBRecord[]>([])
  const [busy, setBusy] = useState(false)
  const [showModal, setShowModal] = useState(false)
  const [name, setName] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [siteId, setSiteId] = useState(fixedSiteId || '')
  const [credBanner, setCredBanner] = useState<{
    title: string
    name: string
    username: string
    password: string
    host: string
    port: number
  } | null>(null)
  const [copied, setCopied] = useState(false)

  const load = async () => {
    try {
      const [stRes, dbRes, admRes] = await Promise.all([
        api.postgresStatus(),
        api.listPostgresDBs(fixedSiteId),
        api.adminerStatus().catch(() => ({ adminer: null })),
      ])
      setStatus(stRes.postgres)
      setDbs(dbRes.databases || [])
      if (admRes.adminer) setAdminer(admRes.adminer)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [fixedSiteId])

  useEffect(() => {
    if (!status?.install_running && !adminer?.install_running) return
    const id = setInterval(load, 2500)
    return () => clearInterval(id)
  }, [status?.install_running, adminer?.install_running])

  const adminerBaseUrl =
    typeof window !== 'undefined' ? `http://${window.location.hostname}:${adminer?.port || 8083}` : 'http://127.0.0.1:8083'

  const installAdminer = async () => {
    setBusy(true)
    try {
      const res = await api.installAdminer()
      notify(res.message)
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const genPass = () => {
    const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%'
    const arr = new Uint32Array(16)
    crypto.getRandomValues(arr)
    setPassword(Array.from(arr, (n) => chars[n % chars.length]).join(''))
  }

  const installPG = async () => {
    setBusy(true)
    try {
      const res = await api.installPostgres()
      notify(res.message)
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const control = async (action: 'start' | 'stop' | 'restart') => {
    setBusy(true)
    try {
      await api.controlPostgres(action)
      notify(tx(`PostgreSQL: ${action} tamamlandı`, `PostgreSQL: ${action} completed`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const createDB = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const res = await api.createPostgresDB({
        name: name.trim(),
        username: username.trim() || undefined,
        password: password.trim() || undefined,
        site_id: fixedSiteId || siteId || undefined,
      })
      setCredBanner({
        title: tx('Yeni PostgreSQL Veritabanı Bağlantı Bilgileri', 'New PostgreSQL Database Credentials'),
        name: res.database.name,
        username: res.database.username,
        password: res.password,
        host: res.host,
        port: res.port,
      })
      notify(tx(`${res.database.name} PostgreSQL veritabanı oluşturuldu!`, `PostgreSQL database ${res.database.name} created!`))
      setShowModal(false)
      setName('')
      setUsername('')
      setPassword('')
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const resetPass = async (db: PostgresDBRecord) => {
    const custom = window.prompt(
      tx(
        `"${db.username}" (${db.name}) için yeni PostgreSQL şifresi girin (boş bırakırsanız otomatik üretilir):`,
        `Enter new PostgreSQL password for "${db.username}" (${db.name}) (leave blank to auto-generate):`,
      ),
      '',
    )
    if (custom === null) return
    try {
      const res = await api.changePostgresPassword(db.id, custom.trim() || undefined)
      setCredBanner({
        title: tx('PostgreSQL Şifresi Güncellendi', 'PostgreSQL Password Updated'),
        name: res.name,
        username: res.username,
        password: res.password,
        host: res.host,
        port: res.port,
      })
      notify(tx('PostgreSQL şifresi güncellendi', 'PostgreSQL password updated'))
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const deleteDB = async (db: PostgresDBRecord) => {
    if (!window.confirm(tx(`"${db.name}" PostgreSQL veritabanı ve "${db.username}" kullanıcısı kalıcı olarak silinsin mi?`, `Permanently delete PostgreSQL database "${db.name}" and role "${db.username}"?`))) {
      return
    }
    try {
      await api.deletePostgresDB(db.id)
      notify(tx(`${db.name} silindi`, `${db.name} deleted`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  if (!status) {
    return <div className="h-48 rounded-2xl bg-[#0f1623] border border-[#1e2b45] animate-pulse" />
  }

  return (
    <div className="space-y-5">
      {/* Status Header */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h3 className="text-base font-bold text-white flex items-center gap-2">
            <Database className="w-5 h-5 text-cyan-400" /> PostgreSQL Server
            {status.version && <span className="text-xs font-mono text-slate-400">v{status.version}</span>}
            {!status.installed ? (
              <span className="px-2 py-0.5 rounded-full bg-slate-800 text-slate-400 text-[11px]">{tx('Kurulu Değil', 'Not Installed')}</span>
            ) : status.active ? (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300 text-[11px]">
                <CheckCircle2 className="w-3 h-3" /> {tx('Aktif', 'Active')} ({status.host}:{status.port})
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-rose-500/15 text-rose-300 text-[11px]">
                <XCircle className="w-3 h-3" /> {tx('Durduruldu', 'Stopped')}
              </span>
            )}
          </h3>
          {(status.php_extensions || []).length > 0 && (
            <div className="flex flex-wrap gap-1.5 mt-2">
              {(status.php_extensions || []).map((ext) => (
                <span key={ext} className="px-2 py-0.5 rounded-md bg-cyan-500/10 border border-cyan-500/25 text-cyan-300 font-mono text-[10px]">
                  {ext} (pgsql)
                </span>
              ))}
            </div>
          )}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {!status.installed ? (
            isAdmin ? (
              <button
                onClick={installPG}
                disabled={busy || status.install_running}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 disabled:opacity-50 text-slate-950 font-semibold text-xs sm:text-sm"
              >
                <Download className="w-4 h-4" /> {tx('PostgreSQL + PHP pgsql Kur', 'Install PostgreSQL + PHP pgsql')}
              </button>
            ) : (
              <span className="text-xs text-slate-400">{tx('PostgreSQL henüz yönetici tarafından kurulmamış.', 'PostgreSQL has not been installed by the administrator yet.')}</span>
            )
          ) : (
            <>
              {isAdmin && !fixedSiteId && (
                <>
                  <button onClick={() => control('restart')} disabled={busy} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200">
                    <RefreshCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
                  </button>
                  {status.active ? (
                    <button onClick={() => control('stop')} disabled={busy} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-xs font-medium text-rose-300">
                      <Square className="w-3.5 h-3.5" /> {tx('Durdur', 'Stop')}
                    </button>
                  ) : (
                    <button onClick={() => control('start')} disabled={busy} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-xs font-medium text-emerald-300">
                      <Play className="w-3.5 h-3.5" /> {tx('Başlat', 'Start')}
                    </button>
                  )}
                </>
              )}
              {adminer?.installed ? (
                <a
                  href={`${adminerBaseUrl}/?pgsql=127.0.0.1`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-indigo-500/15 hover:bg-indigo-500/25 border border-indigo-500/35 text-xs font-semibold text-indigo-200"
                >
                  <ExternalLink className="w-3.5 h-3.5" /> Adminer (:8083)
                </a>
              ) : isAdmin ? (
                <button
                  onClick={installAdminer}
                  disabled={busy || adminer?.install_running}
                  className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-indigo-500/15 hover:bg-indigo-500/25 border border-indigo-500/35 text-xs font-semibold text-indigo-200 disabled:opacity-50"
                >
                  <Download className="w-3.5 h-3.5" />
                  {adminer?.install_running ? tx('Adminer Kuruluyor...', 'Installing Adminer...') : tx('Adminer Web Kur', 'Install Adminer Web')}
                </button>
              ) : null}
              <button
                onClick={() => setShowModal(true)}
                className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-xs sm:text-sm"
              >
                <Plus className="w-4 h-4" /> {tx('Yeni PostgreSQL DB', 'New PostgreSQL DB')}
              </button>
            </>
          )}
        </div>
      </div>

      {/* Live Install Log */}
      {(status.install_running || status.install_log) && (
        <div className="bg-[#0f1623] border border-cyan-500/35 rounded-2xl p-5 space-y-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-cyan-300">
              <Terminal className="w-4 h-4" />
              {status.install_running ? tx('PostgreSQL kuruluyor...', 'Installing PostgreSQL...') : tx('PostgreSQL Kurulum Günlüğü', 'PostgreSQL Install Log')}
            </span>
            {status.install_running && <RefreshCw className="w-3.5 h-3.5 text-cyan-400 animate-spin" />}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-56 overflow-auto whitespace-pre-wrap">
            {status.install_log || tx('Başlatılıyor...', 'Starting...')}
          </pre>
        </div>
      )}

      {/* Credential Banner */}
      {credBanner && (
        <div className="bg-cyan-500/10 border border-cyan-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1">
            <div className="text-sm font-semibold text-cyan-300">{credBanner.title}</div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{credBanner.host}:{credBanner.port}</b></span>
              <span>DB: <b>{credBanner.name}</b></span>
              <span>{tx('Kullanıcı', 'Role')}: <b>{credBanner.username}</b></span>
              <span>{tx('Şifre', 'Password')}: <b className="text-cyan-300">{credBanner.password}</b></span>
            </div>
            <div className="font-mono text-[11px] text-slate-400">
              postgresql://{credBanner.username}:{credBanner.password}@{credBanner.host}:{credBanner.port}/{credBanner.name}
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              onClick={() => {
                navigator.clipboard?.writeText(`postgresql://${credBanner.username}:${credBanner.password}@${credBanner.host}:${credBanner.port}/${credBanner.name}`)
                setCopied(true)
                setTimeout(() => setCopied(false), 2000)
              }}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-cyan-500/20 text-cyan-200 text-xs font-medium"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? tx('Kopyalandı', 'Copied') : tx('URI Kopyala', 'Copy URI')}
            </button>
            <button onClick={() => setCredBanner(null)} className="text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* DB List */}
      {status.installed && (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl overflow-hidden">
          {dbs.length === 0 ? (
            <div className="p-12 text-center">
              <Database className="w-10 h-10 text-slate-600 mx-auto mb-3" />
              <div className="text-sm font-medium text-slate-300">{tx('Henüz PostgreSQL veritabanı oluşturulmadı', 'No PostgreSQL databases created yet')}</div>
            </div>
          ) : (
            <div className="divide-y divide-[#1a253b]">
              {dbs.map((db) => (
                <div key={db.id} className="px-5 py-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                  <div>
                    <div className="font-mono font-bold text-white text-sm">{db.name}</div>
                    <div className="text-xs text-slate-400 font-mono mt-0.5">
                      Role: {db.username} • {db.size_mb} MB {db.site_domain ? `• ${db.site_domain}` : ''}
                    </div>
                  </div>
                  <div className="flex items-center gap-2 flex-wrap">
                    {adminer?.installed && (
                      <a
                        href={`${adminerBaseUrl}/?pgsql=127.0.0.1&username=${encodeURIComponent(db.username)}&db=${encodeURIComponent(db.name)}`}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-indigo-500/15 hover:bg-indigo-500/25 text-xs font-medium text-indigo-200 border border-indigo-500/30"
                      >
                        <ExternalLink className="w-3.5 h-3.5" /> Adminer
                      </a>
                    )}
                    <a
                      href={`/api/postgres/databases/${encodeURIComponent(db.id)}/export`}
                      className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-200"
                    >
                      <Download className="w-3.5 h-3.5 text-emerald-400" /> SQL
                    </a>
                    <button
                      onClick={() => resetPass(db)}
                      className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-200"
                    >
                      <KeyRound className="w-3.5 h-3.5 text-amber-400" /> {tx('Şifre', 'Password')}
                    </button>
                    <button
                      onClick={() => deleteDB(db)}
                      className="p-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* Create Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4">
          <div className="w-full max-w-md bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-white">{tx('Yeni PostgreSQL Veritabanı', 'New PostgreSQL Database')}</h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white"><X className="w-4 h-4" /></button>
            </div>
            <form onSubmit={createDB} className="space-y-4">
              <div>
                <label className="block text-xs text-slate-400 mb-1">{tx('Veritabanı Adı', 'Database Name')}</label>
                <input required value={name} onChange={(e) => setName(e.target.value)} placeholder="app_db" className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white" />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">{tx('Kullanıcı / Role (Opsiyonel)', 'Username / Role (Optional)')}</label>
                <input value={username} onChange={(e) => setUsername(e.target.value)} placeholder="app_user" className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white" />
              </div>
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="text-xs text-slate-400">{tx('Şifre (Boş = Otomatik)', 'Password (Blank = Auto)')}</label>
                  <button type="button" onClick={genPass} className="inline-flex items-center gap-1 text-[11px] text-cyan-300 hover:underline">
                    <Sparkles className="w-3 h-3" /> {tx('Üret', 'Generate')}
                  </button>
                </div>
                <input value={password} onChange={(e) => setPassword(e.target.value)} placeholder="••••••••" className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white" />
              </div>
              {!fixedSiteId && sites.length > 0 && (
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Bağlı Site (Opsiyonel)', 'Linked Site (Optional)')}</label>
                  <select value={siteId} onChange={(e) => setSiteId(e.target.value)} className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white">
                    <option value="">{tx('Bağımsız', 'Standalone')}</option>
                    {sites.map((s) => (
                      <option key={s.id} value={s.id}>{s.domain}</option>
                    ))}
                  </select>
                </div>
              )}
              <div className="flex justify-end gap-2 pt-2">
                <button type="button" onClick={() => setShowModal(false)} className="px-4 py-2 rounded-xl bg-[#161f30] text-slate-300 text-xs font-semibold">{tx('İptal', 'Cancel')}</button>
                <button type="submit" disabled={busy} className="px-5 py-2 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 text-xs font-semibold">{busy ? tx('Oluşturuluyor...', 'Creating...') : tx('Oluştur', 'Create')}</button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
