import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import { initObservability } from './observability/sentry'
import './index.css'

void initObservability().finally(() => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
})
