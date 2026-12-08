import React, { createContext, useContext, useEffect, useState } from 'react'
import { Languages } from 'lucide-react'

export type Lang = 'tr' | 'en'

interface I18nContextValue {
  lang: Lang
  setLang: (l: Lang) => void
  tx: (tr: string, en: string) => string
}

const I18nContext = createContext<I18nContextValue>({
  lang: 'tr',
  setLang: () => {},
  tx: (tr) => tr,
})

function detectInitialLang(): Lang {
  try {
    const saved = localStorage.getItem('velopanel_lang')
    if (saved === 'en' || saved === 'tr') return saved
    if (typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('en')) {
      return 'en'
    }
  } catch {}
  return 'tr'
}

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [lang, setLangState] = useState<Lang>(detectInitialLang)

  const setLang = (l: Lang) => {
    setLangState(l)
    try {
      localStorage.setItem('velopanel_lang', l)
    } catch {}
  }

  useEffect(() => {
    document.documentElement.lang = lang
    document.title =
      lang === 'en'
        ? 'VeloPanel — Fast PHP Hosting Control Panel'
        : 'VeloPanel — Hızlı PHP Hosting Kontrol Paneli'
  }, [lang])

  const tx = (tr: string, en: string) => (lang === 'en' ? en : tr)

  return <I18nContext.Provider value={{ lang, setLang, tx }}>{children}</I18nContext.Provider>
}

export function useI18n() {
  return useContext(I18nContext)
}

export function LangSwitch({ compact = false }: { compact?: boolean }) {
  const { lang, setLang } = useI18n()
  return (
    <div
      className="inline-flex items-center gap-1 p-0.5 rounded-lg bg-[#090d16] border border-[#1e2b45]"
      title={lang === 'en' ? 'Switch Language (TR / EN)' : 'Dil Değiştir (TR / EN)'}
    >
      {!compact && <Languages className="w-3.5 h-3.5 text-slate-400 ml-1.5 mr-0.5" />}
      <button
        type="button"
        onClick={() => setLang('tr')}
        className={`px-2 py-0.5 rounded-md text-[11px] font-semibold transition ${
          lang === 'tr'
            ? 'bg-emerald-500 text-slate-950 shadow-sm'
            : 'text-slate-400 hover:text-slate-200'
        }`}
      >
        TR
      </button>
      <button
        type="button"
        onClick={() => setLang('en')}
        className={`px-2 py-0.5 rounded-md text-[11px] font-semibold transition ${
          lang === 'en'
            ? 'bg-emerald-500 text-slate-950 shadow-sm'
            : 'text-slate-400 hover:text-slate-200'
        }`}
      >
        EN
      </button>
    </div>
  )
}
