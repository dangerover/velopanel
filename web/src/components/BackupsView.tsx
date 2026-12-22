import React, { useEffect, useRef, useState } from 'react'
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
  Square,
  Database,
  FolderArchive,
  FileCode2,
  Server,
  Globe,
  X,
  CloudUpload,
  CloudDownload,
  Upload,
  PlugZap,
  CheckCircle2,
  KeyRound,
  Terminal,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type {
  BackupRecord,
  BackupScheduleConfig,
  BackupSchedulerProgress,
  BackupStorageStats,
  DatabaseRecord,
  RemoteSSHBackupConfig,
  RemoteSSHTestResult,
  Site,
} from '../types'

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

function defaultWeekdaysForCount(count: number): number[] {
  switch (count) {
    case 1:
      return [0] // Sun
    case 2:
      return [1, 4] // Mon, Thu
    case 3:
      return [1, 3, 5] // Mon, Wed, Fri
    case 4:
      return [0, 1, 3, 5] // Sun, Mon, Wed, Fri
    case 5:
      return [1, 2, 3, 4, 5] // Mon-Fri
    case 6:
      return [1, 2, 3, 4, 5, 6] // Mon-Sat
    default:
      return [0, 1, 2, 3, 4, 5, 6] // Daily
  }
}

const DEFAULT_REMOTE_SSH: RemoteSSHBackupConfig = {
  enabled: false,
  host: '',
  port: 22,
  username: 'root',
  auth_type: 'password',
  remote_dir: '/var/backups/velopanel-remote',
  prune_previous: true,
  remote_keep: 1,
  delete_local: false,
}

