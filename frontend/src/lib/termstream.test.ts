import { describe, expect, it } from 'vitest'
import { fromBase64, InputQueue, newPart, toBase64 } from './termstream'

const bytes = (s: string) => new TextEncoder().encode(s)
const text = (b: Uint8Array | null) => (b === null ? null : new TextDecoder().decode(b))

describe('base64', () => {
  it('round-trips bytes, including non-ASCII', () => {
    const b = bytes('héllo \x1b[31m🌱')
    expect(fromBase64(toBase64(b))).toEqual(b)
    expect(fromBase64(null).length).toBe(0)
  })
})

describe('newPart', () => {
  it('keeps new output, drops what the view already has', () => {
    expect(text(newPart(0, 0, bytes('abc')))).toBe('abc')
    expect(text(newPart(3, 0, bytes('abc')))).toBeNull()
    expect(text(newPart(2, 0, bytes('abcd')))).toBe('cd')
    expect(text(newPart(3, 5, bytes('xy')))).toBe('xy') // gap: written anyway
  })
})

describe('InputQueue', () => {
  it('sends in order, batching while a call is in flight', async () => {
    const sent: string[] = []
    let release!: () => void
    const q = new InputQueue(
      (t) =>
        new Promise<void>((r) => {
          sent.push(t)
          release = r
        }),
    )
    q.push('a')
    q.push('b')
    q.push('c')
    expect(sent).toEqual(['a'])
    release()
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toEqual(['a', 'bc'])
    release()
  })

  it('keeps going after a failed send', async () => {
    const sent: string[] = []
    const q = new InputQueue(async (t) => {
      sent.push(t)
      if (t === 'x') throw new Error('ended')
    })
    q.push('x')
    await new Promise((r) => setTimeout(r, 0))
    q.push('y')
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toEqual(['x', 'y'])
  })
})
