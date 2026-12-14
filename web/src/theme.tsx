import React, { createContext, useContext, useEffect, useState } from 'react'
import { Monitor, Moon, Sun } from 'lucide-react'
import { useI18n } from './i18n'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

interface ThemeContextValue {
  preference: ThemePreference
  resolved: ResolvedTheme
  setPreference: (p: ThemePreference) => void
}

const STORAGE_KEY = 'velopanel_theme'

const ThemeContext = createContext<ThemeContextValue>({
  preference: 'system',
  resolved: 'dark',
  setPreference: () => {},
})

function getSystemTheme(): ResolvedTheme {
  if (typeof window !== 'undefined' && window.matchMedia) {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  }
  return 'dark'
}

function detectInitialPreference(): ThemePreference {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'light' || saved === 'dark' || saved === 'system') {
      return saved
    }
  } catch {}
  return 'system'
}

function applyThemeToDOM(pref: ThemePreference, resolved: ResolvedTheme) {
  const root = document.documentElement
  root.setAttribute('data-theme', resolved)
  root.setAttribute('data-theme-pref', pref)
  root.style.colorScheme = resolved
  if (resolved === 'dark') {
    root.classList.add('dark')
    root.classList.remove('light')
  } else {
    root.classList.add('light')
    root.classList.remove('dark')
  }
}

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [preference, setPreferenceState] = useState<ThemePreference>(detectInitialPreference)
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(getSystemTheme)

  const resolved: ResolvedTheme = preference === 'system' ? systemTheme : preference

  const setPreference = (next: ThemePreference) => {
    setPreferenceState(next)
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {}
  }

  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = (e: MediaQueryListEvent) => {
      setSystemTheme(e.matches ? 'dark' : 'light')
    }
    setSystemTheme(mq.matches ? 'dark' : 'light')
    if (mq.addEventListener) {
      mq.addEventListener('change', onChange)
      return () => mq.removeEventListener('change', onChange)
    }
    mq.addListener(onChange)
    return () => mq.removeListener(onChange)
  }, [])

  useEffect(() => {
    applyThemeToDOM(preference, resolved)
  }, [preference, resolved])

  return (
    <ThemeContext.Provider value={{ preference, resolved, setPreference }}>
      {children}
    </ThemeContext.Provider>
  )
}

export function useTheme() {
  return useContext(ThemeContext)
}

export function ThemeSwitch({ compact = false }: { compact?: boolean }) {
  const { preference, setPreference } = useTheme()
  const { tx } = useI18n()

  const options: Array<{
    id: ThemePreference
    label: string
    title: string
    icon: React.ComponentType<{ className?: string }>
  }> = [
    {
      id: 'system',
      label: tx('Otomatik', 'Auto'),
      title: tx('Sistem Teması (Otomatik)', 'System Theme (Auto)'),
      icon: Monitor,
    },
    {
      id: 'light',
      label: tx('Gündüz', 'Light'),
      title: tx('Gündüz Modu', 'Light Mode'),
      icon: Sun,
    },
    {
      id: 'dark',
      label: tx('Gece', 'Dark'),
      title: tx('Gece Modu', 'Dark Mode'),
      icon: Moon,
    },
  ]

  return (
    <div
      className="inline-flex items-center gap-0.5 p-0.5 rounded-lg bg-[#090d16] border border-[#1e2b45]"
      role="group"
      aria-label={tx('Tema Seçimi', 'Theme Switcher')}
    >
      {options.map((opt) => {
        const Icon = opt.icon
        const active = preference === opt.id
        return (
          <button
            key={opt.id}
            type="button"
            onClick={() => setPreference(opt.id)}
            title={opt.title}
            aria-label={opt.title}
            aria-pressed={active}
            className={`inline-flex items-center gap-1 rounded-md text-[11px] font-semibold transition ${
              compact ? 'px-1.5 py-1' : 'px-2.5 py-1'
            } ${
              active
                ? 'bg-emerald-500 text-slate-950 shadow-sm'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Icon className="w-3.5 h-3.5" />
            {!compact && <span>{opt.label}</span>}
          </button>
        )
      })}
    </div>
  )
}