export function BackupsView({ isAdmin = true, siteId, siteDomain, notify }: Props) {
  const { tx } = useI18n()
  const [backups, setBackups] = useState<BackupRecord[]>([])
  const [storage, setStorage] = useState<BackupStorageStats | null>(null)
  const [sites, setSites] = useState<Site[]>([])
  const [schedule, setSchedule] = useState<BackupScheduleConfig | null>(null)
  const [schedRunning, setSchedRunning] = useState(false)
  const [schedProgress, setSchedProgress] = useState<BackupSchedulerProgress | null>(null)
  const [stoppingSched, setStoppingSched] = useState(false)
  const [nextRunAt, setNextRunAt] = useState('')
  const [loading, setLoading] = useState(true)

  // Manual backup form
  const [scope, setScope] = useState<'site' | 'full'>('site')
  const [selectedSite, setSelectedSite] = useState(siteId || '')
  const [incFiles, setIncFiles] = useState(true)
  const [incDB, setIncDB] = useState(true)
  const [uploadRemoteNow, setUploadRemoteNow] = useState(false)
  const [note, setNote] = useState('')
  const [creating, setCreating] = useState(false)

  // Schedule & Remote SSH state
  const [remotePassword, setRemotePassword] = useState('')
  const [remoteKey, setRemoteKey] = useState('')
  const [scheduleDirty, setScheduleDirty] = useState(false)
  const scheduleDirtyRef = useRef(false)
  const scheduleLoadedRef = useRef(false)
  const scheduleVersionRef = useRef(0)
  const [savingSched, setSavingSched] = useState(false)
  const [runningSched, setRunningSched] = useState(false)
  const [testingSSH, setTestingSSH] = useState(false)
  const [sshTestRes, setSshTestRes] = useState<RemoteSSHTestResult | null>(null)

  const markDirty = (dirty: boolean) => {
    scheduleDirtyRef.current = dirty
    setScheduleDirty(dirty)
  }

  const normalizeSchedule = (s: BackupScheduleConfig): BackupScheduleConfig => {
    const bpw =
      s.backups_per_week && s.backups_per_week >= 1 && s.backups_per_week <= 7
        ? s.backups_per_week
        : s.frequency === 'weekly'
          ? 1
          : 7
    return {
      ...s,
      backups_per_week: bpw,
      weekdays: s.weekdays && s.weekdays.length > 0 ? s.weekdays : defaultWeekdaysForCount(bpw),
      remote_ssh: { ...DEFAULT_REMOTE_SSH, ...(s.remote_ssh || {}) },
    }
  }

  const [activeTab, setActiveTab] = useState<'backup' | 'restore'>('backup')

  // Upload & Restore from PC state
  const [uploadFile, setUploadFile] = useState<File | null>(null)
  const [uploadScope, setUploadScope] = useState<'site' | 'full'>('site')
  const [uploadSiteId, setUploadSiteId] = useState(siteId || '')
  const [uploadDbName, setUploadDbName] = useState('')
  const [uploadRestoreFiles, setUploadRestoreFiles] = useState(true)
  const [uploadRestoreDB, setUploadRestoreDB] = useState(true)
  const [uploadKeepArchive, setUploadKeepArchive] = useState(false)
  const [uploadingRestore, setUploadingRestore] = useState(false)
  const [uploadActionType, setUploadActionType] = useState<'upload' | 'restore'>('restore')
  const [uploadProgress, setUploadProgress] = useState<{ pct: number; loaded: number; total: number } | null>(null)
  const [dragOver, setDragOver] = useState(false)
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const [databases, setDatabases] = useState<DatabaseRecord[]>([])

  // Remote SSH Browse & Restore state
  const [remoteFiles, setRemoteFiles] = useState<{ filename: string; size_bytes: number; modified_at: string }[]>([])
  const [loadingRemote, setLoadingRemote] = useState(false)
  const [remoteLoadedOnce, setRemoteLoadedOnce] = useState(false)
  const [remoteRestoreTarget, setRemoteRestoreTarget] = useState<{ filename: string; size_bytes: number; modified_at: string } | null>(null)
  const [remoteRestoreScope, setRemoteRestoreScope] = useState<'site' | 'full'>('site')
  const [remoteRestoreSiteId, setRemoteRestoreSiteId] = useState(siteId || '')
  const [remoteRestoreFiles, setRemoteRestoreFiles] = useState(true)
  const [remoteRestoreDB, setRemoteRestoreDB] = useState(true)
  const [remoteKeepLocal, setRemoteKeepLocal] = useState(true)
  const [remoteRestoring, setRemoteRestoring] = useState(false)
  const [remotePullingFile, setRemotePullingFile] = useState<string | null>(null)

  // Restore modal (local archive)
  const [restoreTarget, setRestoreTarget] = useState<BackupRecord | null>(null)
  const [restoreFiles, setRestoreFiles] = useState(true)
  const [restoreDB, setRestoreDB] = useState(true)
  const [restoreDBName, setRestoreDBName] = useState('')
  const [restoring, setRestoring] = useState(false)
  const [restoreLog, setRestoreLog] = useState('')

  const WEEKDAYS = [
    { id: 1, label: tx('Pzt', 'Mon') },
    { id: 2, label: tx('Sal', 'Tue') },
    { id: 3, label: tx('Çar', 'Wed') },
    { id: 4, label: tx('Per', 'Thu') },
    { id: 5, label: tx('Cum', 'Fri') },
    { id: 6, label: tx('Cmt', 'Sat') },
    { id: 0, label: tx('Paz', 'Sun') },
  ]

  const load = async (silent = false) => {
    if (!silent) setLoading(true)
    const reqVersion = scheduleVersionRef.current
    try {
      const res = await api.listBackups(siteId)
      setBackups(res.backups || [])
      setStorage(res.storage || null)
      if (res.schedule && reqVersion === scheduleVersionRef.current) {
        const normalized = normalizeSchedule(res.schedule)
        if (!scheduleLoadedRef.current || (!silent && !scheduleDirtyRef.current)) {
          // Initial load or explicit manual refresh when there are no unsaved edits
          scheduleLoadedRef.current = true
          setSchedule(normalized)
        } else {
          // Background polling / silent refresh: NEVER overwrite user-edited form fields.
          // Only merge read-only live execution & remote sync status fields.
          setSchedule((prev) => {
            if (!prev) {
              scheduleLoadedRef.current = true
              return normalized
            }
            return {
              ...prev,
              last_run_at: normalized.last_run_at,
              last_status: normalized.last_status,
              last_log: normalized.last_log,
              remote_ssh: {
                ...prev.remote_ssh,
                last_sync_at: normalized.remote_ssh.last_sync_at,
                last_sync_status: normalized.remote_ssh.last_sync_status,
                last_sync_message: normalized.remote_ssh.last_sync_message,
              },
            }
          })
        }
      }
      setSchedRunning(!!res.scheduler_running)
      setSchedProgress(res.scheduler_progress || null)
      setNextRunAt(res.next_run_at || '')
      if (isAdmin) {
        const sRes = await api.listSites()
        setSites(sRes.sites || [])
        if (!selectedSite && sRes.sites?.length > 0) {
          setSelectedSite(sRes.sites[0].id)
        }
        if (!uploadSiteId && sRes.sites?.length > 0) {
          setUploadSiteId(sRes.sites[0].id)
        }
        if (!remoteRestoreSiteId && sRes.sites?.length > 0) {
          setRemoteRestoreSiteId(sRes.sites[0].id)
        }
      }
      api
        .listDatabases(siteId)
        .then((dRes) => setDatabases(dRes.databases || []))
        .catch(() => {})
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
        upload_remote: isAdmin && uploadRemoteNow && Boolean(schedule?.remote_ssh?.enabled),
      })
      if (res.remote_error) {
        notify(
          tx(
            `Yedek oluşturuldu (${res.backup.filename}), ancak uzak SSH yüklemesi başarısız: ${res.remote_error}`,
            `Backup created (${res.backup.filename}), but remote SSH upload failed: ${res.remote_error}`,
          ),
          'err',
        )
      } else if (res.remote_result) {
        notify(
          tx(
            `Yedek oluşturuldu ve uzak SSH sunucusuna aktarıldı (${res.remote_result.message})`,
            `Backup created & uploaded to remote SSH (${res.remote_result.message})`,
          ),
        )
      } else {
        notify(
          tx(
            `Yedek oluşturuldu: ${res.backup.filename} (${fmtSize(res.backup.size_bytes)})`,
            `Backup created: ${res.backup.filename} (${fmtSize(res.backup.size_bytes)})`,
          ),
        )
      }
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
        db_name: restoreDBName || undefined,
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

  const submitBackupUpload = async (uploadOnly: boolean) => {
    if (!uploadFile) {
      notify(tx('Lütfen bir yedek dosyası seçin (.tar.gz, .zip veya .sql)', 'Please select a backup file (.tar.gz, .zip, or .sql)'), 'err')
      return
    }
    const lower = uploadFile.name.toLowerCase()
    const isSQL = lower.endsWith('.sql') || lower.endsWith('.sql.gz')
    const targetScope = isAdmin ? uploadScope : 'site'
    const targetSiteId = siteId || uploadSiteId
    if (targetScope === 'site' && !targetSiteId) {
      notify(tx('Lütfen hedef siteyi seçin', 'Please select a target site'), 'err')
      return
    }
    if (!uploadOnly) {
      const ok = window.confirm(
        tx(
          `"${uploadFile.name}" yedeği geri yüklensin mi?\n\nMevcut dosya veya veritabanı içeriklerinin üzerine yazılacaktır.`,
          `Restore "${uploadFile.name}"?\n\nExisting files or database tables will be overwritten.`,
        ),
      )
      if (!ok) return
    }

    setUploadActionType(uploadOnly ? 'upload' : 'restore')
    setUploadingRestore(true)
    setUploadProgress({ pct: 0, loaded: 0, total: uploadFile.size })
    setRestoreLog('')
    try {
      const fd = new FormData()
      fd.append('file', uploadFile)
      fd.append('scope', targetScope)
      if (targetScope === 'site') fd.append('site_id', targetSiteId)
      if (isSQL && uploadDbName) fd.append('db_name', uploadDbName)
      fd.append('restore_files', String(uploadRestoreFiles))
      fd.append('restore_db', String(uploadRestoreDB))
      fd.append('upload_only', String(uploadOnly))
      fd.append('keep_archive', String(uploadOnly || uploadKeepArchive))
      const res = await api.uploadAndRestoreBackup(fd, (pct, loaded, total) => {
        setUploadProgress({ pct, loaded, total })
      })
      setRestoreLog(res.log || tx('İşlem tamamlandı.', 'Operation completed.'))
      notify(
        uploadOnly
          ? tx(`"${uploadFile.name}" yerel yedek arşivlerine yüklendi!`, `"${uploadFile.name}" uploaded to backup archives!`)
          : tx('Yüklenen yedek başarıyla geri yüklendi!', 'Uploaded backup restored successfully!'),
      )
      setUploadFile(null)
      if (fileInputRef.current) fileInputRef.current.value = ''
      await load(true)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setUploadingRestore(false)
      setUploadProgress(null)
    }
  }

  const runUploadRestore = async (e: React.FormEvent) => {
    e.preventDefault()
    await submitBackupUpload(false)
  }

  const fetchRemoteBackups = async () => {
    setLoadingRemote(true)
    try {
      const res = await api.listRemoteSSHBackups()
      setRemoteFiles(res.files || [])
      setRemoteLoadedOnce(true)
      notify(tx(`Uzak sunucuda ${(res.files || []).length} yedek arşivi bulundu`, `Found ${(res.files || []).length} backup archive(s) on remote server`))
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setLoadingRemote(false)
    }
  }

  const openRemoteRestoreModal = (rf: { filename: string; size_bytes: number; modified_at: string }) => {
    setRemoteRestoreTarget(rf)
    const isFull = rf.filename.startsWith('velopanel-full')
    setRemoteRestoreScope(isFull ? 'full' : 'site')
    if (!isFull) {
      const matched = sites.find((s) => rf.filename.startsWith(`${s.domain}_`))
      if (matched) setRemoteRestoreSiteId(matched.id)
      else if (sites.length > 0 && !remoteRestoreSiteId) setRemoteRestoreSiteId(sites[0].id)
    }
    setRemoteRestoreFiles(true)
    setRemoteRestoreDB(true)
    setRemoteKeepLocal(true)
  }

  const pullRemoteBackupOnly = async (rf: { filename: string }) => {
    setRemotePullingFile(rf.filename)
    try {
      const matched = sites.find((s) => rf.filename.startsWith(`${s.domain}_`))
      const isFull = rf.filename.startsWith('velopanel-full')
      const res = await api.restoreRemoteSSHBackup({
        filename: rf.filename,
        action: 'pull',
        scope: isFull ? 'full' : 'site',
        site_id: matched?.id || '',
        restore_files: false,
        restore_db: false,
        keep_local: true,
      })
      setRestoreLog(res.log || '')
      notify(tx(`${rf.filename} yerel yedek arşivine indirildi!`, `Downloaded ${rf.filename} into local archives!`))
      await load(true)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setRemotePullingFile(null)
    }
  }

  const runRemoteRestore = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!remoteRestoreTarget) return
    setRemoteRestoring(true)
    setRestoreLog('')
    try {
      const res = await api.restoreRemoteSSHBackup({
        filename: remoteRestoreTarget.filename,
        action: 'restore',
        scope: remoteRestoreScope,
        site_id: remoteRestoreScope === 'site' ? remoteRestoreSiteId : undefined,
        restore_files: remoteRestoreFiles,
        restore_db: remoteRestoreDB,
        keep_local: remoteKeepLocal,
      })
      setRestoreLog(res.log || '')
      notify(tx(`${remoteRestoreTarget.filename} uzak sunucudan çekilip geri yüklendi!`, `Pulled & restored ${remoteRestoreTarget.filename}!`))
      setRemoteRestoreTarget(null)
      await load(true)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setRemoteRestoring(false)
    }
  }

  const updateSchedule = (patch: Partial<BackupScheduleConfig>) => {
    markDirty(true)
    setSchedule((prev) => (prev ? { ...prev, ...patch } : prev))
  }

  const updateRemote = (patch: Partial<RemoteSSHBackupConfig>) => {
    markDirty(true)
    setSchedule((prev) =>
      prev
        ? {
            ...prev,
            remote_ssh: { ...prev.remote_ssh, ...patch },
          }
        : prev,
    )
  }

  const onBackupsPerWeekChange = (count: number) => {
    markDirty(true)
    setSchedule((prev) =>
      prev
        ? {
            ...prev,
            backups_per_week: count,
            frequency: count === 7 ? 'daily' : 'weekly',
            weekdays: defaultWeekdaysForCount(count),
          }
        : prev,
    )
  }

  const toggleWeekday = (dayId: number) => {
    markDirty(true)
    setSchedule((prev) => {
      if (!prev) return prev
      const cur = prev.weekdays || []
      let next: number[]
      if (cur.includes(dayId)) {
        if (cur.length <= 1) return prev // Keep at least 1 day selected
        next = cur.filter((d) => d !== dayId)
      } else {
        next = [...cur, dayId]
      }
      return {
        ...prev,
        weekdays: next,
        backups_per_week: next.length,
        frequency: next.length === 7 ? 'daily' : 'weekly',
      }
    })
  }

  const saveSchedule = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!schedule) return
    setSavingSched(true)
    try {
      const payload: BackupScheduleConfig = {
        ...schedule,
        remote_ssh: {
          ...schedule.remote_ssh,
          password: remotePassword || undefined,
          private_key: remoteKey.trim() || undefined,
        },
      }
      const res = await api.updateBackupSchedule(payload)
      scheduleVersionRef.current += 1
      scheduleLoadedRef.current = true
      setSchedule(normalizeSchedule(res.schedule))
      setNextRunAt(res.next_run_at || '')
      setRemotePassword('')
      setRemoteKey('')
      markDirty(false)
      notify(tx('Yedekleme zamanlaması ve uzak SSH ayarları kaydedildi', 'Backup schedule and remote SSH settings saved'))
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setSavingSched(false)
    }
  }

  const testRemoteSSH = async () => {
    if (!schedule) return
    setTestingSSH(true)
    setSshTestRes(null)
    try {
      const res = await api.testRemoteSSHBackup({
        host: schedule.remote_ssh.host,
        port: schedule.remote_ssh.port || 22,
        username: schedule.remote_ssh.username,
        auth_type: schedule.remote_ssh.auth_type || 'password',
        password: remotePassword || undefined,
        private_key: remoteKey.trim() || undefined,
        remote_dir: schedule.remote_ssh.remote_dir,
      })
      setSshTestRes(res.result)
      notify(
        tx(
          `SSH bağlantısı başarılı! (${res.result.hostname} • Boş disk: ${res.result.disk_free})`,
          `SSH connection verified! (${res.result.hostname} • Free disk: ${res.result.disk_free})`,
        ),
      )
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setTestingSSH(false)
    }
  }

  const triggerScheduledNow = async () => {
    setRunningSched(true)
    try {
      await api.runScheduledBackup()
      notify(tx('Zamanlanmış yedekleme görevi arka planda başlatıldı', 'Scheduled backup run started in background'))
      setSchedRunning(true)
      setTimeout(() => load(true), 700)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setRunningSched(false)
    }
  }

  const stopScheduledNow = async () => {
    setStoppingSched(true)
    try {
      await api.stopScheduledBackup()
      notify(tx('Durdurma isteği gönderildi; mevcut adım tamamlanınca duracak', 'Stop requested; job will stop cleanly after current step'))
      setTimeout(() => load(true), 800)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setStoppingSched(false)
    }
  }

  const phaseLabel = (phase?: string) => {
    switch (phase) {
      case 'archiving':
        return tx('Arşivleniyor (Dosyalar + DB)...', 'Archiving (Files + DB)...')
      case 'uploading':
        return tx('Uzak SSH sunucusuna yükleniyor...', 'Uploading to Remote SSH...')
      case 'pruning':
        return tx('Eski yedekler temizleniyor...', 'Pruning old backups...')
      case 'stopping':
        return tx('Durduruluyor...', 'Stopping...')
      default:
        return tx('İşleniyor...', 'Processing...')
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
              'Site dosyaları, MariaDB veritabanları, haftalık zamanlama ve uzak SSH sunucusuna otomatik yedekleme + eski yedek temizleme',
              'One-click .tar.gz backups, configurable backups per week, and automated off-site SSH upload with previous-backup pruning',
            )}
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button
            type="button"
            onClick={() => setActiveTab('backup')}
            className={`px-4 py-2 rounded-xl text-xs font-semibold inline-flex items-center gap-1.5 border transition ${
              activeTab === 'backup'
                ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
                : 'bg-[#131c2e] border-[#1e2b45] text-slate-300 hover:text-white'
            }`}
          >
            <Archive className="w-3.5 h-3.5" />
            {tx('Yedek Al & Zamanla', 'Backup & Schedule')}
          </button>
          <button
            type="button"
            onClick={() => setActiveTab('restore')}
            className={`px-4 py-2 rounded-xl text-xs font-semibold inline-flex items-center gap-1.5 border transition ${
              activeTab === 'restore'
                ? 'bg-amber-500/20 border-amber-500/50 text-amber-200 shadow-lg shadow-amber-500/10'
                : 'bg-amber-500/10 border-amber-500/30 text-amber-300 hover:bg-amber-500/20'
            }`}
          >
            <Upload className="w-3.5 h-3.5" />
            {tx('Yedek Yükle & Geri Yükle', 'Upload & Restore')}
          </button>
          <button
            onClick={() => load()}
            className="px-3.5 py-2 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-300 text-xs font-medium inline-flex items-center gap-1.5 border border-[#1e2b45]"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${schedRunning ? 'animate-spin' : ''}`} />
            {tx('Yenile', 'Refresh')}
          </button>
        </div>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>{tx('Yerel Yedek Arşivleri', 'Local Backup Archives')}</span>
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
            <span>{tx('Otomatik Zamanlama & Uzak SSH', 'Automated Schedule & Remote SSH')}</span>
            <Clock className="w-4 h-4 text-amber-400" />
          </div>
          <div className="text-lg font-bold text-white mt-2 flex items-center gap-2 flex-wrap">
            {isAdmin && schedule
              ? schedule.enabled
                ? `${schedule.backups_per_week === 7 ? tx('Her Gün (7x/hf)', 'Daily (7x/wk)') : tx(`Haftada ${schedule.backups_per_week}x`, `${schedule.backups_per_week}x / week`)} • ${String(schedule.hour).padStart(2, '0')}:${String(schedule.minute).padStart(2, '0')}`
                : tx('Devre Dışı', 'Disabled')
              : tx('Yönetici Kontrolünde', 'Managed by Admin')}
            {isAdmin && schedule?.remote_ssh?.enabled && (
              <span className="text-[10px] px-2 py-0.5 rounded-full bg-cyan-500/15 border border-cyan-500/30 text-cyan-300 font-semibold">
                SSH ✓
              </span>
            )}
          </div>
          <div className="text-[11px] text-slate-500 mt-0.5">
            {nextRunAt
              ? `${tx('Sonraki', 'Next')}: ${nextRunAt}`
              : schedule
                ? `${tx('Yerel Saklama', 'Local Keep')}: ${schedule.retention}`
                : tx('İsteğe bağlı manuel yedek alabilirsiniz', 'Create on-demand backups anytime')}
          </div>
        </div>
      </div>

      {/* Dedicated Restore Center (Upload from PC + Remote SSH Pull & Restore) */}
      {activeTab === 'restore' && (
        <div className={`grid grid-cols-1 ${isAdmin ? 'lg:grid-cols-2' : ''} gap-5`}>
          {/* Upload & Restore from Computer */}
          <form onSubmit={runUploadRestore} className="bg-[#0f1623] border border-amber-500/30 rounded-2xl p-5 space-y-4">
            <div>
              <h2 className="text-sm font-bold text-white flex items-center gap-2">
                <Upload className="w-4 h-4 text-amber-400" />
                {tx('Bilgisayardan Yedek Yükle & Geri Yükle', 'Upload Backup from Computer & Restore')}
              </h2>
              <p className="text-[11px] text-slate-400 mt-1">
                {tx(
                  'VeloPanel arşivi (.tar.gz / .tgz), site dosyası (.zip) veya MySQL veritabanı (.sql / .sql.gz) dosyasını yükleyip tek tıkla geri yükleyin.',
                  'Upload a VeloPanel archive (.tar.gz / .tgz), website files (.zip), or MySQL dump (.sql / .sql.gz) and restore in one click.',
                )}
              </p>
            </div>

            {isAdmin && (
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => setUploadScope('site')}
                  className={`p-2.5 rounded-xl border text-left transition ${
                    uploadScope === 'site'
                      ? 'bg-amber-500/15 border-amber-500/40 text-amber-200'
                      : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                  }`}
                >
                  <div className="text-xs font-semibold flex items-center gap-1.5">
                    <Globe className="w-3.5 h-3.5" /> {tx('Tek Siteye Geri Yükle', 'Restore to Site')}
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => setUploadScope('full')}
                  className={`p-2.5 rounded-xl border text-left transition ${
                    uploadScope === 'full'
                      ? 'bg-cyan-500/15 border-cyan-500/40 text-cyan-200'
                      : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                  }`}
                >
                  <div className="text-xs font-semibold flex items-center gap-1.5">
                    <Server className="w-3.5 h-3.5" /> {tx('Tam Sunucu (.tar.gz)', 'Full Server (.tar.gz)')}
                  </div>
                </button>
              </div>
            )}

            {uploadScope === 'site' && isAdmin && (
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Hedef Site', 'Target Site')}</label>
                <select
                  required
                  value={uploadSiteId}
                  onChange={(e) => setUploadSiteId(e.target.value)}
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

            <div>
              <label className="block text-[11px] text-slate-400 mb-1.5">
                {tx('Yedek Dosyası (.tar.gz, .tgz, .zip, .sql, .sql.gz)', 'Backup File (.tar.gz, .tgz, .zip, .sql, .sql.gz)')}
              </label>
              <div
                onDragOver={(e) => {
                  e.preventDefault()
                  setDragOver(true)
                }}
                onDragLeave={() => setDragOver(false)}
                onDrop={(e) => {
                  e.preventDefault()
                  setDragOver(false)
                  const f = e.dataTransfer.files?.[0]
                  if (f) setUploadFile(f)
                }}
                onClick={() => fileInputRef.current?.click()}
                className={`cursor-pointer rounded-xl border-2 border-dashed p-5 text-center transition ${
                  dragOver
                    ? 'border-amber-400 bg-amber-500/15'
                    : uploadFile
                      ? 'border-emerald-500/50 bg-emerald-500/10'
                      : 'border-[#24334d] bg-[#090d16] hover:border-amber-500/40'
                }`}
              >
                <input
                  ref={fileInputRef}
                  type="file"
                  accept=".tar.gz,.tgz,.gz,.zip,.sql"
                  onChange={(e) => setUploadFile(e.target.files?.[0] || null)}
                  className="hidden"
                />
                <Upload className={`w-6 h-6 mx-auto mb-1.5 ${uploadFile ? 'text-emerald-400' : 'text-amber-400'}`} />
                {uploadFile ? (
                  <div>
                    <div className="text-xs font-mono font-semibold text-emerald-300 break-all">{uploadFile.name}</div>
                    <div className="text-[11px] text-slate-400 mt-0.5">{fmtSize(uploadFile.size)}</div>
                  </div>
                ) : (
                  <div>
                    <div className="text-xs font-semibold text-white">
                      {tx('Dosyayı buraya sürükleyip bırakın veya seçmek için tıklayın', 'Drag & drop backup file here, or click to browse')}
                    </div>
                    <div className="text-[11px] text-slate-400 mt-0.5">
                      {tx('Desteklenen formatlar: .tar.gz, .tgz, .zip, .sql, .sql.gz (4 GB’a kadar)', 'Supported formats: .tar.gz, .tgz, .zip, .sql, .sql.gz (up to 4 GB)')}
                    </div>
                  </div>
                )}
              </div>
            </div>

            {uploadFile && (uploadFile.name.toLowerCase().endsWith('.sql') || uploadFile.name.toLowerCase().endsWith('.sql.gz')) && (
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Hedef MySQL Veritabanı', 'Target MySQL Database')}</label>
                <select
                  value={uploadDbName}
                  onChange={(e) => setUploadDbName(e.target.value)}
                  className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                >
                  <option value="">{tx('Sitenin bağlı ilk veritabanı (otomatik)', 'Site first linked database (auto)')}</option>
                  {databases
                    .filter((d) => !uploadSiteId || !isAdmin || d.site_id === (siteId || uploadSiteId))
                    .map((d) => (
                      <option key={d.id} value={d.name}>
                        {d.name} ({d.username})
                      </option>
                    ))}
                </select>
              </div>
            )}

            {(!uploadFile || uploadFile.name.toLowerCase().endsWith('.tar.gz') || uploadFile.name.toLowerCase().endsWith('.tgz')) && (
              <div className="space-y-2 text-xs text-slate-300">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={uploadRestoreFiles}
                    onChange={(e) => setUploadRestoreFiles(e.target.checked)}
                    className="rounded border-slate-600 bg-[#090d16] text-amber-500"
                  />
                  {tx('Site Dosyalarını Geri Yükle (/var/www/...)', 'Restore Site Files (/var/www/...)')}
                </label>
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={uploadRestoreDB}
                    onChange={(e) => setUploadRestoreDB(e.target.checked)}
                    className="rounded border-slate-600 bg-[#090d16] text-amber-500"
                  />
                  {tx('MySQL Veritabanlarını Geri Yükle', 'Restore MySQL Databases')}
                </label>
                <label className="flex items-center gap-2 cursor-pointer text-slate-400">
                  <input
                    type="checkbox"
                    checked={uploadKeepArchive}
                    onChange={(e) => setUploadKeepArchive(e.target.checked)}
                    className="rounded border-slate-600 bg-[#090d16] text-cyan-500"
                  />
                  {tx('Yüklenen .tar.gz arşivini yerel yedek listesinde de sakla', 'Also save uploaded .tar.gz into local archive list')}
                </label>
              </div>
            )}

            {uploadingRestore && uploadProgress && (
              <div className="p-3 rounded-xl bg-[#090d16] border border-amber-500/30 space-y-1.5">
                <div className="flex items-center justify-between text-[11px] font-mono">
                  <span className="text-amber-300">
                    {uploadProgress.pct < 100
                      ? tx('Sunucuya yükleniyor...', 'Uploading to server...')
                      : uploadActionType === 'upload'
                        ? tx('Arşiv kaydediliyor...', 'Saving archive...')
                        : tx('Yükleme tamamlandı, geri yükleniyor...', 'Upload complete, restoring...')}
                  </span>
                  <span className="text-white font-semibold">
                    {uploadProgress.pct}% ({fmtSize(uploadProgress.loaded)} / {fmtSize(uploadProgress.total)})
                  </span>
                </div>
                <div className="w-full h-2 bg-[#131c2e] rounded-full overflow-hidden">
                  <div
                    className="h-full bg-gradient-to-r from-amber-500 to-emerald-400 transition-all duration-200"
                    style={{ width: `${Math.max(4, uploadProgress.pct)}%` }}
                  />
                </div>
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <button
                type="button"
                onClick={() => submitBackupUpload(true)}
                disabled={uploadingRestore || !uploadFile}
                className="py-2.5 px-4 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/40 disabled:opacity-50 text-cyan-200 font-semibold text-xs inline-flex items-center justify-center gap-2 transition"
              >
                <Upload className="w-4 h-4" />
                {uploadingRestore && uploadActionType === 'upload'
                  ? tx('Yükleniyor...', 'Uploading...')
                  : tx('Sadece Arşive Yükle', 'Upload to Archives Only')}
              </button>
              <button
                type="submit"
                disabled={uploadingRestore || !uploadFile}
                className="py-2.5 px-4 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-2 shadow-lg shadow-amber-500/20 transition"
              >
                <RotateCcw className={`w-4 h-4 ${uploadingRestore && uploadActionType === 'restore' ? 'animate-spin' : ''}`} />
                {uploadingRestore && uploadActionType === 'restore'
                  ? tx('Geri Yükleniyor...', 'Restoring...')
                  : tx('Yükle ve Hemen Geri Yükle', 'Upload & Restore Now')}
              </button>
            </div>
          </form>

          {/* Remote SSH Pull & Restore (Admin only) */}
          {isAdmin && (
            <div className="bg-[#0f1623] border border-cyan-500/30 rounded-2xl p-5 space-y-4">
              <div className="flex items-start justify-between gap-3 flex-wrap">
                <div>
                  <h2 className="text-sm font-bold text-white flex items-center gap-2">
                    <CloudDownload className="w-4 h-4 text-cyan-400" />
                    {tx('Uzak SSH Sunucusundan Geri Yükle', 'Restore from Remote SSH Server')}
                  </h2>
                  <p className="text-[11px] text-slate-400 mt-1">
                    {schedule?.remote_ssh?.host
                      ? `${schedule.remote_ssh.username}@${schedule.remote_ssh.host}:${schedule.remote_ssh.remote_dir}`
                      : tx('Önce "Yedek Al & Zamanla" sekmesinden Uzak SSH sunucusunu yapılandırın.', 'Configure Remote SSH settings in the Backup & Schedule tab first.')}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={fetchRemoteBackups}
                  disabled={loadingRemote || !schedule?.remote_ssh?.host}
                  className="px-3.5 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-200 text-xs font-semibold inline-flex items-center gap-1.5 disabled:opacity-50"
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${loadingRemote ? 'animate-spin' : ''}`} />
                  {loadingRemote ? tx('Bağlanıyor...', 'Fetching...') : tx('Uzak Yedekleri Listele', 'List Remote Backups')}
                </button>
              </div>

              {!remoteLoadedOnce ? (
                <div className="py-10 text-center text-xs text-slate-500 border border-dashed border-[#1e2b45] rounded-xl">
                  {schedule?.remote_ssh?.host
                    ? tx('Uzak SSH sunucusundaki .tar.gz yedeklerini görmek için "Uzak Yedekleri Listele" butonuna tıklayın.', 'Click "List Remote Backups" to browse .tar.gz archives on your remote SSH server.')
                    : tx('Uzak SSH sunucusu henüz tanımlanmamış.', 'No remote SSH backup server configured yet.')}
                </div>
              ) : remoteFiles.length === 0 ? (
                <div className="py-8 text-center text-xs text-slate-500 border border-dashed border-[#1e2b45] rounded-xl">
                  {tx('Uzak dizinde .tar.gz yedek dosyası bulunamadı.', 'No .tar.gz backup archives found in remote directory.')}
                </div>
              ) : (
                <div className="divide-y divide-[#1a253b] max-h-80 overflow-y-auto pr-1">
                  {remoteFiles.map((rf) => (
                    <div key={rf.filename} className="py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                      <div className="min-w-0">
                        <div className="text-xs font-mono font-semibold text-white truncate">{rf.filename}</div>
                        <div className="text-[11px] text-slate-400">
                          {fmtSize(rf.size_bytes)} {rf.modified_at ? `• ${new Date(rf.modified_at).toLocaleString()}` : ''}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <button
                          type="button"
                          disabled={remotePullingFile === rf.filename}
                          onClick={() => pullRemoteBackupOnly(rf)}
                          className="px-2.5 py-1.5 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 text-[11px] font-medium inline-flex items-center gap-1 disabled:opacity-50"
                        >
                          <Download className="w-3 h-3" />
                          {remotePullingFile === rf.filename ? tx('Çekiliyor...', 'Pulling...') : tx('Sunucuya Çek', 'Pull')}
                        </button>
                        <button
                          type="button"
                          onClick={() => openRemoteRestoreModal(rf)}
                          className="px-2.5 py-1.5 rounded-lg bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-[11px] font-semibold inline-flex items-center gap-1"
                        >
                          <RotateCcw className="w-3 h-3" /> {tx('Geri Yükle', 'Restore')}
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {/* Create Manual Backup + Schedule & Remote SSH */}
      {activeTab === 'backup' && (
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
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
                  <Globe className="w-3.5 h-3.5" /> {tx('Site Yedeği', 'Single Site')}
                </div>
                <div className="text-[10px] opacity-75 mt-0.5">{tx('Dosyalar + DB', 'Files + DB')}</div>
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
                  <Server className="w-3.5 h-3.5" /> {tx('Tam Sunucu', 'Full Server')}
                </div>
                <div className="text-[10px] opacity-75 mt-0.5">{tx('Tüm Siteler + DB', 'All Sites + DBs')}</div>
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
            <div className="space-y-2 text-xs text-slate-300">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={incFiles}
                  onChange={(e) => setIncFiles(e.target.checked)}
                  className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
                />
                {tx('Site Dosyalarını Dahil Et', 'Include Site Files')}
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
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

          {isAdmin && schedule?.remote_ssh?.enabled && schedule.remote_ssh.host && (
            <label className="flex items-center gap-2 text-xs text-cyan-200 cursor-pointer p-2.5 rounded-xl bg-cyan-500/10 border border-cyan-500/25">
              <input
                type="checkbox"
                checked={uploadRemoteNow}
                onChange={(e) => setUploadRemoteNow(e.target.checked)}
                className="rounded border-slate-600 bg-[#090d16] text-cyan-500"
              />
              {tx(
                `Uzak SSH sunucusuna da aktar (${schedule.remote_ssh.host})`,
                `Also upload to Remote SSH (${schedule.remote_ssh.host})`,
              )}
            </label>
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

        {/* Automated Backup Schedule & Remote SSH Off-Site Settings (Admin only) */}
        {isAdmin && schedule && (
          <form onSubmit={saveSchedule} className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-5">
            {/* Schedule Header */}
            <div className="flex items-center justify-between flex-wrap gap-2">
              <h2 className="text-sm font-bold text-white flex items-center gap-2">
                <Clock className="w-4 h-4 text-amber-400" />
                {tx('Otomatik Yedekleme Zamanlaması & Uzak SSH', 'Automated Schedule & Remote SSH Backup')}
              </h2>
              <label className="inline-flex items-center gap-2 text-xs font-semibold text-slate-200 cursor-pointer px-3 py-1 rounded-lg bg-[#090d16] border border-[#1e2b45]">
                <input
                  type="checkbox"
                  checked={schedule.enabled}
                  onChange={(e) => updateSchedule({ enabled: e.target.checked })}
                  className="rounded border-slate-600 bg-[#090d16] text-emerald-500"
                />
                {schedule.enabled ? tx('Zamanlayıcı Aktif', 'Scheduler Enabled') : tx('Zamanlayıcı Kapalı', 'Scheduler Disabled')}
              </label>
            </div>

            {/* Weekly Count, Scope, Time, Local Retention */}
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">
                  {tx('Haftada Kaç Yedek', 'Backups Per Week')}
                </label>
                <select
                  value={schedule.backups_per_week}
                  onChange={(e) => onBackupsPerWeekChange(Number(e.target.value))}
                  className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
                >
                  <option value={1}>{tx('Haftada 1 kez', '1× / week')}</option>
                  <option value={2}>{tx('Haftada 2 kez', '2× / week')}</option>
                  <option value={3}>{tx('Haftada 3 kez', '3× / week')}</option>
                  <option value={4}>{tx('Haftada 4 kez', '4× / week')}</option>
                  <option value={5}>{tx('Haftada 5 kez', '5× / week')}</option>
                  <option value={6}>{tx('Haftada 6 kez', '6× / week')}</option>
                  <option value={7}>{tx('Haftada 7 kez (Her Gün)', '7× / week (Daily)')}</option>
                </select>
              </div>
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Kapsam', 'Scope')}</label>
                <select
                  value={schedule.scope}
                  onChange={(e) => updateSchedule({ scope: e.target.value as 'sites' | 'full' })}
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
                    onChange={(e) => updateSchedule({ hour: Number(e.target.value) })}
                    className="w-1/2 px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono text-center"
                  />
                  <input
                    type="number"
                    min={0}
                    max={59}
                    value={schedule.minute}
                    onChange={(e) => updateSchedule({ minute: Number(e.target.value) })}
                    className="w-1/2 px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono text-center"
                  />
                </div>
              </div>
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Yerel Saklama (Adet)', 'Local Keep')}</label>
                <input
                  type="number"
                  min={1}
                  max={60}
                  value={schedule.retention}
                  onChange={(e) => updateSchedule({ retention: Number(e.target.value) })}
                  className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                />
              </div>
            </div>

            {/* Interactive Weekday Pills */}
            <div className="space-y-1.5">
              <div className="text-[11px] text-slate-400 flex items-center justify-between">
                <span>{tx('Yedekleme Günleri (İsteğe bağlı özelleştirin)', 'Backup Days (Click to customize)')}</span>
                <span className="font-mono text-emerald-300">
                  {tx(`Haftada ${schedule.weekdays.length} gün`, `${schedule.weekdays.length} day(s) / week`)}
                </span>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {WEEKDAYS.map((d) => {
                  const active = schedule.weekdays.includes(d.id)
                  return (
                    <button
                      key={d.id}
                      type="button"
                      onClick={() => toggleWeekday(d.id)}
                      className={`px-3 py-1.5 rounded-lg text-xs font-semibold border transition ${
                        active
                          ? 'bg-emerald-500/20 border-emerald-500/50 text-emerald-300'
                          : 'bg-[#090d16] border-[#1e2b45] text-slate-500 hover:text-slate-300'
                      }`}
                    >
                      {d.label}
                    </button>
                  )
                })}
              </div>
            </div>

            {/* Remote SSH Off-Site Backup Section */}
            <div className="p-4 rounded-2xl bg-[#090d16] border border-cyan-500/25 space-y-4">
              <div className="flex items-center justify-between flex-wrap gap-2">
                <div>
                  <h3 className="text-xs font-bold text-cyan-300 flex items-center gap-1.5">
                    <CloudUpload className="w-4 h-4" />
                    {tx('Uzak Sunucu SSH Yedekleme (Off-Site)', 'Remote Server SSH Backup (Off-Site)')}
                  </h3>
                  <p className="text-[11px] text-slate-400 mt-0.5">
                    {tx(
                      'Yedek oluşturulduktan sonra uzak sunucuya SSH ile aktarılır ve aktarım doğrulanınca uzak sunucudaki önceki yedek otomatik temizlenir.',
                      'Uploads each backup over SSH to a remote server and prunes previous remote backup(s) only after verifying the new upload completed.',
                    )}
                  </p>
                </div>
                <label className="inline-flex items-center gap-2 text-xs font-semibold text-white cursor-pointer">
                  <input
                    type="checkbox"
                    checked={schedule.remote_ssh.enabled}
                    onChange={(e) => updateRemote({ enabled: e.target.checked })}
                    className="rounded border-slate-600 bg-[#0f1623] text-cyan-500"
                  />
                  {schedule.remote_ssh.enabled ? tx('Uzak SSH Aktif', 'Remote SSH On') : tx('Kapalı', 'Off')}
                </label>
              </div>

              {schedule.remote_ssh.enabled && (
                <div className="space-y-3.5 pt-1">
                  <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Uzak Sunucu IP / Hostname', 'Remote Host / IP')}</label>
                      <input
                        type="text"
                        required
                        value={schedule.remote_ssh.host}
                        onChange={(e) => updateRemote({ host: e.target.value })}
                        placeholder="192.168.1.50 veya backup.domain.com"
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1">SSH Port</label>
                      <input
                        type="number"
                        min={1}
                        max={65535}
                        value={schedule.remote_ssh.port}
                        onChange={(e) => updateRemote({ port: Number(e.target.value) })}
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('SSH Kullanıcısı', 'SSH Username')}</label>
                      <input
                        type="text"
                        required
                        value={schedule.remote_ssh.username}
                        onChange={(e) => updateRemote({ username: e.target.value })}
                        placeholder="root"
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Kimlik Doğrulama', 'Authentication')}</label>
                      <select
                        value={schedule.remote_ssh.auth_type}
                        onChange={(e) => updateRemote({ auth_type: e.target.value as 'password' | 'key' })}
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs text-white"
                      >
                        <option value="password">{tx('SSH Şifresi', 'SSH Password')}</option>
                        <option value="key">{tx('SSH Private Key', 'SSH Private Key')}</option>
                      </select>
                    </div>
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Uzak Hedef Dizin', 'Remote Backup Directory')}</label>
                      <input
                        type="text"
                        required
                        value={schedule.remote_ssh.remote_dir}
                        onChange={(e) => updateRemote({ remote_dir: e.target.value })}
                        placeholder="/var/backups/velopanel-remote"
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                  </div>

                  {schedule.remote_ssh.auth_type === 'password' ? (
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1 flex items-center gap-1.5">
                        <KeyRound className="w-3 h-3 text-amber-400" />
                        {tx('SSH Şifresi', 'SSH Password')}
                        {schedule.remote_ssh.has_password && (
                          <span className="text-[10px] text-emerald-400 font-medium">
                            ({tx('Kayıtlı — değiştirmek istemiyorsanız boş bırakın', 'Saved — leave blank to keep')})
                          </span>
                        )}
                      </label>
                      <input
                        type="password"
                        value={remotePassword}
                        onChange={(e) => {
                          setRemotePassword(e.target.value)
                          markDirty(true)
                        }}
                        placeholder={schedule.remote_ssh.has_password ? '••••••••••••' : tx('Uzak sunucu SSH şifresi', 'Remote server SSH password')}
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                      />
                    </div>
                  ) : (
                    <div>
                      <label className="block text-[11px] text-slate-400 mb-1 flex items-center gap-1.5">
                        <KeyRound className="w-3 h-3 text-amber-400" />
                        {tx('SSH Private Key (OpenSSH / PEM)', 'SSH Private Key (OpenSSH / PEM)')}
                        {schedule.remote_ssh.has_private_key && (
                          <span className="text-[10px] text-emerald-400 font-medium">
                            ({tx('Kayıtlı — değiştirmek istemiyorsanız boş bırakın', 'Saved — leave blank to keep')})
                          </span>
                        )}
                      </label>
                      <textarea
                        rows={3}
                        value={remoteKey}
                        onChange={(e) => {
                          setRemoteKey(e.target.value)
                          markDirty(true)
                        }}
                        placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;..."
                        className="w-full px-3 py-2 bg-[#0f1623] border border-[#1e2b45] rounded-xl text-[11px] font-mono text-white"
                      />
                    </div>
                  )}

                  {/* Remote Pruning & Local Cleanup Options */}
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-center pt-1">
                    <label className="sm:col-span-2 flex items-start gap-2 text-xs text-slate-200 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={schedule.remote_ssh.prune_previous}
                        onChange={(e) => updateRemote({ prune_previous: e.target.checked })}
                        className="mt-0.5 rounded border-slate-600 bg-[#0f1623] text-emerald-500"
                      />
                      <span>
                        {tx(
                          'Yeni yedek uzak sunucuya başarıyla aktarıldığında önceki yedeği temizle',
                          'Clean up previous remote backup(s) after new upload succeeds',
                        )}
                      </span>
                    </label>
                    {schedule.remote_ssh.prune_previous && (
                      <div>
                        <label className="block text-[10px] text-slate-400 mb-1">
                          {tx('Uzakta Tutulacak Adet', 'Remote Keep Count')}
                        </label>
                        <input
                          type="number"
                          min={1}
                          max={30}
                          value={schedule.remote_ssh.remote_keep}
                          onChange={(e) => updateRemote({ remote_keep: Number(e.target.value) })}
                          className="w-full px-2.5 py-1.5 bg-[#0f1623] border border-[#1e2b45] rounded-lg text-xs font-mono text-white"
                        />
                      </div>
                    )}
                  </div>

                  <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={schedule.remote_ssh.delete_local}
                      onChange={(e) => updateRemote({ delete_local: e.target.checked })}
                      className="rounded border-slate-600 bg-[#0f1623] text-amber-500"
                    />
                    {tx(
                      'Uzak sunucuya yükleme doğrulandıktan sonra bu sunucudaki yerel kopyayı sil (disk tasarrufu)',
                      'Delete local archive after verified remote upload (saves local disk)',
                    )}
                  </label>

                  {/* Test SSH Connection Button + Result */}
                  <div className="flex flex-wrap items-center gap-3 pt-1">
                    <button
                      type="button"
                      onClick={testRemoteSSH}
                      disabled={testingSSH || !schedule.remote_ssh.host}
                      className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/35 text-cyan-200 text-xs font-semibold disabled:opacity-50"
                    >
                      <PlugZap className={`w-3.5 h-3.5 ${testingSSH ? 'animate-pulse' : ''}`} />
                      {testingSSH ? tx('Bağlantı Test Ediliyor...', 'Testing SSH...') : tx('SSH Bağlantısını Test Et', 'Test SSH Connection')}
                    </button>
                    {sshTestRes && (
                      <span className="inline-flex items-center gap-1.5 text-[11px] text-emerald-300 font-mono">
                        <CheckCircle2 className="w-3.5 h-3.5" />
                        {sshTestRes.hostname} • {sshTestRes.remote_dir} • {tx('Boş', 'Free')}: {sshTestRes.disk_free} ({sshTestRes.existing_files} {tx('arşiv', 'archives')})
                      </span>
                    )}
                  </div>

                  {schedule.remote_ssh.last_sync_at && (
                    <div className="text-[11px] font-mono text-slate-400 bg-[#0f1623] border border-[#1a253b] rounded-lg px-3 py-2">
                      {tx('Son Uzak SSH Aktarımı', 'Last Remote Sync')}: {schedule.remote_ssh.last_sync_at} ({schedule.remote_ssh.last_sync_status}) — {schedule.remote_ssh.last_sync_message}
                    </div>
                  )}
                </div>
              )}
            </div>

            {schedRunning && (
              <div className="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/30 space-y-2.5">
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <div className="text-xs font-semibold text-emerald-200 flex items-center gap-2">
                    <RefreshCw className="w-3.5 h-3.5 animate-spin text-emerald-400" />
                    <span>
                      {schedProgress?.current_site
                        ? `${schedProgress.current_site} — ${phaseLabel(schedProgress.phase)}`
                        : phaseLabel(schedProgress?.phase)}
                    </span>
                  </div>
                  <div className="text-[11px] font-mono text-emerald-300">
                    {schedProgress && schedProgress.total > 0
                      ? `${schedProgress.completed} / ${schedProgress.total} ${tx('tamamlandı', 'completed')}`
                      : tx('Başlatılıyor...', 'Starting...')}
                  </div>
                </div>
                {schedProgress && schedProgress.total > 0 && (
                  <div className="w-full h-1.5 bg-[#090d16] rounded-full overflow-hidden">
                    <div
                      className="h-full bg-emerald-400 transition-all duration-500"
                      style={{ width: `${Math.min(100, Math.max(5, Math.round((schedProgress.completed / schedProgress.total) * 100)))}%` }}
                    />
                  </div>
                )}
                {schedProgress?.live_log && (
                  <pre className="text-[11px] font-mono text-emerald-100/90 bg-[#070a12] border border-emerald-500/20 rounded-lg p-2.5 max-h-40 overflow-auto whitespace-pre-wrap">
                    {schedProgress.live_log}
                  </pre>
                )}
              </div>
            )}

            {!schedRunning && schedule.last_run_at && (
              <div className="space-y-1.5">
                <div className="text-[11px] text-slate-400 flex items-center gap-1.5 font-mono">
                  <Terminal className="w-3.5 h-3.5 text-emerald-400" />
                  {tx('Son Çalışma', 'Last Run')}: {schedule.last_run_at} ({schedule.last_status})
                </div>
                {schedule.last_log && (
                  <pre className="text-[11px] font-mono text-slate-300 bg-[#070a12] border border-[#1a253b] rounded-xl p-3 max-h-44 overflow-auto whitespace-pre-wrap">
                    {schedule.last_log}
                  </pre>
                )}
              </div>
            )}

            <div className="flex items-center gap-2 pt-1">
              <button
                type="submit"
                disabled={savingSched}
                className={`flex-1 py-2.5 px-4 rounded-xl text-slate-950 font-semibold text-xs inline-flex items-center justify-center gap-1.5 transition ${
                  scheduleDirty
                    ? 'bg-amber-400 hover:bg-amber-300 shadow-lg shadow-amber-500/20'
                    : 'bg-cyan-500 hover:bg-cyan-400'
                }`}
              >
                <Save className="w-3.5 h-3.5" />
                {savingSched
                  ? tx('Kaydediliyor...', 'Saving...')
                  : scheduleDirty
                    ? tx('Değişiklikleri Kaydet *', 'Save Changes *')
                    : tx('Ayarları Kaydet', 'Save Backup Settings')}
              </button>
              {schedRunning ? (
                <button
                  type="button"
                  onClick={stopScheduledNow}
                  disabled={stoppingSched || schedProgress?.phase === 'stopping'}
                  className="py-2.5 px-4 rounded-xl bg-rose-500/20 hover:bg-rose-500/30 text-rose-200 border border-rose-500/40 text-xs font-semibold inline-flex items-center gap-1.5 disabled:opacity-50"
                >
                  <Square className="w-3.5 h-3.5 fill-current" />
                  {schedProgress?.phase === 'stopping' ? tx('Durduruluyor...', 'Stopping...') : tx('Durdur', 'Stop')}
                </button>
              ) : (
                <button
                  type="button"
                  onClick={triggerScheduledNow}
                  disabled={runningSched}
                  className="py-2.5 px-4 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-200 border border-[#1e2b45] text-xs font-medium inline-flex items-center gap-1.5"
                >
                  <Play className="w-3.5 h-3.5 text-emerald-400" />
                  {runningSched ? tx('Başlatılıyor...', 'Starting...') : tx('Şimdi Çalıştır', 'Run Now')}
                </button>
              )}
            </div>
          </form>
        )}
      </div>
      )}

      {restoreLog && (
        <div className="bg-[#090d16] border border-emerald-500/30 rounded-2xl p-4 space-y-2">
          <div className="flex items-center justify-between text-xs font-semibold text-emerald-300">
            <span className="inline-flex items-center gap-1.5">
              <CheckCircle2 className="w-4 h-4" /> {tx('Geri Yükleme Günlüğü', 'Restore Output Log')}
            </span>
            <button type="button" onClick={() => setRestoreLog('')} className="text-slate-400 hover:text-white">
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
          <pre className="text-xs font-mono text-emerald-200 overflow-x-auto whitespace-pre-wrap">{restoreLog}</pre>
        </div>
      )}

      {/* Remote SSH Restore Confirmation Modal */}
      {remoteRestoreTarget && (
        <div className="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4">
          <form
            onSubmit={runRemoteRestore}
            className="bg-[#0f1623] border border-cyan-500/40 rounded-2xl p-6 max-w-md w-full space-y-4 shadow-2xl"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-white flex items-center gap-2">
                <CloudDownload className="w-4 h-4 text-cyan-400" />
                {tx('Uzak SSH Yedeğini Geri Yükle', 'Restore Remote SSH Backup')}
              </h3>
              <button type="button" onClick={() => setRemoteRestoreTarget(null)} className="text-slate-400 hover:text-white">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="text-xs text-slate-300 space-y-1">
              <div className="font-mono text-cyan-300 text-[11px] break-all">{remoteRestoreTarget.filename}</div>
              <div className="text-slate-400">{fmtSize(remoteRestoreTarget.size_bytes)}</div>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setRemoteRestoreScope('site')}
                className={`p-2 rounded-xl border text-xs font-semibold ${
                  remoteRestoreScope === 'site' ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-200' : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                }`}
              >
                {tx('Tek Site', 'Single Site')}
              </button>
              <button
                type="button"
                onClick={() => setRemoteRestoreScope('full')}
                className={`p-2 rounded-xl border text-xs font-semibold ${
                  remoteRestoreScope === 'full' ? 'bg-cyan-500/15 border-cyan-500/40 text-cyan-200' : 'bg-[#090d16] border-[#1e2b45] text-slate-400'
                }`}
              >
                {tx('Tam Sunucu', 'Full Server')}
              </button>
            </div>

            {remoteRestoreScope === 'site' && (
              <div>
                <label className="block text-[11px] text-slate-400 mb-1">{tx('Hedef Site', 'Target Site')}</label>
                <select
                  required
                  value={remoteRestoreSiteId}
                  onChange={(e) => setRemoteRestoreSiteId(e.target.value)}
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

            <div className="space-y-2 text-xs text-slate-200">
              <label className="flex items-center gap-2 cursor-pointer">
                <input type="checkbox" checked={remoteRestoreFiles} onChange={(e) => setRemoteRestoreFiles(e.target.checked)} />
                {tx('Site Dosyalarını Geri Yükle', 'Restore Site Files')}
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <input type="checkbox" checked={remoteRestoreDB} onChange={(e) => setRemoteRestoreDB(e.target.checked)} />
                {tx('MySQL Veritabanlarını Geri Yükle', 'Restore MySQL Databases')}
              </label>
              <label className="flex items-center gap-2 cursor-pointer text-slate-400">
                <input type="checkbox" checked={remoteKeepLocal} onChange={(e) => setRemoteKeepLocal(e.target.checked)} />
                {tx('Çekilen arşivi yerel yedek listesinde tut', 'Keep pulled archive in local backups')}
              </label>
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setRemoteRestoreTarget(null)} className="px-4 py-2 rounded-xl bg-[#131c2e] text-slate-300 text-xs font-medium">
                {tx('İptal', 'Cancel')}
              </button>
              <button
                type="submit"
                disabled={remoteRestoring || (!remoteRestoreFiles && !remoteRestoreDB)}
                className="px-4 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 disabled:opacity-50 text-slate-950 font-semibold text-xs"
              >
                {remoteRestoring ? tx('Çekiliyor & Geri Yükleniyor...', 'Pulling & Restoring...') : tx('Çek ve Geri Yükle', 'Pull & Restore')}
              </button>
            </div>
          </form>
        </div>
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
              {(restoreTarget.filename.toLowerCase().endsWith('.sql') || restoreTarget.filename.toLowerCase().endsWith('.sql.gz')) && (
                <div className="pt-2">
                  <label className="block text-[11px] text-slate-400 mb-1">{tx('Hedef MySQL Veritabanı', 'Target MySQL Database')}</label>
                  <select
                    value={restoreDBName}
                    onChange={(e) => setRestoreDBName(e.target.value)}
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs font-mono text-white"
                  >
                    <option value="">{tx('Otomatik (site veritabanı)', 'Auto (site linked database)')}</option>
                    {databases
                      .filter((d) => !restoreTarget.site_id || d.site_id === restoreTarget.site_id)
                      .map((d) => (
                        <option key={d.id} value={d.name}>
                          {d.name} ({d.username})
                        </option>
                      ))}
                  </select>
                </div>
              )}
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
        <div className="flex items-center justify-between flex-wrap gap-2">
          <h2 className="text-sm font-bold text-white">
            {tx('Mevcut Yedek Arşivleri', 'Backup Archives')} ({backups.length})
          </h2>
          <button
            type="button"
            onClick={() => {
              setActiveTab('restore')
              window.scrollTo({ top: 0, behavior: 'smooth' })
            }}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/35 text-amber-300 text-xs font-semibold transition"
          >
            <Upload className="w-3.5 h-3.5" /> {tx('Yedek Yükle (Upload)', 'Upload Backup')}
          </button>
        </div>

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
