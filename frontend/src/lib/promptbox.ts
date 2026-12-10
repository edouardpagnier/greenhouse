// Finds the box where Claude Code takes messages, on the screen of its terminal.
// It is drawn between two lines, and starts with ❯ in the first column:
//
//   ────────
//   ❯ text
//   ────────
//
// Questions, permissions and menus take its place and never look like this. It
// is the only moment when Enter sends a message rather than answer something.
import type { IBuffer } from '@xterm/xterm'

export interface PromptBox {
  /** Nothing typed. Suggestions, which are dim, do not count. */
  empty: boolean
}

const maxHeight = 60

export function promptBox(b: IBuffer): PromptBox | undefined {
  const text = (y: number) => b.getLine(y)?.translateToString(true) ?? ''
  const border = (y: number) => text(y).startsWith('────')
  const cursor = b.baseY + b.cursorY
  let top = cursor
  while (top >= 0 && cursor - top < maxHeight && !text(top).startsWith('❯')) {
    if (border(top)) return
    top--
  }
  if (!text(top).startsWith('❯') || !border(top - 1)) return
  let bottom = cursor
  while (bottom - cursor < maxHeight && !border(bottom)) {
    if (bottom >= b.length) return
    bottom++
  }
  if (!border(bottom)) return
  for (let y = top; y < bottom; y++) {
    const line = b.getLine(y)
    for (let x = 1; line && x < line.length; x++) {
      const cell = line.getCell(x)
      if (cell?.getChars().trim() && !cell.isDim()) return { empty: false }
    }
  }
  return { empty: true }
}

/** What can be pasted in the terminal: no control character may leave the paste. */
export function pasteable(text: string): string {
  // eslint-disable-next-line no-control-regex
  const clean = text.replace(/\r\n?/g, '\n').replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, '').trim()
  return /(^|\s)@\S*$/.test(clean) ? clean + ' ' : clean // or Enter would choose a file
}

/**
 * The keys that enter a text. Claude Code tells Claude when a long text, or one of
 * several lines, was pasted, as if it came from somewhere else: a small paste for
 * each line avoids it (seen with 2.1.341).
 */
export function pastes(text: string): string {
  const parts = text.match(/[^\n]{1,200}\n?|\n/gu) ?? []
  return parts.map((p) => `\x1b[200~${p}\x1b[201~`).join('')
}
