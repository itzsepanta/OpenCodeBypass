import { Events, System } from '@wailsio/runtime'
import * as App from '../bindings/github.com/itzsepanta/OpenCodeBypass/app'
import { GatewaySnapshot } from '../bindings/events'
import type { Snapshot } from '../bindings/github.com/itzsepanta/OpenCodeBypass/internal/desktop/models'
import type { KeyInfo as NativeKeyInfo } from '../bindings/github.com/itzsepanta/OpenCodeBypass/internal/keys/models'
import type { AppSnapshot, GatewaySettings, KeyInfo } from './types'

export const isDesktopRuntime = () => System.IsDesktop()

function requireDesktop() {
  if (!isDesktopRuntime()) throw new Error('Desktop bridge is unavailable. Open this app with the Wails executable.')
}

function normalizeKey(key: NativeKeyInfo): KeyInfo {
  return { ...key, Status: key.Status === 'active' ? 'active' : 'invalid' }
}

function normalizeSnapshot(snapshot: Snapshot): AppSnapshot {
  return {
    ...snapshot,
    keys: (snapshot.keys ?? []).map(normalizeKey),
    logs: snapshot.logs ?? [],
    metrics: { ...snapshot.metrics, recent: snapshot.metrics.recent ?? [] },
  }
}

export async function getSnapshot() {
  requireDesktop()
  return normalizeSnapshot(await App.GetSnapshot())
}

export async function addKey(secret: string) {
  requireDesktop()
  return normalizeKey(await App.AddKey(secret))
}

export async function removeKey(id: string) {
  requireDesktop()
  return App.RemoveKey(id)
}

export async function updateSettings(settings: GatewaySettings) {
  requireDesktop()
  return App.UpdateSettings(settings)
}

export async function startGateway() {
  requireDesktop()
  return App.StartGateway()
}

export async function stopGateway() {
  requireDesktop()
  return App.StopGateway()
}

export function onSnapshot(callback: (snapshot: AppSnapshot) => void) {
  if (!isDesktopRuntime()) return () => undefined
  return Events.On(GatewaySnapshot, (event) => callback(normalizeSnapshot(event.data)))
}
