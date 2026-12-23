import React, { useEffect, useState } from 'react'
import { api, req } from '../api'
import { card, field, button, minor, post } from './HostingSuite'
import { useI18n } from '../i18n'
import type { Site } from '../types'
import { Server, Terminal, RefreshCw } from 'lucide-react'
type Peer = {
  CanReload: boolean
  Name: string
  URL: string
  Status: string
  CPU: number
  Disk: number
  Sites: number
}
export function Operations() {
  const { tx } = useI18n()
  const [sites, list] = useState<Site[]>([]),
    [site, select] = useState(''),
    [value, change] = useState(''),
    [branch, ref] = useState('main'),
    [busy, wait] = useState(''),
    [output, show] = useState(''),
    [tab, open] = useState('runtime')
  const current = sites.find((s) => s.id === site)
  useEffect(() => {
    api
      .listSites()
      .then((r) => {
        list(r.sites)
        select(r.sites[0]?.id || '')
      })
      .catch((e) => show(e.message))
  }, [])
  const [database, setDatabase] = useState('')
  const groups: Record<string, [string, string, Record<string, string>]> = {
    runtime: [
      tx('Kaynaklar', 'Resources'),
      tx(
        'İşlemci ve bellek sınırları uygulama servisine uygulanır. Disk ve inode için kullanıcı kotası gerekir.',
        'CPU and memory apply to the application service. Disk and inode limits require filesystem quotas.',
      ),
      {
        runtime: tx('Süreçler ve bellek', 'Processes and memory'),
        limits: tx('Paket sınırlarını uygula', 'Apply plan limits'),
        repair: tx('Dosya sahipliğini onar', 'Repair file ownership'),
        scan: tx('ClamAV taraması', 'ClamAV scan'),
      },
    ],
    wp: [
      'WordPress',
      tx(
        'WP-CLI gerekir. Güncellemeler doğrudan seçilen siteye uygulanır.',
        'Requires WP-CLI. Updates affect the selected site.',
      ),
      {
        'wp-health': tx('Çekirdeği doğrula', 'Verify core'),
        'wp-plugins': tx('Eklentiler', 'Plugins'),
        'wp-themes': tx('Temalar', 'Themes'),
        'wp-maintain': tx('Bakıma al', 'Maintenance on'),
        'wp-live': tx('Yayına al', 'Maintenance off'),
        'wp-update-plugins': tx('Eklentileri güncelle', 'Update plugins'),
        'wp-update-themes': tx('Temaları güncelle', 'Update themes'),
        'wp-version': tx('Belirtilen çekirdek sürümüne geç', 'Install specified core version'),
        'wp-core': tx('Çekirdeği güncelle', 'Update core'),
        'wp-auto-plugins': tx('Otomatik eklenti güncellemesini aç', 'Enable plugin auto-updates'),
        'wp-auto-themes': tx('Otomatik tema güncellemesini aç', 'Enable theme auto-updates'),
      },
    ],
    laravel: [
      'Laravel',
      tx('Artisan ve Supervisor kuyruk yönetimi', 'Artisan and Supervisor queue controls'),
      {
        'laravel-status': 'Artisan about',
        'laravel-failed': 'Queue failed',
        'laravel-restart': 'Queue restart',
        'laravel-cache': 'Optimize clear',
        'laravel-maintain': 'Artisan down',
        'laravel-live': 'Artisan up',
        'supervisor-install': tx('Kuyruk işçisi kur', 'Install worker'),
        'supervisor-start': 'Supervisor start',
        'supervisor-stop': 'Supervisor stop',
        'supervisor-status': 'Supervisor status',
      },
    ],
    git: [
      'Git',
      tx(
        'Herkese açık GitHub veya GitLab deposu. Aynı adlı dosyalar güncellenir. Otomatik dağıtım 5 dakikada bir kontrol eder.',
        'Public GitHub or GitLab repository. Matching files are overwritten. Automatic deploy checks every five minutes.',
      ),
      {
        deploy: tx('Şimdi dağıt', 'Deploy now'),
        'auto-deploy': tx('Otomatik dağıtımı aç', 'Enable automatic deploy'),
        'stop-deploy': tx('Otomatik dağıtımı durdur', 'Stop automatic deploy'),
      },
    ],
    stage: [
      'Staging',
      tx(
        'Üstte boş hedef siteyi, aşağıda kaynak siteyi seç. Yalnızca genel web dosyalarını kopyalar. Gizli yapılandırmayı, SQL ve posta verilerini ayrı taşı.',
        'Choose an empty destination above and a source below. Copies public web files only. Move private configuration, SQL and mail separately.',
      ),
      { stage: tx('Dosyaları kopyala', 'Copy files'), 'stage-sql': tx('Veritabanını klonla', 'Clone database') },
    ],
    cpanel: [
      'cPanel',
      tx(
        'Arşiv konumu /var/lib/velopanel-import/KULLANICI.tar.gz. Dosya ve SQL aktarımı ayrıdır. E-posta ve DNS elle taşınır.',
        'Archive path /var/lib/velopanel-import/USER.tar.gz. Import files and SQL separately. Migrate DNS and email manually.',
      ),
      {
        'cpanel-unpack': tx('Arşivi hazırla', 'Prepare archive'),
        'cpanel-preview': tx('Önizle', 'Preview'),
        'cpanel-import': tx('Web dosyalarını al', 'Import web files'),
        'cpanel-sql': tx('MariaDB verisini taşı', 'Import MariaDB data'),
      },
    ],
    cf: [
      'Cloudflare',
      tx(
        'Seçili alan adına A veya AAAA kaydı ekler. VP_CF_TOKEN ve VP_CF_ZONE gerekir.',
        'Create an A or AAAA record for this domain. Requires VP_CF_TOKEN and VP_CF_ZONE.',
      ),
      { cloudflare: tx('DNS kaydı ekle', 'Create DNS record') },
    ],
  }
  const run = async (id: string, label: string) => {
    if (
      ![
        'runtime',
        'scan',
        'wp-health',
        'wp-plugins',
        'wp-themes',
        'cpanel-preview',
        'laravel-status',
        'laravel-failed',
        'supervisor-status',
      ].includes(id) &&
      !confirm(current?.domain + ' • ' + label + '?')
    )
      return
    wait(id)
    show('')
    try {
      const d = await post<{ output: string }>('/api/tools', {
        Action: id,
        Site: site,
        Value: value,
        Branch: branch,
        Database: database,
      })
      show(d.output || tx('Tamamlandı', 'Complete'))
    } catch (e: any) {
      show(e.message)
    } finally {
      wait('')
    }
  }
  return (
    <>
      <section className={card}>
        <h1 className="text-xl font-semibold flex gap-2 items-center">
          <Terminal className="text-emerald-400" />
          {tx('Uygulama araçları', 'Application tools')}
        </h1>
        <select
          aria-label={tx('Hedef site', 'Target site')}
          className={field}
          disabled={!!busy}
          value={site}
          onChange={(e) => {
            select(e.target.value)
            show('')
            change('')
          }}
        >
          {sites.map((s) => (
            <option key={s.id} value={s.id}>
              {s.domain} · {s.preset} ·{' '}
              {s.isolated ? tx('Ayrı kullanıcı', 'Dedicated') : tx('Ortak kullanıcı', 'Shared')}
            </option>
          ))}
        </select>
        {!current && <p>{tx('Önce bir site oluştur.', 'Create a site first.')}</p>}
        <div className="flex flex-wrap gap-2">
          {Object.entries(groups).map(([k, [l]]) => (
            <button
              disabled={!!busy}
              className={k === tab ? button : minor}
              key={k}
              onClick={() => {
                open(k)
                setDatabase('')
                change('')
                show('')
              }}
            >
              {l}
            </button>
          ))}
        </div>
        <p className="text-slate-400">{groups[tab][1]}</p>
        {current && !current.isolated && tab !== 'cf' && (
          <p className="text-amber-300">
            {tx(
              'Uygulama komutları için ayrı Linux kullanıcısı gerekir.',
              'Application commands require a dedicated Linux user.',
            )}
          </p>
        )}
        {tab === 'stage' ? (
          <select aria-label="Source" className={field} value={value} onChange={(e) => change(e.target.value)}>
            <option value="">{tx('Kaynak site', 'Source site')}</option>
            {sites
              .filter((s) => s.id !== site && s.isolated)
              .map((s) => (
                <option key={s.id} value={s.id}>
                  {s.domain}
                </option>
              ))}
          </select>
        ) : (
          ['git', 'cf', 'cpanel', 'wp'].includes(tab) && (
            <input
              value={value}
              className={field}
              onChange={(e) => change(e.target.value.trim())}
              placeholder={
                tab === 'git'
                  ? 'https://github.com/owner/project'
                  : tab === 'wp'
                    ? tx('İsteğe bağlı çekirdek sürümü', 'Optional WordPress core version')
                    : tab === 'cf'
                      ? 'IPv4 / IPv6'
                      : tx('cPanel kullanıcı adı', 'cPanel username')
              }
            />
          )
        )}
        {['stage', 'cpanel'].includes(tab) && (
          <label className="text-xs block text-slate-400">
            {tx(
              'Veri aktarımı için kaynak MariaDB adı (.sql olmadan). Yeni ve ayrı bir veritabanı oluşturulur.',
              'Source MariaDB name without .sql. Import creates a separate new database.',
            )}
            <input className={field} value={database} onChange={(e) => setDatabase(e.target.value.trim())} />
          </label>
        )}
        {tab === 'git' && (
          <input aria-label="Branch" className={field} value={branch} onChange={(e) => ref(e.target.value)} />
        )}
        <div className="flex gap-2 flex-wrap">
          {Object.entries(groups[tab][2]).map(([k, l]) => (
            <button
              key={k}
              disabled={!site || !!busy || (!current?.isolated && !['cloudflare', 'repair'].includes(k))}
              className={minor}
              onClick={() => run(k, l)}
            >
              {busy === k ? '…' : l}
            </button>
          ))}
        </div>
        {output && (
          <pre
            role="status"
            className="text-xs p-4 bg-slate-950 text-slate-200 rounded-xl overflow-auto max-h-72 whitespace-pre-wrap"
          >
            {output}
          </pre>
        )}
      </section>
    </>
  )
}

