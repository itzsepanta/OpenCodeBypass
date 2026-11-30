import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import {
  addKey,
  getSnapshot,
  isDesktopRuntime,
  onSnapshot,
  removeKey,
  startGateway,
  stopGateway,
  updateSettings,
} from './bridge'
import { compactNumber, formatLatency, formatTime, statusTone } from './format'
import type { AppSnapshot, GatewaySettings, LogEntry, RequestRecord, ViewName } from './types'

const emptySnapshot: AppSnapshot = {
  settings: { upstreamBaseURL: '', listenAddr: '127.0.0.1:3000', logLevel: 'info', networkRetryAttempts: 2 },
  gateway: { running: false, address: '' },
  health: { reachable: false, latencyMs: 0, message: 'Configure an upstream endpoint' },
  keys: [],
  metrics: { totalRequests: 0, requestsPerSecond: 0, recent: [] },
  logs: [],
}

const sections: { id: ViewName; title: string; hint: string; icon: IconName }[] = [
  { id: 'overview', title: 'Overview', hint: 'Live system status', icon: 'grid' },
  { id: 'keys', title: 'Key manager', hint: 'In-memory credentials', icon: 'key' },
  { id: 'settings', title: 'Settings', hint: 'Gateway configuration', icon: 'sliders' },
  { id: 'logs', title: 'Live logs', hint: 'Request activity', icon: 'activity' },
]

export default function App() {
  const [view, setView] = useState<ViewName>('overview')
  const [snapshot, setSnapshot] = useState(emptySnapshot)
  const [notice, setNotice] = useState<{ kind: 'error' | 'success'; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const desktop = isDesktopRuntime()

  useEffect(() => {
    let mounted = true
    const unsubscribe = onSnapshot((next) => mounted && setSnapshot(next))
    getSnapshot().then((next) => mounted && setSnapshot(next)).catch((error: unknown) => {
      if (mounted && desktop) setNotice({ kind: 'error', text: messageOf(error) })
    })
    return () => {
      mounted = false
      unsubscribe()
    }
  }, [desktop])

  async function perform(action: () => Promise<unknown>, success?: string) {
    setBusy(true)
    setNotice(null)
    try {
      await action()
      if (success) setNotice({ kind: 'success', text: success })
      const next = await getSnapshot()
      setSnapshot(next)
    } catch (error) {
      setNotice({ kind: 'error', text: messageOf(error) })
    } finally {
      setBusy(false)
    }
  }

  const title = sections.find((section) => section.id === view)?.title ?? 'Overview'

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand-lockup">
          <div className="brand-mark" aria-hidden="true"><span /></div>
          <div><div className="brand-name">OpenCode <span>Hub</span></div><div className="brand-caption">LOCAL GATEWAY</div></div>
        </div>

        <div className="nav-label">WORKSPACE</div>
        <nav className="primary-nav" aria-label="Main navigation">
          {sections.map((section) => (
            <button
              className={`nav-item ${view === section.id ? 'active' : ''}`}
              key={section.id}
              onClick={() => { setView(section.id); setNotice(null) }}
              aria-current={view === section.id ? 'page' : undefined}
            >
              <Icon name={section.icon} />
              <span className="nav-copy"><span>{section.title}</span><small>{section.hint}</small></span>
              {view === section.id && <span className="nav-active-bar" />}
            </button>
          ))}
        </nav>

        <div className="sidebar-spacer" />
        <div className="sidebar-runtime">
          <div className="runtime-top"><span className={`status-dot ${snapshot.gateway.running ? 'is-live' : ''}`} /><span>{snapshot.gateway.running ? 'Gateway online' : 'Gateway stopped'}</span></div>
          <div className="runtime-address">{snapshot.gateway.address || snapshot.settings.listenAddr}</div>
          <div className="runtime-rule" />
          <div className="runtime-bottom"><span>LOCAL ONLY</span><span className="mono">v0.2.0</span></div>
        </div>
        <div className="sidebar-footer"><span className="secure-mark"><Icon name="shield" /></span><span>Credentials stay in memory</span></div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="breadcrumbs"><span>Workspace</span><span className="crumb-divider">/</span><strong>{title}</strong></div>
          <div className="topbar-right">
            <div className="topbar-health"><span className={`status-dot ${snapshot.health.reachable ? 'is-live' : ''}`} /><span>{snapshot.health.reachable ? 'Upstream reachable' : 'Upstream not reachable'}</span></div>
            <div className="topbar-separator" />
            <span className="topbar-mode"><span className="lock-glyph"><Icon name="lock" /></span> PRIVATE INSTANCE</span>
          </div>
        </header>

        <div className="page-scroll">
          <div className="page-heading">
            <div>
              <div className="eyebrow">OPENCODE HUB <span>·</span> OPERATIONS</div>
              <h1>{view === 'overview' ? 'Gateway overview' : title}</h1>
              <p>{pageDescription(view)}</p>
            </div>
            <div className="heading-actions">
              {view !== 'settings' && <button className="button button-quiet" onClick={() => setView('settings')}><Icon name="sliders" /> Configure</button>}
              {snapshot.gateway.running ? (
                <button className="button button-stop" disabled={busy || !desktop} onClick={() => perform(stopGateway, 'Gateway stopped')}><Icon name="stop" /> Stop gateway</button>
              ) : (
                <button className="button button-primary" disabled={busy || !desktop} onClick={() => perform(startGateway, 'Gateway started')}><Icon name="play" /> Start gateway</button>
              )}
            </div>
          </div>

          {!desktop && <div className="notice notice-warning" role="status"><Icon name="info" /><span>Preview mode — open the desktop app to connect to the local gateway.</span></div>}
          {notice && <div className={`notice notice-${notice.kind}`} role={notice.kind === 'error' ? 'alert' : 'status'}><Icon name={notice.kind === 'error' ? 'alert' : 'check'} /><span>{notice.text}</span><button aria-label="Dismiss message" onClick={() => setNotice(null)}><Icon name="close" /></button></div>}

          {view === 'overview' && <Overview snapshot={snapshot} onNavigate={setView} />}
          {view === 'keys' && <KeyManager snapshot={snapshot} busy={busy} perform={perform} />}
          {view === 'settings' && <SettingsPage settings={snapshot.settings} busy={busy} perform={perform} />}
          {view === 'logs' && <LogsPage logs={snapshot.logs} />}
          <footer className="page-footer"><span>OpenCode Hub</span><span>All credentials and settings are session-only.</span></footer>
        </div>
      </main>
    </div>
  )
}

