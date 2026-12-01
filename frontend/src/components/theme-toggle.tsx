import { useEffect, useState } from 'react'

import { applyTheme, currentTheme, readStoredTheme, systemTheme } from '../lib/theme'
import type { Theme } from '../lib/theme'
import { MoonIcon, SunIcon } from './icons'

interface ThemeToggleProps {
  className?: string
}

// ThemeToggle is a two-button segmented control. The data-theme attribute on
// <html> (set before paint by THEME_INIT_SCRIPT) is the source of truth.
export function ThemeToggle({ className }: ThemeToggleProps) {
  // The server and the first client render must match, so the real theme is
  // only read after mount.
  const [mounted, setMounted] = useState(false)
  const [theme, setTheme] = useState<Theme>('light')

  useEffect(() => {
    setTheme(currentTheme())
    setMounted(true)
  }, [])

  // Follow the OS preference live until the user makes an explicit choice.
  useEffect(() => {
    if (readStoredTheme()) return
    const query = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => {
      if (readStoredTheme()) return // an explicit choice now wins
      const next = systemTheme()
      applyTheme(next, false)
      setTheme(next)
    }
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [])

  function choose(next: Theme) {
    applyTheme(next)
    setTheme(next)
  }

  const buttonClass =
    'focus-ring grid size-[26px] place-items-center rounded-md text-faint transition-colors duration-150 hover:text-ink aria-pressed:bg-line/70 aria-pressed:text-ink'

  return (
    <div
      role="group"
      aria-label="Tema"
      className={`flex items-center gap-0.5 rounded-lg border border-line bg-surface/60 p-[3px] ${className ?? ''}`}
    >
      <button
        type="button"
        onClick={() => choose('light')}
        aria-pressed={mounted ? theme === 'light' : undefined}
        aria-label="Tema claro"
        title="Tema claro"
        className={buttonClass}
      >
        <SunIcon className="size-[15px]" />
      </button>
      <button
        type="button"
        onClick={() => choose('dark')}
        aria-pressed={mounted ? theme === 'dark' : undefined}
        aria-label="Tema escuro"
        title="Tema escuro"
        className={buttonClass}
      >
        <MoonIcon className="size-[15px]" />
      </button>
    </div>
  )
}
