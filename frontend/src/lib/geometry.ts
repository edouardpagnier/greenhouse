// Pure geometry of the generated plants (tested with vitest).
//
// The origin is where the stem leaves the soil; y goes down, as in SVG.
// Angles are in radians from straight up, clockwise.
//
// Everything that makes a plant unique is drawn from its seed, in an order
// that does not depend on vigor: a wilting plant stays recognisable.

export type Size = 'sprout' | 'young' | 'plant' | 'shrub' | 'tree'
export const SIZES: Size[] = ['sprout', 'young', 'plant', 'shrub', 'tree']

export const MIN_VIGOR = 0.15

export interface Point { x: number; y: number }
export interface Stem { d: string; width: number; woody: boolean }
export interface Leaf {
  d: string
  /** Central vein. */
  vein: string
  /** Lightness offset, in points, so that leaves stand out from each other. */
  shade: number
}
export interface PlantShape {
  stems: Stem[]
  leaves: Leaf[]
  /** Leaves lying on the soil. */
  fallen: Leaf[]
  /** Where the bud sits, and the direction it points to. */
  bud: Point & { angle: number }
  color: LeafColor
}
export interface LeafColor {
  h: number
  s: number
  l: number
  /** Share of the dark theme's extra light: pale leaves must not glow. */
  lift: number
}

/** Half-width, height above the soil: every plant fits in this box. */
export const BOX = { half: 62, height: 124 }

/** Side of the square that frames each size when drawn as a small icon. */
export const ICON_FRAME: Record<Size, number> = { sprout: 32, young: 50, plant: 70, shrub: 88, tree: 108 }

// ---- Seed -----------------------------------------------------------------

