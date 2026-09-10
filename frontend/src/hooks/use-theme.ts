import { useCallback, useEffect, useRef, useState } from 'react'

import { GetSettings, SetTheme } from '../../bindings/github.com/Chronicle20/atlas-tray/app'

export type ThemePreference = 'light' | 'dark' | 'system'
export type ResolvedTheme = 'light' | 'dark'

/**
 * The localStorage key holding a mirror of the persisted preference. It is a
 * paint-time cache and never a source of truth (NFR-6): settings.json wins on
 * every disagreement. main.tsx reads it before React mounts; nothing else in
 * the app writes to localStorage at all.
 */
export const THEME_STORAGE_KEY = 'atlas-tray-theme'

const DARK_QUERY = '(prefers-color-scheme: dark)'

function isThemePreference(value: unknown): value is ThemePreference {
  return value === 'light' || value === 'dark' || value === 'system'
}

/** Reads the mirror, coercing anything unrecognized to light (FR-11). */
function readMirror(): ThemePreference {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY)
    return isThemePreference(stored) ? stored : 'light'
  } catch {
    return 'light'
  }
}

function writeMirror(preference: ThemePreference): void {
  try {
    localStorage.setItem(THEME_STORAGE_KEY, preference)
  } catch {
    // The mirror is a cache. Losing it costs one mis-coloured frame on the next
    // launch, which the post-mount reconciliation then corrects.
  }
}

function osPrefersDark(): boolean {
  return window.matchMedia(DARK_QUERY).matches
}

/** Collapses a preference into what is actually rendered (FR-4). */
function resolve(preference: ThemePreference): ResolvedTheme {
  if (preference === 'system') {
    return osPrefersDark() ? 'dark' : 'light'
  }
  return preference
}

/**
 * Applies a resolved theme by toggling the `dark` class on the document root.
 * That class is the only mechanism (FR-6) - index.css's
 * `@custom-variant dark (&:where(.dark, .dark *))` points Tailwind's `dark:`
 * variant at it.
 */
function applyResolved(resolved: ResolvedTheme): void {
  document.documentElement.classList.toggle('dark', resolved === 'dark')
}

/**
 * Owns theme resolution, the OS-scheme subscription, the localStorage mirror,
 * and the post-mount reconciliation against settings.json.
 *
 * This is a hook rather than a context because there is exactly one consumer
 * (ThemeToggle) and the thing that actually restyles the app is a CSS class on
 * <html>, not context propagation. Promote it if a second consumer appears.
 */
export function useTheme() {
  // Seeded from the mirror so the first render agrees with what main.tsx
  // already painted; GetSettings overrides it below.
  const [preference, setPreferenceState] = useState<ThemePreference>(readMirror)
  const [resolved, setResolved] = useState<ResolvedTheme>(() => resolve(readMirror()))

  // Set the first time setPreference runs. Once the user has made an explicit
  // choice, the mount-only reconciliation below must never overwrite it with
  // a settings.json read that was already in flight - the user's selection is
  // always newer than that read (NFR-3, the reconcile fetch is fire-and-forget
  // on mount and has no way to know a selection happened after it started).
  const userSelectedRef = useRef(false)

  // FR-10: settings.json is authoritative. A user who hand-edits it while the
  // app is closed, or who clears the WebView2 data directory, produces exactly
  // the divergence this repairs - the file wins, the class is corrected, and
  // the mirror is rewritten.
  useEffect(() => {
    let cancelled = false

    const reconcile = async () => {
      try {
        const settings = await GetSettings()
        if (cancelled || userSelectedRef.current) {
          // Either unmounted, or the user picked a preference via
          // setPreference while this fetch was in flight - their fresh
          // selection wins over this stale read.
          return
        }

        const stored = settings?.theme
        const authoritative: ThemePreference = isThemePreference(stored) ? stored : 'light'

        setPreferenceState(authoritative)
        const next = resolve(authoritative)
        setResolved(next)
        applyResolved(next)
        writeMirror(authoritative)
      } catch (error) {
        // Nothing to correct to. The mirror-seeded value stands, which is the
        // right answer in every case except a hand-edited file.
        console.error('Failed to read the persisted theme:', error)
      }
    }

    void reconcile()

    return () => {
      cancelled = true
    }
  }, [])

  // FR-5 / OQ-3: subscribed only while the preference is "system". Under Light
  // or Dark the OS scheme is irrelevant to every consumer, so a permanently
  // mounted listener would be a subscription whose every firing is discarded.
  // The dependency-array teardown gives "removed when it is not" for free.
  useEffect(() => {
    if (preference !== 'system') {
      return
    }

    const query = window.matchMedia(DARK_QUERY)
    const onChange = (event: MediaQueryListEvent) => {
      const next: ResolvedTheme = event.matches ? 'dark' : 'light'
      setResolved(next)
      applyResolved(next)
    }

    // addEventListener, not the deprecated addListener - WebView2 is current
    // Chromium.
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [preference])

  const setPreference = useCallback(async (next: ThemePreference) => {
    // Mark the user's choice as authoritative before anything else, so an
    // in-flight mount reconciliation that resolves after this point discards
    // its stale read instead of clobbering this selection.
    userSelectedRef.current = true

    // Apply and mirror synchronously, before the awaited round-trip, so the
    // repaint never waits on disk (NFR-3).
    const nextResolved = resolve(next)
    setPreferenceState(next)
    setResolved(nextResolved)
    applyResolved(nextResolved)
    writeMirror(next)

    // Rethrow so the caller can toast. The visual theme is deliberately not
    // reverted (FR-20): the session honours the choice, and the toast says it
    // will not survive a restart.
    await SetTheme(next)
  }, [])

  return { preference, resolved, setPreference }
}
