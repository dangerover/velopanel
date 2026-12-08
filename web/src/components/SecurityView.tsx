import React, { useEffect, useState } from 'react'
import {
  ShieldAlert,
  ShieldCheck,
  Flame,
  Ban,
  Unlock,
  Plus,
  Trash2,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  Lock,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { RateLimitStats, SecurityReport } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function SecurityView({ notify }: Props) {
  const { tx } = useI18n()
  const [sec, setSec] = useState<SecurityReport | null>(null)
  const [authStats, setAuthStats] = useState<RateLimitStats | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [hardenLog, setHardenLog] = useState('')

  // Firewall rule form
  const [fwPort, setFwPort] = useState('')
  const [fwProto, setFwProto] = useState('tcp')
  const [fwAction, setFwAction] = useState<'allow' | 'deny' | 'limit'>('allow')
  const [fwFrom, setFwFrom] = useState('')

  // Ban IP form
  const [banIP, setBanIP] = useState('')
  const [banJail, setBanJail] = useState('ufw')

  const load = async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const res = await api.securityStatus()
      setSec(res.security)
      setAuthStats(res.auth_stats)
      if (res.security.hardening_log) setHardenLog(res.security.hardening_log)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const applyHardening = async () => {
    setBusy(true)
    try {
      const res = await api.hardenSecurity()
      setHardenLog(res.log || '')
      notify(tx('Güvenlik sıkılaştırma (Fail2ban + sysctl + UFW) tamamlandı', 'Security hardening (Fail2ban + sysctl + UFW) applied'))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const addRule = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await api.addFirewallRule({
        port: fwPort.trim(),
        proto: fwProto,
        action: fwAction,
        from_ip: fwFrom.trim(),
      })
      notify(tx('UFW güvenlik duvarı kuralı eklendi', 'UFW firewall rule added'))
      setFwPort('')
      setFwFrom('')
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const deleteRule = async (idx: number) => {
    setBusy(true)
    try {
      await api.deleteFirewallRule(idx)
      notify(tx(`UFW kural #${idx} silindi`, `Deleted UFW rule #${idx}`))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const submitBan = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await api.banIP(banIP.trim(), banJail)
      notify(tx(`${banIP} engellendi (${banJail})`, `Banned ${banIP} (${banJail})`))
      setBanIP('')
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const unban = async (ip: string, jail: string) => {
    setBusy(true)
    try {
      await api.unbanIP(ip, jail)
      notify(tx(`${ip} engeli kaldırıldı (${jail})`, `Unbanned ${ip} (${jail})`))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  if (loading || !sec) {
    return <div className="text-slate-400 text-sm py-8">{tx('Güvenlik durumu taranıyor...', 'Auditing server security...')}</div>
  }

  const scoreColor =
    sec.score >= 85 ? 'text-emerald-400 border-emerald-500/40 bg-emerald-500/10' : sec.score >= 60 ? 'text-amber-300 border-amber-500/40 bg-amber-500/10' : 'text-rose-400 border-rose-500/40 bg-rose-500/10'

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2.5">
            <ShieldCheck className="w-6 h-6 text-emerald-400" />
            {tx('Güvenlik Merkezi & Güvenlik Duvarı', 'Security Center & Firewall')}
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            {tx(
              'UFW güvenlik duvarı, Fail2ban saldırı önleme, çekirdek sıkılaştırma (sysctl) ve brute-force koruması',
              'UFW firewall, Fail2ban intrusion prevention, kernel hardening (sysctl), and brute-force protection',
            )}
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={() => load()}
            className="px-3 py-2 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-300 text-xs font-medium inline-flex items-center gap-1.5 border border-[#1e2b45]"
          >
            <RefreshCw className="w-3.5 h-3.5" />
            {tx('Yenile', 'Refresh')}
          </button>
          <button
            onClick={applyHardening}
            disabled={busy}
            className="px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 text-xs font-semibold inline-flex items-center gap-1.5 shadow-lg shadow-emerald-500/20"
          >
            <Sparkles className="w-4 h-4" />
            {busy ? tx('Uygulanıyor...', 'Applying...') : tx('Güvenliği Optimize Et & Sıkılaştır', 'Optimize & Harden Security')}
          </button>
        </div>
      </div>

      {/* Security Score & Audit Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 flex flex-col justify-between">
          <div>
            <div className="text-xs uppercase tracking-wider text-slate-400 font-semibold">
              {tx('Sunucu Güvenlik Puanı', 'Server Security Score')}
            </div>
            <div className="mt-4 flex items-baseline gap-3">
              <div className={`text-4xl font-extrabold px-4 py-2 rounded-2xl border ${scoreColor}`}>
                {sec.score}
                <span className="text-base font-medium opacity-75">/100</span>
              </div>
              <div className="text-xs text-slate-400 leading-relaxed">
                {sec.score >= 85
                  ? tx('Güçlü üretim güvenlik seviyesi aktif.', 'Strong production security posture active.')
                  : tx('Eksik güvenlik önlemlerini tek tıkla sıkılaştırabilirsiniz.', 'Click "Optimize & Harden Security" to fix warnings.')}
              </div>
            </div>
          </div>

          {authStats && (
            <div className="mt-5 pt-4 border-t border-[#1a253b] text-xs text-slate-400 space-y-1">
              <div className="flex items-center justify-between">
                <span className="inline-flex items-center gap-1.5 text-slate-300 font-medium">
                  <Lock className="w-3.5 h-3.5 text-emerald-400" />
                  {tx('Panel Brute-Force Koruması', 'Panel Brute-Force Guard')}
                </span>
                <span className="text-emerald-400 font-mono font-semibold">{tx('Aktif', 'Active')}</span>
              </div>
              <div className="text-[11px] text-slate-500">
                {tx(
                  `${authStats.max_attempts} hatalı deneme / ${authStats.window_minutes} dk → ${authStats.lockout_minutes} dk kilit • Kilitli IP: ${authStats.locked_ips.length}`,
                  `${authStats.max_attempts} failed tries / ${authStats.window_minutes}m → ${authStats.lockout_minutes}m lockout • Locked IPs: ${authStats.locked_ips.length}`,
                )}
              </div>
            </div>
          )}
        </div>

        <div className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
          <div className="text-xs uppercase tracking-wider text-slate-400 font-semibold mb-3">
            {tx('Güvenlik Denetim Listesi', 'Security Audit Checklist')}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
            {sec.checks.map((c) => (
              <div
                key={c.id}
                className="flex items-start gap-2.5 p-3 rounded-xl bg-[#090d16] border border-[#1a253b]"
              >
                {c.status === 'ok' ? (
                  <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
                ) : c.status === 'warn' ? (
                  <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
                ) : (
                  <XCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
                )}
                <div className="min-w-0">
                  <div className="text-xs font-semibold text-white">{c.title}</div>
                  <div className="text-[11px] text-slate-400 mt-0.5">{c.detail}</div>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {hardenLog && (
        <pre className="bg-[#090d16] border border-[#1e2b45] rounded-2xl p-4 text-xs font-mono text-emerald-300 overflow-x-auto max-h-52">
          {hardenLog}
        </pre>
      )}

      {/* Fail2ban Jails + Quick IP Ban */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-white flex items-center gap-2">
              <ShieldAlert className="w-4 h-4 text-amber-400" />
              Fail2ban ({sec.fail2ban_active ? tx('Aktif', 'Active') : tx('Pasif', 'Inactive')})
            </h2>
            <span className="text-[11px] text-slate-400">
              {sec.jails.length} {tx('Aktif Jail', 'Active Jails')}
            </span>
          </div>

          {sec.jails.length === 0 ? (
            <div className="text-xs text-slate-500 py-4">
              {tx(
                'Fail2ban henüz aktif değil. Yukarıdaki "Güvenliği Optimize Et & Sıkılaştır" butonuyla SSH ve Pure-FTPd koruması otomatik kurulur.',
                'Fail2ban is not active yet. Click "Optimize & Harden Security" above to install and enable SSH & Pure-FTPd protection.',
              )}
            </div>
          ) : (
            <div className="space-y-3">
              {sec.jails.map((j) => (
                <div key={j.name} className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b] space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="font-mono text-xs font-bold text-cyan-300">{j.name}</span>
                    <div className="flex items-center gap-3 text-[11px]">
                      <span className="text-slate-400">
                        {tx('Hatalı', 'Failed')}: <b className="text-white">{j.currently_failed}</b>
                      </span>
                      <span className="text-rose-300">
                        {tx('Engelli', 'Banned')}: <b>{j.currently_banned}</b>
                      </span>
                      <span className="text-slate-400">
                        {tx('Toplam', 'Total')}: <b className="text-slate-200">{j.total_banned}</b>
                      </span>
                    </div>
                  </div>
                  {j.banned_ips.length > 0 && (
                    <div className="flex flex-wrap gap-1.5 pt-1">
                      {j.banned_ips.map((ip) => (
                        <span
                          key={ip}
                          className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-lg bg-rose-500/15 border border-rose-500/30 text-rose-200 font-mono text-[11px]"
                        >
                          {ip}
                          <button
                            onClick={() => unban(ip, j.name)}
                            disabled={busy}
                            title={tx('Engeli Kaldır', 'Unban IP')}
                            className="hover:text-emerald-300"
                          >
                            <Unlock className="w-3 h-3" />
                          </button>
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {/* Manual IP Ban */}
          <form onSubmit={submitBan} className="pt-3 border-t border-[#1a253b] flex flex-wrap gap-2">
            <input
              type="text"
              required
              value={banIP}
              onChange={(e) => setBanIP(e.target.value)}
              placeholder={tx('Engellenecek IP (örn. 1.2.3.4)', 'IP to ban (e.g. 1.2.3.4)')}
              className="flex-1 min-w-[160px] px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
            />
            <select
              value={banJail}
              onChange={(e) => setBanJail(e.target.value)}
              className="px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
            >
              <option value="ufw">UFW (Global Deny)</option>
              {sec.jails.map((j) => (
                <option key={j.name} value={j.name}>
                  Fail2ban: {j.name}
                </option>
              ))}
            </select>
            <button
              type="submit"
              disabled={busy}
              className="px-3.5 py-2 rounded-xl bg-rose-500/20 hover:bg-rose-500/30 text-rose-200 border border-rose-500/30 text-xs font-semibold inline-flex items-center gap-1.5"
            >
              <Ban className="w-3.5 h-3.5" />
              {tx('IP Engelle', 'Ban IP')}
            </button>
          </form>
        </div>

        {/* UFW Firewall Manager */}
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-white flex items-center gap-2">
              <Flame className="w-4 h-4 text-orange-400" />
              {tx('UFW Güvenlik Duvarı Kuralları', 'UFW Firewall Rules')}
            </h2>
            <span
              className={`px-2 py-0.5 rounded-full text-[11px] font-semibold ${
                sec.ufw_active ? 'bg-emerald-500/15 text-emerald-300' : 'bg-rose-500/15 text-rose-300'
              }`}
            >
              {sec.ufw_active ? tx('Aktif', 'Active') : tx('Kapalı', 'Inactive')}
            </span>
          </div>

          {/* Add Rule Form */}
          <form onSubmit={addRule} className="grid grid-cols-2 sm:grid-cols-12 gap-2">
            <select
              value={fwAction}
              onChange={(e) => setFwAction(e.target.value as 'allow' | 'deny' | 'limit')}
              className="sm:col-span-3 px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white uppercase font-semibold"
            >
              <option value="allow">ALLOW</option>
              <option value="deny">DENY</option>
              <option value="limit">LIMIT</option>
            </select>
            <input
              type="text"
              value={fwPort}
              onChange={(e) => setFwPort(e.target.value)}
              placeholder={tx('Port (örn. 8082)', 'Port (e.g. 8082)')}
              className="sm:col-span-3 px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
            />
            <select
              value={fwProto}
              onChange={(e) => setFwProto(e.target.value)}
              className="sm:col-span-2 px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
            >
              <option value="tcp">TCP</option>
              <option value="udp">UDP</option>
              <option value="any">ANY</option>
            </select>
            <input
              type="text"
              value={fwFrom}
              onChange={(e) => setFwFrom(e.target.value)}
              placeholder={tx('Kaynak IP (opsiyonel)', 'From IP (opt)')}
              className="sm:col-span-4 px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
            />
            <button
              type="submit"
              disabled={busy}
              className="col-span-2 sm:col-span-12 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 text-xs font-semibold inline-flex items-center justify-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />
              {tx('Güvenlik Duvarı Kuralı Ekle', 'Add Firewall Rule')}
            </button>
          </form>

          {/* Rules Table */}
          <div className="overflow-y-auto max-h-72 border border-[#1a253b] rounded-xl">
            <table className="w-full text-left text-xs">
              <thead className="bg-[#090d16] text-slate-400 sticky top-0">
                <tr>
                  <th className="py-2 px-3">#</th>
                  <th className="py-2 px-2">{tx('Hedef', 'To')}</th>
                  <th className="py-2 px-2">{tx('İşlem', 'Action')}</th>
                  <th className="py-2 px-2">{tx('Kaynak', 'From')}</th>
                  <th className="py-2 px-3 text-right"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1a253b]/60">
                {sec.firewall_rules.map((r) => (
                  <tr key={r.index} className="hover:bg-[#131c2e]/50">
                    <td className="py-2 px-3 font-mono text-slate-500">{r.index}</td>
                    <td className="py-2 px-2 font-mono text-white">{r.to}</td>
                    <td className="py-2 px-2">
                      <span
                        className={`px-1.5 py-0.5 rounded font-mono text-[10px] font-semibold ${
                          r.action.startsWith('ALLOW')
                            ? 'bg-emerald-500/15 text-emerald-300'
                            : r.action.startsWith('LIMIT')
                              ? 'bg-amber-500/15 text-amber-300'
                              : 'bg-rose-500/15 text-rose-300'
                        }`}
                      >
                        {r.action}
                      </span>
                    </td>
                    <td className="py-2 px-2 font-mono text-slate-300">{r.from}</td>
                    <td className="py-2 px-3 text-right">
                      <button
                        onClick={() => deleteRule(r.index)}
                        disabled={busy}
                        title={tx('Kuralı Sil', 'Delete Rule')}
                        className="p-1 rounded hover:bg-rose-500/20 text-slate-500 hover:text-rose-300"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  )
}