function Overview({ snapshot, onNavigate }: { snapshot: AppSnapshot; onNavigate: (view: ViewName) => void }) {
  const activeKeys = snapshot.keys.filter((key) => key.Status === 'active').length
  return (
    <div className="overview-content">
      <section className="metric-grid" aria-label="Gateway metrics">
        <MetricCard label="TOTAL REQUESTS" value={compactNumber(snapshot.metrics.totalRequests)} change="Since this session started" icon="arrows" tone="green" />
        <MetricCard label="REQUEST RATE" value={`${snapshot.metrics.requestsPerSecond.toFixed(2)}`} unit="req / sec" change="Rolling 60-second average" icon="pulse" tone="blue" />
        <MetricCard label="ACTIVE KEYS" value={`${activeKeys}`} unit={`/ ${snapshot.keys.length}`} change={snapshot.keys.length ? 'Available for round-robin' : 'Add a key to get started'} icon="key" tone="violet" />
        <MetricCard label="UPSTREAM LATENCY" value={snapshot.health.reachable ? formatLatency(snapshot.health.latencyMs) : '—'} change={snapshot.health.message || 'TCP reachability check'} icon="globe" tone={snapshot.health.reachable ? 'green' : 'amber'} />
      </section>

      <div className="content-grid overview-grid">
        <section className="panel chart-panel">
          <div className="panel-heading">
            <div><h2>Response time</h2><p>Recent upstream request latency</p></div>
            <span className="panel-tag"><span className="legend-dot" /> LAST {Math.min(snapshot.metrics.recent.length, 30)} REQUESTS</span>
          </div>
          <LatencyChart requests={snapshot.metrics.recent.slice(0, 30).reverse()} />
          <div className="chart-axis"><span>Older</span><span>Each point represents a completed request</span><span>Latest</span></div>
        </section>
        <section className="panel gateway-panel">
          <div className="panel-heading"><div><h2>Gateway status</h2><p>Local listener and upstream health</p></div><Icon name="more" className="muted-icon" /></div>
          <div className="gateway-state-block">
            <div className={`gateway-orb ${snapshot.gateway.running ? 'orb-live' : ''}`}><Icon name={snapshot.gateway.running ? 'activity' : 'pause'} /></div>
            <div><div className="gateway-state-label">{snapshot.gateway.running ? 'Running' : 'Stopped'}</div><div className="gateway-state-note">{snapshot.gateway.error || (snapshot.gateway.running ? 'Accepting localhost traffic' : 'Start the gateway when ready')}</div></div>
          </div>
          <div className="detail-row"><span>LISTEN ADDRESS</span><code>{snapshot.gateway.address || snapshot.settings.listenAddr || 'Not configured'}</code></div>
          <div className="detail-row"><span>UPSTREAM</span><code className="truncate">{snapshot.settings.upstreamBaseURL || 'Not configured'}</code></div>
          <div className="detail-row"><span>TCP PROBE</span><span className={`inline-status ${snapshot.health.reachable ? 'text-green' : 'text-muted'}`}><span className={`status-dot ${snapshot.health.reachable ? 'is-live' : ''}`} />{snapshot.health.reachable ? `${formatLatency(snapshot.health.latencyMs)} · reachable` : 'Waiting for connection'}</span></div>
          {!snapshot.settings.upstreamBaseURL && <button className="text-link setup-link" onClick={() => onNavigate('settings')}>Set up your upstream <Icon name="arrow" /></button>}
        </section>
      </div>

      <section className="panel requests-panel">
        <div className="panel-heading"><div><h2>Recent requests</h2><p>Sanitized traffic metadata · query strings and payloads are never shown</p></div><button className="text-link" onClick={() => onNavigate('logs')}>View live logs <Icon name="arrow" /></button></div>
        <RequestTable requests={snapshot.metrics.recent.slice(0, 6)} compact />
      </section>
    </div>
  )
}

