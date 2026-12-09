// Pure helpers for the terminal output stream (tested with vitest).

/** Decodes base64 (as Go encodes []byte in JSON) to bytes. */
export function fromBase64(b64: string | null | undefined): Uint8Array {
  if (!b64) return new Uint8Array(0)
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

/** Encodes bytes to base64. */
export function toBase64(bytes: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin)
}

/**
 * Output chunks carry the absolute offset of their first byte. Given how
 * many bytes the view already has (`have`), returns the part of the chunk
 * still to write, or null when it is entirely old. A chunk starting after
 * `have` means output was missed: it is written anyway (the view may be
 * slightly off until the program redraws).
 */
export function newPart(have: number, offset: number, data: Uint8Array): Uint8Array | null {
  const end = offset + data.length
  if (end <= have) return null
  if (offset >= have) return data
  return data.subarray(have - offset)
}

/**
 * Serialises input so keystrokes reach the process in order: one call in
 * flight at a time, with everything typed meanwhile sent as one batch.
 */
export class InputQueue {
  #buffer = ''
  #busy = false
  #send: (text: string) => Promise<unknown>

  constructor(send: (text: string) => Promise<unknown>) {
    this.#send = send
  }

  push(text: string): void {
    this.#buffer += text
    if (!this.#busy) void this.#flush()
  }

  async #flush(): Promise<void> {
    this.#busy = true
    try {
      while (this.#buffer) {
        const text = this.#buffer
        this.#buffer = ''
        try {
          await this.#send(text)
        } catch {
          // The process ended: input is dropped, the view shows why.
        }
      }
    } finally {
      this.#busy = false
    }
  }
}
