import React, { useEffect, useState } from 'react'
import {
  Archive,
  Download,
  RotateCcw,
  Trash2,
  Plus,
  RefreshCw,
  HardDrive,
  Clock,
  Save,
  Play,
  Database,
  FolderArchive,
  FileCode2,
  Server,
  Globe,
  X,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { BackupRecord, BackupScheduleConfig, BackupStorageStats, Site } from '../types'

interface Props {
  isAdmin?: boolean
  siteId?: string
  siteDomain?: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

function fmtSize(bytes: number) {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : 2)} ${units[i]}`
}

export function BackupsView({ isAdmin = true, siteId, siteDomain, notify }: Props) {
  const { tx } = useI18n()
  const [backups, setBackups] = useState<BackupRecord[]>([])
  const [storage, setStorage] = useState<BackupStorageStats | null>(null)
  const [sites, setSites] = useState<Site[]>([])
  const [schedule, setSchedule] = useState<BackupScheduleConfig | null>(null)
  const [schedRunning, setSchedRunning] = useState(false)
  const [nextRunAt, setNextRunAt] = useState('')
  const [loading, setLoading] = useState(true)

  // Manual backup form
  const [scope, setScope] = useState<'site' | 'full'>('site')
  const [selectedSite, setSelectedSite] = useState(siteId || '')
  const [incFiles, setIncFiles] = useState(true)
  const [incDB, setIncDB] = useState(true)
  const [note, setNote] = useState('')
  const [creating, setCreating] = useState(false)

  // Schedule form
  const [savingSched, setSavingSched] = useState(false)
  const [runningSched, setRunningSched] = useState(false)

  // Restore modal
  const [restoreTarget, setRestoreTarget] = useState<BackupRecord | null>(null)
  const [restoreFiles, setRestoreFiles] = useState(true)
  const [restoreDB, setRestoreDB] = useState(true)
  const [restoring, setRestoring] = useState(false)
  const [restoreLog, setRestoreLog] = useState('')

  const load = async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const res = await api.listBackups(siteId)
      setBackups(res.backups || [])
      setStorage(res.storage || null)
      if (res.schedule) setSchedule(res.schedule)
      setSchedRunning(!!res.scheduler_running)
      setNextRunAt(res.next_run_at || '')
      if (isAdmin) {
        const sRes = await api.listSites()
        setSites(sRes.sites || [])
        if (!selectedSite && sRes.sites?.length > 0) {
          setSelectedSite(sRes.sites[0].id)
        }
      }
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [siteId])

  useEffect(() => {
    if (!schedRunning) return
    const id = setInterval(() => load(true), 3000)
    return () => clearInterval(id)
  }, [schedRunning])

  const createBackup = async (e: React.FormEvent) => {
    e.preventDefault()
    setCreating(true)
    try {
      const res = await api.createBackup({
        scope: isAdmin ? scope : 'site',
        site_id: siteId || selectedSite,
        include_files: incFiles,
        include_db: incDB,
        note: note.trim(),
      })
      notify(
        tx(
          `Yedek oluşturuldu: ${res.backup.filename} (${fmtSize(res.backup.size_bytes)})`,
          `Backup created: ${res.backup.filename} (${fmtSize(res.backup.size_bytes)})`,
        ),
      )
      setNote('')
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setCreating(false)
    }
  }

  const removeBackup = async (b: BackupRecord) => {
    const ok = window.confirm(
      tx(`"${b.filename}" yedek arşivi diskten kalıcı olarak silinsin mi?`, `Permanently delete backup archive "${b.filename}"?`),
    )
    if (!ok) return
    try {
      await api.deleteBackup(b.id)
      notify(tx('Yedek silindi', 'Backup deleted'))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const runRestore = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!restoreTarget) return
    setRestoring(true)
    try {
      const res = await api.restoreBackup(restoreTarget.id, {
        restore_files: restoreFiles,
        restore_db: restoreDB,
      })
      setRestoreLog(res.log || '')
      notify(tx(`${restoreTarget.site_domain} yedeği başarıyla geri yüklendi!`, `Backup restored for ${restoreTarget.site_domain}!`))
      setRestoreTarget(null)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setRestoring(false)
    }
  }

  const saveSchedule = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!schedule) return
    setSavingSched(true)
    try {
      const res = await api.updateBackupSchedule(schedule)
      setSchedule(res.schedule)
      setNextRunAt(res.next_run_at || '')
      notify(tx('Otomatik yedekleme zamanlaması kaydedildi', 'Automated backup schedule saved'))
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setSavingSched(false)
    }
  }

  const triggerScheduledNow = async () => {
    setRunningSched(true)
    try {
      await api.runScheduledBackup()
      notify(tx('Zamanlanmış yedekleme görevi arka planda başlatıldı', 'Scheduled backup run started in background'))
      setSchedRunning(true)
      setTimeout(() => load(true), 2000)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setRunningSched(false)
    }
  }

  if (loading) {
    return <div className="text-slate-400 text-sm py-8">{tx('Yedekler yükleniyor...', 'Loading backups...')}</div>
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2.5">
            <Archive className="w-6 h-6 text-emerald-400" />
            {siteDomain
              ? `${siteDomain} — ${tx('Yedekleme & Geri Yükleme', 'Backup & Restore')}`
              : tx('Yedekleme & Geri Yükleme Merkezi', 'Backup & Restore Manager')}
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            {tx(
              'Site dosyaları, MariaDB veritabanları ve yapılandırmalar için tek tıkla .tar.gz yedekleme, indirme, geri yükleme ve otomatik zamanlama',
              'One-click .tar.gz backups for site files, MariaDB databases & configs, plus instant download, restore, and retention scheduling',
            )}
          </p>
        </div>
        <button
          onClick={() => load()}
          className="px-3.5 py-2 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-300 text-xs font-medium inline-flex items-center gap-1.5 border border-[#1e2b45]"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${schedRunning ? 'animate-spin' : ''}`} />
          {tx('Yenile', 'Refresh')}
        </button>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Toplam Yedek Arşivi', 'Total Backup Archives')}</span>
            <Archive className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="text-2xl font-bold text-white mt-2">{backups.length}</div>
          <div className="text-[11px] text-slate-500 mt-0.5 font-mono truncate">{storage?.dir || '/var/backups/velopanel'}</div>
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Yedek Disk Kullanımı', 'Backup Storage Used')}</span>
            <HardDrive className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="text-2xl font-bold text-white mt-2">{fmtSize(storage?.used_bytes || 0)}</div>
          <div className="text-[11px] text-slate-500 mt-0.5">
            {tx('Boş Alan', 'Free Space')}: <span className="text-emerald-300 font-mono">{fmtSize(storage?.free_bytes || 0)}</span>
          </div>
        </div>

        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Otomatik Zamanlama', 'Automated Schedule')}</span>
            <Clock className="w-4 h-4 text-amber-400" />
          </div>
          <div className="text-lg font-bold text-white mt-2">
            {isAdmin && schedule
              ? schedule.enabled
                ? `${schedule.frequency === 'weekly' ? tx('Haftalık', 'Weekly') : tx('Günlük', 'Daily')} ${String(schedule.hour).padStart(2, '0')}:${String(schedule.minute).padStart(2, '0')}`
                : tx('Devre Dışı', 'Disabled')
              : tx('Yönetici Kontrolünde', 'Managed by Admin')}
          </div>
          <div className="text-[11px] text-slate-500 mt-0.5">
            {nextRunAt
              ? `${tx('Sonraki', 'Next')}: ${nextRunAt}`
              : schedule
                ? `${tx('Saklama Limiti', 'Retention')}: ${schedule.retention}`
                : tx('İsteğe bağlı manuel yedek alabilirsiniz', 'Create on-demand backups anytime')}
          </div>
        </div>
      </div>

      {/* Create Backup + Schedule Grid */}
      <div className={`grid grid-cols-1 ${isAdmin ? 'lg:grid-cols-2' : ''} gap-5`}>
        {/* Create Manual Backup */}
        <form onSubmit={createBackup} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
          <h2 className="text-sm font-bold text-white flex items-center gap-2">
            <Plus className="w-4 h-4 text-emerald-400" />
            {tx('Anlık Yedek Oluştur', 'Create On-Demand Backup')}
          </h2>

          {isAdmin && (
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setScope('site')}
                className={`p-3 rounded-xl border text-left transition ${
                  scope === 'site'
                    ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-200'
                    : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                }`}
              >
                <div className="text-xs font-semibold flex items-center gap-1.5">
                  <Globe className="w-3.5 h-3.5" /> {tx('Site Yedeği', 'Single Site Backup')}
                </div>
                <div className="text-[10px] opacity-75 mt-0.5">{tx('Dosyalar + DB + VHost', 'Files + DB + VHost')}</div>
              </button>
              <button
                type="button"
                onClick={() => setScope('full')}
                className={`p-3 rounded-xl border text-left transition ${
                  scope === 'full'
                    ? 'bg-cyan-500/15 border-cyan-500/40 text-cyan-200'
                    : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                }`}
              >
                <div className="text-xs font-semibold flex items-center gap-1.5">
                  <Server className="w-3.5 h-3.5" /> {tx('Tam Sunucu Yedeği', 'Full Server Backup')}
                </div>
                <div className="text-[10px] opacity-75 mt-0.5">{tx('Tüm Siteler + DB + DNS + Panel', 'All Sites + DBs + DNS + Panel')}</div>
              </button>
            </div>
          )}

          {scope === 'site' && isAdmin && (
            <div>
              <label className="block text-[11px] text-slate-400 mb-1">{tx('Yedeklenecek Site', 'Target Site')}</label>
              <select
                required
                value={selectedSite}
                onChange={(e) => setSelectedSite(e.target.value)}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
              >
                {sites.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.domain}
                  </option>
                ))}
              </select>
            </div>
          )}

          {scope === 'site' && (
            <div className="flex flex-wrap gap-4 text-xs text-slate-300">
              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={incFiles}
                  onChange={(e) => setIncFiles(e.target.checked)}
                  className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
                />
                {tx('Site Dosyalarını Dahil Et', 'Include Site Files')}
              </label>
              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={incDB}
                  onChange={(e) => setIncDB(e.target.checked)}
                  className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
                />
                {tx('Bağlı MySQL Veritabanlarını Dahil Et', 'Include Linked MySQL DBs')}
              </label>
            </div>
          )}

          <div>
            <label className="block text-[11px] text-slate-400 mb-1">{tx('Not (opsiyonel)', 'Note (optional)')}</label>
            <input
              type="text"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder={tx('Örn: Güncelleme öncesi yedek', 'e.g. Pre-upgrade snapshot')}
              className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
            />
          </div>

          <button
            type="submit"
            disabled={creating || (scope === 'site' && isAdmin && sites.length === 0)}
            className="w-full py-2.5 px-4 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-2 shadow-lg shadow-emerald-500/20"
          >
            <Archive className="w-4 h-4" />
            {creating ? tx('Arşiv Oluşturuluyor...', 'Creating Archive...') : tx('Şimdi Yedek Al (.tar.gz)', 'Create Backup Now (.tar.gz)')}
          </button>
        </form>

        {/* Automated Backup Schedule (Admin only) */}
        {isAdmin && schedule && (
          <form onSubmit={saveSchedule} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-bold text-white flex items-center gap-2">
                <Clock className="w-4 h-4 text-amber-400" />
                {tx('Otomatik Yedekleme & Saklama Politikası', 'Automated Schedule & Retention')}
              </h2>
              <label className="inline-flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                <input
                  type="checkbox"
                  checked={schedule.enabled}
                  onChange={(e) => setSchedule({ ...schedule, enabled: e.target.checked })}
                  className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
                />
                {schedule.enabled ? tx('Aktif', 'Enabled') : tx('Kapalı', 'Disabled')}
              </label>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Sıklık', 'Frequency')}</label>
                <select
                  value={schedule.frequency}
                  onChange={(e) => setSchedule({ ...schedule, frequency: e.target.value as 'daily' | 'weekly' })}
                  className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
                >
                  <option value="daily">{tx('Günlük', 'Daily')}</option>
                  <option value="weekly">{tx('Haftalık (Pazar)', 'Weekly (Sun)')}</option>
                </select>
              </div>
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Kapsam', 'Scope')}</label>
                <select
                  value={schedule.scope}
                  onChange={(e) => setSchedule({ ...schedule, scope: e.target.value as 'sites' | 'full' })}
                  className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
                >
                  <option value="sites">{tx('Her Site Ayrı', 'Per Site')}</option>
                  <option value="full">{tx('Tam Sunucu', 'Full Server')}</option>
                </select>
              </div>
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Saat (HH:MM)', 'Time (HH:MM)')}</label>
                <div className="flex gap-1">
                  <input
                    type="number"
                    min={0}
                    max={23}
                    value={schedule.hour}
                    onChange={(e) => setSchedule({ ...schedule, hour: Number(e.target.value) })}
                    className="w-1/2 px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono text-center"
                  />
                  <input
                    type="number"
                    min={0}
                    max={59}
                    value={schedule.minute}
                    onChange={(e) => setSchedule({ ...schedule, minute: Number(e.target.value) })}
                    className="w-1/2 px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono text-center"
                  />
                </div>
              </div>
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Saklama (Adet)', 'Retention (Keep)')}</label>
                <input
                  type="number"
                  min={1}
                  max={60}
                  value={schedule.retention}
                  onChange={(e) => setSchedule({ ...schedule, retention: Number(e.target.value) })}
                  className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                />
              </div>
            </div>

            {schedule.last_run_at && (
              <div className="text-[11px] text-slate-400 bg-[#090d16] border border-[#1a253b] rounded-xl px-3 py-2 font-mono">
                {tx('Son Çalışma', 'Last Run')}: {schedule.last_run_at} ({schedule.last_status})
              </div>
            )}

            <div className="flex items-center gap-2 pt-1">
              <button
                type="submit"
                disabled={savingSched}
                className="flex-1 py-2 px-3 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-1.5"
              >
                <Save className="w-3.5 h-3.5" />
                {savingSched ? tx('Kaydediliyor...', 'Saving...') : tx('Zamanlamayı Kaydet', 'Save Schedule')}
              </button>
              <button
                type="button"
                onClick={triggerScheduledNow}
                disabled={runningSched || schedRunning}
                className="py-2 px-3.5 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-200 border border-[#1e2b45] text-xs font-medium inline-flex items-center gap-1.5"
              >
                <Play className="w-3.5 h-3.5 text-emerald-400" />
                {schedRunning ? tx('Çalışıyor...', 'Running...') : tx('Şimdi Çalıştır', 'Run Now')}
              </button>
            </div>
          </form>
        )}
      </div>

      {restoreLog && (
        <pre className="bg-[#090d16] border border-emerald-500/30 rounded-2xl p-4 text-xs font-mono text-emerald-300 overflow-x-auto">
          {restoreLog}
        </pre>
      )}

      {/* Restore Confirmation Modal */}
      {restoreTarget && (
        <div className="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4">
          <form
            onSubmit={runRestore}
            className="bg-[#0f1623] border border-amber-500/40 rounded-2xl p-6 max-w-md w-full space-y-4 shadow-2xl"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-white flex items-center gap-2">
                <RotateCcw className="w-4 h-4 text-amber-400" />
                {tx('Yedeği Geri Yükle', 'Restore Backup')}
              </h3>
              <button type="button" onClick={() => setRestoreTarget(null)} className="text-slate-400 hover:text-white">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="text-xs text-slate-300 space-y-1">
              <div>
                Site: <b className="text-white">{restoreTarget.site_domain}</b>
              </div>
              <div className="font-mono text-slate-400 text-[11px]">{restoreTarget.filename}</div>
              <p className="text-amber-300 pt-2">
                {tx(
                  'Uyarı: Seçilen dosya ve veritabanlarının üzerine bu yedekteki içerik yazılacaktır.',
                  'Warning: Selected site files and databases will be overwritten with the contents of this archive.',
                )}
              </p>
            </div>
            <div className="space-y-2 text-xs text-slate-200">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={restoreFiles}
                  disabled={!restoreTarget.includes_files}
                  onChange={(e) => setRestoreFiles(e.target.checked)}
                />
                {tx('Site Dosyalarını Geri Yükle (/var/www/...)', 'Restore Site Files (/var/www/...)')}
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={restoreDB}
                  disabled={!restoreTarget.includes_db}
                  onChange={(e) => setRestoreDB(e.target.checked)}
                />
                {tx('MySQL Veritabanlarını Geri Yükle', 'Restore MySQL Databases')}{' '}
                {restoreTarget.database_names?.length ? `(${restoreTarget.database_names.join(', ')})` : ''}
              </label>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setRestoreTarget(null)}
                className="px-4 py-2 rounded-xl bg-[#131c2e] text-slate-300 text-xs font-medium"
              >
                {tx('İptal', 'Cancel')}
              </button>
              <button
                type="submit"
                disabled={restoring || (!restoreFiles && !restoreDB)}
                className="px-4 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs"
              >
                {restoring ? tx('Geri Yükleniyor...', 'Restoring...') : tx('Onayla ve Geri Yükle', 'Confirm & Restore')}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Backups Archive Table */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
        <h2 className="text-sm font-bold text-white">
          {tx('Mevcut Yedek Arşivleri', 'Backup Archives')} ({backups.length})
        </h2>

        {backups.length === 0 ? (
          <div className="text-center py-10 text-slate-500 text-sm">
            {tx('Henüz oluşturulmuş yedek arşivi yok.', 'No backup archives created yet.')}
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-[#1a253b] text-slate-400">
                  <th className="py-2 pr-3 font-medium">{tx('Hedef & Dosya', 'Target & Archive')}</th>
                  <th className="py-2 pr-3 font-medium">{tx('İçerik', 'Contents')}</th>
                  <th className="py-2 pr-3 font-medium">{tx('Boyut', 'Size')}</th>
                  <th className="py-2 pr-3 font-medium">{tx('Tarih', 'Date')}</th>
                  <th className="py-2 text-right font-medium">{tx('İşlemler', 'Actions')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1a253b]/60">
                {backups.map((b) => (
                  <tr key={b.id} className="hover:bg-[#131c2e]/50">
                    <td className="py-3 pr-3">
                      <div className="flex items-center gap-2">
                        <span
                          className={`px-1.5 py-0.5 rounded text-[10px] font-bold uppercase ${
                            b.scope === 'full'
                              ? 'bg-cyan-500/15 text-cyan-300 border border-cyan-500/30'
                              : 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
                          }`}
                        >
                          {b.scope === 'full' ? tx('TAM', 'FULL') : 'SITE'}
                        </span>
                        <span className="font-semibold text-white">{b.site_domain}</span>
                        {b.trigger === 'scheduled' && (
                          <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 text-[10px]">
                            {tx('Otomatik', 'Auto')}
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] font-mono text-slate-400 mt-0.5">{b.filename}</div>
                      {b.note && <div className="text-[11px] text-slate-500 mt-0.5">{b.note}</div>}
                    </td>
                    <td className="py-3 pr-3">
                      <div className="flex flex-wrap gap-1">
                        {b.includes_files && (
                          <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-slate-800 text-slate-200 text-[10px]">
                            <FolderArchive className="w-3 h-3 text-emerald-400" /> {tx('Dosya', 'Files')}
                          </span>
                        )}
                        {b.includes_db && (
                          <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-slate-800 text-slate-200 text-[10px]">
                            <Database className="w-3 h-3 text-cyan-400" /> DB ({b.database_names?.length || 1})
                          </span>
                        )}
                        {b.includes_config && (
                          <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-slate-800 text-slate-200 text-[10px]">
                            <FileCode2 className="w-3 h-3 text-indigo-400" /> Config
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="py-3 pr-3 font-mono text-slate-200 whitespace-nowrap">{fmtSize(b.size_bytes)}</td>
                    <td className="py-3 pr-3 text-slate-400 whitespace-nowrap">
                      {new Date(b.created_at).toLocaleString()}
                    </td>
                    <td className="py-3 text-right whitespace-nowrap">
                      <a
                        href={`/api/backups/${encodeURIComponent(b.id)}/download`}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 font-medium mr-1.5"
                        title={tx('İndir (.tar.gz)', 'Download (.tar.gz)')}
                      >
                        <Download className="w-3.5 h-3.5" /> {tx('İndir', 'Download')}
                      </a>
                      {b.scope === 'site' && (
                        <button
                          onClick={() => {
                            setRestoreTarget(b)
                            setRestoreFiles(b.includes_files)
                            setRestoreDB(b.includes_db)
                          }}
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 font-medium mr-1.5"
                          title={tx('Geri Yükle', 'Restore')}
                        >
                          <RotateCcw className="w-3.5 h-3.5" /> {tx('Geri Yükle', 'Restore')}
                        </button>
                      )}
                      <button
                        onClick={() => removeBackup(b)}
                        className="p-1.5 rounded-lg hover:bg-rose-500/20 text-slate-400 hover:text-rose-300"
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
    </div>
  )
}
