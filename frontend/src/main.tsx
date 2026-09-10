import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './index.css'

// Applied before React mounts so a user who chose Dark never sees a light
// frame (FR-9, NFR-2). settings.json is the real source of truth; this
// localStorage mirror exists only because reading it is synchronous and a Wails
// bound method is not. useTheme reconciles the two after mount (FR-10).
//
// This lives here rather than as an inline <script> in index.html so that tsc -
// the project's only frontend verification - can see it.
try {
  const stored = localStorage.getItem('atlas-tray-theme')
  const preference = stored === 'dark' || stored === 'system' ? stored : 'light'
  const dark =
    preference === 'dark' ||
    (preference === 'system' &&
      window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
} catch {
  // A localStorage failure is a cosmetic defect - one mis-coloured frame, which
  // FR-10's reconciliation corrects milliseconds later - and never a reason not
  // to render (FR-11). This swallow is deliberate and narrow: nothing here
  // writes, and the value it produces is superseded by the authoritative read.
}

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
