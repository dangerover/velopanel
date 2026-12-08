import React, { useEffect, useState } from 'react'
import {
  ShieldCheck,
  ShieldAlert,
  Play,
  RefreshCw,
  Save,
  Clock,
  Terminal,
  CheckCircle2,
  Lock,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { AutoSSLStatusResponse } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function AutoSSLView({ notify }: Props) {
  const { tx } = useI18n()
  const [data, setData] = useState<AutoSSLStatusResponse | null>(null)
  const [enabled, setEnabled] = useState(true)
  const [hour, setHour] = useState(3)
  const [minute, setMinute] = useState(15)
  const [email, setEmail] = useState('')
  const [autoIssue, setAutoIssue] = useState(true)
  const [forceHTTPS, setForceHTTPS] = useState(true)
  const [saving, setSaving] = useState(false)
  const [triggering, setTriggering] = useState(false)
  const [issuingId, setIssuingId] = useState<string | null>(null)

  const load = async (syncForm = false) => {
    try {
      const res = await api.autoSSLStatus()
      setData(res)
      if (syncForm) {
        setEnabled(res.autossl.enabled)
        setHour(res.autossl.daily_hour)
        setMinute(res.autossl.daily_minute)
        setEmail(res.autossl.email || '')
        setAutoIssue(res.autossl.auto_issue_new)
        setForceHTTPS(res.autossl.force_https_new)
      }
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load(true)
  }, [])

  useEffect(() => {
    if (!data?.autossl.running) return
    const id = setInterval(() => load(false), 2500)
    return () => clearInterval(id)
  }, [data?.autossl.running])

  const saveConfig = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await api.updateAutoSSLConfig({
        enabled,
        daily_hour: hour,
        daily_minute: minute,
        email,
        auto_issue_new: autoIssue,
        force_https_new: forceHTTPS,
      })
      notify(tx(`AutoSSL ayarları kaydedildi! Sonraki çalışma: ${res.next_run_at}`, `AutoSSL settings saved! Next run: ${res.next_run_at}`))
      await load(false)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setSaving(false)
    }
  }

  const runNow = async () => {
    setTriggering(true)
    try {
      await api.runAutoSSLNow()
      notify(tx('AutoSSL taraması başlatıldı!', 'AutoSSL scan started!'))
      await load(false)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setTriggering(false)
    }
  }

  const issueForSite = async (id: string, domain: string, hasSSL: boolean) => {
    setIssuingId(id)
    try {
      if (hasSSL) {
        await api.renewSSL(id)
        notify(tx(`${domain} SSL sertifikası yenilendi`, `${domain} SSL certificate renewed`))
      } else {
        await api.issueSSL(id, email)
        notify(tx(`${domain} için Let's Encrypt SSL kuruldu!`, `Let's Encrypt SSL installed for ${domain}!`))
      }
      await load(false)
    } catch (err: any) {
      notify(err.message, 'err')
    } finally {
      setIssuingId(null)
    }
  }

  if (!data) {
    return <div className="h-48 rounded-2xl bg-[#0f1623] border border-[#1e2b45] animate-pulse" />
  }

  const a = data.autossl
  const pad = (n: number) => String(n).padStart(2, '0')

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
        <div>
          <div className="flex items-center gap-2.5 flex-wrap">
            <h2 className="text-xl font-bold text-white flex items-center gap-2">
              <ShieldCheck className="w-5 h-5 text-emerald-400" /> {tx('AutoSSL (Günlük Otomatik SSL)', 'AutoSSL (Daily Automated SSL)')}
            </h2>
            <span
              className={`px-2.5 py-0.5 rounded-full text-xs font-semibold ${
                a.enabled
                  ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {a.enabled ? tx(`Aktif • Her gün ${pad(a.daily_hour)}:${pad(a.daily_minute)}`, `Active • Daily ${pad(a.daily_hour)}:${pad(a.daily_minute)}`) : tx('Devre Dışı', 'Disabled')}
            </span>
          </div>
          <p className="text-xs text-slate-400 mt-1">
            {tx(
              `Let's Encrypt sertifikalarını her gün otomatik yeniler, DNS'i bu sunucuya (${a.server_ip}) yönlenen yeni sitelere otomatik ücretsiz HTTPS kurar ve aktif motoru yeniler.`,
              `Automatically renews Let's Encrypt certificates daily, issues free HTTPS for sites whose DNS points to this server (${a.server_ip}), and reloads the active web engine.`,
            )}
          </p>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <button
            onClick={() => load(false)}
            className="p-2.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 border border-[#24334d]"
            title={tx('Yenile', 'Refresh')}
          >
            <RefreshCw className={`w-4 h-4 ${a.running ? 'animate-spin text-emerald-400' : ''}`} />
          </button>
          <button
            onClick={runNow}
            disabled={a.running || triggering}
            className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-xs sm:text-sm transition shadow-lg shadow-emerald-500/20"
          >
            <Play className="w-4 h-4" />
            {a.running ? tx('AutoSSL Çalışıyor...', 'AutoSSL Running...') : tx("AutoSSL'i Şimdi Çalıştır", 'Run AutoSSL Now')}
          </button>
        </div>
      </div>

      {/* Summary KPIs */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="text-xs text-slate-400">{tx('SSL Korumalı Siteler', 'SSL-Protected Sites')}</div>
          <div className="text-2xl font-bold text-white mt-1">
            {a.ssl_active} / {a.total_sites}
          </div>
          <div className="text-[11px] text-emerald-400 mt-1">{tx("Let's Encrypt + Certbot Timer aktif", "Let's Encrypt + Certbot Timer active")}</div>
        </div>
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="text-xs text-slate-400 flex items-center gap-1.5">
            <Clock className="w-3.5 h-3.5 text-cyan-400" /> {tx('Sonraki Otomatik Çalışma', 'Next Scheduled Run')}
          </div>
          <div className="text-lg font-bold font-mono text-cyan-300 mt-1.5">{a.next_run_at}</div>
          <div className="text-[11px] text-slate-500 mt-1">{tx('Günlük periyodik yenileme & kurulum', 'Daily automated renewal & issuance')}</div>
        </div>
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4">
          <div className="text-xs text-slate-400">{tx('Son Çalıştırma', 'Last Run')}</div>
          <div className="text-lg font-bold font-mono text-white mt-1.5">{a.last_run_at || tx('Henüz yok', 'Not yet')}</div>
          <div className="text-[11px] text-slate-500 mt-1">
            {a.last_status === 'ok'
              ? tx('Son tarama sorunsuz tamamlandı', 'Last scan completed cleanly')
              : a.last_status === 'warning'
                ? tx('Bazı sitelerde uyarı var (loga bakın)', 'Some sites had warnings (check log)')
                : tx('İlk günlük çalışmayı bekliyor', 'Waiting for first scheduled run')}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-5 gap-6">
        {/* Settings Form */}
        <form
          onSubmit={saveConfig}
          className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4"
        >
          <h3 className="text-sm font-bold text-white flex items-center gap-2">
            <Lock className="w-4 h-4 text-emerald-400" /> {tx('Günlük AutoSSL Ayarları', 'Daily AutoSSL Settings')}
          </h3>

          <label className="flex items-center justify-between p-3 rounded-xl bg-[#090d16] border border-[#1a253b] cursor-pointer">
            <div>
              <div className="text-xs font-semibold text-white">{tx('Günlük Otomatik AutoSSL', 'Daily Automated AutoSSL')}</div>
              <div className="text-[11px] text-slate-400">{tx('Her gün belirlenen saatte otomatik çalışır', 'Runs automatically at the configured time daily')}</div>
            </div>
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
              className="w-4 h-4 rounded border-slate-600 bg-slate-900 text-emerald-500"
            />
          </label>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Saat (00–23)', 'Hour (00–23)')}</label>
              <select
                value={hour}
                onChange={(e) => setHour(Number(e.target.value))}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
              >
                {Array.from({ length: 24 }, (_, i) => (
                  <option key={i} value={i}>
                    {pad(i)}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">{tx('Dakika (00–59)', 'Minute (00–59)')}</label>
              <select
                value={minute}
                onChange={(e) => setMinute(Number(e.target.value))}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
              >
                {[0, 15, 30, 45].map((m) => (
                  <option key={m} value={m}>
                    {pad(m)}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">
              {tx("Let's Encrypt Bildirim E-postası (Opsiyonel)", "Let's Encrypt Notification Email (Optional)")}
            </label>
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="admin@example.com"
              className="w-full px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
            />
          </div>

          <label className="flex items-center gap-2.5 text-xs text-slate-200 cursor-pointer">
            <input
              type="checkbox"
              checked={autoIssue}
              onChange={(e) => setAutoIssue(e.target.checked)}
              className="rounded border-slate-600 bg-slate-900 text-emerald-500"
            />
            {tx("SSL'siz sitelerde DNS yönlendiğinde otomatik SSL kur", 'Auto-issue SSL once domain DNS points to this server')}
          </label>

          <label className="flex items-center gap-2.5 text-xs text-slate-200 cursor-pointer">
            <input
              type="checkbox"
              checked={forceHTTPS}
              onChange={(e) => setForceHTTPS(e.target.checked)}
              className="rounded border-slate-600 bg-slate-900 text-emerald-500"
            />
            {tx("Yeni kurulan SSL'lerde HTTP → HTTPS yönlendirmesini otomatik aç", 'Auto-enable Force HTTP → HTTPS on newly issued SSL')}
          </label>

          <button
            type="submit"
            disabled={saving}
            className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs transition"
          >
            <Save className="w-3.5 h-3.5" /> {saving ? tx('Kaydediliyor...', 'Saving...') : tx('AutoSSL Ayarlarını Kaydet', 'Save AutoSSL Settings')}
          </button>
        </form>

        {/* Sites SSL Table */}
        <div className="lg:col-span-3 bg-[#0f1623] border border-[#1e2b45] rounded-2xl overflow-hidden flex flex-col">
          <div className="px-5 py-4 border-b border-[#1e2b45] flex items-center justify-between">
            <h3 className="text-sm font-bold text-white">{tx('Site Sertifika Durumları', 'Site Certificate Status')}</h3>
            <span className="text-[11px] text-slate-500">{tx('Sunucu IP', 'Server IP')}: {a.server_ip}</span>
          </div>
          {data.sites.length === 0 ? (
            <div className="p-10 text-center text-xs text-slate-500">
              {tx('Henüz site eklenmemiş. Site eklediğinizde AutoSSL otomatik olarak kapsamına alır.', 'No sites added yet. New sites are automatically covered by AutoSSL.')}
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-[#090d16] text-slate-400 border-b border-[#1a253b]">
                  <tr>
                    <th className="py-2.5 px-4">Domain</th>
                    <th className="py-2.5 px-4">{tx('Durum', 'Status')}</th>
                    <th className="py-2.5 px-4">{tx('Bitiş / Kalan', 'Expires / Days Left')}</th>
                    <th className="py-2.5 px-4 text-right">{tx('İşlem', 'Action')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#1a253b]">
                  {data.sites.map((s) => (
                    <tr key={s.id} className="hover:bg-[#131c2e]">
                      <td className="py-3 px-4 font-semibold text-white">{s.domain}</td>
                      <td className="py-3 px-4">
                        {s.ssl_enabled ? (
                          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300 font-medium">
                            <CheckCircle2 className="w-3 h-3" /> HTTPS
                          </span>
                        ) : (
                          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-amber-500/15 text-amber-300 font-medium">
                            <ShieldAlert className="w-3 h-3" /> {tx('Bekliyor', 'Pending')}
                          </span>
                        )}
                      </td>
                      <td className="py-3 px-4 font-mono text-slate-300">
                        {s.expires_at ? (
                          <>
                            {s.expires_at}{' '}
                            {s.days_left >= 0 && (
                              <span
                                className={
                                  s.days_left <= 15 ? 'text-amber-300 font-semibold' : 'text-slate-500'
                                }
                              >
                                ({s.days_left} {tx('gün', 'days')})
                              </span>
                            )}
                          </>
                        ) : (
                          '—'
                        )}
                      </td>
                      <td className="py-3 px-4 text-right">
                        <button
                          onClick={() => issueForSite(s.id, s.domain, s.ssl_enabled)}
                          disabled={issuingId === s.id}
                          className="px-2.5 py-1 rounded-lg bg-[#161f30] hover:bg-emerald-500/20 text-emerald-300 font-medium transition disabled:opacity-50"
                        >
                          {issuingId === s.id ? '...' : s.ssl_enabled ? tx('Yenile', 'Renew') : tx('SSL Al', 'Issue SSL')}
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

      {/* Live / Last Run Log */}
      {a.last_log && (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-2.5">
          <div className="text-xs font-semibold text-emerald-300 flex items-center gap-2">
            <Terminal className="w-4 h-4" />
            {a.running ? tx('AutoSSL Canlı Çalışma Logu', 'AutoSSL Live Run Log') : tx('Son AutoSSL Çalışma Logu', 'Last AutoSSL Run Log')}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-64 overflow-auto whitespace-pre-wrap">
            {a.last_log}
          </pre>
        </div>
      )}
    </div>
  )
}
