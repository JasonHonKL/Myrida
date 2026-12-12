import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import { TerminalProvider } from './store'
import './styles.css'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <TerminalProvider>
      <App />
    </TerminalProvider>
  </StrictMode>,
)
