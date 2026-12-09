import { describe, expect, it } from 'vitest'
import { BOX, droop, leafColor, MIN_VIGOR, plantShape, SIZES } from './geometry'

const seeds = Array.from({ length: 40 }, (_, i) => `seed-${i}`)
const vigors = [1, 0.8, 0.6, 0.4, 0.25, MIN_VIGOR]

const coords = (d: string) => {
  const v = d.match(/-?[\d.]+/g)!.map(Number)
  return v.filter((_, i) => i % 2 === 0).map((x, i) => ({ x, y: v[i * 2 + 1] }))
}

describe('plantShape', () => {
  it('is the same plant every time, and differs between topics', () => {
    for (const size of SIZES) {
      expect(plantShape('a', size, 0.7)).toEqual(plantShape('a', size, 0.7))
      expect(new Set(seeds.map((s) => plantShape(s, size, 1).leaves[0].d)).size).toBe(seeds.length)
    }
  })

  it('stays inside its box', () => {
    for (const seed of seeds) for (const size of SIZES) for (const v of vigors) {
      const p = plantShape(seed, size, v)
      for (const d of [...p.stems, ...p.leaves, ...p.fallen].map((x) => x.d)) {
        for (const { x, y } of coords(d)) {
          expect(Number.isFinite(x) && Number.isFinite(y)).toBe(true)
          expect(Math.abs(x)).toBeLessThanOrEqual(BOX.half)
          expect(-y).toBeLessThanOrEqual(BOX.height)
        }
      }
    }
  })

  it('grows with age', () => {
    for (const seed of seeds) {
      const heights = SIZES.map((s) => -plantShape(seed, s, 1).bud.y)
      expect(heights).toEqual([...heights].sort((a, b) => a - b))
    }
  })

  it('droops when neglected but never loses all its leaves', () => {
    for (const seed of seeds) for (const size of SIZES) {
      const fresh = plantShape(seed, size, 1)
      const low = plantShape(seed, size, MIN_VIGOR)
      expect(-low.bud.y).toBeLessThan(-fresh.bud.y)
      expect(fresh.fallen).toHaveLength(0)
      expect(low.leaves.length).toBeGreaterThanOrEqual(fresh.leaves.length / 3)
      expect(low.leaves.length).toBeGreaterThanOrEqual(2)
    }
  })
})

describe('vigor', () => {
  it('pales before it droops', () => {
    expect(droop(1)).toBe(0)
    expect(droop(0.85)).toBe(0)
    expect(droop(MIN_VIGOR)).toBe(1)
    expect(leafColor(0, 0.85, false).l).toBeGreaterThan(leafColor(0, 1, false).l)
  })

  it('never turns brown or red', () => {
    for (const shift of [-24, 0, 24]) for (const v of vigors) {
      const { h } = leafColor(shift, v, false)
      expect(h).toBeGreaterThanOrEqual(55)
      expect(h).toBeLessThanOrEqual(150)
    }
  })
})
