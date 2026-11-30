export type ViewName = 'overview' | 'keys' | 'settings' | 'logs'

export interface GatewaySettings {
  upstreamBaseURL: string
  listenAddr: string
  logLevel: string
  networkRetryAttempts: number
}

export interface GatewayState {
  running: boolean
  address: string
  error?: string
}

export interface HealthState {
  reachable: boolean
  latencyMs: number
  checkedAt?: string
  message?: string
}

export interface KeyInfo {
  ID: string
  Masked: string
  Status: 'active' | 'invalid'
}

export interface RequestRecord {
  id: string
  method: string
  path: string
  keyId: string
  status: number
  durationMs: number
  retryAttempts: number
  at: string
}

export interface MetricsSnapshot {
  totalRequests: number
  requestsPerSecond: number
  recent: RequestRecord[]
}

export interface LogEntry {
  id: string
  at: string
  level: string
  message: string
  requestId?: string
  method?: string
  path?: string
  keyId?: string
  status?: number
  durationMs?: number
  retryAttempts?: number
}

export interface AppSnapshot {
  settings: GatewaySettings
  gateway: GatewayState
  health: HealthState
  keys: KeyInfo[]
  metrics: MetricsSnapshot
  logs: LogEntry[]
}
