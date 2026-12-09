import { describe, expect, it } from 'vitest'
import { joinDelay, shortcutFrom, shortcutLabel, splitDelay } from './settings'

describe('delays', () => {
  it('use the largest whole unit', () => {
    expect(splitDelay(10)).toEqual({ count: 10, unit: 'minutes' })
    expect(splitDelay(90)).toEqual({ count: 90, unit: 'minutes' })
    expect(splitDelay(120)).toEqual({ count: 2, unit: 'hours' })
    expect(splitDelay(1440)).toEqual({ count: 1, unit: 'days' })
    expect(splitDelay(14 * 1440)).toEqual({ count: 14, unit: 'days' })
  })

  it('round trip', () => {
    for (const m of [1, 59, 60, 61, 720, 1440, 1500, 4320]) {
      const { count, unit } = splitDelay(m)
      expect(joinDelay(count, unit)).toBe(m)
    }
  })
})

describe('shortcuts', () => {
  const press = (p: Partial<KeyboardEvent>) =>
    shortcutFrom({ ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, code: '', keyCode: 0, ...p })

  it('are read from key presses', () => {
    expect(press({ altKey: true, shiftKey: true, code: 'Space', keyCode: 32 })).toBe('Alt+Shift+Space')
    expect(press({ metaKey: true, ctrlKey: true, code: 'KeyP', keyCode: 80 })).toBe('Ctrl+Cmd+P')
    expect(press({ altKey: true, code: 'Digit1', keyCode: 49 })).toBe('Alt+1')
    expect(press({ code: 'F5', keyCode: 116 })).toBe('F5')
  })

  it('follow the keyboard layout', () => {
    // The key labelled A on AZERTY sits where Q is on QWERTY.
    expect(press({ metaKey: true, code: 'KeyQ', keyCode: 65 })).toBe('Cmd+A')
  })

  it('ignore modifiers alone and unusable keys', () => {
    expect(press({ altKey: true, code: 'AltLeft', keyCode: 18 })).toBeNull()
    expect(press({ code: 'Escape', keyCode: 27 })).toBeNull()
  })

  it('are shown with symbols', () => {
    expect(shortcutLabel('Ctrl+Alt+Shift+Cmd+P')).toBe('⌃⌥⇧⌘P')
    expect(shortcutLabel('Alt+Shift+Space')).toBe('⌥⇧Space')
  })
})
