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
      notify(`${res.account.username} FTP hesabı oluşturuldu!`)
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
      `"${acc.username}" için yeni şifre girin (boş bırakırsanız güçlü şifre otomatik üretilir):`,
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
      notify(`${acc.username} FTP şifresi güncellendi!`)
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const remove = async (acc: FTPAccount) => {
    if (!window.confirm(`"${acc.username}" FTP hesabı silinsin mi? (Site dosyaları silinmez.)`)) return
    try {
      await api.deleteFTP(acc.id)
      notify(`${acc.username} silindi`)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyCreds = () => {
    if (!credBanner) return
    navigator.clipboard.writeText(
      `Sunucu (Host): ${credBanner.host}\nPort: ${credBanner.port}\nProtokol: FTP / FTPS (Explicit TLS)\nKullanıcı: ${credBanner.username}\nŞifre: ${credBanner.password}`,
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
              Pure-FTPd {status.active ? 'Aktif' : 'Durduruldu'}
            </span>
            <span className="font-mono text-slate-300">
              Host: <b className="text-white">{status.host || window.location.hostname}</b>
            </span>
            <span className="font-mono text-slate-300">
              Port: <b className="text-white">{status.port}</b>
            </span>
            <span className="font-mono text-slate-400">Pasif Portlar: {status.passive_range}</span>
          </div>
          {status.tls_enabled && (
            <span className="inline-flex items-center gap-1 text-emerald-300 font-medium">
              <ShieldCheck className="w-3.5 h-3.5" /> FTPS (Explicit TLS) & Chroot Aktif
            </span>
          )}
        </div>
      )}

      {/* Newly Created / Reset Credentials Banner */}
      {credBanner && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="text-xs font-semibold text-emerald-300">
              FTP Bağlantı Bilgileri (FileZilla / WinSCP — Şifre yalnızca bir kez gösterilir)
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{credBanner.host}</b></span>
              <span>Port: <b>{credBanner.port}</b></span>
              <span>Kullanıcı: <b>{credBanner.username}</b></span>
              <span>Şifre: <b className="text-emerald-300">{credBanner.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              onClick={copyCreds}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500/20 text-emerald-200 text-xs font-medium"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? 'Kopyalandı' : 'Kopyala'}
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
            <div className="text-sm font-semibold text-white">Henüz FTP hesabı oluşturulmamış</div>
            <p className="text-xs text-slate-400 mt-1">
              Yeni FTP Hesabı butonuna tıklayarak sitenizin dizinine kilitli bir FTP kullanıcısı açabilirsiniz.
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-[#0f1623] text-slate-400 border-b border-[#1a253b]">
                <tr>
                  <th className="py-3 px-4">FTP Kullanıcısı</th>
                  {!fixedSite && <th className="py-3 px-4">Site</th>}
                  <th className="py-3 px-4">Kilitli Dizin (Chroot)</th>
                  <th className="py-3 px-4 text-right">İşlem</th>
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
                        <KeyRound className="w-3.5 h-3.5 text-amber-400" /> Şifre Değiştir
                      </button>
                      <button
                        onClick={() => remove(acc)}
                        className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 align-middle transition"
                        title="Sil"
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
              <h3 className="text-base font-bold text-white">Yeni FTP Hesabı Oluştur</h3>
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
                <label className="block text-xs font-medium text-slate-400 mb-1.5">FTP Kullanıcı Adı</label>
                <input
                  type="text"
                  required
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="ftp_sitem"
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  Şifre (Boş bırakılırsa güçlü şifre üretilir)
                </label>
                <input
                  type="text"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Otomatik üretilsin..."
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">Erişim Dizini</label>
                <select
                  value={scope}
                  onChange={(e) => setScope(e.target.value as 'public' | 'root')}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                >
                  <option value="public">Public Dizini (/public_html veya /public)</option>
                  <option value="root">Site Kök Dizini (/var/www/domain — Laravel/env için)</option>
                </select>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="px-4 py-2 rounded-xl bg-[#161f30] text-sm text-slate-300"
                >
                  İptal
                </button>
                <button
                  type="submit"
                  disabled={creating}
                  className="px-5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
                >
                  {creating ? 'Oluşturuluyor...' : 'Oluştur'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
