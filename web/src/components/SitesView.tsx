import React, { useEffect, useState } from 'react'
import {
  Globe,
  Plus,
  ShieldCheck,
  ShieldAlert,
  Code2,
  ExternalLink,
  Trash2,
  X,
  Copy,
  Check,
  Settings,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { Site } from '../types'

interface Props {
  onSelectSite: (site: Site) => void
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const PRESETS = [
  { id: 'php', label: 'Genel PHP Script', desc: 'Standart PHP uygulamaları (/public_html)', pub: 'public_html' },
  { id: 'wordpress', label: 'WordPress', desc: 'WP kuralları + güvenlik + 1-tık kurulum', pub: 'public_html' },
  { id: 'laravel', label: 'Laravel / Symfony', desc: 'Modern MVC yönlendirme (/public)', pub: 'public' },
  { id: 'mvc', label: 'CodeIgniter / Özel MVC', desc: 'Front-controller index.php routing', pub: 'public_html' },
  { id: 'static', label: 'Statik HTML / SPA', desc: 'PHP olmadan yüksek hızlı statik yayın', pub: 'public_html' },
]

const PHP_VERSIONS = ['8.4', '8.3', '8.2', '8.1', '7.4']

export function SitesView({ onSelectSite, notify }: Props) {
  const { tx } = useI18n()
  const [sites, setSites] = useState<Site[]>([])
  const [loading, setLoading] = useState(true)
  const [showModal, setShowModal] = useState(false)
  const [createdDb, setCreatedDb] = useState<{ name: string; username: string; password: string; host: string } | null>(null)
  const [createdUser, setCreatedUser] = useState<{ username: string; password: string; domain: string } | null>(null)
  const [copied, setCopied] = useState(false)

  // Form
  const [domain, setDomain] = useState('')
  const [includeWWW, setIncludeWWW] = useState(true)
  const [preset, setPreset] = useState('php')
  const [phpVer, setPhpVer] = useState('8.3')
  const [pubDir, setPubDir] = useState('public_html')
  const [createDb, setCreateDb] = useState(true)
  const [createPanelUser, setCreatePanelUser] = useState(true)
  const [installWP, setInstallWP] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const res = await api.listSites()
      setSites(res.sites || [])
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const onPresetChange = (p: string) => {
    setPreset(p)
    const found = PRESETS.find((x) => x.id === p)
    if (found) setPubDir(found.pub)
    if (p !== 'wordpress') setInstallWP(false)
  }

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    try {
      const res = await api.createSite({
        domain: domain.trim().toLowerCase(),
        include_www: includeWWW,
        php_version: preset === 'static' ? 'none' : phpVer,
        preset,
        public_subdir: pubDir,
        create_database: createDb,
        create_panel_user: createPanelUser,
        install_wordpress: installWP,
      })
      notify(`${res.site.domain} başarıyla oluşturuldu!`)
      setShowModal(false)
      setDomain('')
      if (res.database) {
        setCreatedDb(res.database)
      }
      if (res.panel_user) {
        setCreatedUser({ ...res.panel_user, domain: res.site.domain })
      }
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async (site: Site, e: React.MouseEvent) => {
    e.stopPropagation()
    const delFiles = window.confirm(
      `"${site.domain}" sitesini silmek istiyor musunuz?\n\nTamam'a basarsanız Nginx yapılandırması ve site dosyaları (/var/www/${site.domain}) tamamen silinir.`,
    )
    if (!delFiles) return
    try {
      await api.deleteSite(site.id, true)
      notify(`${site.domain} silindi`)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const copyDbInfo = () => {
    if (!createdDb) return
    navigator.clipboard.writeText(
      `Host: ${createdDb.host}\nVeritabanı: ${createdDb.name}\nKullanıcı: ${createdDb.username}\nŞifre: ${createdDb.password}`,
    )
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h2 className="text-xl font-bold text-white">{tx('Siteler & Domainler', 'Sites & Domains')}</h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Nginx / OpenLiteSpeed / LiteSpeed + Multi-PHP sanal sunucularınızı tek panelden yönetin', 'Manage Nginx / OpenLiteSpeed / LiteSpeed + Multi-PHP virtual hosts from one panel')}
          </p>
        </div>
        <button
          onClick={() => setShowModal(true)}
          className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition shadow-lg shadow-emerald-500/20"
        >
          <Plus className="w-4 h-4" /> {tx('Yeni Site Oluştur', 'Create New Site')}
        </button>
      </div>

      {/* Created DB Credential Banner */}
      {createdDb && (
        <div className="bg-emerald-500/10 border border-emerald-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1 text-sm">
            <div className="font-semibold text-emerald-300">
              Otomatik Veritabanı Oluşturuldu (Bu şifre yalnızca bir kez gösterilir)
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Host: <b>{createdDb.host}</b></span>
              <span>DB: <b>{createdDb.name}</b></span>
              <span>Kullanıcı: <b>{createdDb.username}</b></span>
              <span>Şifre: <b className="text-emerald-300">{createdDb.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={copyDbInfo}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 text-xs font-medium"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? 'Kopyalandı' : 'Bilgileri Kopyala'}
            </button>
            <button
              onClick={() => setCreatedDb(null)}
              className="p-1.5 text-slate-400 hover:text-white"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* Created Panel User Credential Banner */}
      {createdUser && (
        <div className="bg-cyan-500/10 border border-cyan-500/30 rounded-2xl p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1 text-sm">
            <div className="font-semibold text-cyan-300">
              Site Müşteri Paneli Hesabı Oluşturuldu ({createdUser.domain})
            </div>
            <div className="font-mono text-xs text-slate-200 flex flex-wrap gap-x-4 gap-y-1">
              <span>Adres: <b>{window.location.origin}</b></span>
              <span>Kullanıcı: <b>{createdUser.username}</b></span>
              <span>Şifre: <b className="text-cyan-300">{createdUser.password}</b></span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => {
                navigator.clipboard.writeText(
                  `Panel: ${window.location.origin}\nSite: ${createdUser.domain}\nKullanıcı: ${createdUser.username}\nŞifre: ${createdUser.password}`,
                )
                notify('Panel giriş bilgileri kopyalandı')
              }}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-cyan-500/20 hover:bg-cyan-500/30 text-cyan-200 text-xs font-medium"
            >
              <Copy className="w-3.5 h-3.5" /> Kopyala
            </button>
            <button onClick={() => setCreatedUser(null)} className="p-1.5 text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* Sites Grid */}
      {loading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4 animate-pulse">
          {[1, 2].map((i) => (
            <div key={i} className="h-36 rounded-2xl bg-[#0f1623] border border-[#1e2b45]" />
          ))}
        </div>
      ) : sites.length === 0 ? (
        <div className="bg-[#0f1623] border border-dashed border-[#24334d] rounded-2xl p-12 text-center">
          <Globe className="w-10 h-10 text-slate-600 mx-auto mb-3" />
          <h3 className="text-base font-semibold text-white">Henüz hiç site eklenmemiş</h3>
          <p className="text-sm text-slate-400 mt-1 max-w-md mx-auto">
            İlk PHP sitenizi, WordPress kurulumunuzu veya Laravel projenizi birkaç saniyede oluşturun.
          </p>
          <button
            onClick={() => setShowModal(true)}
            className="mt-5 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition"
          >
            <Plus className="w-4 h-4" /> İlk Siteyi Oluştur
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {sites.map((site) => (
            <div
              key={site.id}
              onClick={() => onSelectSite(site)}
              className="group cursor-pointer bg-[#0f1623] hover:bg-[#131c2e] border border-[#1e2b45] hover:border-emerald-500/40 rounded-2xl p-5 transition flex flex-col justify-between gap-4"
            >
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="w-2 h-2 rounded-full bg-emerald-400 shrink-0" />
                    <h3 className="text-base font-bold text-white truncate group-hover:text-emerald-300 transition">
                      {site.domain}
                    </h3>
                  </div>
                  <div className="text-xs text-slate-500 font-mono mt-1 truncate">
                    {site.root_dir}/{site.public_subdir}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <a
                    href={`${site.ssl_enabled ? 'https' : 'http'}://${site.domain}`}
                    target="_blank"
                    rel="noreferrer"
                    onClick={(e) => e.stopPropagation()}
                    className="p-2 rounded-lg bg-[#161f30] hover:bg-[#22304a] text-slate-300 transition"
                    title="Siteyi Aç"
                  >
                    <ExternalLink className="w-3.5 h-3.5" />
                  </a>
                  <button
                    onClick={(e) => handleDelete(site, e)}
                    className="p-2 rounded-lg bg-[#161f30] hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition"
                    title="Siteyi Sil"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>

              <div className="flex items-center justify-between flex-wrap gap-2 pt-3 border-t border-[#1a253b]">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="inline-flex items-center gap-1 text-xs font-semibold px-2.5 py-1 rounded-lg bg-indigo-500/15 text-indigo-300 border border-indigo-500/25">
                    <Code2 className="w-3.5 h-3.5" />
                    {site.php_version === 'none' ? 'Statik' : `PHP ${site.php_version}`}
                  </span>
                  <span className="text-xs px-2.5 py-1 rounded-lg bg-slate-800/80 text-slate-300 capitalize">
                    {site.preset}
                  </span>
                  {site.ssl_enabled ? (
                    <span className="inline-flex items-center gap-1 text-xs font-medium px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-300 border border-emerald-500/25">
                      <ShieldCheck className="w-3.5 h-3.5" /> HTTPS
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 text-xs px-2.5 py-1 rounded-lg bg-amber-500/10 text-amber-300 border border-amber-500/20">
                      <ShieldAlert className="w-3.5 h-3.5" /> SSL Yok
                    </span>
                  )}
                </div>

                <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-400 group-hover:translate-x-0.5 transition">
                  <Settings className="w-3.5 h-3.5" /> Yönet
                </span>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Create Site Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-lg shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">Yeni PHP Sitesi Oluştur</h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={handleCreate} className="p-6 space-y-4 max-h-[82vh] overflow-y-auto">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">Alan Adı (Domain)</label>
                <input
                  type="text"
                  required
                  placeholder="ornekdomain.com"
                  value={domain}
                  onChange={(e) => setDomain(e.target.value)}
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white focus:outline-none focus:border-emerald-500"
                />
                <label className="inline-flex items-center gap-2 mt-2 text-xs text-slate-400 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={includeWWW}
                    onChange={(e) => setIncludeWWW(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                  />
                  www.{domain || 'ornekdomain.com'} alias olarak eklensin
                </label>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">Script / Framework Türü</label>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  {PRESETS.map((p) => (
                    <button
                      type="button"
                      key={p.id}
                      onClick={() => onPresetChange(p.id)}
                      className={`text-left p-3 rounded-xl border transition ${
                        preset === p.id
                          ? 'bg-emerald-500/10 border-emerald-500/50 text-white'
                          : 'bg-[#090d16] border-[#1e2b45] text-slate-300 hover:border-slate-600'
                      }`}
                    >
                      <div className="text-xs font-semibold">{p.label}</div>
                      <div className="text-[11px] text-slate-500 mt-0.5">{p.desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">PHP Sürümü</label>
                  <select
                    value={phpVer}
                    disabled={preset === 'static'}
                    onChange={(e) => setPhpVer(e.target.value)}
                    className="w-full px-3 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white focus:outline-none focus:border-emerald-500 disabled:opacity-50"
                  >
                    {PHP_VERSIONS.map((v) => (
                      <option key={v} value={v}>
                        PHP {v} {v === '8.3' ? '(Önerilen)' : ''}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">Document Root Alt Dizini</label>
                  <input
                    type="text"
                    value={pubDir}
                    onChange={(e) => setPubDir(e.target.value)}
                    className="w-full px-3 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white font-mono focus:outline-none focus:border-emerald-500"
                  />
                </div>
              </div>

              <div className="space-y-2 pt-2 border-t border-[#1e2b45]">
                <label className="flex items-center gap-2.5 text-sm text-slate-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createDb}
                    onChange={(e) => setCreateDb(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                  />
                  Otomatik MariaDB veritabanı & kullanıcı oluştur
                </label>

                <label className="flex items-center gap-2.5 text-sm text-cyan-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createPanelUser}
                    onChange={(e) => setCreatePanelUser(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-cyan-500"
                  />
                  Bu site için otomatik müşteri paneli hesabı oluştur (Site bazlı yetki)
                </label>

                {preset === 'wordpress' && (
                  <label className="flex items-center gap-2.5 text-sm text-emerald-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={installWP}
                      onChange={(e) => setInstallWP(e.target.checked)}
                      className="rounded border-slate-600 bg-slate-900 text-emerald-500"
                    />
                    WordPress son sürümü otomatik indir ve kur
                  </label>
                )}
              </div>

              <div className="flex items-center justify-end gap-2 pt-3">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="px-4 py-2 rounded-xl bg-[#161f30] text-sm text-slate-300 hover:bg-[#1f2c44]"
                >
                  İptal
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="px-5 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  {submitting ? 'Oluşturuluyor...' : 'Siteyi Oluştur'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