function MetricCard({ label, value, unit, change, icon, tone }: { label: string; value: string; unit?: string; change: string; icon: IconName; tone: string }) {
  return <article className="metric-card"><div className="metric-card-top"><span>{label}</span><span className={`metric-icon tone-${tone}`}><Icon name={icon} /></span></div><div className="metric-value">{value}<small>{unit}</small></div><div className="metric-foot"><span className="foot-indicator" />{change}</div></article>
}

function KeyManager({ snapshot, busy, perform }: { snapshot: AppSnapshot; busy: boolean; perform: (action: () => Promise<unknown>, success?: string) => Promise<void> }) {
  const [secret, setSecret] = useState('')
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!secret) return
    const value = secret
    await perform(() => addKey(value), 'API key added to memory')
    setSecret('')
  }
  return (
    <div className="settings-layout">
      <section className="panel key-add-panel">
        <div className="panel-heading"><div><h2>Add upstream key</h2><p>Keys are used for round-robin selection and remain in memory only.</p></div><span className="panel-icon"><Icon name="key" /></span></div>
        <form className="key-add-form" onSubmit={submit}>
          <label htmlFor="api-key">API key</label>
          <div className="field-with-action"><input id="api-key" type="password" autoComplete="new-password" value={secret} onChange={(event) => setSecret(event.target.value)} placeholder="Paste an upstream API key" spellCheck={false} /><button className="button button-primary" disabled={busy || !secret.trim()} type="submit"><Icon name="plus" /> Add key</button></div>
          <div className="field-hint"><Icon name="shield" /> The key is sent directly to the local Go process and never returned to the UI.</div>
        </form>
      </section>

      <section className="panel key-list-panel">
        <div className="panel-heading"><div><h2>Stored keys <span className="count-pill">{snapshot.keys.length}</span></h2><p>Only masked suffixes and generated IDs are displayed.</p></div><span className="panel-tag">MEMORY ONLY</span></div>
        {snapshot.keys.length === 0 ? <EmptyState icon="key" title="No keys added yet" description="Add an upstream key to enable requests through the gateway." /> : (
          <div className="key-list">{snapshot.keys.map((key, index) => <div className="key-row" key={key.ID}>
            <div className="key-index">{String(index + 1).padStart(2, '0')}</div>
            <div className="key-identity"><div className="key-masked">{key.Masked}</div><div className="key-id mono">ID · {key.ID.slice(0, 12)}…</div></div>
            <span className={`key-status ${key.Status === 'active' ? 'key-active' : 'key-invalid'}`}><span className="status-dot" />{key.Status}</span>
            <button className="icon-button danger-on-hover" aria-label={`Remove key ${key.Masked}`} disabled={busy} onClick={() => {
              if (window.confirm(`Remove key ${key.Masked}? This cannot be undone.`)) void perform(() => removeKey(key.ID), 'API key removed')
            }}><Icon name="trash" /></button>
          </div>)}</div>
        )}
      </section>
      <div className="security-callout"><Icon name="lock" /><div><strong>Credential safety</strong><p>Keys are held only in process memory. They are not persisted to disk, included in logs, or exposed through desktop bindings.</p></div></div>
    </div>
  )
}