export function Fleet() {
  const { tx } = useI18n()
  const [peers, fleet] = useState<Peer[]>([])
  const [busy, wait] = useState('')
  const [output, show] = useState('')
  const load = () =>
    req<Peer[]>('/api/fleet')
      .then((data) => { fleet(data || []); show('') })
      .catch((e) => show(e.message))
  useEffect(() => {
    load()
  }, [])
  return (
    <>
      <section className={card}>
        <div className="flex items-center gap-2">
          <Server className="text-cyan-400" />
          <h2 className="font-semibold flex-1">{tx('Sunucular', 'Servers')}</h2>
          <button className={minor} aria-label={tx('Yenile', 'Refresh')} onClick={load}>
            <RefreshCw size={14} />
          </button>
        </div>
        {output && <p role="status" className="text-sm">{output}</p>}
        {!output && !peers.length && (
          <p className="text-slate-400">
            {tx('İzlenecek sunucuları fleet.json dosyasına ekle.', 'Add monitored servers to fleet.json.')}
          </p>
        )}
        {peers.map((p) => (
          <div key={p.URL} className="flex gap-4 flex-wrap border-t pt-3 border-slate-700">
            <a target="_blank" rel="noreferrer" href={p.URL} className="text-cyan-300">
              {p.Name} ↗
            </a>
            <span>{p.Status}</span>
            {p.CanReload && p.Status === 'online' && (
              <button
                className={minor}
                disabled={!!busy}
                onClick={async () => {
                  if (
                    !confirm(
                      p.Name +
                        ' • ' +
                        tx('Nginx yapılandırmasını test edip yeniden yükle?', 'Test and reload Nginx?'),
                    )
                  )
                    return
                  wait('reload')
                  try {
                    await post('/api/fleet/reload', { Name: p.Name })
                    show(p.Name + ' • Nginx OK')
                  } catch (e: any) {
                    show(e.message)
                  } finally {
                    wait('')
                  }
                }}
              >
                {tx('Nginx yeniden yükle', 'Reload Nginx')}
              </button>
            )}
            {p.Status === 'online' && (
              <span>
                CPU {p.CPU.toFixed(1)}% · Disk {p.Disk.toFixed(1)}% · {p.Sites} {tx('site', 'sites')}
              </span>
            )}
          </div>
        ))}
      </section>
    </>
  )
}
