import React, { useEffect, useState } from 'react'
import {
  Globe2,
  Plus,
  Trash2,
  RefreshCw,
  Search,
  CheckCircle2,
  XCircle,
  Download,
  Edit3,
  Save,
  X,
  Terminal,
  Server,
} from 'lucide-react'
import { api } from '../api'
import { useI18n } from '../i18n'
import type { DNSRecord, DNSStatus, DNSZone, Site } from '../types'

interface Props {
  isAdmin?: boolean
  siteId?: string
  siteDomain?: string
  notify: (msg: string, type?: 'ok' | 'err') => void
}

const RECORD_TYPES: DNSRecord['type'][] = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS', 'SRV', 'CAA']

export function DNSView({ isAdmin = true, siteId, siteDomain, notify }: Props) {
  const { tx } = useI18n()
  const [status, setStatus] = useState<DNSStatus | null>(null)
  const [zones, setZones] = useState<DNSZone[]>([])
  const [sites, setSites] = useState<Site[]>([])
  const [selectedId, setSelectedId] = useState<string>('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)

  // New zone modal
  const [showNewZone, setShowNewZone] = useState(false)
  const [newDomain, setNewDomain] = useState(siteDomain || '')
  const [newIP, setNewIP] = useState('')
  const [newNS1, setNewNS1] = useState('')
  const [newNS2, setNewNS2] = useState('')

  // Record filter & add/edit form
  const [filterType, setFilterType] = useState<string>('ALL')
  const [search, setSearch] = useState('')
  const [recType, setRecType] = useState<DNSRecord['type']>('A')
  const [recName, setRecName] = useState('@')
  const [recValue, setRecValue] = useState('')
  const [recTTL, setRecTTL] = useState(3600)
  const [recPrio, setRecPrio] = useState(10)
  const [editingRecId, setEditingRecId] = useState<string | null>(null)

  // Lookup tool
  const [lookupServer, setLookupServer] = useState('127.0.0.1')
  const [lookupType, setLookupType] = useState('A')
  const [lookupOut, setLookupOut] = useState('')
  const [lookupBusy, setLookupBusy] = useState(false)

  const load = async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const res = await api.dnsStatus()
      const scopedZones = siteDomain
        ? (res.zones || []).filter((z) => z.domain.toLowerCase() === siteDomain.toLowerCase())
        : res.zones || []
      setStatus(res.status)
      setZones(scopedZones)
      if (!newIP && res.status.server_ip) setNewIP(res.status.server_ip)
      if (!selectedId && scopedZones.length > 0) {
        setSelectedId(scopedZones[0].id)
      } else if (selectedId && !scopedZones.some((z) => z.id === selectedId)) {
        setSelectedId(scopedZones[0]?.id || '')
      }
      if (isAdmin) {
        api.listSites().then((r) => setSites(r.sites || [])).catch(() => {})
      }
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    setNewDomain(siteDomain || '')
    load()
  }, [siteDomain])

  useEffect(() => {
    if (!status?.install_running) return
    const t = setInterval(() => load(true), 2500)
    return () => clearInterval(t)
  }, [status?.install_running])

  const selectedZone = zones.find((z) => z.id === selectedId) || zones[0] || null

  const installBind = async () => {
    setBusy(true)
    try {
      await api.installDNS()
      notify(tx('BIND9 DNS sunucusu kurulumu başlatıldı', 'BIND9 DNS server installation started'))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const controlBind = async (action: 'start' | 'restart' | 'reload') => {
    setBusy(true)
    try {
      await api.controlDNS(action)
      notify(tx(`BIND9 ${action} tamamlandı`, `BIND9 ${action} completed`))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const createZone = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const res = await api.createDNSZone({
        domain: siteDomain || newDomain,
        site_id: siteId,
        server_ip: newIP || status?.server_ip,
        primary_ns: newNS1,
        secondary_ns: newNS2,
      })
      notify(tx(`${res.zone.domain} DNS bölgesi oluşturuldu`, `DNS zone created for ${res.zone.domain}`))
      setShowNewZone(false)
      setNewDomain('')
      setNewNS1('')
      setNewNS2('')
      setSelectedId(res.zone.id)
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const deleteZone = async (zone: DNSZone) => {
    const ok = window.confirm(
      tx(
        `${zone.domain} DNS bölgesini ve tüm kayıtlarını silmek istediğinize emin misiniz?`,
        `Delete DNS zone ${zone.domain} and all its records?`,
      ),
    )
    if (!ok) return
    setBusy(true)
    try {
      await api.deleteDNSZone(zone.id)
      notify(tx(`${zone.domain} DNS bölgesi silindi`, `Deleted DNS zone ${zone.domain}`))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const submitRecord = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!selectedZone) return
    setBusy(true)
    try {
      const payload = {
        type: recType,
        name: recName.trim() || '@',
        value: recValue.trim(),
        ttl: Number(recTTL) || 3600,
        priority: recType === 'MX' || recType === 'SRV' ? Number(recPrio) || 10 : undefined,
      }
      if (editingRecId) {
        await api.updateDNSRecord(selectedZone.id, editingRecId, payload)
        notify(tx('DNS kaydı güncellendi ve BIND9 yenilendi', 'DNS record updated & BIND9 reloaded'))
      } else {
        await api.addDNSRecord(selectedZone.id, payload)
        notify(tx('DNS kaydı eklendi ve BIND9 yenilendi', 'DNS record added & BIND9 reloaded'))
      }
      setEditingRecId(null)
      setRecName('@')
      setRecValue('')
      setRecTTL(3600)
      setRecPrio(10)
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const startEdit = (r: DNSRecord) => {
    setEditingRecId(r.id)
    setRecType(r.type)
    setRecName(r.name)
    setRecValue(r.value)
    setRecTTL(r.ttl)
    setRecPrio(r.priority || 10)
  }

  const cancelEdit = () => {
    setEditingRecId(null)
    setRecName('@')
    setRecValue('')
    setRecTTL(3600)
    setRecPrio(10)
  }

  const removeRecord = async (recId: string) => {
    if (!selectedZone) return
    setBusy(true)
    try {
      await api.deleteDNSRecord(selectedZone.id, recId)
      notify(tx('DNS kaydı silindi', 'DNS record deleted'))
      load(true)
    } catch (e: any) {
      notify(e.message, 'err')
    } finally {
      setBusy(false)
    }
  }

  const runLookup = async () => {
    if (!selectedZone) return
    setLookupBusy(true)
    setLookupOut('')
    try {
      const res = await api.lookupDNS(selectedZone.domain, lookupType, lookupServer)
      setLookupOut(res.output || tx('(Boş yanıt)', '(Empty response)'))
    } catch (e: any) {
      setLookupOut(e.message)
    } finally {
      setLookupBusy(false)
    }
  }

  if (loading) {
    return <div className="text-slate-400 text-sm py-8">{tx('DNS verileri yükleniyor...', 'Loading DNS zones...')}</div>
  }

  const filteredRecords = (selectedZone?.records || []).filter((r) => {
    if (filterType !== 'ALL' && r.type !== filterType) return false
    if (search.trim()) {
      const q = search.toLowerCase()
      return r.name.toLowerCase().includes(q) || r.value.toLowerCase().includes(q) || r.type.toLowerCase().includes(q)
    }
    return true
  })

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2.5">
            <Globe2 className="w-6 h-6 text-cyan-400" />
            {tx('DNS Yönetimi (BIND9)', 'DNS Manager (BIND9)')}
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            {tx(
              'Otoritatif DNS bölgeleri, A/AAAA/CNAME/MX/TXT/NS/SRV/CAA kayıtları ve canlı dig sorgulama',
              'Authoritative DNS zones, A/AAAA/CNAME/MX/TXT/NS/SRV/CAA records, and live dig lookup',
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
            onClick={() => setShowNewZone(true)}
            className="px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 text-xs font-semibold inline-flex items-center gap-1.5 shadow-lg shadow-emerald-500/20"
          >
            <Plus className="w-4 h-4" />
            {tx('Yeni DNS Bölgesi', 'New DNS Zone')}
          </button>
        </div>
      </div>

      {/* BIND9 Server Status Bar */}
      <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4 sm:p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3.5">
          <div
            className={`w-10 h-10 rounded-xl flex items-center justify-center ${
              status?.active ? 'bg-emerald-500/15 text-emerald-400' : 'bg-amber-500/15 text-amber-400'
            }`}
          >
            <Server className="w-5 h-5" />
          </div>
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-white text-sm">BIND9 Authoritative DNS</span>
              {status?.installed ? (
                <span
                  className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold ${
                    status.active
                      ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
                      : 'bg-rose-500/15 text-rose-300 border border-rose-500/30'
                  }`}
                >
                  {status.active ? <CheckCircle2 className="w-3 h-3" /> : <XCircle className="w-3 h-3" />}
                  {status.active ? tx('Aktif', 'Active') : tx('Durduruldu', 'Stopped')}
                </span>
              ) : (
                <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-amber-500/15 text-amber-300 border border-amber-500/30">
                  {tx('Kurulu Değil', 'Not Installed')}
                </span>
              )}
              {status?.port53_open && (
                <span className="px-2 py-0.5 rounded-full text-[11px] font-mono bg-cyan-500/10 text-cyan-300 border border-cyan-500/20">
                  UDP/TCP :53
                </span>
              )}
            </div>
            <div className="text-xs text-slate-400 mt-0.5 font-mono">
              {status?.version || tx('Otoritatif DNS sunucusu (recursion kapalı + RRL korumalı)', 'Authoritative DNS (no open recursion + RRL protected)')}{' '}
              {status?.server_ip ? `• IP: ${status.server_ip}` : ''}
            </div>
          </div>
        </div>

        {isAdmin && (
          <div className="flex items-center gap-2">
            {!status?.installed ? (
              <button
                onClick={installBind}
                disabled={busy || status?.install_running}
                className="px-4 py-2 rounded-xl bg-cyan-500 hover:bg-cyan-400 disabled:opacity-50 text-slate-950 text-xs font-semibold inline-flex items-center gap-1.5"
              >
                <Download className="w-4 h-4" />
                {status?.install_running ? tx('Kuruluyor...', 'Installing...') : tx('BIND9 Kur & Güvenli Yapılandır', 'Install & Harden BIND9')}
              </button>
            ) : (
              <>
                <button
                  onClick={() => controlBind('reload')}
                  disabled={busy}
                  className="px-3 py-1.5 rounded-xl bg-[#131c2e] hover:bg-[#1a253b] text-slate-200 text-xs font-medium border border-[#1e2b45]"
                >
                  {tx('Bölgeleri Yenile', 'Reload Zones')}
                </button>
                <button
                  onClick={() => controlBind('restart')}
                  disabled={busy}
                  className="px-3 py-1.5 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-xs font-medium border border-amber-500/30"
                >
                  {tx('Yeniden Başlat', 'Restart')}
                </button>
              </>
            )}
          </div>
        )}
      </div>

      {status?.install_log && (
        <pre className="bg-[#090d16] border border-[#1e2b45] rounded-2xl p-4 text-xs font-mono text-emerald-300 overflow-x-auto max-h-48">
          {status.install_log}
        </pre>
      )}

      {/* New Zone Form Modal */}
      {showNewZone && (
        <form
          onSubmit={createZone}
          className="bg-[#0f1623] border border-emerald-500/30 rounded-2xl p-5 space-y-4 shadow-xl"
        >
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-white">
              {tx('Yeni DNS Bölgesi Oluştur', 'Create New DNS Zone')}
            </h3>
            <button type="button" onClick={() => setShowNewZone(false)} className="text-slate-400 hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div>
              <label className="block text-[11px] text-slate-400 mb-1">Domain</label>
              <input
                type="text"
                required
                disabled={!!siteDomain}
                value={siteDomain || newDomain}
                onChange={(e) => setNewDomain(e.target.value)}
                list="vp-sites-list"
                placeholder="example.com"
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white"
              />
              {isAdmin && (
                <datalist id="vp-sites-list">
                  {sites.map((s) => (
                    <option key={s.id} value={s.domain} />
                  ))}
                </datalist>
              )}
            </div>
            <div>
              <label className="block text-[11px] text-slate-400 mb-1">{tx('Sunucu IP (A Kaydı)', 'Server IP (A Record)')}</label>
              <input
                type="text"
                value={newIP}
                onChange={(e) => setNewIP(e.target.value)}
                placeholder={status?.server_ip || '1.2.3.4'}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-slate-400 mb-1">Primary NS (NS1)</label>
              <input
                type="text"
                value={newNS1}
                onChange={(e) => setNewNS1(e.target.value)}
                placeholder={`ns1.${siteDomain || newDomain || 'example.com'}`}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-slate-400 mb-1">Secondary NS (NS2)</label>
              <input
                type="text"
                value={newNS2}
                onChange={(e) => setNewNS2(e.target.value)}
                placeholder={`ns2.${siteDomain || newDomain || 'example.com'}`}
                className="w-full px-3 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-sm text-white font-mono"
              />
            </div>
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setShowNewZone(false)}
              className="px-3.5 py-2 rounded-xl bg-[#131c2e] text-slate-300 text-xs font-medium"
            >
              {tx('İptal', 'Cancel')}
            </button>
            <button
              type="submit"
              disabled={busy}
              className="px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 text-xs font-semibold"
            >
              {tx('Bölgeyi ve Varsayılan Kayıtları Oluştur', 'Create Zone & Default Records')}
            </button>
          </div>
        </form>
      )}

      {/* Zone Pills + Editor */}
      {zones.length === 0 ? (
        <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-10 text-center">
          <Globe2 className="w-10 h-10 text-slate-600 mx-auto mb-3" />
          <div className="text-sm font-medium text-slate-300">
            {tx('Henüz tanımlı DNS bölgesi yok', 'No DNS zones configured yet')}
          </div>
          <p className="text-xs text-slate-500 mt-1">
            {tx(
              'Yeni DNS Bölgesi butonuna tıklayarak domaininiz için SOA, NS, A, MX, SPF ve DMARC kayıtlarını tek tıkla oluşturabilirsiniz.',
              'Click "New DNS Zone" to auto-generate SOA, NS, A, MX, SPF, and DMARC records for your domain.',
            )}
          </p>
        </div>
      ) : (
        <div className="space-y-5">
          {/* Zone Tabs */}
          <div className="flex items-center gap-2 flex-wrap">
            {zones.map((z) => (
              <button
                key={z.id}
                onClick={() => {
                  setSelectedId(z.id)
                  cancelEdit()
                  setLookupOut('')
                }}
                className={`px-3.5 py-2 rounded-xl text-xs font-semibold border transition inline-flex items-center gap-2 ${
                  selectedZone?.id === z.id
                    ? 'bg-cyan-500/15 border-cyan-500/40 text-cyan-200'
                    : 'bg-[#0f1623] border-[#1e2b45] text-slate-400 hover:text-white'
                }`}
              >
                <Globe2 className="w-3.5 h-3.5" />
                {z.domain}
                <span className="text-[10px] px-1.5 py-0.5 rounded bg-slate-800 text-slate-300">
                  {z.records.length}
                </span>
              </button>
            ))}
          </div>

          {selectedZone && (
            <>
              {/* Zone Header + Add/Edit Record Form */}
              <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-[#1a253b]">
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-base font-bold text-white">{selectedZone.domain}</span>
                      <span className="text-[11px] font-mono px-2 py-0.5 rounded bg-[#090d16] text-slate-400 border border-[#1e2b45]">
                        Serial: {selectedZone.serial}
                      </span>
                    </div>
                    <div className="text-xs text-slate-400 mt-0.5 font-mono">
                      NS: {selectedZone.primary_ns}, {selectedZone.secondary_ns}
                    </div>
                  </div>
                  <button
                    onClick={() => deleteZone(selectedZone)}
                    disabled={busy}
                    className="px-3 py-1.5 rounded-xl bg-rose-500/10 hover:bg-rose-500/20 text-rose-300 text-xs font-medium inline-flex items-center gap-1.5 border border-rose-500/25"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    {tx('Bölgeyi Sil', 'Delete Zone')}
                  </button>
                </div>

                {/* Add / Edit Record Form */}
                <form onSubmit={submitRecord} className="grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end">
                  <div className="sm:col-span-2">
                    <label className="block text-[11px] text-slate-400 mb-1">{tx('Tip', 'Type')}</label>
                    <select
                      value={recType}
                      onChange={(e) => setRecType(e.target.value as DNSRecord['type'])}
                      className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    >
                      {RECORD_TYPES.map((t) => (
                        <option key={t} value={t}>
                          {t}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="sm:col-span-2">
                    <label className="block text-[11px] text-slate-400 mb-1">{tx('Ad (Host)', 'Name (Host)')}</label>
                    <input
                      type="text"
                      required
                      value={recName}
                      onChange={(e) => setRecName(e.target.value)}
                      placeholder="@, www, mail"
                      className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    />
                  </div>
                  <div className={recType === 'MX' || recType === 'SRV' ? 'sm:col-span-4' : 'sm:col-span-5'}>
                    <label className="block text-[11px] text-slate-400 mb-1">{tx('Değer (IP / Hedef / TXT)', 'Value (IP / Target / TXT)')}</label>
                    <input
                      type="text"
                      required
                      value={recValue}
                      onChange={(e) => setRecValue(e.target.value)}
                      placeholder={
                        recType === 'A'
                          ? status?.server_ip || '1.2.3.4'
                          : recType === 'TXT'
                            ? 'v=spf1 a mx ~all'
                            : `mail.${selectedZone.domain}.`
                      }
                      className="w-full px-2.5 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    />
                  </div>
                  {(recType === 'MX' || recType === 'SRV') && (
                    <div className="sm:col-span-1">
                      <label className="block text-[11px] text-slate-400 mb-1">{tx('Öncelik', 'Prio')}</label>
                      <input
                        type="number"
                        value={recPrio}
                        onChange={(e) => setRecPrio(Number(e.target.value))}
                        className="w-full px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                      />
                    </div>
                  )}
                  <div className="sm:col-span-1">
                    <label className="block text-[11px] text-slate-400 mb-1">TTL</label>
                    <input
                      type="number"
                      min={60}
                      max={86400}
                      value={recTTL}
                      onChange={(e) => setRecTTL(Number(e.target.value))}
                      className="w-full px-2 py-2 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    />
                  </div>
                  <div className="sm:col-span-2 flex gap-1.5">
                    <button
                      type="submit"
                      disabled={busy}
                      className="flex-1 py-2 px-3 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 text-xs font-semibold inline-flex items-center justify-center gap-1"
                    >
                      {editingRecId ? <Save className="w-3.5 h-3.5" /> : <Plus className="w-3.5 h-3.5" />}
                      {editingRecId ? tx('Kaydet', 'Save') : tx('Ekle', 'Add')}
                    </button>
                    {editingRecId && (
                      <button
                        type="button"
                        onClick={cancelEdit}
                        className="p-2 rounded-xl bg-[#131c2e] text-slate-400 hover:text-white"
                      >
                        <X className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </form>

                {/* Filter + Records Table */}
                <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
                  <div className="flex items-center gap-1 flex-wrap">
                    {['ALL', ...RECORD_TYPES].map((t) => (
                      <button
                        key={t}
                        onClick={() => setFilterType(t)}
                        className={`px-2 py-1 rounded-lg text-[11px] font-mono font-semibold transition ${
                          filterType === t
                            ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/30'
                            : 'bg-[#090d16] text-slate-400 hover:text-slate-200 border border-transparent'
                        }`}
                      >
                        {t}
                      </button>
                    ))}
                  </div>
                  <div className="relative">
                    <Search className="w-3.5 h-3.5 text-slate-500 absolute left-2.5 top-1/2 -translate-y-1/2" />
                    <input
                      type="text"
                      value={search}
                      onChange={(e) => setSearch(e.target.value)}
                      placeholder={tx('Kayıt ara...', 'Filter records...')}
                      className="pl-8 pr-3 py-1.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white"
                    />
                  </div>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead>
                      <tr className="border-b border-[#1a253b] text-slate-400">
                        <th className="py-2 pr-3 font-medium">{tx('Tip', 'Type')}</th>
                        <th className="py-2 pr-3 font-medium">{tx('Ad', 'Name')}</th>
                        <th className="py-2 pr-3 font-medium">{tx('Değer', 'Value')}</th>
                        <th className="py-2 pr-3 font-medium">TTL</th>
                        <th className="py-2 text-right font-medium">{tx('İşlem', 'Actions')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#1a253b]/60">
                      {filteredRecords.map((r) => (
                        <tr key={r.id} className="hover:bg-[#131c2e]/50">
                          <td className="py-2.5 pr-3">
                            <span className="px-2 py-0.5 rounded bg-cyan-500/10 text-cyan-300 font-mono font-semibold text-[11px]">
                              {r.type}
                            </span>
                          </td>
                          <td className="py-2.5 pr-3 font-mono text-white">{r.name}</td>
                          <td className="py-2.5 pr-3 font-mono text-slate-300 break-all max-w-md">
                            {(r.type === 'MX' || r.type === 'SRV') && r.priority !== undefined && (
                              <span className="text-amber-300 mr-1.5">[{r.priority}]</span>
                            )}
                            {r.value}
                          </td>
                          <td className="py-2.5 pr-3 font-mono text-slate-400">{r.ttl}s</td>
                          <td className="py-2.5 text-right whitespace-nowrap">
                            <button
                              onClick={() => startEdit(r)}
                              className="p-1.5 rounded-lg hover:bg-[#1a253b] text-slate-400 hover:text-cyan-300 mr-1"
                              title={tx('Düzenle', 'Edit')}
                            >
                              <Edit3 className="w-3.5 h-3.5" />
                            </button>
                            <button
                              onClick={() => removeRecord(r.id)}
                              disabled={busy}
                              className="p-1.5 rounded-lg hover:bg-rose-500/15 text-slate-400 hover:text-rose-300"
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
              </div>

              {/* Live DNS Dig Tester */}
              <div className="bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-5 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2">
                    <Terminal className="w-4 h-4 text-emerald-400" />
                    <span className="text-sm font-semibold text-white">
                      {tx('Canlı DNS Sorgulama (dig)', 'Live DNS Lookup (dig)')}
                    </span>
                  </div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <select
                      value={lookupType}
                      onChange={(e) => setLookupType(e.target.value)}
                      className="px-2.5 py-1.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    >
                      {['A', 'AAAA', 'MX', 'NS', 'TXT', 'SOA', 'CNAME'].map((t) => (
                        <option key={t} value={t}>
                          {t}
                        </option>
                      ))}
                    </select>
                    <select
                      value={lookupServer}
                      onChange={(e) => setLookupServer(e.target.value)}
                      className="px-2.5 py-1.5 bg-[#090d16] border border-[#1e2b45] rounded-xl text-xs text-white font-mono"
                    >
                      <option value="127.0.0.1">{tx('Yerel BIND9 (127.0.0.1)', 'Local BIND9 (127.0.0.1)')}</option>
                      <option value="1.1.1.1">Cloudflare (1.1.1.1)</option>
                      <option value="8.8.8.8">Google DNS (8.8.8.8)</option>
                    </select>
                    <button
                      onClick={runLookup}
                      disabled={lookupBusy}
                      className="px-3.5 py-1.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 text-xs font-semibold"
                    >
                      {lookupBusy ? tx('Sorgulanıyor...', 'Querying...') : tx('Sorgula', 'Query')}
                    </button>
                  </div>
                </div>
                {lookupOut && (
                  <pre className="bg-[#090d16] border border-[#1e2b45] rounded-xl p-3.5 text-xs font-mono text-cyan-200 overflow-x-auto">
                    {lookupOut}
                  </pre>
                )}
              </div>
            </>
          )}
        </div>
      )}
    </div>
  )
}
