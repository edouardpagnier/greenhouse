// Pure helpers of the settings screen (tested with vitest).

export const UNITS = [
  { id: 'minutes', minutes: 1 },
  { id: 'hours', minutes: 60 },
  { id: 'days', minutes: 1440 },
] as const
export type Unit = (typeof UNITS)[number]['id']

/** Splits a delay into the largest unit that keeps it whole. */
export function splitDelay(minutes: number): { count: number; unit: Unit } {
  const u = [...UNITS].reverse().find((u) => minutes >= u.minutes && minutes % u.minutes === 0) ?? UNITS[0]
  return { count: minutes / u.minutes, unit: u.id }
}

export function joinDelay(count: number, unit: Unit): number {
  return Math.round(count) * UNITS.find((u) => u.id === unit)!.minutes
}

const SYMBOLS: Record<string, string> = { Ctrl: '⌃', Alt: '⌥', Shift: '⇧', Cmd: '⌘' }

/** "Alt+Shift+Space" as macOS writes it: ⌥⇧Space. */
export function shortcutLabel(shortcut: string): string {
  return shortcut.split('+').map((k) => SYMBOLS[k] ?? k).join('')
}

type Keys = Pick<KeyboardEvent, 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey' | 'code' | 'keyCode'>

/**
 * The shortcut for a key press, or null while only modifiers are down or for
 * keys that cannot be used. `key` is useless here, since Option changes it
 * (⌥P types π). For letters, WebKit's `keyCode` follows the keyboard layout,
 * unlike `code`: on AZERTY, the key labelled A gives A.
 */
export function shortcutFrom(e: Keys): string | null {
  let key: string
  if (e.code === 'Space') key = 'Space'
  else if (/^F([1-9]|1\d|20)$/.test(e.code)) key = e.code
  else if (/^Digit\d$/.test(e.code)) key = e.code.slice(5)
  else if (e.keyCode >= 65 && e.keyCode <= 90) key = String.fromCharCode(e.keyCode)
  else return null
  const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Cmd']
  return [...mods.filter(Boolean), key].join('+')
}