/** Small deterministic generator (FNV-1a hash, then mulberry32). */
export function random(seed: string): () => number {
  let a = 0x811c9dc5
  for (let i = 0; i < seed.length; i++) a = Math.imul(a ^ seed.charCodeAt(i), 0x01000193)
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

// ---- Vigor ----------------------------------------------------------------

const clamp = (x: number) => Math.min(1, Math.max(0, x))
const mix = (a: number, b: number, t: number) => a + (b - a) * t

/** 0 (lively) to 1 (palest): starts as soon as vigor drops. */
export const paleness = (vigor: number) => clamp((1 - vigor) / (1 - MIN_VIGOR))

/** 0 (upright) to 1 (lowest): the plant pales first, then droops. */
export function droop(vigor: number): number {
  const t = clamp((0.8 - vigor) / (0.8 - MIN_VIGOR))
  return t * t * (3 - 2 * t)
}

/** Pale and yellowish when neglected, cool when dormant; never brown or red. */
export function leafColor(hueShift: number, vigor: number, dormant: boolean): LeafColor {
  if (dormant) return { h: 205 + hueShift / 3, s: 22, l: 56, lift: 0 }
  const p = paleness(vigor)
  return { h: mix(116 + hueShift, 68 + hueShift / 3, p), s: mix(34, 26, p), l: mix(41, 62, p), lift: mix(1, -1, p) }
}

// ---- Leaves ---------------------------------------------------------------

// Control points of one side of a leaf of length 1: (along, across). Wide
// leaves are shorter, so that they do not hide each other.
const LEAF_SHAPES = [
  { c1: [0.2, 0.36], c2: [0.72, 0.36], scale: 1 }, // oval
  { c1: [0.28, 0.27], c2: [0.6, 0.16], scale: 1.1 }, // lance
  { c1: [0.05, 0.56], c2: [0.95, 0.52], scale: 0.74 }, // round
  { c1: [-0.12, 0.52], c2: [0.5, 0.5], scale: 0.84 }, // heart
]

const n = (x: number) => String(Math.round(x * 100) / 100)

function makeLeaf(at: Point, angle: number, length: number, shape: number, shade: number): Leaf {
  const { c1, c2 } = LEAF_SHAPES[shape]
  const sin = Math.sin(angle)
  const cos = Math.cos(angle)
  const p = (along: number, across: number) =>
    `${n(at.x + length * (along * sin + across * cos))} ${n(at.y + length * (across * sin - along * cos))}`
  return {
    d: `M${p(0, 0)} C${p(c1[0], c1[1])} ${p(c2[0], c2[1])} ${p(1, 0)} C${p(c2[0], -c2[1])} ${p(c1[0], -c1[1])} ${p(0, 0)} Z`,
    vein: `M${p(0.06, 0)} L${p(0.78, 0)}`,
    shade,
  }
}

// ---- Stems ----------------------------------------------------------------

const STEPS = 12

/** A curve starting at `from` towards `angle`, turning by `bend` in all. */
function grow(from: Point, angle: number, length: number, bend: number) {
  const pts: Point[] = [from]
  const angles = [angle]
  for (let i = 1; i <= STEPS; i++) {
    const a = angle + bend * Math.pow(i / STEPS, 1.4)
    const prev = pts[i - 1]
    pts.push({ x: prev.x + (Math.sin(a) * length) / STEPS, y: prev.y - (Math.cos(a) * length) / STEPS })
    angles.push(a)
  }
  return {
    d: 'M' + pts.map((p) => `${n(p.x)} ${n(p.y)}`).join(' L'),
    at(t: number): Point & { angle: number } {
      const f = clamp(t) * STEPS
      const i = Math.min(STEPS - 1, Math.floor(f))
      return {
        x: mix(pts[i].x, pts[i + 1].x, f - i),
        y: mix(pts[i].y, pts[i + 1].y, f - i),
        angle: mix(angles[i], angles[i + 1], f - i),
      }
    },
  }
}

interface Habit {
  /** Leafy stems: how many, how long, how far they fan out. */
  stems: number
  length: number
  fan: number
  width: number
  /** Leaves along each stem, not counting the one at the tip. */
  leaves: number
  leaf: number
  /** How far down a stem bends when the plant droops. */
  flex: number
  /** Woody trunk carrying the stems. */
  trunk: number
}

const HABITS: Record<Size, Habit> = {
  sprout: { stems: 1, length: 17, fan: 0, width: 2, leaves: 2, leaf: 13, flex: 1.3, trunk: 0 },
  young: { stems: 1, length: 34, fan: 0, width: 2.3, leaves: 4, leaf: 17, flex: 1.5, trunk: 0 },
  plant: { stems: 1, length: 52, fan: 0, width: 2.8, leaves: 9, leaf: 21, flex: 1.5, trunk: 0 },
  shrub: { stems: 5, length: 62, fan: 0.62, width: 2.4, leaves: 7, leaf: 16, flex: 1.1, trunk: 0 },
  tree: { stems: 7, length: 40, fan: 1.15, width: 2.2, leaves: 6, leaf: 14, flex: 1.1, trunk: 56 },
}

// ---- Plant ----------------------------------------------------------------

export function plantShape(seed: string, size: Size, vigor: number, dormant = false): PlantShape {
  const rnd = random(seed)
  const around = (spread: number) => (rnd() * 2 - 1) * spread
  const habit = HABITS[size]

  // Traits of the individual: the same at every size.
  const shape = Math.floor(rnd() * LEAF_SHAPES.length)
  const hueShift = around(24)
  const lean = around(1)
  const side = lean < 0 ? -1 : 1
  const down = droop(vigor)

  const out: PlantShape = {
    stems: [], leaves: [], fallen: [], bud: { x: 0, y: 0, angle: 0 }, color: leafColor(hueShift, vigor, dormant),
  }

  let trunk: ReturnType<typeof grow> | undefined
  if (habit.trunk) {
    trunk = grow({ x: 0, y: 0 }, lean * 0.1, habit.trunk, -lean * 0.2 + side * down * 0.12)
    out.stems.push({ d: trunk.d, width: 6, woody: true })
  }

  let top = Infinity
  for (let s = 0; s < habit.stems; s++) {
    // -1 (left) to 1 (right) across the fan.
    const f = habit.stems > 1 ? (2 * s) / (habit.stems - 1) - 1 : 0
    const middle = 1 - Math.abs(f)
    const angle = f * habit.fan + (habit.stems > 1 ? around(0.1) : lean * 0.08)
    const length = habit.length * (0.82 + 0.18 * middle + around(0.06))
    const outward = Math.abs(f) < 0.1 ? side : Math.sign(f)
    const bend = (habit.stems > 1 ? f * 0.25 : lean * 0.3) + outward * down * habit.flex
    const from = trunk ? trunk.at(0.62 + 0.38 * middle) : { x: f * 4, y: 0 }
    const stem = grow(from, angle, length, bend)
    out.stems.push({ d: stem.d, width: habit.width, woody: false })

    let dropped = 0
    for (let i = 0; i <= habit.leaves; i++) {
      const tip = i === habit.leaves
      // Draw everything first: which leaves fall must not change the others.
      const jitter = around(0.16)
      const scale = 1 + around(0.12)
      const shade = around(5)
      const fragile = rnd()
      const landing = around(1)
      if (tip && size === 'sprout') continue // two seed leaves only

      // Sprouts open a pair at the top; others alternate up the stem.
      const t = size === 'sprout' ? 1 : tip ? 1 : 0.24 + (0.72 * i) / habit.leaves
      const p = stem.at(t)
      const hand = i % 2 ? 1 : -1
      const fresh = p.angle + (tip ? jitter : hand * ((size === 'sprout' ? 1.05 : 0.95) + jitter))
      const hanging = (fresh < 0 ? -1 : 1) * 2.75
      const a = mix(fresh, hanging, down * 0.75)
      const len = habit.leaf * LEAF_SHAPES[shape].scale * scale * (size === 'sprout' ? 1 : 1.08 - 0.35 * t)

      // Some leaves let go at the very end, never more than half of them.
      const falls =
        !tip && size !== 'sprout' && fragile < 0.4 && vigor < 0.2 + fragile * 0.4 && dropped < habit.leaves / 2
      if (!falls) {
        out.leaves.push(makeLeaf(p, a, len, shape, shade))
        continue
      }
      dropped++
      if (out.fallen.length < 3) {
        const x = landing * 15
        out.fallen.push(makeLeaf({ x, y: -1 }, landing < 0 ? -1.45 : 1.45, len * 0.7, shape, shade))
      }
    }

    const end = stem.at(1)
    if (end.y < top) {
      top = end.y
      out.bud = end
    }
  }
  return out
}