export function SettingsPage({ settings, busy, perform }: { settings: GatewaySettings; busy: boolean; perform: (action: () => Promise<unknown>, success?: string) => Promise<void> }) {
  const [draft, setDraft] = useState(settings)
  const previousSettings = useRef(settings)
  const dirty = draft.upstreamBaseURL !== settings.upstreamBaseURL || draft.listenAddr !== settings.listenAddr || draft.logLevel !== settings.logLevel || draft.networkRetryAttempts !== settings.networkRetryAttempts
  useEffect(() => {
    const previous = previousSettings.current
    previousSettings.current = settings
    setDraft((current) => ({
      upstreamBaseURL: current.upstreamBaseURL === previous.upstreamBaseURL ? settings.upstreamBaseURL : current.upstreamBaseURL,
      listenAddr: current.listenAddr === previous.listenAddr ? settings.listenAddr : current.listenAddr,
      logLevel: current.logLevel === previous.logLevel ? settings.logLevel : current.logLevel,
      networkRetryAttempts: current.networkRetryAttempts === previous.networkRetryAttempts ? settings.networkRetryAttempts : current.networkRetryAttempts,
    }))
  }, [settings])
  function change<K extends keyof GatewaySettings>(field: K, value: GatewaySettings[K]) {
    setDraft((current) => ({ ...current, [field]: value }))
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void perform(() => updateSettings(draft), 'Settings applied in memory')
  }
  return (
    <form className="settings-layout" onSubmit={submit}>
      <section className="panel settings-panel">
        <div className="panel-heading"><div><h2>Gateway configuration</h2><p>Settings are validated before being applied and are never written to disk.</p></div><span className="panel-icon"><Icon name="sliders" /></span></div>
        <div className="form-grid">
          <div className="form-field full-width"><label htmlFor="upstream-url">Upstream base URL <span className="required-mark">*</span></label><input id="upstream-url" type="url" required value={draft.upstreamBaseURL} onChange={(event) => change('upstreamBaseURL', event.target.value)} placeholder="https://api.example.com/v1" autoComplete="url" /><small>Absolute HTTP or HTTPS URL. Do not include credentials or query parameters.</small></div>
          <div className="form-field"><label htmlFor="listen-address">Local listen address <span className="required-mark">*</span></label><input id="listen-address" required value={draft.listenAddr} onChange={(event) => change('listenAddr', event.target.value)} placeholder="127.0.0.1:3000" spellCheck={false} /><small>Must use an explicit loopback IP and a port from 1 to 65535.</small></div>
          <div className="form-field"><label htmlFor="log-level">Log level</label><select id="log-level" value={draft.logLevel} onChange={(event) => change('logLevel', event.target.value)}><option value="debug">Debug</option><option value="info">Info</option><option value="warn">Warning</option><option value="error">Error</option></select><small>Controls diagnostic entries in the live log.</small></div>
          <div className="form-field"><label htmlFor="retry-attempts">Network attempts</label><select id="retry-attempts" value={draft.networkRetryAttempts} onChange={(event) => change('networkRetryAttempts', Number(event.target.value))}><option value={1}>1 attempt</option><option value={2}>2 attempts</option><option value={3}>3 attempts</option></select><small>Retries are limited to safe connection failures.</small></div>
        </div>
        <div className="settings-actions"><span className="save-note"><Icon name="info" /> Changes take effect immediately when the gateway is running.</span><button className="button button-primary" type="submit" disabled={busy || !dirty}><Icon name="check" /> Apply settings</button></div>
      </section>
      <section className="panel safety-panel"><div className="safety-icon"><Icon name="shield" /></div><div><h3>Local by design</h3><p>The gateway binds to loopback only. Health checks make a timed TCP connection and do not send authenticated API requests.</p></div><div className="safety-badge">LOOPBACK ENFORCED</div></section>
    </form>
  )
}

