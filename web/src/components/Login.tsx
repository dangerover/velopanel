import React, { useState } from 'react'
import { Zap, Lock, User, ArrowRight, ShieldCheck } from 'lucide-react'
import { api } from '../api'
import { useI18n, LangSwitch } from '../i18n'
import { ThemeSwitch } from '../theme'

import type { AuthMe } from '../types'

interface Props {
  mode: 'linux' | 'mock'
  version: string
  onLogin: (auth: AuthMe) => void
}

export function Login({ mode, version, onLogin }: Props) {
  const { tx } = useI18n()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const res = await api.login(username, password)
      onLogin({
        authenticated: true,
        username: res.username,
        role: res.role,
        site_id: res.site_id,
        site_domain: res.site_domain,
        permissions: res.permissions,
        mode: res.mode,
        version: res.version,
      })
    } catch (err: any) {
      setError(err.message || tx('Giriş başarısız', 'Login failed'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="vp-login-shell min-h-screen flex items-center justify-center p-4 bg-[radial-gradient(ellipse_at_top,_rgba(16,185,129,0.12),_transparent_60%),#090d16] relative">
      <div className="absolute top-5 right-5 flex items-center gap-2">
        <ThemeSwitch compact />
        <LangSwitch />
      </div>
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-gradient-to-br from-emerald-400 to-cyan-500 text-slate-950 shadow-lg shadow-emerald-500/25 mb-4">
            <Zap className="w-7 h-7 stroke-[2.5]" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-white">VeloPanel</h1>
          <p className="text-sm text-slate-400 mt-1">
            {tx('Root Yönetici veya Site Paneli Girişi', 'Root Admin or Site Panel Login')}
          </p>
        </div>

        <form
          onSubmit={submit}
          className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 sm:p-8 shadow-2xl space-y-5"
        >
          {error && (
            <div className="bg-rose-500/10 border border-rose-500/30 text-rose-300 text-sm px-4 py-3 rounded-xl">
              {error}
            </div>
          )}

          <div>
            <label className="block text-xs font-medium text-slate-400 uppercase tracking-wider mb-2">
              {tx('Kullanıcı Adı', 'Username')}
            </label>
            <div className="relative">
              <User className="w-4 h-4 text-slate-500 absolute left-3.5 top-1/2 -translate-y-1/2" />
              <input
                type="text"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="w-full pl-10 pr-4 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-slate-100 focus:outline-none focus:border-emerald-500 transition"
                placeholder={mode === 'linux' ? tx('root veya site kullanıcı adı', 'root or site username') : 'admin'}
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 uppercase tracking-wider mb-2">
              {tx('Şifre', 'Password')}
            </label>
            <div className="relative">
              <Lock className="w-4 h-4 text-slate-500 absolute left-3.5 top-1/2 -translate-y-1/2" />
              <input
                type="password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full pl-10 pr-4 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-slate-100 focus:outline-none focus:border-emerald-500 transition"
                placeholder="••••••••••••"
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full flex items-center justify-center gap-2 py-2.5 px-4 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold transition shadow-lg shadow-emerald-500/20"
          >
            {loading ? tx('Giriş yapılıyor...', 'Signing in...') : tx('Panele Giriş Yap', 'Sign In to Panel')}
            {!loading && <ArrowRight className="w-4 h-4" />}
          </button>

          {mode === 'linux' && (
            <p className="text-[11px] text-center text-slate-400">
              {tx(
                'Sistem yöneticisi: Linux "root" kullanıcı adı ve şifresi ile • Site kullanıcıları: kendi panel hesaplarıyla giriş yapar.',
                'Admin: sign in with Linux "root" credentials • Site users: sign in with their own panel accounts.',
              )}
            </p>
          )}

          <div className="pt-3 border-t border-[#1e2b45] flex items-center justify-between text-xs text-slate-500">
            <span className="inline-flex items-center gap-1.5">
              <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
              v{version}
            </span>
            <span className="px-2 py-0.5 rounded-full bg-slate-800/80 text-slate-300 uppercase text-[10px] font-semibold">
              {mode === 'linux' ? 'Linux Production' : tx('Demo / Mock Modu', 'Demo / Mock Mode')}
            </span>
          </div>
        </form>
      </div>
    </div>
  )
}
