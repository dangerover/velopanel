import React, { useEffect, useRef, useState } from 'react'
import { Terminal as TermIcon, RefreshCw, Trash2, PlugZap } from 'lucide-react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { useI18n } from '../i18n'

interface Props {
  siteId?: string
  siteDomain?: string
}

export function TerminalView({ siteId, siteDomain }: Props) {
  const { tx } = useI18n()
  const hostRef = useRef<HTMLDivElement | null>(null)
  const termRef = useRef<Terminal | null>(null)
  const fitRef = useRef<FitAddon | null>(null)
  const wsRef = useRef<WebSocket | null>(null)
  const [status, setStatus] = useState<'connecting' | 'connected' | 'closed'>('connecting')
  const [sessionSeq, setSessionSeq] = useState(0)

  useEffect(() => {
    const el = hostRef.current
    if (!el) return

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
      theme: {
        background: '#070a12',
        foreground: '#e2e8f0',
        cursor: '#34d399',
        selectionBackground: '#1e3a5f',
      },
      scrollback: 3000,
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(el)
    fit.fit()
    termRef.current = term
    fitRef.current = fit

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const qs = siteId ? `?site_id=${encodeURIComponent(siteId)}` : ''
    const ws = new WebSocket(`${proto}//${window.location.host}/api/terminal/ws${qs}`)
    ws.binaryType = 'arraybuffer'
    wsRef.current = ws
    setStatus('connecting')

    const sendResize = () => {
      try {
        fit.fit()
        if (ws.readyState === WebSocket.OPEN && term.cols > 0 && term.rows > 0) {
          ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
        }
      } catch {}
    }

    ws.onopen = () => {
      setStatus('connected')
      sendResize()
      term.focus()
    }
    ws.onmessage = (ev) => {
      if (typeof ev.data === 'string') {
        term.write(ev.data)
      } else if (ev.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(ev.data))
      }
    }
    ws.onerror = () => {
      setStatus('closed')
    }
    ws.onclose = () => {
      setStatus('closed')
      term.writeln(`\r\n\x1b[33m[${tx('Terminal bağlantısı kapandı', 'Terminal session closed')}]\x1b[0m`)
    }

    const dataDisp = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(data)
      }
    })

    const ro = new ResizeObserver(() => sendResize())
    ro.observe(el)

    return () => {
      ro.disconnect()
      dataDisp.dispose()
      try {
        ws.close()
      } catch {}
      term.dispose()
      wsRef.current = null
      termRef.current = null
      fitRef.current = null
    }
  }, [siteId, sessionSeq])

  const runQuick = (cmd: string) => {
    const ws = wsRef.current
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(cmd + '\r')
      termRef.current?.focus()
    }
  }

  const quickCommands = siteDomain
    ? ['ls -la', 'pwd', 'php -v', 'df -h']
    : ['ls -la', 'df -h', 'free -h', 'uptime', 'php -v', 'systemctl status velopanel --no-pager -n 10']

  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 bg-[#0f1623] border border-[#1e2b45] rounded-2xl p-4 sm:p-5">
        <div>
          <h2 className="text-lg font-bold text-white flex items-center gap-2">
            <TermIcon className="w-5 h-5 text-emerald-400" />
            {siteDomain
              ? `${tx('Web Terminali', 'Web Terminal')} — ${siteDomain}`
              : tx('Sunucu Web Terminali (Root SSH / PTY)', 'Server Web Terminal (Root PTY)')}
          </h2>
          <p className="text-xs text-slate-400 mt-0.5">
            {siteDomain
              ? tx('Site kök dizini içinde tam etkileşimli komut satırı (composer, wp-cli, artisan, npm).', 'Interactive shell inside your site directory (composer, wp-cli, artisan, npm).')
              : tx('Tarayıcıdan doğrudan etkileşimli Linux kabuğu (tam renk, Ctrl+C, otomatik boyutlandırma).', 'Interactive Linux PTY shell right inside your browser (full color, Ctrl+C, auto-resize).')}
          </p>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <span
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-semibold border ${
              status === 'connected'
                ? 'bg-emerald-500/15 border-emerald-500/35 text-emerald-300'
                : status === 'connecting'
                  ? 'bg-amber-500/15 border-amber-500/35 text-amber-300'
                  : 'bg-rose-500/15 border-rose-500/35 text-rose-300'
            }`}
          >
            <PlugZap className="w-3 h-3" />
            {status === 'connected'
              ? tx('Bağlı', 'Connected')
              : status === 'connecting'
                ? tx('Bağlanıyor...', 'Connecting...')
                : tx('Kapalı', 'Disconnected')}
          </span>
          <button
            type="button"
            onClick={() => termRef.current?.clear()}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[#161f30] hover:bg-[#1f2c44] text-xs font-medium text-slate-200 border border-[#24334d]"
          >
            <Trash2 className="w-3.5 h-3.5" /> {tx('Temizle', 'Clear')}
          </button>
          <button
            type="button"
            onClick={() => setSessionSeq((n) => n + 1)}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-xs font-semibold text-emerald-300 border border-emerald-500/35"
          >
            <RefreshCw className="w-3.5 h-3.5" /> {tx('Yeniden Bağlan', 'Reconnect')}
          </button>
        </div>
      </div>

      {/* Quick command chips */}
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="text-[11px] text-slate-500 mr-1">{tx('Hızlı Komutlar:', 'Quick Commands:')}</span>
        {quickCommands.map((c) => (
          <button
            key={c}
            type="button"
            disabled={status !== 'connected'}
            onClick={() => runQuick(c)}
            className="px-2.5 py-1 rounded-lg bg-[#0f1623] hover:bg-[#161f30] border border-[#1e2b45] text-[11px] font-mono text-cyan-300 disabled:opacity-40 transition"
          >
            {c}
          </button>
        ))}
      </div>

      {/* Terminal Viewport */}
      <div className="rounded-2xl border border-[#1e2b45] bg-[#070a12] p-3 shadow-2xl overflow-hidden">
        <div ref={hostRef} className="w-full h-[520px]" />
      </div>
    </div>
  )
}
