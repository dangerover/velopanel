import React, { useEffect, useState } from 'react'
import {
  Mail,
  Plus,
  Trash2,
  RefreshCw,
  Download,
  Terminal,
  CheckCircle2,
  XCircle,
  KeyRound,
  Forward,
  Globe2,
  Copy,
  ShieldCheck,
  Send,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { MailAccount, MailAlias, MailDNSRecord, MailStatus, Site } from '../types'

interface Props {
  notify: (msg: string, type?: 'ok' | 'err') => void
}

export function MailView({ notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<MailStatus | null>(null)
  const [accounts, setAccounts] = useState<MailAccount[]>([])
  const [aliases, setAliases] = useState<MailAlias[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [subTab, setSubTab] = useState<'accounts' | 'aliases' | 'dns'>('accounts')

  // Install form
  const [mailHostname, setMailHostname] = useState('')
  const [busy, setBusy] = useState(false)

  // New account form
  const [localPart, setLocalPart] = useState('')
  const [domain, setDomain] = useState('')
  const [password, setPassword] = useState('')
  const [quotaMB, setQuotaMB] = useState(1024)

  // New alias form
  const [aliasSrc, setAliasSrc] = useState('')
  const [aliasDst, setAliasDst] = useState('')

  // DNS records tab
  const [dnsDomain, setDnsDomain] = useState('')
  const [dnsRecords, setDnsRecords] = useState<MailDNSRecord[]>([])
  const [hasBindZone, setHasBindZone] = useState(false)
  const [dnsLoading, setDnsLoading] = useState(false)

  const load = async () => {
    try {
      const [stRes, accRes, siteRes] = await Promise.all([
        api.mailStatus(),
        api.listMailAccounts(),
        api.listSites(),
      ])
      setStatus(stRes.mail)
      if (!mailHostname && stRes.mail.mail_hostname) setMailHostname(stRes.mail.mail_hostname)
      setAccounts(accRes.accounts || [])
      setAliases(accRes.aliases || [])
      const siteList = siteRes.sites || []
      setSites(siteList)
      if (!domain && siteList.length > 0) setDomain(siteList[0].domain)
      if (!dnsDomain && siteList.length > 0) setDnsDomain(siteList[0].domain)
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  useEffect(() => {
    load()
  }, [])

  useEffect(() => {
    if (!status?.install_running) return
    const id = setInterval(load, 2500)
    return () => clearInterval(id)
  }, [status?.install_running])

  const loadDNS = async (d: string) => {
    if (!d.trim()) return
    setDnsLoading(true)
    try {
      const res = await api.mailDomainDNS(d.trim())
      setDnsRecords(res.records || [])
      setHasBindZone(res.has_bind_zone)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setDnsLoading(false)
    }
  }

  useEffect(() => {
    if (subTab === 'dns' && dnsDomain) {
      loadDNS(dnsDomain)
    }
  }, [subTab, dnsDomain])

  const genPass = () => {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%'
    const arr = new Uint32Array(14)
    crypto.getRandomValues(arr)
    setPassword(Array.from(arr, (n) => chars[n % chars.length]).join(''))
  }

  const installMail = async () => {
    setBusy(true)
    try {
      const res = await api.installMail(mailHostname.trim())
      notify(res.message)
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const control = async (action: 'start' | 'stop' | 'restart' | 'flush_queue') => {
    setBusy(true)
    try {
      await api.controlMail(action)
      notify(tx(`Email servisi: ${action} tamamlandı`, `Mail server: ${action} completed`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const createAccount = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createMailAccount({
        local_part: localPart.trim(),
        domain: domain.trim(),
        password,
        quota_mb: quotaMB,
      })
      notify(tx(`${localPart.trim()}@${domain.trim()} oluşturuldu!`, `${localPart.trim()}@${domain.trim()} created!`))
      setLocalPart('')
      setPassword('')
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const resetPass = async (acc: MailAccount) => {
    const p = window.prompt(tx(`${acc.email} için yeni şifre (en az 6 karakter):`, `New password for ${acc.email} (min 6 chars):`))
    if (!p) return
    try {
      await api.updateMailAccount(acc.id, { password: p })
      notify(tx(`${acc.email} şifresi güncellendi`, `Password updated for ${acc.email}`))
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const deleteAccount = async (acc: MailAccount) => {
    if (!window.confirm(tx(`${acc.email} hesabı silinsin mi?`, `Delete mailbox ${acc.email}?`))) return
    try {
      await api.deleteMailAccount(acc.id)
      notify(tx(`${acc.email} silindi`, `${acc.email} deleted`))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const createAlias = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createMailAlias(aliasSrc.trim(), aliasDst.trim())
      notify(tx('E-posta yönlendirmesi eklendi', 'Email forwarder added'))
      setAliasSrc('')
      setAliasDst('')
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const deleteAlias = async (al: MailAlias) => {
    if (!window.confirm(tx(`${al.source} → ${al.destination} yönlendirmesi silinsin mi?`, `Delete forwarder ${al.source} → ${al.destination}?`))) return
    try {
      await api.deleteMailAlias(al.id)
      notify(tx('Yönlendirme silindi', 'Forwarder deleted'))
      await load()
    } catch (e: any) {
      notify(e.message, 'err')
    }
  }

  const applyDNS = async () => {
    if (!dnsDomain) return
    setBusy(true)
    try {
      const res = await api.applyMailDomainDNS(dnsDomain)
      notify(tx(`${res.records_applied} e-posta DNS kaydı (MX/SPF/DKIM/DMARC) BIND9 bölgesine eklendi!`, `Applied ${res.records_applied} mail DNS records (MX/SPF/DKIM/DMARC) to BIND9 zone!`))
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  if (!status) {
    return <div className="h-64 rounded-2xl bg-[#0f1623] border border-[#1e2b45] animate-pulse" />
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5">
        <div>
          <h2 className="text-xl font-bold text-white flex items-center gap-2">
            <Mail className="w-5 h-5 text-emerald-400" /> {tx('Email Sunucusu (Postfix + Dovecot + OpenDKIM)', 'Email Server (Postfix + Dovecot + OpenDKIM)')}
          </h2>
          <p className="text-xs text-slate-400 mt-1">
            {tx('Alan adlarınız için IMAP/POP3/SMTP posta kutuları, yönlendirmeler, otomatik 2048-bit DKIM imzalama ve Fail2ban koruması.', 'Host IMAP/POP3/SMTP mailboxes, forwarders, automated 2048-bit DKIM signing, and Fail2ban mail protection.')}
          </p>
          <div className="flex flex-wrap items-center gap-2 mt-2.5 text-[11px] font-mono">
            <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border ${status.postfix_active ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300' : 'bg-slate-800 border-slate-700 text-slate-400'}`}>
              {status.postfix_active ? <CheckCircle2 className="w-3 h-3" /> : <XCircle className="w-3 h-3" />} Postfix {status.postfix_version}
            </span>
            <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border ${status.dovecot_active ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300' : 'bg-slate-800 border-slate-700 text-slate-400'}`}>
              {status.dovecot_active ? <CheckCircle2 className="w-3 h-3" /> : <XCircle className="w-3 h-3" />} Dovecot {status.dovecot_version}
            </span>
            <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border ${status.opendkim_active ? 'bg-cyan-500/10 border-cyan-500/30 text-cyan-300' : 'bg-slate-800 border-slate-700 text-slate-400'}`}>
              {status.opendkim_active ? <CheckCircle2 className="w-3 h-3" /> : <XCircle className="w-3 h-3" />} OpenDKIM
            </span>
            {status.fail2ban_mail_jails && (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-emerald-500/10 border border-emerald-500/30 text-emerald-300">
                <ShieldCheck className="w-3 h-3" /> Fail2ban Mail Jails
              </span>
            )}
            {status.installed && (
              <span className="px-2 py-0.5 rounded-md bg-[#161f30] border border-[#24334d] text-slate-300">
                {tx('Kuyruk', 'Queue')}: {status.queue_count}
              </span>
            )}
          </div>
        </div>

        {status.installed && (
          <div className="flex items-center gap-2 flex-wrap">
            <button onClick={() => control('restart')} disabled={busy} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-slate-200 border border-[#24334d]">
              <RefreshCw className="w-3.5 h-3.5" /> {tx('Yeniden Başlat', 'Restart')}
            </button>
            <button onClick={() => control('flush_queue')} disabled={busy} className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-xs font-semibold text-amber-300 border border-amber-500/35">
              <Send className="w-3.5 h-3.5" /> {tx('Kuyruğu Gönder', 'Flush Queue')}
            </button>
          </div>
        )}
      </div>

      {/* Live Install Log */}
      {(status.install_running || status.install_log) && (
        <div className="bg-[#0f1623] border border-emerald-500/35 rounded-2xl p-5 space-y-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="inline-flex items-center gap-2 font-semibold text-emerald-300">
              <Terminal className="w-4 h-4" />
              {status.install_running ? tx('Email Sunucusu kuruluyor...', 'Installing Email Server...') : tx('Email Kurulum Günlüğü', 'Email Install Log')}
            </span>
            {status.install_running && <RefreshCw className="w-3.5 h-3.5 text-emerald-400 animate-spin" />}
          </div>
          <pre className="p-4 rounded-xl bg-[#070a12] border border-[#1a253b] text-slate-300 font-mono text-[11px] leading-relaxed max-h-60 overflow-auto whitespace-pre-wrap">
            {status.install_log || tx('Başlatılıyor...', 'Starting...')}
          </pre>
        </div>
      )}

      {/* One-Click Installer if Not Installed */}
      {!status.installed && (
        <div className="bg-[#0f1623] border border-emerald-500/30 rounded-2xl p-6 space-y-4">
          <h3 className="text-base font-bold text-white">{tx('Tek Tıkla Email Sunucusu Kurulumu', 'One-Click Email Server Setup')}</h3>
          <p className="text-xs text-slate-400">
            {tx(
              'Postfix (SMTP :25, Submission :587, SMTPS :465), Dovecot (IMAP :993, POP3 :995), OpenDKIM (2048-bit RSA) ve Fail2ban mail korumalarını otomatik kurar ve yapılandırır.',
              'Automatically installs and configures Postfix (SMTP :25, Submission :587, SMTPS :465), Dovecot (IMAP :993, POP3 :995), OpenDKIM (2048-bit RSA), and Fail2ban mail jails.',
            )}
          </p>
          <div className="flex flex-col sm:flex-row gap-3 max-w-xl">
            <input
              type="text"
              value={mailHostname}
              onChange={(e) => setMailHostname(e.target.value)}
              placeholder="mail.yourdomain.com"
              className="flex-1 px-3.5 py-2.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
            />
            <button
              onClick={installMail}
              disabled={busy || status.install_running}
              className="inline-flex items-center justify-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
            >
              <Download className="w-4 h-4" /> {tx('Email Sunucusunu Kur', 'Install Email Server')}
            </button>
          </div>
        </div>
      )}

      {/* Management Tabs */}
      {status.installed && (
        <>
          <div className="flex items-center gap-2 flex-wrap">
            <button
              onClick={() => setSubTab('accounts')}
              className={`inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
                subTab === 'accounts'
                  ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
                  : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
              }`}
            >
              <Mail className="w-3.5 h-3.5" /> {tx('E-posta Hesapları', 'Mailboxes')} ({accounts.length})
            </button>
            <button
              onClick={() => setSubTab('aliases')}
              className={`inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
                subTab === 'aliases'
                  ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
                  : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
              }`}
            >
              <Forward className="w-3.5 h-3.5" /> {tx('Yönlendirmeler (Aliases)', 'Forwarders & Aliases')} ({aliases.length})
            </button>
            <button
              onClick={() => setSubTab('dns')}
              className={`inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-semibold border transition ${
                subTab === 'dns'
                  ? 'bg-emerald-500/15 border-emerald-500/40 text-emerald-300'
                  : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
              }`}
            >
              <Globe2 className="w-3.5 h-3.5" /> {tx('MX / SPF / DKIM / DMARC DNS', 'MX / SPF / DKIM / DMARC DNS')}
            </button>
          </div>

          {subTab === 'accounts' && (
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
              {/* Create Account Form */}
              <form onSubmit={createAccount} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
                <h3 className="text-sm font-bold text-white flex items-center gap-2">
                  <Plus className="w-4 h-4 text-emerald-400" /> {tx('Yeni E-posta Hesabı Oluştur', 'Create Email Mailbox')}
                </h3>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Domain', 'Domain')}</label>
                  <input
                    list="mail-domains"
                    required
                    value={domain}
                    onChange={(e) => setDomain(e.target.value)}
                    placeholder="example.com"
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                  <datalist id="mail-domains">
                    {sites.map((s) => (
                      <option key={s.id} value={s.domain} />
                    ))}
                  </datalist>
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Kullanıcı Adı', 'Username')}</label>
                  <div className="flex items-center">
                    <input
                      type="text"
                      required
                      value={localPart}
                      onChange={(e) => setLocalPart(e.target.value)}
                      placeholder="info"
                      className="flex-1 px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-l-xl text-sm font-mono text-white"
                    />
                    <span className="px-3 py-2 bg-[#161f30] border border-l-0 border-[#1e2b45] rounded-r-xl text-xs font-mono text-slate-400 truncate max-w-[140px]">
                      @{domain || 'domain'}
                    </span>
                  </div>
                </div>
                <div>
                  <div className="flex items-center justify-between mb-1">
                    <label className="text-xs text-slate-400">{tx('Şifre', 'Password')}</label>
                    <button type="button" onClick={genPass} className="inline-flex items-center gap-1 text-[11px] text-cyan-300 hover:underline">
                      <Sparkles className="w-3 h-3" /> {tx('Üret', 'Generate')}
                    </button>
                  </div>
                  <input
                    type="text"
                    required
                    minLength={6}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="••••••••"
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Kota (MB)', 'Quota (MB)')}</label>
                  <input
                    type="number"
                    min={100}
                    value={quotaMB}
                    onChange={(e) => setQuotaMB(Number(e.target.value))}
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
                <button
                  type="submit"
                  disabled={busy}
                  className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-semibold text-sm transition"
                >
                  <Plus className="w-4 h-4" /> {tx('Hesap Oluştur', 'Create Mailbox')}
                </button>

                {/* Client settings cheat sheet */}
                <div className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b] text-[11px] font-mono space-y-1 text-slate-400">
                  <div className="font-sans font-semibold text-slate-300 mb-1">{tx('İstemci Bağlantı Ayarları (Outlook / Apple Mail)', 'Mail Client Settings (IMAP / SMTP)')}</div>
                  <div>Host: <span className="text-emerald-300">{status.mail_hostname || status.server_ip}</span></div>
                  <div>IMAP (SSL/TLS): <span className="text-white">993</span> • POP3: <span className="text-white">995</span></div>
                  <div>SMTP (STARTTLS): <span className="text-white">587</span> • SMTPS: <span className="text-white">465</span></div>
                </div>
              </form>

              {/* Accounts List */}
              <div className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl overflow-hidden">
                <div className="px-5 py-4 border-b border-[#1a253b] font-semibold text-sm text-white">
                  {tx('Aktif Posta Kutuları', 'Active Mailboxes')}
                </div>
                {accounts.length === 0 ? (
                  <div className="p-10 text-center text-xs text-slate-500">
                    {tx('Henüz e-posta hesabı oluşturulmadı. Soldaki formdan ilk hesabınızı açabilirsiniz.', 'No email accounts yet. Create your first mailbox from the form on the left.')}
                  </div>
                ) : (
                  <div className="divide-y divide-[#1a253b]">
                    {accounts.map((acc) => (
                      <div key={acc.id} className="px-5 py-3.5 flex items-center justify-between gap-3">
                        <div className="min-w-0">
                          <div className="font-mono text-sm font-semibold text-white truncate">{acc.email}</div>
                          <div className="text-[11px] text-slate-500">
                            {tx('Kota', 'Quota')}: {acc.quota_mb} MB • Maildir: /var/vmail/{acc.domain}/{acc.local_part}
                          </div>
                        </div>
                        <div className="flex items-center gap-1.5 shrink-0">
                          <button
                            onClick={() => resetPass(acc)}
                            className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-xs text-slate-200"
                          >
                            <KeyRound className="w-3.5 h-3.5 text-amber-400" /> {tx('Şifre', 'Password')}
                          </button>
                          <button
                            onClick={() => deleteAccount(acc)}
                            className="p-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300"
                            title={tx('Sil', 'Delete')}
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}

          {subTab === 'aliases' && (
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
              <form onSubmit={createAlias} className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
                <h3 className="text-sm font-bold text-white flex items-center gap-2">
                  <Forward className="w-4 h-4 text-cyan-400" /> {tx('Yeni Yönlendirme (Forwarder)', 'New Email Forwarder')}
                </h3>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Kaynak Adres', 'Source Address')}</label>
                  <input
                    type="email"
                    required
                    value={aliasSrc}
                    onChange={(e) => setAliasSrc(e.target.value)}
                    placeholder="info@yourdomain.com"
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">{tx('Hedef Adres', 'Destination Address')}</label>
                  <input
                    type="email"
                    required
                    value={aliasDst}
                    onChange={(e) => setAliasDst(e.target.value)}
                    placeholder="you@gmail.com"
                    className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                </div>
                <button
                  type="submit"
                  disabled={busy}
                  className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-sm"
                >
                  <Plus className="w-4 h-4" /> {tx('Yönlendirme Ekle', 'Add Forwarder')}
                </button>
              </form>

              <div className="lg:col-span-2 bg-[#0f1623] border border-[#1e2b45] rounded-2xl overflow-hidden">
                <div className="px-5 py-4 border-b border-[#1a253b] font-semibold text-sm text-white">
                  {tx('Aktif E-posta Yönlendirmeleri', 'Active Forwarders & Aliases')}
                </div>
                {aliases.length === 0 ? (
                  <div className="p-10 text-center text-xs text-slate-500">
                    {tx('Tanımlı yönlendirme yok.', 'No forwarders configured yet.')}
                  </div>
                ) : (
                  <div className="divide-y divide-[#1a253b]">
                    {aliases.map((al) => (
                      <div key={al.id} className="px-5 py-3.5 flex items-center justify-between gap-3">
                        <div className="font-mono text-xs sm:text-sm text-slate-200 truncate">
                          <span className="text-emerald-300">{al.source}</span> → <span className="text-cyan-300">{al.destination}</span>
                        </div>
                        <button onClick={() => deleteAlias(al)} className="p-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 shrink-0">
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}

          {subTab === 'dns' && (
            <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-6 space-y-4">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <div className="flex items-center gap-2 flex-wrap">
                  <input
                    list="mail-domains"
                    value={dnsDomain}
                    onChange={(e) => setDnsDomain(e.target.value)}
                    placeholder="yourdomain.com"
                    className="px-3.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm font-mono text-white"
                  />
                  <button
                    onClick={() => loadDNS(dnsDomain)}
                    disabled={dnsLoading || !dnsDomain}
                    className="px-3.5 py-2 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-semibold text-slate-200 border border-[#24334d]"
                  >
                    {dnsLoading ? tx('Yükleniyor...', 'Loading...') : tx('DKIM / SPF Kayıtlarını Getir', 'Load DKIM / SPF Records')}
                  </button>
                </div>
                {hasBindZone && (
                  <button
                    onClick={applyDNS}
                    disabled={busy}
                    className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-xs"
                  >
                    <Globe2 className="w-4 h-4" /> {tx("BIND9 DNS'e Tek Tıkla Uygula", 'Apply to BIND9 DNS (1-Click)')}
                  </button>
                )}
              </div>

              {dnsRecords.length > 0 && (
                <div className="space-y-2">
                  {dnsRecords.map((rec, i) => (
                    <div key={i} className="p-3.5 rounded-xl bg-[#090d16] border border-[#1a253b] flex items-start justify-between gap-3">
                      <div className="min-w-0 space-y-1">
                        <div className="flex items-center gap-2 text-xs font-mono">
                          <span className="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-bold">{rec.type}</span>
                          <span className="text-white font-semibold">{rec.name}</span>
                          {rec.priority !== undefined && <span className="text-amber-300">prio {rec.priority}</span>}
                        </div>
                        <div className="font-mono text-[11px] text-slate-300 break-all">{rec.value}</div>
                      </div>
                      <button
                        onClick={() => {
                          navigator.clipboard?.writeText(rec.value)
                          notify(tx(`${rec.type} kaydı kopyalandı`, `Copied ${rec.type} record`))
                        }}
                        className="p-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] text-slate-300 shrink-0"
                        title={tx('Kopyala', 'Copy')}
                      >
                        <Copy className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </>
      )}
    </div>
  )
}
