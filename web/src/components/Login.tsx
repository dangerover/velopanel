import React, { useState } from 'react'
import { Zap, Lock, User, ArrowRight, ShieldCheck, ExternalLink, Layers } from 'lucide-react'
import { api } from '../api'
import { useI18n, LangSwitch } from '../i18n'
import { ThemeSwitch } from '../theme'

import type { AuthMe } from '../types'

interface Props {
  mode: 'linux' | 'mock'
  version: string
  panelMode?: 'admin' | 'hosting'
  adminPort?: number
  adminTlsPort?: number
  hostingPort?: number
  hostingTlsPort?: number
  onLogin: (auth: AuthMe) => void
}

export function Login({
  mode,
  version,
  panelMode = 'admin',
  adminPort = 8080,
  adminTlsPort = 8443,
  hostingPort = 2082,
  hostingTlsPort = 2083,
  onLogin,
}: Props) {
  const { tx } = useI18n()
  const isHosting = panelMode === 'hosting'
  const isHttps = typeof window !== 'undefined' && window.location.protocol === 'https:'
  const host = typeof window !== 'undefined' ? window.location.hostname : 'localhost'
  const switchPortalUrl = isHosting
    ? `${isHttps ? 'https' : 'http'}://${host}:${isHttps ? adminTlsPort : adminPort}/`
    : `${isHttps ? 'https' : 'http'}://${host}:${isHttps ? hostingTlsPort : hostingPort}/`
  const [username, setUsername] = useState('')
  const [code,setCode]=useState('')
  const [password, setPassword] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const res = await api.login(username, password, code)
      if (res.role === "admin" && (res as any).mfa_required) { location.reload();return }
      onLogin({
        authenticated: true,
        username: res.username,
        uses_root_password: res.uses_root_password,
        role: res.role,
        site_id: res.site_id,
        site_domain: res.site_domain,
        permissions: res.permissions,
        mode: res.mode,
        version: res.version,
        panel_mode: (res as any).panel_mode || panelMode,
        admin_port: (res as any).admin_port || adminPort,
        admin_tls_port: (res as any).admin_tls_port || adminTlsPort,
        hosting_port: (res as any).hosting_port || hostingPort,
        hosting_tls_port: (res as any).hosting_tls_port || hostingTlsPort,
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
          <div
            className={`inline-flex items-center justify-center w-14 h-14 rounded-2xl text-slate-950 shadow-lg mb-4 ${
              isHosting
                ? 'bg-gradient-to-br from-cyan-400 to-indigo-500 shadow-cyan-500/25'
                : 'bg-gradient-to-br from-emerald-400 to-cyan-500 shadow-emerald-500/25'
            }`}
          >
            {isHosting ? <Layers className="w-7 h-7 stroke-[2.3]" /> : <Zap className="w-7 h-7 stroke-[2.5]" />}
          </div>
          <div className="flex items-center justify-center gap-2">
            <h1 className="text-2xl font-bold tracking-tight text-white">
              {isHosting ? 'VeloHost' : 'VeloPanel'}
            </h1>
            <span
              className={`px-2 py-0.5 rounded-full text-[11px] font-mono font-semibold border ${
                isHosting
                  ? 'bg-cyan-500/15 border-cyan-500/35 text-cyan-300'
                  : 'bg-emerald-500/15 border-emerald-500/35 text-emerald-300'
              }`}
            >
              {isHosting ? `:${hostingPort} / :${hostingTlsPort}` : `:${adminPort} / :${adminTlsPort}`}
            </span>
          </div>
          <p className="text-sm text-slate-400 mt-1">
            {isHosting
              ? tx('VeloHost — Özel Hosting Paneli Girişi', 'VeloHost — Dedicated Hosting Panel Login')
              : tx('VeloPanel — Root Sunucu Yönetim Paneli', 'VeloPanel — Root Server Management Panel')}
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
                placeholder={mode === 'linux' ? tx('Yönetici veya site kullanıcı adı', 'Administrator or site username') : 'admin'}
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

          <input aria-label="MFA" autoComplete="one-time-code" value={code} onChange={e=>setCode(e.target.value.trim())} placeholder={tx('2FA veya kurtarma kodu (etkinse)','2FA or recovery code (if enabled)')} className="w-full rounded-xl px-4 py-3 border border-slate-700 bg-slate-950 text-sm" />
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
              {tx('Yönetici veya hosting hesabınla giriş yap.', 'Sign in with an administrator or hosting account.')}
            </p>
          )}

          <div className="pt-3 border-t border-[#1e2b45] flex items-center justify-between gap-2 flex-wrap text-xs text-slate-500">
            <span className="inline-flex items-center gap-1.5">
              <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
              v{version}
            </span>
            <a
              href={switchPortalUrl}
              className="inline-flex items-center gap-1 text-cyan-400 hover:text-cyan-300 font-medium transition"
            >
              {isHosting
                ? tx(`VeloPanel Yönetim (:${isHttps ? adminTlsPort : adminPort})`, `VeloPanel Admin (:${isHttps ? adminTlsPort : adminPort})`)
                : tx(`VeloHost (:${isHttps ? hostingTlsPort : hostingPort})`, `VeloHost (:${isHttps ? hostingTlsPort : hostingPort})`)}
              <ExternalLink className="w-3 h-3" />
            </a>
          </div>
        </form>
      </div>
    </div>
  )
}
