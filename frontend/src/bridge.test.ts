// @vitest-environment jsdom
import { Events, setTransport } from '@wailsio/runtime'
import { afterEach, expect, it, vi } from 'vitest'
import { addKey, getSnapshot, isDesktopRuntime, onSnapshot, removeKey, startGateway, stopGateway, updateSettings } from './bridge'
import type { Snapshot } from '../bindings/github.com/itzsepanta/OpenCodeBypass/internal/desktop/models'
import type { AppSnapshot } from './types'

const host = (window as unknown as {
  _wails: { environment?: { OS: string }; dispatchWailsEvent: (event: { name: string; data: Snapshot }) => void }
})._wails
const settings = { upstreamBaseURL: '', listenAddr: '127.0.0.1:3000', logLevel: 'info', networkRetryAttempts: 2 }
const emptySnapshot: Snapshot = {
  settings, gateway: { running: false, address: '' }, health: { reachable: false, latencyMs: 0 },
  keys: null, logs: null, metrics: { totalRequests: 0, requestsPerSecond: 0, recent: null },
}

afterEach(() => {
  delete host.environment
  setTransport(null)
  Events.OffAll()
})

it('keeps browser previews disconnected from the native service', async () => {
  expect(isDesktopRuntime()).toBe(false)
  await expect(getSnapshot()).rejects.toThrow('Desktop bridge is unavailable')
})

it('calls all six generated service bindings through the v3 transport', async () => {
  host.environment = { OS: 'windows' }
  const requests: Array<{ methodID: number; args: unknown[] }> = []
  setTransport({
    async call(_object, _method, _window, args) {
      requests.push(args)
      if (requests.length === 1) return emptySnapshot
      if (requests.length === 2) return { ID: 'opaque-id', Masked: '****key', Status: 'active' }
    },
  })
  expect(isDesktopRuntime()).toBe(true)
  const snapshot = await getSnapshot()
  expect([snapshot.keys, snapshot.logs, snapshot.metrics.recent]).toEqual([[], [], []])
  expect((await addKey('test-key')).Masked).toBe('****key')
  await removeKey('opaque-id')
  await updateSettings(settings)
  await startGateway()
  await stopGateway()
  expect(new Set(requests.map((request) => request.methodID)).size).toBe(6)
  expect(requests.map((request) => request.args)).toEqual([[], ['test-key'], ['opaque-id'], [settings], [], []])
})

it('unwraps the v3 event payload and unsubscribes on cleanup', () => {
  host.environment = { OS: 'windows' }
  const receive = vi.fn<(snapshot: AppSnapshot) => void>()
  const unsubscribe = onSnapshot(receive)
  host.dispatchWailsEvent({ name: 'gateway:snapshot', data: emptySnapshot })
  expect(receive).toHaveBeenCalledOnce()
  expect(receive.mock.calls[0][0].keys).toEqual([])
  unsubscribe()
  host.dispatchWailsEvent({ name: 'gateway:snapshot', data: emptySnapshot })
  expect(receive).toHaveBeenCalledOnce()
})
