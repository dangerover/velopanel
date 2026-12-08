import React, { useEffect, useRef, useState } from 'react'
import {
  Folder,
  FileCode,
  FileArchive,
  Upload,
  FolderPlus,
  FilePlus,
  Trash2,
  ArrowUp,
  Save,
  X,
  RefreshCw,
  Wrench,
  PackageOpen,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { FileEntry, Site } from '../types'

interface Props {
  site: Site
  notify: (msg: string, type?: 'ok' | 'err') => void
}

function fmtSize(b: number) {
  if (b < 1024) return `${b} B`
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`
  return `${(b / (1024 * 1024)).toFixed(2)} MB`
}

export function FileManager({ site, notify }: Props) {
  const { tx } = useI18n()
  const [cwd, setCwd] = useState('/' + site.public_subdir)
  const [files, setFiles] = useState<FileEntry[]>([])
  const [loading, setLoading] = useState(false)
  const [editing, setEditing] = useState<{ path: string; content: string } | null>(null)
  const [saving, setSaving] = useState(false)
  const uploadRef = useRef<HTMLInputElement>(null)

  const loadDir = async (dir = cwd) => {
    setLoading(true)
    try {
      const res = await api.listFiles(site.id, dir)
      setCwd(res.path)
      setFiles(res.files || [])
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadDir('/' + site.public_subdir)
  }, [site.id])

  const goUp = () => {
    if (cwd === '/' || !cwd) return
    const parts = cwd.split('/').filter(Boolean)
    parts.pop()
    loadDir('/' + parts.join('/'))
  }

  const openFile = async (entry: FileEntry) => {
    if (entry.is_dir) {
      loadDir(entry.path)
      return
    }
    try {
      const res = await api.readFile(site.id, entry.path)
      setEditing({ path: res.path, content: res.content })
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const saveEdit = async () => {
    if (!editing) return
    setSaving(true)
    try {
      await api.writeFile(site.id, editing.path, editing.content)
      notify(tx('Dosya kaydedildi', 'File saved'))
      setEditing(null)
      await loadDir()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const createFolder = async () => {
    const name = window.prompt(tx('Yeni klasör adı:', 'New folder name:'))
    if (!name?.trim()) return
    const target = (cwd === '/' ? '' : cwd) + '/' + name.trim()
    try {
      await api.mkdir(site.id, target)
      notify(tx('Klasör oluşturuldu', 'Folder created'))
      await loadDir()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const createFile = async () => {
    const name = window.prompt(tx('Yeni dosya adı (örn. info.php):', 'New file name (e.g. info.php):'))
    if (!name?.trim()) return
    const target = (cwd === '/' ? '' : cwd) + '/' + name.trim()
    try {
      await api.writeFile(site.id, target, '')
      setEditing({ path: target, content: '' })
      await loadDir()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]
    if (!f) return
    try {
      notify(tx(`Yükleniyor: ${f.name}...`, `Uploading: ${f.name}...`))
      await api.uploadFile(site.id, cwd, f)
      notify(tx(`${f.name} yüklendi`, `${f.name} uploaded`))
      await loadDir()
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      e.target.value = ''
    }
  }

  const unzip = async (entry: FileEntry) => {
    try {
      const res = await api.unzipFile(site.id, entry.path)
      notify(res.message || tx('Arşiv çıkarıldı', 'Archive extracted'))
      await loadDir()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const remove = async (entry: FileEntry) => {
    if (!window.confirm(tx(`"${entry.name}" kalıcı olarak silinsin mi?`, `Permanently delete "${entry.name}"?`))) return
    try {
      await api.deleteFile(site.id, entry.path)
      notify(tx('Silindi', 'Deleted'))
      await loadDir()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const fixPerms = async () => {
    try {
      await api.fixPermissions(site.id)
      notify(tx('www-data dosya izinleri düzeltildi', 'www-data file permissions fixed'))
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  return (
    <div className="space-y-4">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 bg-[#090d16] border border-[#1a253b] rounded-xl p-3">
        <div className="flex items-center gap-2 min-w-0">
          <button
            onClick={goUp}
            disabled={cwd === '/'}
            className="p-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] disabled:opacity-40 text-slate-200"
            title={tx('Üst Dizin', 'Parent Directory')}
          >
            <ArrowUp className="w-4 h-4" />
          </button>
          <span className="text-xs font-mono text-emerald-300 truncate">{cwd}</span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input ref={uploadRef} type="file" onChange={handleUpload} className="hidden" />
          <button
            onClick={() => uploadRef.current?.click()}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs transition"
          >
            <Upload className="w-3.5 h-3.5" /> {tx('Dosya / .zip Yükle', 'Upload File / .zip')}
          </button>
          <button
            onClick={createFile}
            className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs"
          >
            <FilePlus className="w-3.5 h-3.5" /> {tx('Yeni Dosya', 'New File')}
          </button>
          <button
            onClick={createFolder}
            className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-200 text-xs"
          >
            <FolderPlus className="w-3.5 h-3.5" /> {tx('Klasör', 'Folder')}
          </button>
          <button
            onClick={fixPerms}
            className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 text-xs"
            title={tx('Dosya sahipliğini www-data olarak düzelt', 'Fix file ownership to www-data')}
          >
            <Wrench className="w-3.5 h-3.5" /> {tx('İzinleri Düzelt', 'Fix Permissions')}
          </button>
          <button
            onClick={() => loadDir()}
            className="p-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-300"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Inline Code Editor */}
      {editing && (
        <div className="bg-[#090d16] border border-emerald-500/40 rounded-2xl overflow-hidden">
          <div className="flex items-center justify-between px-4 py-2.5 bg-[#0f1623] border-b border-[#1e2b45]">
            <span className="text-xs font-mono text-emerald-300">{editing.path}</span>
            <div className="flex items-center gap-2">
              <button
                onClick={saveEdit}
                disabled={saving}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs"
              >
                <Save className="w-3.5 h-3.5" /> {saving ? tx('Kaydediliyor...', 'Saving...') : tx('Kaydet', 'Save')}
              </button>
              <button
                onClick={() => setEditing(null)}
                className="p-1.5 rounded-lg bg-[#161f30] text-slate-300 hover:text-white"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
          </div>
          <textarea
            value={editing.content}
            onChange={(e) => setEditing({ ...editing, content: e.target.value })}
            rows={18}
            spellCheck={false}
            className="w-full p-4 bg-[#070a12] text-slate-100 font-mono text-xs leading-relaxed focus:outline-none resize-y"
          />
        </div>
      )}

      {/* File Table */}
      <div className="bg-[#090d16] border border-[#1a253b] rounded-xl overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-[#0f1623] text-slate-400 border-b border-[#1a253b]">
              <tr>
                <th className="py-2.5 px-4 font-medium">{tx('Ad', 'Name')}</th>
                <th className="py-2.5 px-4 font-medium">{tx('Boyut', 'Size')}</th>
                <th className="py-2.5 px-4 font-medium">{tx('İzin', 'Mode')}</th>
                <th className="py-2.5 px-4 font-medium text-right">{tx('İşlem', 'Actions')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#131c2e]">
              {files.length === 0 ? (
                <tr>
                  <td colSpan={4} className="py-8 text-center text-slate-500">
                    {tx('Bu klasör boş. PHP scriptinizi veya .zip arşivinizi yükleyebilirsiniz.', 'This directory is empty. Upload your PHP script or .zip archive.')}
                  </td>
                </tr>
              ) : (
                files.map((f) => {
                  const isZip = !f.is_dir && f.name.toLowerCase().endsWith('.zip')
                  return (
                    <tr key={f.path} className="hover:bg-[#11192b] transition">
                      <td className="py-2.5 px-4">
                        <button
                          onClick={() => openFile(f)}
                          className="inline-flex items-center gap-2 text-slate-100 hover:text-emerald-300 font-medium"
                        >
                          {f.is_dir ? (
                            <Folder className="w-4 h-4 text-amber-400 shrink-0" />
                          ) : isZip ? (
                            <FileArchive className="w-4 h-4 text-cyan-400 shrink-0" />
                          ) : (
                            <FileCode className="w-4 h-4 text-slate-400 shrink-0" />
                          )}
                          <span className="font-mono">{f.name}</span>
                        </button>
                      </td>
                      <td className="py-2.5 px-4 text-slate-400 font-mono">
                        {f.is_dir ? '—' : fmtSize(f.size)}
                      </td>
                      <td className="py-2.5 px-4 text-slate-500 font-mono">{f.mode}</td>
                      <td className="py-2.5 px-4 text-right space-x-1.5 whitespace-nowrap">
                        {isZip && (
                          <button
                            onClick={() => unzip(f)}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 font-medium"
                            title={tx('Bu dizine çıkar', 'Extract here')}
                          >
                            <PackageOpen className="w-3.5 h-3.5" /> {tx('Çıkar', 'Extract')}
                          </button>
                        )}
                        <button
                          onClick={() => remove(f)}
                          className="inline-flex items-center p-1 rounded hover:bg-rose-500/20 text-slate-500 hover:text-rose-300"
                          title={tx('Sil', 'Delete')}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </td>
                    </tr>
                  )
                })
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
