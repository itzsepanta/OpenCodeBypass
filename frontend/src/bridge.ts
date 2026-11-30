import type { AppSnapshot, GatewaySettings, KeyInfo } from './types'

type NativeApp = {
  GetSnapshot: () => Promise<AppSnapshot>
  AddKey: (secret: string) => Promise<KeyInfo>
  RemoveKey: (id: string) => Promise<void>
  UpdateSettings: (settings: GatewaySettings) => Promise<void>
  StartGateway: () => Promise<void>
  StopGateway: () => Promise<void>
}

declare global {
  interface Window {
    go?: { main?: { App?: NativeApp } }
    runtime?: {
      EventsOn?: (event: string, callback: (snapshot: AppSnapshot) => void) => () => void
    }
  }
}

const app = () => window.go?.main?.App

export const isDesktopRuntime = () => Boolean(app())

export async function getSnapshot() {
  if (!app()) throw new Error('Desktop bridge is unavailable. Open this app with the Wails executable.')
  return app()!.GetSnapshot()
}

export async function addKey(secret: string) {
  if (!app()) throw new Error('Desktop bridge is unavailable.')
  return app()!.AddKey(secret)
}

export async function removeKey(id: string) {
  if (!app()) throw new Error('Desktop bridge is unavailable.')
  return app()!.RemoveKey(id)
}

export async function updateSettings(settings: GatewaySettings) {
  if (!app()) throw new Error('Desktop bridge is unavailable.')
  return app()!.UpdateSettings(settings)
}

export async function startGateway() {
  if (!app()) throw new Error('Desktop bridge is unavailable.')
  return app()!.StartGateway()
}

export async function stopGateway() {
  if (!app()) throw new Error('Desktop bridge is unavailable.')
  return app()!.StopGateway()
}

export function onSnapshot(callback: (snapshot: AppSnapshot) => void) {
  return window.runtime?.EventsOn?.('gateway:snapshot', callback) ?? (() => undefined)
}
