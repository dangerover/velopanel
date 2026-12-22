import React, { useEffect, useState } from 'react'
import {
  Users,
  Plus,
  KeyRound,
  Trash2,
  Copy,
  Check,
  X,
  Power,
  Shield,
  Pencil,
  Eye,
  EyeOff,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { PanelUser, Site, SitePermissions } from '../types'

interface Props {
  fixedSite?: Site
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const DEFAULT_PERMS: SitePermissions = {
  php: true, mail:true, node:true,
  ssl: true,
  files: true,
  databases: true,
  ftp: true,
  crons: true,
  logs: true,
  vhost: false,
  dns: true,
  backups: true,
}

export function PanelUsersView({ fixedSite, notify }: Props) {
  const { tx } = useI18n()
  const PERM_LABELS: { key: keyof SitePermissions; label: string; desc: string }[] = [
    { key: 'files', label: tx('Dosya Yöneticisi', 'File Manager'), desc: tx('Dosya yükleme, zip çıkarma, kod editörü, WordPress kurulumu', 'Upload, zip extract, code editor, WordPress install') },
    { key: 'databases', label: tx('Veritabanları & phpMyAdmin', 'Databases & phpMyAdmin'), desc: tx('MariaDB DB/kullanıcı oluşturma, şifre değiştirme, SQL indirme', 'Create MariaDB DB/users, change password, export SQL') },
    { key: 'ftp', label: tx('FTP Hesapları', 'FTP Accounts'), desc: tx('Bu site için FTP hesabı oluşturma ve şifre değiştirme', 'Create FTP accounts & change passwords for this site') },
    { key: 'dns', label: tx('DNS Kayıtları', 'DNS Records'), desc: tx('Bu domain için BIND9 DNS bölgesi ve kayıt yönetimi', 'Manage BIND9 DNS zone & records for this domain') },
    { key: 'backups', label: tx('Yedekleme & Geri Yükleme', 'Backups & Restore'), desc: tx('Site dosyaları ve veritabanı yedeklerini alma, indirme ve geri yükleme', 'Create, download, and restore site files & DB backups') },
    { key: 'crons', label: tx('Cron İşleri', 'Cron Jobs'), desc: tx('Site kullanıcısıyla çalışan zamanlanmış işler', 'Tasks running as the site user') },
    { key: 'ssl', label: 'SSL / HTTPS', desc: tx("Let's Encrypt SSL kurulumu/yenileme ve HTTPS zorlama", "Issue/renew Let's Encrypt SSL & Force HTTPS") },
    { key: 'node', label: 'Node.js', desc: tx('Node.js uygulamaları','Node.js applications') },
    { key: 'mail', label: tx('E-posta','Mail'), desc: tx('Posta kutuları ve yönlendirmeler','Mailboxes and forwarding') },
    { key: 'php', label: tx('PHP & Site Ayarları', 'PHP & Site Settings'), desc: tx('PHP sürümü, preset, LSCache ve alias yönetimi', 'Switch PHP version, preset, LSCache, aliases') },
    { key: 'logs', label: tx('Site Logları', 'Site Logs'), desc: tx('Bu siteye ait Access & Error loglarını görüntüleme', 'View Access & Error logs for this site') },
    { key: 'vhost', label: tx('VHost Config (Gelişmiş)', 'VHost Config (Advanced)'), desc: tx('LiteSpeed/OpenLiteSpeed/Nginx vhost dosyasını düzenleme', 'Edit LiteSpeed/OpenLiteSpeed/Nginx vhost config') },
  ]
  const [users, setUsers] = useState<PanelUser[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [showModal, setShowModal] = useState(false)
  const [editing, setEditing] = useState<PanelUser | null>(null)
  const [credBanner, setCredBanner] = useState<{ url: string; username: string; password: string; domain: string } | null>(
    null,
  )
  const [copied, setCopied] = useState(false)

  // Form
  const [siteId, setSiteId] = useState(fixedSite?.id || '')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [showPass, setShowPass] = useState(true)
  const [perms, setPerms] = useState<SitePermissions>({ ...DEFAULT_PERMS })
  const [saving, setSaving] = useState(false)

  const genPassword = () => {
    const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%'
    const arr = new Uint32Array(14)
    crypto.getRandomValues(arr)
    setPassword(Array.from(arr, (n) => chars[n % chars.length]).join(''))
    setShowPass(true)
  }

  const load = async () => {
    try {
      const [uRes, sRes] = await Promise.all([
        api.listPanelUsers(fixedSite?.id),
        fixedSite ? Promise.resolve({ sites: [fixedSite] }) : api.listSites(),
      ])
      setUsers(uRes.users || [])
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
    setEditing(null)
    setSiteId(defSite?.id || '')
    setUsername(defSite ? defSite.domain.replace(/[^a-z0-9]/gi, '').slice(0, 14) : '')
    setPassword('')
    setPerms({ ...DEFAULT_PERMS })
    setShowModal(true)
  }

  const openEdit = (u: PanelUser) => {
    setEditing(u)
    setSiteId(u.site_id)
    setUsername(u.username)
    setPassword('')
    setPerms({ node:u.permissions.php, mail:true, ...u.permissions })
    setShowModal(true)
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    const panelUrl = typeof window !== 'undefined' ? window.location.origin : ''
    try {
      if (editing) {
        const res = await api.updatePanelUser(editing.id, {
          password: password.trim() || undefined,
          permissions: perms,
        })
        if (res.password) {
          setCredBanner({ url: panelUrl, username: res.user.username, password: res.password, domain: res.user.site_domain })
        }
        notify(tx(`${res.user.username} yetkileri güncellendi!`, `${res.user.username} permissions updated!`))
      } else {
        const res = await api.createPanelUser({
          username: username.trim(),
          password: password.trim() || undefined,
          site_id: fixedSite ? fixedSite.id : siteId,
          permissions: perms,
        })
        setCredBanner({
          url: panelUrl,
          username: res.user.username,
          password: res.password,
          domain: res.user.site_domain,
        })
        notify(tx(`${res.user.username} site panel kullanıcısı oluşturuldu!`, `Site panel user ${res.user.username} created!`))
      }
      setShowModal(false)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const toggleActive = async (u: PanelUser) => {
    try {
      await api.updatePanelUser(u.id, { active: !u.active })
      notify(u.active ? tx(`${u.username} pasif yapıldı`, `${u.username} suspended`) : tx(`${u.username} aktif edildi`, `${u.username} activated`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const resetPass = async (u: PanelUser) => {
    const custom = window.prompt(
      tx(`"${u.username}" için yeni panel şifresi girin (en az 6 karakter):`, `Enter a new panel password for "${u.username}" (min 6 characters):`),
      '',
    )
    if (!custom || !custom.trim()) return
    try {
      const res = await api.updatePanelUser(u.id, { password: custom.trim() })
      setCredBanner({
        url: window.location.origin,
        username: u.username,
        password: res.password || custom.trim(),
        domain: u.site_domain,
      })
      notify(tx(`${u.username} şifresi güncellendi`, `${u.username} password updated`))
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const remove = async (u: PanelUser) => {
    if (!window.confirm(tx(`"${u.username}" panel kullanıcısı silinsin mi?`, `Delete panel user "${u.username}"?`))) return
    try {
      await api.deletePanelUser(u.id)
      notify(tx(`${u.username} silindi`, `${u.username} deleted`))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyCreds = () => {
    if (!credBanner) return
    navigator.clipboard.writeText(
      tx(
        `Site Paneli Adresi: ${credBanner.url}\nSite: ${credBanner.domain}\nKullanıcı Adı: ${credBanner.username}\nŞifre: ${credBanner.password}`,
        `Site Panel URL: ${credBanner.url}\nSite: ${credBanner.domain}\nUsername: ${credBanner.username}\nPassword: ${credBanner.password}`,
      ),
    )
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h2 className={`${fixedSite ? 'text-base' : 'text-xl'} font-bold text-white flex items-center gap-2`}>
            <Users className="w-5 h-5 text-emerald-400" />
            {fixedSite
              ? `${fixedSite.domain} — ${tx('Site Panel Hesapları', 'Site Panel Accounts')}`
              : tx('Site Panel Kullanıcıları (Müşteri Hesapları)', 'Site Panel Users (Customer Accounts)')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Root dışında yalnızca kendi sitesine ve izin verilen modüllere erişebilen müşteri paneli hesapları oluşturun.', 'Create customer accounts scoped strictly to their own site and permitted modules.')}
          </p>
        </div>
        <button
          onClick={openCreate}
          disabled={!fixedSite && sites.length === 0}
          className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-45 text-slate-950 font-semibold text-xs sm:text-sm transition"
        >
          <Plus className="w-4 h-4" /> {tx('Yeni Panel Kullanıcısı', 'New Panel User')}
        </button>
      </div>

      {credBanner && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="text-xs font-semibold text-emerald-300">
              {tx('Site Müşteri Paneli Giriş Bilgileri', 'Site Customer Panel Credentials')} ({credBanner.domain})
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Panel: <b>{credBanner.url}</b></span>
              <span>{tx('FTP hesaplarını ayrıca oluşturun.', 'Create FTP accounts separately.')}</span>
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
              {copied ? tx('Kopyalandı', 'Copied') : tx('Bilgileri Kopyala', 'Copy Credentials')}
            </button>
            <button onClick={() => setCredBanner(null)} className="text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {users.length === 0 ? (
        <div className="bg-[#090d16] border border-dashed border-[#24334d] rounded-2xl p-10 text-center">
          <Shield className="w-9 h-9 text-slate-600 mx-auto mb-3" />
          <div className="text-sm font-semibold text-white">{tx('Henüz site panel kullanıcısı yok', 'No site panel users yet')}</div>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Bir site için kullanıcı adı ve şifre tanımladığınızda müşteri aynı panel adresinden yalnızca kendi sitesine giriş yapabilir.', 'When you assign a username and password for a site, the customer can sign in at the same panel URL and access only their own site.')}
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {users.map((u) => {
            const activePerms = PERM_LABELS.filter((p) => u.permissions[p.key])
            return (
              <div
                key={u.id}
                className={`p-4 rounded-2xl border transition flex flex-col lg:flex-row lg:items-center justify-between gap-4 ${
                  u.active ? 'bg-[#090d16] border-[#1a253b]' : 'bg-[#090d16]/50 border-[#151e30] opacity-60'
                }`}
              >
                <div className="space-y-2">
                  <div className="flex items-center gap-2.5 flex-wrap">
                    <span className={`w-2 h-2 rounded-full ${u.active ? 'bg-emerald-400' : 'bg-rose-500'}`} />
                    <span className="font-mono font-bold text-sm text-white">{u.username}</span>
                    {!fixedSite && (
                      <span className="px-2 py-0.5 rounded-md bg-cyan-500/15 text-cyan-300 text-xs font-medium">
                        {u.site_domain}
                      </span>
                    )}
                    <span
                      className={`text-[10px] px-2 py-0.5 rounded-full font-semibold ${
                        u.active ? 'bg-emerald-500/15 text-emerald-300' : 'bg-rose-500/15 text-rose-300'
                      }`}
                    >
                      {u.active ? tx('Aktif', 'Active') : tx('Askıda', 'Suspended')}
                    </span>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {activePerms.map((p) => (
                      <span
                        key={p.key}
                        className="text-[10px] px-2 py-0.5 rounded bg-[#131c2e] border border-[#1e2b45] text-slate-300"
                      >
                        {p.label}
                      </span>
                    ))}
                  </div>
                </div>

                <div className="flex items-center gap-1.5 shrink-0 flex-wrap">
                  <button
                    onClick={() => openEdit(u)}
                    className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-200 font-medium"
                  >
                    <Pencil className="w-3.5 h-3.5 text-emerald-400" /> {tx('Yetkiler', 'Permissions')}
                  </button>
                  <button
                    onClick={() => resetPass(u)}
                    className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-200 font-medium"
                  >
                    <KeyRound className="w-3.5 h-3.5 text-amber-400" /> {tx('Şifre', 'Password')}
                  </button>
                  <button
                    onClick={() => toggleActive(u)}
                    className="p-2 rounded-xl bg-[#161f30] hover:bg-amber-500/20 text-slate-300"
                    title={u.active ? tx('Askıya Al', 'Suspend') : tx('Aktifleştir', 'Activate')}
                  >
                    <Power className="w-3.5 h-3.5" />
                  </button>
                  <button
                    onClick={() => remove(u)}
                    className="p-2 rounded-xl bg-[#161f30] hover:bg-rose-500/20 text-slate-400 hover:text-rose-300"
                    title={tx('Sil', 'Delete')}
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Create / Edit Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-lg shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">
                {editing ? `${tx('Yetkileri Düzenle', 'Edit Permissions')} — ${editing.username}` : tx('Yeni Site Panel Kullanıcısı', 'New Site Panel User')}
              </h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={submit} className="p-6 space-y-4 max-h-[82vh] overflow-y-auto">
              {!editing && !fixedSite && (
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Bağlı Site', 'Assigned Site')}</label>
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

              {!editing && (
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Panel Kullanıcı Adı', 'Panel Username')}</label>
                  <input
                    type="text"
                    required
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="siteuser"
                    className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {editing
                    ? tx('Yeni Şifre (Değiştirmek istemiyorsanız boş bırakın)', 'New Password (Leave blank to keep unchanged)')
                    : tx('Şifre Belirle (En az 6 karakter — boş bırakılırsa otomatik üretilir)', 'Set Password (Min 6 chars — auto-generated if blank)')}
                </label>
                <div className="flex gap-2">
                  <div className="relative flex-1">
                    <input
                      type={showPass ? 'text' : 'password'}
                      minLength={password.trim() ? 6 : undefined}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder={editing ? tx('Değiştirmek için yeni şifre girin...', 'Enter new password to change...') : tx('Şifre yazın veya Üret butonuna tıklayın...', 'Type a password or click Generate...')}
                      className="w-full pl-3.5 pr-10 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white focus:outline-none focus:border-emerald-500"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPass((v) => !v)}
                      className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                      title={showPass ? tx('Gizle', 'Hide') : tx('Göster', 'Show')}
                    >
                      {showPass ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                    </button>
                  </div>
                  <button
                    type="button"
                    onClick={genPassword}
                    className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-300 text-xs font-semibold shrink-0 transition"
                  >
                    <Sparkles className="w-3.5 h-3.5" /> {tx('Üret', 'Generate')}
                  </button>
                </div>
                {password.trim().length > 0 && password.trim().length < 6 && (
                  <p className="text-[11px] text-amber-300 mt-1">
                    {tx('Şifre en az 6 karakter olmalıdır.', 'Password must be at least 6 characters.')}
                  </p>
                )}
              </div>

              <div className="space-y-2 pt-2 border-t border-[#1a253b]">
                <div className="text-xs font-semibold text-white">{tx('Site Bazlı Yetkiler', 'Site Permissions')}</div>
                <div className="grid grid-cols-1 gap-2">
                  {PERM_LABELS.map((p) => (
                    <label
                      key={p.key}
                      className="flex items-start gap-2.5 p-2.5 rounded-xl bg-[#090d16] border border-[#1a253b] cursor-pointer hover:border-emerald-500/35"
                    >
                      <input
                        type="checkbox"
                        checked={perms[p.key]}
                        onChange={(e) => setPerms({ ...perms, [p.key]: e.target.checked })}
                        className="mt-0.5 rounded border-slate-600 bg-slate-900 text-emerald-500"
                      />
                      <div>
                        <div className="text-xs font-semibold text-slate-100">{p.label}</div>
                        <div className="text-[11px] text-slate-500">{p.desc}</div>
                      </div>
                    </label>
                  ))}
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
                  disabled={saving}
                  className="px-5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
                >
                  {saving ? tx('Kaydediliyor...', 'Saving...') : editing ? tx('Yetkileri Kaydet', 'Save Permissions') : tx('Kullanıcı Oluştur', 'Create User')}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
