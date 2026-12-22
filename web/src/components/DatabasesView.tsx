import React, { useEffect, useState } from 'react'
import {
  Database,
  Plus,
  Trash2,
  Copy,
  Check,
  X,
  ExternalLink,
  KeyRound,
  Download,
  Globe,
  Eye,
  EyeOff,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { DatabaseRecord, Site } from '../types'
import { PostgresView } from './PostgresView'

interface Props {
  initialEngine?: 'mariadb' | 'postgresql'
  fixedSiteId?: string
  isAdmin?: boolean
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function DatabasesView({ initialEngine, fixedSiteId, isAdmin, notify }: Props) {
  const { tx } = useI18n()
  const [engineTab, setEngineTab] = useState<'mariadb' | 'postgresql'>(initialEngine ?? 'mariadb')
  const [dbs, setDbs] = useState<DatabaseRecord[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [pma, setPma] = useState<{ installed: boolean; port: number } | null>(null)
  const [showModal, setShowModal] = useState(false)
  const [showPass, setShowPass] = useState(true)
  const genPassword = () => {
    const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%'
    const arr = new Uint32Array(16)
    crypto.getRandomValues(arr)
    setPassword(Array.from(arr, (n) => chars[n % chars.length]).join(''))
    setShowPass(true)
  }
  const [name, setName] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [selectedSiteId, setSelectedSiteId] = useState(fixedSiteId || '')
  const [creating, setCreating] = useState(false)
  const [credBanner, setCredBanner] = useState<{
    title: string
    name: string
    username: string
    password: string
    host: string
  } | null>(null)
  const [copied, setCopied] = useState(false)

  const load = async () => {
    try {
      const [res, pmaRes, sitesRes] = await Promise.all([
        api.listDatabases(fixedSiteId),
        api.phpMyAdminStatus(),
        !fixedSiteId && isAdmin ? api.listSites() : Promise.resolve({ sites: [] as Site[] }),
      ])
      setDbs(res.databases || [])
      setPma(pmaRes)
      setSites(sitesRes.sites || [])
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const pmaBaseUrl =
    typeof window !== 'undefined' ? `http://${window.location.hostname}:${pma?.port || 8081}` : 'http://127.0.0.1:8081'

  useEffect(() => {
    load()
  }, [fixedSiteId])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setCreating(true)
    try {
      const res = await api.createDatabase({
        name: name.trim(),
        username: username.trim() || undefined,
        password: password.trim() || undefined,
        site_id: fixedSiteId || selectedSiteId || undefined,
      })
      setCredBanner({
        title: tx('Yeni MySQL Veritabanı Bağlantı Bilgileri', 'New MySQL Database Credentials'),
        name: res.database.name,
        username: res.database.username,
        password: res.password,
        host: res.host,
      })
      notify(tx(`${res.database.name} veritabanı oluşturuldu!`, `Database ${res.database.name} created!`))
      setShowModal(false)
      setName('')
      setUsername('')
      setPassword('')
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setCreating(false)
    }
  }

  const resetPassword = async (db: DatabaseRecord) => {
    const custom = window.prompt(
      tx(
        `"${db.username}" (${db.name}) için yeni MySQL şifresi girin.\n(Boş bırakıp Tamam'a basarsanız güçlü şifre otomatik üretilir):`,
        `Enter new MySQL password for "${db.username}" (${db.name}).\n(Leave blank to auto-generate a strong password):`,
      ),
      '',
    )
    if (custom === null) return
    try {
      const res = await api.changeDatabasePassword(db.id, custom.trim() || undefined)
      setCredBanner({
        title: tx('MySQL Kullanıcı Şifresi Güncellendi', 'MySQL User Password Updated'),
        name: res.name,
        username: res.username,
        password: res.password,
        host: res.host,
      })
      notify(tx(`${db.username} MySQL şifresi güncellendi ve yetkileri yenilendi!`, `Updated MySQL password & privileges for ${db.username}!`))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const changeSiteLink = async (db: DatabaseRecord, nextSiteId: string) => {
    try {
      await api.assignDatabaseSite(db.id, nextSiteId)
      notify(tx(`${db.name} site bağlantısı güncellendi`, `Updated site assignment for ${db.name}`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const remove = async (db: DatabaseRecord) => {
    if (!window.confirm(tx(`"${db.name}" veritabanı ve "${db.username}" kullanıcısı kalıcı olarak silinsin mi?`, `Permanently delete database "${db.name}" and user "${db.username}"?`))) return
    try {
      await api.deleteDatabase(db.id)
      notify(tx(`${db.name} silindi`, `${db.name} deleted`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyCreds = () => {
    if (!credBanner) return
    navigator.clipboard.writeText(
      `Host: ${credBanner.host}\nDatabase: ${credBanner.name}\nUsername: ${credBanner.username}\nPassword: ${credBanner.password}`,
    )
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="space-y-5">
      <div className="flex items-center gap-2 border-b border-[#1a253b] pb-3">
        <button
          onClick={() => setEngineTab('mariadb')}
          className={`inline-flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
            engineTab === 'mariadb'
              ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
              : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
          }`}
        >
          <Database className="w-3.5 h-3.5" /> MySQL / MariaDB
        </button>
        <button
          onClick={() => setEngineTab('postgresql')}
          className={`inline-flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
            engineTab === 'postgresql'
              ? 'bg-cyan-500/15 border-cyan-500/40 text-cyan-300'
              : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
          }`}
        >
          <Database className="w-3.5 h-3.5" /> PostgreSQL
        </button>
      </div>

      {engineTab === 'postgresql' ? (
        <PostgresView sites={sites} fixedSiteId={fixedSiteId} isAdmin={isAdmin} notify={notify} />
      ) : (
        <>
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h2 className={`${fixedSiteId ? 'text-base' : 'text-xl'} font-bold text-white flex items-center gap-2`}>
            <Database className="w-5 h-5 text-emerald-400" /> {tx('MySQL / MariaDB Veritabanları', 'MySQL / MariaDB Databases')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx("Yeni veritabanı + kullanıcı oluşturun, mevcut MySQL hesaplarının şifresini yönetin, SQL yedeği indirin veya phpMyAdmin'i açın.", 'Create databases & users, reset MySQL passwords, export SQL dumps, or open phpMyAdmin.')}
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          {pma?.installed && (
            <a
              href={pmaBaseUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-indigo-500/15 hover:bg-indigo-500/25 border border-indigo-500/35 text-indigo-300 font-semibold text-xs sm:text-sm transition"
            >
              <ExternalLink className="w-4 h-4" /> {tx("phpMyAdmin'i Aç", 'Open phpMyAdmin')}
            </a>
          )}
          <button
            onClick={() => {
              setSelectedSiteId(fixedSiteId || '')
              setShowModal(true)
            }}
            className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs sm:text-sm transition"
          >
            <Plus className="w-4 h-4" /> {tx('Yeni Veritabanı', 'New Database')}
          </button>
        </div>
      </div>

      {credBanner && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1">
            <div className="text-sm font-semibold text-emerald-300">{credBanner.title}</div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{credBanner.host}</b></span>
              <span>DB: <b>{credBanner.name}</b></span>
              <span>{tx('Kullanıcı', 'User')}: <b>{credBanner.username}</b></span>
              <span>{tx('Şifre', 'Password')}: <b className="text-emerald-300">{credBanner.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              onClick={copyCreds}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500/20 text-emerald-200 text-xs font-medium"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? tx('Kopyalandı', 'Copied') : tx('Kopyala', 'Copy')}
            </button>
            <button onClick={() => setCredBanner(null)} className="text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl overflow-hidden">
        {dbs.length === 0 ? (
          <div className="p-12 text-center">
            <Database className="w-10 h-10 text-slate-600 mx-auto mb-3" />
            <div className="text-sm font-medium text-slate-300">{tx('Henüz veritabanı oluşturulmadı', 'No databases created yet')}</div>
            <p className="text-xs text-slate-500 mt-1">
              {tx('Yukarıdaki "Yeni Veritabanı" butonuyla hemen yeni bir MySQL veritabanı ve kullanıcı açabilirsiniz.', 'Click "New Database" above to create a MariaDB database and user.')}
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs sm:text-sm">
              <thead className="bg-[#090d16] text-xs text-slate-400 border-b border-[#1e2b45]">
                <tr>
                  <th className="py-3 px-4">{tx('Veritabanı', 'Database')}</th>
                  <th className="py-3 px-4">{tx('MySQL Kullanıcısı', 'MySQL User')}</th>
                  {!fixedSiteId && isAdmin && <th className="py-3 px-4">{tx('Bağlı Site', 'Assigned Site')}</th>}
                  <th className="py-3 px-4">{tx('Boyut / Tablo', 'Size / Tables')}</th>
                  <th className="py-3 px-4 text-right">{tx('Yönetim', 'Actions')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1a253b]">
                {dbs.map((db) => (
                  <tr key={db.id} className="hover:bg-[#131c2e]">
                    <td className="py-3.5 px-4">
                      <div className="font-mono font-semibold text-white">{db.name}</div>
                      <div className="text-[11px] font-mono text-slate-500">Host: 127.0.0.1</div>
                    </td>
                    <td className="py-3.5 px-4 font-mono text-slate-200">{db.username}</td>
                    {!fixedSiteId && isAdmin && (
                      <td className="py-3.5 px-4">
                        <select
                          value={db.site_id || ''}
                          onChange={(e) => changeSiteLink(db, e.target.value)}
                          className="px-2.5 py-1 bg-[#090d16] border border-[#1e2b45] rounded-lg text-xs text-cyan-300"
                        >
                          <option value="">{tx('(Genel / Bağlı Değil)', '(Global / Unassigned)')}</option>
                          {sites.map((s) => (
                            <option key={s.id} value={s.id}>
                              {s.domain}
                            </option>
                          ))}
                        </select>
                      </td>
                    )}
                    <td className="py-3.5 px-4 text-xs text-slate-400 whitespace-nowrap">
                      {db.size_mb.toFixed(2)} MB • {db.tables} {tx('tablo', 'tables')}
                    </td>
                    <td className="py-3.5 px-4 text-right space-x-1.5 whitespace-nowrap">
                      <button
                        onClick={() => resetPassword(db)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs font-medium transition"
                        title={tx('MySQL Kullanıcı Şifresini Değiştir', 'Change MySQL User Password')}
                      >
                        <KeyRound className="w-3.5 h-3.5 text-amber-400" /> {tx('Şifre', 'Password')}
                      </button>
                      <a
                        href={`/api/databases/${encodeURIComponent(db.id)}/export`}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-medium transition"
                        title={tx('SQL Yedeği İndir', 'Download SQL Dump')}
                      >
                        <Download className="w-3.5 h-3.5" /> SQL
                      </a>
                      {pma?.installed && (
                        <a
                          href={`${pmaBaseUrl}/index.php?route=/database/structure&db=${encodeURIComponent(db.name)}`}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-indigo-500/15 hover:bg-indigo-500/25 text-indigo-300 text-xs font-medium transition"
                          title={tx("phpMyAdmin'de Aç", 'Open in phpMyAdmin')}
                        >
                          <ExternalLink className="w-3.5 h-3.5" /> PMA
                        </a>
                      )}
                      <button
                        onClick={() => remove(db)}
                        className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition align-middle"
                        title={tx('Sil', 'Delete')}
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-md shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">{tx('Yeni MySQL / MariaDB Veritabanı', 'New MySQL / MariaDB Database')}</h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={submit} className="p-6 space-y-4">
              {!fixedSiteId && isAdmin && sites.length > 0 && (
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5 flex items-center gap-1.5">
                    <Globe className="w-3.5 h-3.5 text-cyan-400" /> {tx('Siteye Bağla (Site kullanıcısı kendi panelinde görsün)', 'Assign to Site (visible in customer panel)')}
                  </label>
                  <select
                    value={selectedSiteId}
                    onChange={(e) => setSelectedSiteId(e.target.value)}
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  >
                    <option value="">{tx('Genel (Siteye Bağlı Değil)', 'Global (Unassigned)')}</option>
                    {sites.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.domain}
                      </option>
                    ))}
                  </select>
                </div>
              )}
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Veritabanı Adı', 'Database Name')}</label>
                <input
                  type="text"
                  required
                  placeholder="app_db"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('Kullanıcı Adı (Boş bırakılırsa aynı ad kullanılır)', 'Username (defaults to DB name if blank)')}
                </label>
                <input
                  type="text"
                  placeholder="app_user"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('Şifre Belirle (Boş bırakılırsa güçlü şifre otomatik üretilir)', 'Set Password (auto-generated if blank)')}
                </label>
                <div className="flex gap-2">
                  <div className="relative flex-1">
                    <input
                      type={showPass ? 'text' : 'password'}
                      placeholder={tx('Şifre yazın veya Üret butonuna tıklayın...', 'Type password or click Generate...')}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="w-full pl-3.5 pr-10 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPass((v) => !v)}
                      className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                    >
                      {showPass ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                    </button>
                  </div>
                  <button
                    type="button"
                    onClick={genPassword}
                    className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-300 text-xs font-semibold shrink-0"
                  >
                    <Sparkles className="w-3.5 h-3.5" /> {tx('Üret', 'Generate')}
                  </button>
                </div>
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="px-4 py-2 rounded-xl bg-[#161f30] text-sm text-slate-300"
                >
                  {tx('İptal', 'Cancel')}
                </button>
                <button
                  type="submit"
                  disabled={creating}
                  className="px-5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
                >
                  {creating ? tx('Oluşturuluyor...', 'Creating...') : tx('Oluştur', 'Create')}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
        </>
      )}
    </div>
  )
}
