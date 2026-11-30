// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { SettingsPage } from './App'
import type { GatewaySettings } from './types'

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true })

const initialSettings: GatewaySettings = {
  upstreamBaseURL: 'https://api.example.test/v1',
  listenAddr: '127.0.0.1:3000',
  logLevel: 'info',
  networkRetryAttempts: 2,
}

describe('SettingsPage', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
  })

  afterEach(() => {
    act(() => root.unmount())
    container.remove()
  })

  it('keeps an edited field while live snapshots update untouched settings', () => {
    act(() => root.render(<SettingsPage settings={initialSettings} busy={false} perform={async () => undefined} />))
    const input = container.querySelector<HTMLInputElement>('#upstream-url')!
    const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!

    act(() => {
      setValue.call(input, 'https://new.example.test/v1')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    expect(input.value).toBe('https://new.example.test/v1')

    act(() => root.render(<SettingsPage settings={{ ...initialSettings }} busy={false} perform={async () => undefined} />))

    expect(container.querySelector<HTMLInputElement>('#upstream-url')!.value).toBe('https://new.example.test/v1')

    const next = { ...initialSettings, listenAddr: '127.0.0.1:4321', logLevel: 'debug', networkRetryAttempts: 3 }
    act(() => root.render(<SettingsPage settings={next} busy={false} perform={async () => undefined} />))

    expect(container.querySelector<HTMLInputElement>('#upstream-url')!.value).toBe('https://new.example.test/v1')
    expect(container.querySelector<HTMLInputElement>('#listen-address')!.value).toBe(next.listenAddr)
    expect(container.querySelector<HTMLSelectElement>('#log-level')!.value).toBe('debug')
    expect(container.querySelector<HTMLSelectElement>('#retry-attempts')!.value).toBe('3')
    expect(container.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false)
  })

  it('updates untouched fields when settings arrive after the form opens', () => {
    act(() => root.render(<SettingsPage settings={initialSettings} busy={false} perform={async () => undefined} />))
    const next = { ...initialSettings, upstreamBaseURL: 'https://loaded.example.test/v1', listenAddr: '127.0.0.1:4321' }

    act(() => root.render(<SettingsPage settings={next} busy={false} perform={async () => undefined} />))

    expect(container.querySelector<HTMLInputElement>('#upstream-url')!.value).toBe(next.upstreamBaseURL)
    expect(container.querySelector<HTMLInputElement>('#listen-address')!.value).toBe(next.listenAddr)
    expect(container.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true)
  })
})
