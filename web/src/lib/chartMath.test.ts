import { describe, expect, it } from 'vitest'
import { formatAxisLabel, nearestIndex, niceTicks, niceTimeTicks, windowStats } from './chartMath'

describe('chartMath', () => {
  it('niceTicks keeps percentages on clean 0-100 steps', () => {
    expect(niceTicks('pct', 0, 42, 4)).toEqual({ min: 0, max: 100, ticks: [0, 25, 50, 75, 100] })
    expect(niceTicks('pct', 0, 42, 2)).toEqual({ min: 0, max: 100, ticks: [0, 50, 100] })
  })

  it('niceTicks uses binary-aligned steps for bytes and bps', () => {
    const r = niceTicks('bps', 0, 2_500_000, 4)
    expect(r.min).toBe(0)
    expect(r.max).toBeGreaterThanOrEqual(2_500_000)
    expect(r.ticks[0]).toBe(0)
    expect(r.ticks.length).toBeGreaterThanOrEqual(3)
  })

  it('niceTicks keeps integer steps for counts', () => {
    const r = niceTicks('count', 0, 3, 4)
    for (const t of r.ticks) expect(Number.isInteger(t)).toBe(true)
  })

  it('niceTimeTicks produces ordered ticks inside the visible span', () => {
    const ticks = niceTimeTicks(1000, 1900, 500)
    expect(ticks.length).toBeGreaterThanOrEqual(2)
    for (let i = 0; i < ticks.length; i++) {
      expect(ticks[i]).toBeGreaterThanOrEqual(1000)
      expect(ticks[i]).toBeLessThanOrEqual(1900)
      if (i > 0) expect(ticks[i]).toBeGreaterThan(ticks[i - 1])
    }
  })

  it('nearestIndex finds closest timestamp', () => {
    const ts = [100, 105, 110, 120]
    expect(nearestIndex(ts, 101)).toBe(0)
    expect(nearestIndex(ts, 104)).toBe(1)
    expect(nearestIndex(ts, 116)).toBe(3)
    expect(nearestIndex([], 100)).toBe(-1)
  })

  it('windowStats computes min, avg, peak, and current within range', () => {
    const ts = [10, 20, 30, 40, 50]
    const vals = [10, 20, null, 40, 100]
    const peaks = [12, 25, null, 55, 120]
    const st = windowStats(ts, vals, peaks, 15, 45)
    expect(st.min).toBe(20)
    expect(st.avg).toBe(30)
    expect(st.peak).toBe(55)
    expect(st.current).toBe(40)
  })

  it('formatAxisLabel renders clean zero and preserves negative signs', () => {
    expect(formatAxisLabel('pct', 0)).toBe('0%')
    expect(formatAxisLabel('bps', 0)).toBe('0')
    expect(formatAxisLabel('watts', 0)).toBe('0 W')
    expect(formatAxisLabel('watts', -6.5)).toBe('-6.5 W')
    expect(formatAxisLabel('watts', -10)).toBe('-10.0 W')
    expect(formatAxisLabel('bps', -2048)).toBe('-2.0 KB/s')
  })
})
