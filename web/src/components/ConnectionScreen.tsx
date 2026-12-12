import { useState } from 'react'
import { useTerminal } from '../store'
import { Icon } from './Icons'

export function ConnectionScreen() {
  const { error, checkingConnection, serverBase, connect, retryConnection } = useTerminal()
  const [url, setUrl] = useState(serverBase || 'http://127.0.0.1:7788')

  return (
    <div className="connection-screen">
      <div className="boot-panel">
        <div className="boot-brand">
          <span className="boot-mark">M</span>
          <div>
            <h1>MYRIDA <span>&lt;GO&gt;</span></h1>
            <p>Web Terminal · Portfolio &amp; Quant Workstation</p>
          </div>
        </div>

        <div className="boot-log" aria-live="polite">
          <div><span className="boot-key">$</span> connect --daemon {url}</div>
          <div className={checkingConnection ? 'boot-pending' : 'boot-fail'}>
            <span className="boot-dot" />
            {checkingConnection ? 'handshaking with myrida-server…' : error || 'link down — daemon not reachable'}
          </div>
          <div><span className="boot-key">$</span> hint: the web terminal talks to the same REST API as the TUI</div>
        </div>

        <form
          className="boot-form"
          onSubmit={(event) => {
            event.preventDefault()
            connect(url)
          }}
        >
          <label htmlFor="server-url">Server</label>
          <div className="boot-input-row">
            <input
              id="server-url"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              placeholder="http://127.0.0.1:7788"
              spellCheck={false}
              autoComplete="off"
            />
            <button type="submit" className="button primary">
              {checkingConnection ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="bolt" size={15} />}
              Connect
            </button>
            <button type="button" className="button" onClick={retryConnection}>
              Retry
            </button>
          </div>
        </form>

        <div className="boot-help-grid">
          <div className="boot-help">
            <span className="boot-help-label">START THE DAEMON</span>
            <code>./myrida-server</code>
            <code>go run ./cmd/myrida-server</code>
          </div>
          <div className="boot-help">
            <span className="boot-help-label">WEB DEV MODE</span>
            <code>cd web &amp;&amp; npm install</code>
            <code>npm run dev</code>
          </div>
          <div className="boot-help">
            <span className="boot-help-label">DEFAULT PORT</span>
            <code>127.0.0.1:7788</code>
            <code>sqlite · local-first</code>
          </div>
        </div>

        <div className="boot-foot">
          <span><span className="live-dot down" /> DISCONNECTED</span>
          <span>MYRIDA v0.4 · client/server · no cloud</span>
        </div>
      </div>
    </div>
  )
}
