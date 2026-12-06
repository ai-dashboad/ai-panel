import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import * as Sentry from '@sentry/react'
import App from './App'
import { initObservability } from './observability/sentry'
import './index.css'

void initObservability().finally(() => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <Sentry.ErrorBoundary fallback={<p style={{ padding: 24 }}>Something went wrong.</p>}>
        <App />
      </Sentry.ErrorBoundary>
    </StrictMode>,
  )
})
