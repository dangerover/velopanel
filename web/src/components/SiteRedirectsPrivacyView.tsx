import React, { useState } from 'react'
import { ArrowRightLeft, Lock, Plus, Trash2, KeyRound, UserPlus, ShieldCheck } from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Site } from '../types'

interface Props {
  site: Site
  initialSubTab?: 'redirects' | 'privacy'
  canRedirects?: boolean
  canPrivacy?: boolean
  onSiteUpdated: (site: Site) => void
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function SiteRedirectsPrivacyView({
  site,
  initialSubTab = 'redirects',
  canRedirects = true,
  canPrivacy = true,
  onSiteUpdated,
  notify,
}: Props) {
  const { tx } = useI18n()
  const [subTab, setSubTab] = useState<'redirects' | 'privacy'>(
    initialSubTab === 'privacy' && canPrivacy ? 'privacy' : canRedirects ? 'redirects' : 'privacy',
  )

  // Redirect form
  const [srcPath, setSrcPath] = useState('/old-page')
  const [targetUrl, setTargetUrl] = useState('')
  const [statusCode, setStatusCode] = useState<301 | 302>(301)
  const [preservePath, setPreservePath] = useState(false)
  const [rdBusy, setRdBusy] = useState(false)

  // Directory Privacy (.htpasswd) form
  const [dirPath, setDirPath] = useState('/admin')
  const [dirLabel, setDirLabel] = useState('Restricted Area')
  const [dirUser, setDirUser] = useState('')
  const [dirPass, setDirPass] = useState('')
  const [pdBusy, setPdBusy] = useState(false)

  const addRedirect = async (e: React.FormEvent) => {
    e.preventDefault()
    setRdBusy(true)
    try {
      const res = await api.addSiteRedirect(site.id, {
        source_path: srcPath.trim(),
        target_url: targetUrl.trim(),
        status_code: statusCode,
        preserve_path: preservePath,
      })
      onSiteUpdated(res.site)
      notify(tx('Yönlendirme kuralı eklendi ve web sunucusu güncellendi!', 'Redirect rule added and web server reloaded!'))
      setSrcPath('')
      setTargetUrl('')
      setPreservePath(false)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setRdBusy(false)
    }
  }

  const removeRedirect = async (rid: string) => {
    if (!window.confirm(tx('Bu yönlendirme kuralı silinsin mi?', 'Delete this redirect rule?'))) return
    try {
      const res = await api.deleteSiteRedirect(site.id, rid)
      onSiteUpdated(res.site)
      notify(tx('Yönlendirme silindi', 'Redirect removed'))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const saveProtectedDir = async (e: React.FormEvent) => {
    e.preventDefault()
    setPdBusy(true)
    try {
      const res = await api.upsertProtectedDir(site.id, {
        path: dirPath.trim(),
        label: dirLabel.trim(),
        username: dirUser.trim(),
        password: dirPass,
      })
      onSiteUpdated(res.site)
      notify(tx(`${dirPath.trim()} dizini şifre korumasına alındı!`, `Directory ${dirPath.trim()} password protection updated!`))
      setDirUser('')
      setDirPass('')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setPdBusy(false)
    }
  }

  const removeProtectedDir = async (did: string) => {
    if (!window.confirm(tx('Bu dizindeki şifre koruması tamamen kaldırılsın mı?', 'Remove password protection from this directory?'))) return
    try {
      const res = await api.deleteProtectedDir(site.id, did)
      onSiteUpdated(res.site)
      notify(tx('Dizin koruması kaldırıldı', 'Directory protection removed'))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const removeDirUser = async (did: string, username: string) => {
    try {
      const res = await api.deleteProtectedDirUser(site.id, did, username)
      onSiteUpdated(res.site)
      notify(tx(`${username} kullanıcısı kaldırıldı`, `Removed user ${username}`))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const redirects = site.redirects || []
  const protectedDirs = site.protected_dirs || []

  return (
    <div className="space-y-5">
      <div className="flex items-center gap-2 flex-wrap">
        {canRedirects && (
          <button
            type="button"
            onClick={() => setSubTab('redirects')}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
              subTab === 'redirects'
                ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
                : 'bg-[#090d16] border-[#1e2b45] text-slate-400 hover:text-white'
            }`}
          >
            <ArrowRightLeft className="w-3.5 h-3.5" />
            {tx('Yönlendirmeler (301/302)', 'Redirects (301/302)')} ({redirects.length})
          </button>
        )}
        {canPrivacy && (
          <button
            type="button"
            onClick={() => setSubTab('privacy')}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
              subTab === 'privacy'
                ? 'bg-amber-500/15 border-amber-500/40 text-amber-300'
                : 'bg-[#090d16] border-[#1e2b45] text-slate-400 hover:text-white'
            }`}
          >
            <Lock className="w-3.5 h-3.5" />
            {tx('Dizin Koruma (.htpasswd)', 'Directory Privacy (.htpasswd)')} ({protectedDirs.length})
          </button>
        )}
      </div>

      {subTab === 'redirects' && canRedirects && (
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
          <form onSubmit={addRedirect} className="bg-[#090d16] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
            <h3 className="text-sm font-bold text-white flex items-center gap-2">
              <Plus className="w-4 h-4 text-emerald-400" />
              {tx('Yeni Yönlendirme Ekle', 'Add Redirect Rule')}
            </h3>
            <div>
              <label className="block text-xs text-slate-400 mb-1">{tx('Yönlendirme Türü', 'Redirect Type')}</label>
              <select
                value={statusCode}
                onChange={(e) => setStatusCode(Number(e.target.value) as 301 | 302)}
                className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs text-white"
              >
                <option value={301}>301 — {tx('Kalıcı (Permanent / SEO)', 'Permanent (SEO)')}</option>
                <option value={302}>302 — {tx('Geçici (Temporary)', 'Temporary')}</option>
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">{tx('Kaynak Yol', 'Source Path')}</label>
              <input
                type="text"
                required
                value={srcPath}
                onChange={(e) => setSrcPath(e.target.value)}
                placeholder="/eski-sayfa"
                className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">{tx('Hedef URL veya Yol', 'Destination URL or Path')}</label>
              <input
                type="text"
                required
                value={targetUrl}
                onChange={(e) => setTargetUrl(e.target.value)}
                placeholder="https://example.com/yeni-sayfa"
                className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
              />
            </div>
            <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
              <input
                type="checkbox"
                checked={preservePath}
                onChange={(e) => setPreservePath(e.target.checked)}
                className="rounded border-slate-600 bg-[#0f1623] text-emerald-500"
              />
              {tx('Alt yolları koru (prefix yönlendirme, ör. /blog/* → /haber/*)', 'Preserve subpaths (prefix match, e.g. /blog/* → /news/*)')}
            </label>
            <button
              type="submit"
              disabled={rdBusy}
              className="w-full py-2.5 px-4 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />
              {rdBusy ? tx('Uygulanıyor...', 'Applying...') : tx('Yönlendirme Ekle', 'Add Redirect')}
            </button>
          </form>

          <div className="lg:col-span-2 bg-[#090d16] border border-[#1e2b45] rounded-2xl overflow-hidden">
            <div className="px-5 py-3.5 border-b border-[#1a253b] text-xs font-semibold text-white">
              {tx('Aktif Yönlendirmeler', 'Active Redirects')} ({redirects.length})
            </div>
            {redirects.length === 0 ? (
              <div className="p-10 text-center text-xs text-slate-500">
                {tx('Bu site için henüz yönlendirme kuralı tanımlanmadı.', 'No redirect rules configured for this site yet.')}
              </div>
            ) : (
              <div className="divide-y divide-[#1a253b]">
                {redirects.map((rd) => (
                  <div key={rd.id} className="px-5 py-3.5 flex items-center justify-between gap-3">
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span
                          className={`px-1.5 py-0.5 rounded text-[10px] font-bold font-mono ${
                            rd.status_code === 301
                              ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
                              : 'bg-cyan-500/15 text-cyan-300 border border-cyan-500/30'
                          }`}
                        >
                          {rd.status_code}
                        </span>
                        <span className="font-mono text-xs text-white font-semibold">{rd.source_path}{rd.preserve_path ? '/*' : ''}</span>
                        <span className="text-slate-500">→</span>
                        <span className="font-mono text-xs text-emerald-300 truncate">{rd.target_url}</span>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => removeRedirect(rd.id)}
                      className="p-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 shrink-0"
                      title={tx('Sil', 'Delete')}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {subTab === 'privacy' && canPrivacy && (
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
          <form onSubmit={saveProtectedDir} className="bg-[#090d16] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
            <h3 className="text-sm font-bold text-white flex items-center gap-2">
              <ShieldCheck className="w-4 h-4 text-amber-400" />
              {tx('Dizini Şifre ile Koru', 'Password-Protect Directory')}
            </h3>
            <p className="text-[11px] text-slate-400">
              {tx(
                'Nginx, OpenLiteSpeed ve LiteSpeed Enterprise için HTTP Basic Auth (.htpasswd) koruması oluşturur veya mevcut korumalı dizine kullanıcı ekler.',
                'Creates HTTP Basic Auth (.htpasswd) protection across Nginx, OpenLiteSpeed, and LiteSpeed Enterprise, or adds a user to an existing protected path.',
              )}
            </p>
            <div>
              <label className="block text-xs text-slate-400 mb-1">{tx('Korunacak Dizin Yolu', 'Directory Path')}</label>
              <input
                type="text"
                required
                value={dirPath}
                onChange={(e) => setDirPath(e.target.value)}
                placeholder="/admin"
                className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">{tx('Uyarı Başlığı (Realm)', 'Prompt Label (Realm)')}</label>
              <input
                type="text"
                value={dirLabel}
                onChange={(e) => setDirLabel(e.target.value)}
                placeholder="Admin Area"
                className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs text-white"
              />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <label className="block text-xs text-slate-400 mb-1">{tx('Kullanıcı Adı', 'Username')}</label>
                <input
                  type="text"
                  required
                  value={dirUser}
                  onChange={(e) => setDirUser(e.target.value)}
                  placeholder="admin"
                  className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">{tx('Şifre', 'Password')}</label>
                <input
                  type="password"
                  required
                  minLength={4}
                  value={dirPass}
                  onChange={(e) => setDirPass(e.target.value)}
                  placeholder="••••••"
                  className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                />
              </div>
            </div>
            <button
              type="submit"
              disabled={pdBusy}
              className="w-full py-2.5 px-4 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-1.5"
            >
              <UserPlus className="w-3.5 h-3.5" />
              {pdBusy ? tx('Kaydediliyor...', 'Saving...') : tx('Korumayı Kaydet / Kullanıcı Ekle', 'Save Protection / Add User')}
            </button>
          </form>

          <div className="lg:col-span-2 bg-[#090d16] border border-[#1e2b45] rounded-2xl overflow-hidden">
            <div className="px-5 py-3.5 border-b border-[#1a253b] text-xs font-semibold text-white">
              {tx('Şifre Korumalı Dizinler', 'Password-Protected Directories')} ({protectedDirs.length})
            </div>
            {protectedDirs.length === 0 ? (
              <div className="p-10 text-center text-xs text-slate-500">
                {tx('Henüz şifre korumalı dizin eklenmedi.', 'No password-protected directories yet.')}
              </div>
            ) : (
              <div className="divide-y divide-[#1a253b]">
                {protectedDirs.map((pd) => (
                  <div key={pd.id} className="px-5 py-4 space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <Lock className="w-3.5 h-3.5 text-amber-400" />
                          <span className="font-mono text-xs font-bold text-white">{pd.path}</span>
                          <span className="text-[11px] text-slate-400">({pd.label})</span>
                        </div>
                      </div>
                      <button
                        type="button"
                        onClick={() => removeProtectedDir(pd.id)}
                        className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-[11px] font-medium"
                      >
                        <Trash2 className="w-3 h-3" /> {tx('Korumayı Kaldır', 'Unprotect')}
                      </button>
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {(pd.users || []).map((u) => (
                        <span
                          key={u}
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-[#0f1623] border border-[#1e2b45] text-[11px] font-mono text-cyan-300"
                        >
                          <KeyRound className="w-3 h-3 text-amber-400" />
                          {u}
                          <button
                            type="button"
                            onClick={() => removeDirUser(pd.id, u)}
                            className="text-slate-400 hover:text-rose-300 ml-0.5"
                            title={tx('Kullanıcıyı sil', 'Remove user')}
                          >
                            ×
                          </button>
                        </span>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
