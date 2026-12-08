import React, { useState } from 'react'
import { Shield, KeyRound, Server, Save } from 'lucide-react'
import { api } from '../api'

interface Props {
  username: string
  mode: 'linux' | 'mock'
  version: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function SettingsView({ username, mode, version, notify }: Props) {
  const [curPass, setCurPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [confirmPass, setConfirmPass] = useState('')
  const [saving, setSaving] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (newPass !== confirmPass) {
      notify('Yeni şifreler eşleşmiyor', 'err')
      return
    }
    setSaving(true)
    try {
      await api.changePassword(curPass, newPass)
      notify('Yönetici şifresi başarıyla güncellendi!')
      setCurPass('')
      setNewPass('')
      setConfirmPass('')
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6 max-w-3xl">
      <div>
        <h2 className="text-xl font-bold text-white">Ayarlar & Güvenlik</h2>
        <p className="text-xs text-slate-400 mt-1">Panel erişim güvenliği ve sistem bilgileri</p>
      </div>

      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
        <h3 className="text-sm font-bold text-white flex items-center gap-2">
          <KeyRound className="w-4 h-4 text-emerald-400" /> Yönetici Şifresi Değiştir ({username})
        </h3>
        <form onSubmit={submit} className="space-y-4 max-w-md">
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">Mevcut Şifre</label>
            <input
              type="password"
              required
              value={curPass}
              onChange={(e) => setCurPass(e.target.value)}
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">Yeni Şifre (en az 8 karakter)</label>
            <input
              type="password"
              required
              minLength={8}
              value={newPass}
              onChange={(e) => setNewPass(e.target.value)}
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">Yeni Şifre (Tekrar)</label>
            <input
              type="password"
              required
              minLength={8}
              value={confirmPass}
              onChange={(e) => setConfirmPass(e.target.value)}
              className="w-full px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
            />
          </div>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm transition"
          >
            <Save className="w-4 h-4" /> {saving ? 'Güncelleniyor...' : 'Şifreyi Güncelle'}
          </button>
        </form>
      </div>

      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-3">
        <h3 className="text-sm font-bold text-white flex items-center gap-2">
          <Server className="w-4 h-4 text-cyan-400" /> VeloPanel Sistem Bilgisi
        </h3>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">Panel Sürümü</div>
            <div className="text-white font-semibold mt-1">VeloPanel v{version}</div>
          </div>
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">Çalışma Modu</div>
            <div className="text-emerald-300 font-semibold mt-1 uppercase">{mode}</div>
          </div>
          <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b]">
            <div className="text-slate-500">Mimari</div>
            <div className="text-white font-semibold mt-1">Go Single-Binary + React</div>
          </div>
        </div>
        <div className="flex items-start gap-2.5 text-xs text-slate-400 pt-2">
          <Shield className="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
          <span>
            Güvenlik önerisi: Kurulum sonrası sunucunuzun SSH root şifresini değiştirmeniz ve panel şifrenizi güncellemeniz önerilir.
          </span>
        </div>
      </div>
    </div>
  )
}
