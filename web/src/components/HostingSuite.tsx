import React, { useEffect, useState } from 'react'
import { api, req } from '../api'
import { useI18n } from '../i18n'
import type { PanelUser } from '../types'
import { ShieldCheck, Activity, RefreshCw, Boxes, Monitor, CheckCircle, AlertTriangle, Copy, Check, QrCode } from 'lucide-react'

export const card = 'bg-[#0f1623] rounded-2xl border border-[#1e2b45] p-5 space-y-4 text-sm mb-5'
export const field =
  'bg-[#090d16] border border-slate-700 rounded-lg px-3 py-2 w-full text-sm text-slate-100 focus:border-emerald-400'
export const button =
  'px-4 py-2 text-sm rounded-lg font-semibold bg-emerald-400 text-slate-950 hover:bg-emerald-300 disabled:opacity-50'
export const minor =
  'px-3 py-2 text-xs rounded-lg border border-slate-700 text-slate-200 hover:border-cyan-400 disabled:opacity-50'
export const post = <T,>(url: string, data: unknown) => req<T>(url, { method: 'POST', body: JSON.stringify(data) })
type Account = {
  enabled: boolean
  remaining: number
  secret?: string
  otpauth_url?: string
  qr_data_url?: string
  codes?: string[]
  current: string
  devices: { Agent: string; IP: string; Since: string; ID: string }[]
}
export function AccountSecurity() {
  const { tx } = useI18n()
  const [data, set] = useState<Account>(),
    [password, pw] = useState(''),
    [code, otp] = useState(''),
    [error, err] = useState(''),
    [busy, wait] = useState(false),
    [copied, setCopied] = useState(false)
  const copySecret = async (val: string) => {
    try {
      await navigator.clipboard.writeText(val)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      /* ignore clipboard error on insecure origin */
    }
  }
  const run = async (action?: string, ID?: string) => {
    wait(true)
    err('')
    try {
      const d = action
        ? await post<Account>('/api/account', { Action: action, ID, Password: password, Code: code })
        : await req<Account>('/api/account')
      set(d)
      otp('')
      if (!d.secret) pw('')
    } catch (e: any) {
      err(e.message)
    } finally {
      wait(false)
    }
  }
  useEffect(() => {
    run()
  }, [])
  return (
    <section className={card}>
      <h2 className="flex gap-2 items-center font-semibold text-base">
        <ShieldCheck className="text-emerald-400" />
        {tx('Hesap güvenliği', 'Account security')}
      </h2>
      {error && (
        <p role="alert" className="text-rose-300">
          {error}
        </p>
      )}
      {data && (
        <>
          <p className="text-slate-300">
            {data.enabled
              ? tx(
                  'İki aşamalı giriş etkin. Kalan kurtarma kodu sayısı',
                  'Two-step login active. Remaining recovery codes',
                ) +
                ' ' +
                data.remaining
              : tx('Kimlik doğrulama uygulamasıyla girişini koru.', 'Protect sign-in with an authenticator app.')}
          </p>
          {data.codes && (
            <div className="bg-amber-400/10 p-4 rounded-xl text-amber-200">
              <p>
                {tx(
                  'Bu kodları şimdi güvenli bir yerde sakla. Her biri bir kez kullanılır.',
                  'Save these codes securely now. Each works once.',
                )}
              </p>
              <pre className="my-3">{data.codes.join('\n')}</pre>
              <button className={minor} onClick={() => run()}>
                {tx('Kaydettim', 'Saved')}
              </button>
            </div>
          )}
          {data.secret && (
            <div className="p-4 rounded-xl bg-[#090d16] border border-cyan-500/30 flex flex-col sm:flex-row gap-5 items-center sm:items-start">
              {data.qr_data_url && (
                <div className="bg-white p-3 rounded-xl shadow-lg shrink-0 border border-slate-200">
                  <img
                    src={data.qr_data_url}
                    alt={tx('2FA Karekod (QR)', '2FA QR Code')}
                    className="w-44 h-44 block"
                    style={{ imageRendering: 'pixelated' }}
                  />
                </div>
              )}
              <div className="space-y-3 min-w-0 flex-1">
                <div className="flex items-center gap-2 text-cyan-300 font-semibold">
                  <QrCode className="w-4 h-4 shrink-0" />
                  <span>{tx('Karekodu (QR) Uygulamanızla Okutun', 'Scan the QR Code with Your Authenticator App')}</span>
                </div>
                <ol className="text-xs text-slate-300 space-y-1.5 list-decimal list-inside">
                  <li>
                    {tx(
                      'Google Authenticator, Authy, 1Password veya Microsoft Authenticator uygulamasını açın.',
                      'Open Google Authenticator, Authy, 1Password, or Microsoft Authenticator.',
                    )}
                  </li>
                  <li>
                    {tx(
                      'Soldaki karekodu (QR) telefonunuzun kamerasıyla okutun.',
                      'Scan the QR code with your phone camera.',
                    )}
                  </li>
                  <li>
                    {tx(
                      'Uygulamada oluşan 6 haneli kodu aşağıdaki alana girip Doğrula butonuna basın.',
                      'Enter the 6-digit verification code below and click Confirm.',
                    )}
                  </li>
                </ol>
                <div className="pt-1">
                  <div className="text-[11px] text-slate-400 mb-1">
                    {tx('Karekod okutamıyorsanız manuel kurulum anahtarı:', 'Can’t scan? Enter this setup key manually:')}
                  </div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <code className="px-2.5 py-1.5 rounded-lg bg-[#0f1623] border border-[#1e2b45] text-cyan-300 font-mono text-xs break-all select-all">
                      {data.secret}
                    </code>
                    <button
                      type="button"
                      onClick={() => copySecret(data.secret!)}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-[#161f30] hover:bg-[#1f2c44] border border-slate-700 text-xs text-slate-200 transition"
                    >
                      {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                      {copied ? tx('Kopyalandı', 'Copied') : tx('Kopyala', 'Copy')}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          )}
          <form
            className="flex gap-3 flex-wrap"
            onSubmit={(e) => {
              e.preventDefault()
              if (!data.enabled || confirm(tx('İki aşamalı giriş kapatılsın mı?', 'Disable MFA?')))
                run(data.enabled ? 'disable' : data.secret ? 'enable' : 'begin')
            }}
          >
            <input
              className={field + ' max-w-xs'}
              type="password"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => pw(e.target.value)}
              placeholder={tx('Mevcut parola', 'Current password')}
            />
            {(data.secret || data.enabled) && (
              <input
                className={field + ' max-w-xs'}
                required
                autoComplete="one-time-code"
                value={code}
                onChange={(e) => otp(e.target.value.trim())}
                placeholder={tx('Doğrulama kodu', 'Verification code')}
              />
            )}
            <button className={data.enabled ? minor : button} disabled={busy}>
              {data.enabled
                ? tx('2FA kapat', 'Disable MFA')
                : data.secret
                  ? tx('Doğrula', 'Confirm')
                  : tx('2FA kur', 'Set up MFA')}
            </button>
            {data.secret && !data.enabled && (
              <button type="button" className={minor} disabled={busy} onClick={() => run()}>
                {tx('İptal', 'Cancel')}
              </button>
            )}
          </form>
          {data.devices.map((d) => (
            <div key={d.ID} className="flex gap-3 border-t border-slate-800 pt-3 items-center">
              <Monitor size={18} />
              <div className="flex-1 min-w-0">
                <p>
                  {d.IP} · {new Date(d.Since).toLocaleString()}
                </p>
                <p className="text-xs text-slate-400 truncate" title={d.Agent}>
                  {d.Agent}
                </p>
              </div>
              {d.ID === data.current ? (
                <span className="text-emerald-300">{tx('Bu cihaz', 'This device')}</span>
              ) : (
                <button disabled={busy} className={minor} onClick={() => run('revoke', d.ID)}>
                  {tx('Çıkış yaptır', 'Revoke')}
                </button>
              )}
            </div>
          ))}
        </>
      )}
    </section>
  )
}

const blank = {
  LimitTraffic: false,
  Name: '',
  DiskMB: 0,
  TrafficMB: 0,
  Domains: 0,
  Databases: 0,
  Inodes: 0,
  Mail: 0,
  CPU: 0,
  RAM: 0,
}
type Plan = typeof blank
type Sub = { Owner: string; Reseller: string; Plan: string }
type Usage = Omit<Plan, 'Name' | 'CPU' | 'RAM'> & {
  Domain: string
  PHP: string
  Site: string
  Partial: boolean
  Requests: number
  Errors: number
}
type Hosting = {
  config: { Plans: Record<string, Plan>; Sites: Record<string, Sub> }
  usage: Usage[]
  at: string
  userID: string
  nginx: boolean
}
export function Plans({ customer = false }: { customer?: boolean }) {
  const { tx } = useI18n()
  const [info, set] = useState<Hosting>(),
    [users, list] = useState<PanelUser[]>([]),
    [plan, edit] = useState(blank),
    [error, err] = useState(''),
    [busy, wait] = useState(false)
  const labels = {
    DiskMB: tx('Disk (MB)', 'Disk (MB)'),
    TrafficMB: tx('Trafik (MB)', 'Traffic (MB)'),
    Domains: tx('Alan adı', 'Domains'),
    Databases: tx('Veritabanı', 'Databases'),
    Mail: tx('Posta kutusu', 'Mailboxes'),
    Inodes: 'Inode',
  }
  const fields = { ...labels, CPU: 'CPU (%)', RAM: 'RAM (MB)' }
  const load = async (payload?: unknown) => {
    wait(true)
    err('')
    try {
      if (payload) await post('/api/hosting', payload)
      set(await req<Hosting>('/api/hosting'))
      if (!customer) list((await api.listPanelUsers()).users || [])
    } catch (e: any) {
      err(e.message)
    } finally {
      wait(false)
    }
  }
  useEffect(() => {
    load()
  }, [])
  const plans = Object.values(info?.config.Plans || {})
  return (
    <div>
      {error && (
        <p role="alert" className="text-rose-300 mb-3">
          {error}
        </p>
      )}
      {!customer && (
        <form
          className={card}
          onSubmit={(e) => {
            e.preventDefault()
            load({ Action: 'save', Plan: plan })
          }}
        >
          <div className="flex items-center gap-2">
            <Boxes className="text-emerald-400" />
            <h1 className="text-lg font-semibold">{tx('Hosting paketleri', 'Hosting plans')}</h1>
          </div>
          <div className="flex gap-2 flex-wrap">
            {[blank, ...plans].map((p) => (
              <button
                type="button"
                key={p.Name}
                className={p.Name === plan.Name ? button : minor}
                onClick={() => edit(p)}
              >
                {p.Name || tx('+ Yeni paket', '+ New plan')}
              </button>
            ))}
          </div>
          <div className="grid sm:grid-cols-3 gap-3">
            <label className="text-xs text-slate-400">
              {tx('Paket adı', 'Plan name')}
              <input
                required
                className={field}
                value={plan.Name}
                onChange={(e) => edit({ ...plan, Name: e.target.value })}
              />
            </label>
            {Object.entries(fields).map(([k, l]) => (
              <label key={k} className="text-xs text-slate-400">
                {l}
                <input
                  type="number"
                  min="0"
                  step="1"
                  required
                  className={field}
                  value={plan[k as keyof typeof fields]}
                  onChange={(e) => edit({ ...plan, [k]: Number(e.target.value) })}
                />
              </label>
            ))}
          </div>
          <label className="flex gap-2 items-start text-sm">
            <input
              className="mt-1"
              type="checkbox"
              checked={!!plan.LimitTraffic}
              onChange={(e) => edit({ ...plan, LimitTraffic: e.target.checked })}
            />
            {tx(
              'Ayrı kullanıcılı Nginx sitelerinde trafik sınırında HTTP 429 döndür',
              'Return HTTP 429 at the traffic cap on isolated Nginx sites',
            )}
          </label>
          <p className="text-xs text-slate-400">
            {tx(
              '0 sınırsızdır. Site başına uygulanır. CPU ve RAM için Linux kaynak kuralını ayrıca uygula. Trafik sınırı varsayılan olarak uyarır.',
              'Zero means unlimited. Per site. Apply Linux controls separately for CPU and RAM. Traffic defaults to alerts only.',
            )}
          </p>
          <div className="flex gap-2">
            <button className={button} disabled={busy}>
              {tx('Paketi kaydet', 'Save plan')}
            </button>
            {plans.some((p) => p.Name === plan.Name) && (
              <button
                type="button"
                className={minor}
                onClick={() =>
                  confirm(plan.Name + ' • ' + tx('Silinsin mi?', 'Delete?')) &&
                  load({ Action: 'remove', Plan: plan })
                }
              >
                {tx('Sil', 'Delete')}
              </button>
            )}
          </div>
        </form>
      )}
      {info && (
        <div className={card}>
          <div className="flex items-center gap-2">
            <Activity size={18} className="text-cyan-400" />
            <h2 className="font-semibold flex-1">{tx('Site kullanımı', 'Site usage')}</h2>
            <button className={minor} aria-label="Refresh" onClick={() => load()}>
              <RefreshCw size={14} />
            </button>
          </div>
          {info.usage.map((u) => {
            const sub = info.config.Sites[u.Site] || { Plan: '', Owner: '', Reseller: '' },
              p = info.config.Plans[sub.Plan]
            const assign = (key: string, value: string) =>
              load({ Action: 'assign', Site: u.Site, Subscription: { ...sub, [key]: value } })
            return (
              <div key={u.Site} className="border-t border-slate-800 pt-4 space-y-3">
                <div className="flex flex-wrap gap-2 items-center">
                  <strong className="text-white">{u.Domain}</strong>
                  <span className="text-xs text-cyan-300">{sub.Plan}</span>
                  {u.Partial && <span className="text-amber-300 text-xs">{tx('Ölçüm eksik', 'Partial data')}</span>}
                  {customer && info.userID && info.usage.length > 1 && (
                    <button
                      className={minor}
                      onClick={async () => {
                        try {
                          await post('/api/hosting/switch', { Site: u.Site })
                          location.reload()
                        } catch (e: any) {
                          err(e.message)
                        }
                      }}
                    >
                      {tx('Siteyi yönet', 'Manage site')}
                    </button>
                  )}
                </div>
                {customer && sub.Reseller && sub.Reseller === info.userID && <ClientAccounts site={u.Site} />}
                {!customer && (
                  <div className="grid sm:grid-cols-3 gap-3">
                    <label className="text-xs text-slate-400">
                      {tx('Paket', 'Plan')}
                      <select
                        className={field}
                        disabled={busy}
                        value={sub.Plan}
                        onChange={(e) => assign('Plan', e.target.value)}
                      >
                        <option value="">—</option>
                        {plans.map((p) => (
                          <option key={p.Name}>{p.Name}</option>
                        ))}
                      </select>
                    </label>
                    {(['Owner', 'Reseller'] as const).map((k) => (
                      <label key={k} className="text-xs text-slate-400">
                        {k === 'Owner'
                          ? tx('Ek müşteri erişimi', 'Additional owner')
                          : tx('Bayi erişimi', 'Reseller access')}
                        <select
                          className={field}
                          disabled={busy}
                          value={sub[k]}
                          onChange={(e) => {
                            if (
                              !e.target.value ||
                              confirm(
                                tx(
                                  'Bu kullanıcıya site yönetim erişimi verilsin mi?',
                                  'Grant this user management access to this site?',
                                ),
                              )
                            )
                              assign(k, e.target.value)
                          }}
                        >
                          <option value="">—</option>
                          {users.map((v) => (
                            <option key={v.id} value={v.id}>
                              {v.username}
                            </option>
                          ))}
                        </select>
                      </label>
                    ))}
                  </div>
                )}
                <div className="grid sm:grid-cols-3 gap-4">
                  {(Object.keys(labels) as (keyof typeof labels)[]).map((k) => {
                    const cap = p?.[k] || 0,
                      val = u[k],
                      ratio = cap ? Math.min(100, (val * 100) / cap) : 0
                    return (
                      <div key={k} className="text-xs">
                        <div className="flex justify-between mb-2">
                          <span className="text-slate-400">{labels[k]}</span>
                          <span>
                            {val} / {cap || '∞'}
                          </span>
                        </div>
                        <div className="rounded bg-slate-800 h-1">
                          <div
                            className={(ratio >= 85 ? 'bg-amber-400' : 'bg-emerald-400') + ' h-1 rounded'}
                            style={{ width: ratio + '%' }}
                          />
                        </div>
                      </div>
                    )
                  })}
                </div>
                <div className="text-xs text-slate-400">
                  {info.nginx
                    ? tx('Bu ay eldeki Nginx kayıtları', 'Available Nginx logs this month') +
                      ' · ' +
                      u.Requests +
                      ' HTTP · ' +
                      u.Errors +
                      ' 5xx'
                    : tx('Trafik için Nginx kayıtları gerekiyor', 'Traffic requires Nginx logs')}
                </div>
              </div>
            )
          })}
          {info.usage.length === 0 && <p>{tx('Henüz site yok.', 'No sites yet.')}</p>}
        </div>
      )}
    </div>
  )
}
export function AlertCenter() {
  const { tx } = useI18n()
  const [info, set] = useState<{
      Active: Record<string, string>
      Channels: string[]
      Failed: string[]
      Checked: string
    }>(),
    [error, err] = useState('')
  useEffect(() => {
    const load = () =>
      req<NonNullable<typeof info>>('/api/alerts')
        .then(set)
        .catch((e) => err(e.message))
    load()
    const id = setInterval(load, 60000)
    return () => clearInterval(id)
  }, [])
  const items = Object.values(info?.Active || {})
  return (
    <section className={card}>
      <div className="flex gap-2 items-center">
        {items.length ? (
          <AlertTriangle size={18} className="text-amber-400" />
        ) : (
          <CheckCircle size={18} className="text-emerald-400" />
        )}
        <strong>
          {tx('İşlem bekleyenler', 'Needs attention')} · {items.length}
        </strong>
      </div>
      {error ||
        items.map((x) => (
          <p key={x} className="text-amber-200">
            {x}
          </p>
        ))}
      <p className="text-xs text-slate-400">
        {info?.Active
          ? new Date(info.Checked).toLocaleString()
          : tx('Linux ölçümü bekleniyor', 'Waiting for Linux metrics')}{' '}
        ·{' '}
        {info?.Channels?.join(', ') || tx('Bildirim kanalı yapılandırılmadı', 'No notification channel configured')}
      </p>
      {info?.Failed?.length ? (
        <p className="text-rose-300">
          {tx('İletim başarısız', 'Delivery failed')} {info.Failed.join(', ')}
        </p>
      ) : null}
    </section>
  )
}

function ClientAccounts({ site }: { site: string }) {
  const { tx } = useI18n()
  const [clients, set] = useState<PanelUser[]>([]),
    [username, user] = useState(''),
    [password, pass] = useState(''),
    [error, err] = useState(''),
    [busy, wait] = useState(false)
  async function action(Action: string, ID?: string) {
    try {
      wait(true)
      err('')
      set(
        await post<PanelUser[]>('/api/hosting/clients', {
          Site: site,
          Action,
          ID,
          ...(Action === 'create' ? { Username: username, Password: password } : {}),
        }),
      )
      if (Action === 'create') {
        user('')
        pass('')
      }
    } catch (e: any) {
      err(e.message)
    } finally {
      wait(false)
    }
  }
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open) action('list')
      }}
      className="border border-slate-700 rounded-lg p-3"
    >
      <summary className="cursor-pointer text-cyan-300">
        {tx('Bayi • Alt hesaplar', 'Reseller • Customer accounts')}
      </summary>
      {clients.map((u) => (
        <div key={u.id} className="flex justify-between my-2">
          <span>{u.username}</span>
          <button className={minor} disabled={busy} onClick={() => action(u.active ? 'disable' : 'enable', u.id)}>
            {u.active ? tx('Panel erişimini kapat', 'Disable login') : tx('Etkinleştir', 'Enable')}
          </button>
        </div>
      ))}
      <p className="text-xs text-slate-400 my-2">
        {tx(
          'Yeni kullanıcı bu sitede kendi yetkilerinizi devralır. VHost ve bayi yetkileri aktarılmaz.',
          'New users inherit your site permissions except vhost and reseller controls.',
        )}
      </p>
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          action('create')
        }}
      >
        <input
          className={field + ' max-w-xs'}
          placeholder={tx('Kullanıcı adı', 'Username')}
          required
          value={username}
          onChange={(e) => user(e.target.value)}
        />
        <input
          className={field + ' max-w-xs'}
          placeholder={tx('Parola (en az 12 karakter)', 'Password (12 characters minimum)')}
          type="password"
          autoComplete="new-password"
          minLength={12}
          required
          value={password}
          onChange={(e) => pass(e.target.value)}
        />
        <button disabled={busy} className={minor}>
          {tx('Müşteri oluştur', 'Add customer')}
        </button>
      </form>
      {error && <p className="text-rose-300">{error}</p>}
    </details>
  )
}

export function Audit() {
  const { tx } = useI18n()
  const [rows, set] = useState<
      { ID: string; Actor: string; At: string; Route: string; Resource: string; Site: string; Status: number }[]
    >([]),
    [error, err] = useState('')
  return (
    <details
      className={card}
      onToggle={(e) => {
        if (e.currentTarget.open)
          req<typeof rows>('/api/audit')
            .then((d) => set(d.reverse()))
            .catch((e) => err(e.message))
      }}
    >
      <summary className="cursor-pointer">{tx('Bu ayki son 100 işlem', 'Latest 100 changes this month')}</summary>
      {error || (!rows.length && tx('Kayıt yok', 'No changes'))}
      <div className="max-h-80 overflow-auto">
        {rows.map((row) => (
          <div className="py-2 text-xs border-t border-slate-700" key={row.ID}>
            <p>
              {new Date(row.At).toLocaleString()} · {row.Actor} ·{' '}
              <span className={row.Status >= 400 ? 'text-rose-400' : 'text-emerald-400'}>{row.Status}</span>
            </p>
            <p className="font-mono break-all">
              {row.Route} {row.Resource || row.Site}
            </p>
            <p className="text-slate-500">{row.ID}</p>
          </div>
        ))}
      </div>
    </details>
  )
}
