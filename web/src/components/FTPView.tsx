import React, { useEffect, useState } from 'react'
import {
  HardDriveUpload,
  Plus,
  KeyRound,
  Trash2,
  Copy,
  Check,
  X,
  ShieldCheck,
  FolderLock,
  Eye,
  EyeOff,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { FTPAccount, FTPStatus, Site } from '../types'

interface Props {
  fixedSite?: Site
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function FTPView({ fixedSite, notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<FTPStatus | null>(null)
  const [accounts, setAccounts] = useState<FTPAccount[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [showModal, setShowModal] = useState(false)
  const [showPass, setShowPass] = useState(true)
  const genPassword = () => {
    const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%'
    const arr = new Uint32Array(14)
    crypto.getRandomValues(arr)
    setPassword(Array.from(arr, (n) => chars[n % chars.length]).join(''))
    setShowPass(true)
  }
  const [credBanner, setCredBanner] = useState<{ host: string; port: number; username: string; password: string } | null>(
    null,
  )
  const [copied, setCopied] = useState(false)

  // Form
  const [siteId, setSiteId] = useState(fixedSite?.id || '')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [scope, setScope] = useState<'public' | 'root'>('public')
  const [creating, setCreating] = useState(false)

  const load = async () => {
    try {
      const [fRes, sRes] = await Promise.all([
        api.listFTP(fixedSite?.id),
        fixedSite ? Promise.resolve({ sites: [fixedSite] }) : api.listSites(),
      ])
      setStatus(fRes.status)
      setAccounts(fRes.accounts || [])
      setSites(sRes.sites || [])
      if (!fixedSite && !siteId && sRes.sites?.length > 0) {
        setSiteId(sRes.sites[0].id)
      }
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [fixedSite?.id])

  const openCreate = () => {
    const defSite = fixedSite || sites[0]
    setSiteId(defSite?.id || '')
    setUsername(defSite ? `ftp_${defSite.domain.replace(/[^a-z0-9]/gi, '').slice(0, 12)}` : '')
    setPassword('')
    setScope('public')
    setShowModal(true)
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setCreating(true)
    try {
      const res = await api.createFTP({
        site_id: fixedSite ? fixedSite.id : siteId,
        username: username.trim(),
        password: password.trim() || undefined,
        scope,
      })
      setCredBanner({
        host: res.host || status?.host || window.location.hostname,
        port: res.port || 21,
        username: res.account.username,
        password: res.password,
      })
      notify(tx(`${res.account.username} FTP hesabı oluşturuldu!`, `FTP account ${res.account.username} created!`))
      setShowModal(false)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setCreating(false)
    }
  }

  const resetPassword = async (acc: FTPAccount) => {
    const custom = window.prompt(
      tx(
        `"${acc.username}" için yeni şifre girin (boş bırakırsanız güçlü şifre otomatik üretilir):`,
        `Enter new password for "${acc.username}" (leave blank to auto-generate):`,
      ),
      '',
    )
    if (custom === null) return
    try {
      const res = await api.changeFTPPassword(acc.id, custom.trim() || undefined)
      setCredBanner({
        host: status?.host || window.location.hostname,
        port: status?.port || 21,
        username: res.username,
        password: res.password,
      })
      notify(tx(`${acc.username} FTP şifresi güncellendi!`, `FTP password updated for ${acc.username}!`))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const remove = async (acc: FTPAccount) => {
    if (!window.confirm(tx(`"${acc.username}" FTP hesabı silinsin mi? (Site dosyaları silinmez.)`, `Delete FTP account "${acc.username}"? (Site files are kept.)`))) return
    try {
      await api.deleteFTP(acc.id)
      notify(tx(`${acc.username} silindi`, `${acc.username} deleted`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyCreds = () => {
    if (!credBanner) return
    navigator.clipboard.writeText(
      `Host: ${credBanner.host}\nPort: ${credBanner.port}\nProtocol: FTP / FTPS (Explicit TLS)\nUsername: ${credBanner.username}\nPassword: ${credBanner.password}`,
    )
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h2 className={`${fixedSite ? 'text-base' : 'text-xl'} font-bold text-white flex items-center gap-2`}>
            <HardDriveUpload className="w-5 h-5 text-emerald-400" />
            {fixedSite
              ? `${fixedSite.domain} — ${tx('FTP Hesapları', 'FTP Accounts')}`
              : tx('FTP Sunucusu & Hesapları', 'FTP Server & Accounts')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('FileZilla / WinSCP ile sitelere doğrudan dosya yüklemek için site dizinine kilitli (Chroot + www-data) FTP hesapları oluşturun.', 'Create chrooted FTP/FTPS accounts (www-data) to upload site files directly via FileZilla / WinSCP.')}
          </p>
        </div>
        <button
          onClick={openCreate}
          disabled={!fixedSite && sites.length === 0}
          className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-45 text-slate-950 font-semibold text-xs sm:text-sm transition"
        >
          <Plus className="w-4 h-4" /> {tx('Yeni FTP Hesabı', 'New FTP Account')}
        </button>
      </div>

      {/* FTP Server Status Bar */}
      {status && (
        <div className="bg-[#090d16] border border-[#1a253b] rounded-2xl p-4 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="flex items-center gap-3 flex-wrap">
            <span
              className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full font-semibold ${
                status.active
                  ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
                  : 'bg-rose-500/15 text-rose-300 border border-rose-500/30'
              }`}
            >
              <span className={`w-2 h-2 rounded-full ${status.active ? 'bg-emerald-400' : 'bg-rose-400'}`} />
              Pure-FTPd {status.active ? tx('Aktif', 'Active') : tx('Durduruldu', 'Stopped')}
            </span>
            <span className="font-mono text-slate-300">
              Host: <b className="text-white">{status.host || window.location.hostname}</b>
            </span>
            <span className="font-mono text-slate-300">
              Port: <b className="text-white">{status.port}</b>
            </span>
            <span className="font-mono text-slate-400">{tx('Pasif Portlar', 'Passive Ports')}: {status.passive_range}</span>
          </div>
          {status.tls_enabled && (
            <span className="inline-flex items-center gap-1 text-emerald-300 font-medium">
              <ShieldCheck className="w-3.5 h-3.5" /> {tx('FTPS (Explicit TLS) & Chroot Aktif', 'FTPS (Explicit TLS) & Chroot Active')}
            </span>
          )}
        </div>
      )}

      {/* Newly Created / Reset Credentials Banner */}
      {credBanner && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="text-xs font-semibold text-emerald-300">
              {tx('FTP Bağlantı Bilgileri (FileZilla / WinSCP — Şifre yalnızca bir kez gösterilir)', 'FTP Credentials (FileZilla / WinSCP — Password shown once)')}
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{credBanner.host}</b></span>
              <span>Port: <b>{credBanner.port}</b></span>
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

      {/* Accounts Table */}
      <div className="bg-[#090d16] border border-[#1a253b] rounded-2xl overflow-hidden">
        {accounts.length === 0 ? (
          <div className="p-10 text-center">
            <FolderLock className="w-9 h-9 text-slate-600 mx-auto mb-3" />
            <div className="text-sm font-semibold text-white">{tx('Henüz FTP hesabı oluşturulmamış', 'No FTP accounts created yet')}</div>
            <p className="text-xs text-slate-400 mt-1">
              {tx('Yeni FTP Hesabı butonuna tıklayarak sitenizin dizinine kilitli bir FTP kullanıcısı açabilirsiniz.', 'Click "New FTP Account" to create a chrooted FTP user for your site.')}
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-[#0f1623] text-slate-400 border-b border-[#1a253b]">
                <tr>
                  <th className="py-3 px-4">{tx('FTP Kullanıcısı', 'FTP User')}</th>
                  {!fixedSite && <th className="py-3 px-4">Site</th>}
                  <th className="py-3 px-4">{tx('Kilitli Dizin (Chroot)', 'Chroot Directory')}</th>
                  <th className="py-3 px-4 text-right">{tx('İşlem', 'Actions')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#162035]">
                {accounts.map((acc) => (
                  <tr key={acc.id} className="hover:bg-[#111a2d]">
                    <td className="py-3 px-4 font-mono font-semibold text-white">{acc.username}</td>
                    {!fixedSite && <td className="py-3 px-4 text-emerald-300 font-medium">{acc.site_domain}</td>}
                    <td className="py-3 px-4 font-mono text-slate-400">{acc.directory}</td>
                    <td className="py-3 px-4 text-right space-x-1.5 whitespace-nowrap">
                      <button
                        onClick={() => resetPassword(acc)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 font-medium transition"
                      >
                        <KeyRound className="w-3.5 h-3.5 text-amber-400" /> {tx('Şifre Değiştir', 'Reset Password')}
                      </button>
                      <button
                        onClick={() => remove(acc)}
                        className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 align-middle transition"
                        title={tx('Sil', 'Delete')}
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Create Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-md shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">{tx('Yeni FTP Hesabı Oluştur', 'Create New FTP Account')}</h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={submit} className="p-6 space-y-4">
              {!fixedSite && (
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">Site</label>
                  <select
                    required
                    value={siteId}
                    onChange={(e) => setSiteId(e.target.value)}
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  >
                    {sites.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.domain}
                      </option>
                    ))}
                  </select>
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('FTP Kullanıcı Adı', 'FTP Username')}</label>
                <input
                  type="text"
                  required
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="ftp_site"
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('Şifre Belirle (Boş bırakılırsa güçlü şifre üretilir)', 'Set Password (auto-generated if blank)')}
                </label>
                <div className="flex gap-2">
                  <div className="relative flex-1">
                    <input
                      type={showPass ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder={tx('Şifre yazın veya Üret butonuna tıklayın...', 'Type password or click Generate...')}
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

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Erişim Dizini', 'Access Directory')}</label>
                <select
                  value={scope}
                  onChange={(e) => setScope(e.target.value as 'public' | 'root')}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                >
                  <option value="public">{tx('Public Dizini (/public_html veya /public)', 'Public Directory (/public_html or /public)')}</option>
                  <option value="root">{tx('Site Kök Dizini (/var/www/domain — Laravel/env için)', 'Site Root Directory (/var/www/domain — for Laravel/.env)')}</option>
                </select>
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
    </div>
  )
}