export function LogsPage({ logs }: { logs: LogEntry[] }) {
  const [method, setMethod] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const filtered = useMemo(() => logs.filter((entry) => {
    const matchesMethod = method === 'all' || entry.method?.toLowerCase() === method
    const isError = entry.level.toLowerCase() === 'error' || (entry.status ?? 0) >= 400
    const isSuccess = (entry.status ?? 0) >= 200 && (entry.status ?? 0) < 400
    const matchesStatus = statusFilter === 'all' || (statusFilter === 'errors' ? isError : isSuccess)
    return matchesMethod && matchesStatus
  }), [logs, method, statusFilter])
  return (
    <section className="panel logs-panel">
      <div className="panel-heading logs-heading"><div><h2>Activity stream <span className="live-pill"><span className="status-dot is-live" /> LIVE</span></h2><p>Newest first · bounded in-memory history · query strings and payloads omitted</p></div><div className="log-count mono">{filtered.length} <span>/ {logs.length} entries</span></div></div>
      <div className="filter-bar"><div className="filter-control"><Icon name="filter" /><label htmlFor="method-filter">METHOD</label><select id="method-filter" value={method} onChange={(event) => setMethod(event.target.value)}><option value="all">All methods</option><option value="get">GET</option><option value="post">POST</option><option value="put">PUT</option><option value="delete">DELETE</option><option value="patch">PATCH</option></select></div><div className="filter-control"><label htmlFor="status-filter">STATUS</label><select id="status-filter" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}><option value="all">All events</option><option value="success">Successful</option><option value="errors">Errors and limits</option></select></div><span className="filter-retention"><Icon name="clock" /> Retains latest 500 events</span></div>
      {filtered.length === 0 ? <EmptyState icon="activity" title={logs.length ? 'No matching events' : 'Waiting for activity'} description={logs.length ? 'Try changing the method or status filters.' : 'Gateway events and request activity will appear here.'} /> : <RequestTable requests={filtered} />}
    </section>
  )
}

function RequestTable({ requests, compact = false }: { requests: (RequestRecord | LogEntry)[]; compact?: boolean }) {
  if (requests.length === 0) return <EmptyState icon="activity" title="No requests yet" description="Request activity will appear here when the gateway receives traffic." />
  return <div className={`table-wrap ${compact ? 'compact-table' : ''}`}><table><thead><tr><th>TIME</th><th>{compact ? 'METHOD' : 'METHOD / LEVEL'}</th><th>{compact ? 'PATH' : 'PATH / MESSAGE'}</th><th>STATUS</th><th>LATENCY</th><th>KEY ID</th></tr></thead><tbody>{requests.map((request, index) => 'message' in request && (!request.method || !request.path) ? <tr key={`${request.id}-${index}`}>
    <td className="mono time-cell">{formatTime(request.at)}</td><td><span className={`event-level event-${request.level.toLowerCase()}`}>{request.level.toUpperCase()}</span></td><td className="log-message" colSpan={4}>{request.message}</td>
  </tr> : <tr key={`${request.id}-${index}`}>
    <td className="mono time-cell">{formatTime(request.at)}</td><td><span className={`method-pill method-${request.method?.toLowerCase()}`}>{request.method}</span></td><td><code className="path-cell">{request.path}</code></td><td><span className={`response-code tone-${statusTone(request.status ?? 0)}`}>{request.status || '—'}</span></td><td className="mono latency-cell">{formatLatency(request.durationMs ?? 0)}</td><td className="mono key-id-cell">{request.keyId ? `${request.keyId.slice(0, 8)}…` : '—'}</td>
  </tr>)}</tbody></table></div>
}

function LatencyChart({ requests }: { requests: RequestRecord[] }) {
  const width = 640
  const height = 190
  const plotTop = 14
  const plotBottom = 164
  const max = Math.max(100, ...requests.map((request) => request.durationMs))
  const points = requests.map((request, index) => {
    const x = requests.length <= 1 ? width / 2 : (index / (requests.length - 1)) * width
    const y = plotBottom - (Math.min(request.durationMs, max) / max) * (plotBottom - plotTop)
    return `${x},${y}`
  })
  return <div className="chart-wrap"><svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`Response latency chart with ${requests.length} requests`} preserveAspectRatio="none">
    {[0, 1, 2, 3].map((line) => <g key={line}><line x1="0" x2={width} y1={plotTop + line * 50} y2={plotTop + line * 50} className="chart-gridline" /><text x="0" y={plotTop + line * 50 - 5} className="chart-label">{Math.round(max * (1 - line / 3))}ms</text></g>)}
    {points.length > 1 && <><polyline points={`0,${plotBottom} ${points.join(' ')} ${width},${plotBottom}`} className="chart-area" /><polyline points={points.join(' ')} className="chart-line" /></>}
    {points.length === 1 && <circle cx={width / 2} cy={plotBottom - (Math.min(requests[0].durationMs, max) / max) * (plotBottom - plotTop)} r="4" className="chart-point" />}
    {points.length === 0 && <text x={width / 2} y={height / 2} textAnchor="middle" className="chart-empty">No request data yet</text>}
  </svg></div>
}

