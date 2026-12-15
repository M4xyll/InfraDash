import './styles/index.css'
import './i18n'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from './app/App'
import { initTheme } from './lib/theme/themeStore'

initTheme()

const container = document.getElementById('root')
if (!container) throw new Error('InfraDash: #root element missing from index.html')

createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
