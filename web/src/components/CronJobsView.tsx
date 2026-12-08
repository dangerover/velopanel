import React, { useEffect, useState } from 'react'
import {
  Clock,
  Plus,
  Play,
  Trash2,
  Power,
  Terminal,
  X,
  Globe,
  Shield,
  Pencil,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { CronJob, Site } from '../types'

interface Props {
  fixedSite?: Site
  isSiteUser?: boolean
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function CronJobsView({ fixedSite, isSiteUser, notify }: Props) {
  const { tx } = useI18n()
  const SCHEDULE_PRESETS = [
    { label: tx('Her dakika', 'Every min'), expr: '* * * * *' },
    { label: tx('Her 5 dk', 'Every 5m'), expr: '*/5 * * * *' },
    { label: tx('Her 15 dk', 'Every 15m'), expr: '*/15 * * * *' },
    { label: tx('Saatlik', 'Hourly'), expr: '0 * * * *' },
    { label: tx('Günlük 03:00', 'Daily 03:00'), expr: '0 3 * * *' },
    { label: tx('Haftalık (Pzt)', 'Weekly (Mon)'), expr: '0 4 * * 1' },
    { label: tx('Açılışta', 'On Reboot'), expr: '@reboot' },
  ]
  const [crons, setCrons] = useState<CronJob[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [filter, setFilter] = useState<string>('all') // 'all', 'root', or site_id
  const [loading, setLoading] = useState(true)
  const [runningId, setRunningId] = useState<string | null>(null)
  const [logModal, setLogModal] = useState<{ job: CronJob; log: string } | null>(null)

  // Create / Edit modal state
  const [showModal, setShowModal] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [name, setName] = useState('')
  const [siteId, setSiteId] = useState(fixedSite?.id || '')
  const [user, setUser] = useState<'www-data' | 'root'>(fixedSite ? 'www-data' : 'root')
  const [schedule, setSchedule] = useState('*/5 * * * *')
  const [command, setCommand] = useState('')
  const [saving, setSaving] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const [cRes, sRes] = await Promise.all([
        api.listCrons(fixedSite?.id),
        fixedSite ? Promise.resolve({ sites: [fixedSite] }) : api.listSites(),
      ])
      setCrons(cRes.crons || [])
      setSites(sRes.sites || [])
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [fixedSite?.id])

  const selectedSiteObj = fixedSite || sites.find((s) => s.id === siteId)

  const openCreate = () => {
    setEditingId(null)
    setName('')
    setSiteId(fixedSite?.id || '')
    setUser(fixedSite ? 'www-data' : 'root')
    setSchedule('*/5 * * * *')
    setCommand('')
    setShowModal(true)
  }

  const openEdit = (job: CronJob) => {
    setEditingId(job.id)
    setName(job.name)
    setSiteId(fixedSite?.id || job.site_id || '')
    setUser(job.user)
    setSchedule(job.schedule)
    setCommand(job.command)
    setShowModal(true)
  }

  const applySitePreset = (kind: 'laravel' | 'wordpress' | 'php' | 'curl') => {
    const s = selectedSiteObj
    if (!s) return
    const phpBin = s.php_version && s.php_version !== 'none' ? `/usr/bin/php${s.php_version}` : '/usr/bin/php8.3'
    const docRoot = `${s.root_dir}/${s.public_subdir}`
    if (kind === 'laravel') {
      setName(`${s.domain} Laravel Scheduler`)
      setSchedule('* * * * *')
      setCommand(`cd ${s.root_dir} && ${phpBin} artisan schedule:run`)
      setUser('www-data')
    } else if (kind === 'wordpress') {
      setName(`${s.domain} WP-Cron`)
      setSchedule('*/5 * * * *')
      setCommand(`${phpBin} ${docRoot}/wp-cron.php`)
      setUser('www-data')
    } else if (kind === 'php') {
      setName(`${s.domain} PHP Cron`)
      setSchedule('*/15 * * * *')
      setCommand(`${phpBin} ${docRoot}/cron.php`)
      setUser('www-data')
    } else {
      const proto = s.ssl_enabled ? 'https' : 'http'
      setName(`${s.domain} URL Cron`)
      setSchedule('*/10 * * * *')
      setCommand(`curl -fsS ${proto}://${s.domain}/cron.php`)
      setUser('www-data')
    }
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const payload = {
        name: name.trim(),
        site_id: fixedSite ? fixedSite.id : siteId,
        user,
        schedule: schedule.trim(),
        command: command.trim(),
      }
      if (editingId) {
        await api.updateCron(editingId, payload)
        notify(tx('Cron işi güncellendi ve /etc/cron.d/velopanel senkronize edildi', 'Cron job updated and synced to /etc/cron.d/velopanel'))
      } else {
        await api.createCron(payload)
        notify(tx('Cron işi oluşturuldu ve sisteme tanımlandı!', 'Cron job created and registered!'))
      }
      setShowModal(false)
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const toggleEnabled = async (job: CronJob) => {
    try {
      await api.updateCron(job.id, { enabled: !job.enabled })
      notify(job.enabled ? tx('Cron işi duraklatıldı', 'Cron job paused') : tx('Cron işi etkinleştirildi', 'Cron job enabled'))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const runNow = async (job: CronJob) => {
    setRunningId(job.id)
    try {
      const res = await api.runCronNow(job.id)
      notify(
        res.ok
          ? tx(`"${job.name}" başarıyla çalıştırıldı`, `"${job.name}" executed successfully`)
          : tx(`Çalıştırma hatası: ${res.error}`, `Execution error: ${res.error}`),
        res.ok ? 'ok' : 'err',
      )
      setLogModal({ job: res.cron, log: res.output || res.error || '' })
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setRunningId(null)
    }
  }

  const viewLog = async (job: CronJob) => {
    try {
      const res = await api.getCronLog(job.id)
      setLogModal({ job, log: res.log })
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const remove = async (job: CronJob) => {
    if (!window.confirm(tx(`"${job.name}" cron işi kalıcı olarak silinsin mi?`, `Permanently delete cron job "${job.name}"?`))) return
    try {
      await api.deleteCron(job.id)
      notify(tx('Cron işi silindi', 'Cron job deleted'))
      await load()
    } catch (err: any) {
      notify(err.message, 'err')
    }
  }

  const visibleCrons = crons.filter((c) => {
    if (fixedSite) return true
    if (filter === 'all') return true
    if (filter === 'root') return !c.site_id
    return c.site_id === filter
  })

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h2 className={`${fixedSite ? 'text-base' : 'text-xl'} font-bold text-white flex items-center gap-2`}>
            <Clock className="w-5 h-5 text-emerald-400" />
            {fixedSite
              ? `${fixedSite.domain} — ${tx('Cron İşleri', 'Cron Jobs')}`
              : tx('Cron İşleri (Root & Site Bazlı)', 'Cron Jobs (Root & Site-Scoped)')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {fixedSite
              ? tx('Bu site için zamanlanmış PHP, Laravel, WordPress veya sistem görevlerini yönetin.', 'Manage scheduled PHP, Laravel, WordPress, or URL cron tasks for this site.')
              : tx('Sunucudaki tüm sistem (root) ve site bazlı cron görevlerini /etc/cron.d/velopanel üzerinden yönetin.', 'Manage system (root) and site-scoped cron jobs synced atomically to /etc/cron.d/velopanel.')}
          </p>
        </div>
        <button
          onClick={openCreate}
          className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs sm:text-sm transition"
        >
          <Plus className="w-4 h-4" /> {tx('Yeni Cron Ekle', 'Add Cron Job')}
        </button>
      </div>

      {/* Global filter bar (only in Root CronJobs page) */}
      {!fixedSite && (
        <div className="flex items-center gap-2 flex-wrap">
          <button
            onClick={() => setFilter('all')}
            className={`px-3 py-1.5 rounded-xl text-xs font-semibold transition ${
              filter === 'all'
                ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/40'
                : 'bg-[#0f1623] text-slate-400 border border-[#1e2b45] hover:text-white'
            }`}
          >
            {tx('Tümü', 'All')} ({crons.length})
          </button>
          <button
            onClick={() => setFilter('root')}
            className={`px-3 py-1.5 rounded-xl text-xs font-semibold transition ${
              filter === 'root'
                ? 'bg-amber-500/20 text-amber-300 border border-amber-500/40'
                : 'bg-[#0f1623] text-slate-400 border border-[#1e2b45] hover:text-white'
            }`}
          >
            {tx('Sistem / Root', 'System / Root')} ({crons.filter((c) => !c.site_id).length})
          </button>
          {sites.map((s) => (
            <button
              key={s.id}
              onClick={() => setFilter(s.id)}
              className={`px-3 py-1.5 rounded-xl text-xs font-semibold transition ${
                filter === s.id
                  ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/40'
                  : 'bg-[#0f1623] text-slate-400 border border-[#1e2b45] hover:text-white'
              }`}
            >
              {s.domain} ({crons.filter((c) => c.site_id === s.id).length})
            </button>
          ))}
        </div>
      )}

      {/* List */}
      {loading ? (
        <div className="h-32 rounded-2xl bg-[#090d16] border border-[#1a253b] animate-pulse" />
      ) : visibleCrons.length === 0 ? (
        <div className="bg-[#090d16] border border-dashed border-[#24334d] rounded-2xl p-10 text-center">
          <Clock className="w-9 h-9 text-slate-600 mx-auto mb-3" />
          <div className="text-sm font-semibold text-white">{tx('Henüz cron işi eklenmemiş', 'No cron jobs added yet')}</div>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Laravel Scheduler, WordPress WP-Cron, özel PHP script veya root sistem görevleri oluşturabilirsiniz.', 'Create Laravel Scheduler, WordPress WP-Cron, custom PHP script, or root system tasks.')}
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {visibleCrons.map((job) => (
            <div
              key={job.id}
              className={`p-4 rounded-2xl border transition flex flex-col lg:flex-row lg:items-center justify-between gap-4 ${
                job.enabled
                  ? 'bg-[#090d16] border-[#1a253b]'
                  : 'bg-[#090d16]/50 border-[#151e30] opacity-65'
              }`}
            >
              <div className="min-w-0 space-y-1.5">
                <div className="flex items-center gap-2 flex-wrap">
                  <span
                    className={`w-2 h-2 rounded-full ${job.enabled ? 'bg-emerald-400' : 'bg-slate-600'}`}
                  />
                  <span className="text-sm font-bold text-white">{job.name}</span>
                  <span className="px-2 py-0.5 rounded-md bg-indigo-500/15 text-indigo-300 font-mono text-xs font-semibold">
                    {job.schedule}
                  </span>
                  <span
                    className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-mono font-semibold ${
                      job.user === 'root'
                        ? 'bg-amber-500/15 text-amber-300 border border-amber-500/30'
                        : 'bg-slate-800 text-slate-300'
                    }`}
                  >
                    {job.user === 'root' && <Shield className="w-3 h-3" />}
                    {job.user}
                  </span>
                  {!fixedSite && (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-cyan-500/10 text-cyan-300 text-[11px]">
                      <Globe className="w-3 h-3" />
                      {job.site_domain || tx('Sistem / Root', 'System / Root')}
                    </span>
                  )}
                </div>
                <div className="text-xs font-mono text-slate-400 break-all bg-[#0c1220] px-3 py-1.5 rounded-lg border border-[#162035]">
                  {job.command}
                </div>
                {job.last_run_at && (
                  <div className="text-[11px] text-slate-500 flex items-center gap-2">
                    <span>{tx('Son test', 'Last run')}: {job.last_run_at}</span>
                    <span className={job.last_status === 'ok' ? 'text-emerald-400' : 'text-rose-400'}>
                      • {job.last_status === 'ok' ? tx('Başarılı', 'Success') : tx('Hatalı', 'Failed')}
                    </span>
                  </div>
                )}
              </div>

              <div className="flex items-center gap-1.5 shrink-0 flex-wrap">
                <button
                  onClick={() => runNow(job)}
                  disabled={runningId === job.id}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-semibold transition"
                  title={tx('Şimdi Çalıştır (Test)', 'Run Now (Test)')}
                >
                  <Play className="w-3.5 h-3.5" />
                  {runningId === job.id ? tx('Çalışıyor...', 'Running...') : tx('Çalıştır', 'Run')}
                </button>
                <button
                  onClick={() => viewLog(job)}
                  className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 text-xs"
                  title={tx('Logları Gör', 'View Logs')}
                >
                  <Terminal className="w-3.5 h-3.5" /> Log
                </button>
                <button
                  onClick={() => toggleEnabled(job)}
                  className={`p-2 rounded-xl transition ${
                    job.enabled
                      ? 'bg-[#161f30] hover:bg-amber-500/20 text-emerald-400 hover:text-amber-300'
                      : 'bg-[#161f30] hover:bg-emerald-500/20 text-slate-500 hover:text-emerald-300'
                  }`}
                  title={job.enabled ? tx('Duraklat', 'Pause') : tx('Etkinleştir', 'Enable')}
                >
                  <Power className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => openEdit(job)}
                  className="p-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-slate-300"
                  title={tx('Düzenle', 'Edit')}
                >
                  <Pencil className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => remove(job)}
                  className="p-2 rounded-xl bg-[#161f30] hover:bg-rose-500/20 text-slate-400 hover:text-rose-300"
                  title={tx('Sil', 'Delete')}
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Create / Edit Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-xl shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-[#1e2b45]">
              <h3 className="text-base font-bold text-white">
                {editingId ? tx('Cron İşini Düzenle', 'Edit Cron Job') : tx('Yeni Cron İşi Oluştur', 'Create Cron Job')}
              </h3>
              <button onClick={() => setShowModal(false)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <form onSubmit={submit} className="p-6 space-y-4 max-h-[82vh] overflow-y-auto">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Görev Adı', 'Task Name')}</label>
                  <input
                    type="text"
                    required
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder={tx('Örn: Laravel Queue / Yedekleme', 'e.g. Laravel Queue / Backup')}
                    className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Çalıştırma Kullanıcısı', 'Run As User')}</label>
                  <select
                    value={isSiteUser ? 'www-data' : user}
                    disabled={isSiteUser}
                    onChange={(e) => setUser(e.target.value as 'www-data' | 'root')}
                    className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white disabled:opacity-70"
                  >
                    <option value="www-data">{tx('www-data (Site Kullanıcısı — Önerilen)', 'www-data (Site User — Recommended)')}</option>
                    {!isSiteUser && <option value="root">{tx('root (Tam Sistem Yetkisi)', 'root (Full System Privileges)')}</option>}
                  </select>
                </div>
              </div>

              {!fixedSite && (
                <div>
                  <label className="block text-xs font-medium text-slate-400 mb-1.5">
                    {tx('Kapsam (Sistem / Root veya Site Bazlı)', 'Scope (System / Root or Site-Scoped)')}
                  </label>
                  <select
                    value={siteId}
                    onChange={(e) => {
                      setSiteId(e.target.value)
                      if (e.target.value && !editingId) setUser('www-data')
                      if (!e.target.value && !editingId) setUser('root')
                    }}
                    className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
                  >
                    <option value="">{tx('Sistem / Root (Genel — Siteye Bağlı Değil)', 'System / Root (Global — Not tied to a site)')}</option>
                    {sites.map((s) => (
                      <option key={s.id} value={s.id}>
                        Site: {s.domain} (PHP {s.php_version})
                      </option>
                    ))}
                  </select>
                </div>
              )}

              {/* Quick Site Script Presets */}
              {selectedSiteObj && (
                <div className="p-3 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2">
                  <div className="text-[11px] font-semibold text-emerald-300 flex items-center gap-1.5">
                    <Sparkles className="w-3.5 h-3.5" /> {tx(`${selectedSiteObj.domain} için Hazır Şablonlar`, `Quick Templates for ${selectedSiteObj.domain}`)}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    <button
                      type="button"
                      onClick={() => applySitePreset('laravel')}
                      className="px-2.5 py-1 rounded-lg bg-[#161f30] hover:bg-emerald-500/20 text-xs text-slate-200 hover:text-emerald-300 transition"
                    >
                      Laravel Scheduler
                    </button>
                    <button
                      type="button"
                      onClick={() => applySitePreset('wordpress')}
                      className="px-2.5 py-1 rounded-lg bg-[#161f30] hover:bg-emerald-500/20 text-xs text-slate-200 hover:text-emerald-300 transition"
                    >
                      WordPress WP-Cron
                    </button>
                    <button
                      type="button"
                      onClick={() => applySitePreset('php')}
                      className="px-2.5 py-1 rounded-lg bg-[#161f30] hover:bg-emerald-500/20 text-xs text-slate-200 hover:text-emerald-300 transition"
                    >
                      PHP Script (cron.php)
                    </button>
                    <button
                      type="button"
                      onClick={() => applySitePreset('curl')}
                      className="px-2.5 py-1 rounded-lg bg-[#161f30] hover:bg-emerald-500/20 text-xs text-slate-200 hover:text-emerald-300 transition"
                    >
                      {tx('URL Tetikle (curl)', 'Trigger URL (curl)')}
                    </button>
                  </div>
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">
                  {tx('Zamanlama (Cron İfadesi: dk saat gün ay hafta)', 'Schedule (Cron Expression: min hour day month weekday)')}
                </label>
                <input
                  type="text"
                  required
                  value={schedule}
                  onChange={(e) => setSchedule(e.target.value)}
                  placeholder="*/5 * * * *"
                  className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-emerald-300"
                />
                <div className="flex flex-wrap gap-1.5 mt-2">
                  {SCHEDULE_PRESETS.map((p) => (
                    <button
                      type="button"
                      key={p.expr}
                      onClick={() => setSchedule(p.expr)}
                      className={`px-2 py-1 rounded-lg text-[11px] border transition ${
                        schedule === p.expr
                          ? 'bg-indigo-500/20 border-indigo-500/40 text-indigo-200'
                          : 'bg-[#090d16] border-[#1e2b45] text-slate-400 hover:text-white'
                      }`}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Komut', 'Command')}</label>
                <input
                  type="text"
                  required
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  placeholder="/usr/bin/php8.3 /var/www/site.com/public_html/cron.php"
                  className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                />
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
                  {saving ? tx('Kaydediliyor...', 'Saving...') : editingId ? tx('Güncelle', 'Update') : tx('Cron İşini Kaydet', 'Save Cron Job')}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Log Viewer Modal */}
      {logModal && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl w-full max-w-2xl shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-5 py-3.5 border-b border-[#1e2b45]">
              <div className="text-sm font-bold text-white flex items-center gap-2">
                <Terminal className="w-4 h-4 text-emerald-400" /> {logModal.job.name} — {tx('Çıktı / Log', 'Output / Log')}
              </div>
              <button onClick={() => setLogModal(null)} className="text-slate-400 hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <pre className="p-4 bg-[#070a12] text-slate-200 font-mono text-xs leading-relaxed max-h-[65vh] overflow-auto whitespace-pre-wrap">
              {logModal.log || tx('(Çıktı yok)', '(No output)')}
            </pre>
          </div>
        </div>
      )}
    </div>
  )
}