function EmptyState({ icon, title, description }: { icon: IconName; title: string; description: string }) {
  return <div className="empty-state"><div className="empty-icon"><Icon name={icon} /></div><strong>{title}</strong><p>{description}</p></div>
}

type IconName = 'grid' | 'key' | 'sliders' | 'activity' | 'shield' | 'lock' | 'more' | 'arrows' | 'pulse' | 'globe' | 'stop' | 'play' | 'info' | 'alert' | 'check' | 'close' | 'arrow' | 'plus' | 'trash' | 'pause' | 'filter' | 'clock'

const iconPaths: Record<IconName, ReactNode> = {
  grid: <><rect x="3" y="3" width="7" height="7" rx="1.5" /><rect x="14" y="3" width="7" height="7" rx="1.5" /><rect x="3" y="14" width="7" height="7" rx="1.5" /><rect x="14" y="14" width="7" height="7" rx="1.5" /></>,
  key: <><circle cx="8" cy="15" r="5" /><path d="m11.5 11.5 8-8 2 2-2 2 2 2-2 2-2-2-2 2" /><path d="M8 15h.01" /></>,
  sliders: <><path d="M4 21v-7m0-4V3m8 18v-9m0-4V3m8 18v-5m0-4V3" /><path d="M2 14h4m4-6h4m4 6h4" /></>,
  activity: <><path d="M3 12h4l3-8 4 16 3-8h4" /></>,
  shield: <><path d="M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Z" /><path d="m9 12 2 2 4-4" /></>,
  lock: <><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 1 1 8 0v3m-4 5v2" /></>,
  more: <><circle cx="5" cy="12" r="1" /><circle cx="12" cy="12" r="1" /><circle cx="19" cy="12" r="1" /></>,
  arrows: <><path d="M7 7h11l-3-3m3 3-3 3M17 17H6l3 3m-3-3 3-3" /></>,
  pulse: <><path d="M2 12h4l3-8 5 16 3-8h5" /></>,
  globe: <><circle cx="12" cy="12" r="10" /><path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10Z" /></>,
  stop: <><rect x="5" y="5" width="14" height="14" rx="2" /></>,
  play: <><path d="m8 5 12 7-12 7z" /></>,
  info: <><circle cx="12" cy="12" r="10" /><path d="M12 16v-4m0-4h.01" /></>,
  alert: <><path d="m10.3 3.9-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3.1l-8-14a2 2 0 0 0-3.4 0Z" /><path d="M12 9v4m0 4h.01" /></>,
  check: <><path d="m5 12 4 4L19 6" /></>,
  close: <><path d="m18 6-12 12M6 6l12 12" /></>,
  arrow: <><path d="M5 12h14m-7-7 7 7-7 7" /></>,
  plus: <><path d="M12 5v14m-7-7h14" /></>,
  trash: <><path d="M3 6h18m-2 0-.9 14H5.9L5 6m4 0V4h6v2m-5 4v6m4-6v6" /></>,
  pause: <><path d="M8 5v14m8-14v14" /></>,
  filter: <><path d="M4 6h16M7 12h10m-7 6h4" /></>,
  clock: <><circle cx="12" cy="12" r="10" /><path d="M12 6v6l4 2" /></>,
}

function Icon({ name, className = '' }: { name: IconName; className?: string }) {
  return <svg className={`icon ${className}`} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{iconPaths[name]}</svg>
}

function messageOf(error: unknown) {
  return error instanceof Error ? error.message : 'The operation could not be completed.'
}

function pageDescription(view: ViewName) {
  switch (view) {
    case 'overview': return 'Monitor your local gateway, upstream connectivity, and request activity.'
    case 'keys': return 'Manage the in-memory credentials used by the gateway.'
    case 'settings': return 'Configure the local listener and upstream connection.'
    case 'logs': return 'Inspect sanitized request metadata as traffic moves through the gateway.'
  }
}
