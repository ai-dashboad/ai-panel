import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import { initObservability } from './observability'
// Fonts are bundled (no Google Fonts): the console must render the same on an intranet without internet access.
import '@fontsource/figtree/latin-400.css'
import '@fontsource/figtree/latin-500.css'
import '@fontsource/figtree/latin-600.css'
import '@fontsource/figtree/latin-700.css'
import '@fontsource/sora/latin-400.css'
import '@fontsource/sora/latin-500.css'
import '@fontsource/sora/latin-600.css'
import '@fontsource/sora/latin-700.css'
import '@fontsource/jetbrains-mono/latin-400.css'
import '@fontsource/jetbrains-mono/latin-500.css'
import './theme/tokens.css'
import './index.css'

initObservability()

// Static directory links live in index.html for non-JS crawlers of "/".
// Drop that node before React paints so the public footer is the only copy.
document.getElementById('featured-crawl')?.remove()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
