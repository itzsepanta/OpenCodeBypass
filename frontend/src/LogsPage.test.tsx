// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { LogsPage } from './App'
import type { LogEntry } from './types'

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true })

const logs: LogEntry[] = [
  { id: '', at: '2026-11-30T12:00:02Z', level: 'ERROR', message: 'Could not start gateway' },
  { id: 'request-one', at: '2026-11-30T12:00:01Z', level: 'INFO', message: 'request completed', method: 'GET', path: '/v1/models', status: 200 },
  { id: '', at: '2026-11-30T12:00:00Z', level: 'INFO', message: 'gateway stopped' },
]

describe('LogsPage', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    act(() => root.render(<LogsPage logs={logs} />))
  })

  afterEach(() => {
    act(() => root.unmount())
    container.remove()
  })

  function select(id: string, value: string) {
    const field = container.querySelector<HTMLSelectElement>(`#${id}`)!
    act(() => {
      field.value = value
      field.dispatchEvent(new Event('change', { bubbles: true }))
    })
  }

  it('shows diagnostics alongside requests in newest-first order', () => {
    const rows = Array.from(container.querySelectorAll('tbody tr'))
    expect(rows).toHaveLength(3)
    expect(rows[0].textContent).toContain('Could not start gateway')
    expect(rows[0].textContent).toContain('ERROR')
    expect(rows[1].textContent).toContain('/v1/models')
    expect(rows[2].textContent).toContain('gateway stopped')
  })

  it('retains runtime failures in the error filter and excludes them from successful responses', () => {
    select('status-filter', 'errors')
    expect(container.querySelectorAll('tbody tr')).toHaveLength(1)
    expect(container.querySelector('tbody')?.textContent).toContain('Could not start gateway')

    select('status-filter', 'success')
    expect(container.querySelectorAll('tbody tr')).toHaveLength(1)
    expect(container.querySelector('tbody')?.textContent).toContain('/v1/models')
    expect(container.querySelector('tbody')?.textContent).not.toContain('gateway stopped')

    select('status-filter', 'all')
    select('method-filter', 'get')
    expect(container.querySelectorAll('tbody tr')).toHaveLength(1)
    expect(container.querySelector('tbody')?.textContent).toContain('/v1/models')
  })
})
