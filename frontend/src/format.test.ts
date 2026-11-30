import { describe, expect, it } from 'vitest'
import { compactNumber, formatLatency, statusTone } from './format'

describe('format helpers', () => {
  it('formats latency without hiding sub-millisecond values', () => {
    expect(formatLatency(0)).toBe('0 ms')
    expect(formatLatency(1234)).toBe('1.23 s')
  })

  it('maps response classes to distinct semantic tones', () => {
    expect(statusTone(204)).toBe('success')
    expect(statusTone(429)).toBe('warning')
    expect(statusTone(502)).toBe('danger')
    expect(statusTone(0)).toBe('neutral')
  })

  it('keeps large dashboard totals compact', () => {
    expect(compactNumber(12500)).toBe('12.5K')
  })
})
