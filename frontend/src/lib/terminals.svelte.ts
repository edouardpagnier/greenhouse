// One xterm.js instance per Claude session (a topic may have several), kept alive while the app runs so that
// switching topics is instant. Output streams in through Wails events; a
// snapshot from the backend rebuilds a view after a reload.
import { Terminal, type ITheme } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { WebglAddon } from '@xterm/addon-webgl'
import { WebLinksAddon } from '@xterm/addon-web-links'
import '@xterm/xterm/css/xterm.css'
import { Browser, Clipboard, Events } from '@wailsio/runtime'
import { TerminalService, EVENT_TERM_DATA, EVENT_TERM_EXIT, type TermState } from './api'
import { pasteable, pastes, promptBox } from './promptbox'
import { fromBase64, InputQueue, newPart, toBase64 } from './termstream'

/** The pane is dark in both appearances: --pane in app.css. */
const colours: ITheme = {
  foreground: '#e3efe7',
  cursor: '#7fd6a0',
  selectionBackground: '#8cc47f40',
  black: '#2a2c27', red: '#d98a73', green: '#8cc47f', yellow: '#e0b65e',
  blue: '#86a9cf', magenta: '#cf98b6', cyan: '#7dc0bc', white: '#d6d2c8',
  brightBlack: '#8fa898', brightRed: '#eaa38d', brightGreen: '#a6d79a', brightYellow: '#ecc97f',
  brightBlue: '#a2c0e0', brightMagenta: '#e0b0ca', brightCyan: '#9ad3cf', brightWhite: '#f4f1ea',
}

const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')
const currentTheme = (): ITheme => {
  const background = darkQuery.matches ? '#06110b' : '#06301b'
  return { ...colours, background, cursorAccent: background }
}

const pause = (ms: number) => new Promise((r) => setTimeout(r, ms))

export class TopicTerminal {
  readonly sessionId: string
  readonly element: HTMLDivElement
  running = $state(false)
  /** A process ran (or runs) for this topic since the app started. */
  started = $state(false)
  exitCode = $state(0)
  busy = $state(false)
  error = $state('')
  /** Claude Code shows the box where it takes messages, not a question or a menu. */
  atPrompt = $state(false)

  #term: Terminal
  #fit = new FitAddon()
  #have = 0
  #synced = false
  #pending: { offset: number; data: Uint8Array }[] = []
  #opened = false
  #input: InputQueue
  #resizeTimer: ReturnType<typeof setTimeout> | undefined
  #lastSize = ''
  #lookTimer: ReturnType<typeof setTimeout> | undefined

  constructor(sessionId: string) {
    this.sessionId = sessionId
    this.element = document.createElement('div')
    this.element.className = 'xterm-host'
    this.#term = new Terminal({
      fontFamily: '"SF Mono", ui-monospace, Menlo, monospace',
      fontSize: 13,
      lineHeight: 1.35,
      fontWeightBold: '600',
      cursorBlink: true,
      cursorStyle: 'bar',
      cursorWidth: 2,
      scrollback: 5000,
      allowProposedApi: true,
      theme: currentTheme(),
      minimumContrastRatio: 4.5, // whatever theme Claude Code uses
      // Option stays a compose key: it types | [ ] { } ~ on many layouts.
      macOptionIsMeta: false,
      macOptionClickForcesSelection: true,
    })
    this.#term.loadAddon(this.#fit)
    this.#term.loadAddon(new WebLinksAddon((_e, uri) => void Browser.OpenURL(uri)))
    this.#input = new InputQueue((text) => TerminalService.Input(this.sessionId, text))
    this.#term.onData((d) => this.#input.push(d))
    this.#term.onWriteParsed(() => this.#look())
    this.#term.onBinary((d) => {
      const b = new Uint8Array(d.length)
      for (let i = 0; i < d.length; i++) b[i] = d.charCodeAt(i) & 0xff
      void TerminalService.InputBinary(this.sessionId, toBase64(b)).catch(() => {})
    })
    this.#term.attachCustomKeyEventHandler((e) => this.#onKey(e))
  }

  /** Mounts the view into a container. The same element moves between containers. */
  mount(container: HTMLElement): void {
    container.appendChild(this.element)
    if (!this.#opened) {
      this.#term.open(this.element)
      this.#opened = true
      try {
        const webgl = new WebglAddon()
        webgl.onContextLoss(() => webgl.dispose()) // fall back to the DOM renderer
        this.#term.loadAddon(webgl)
      } catch {
        // No WebGL2: the DOM renderer is used.
      }
    }
    this.fit()
  }

  /** Loads what the backend has (after a reload, or on first display). */
  async sync(): Promise<void> {
    if (this.#synced) return
    try {
      this.#apply(await TerminalService.Attach(this.sessionId))
    } catch (e) {
      this.error = String(e)
    }
  }

  /** Starts or resumes the topic's Claude Code session. */
  async start(): Promise<void> {
    return this.#open((cols, rows) => TerminalService.Open(this.sessionId, cols, rows))
  }

  /** Starts a new conversation. The topic lets go of the previous one. */
  async startNew(): Promise<void> {
    return this.#open(async (cols, rows) => {
      // Output may come before the answer, and is numbered from 0 again: it waits.
      this.#synced = false
      try {
        const st = await TerminalService.OpenNew(this.sessionId, cols, rows)
        this.#term.reset()
        this.#have = 0
        return st
      } catch (e) {
        this.#synced = true
        this.#pending = []
        throw e
      }
    })
  }

  async #open(call: (cols: number, rows: number) => Promise<TermState>): Promise<void> {
    if (this.busy || this.running) return
    this.busy = true
    this.error = ''
    try {
      this.fit()
      this.#apply(await call(this.#term.cols, this.#term.rows))
      this.#term.focus()
    } catch (e) {
      this.error = String(e)
    } finally {
      this.busy = false
    }
  }

  async stop(): Promise<void> {
    this.busy = true
    try {
      await TerminalService.Stop(this.sessionId)
    } finally {
      this.busy = false
    }
  }

  /**
   * The topic moved to another folder: its old session is gone (the backend
   * dropped it). Clears the view and, if Claude was running, starts the new
   * session in the new folder.
   */
  async folderChanged(wasRunning: boolean): Promise<void> {
    this.running = false
    this.started = false
    this.exitCode = 0
    this.error = ''
    this.#term.reset()
    this.#have = 0
    this.#synced = true
    this.#pending = []
    if (wasRunning) await this.start()
  }

  /**
   * Sends a message to Claude, as if typed in the terminal. Enter is pressed only
   * while the box for messages is on screen: elsewhere it could accept something.
   * Returns false when the message is not sent; it may then be in the box.
   */
  async say(message: string): Promise<boolean> {
    const text = pasteable(message)
    if (!text || !this.running || !promptBox(this.#term.buffer.active)?.empty) return false
    this.#input.push(pastes(text))
    if (!(await this.#until(() => promptBox(this.#term.buffer.active)?.empty === false))) return false
    await pause(80) // the end of a long text
    if (promptBox(this.#term.buffer.active)?.empty !== false) return false
    this.#input.push('\r')
    return this.#until(() => promptBox(this.#term.buffer.active)?.empty !== false)
  }

  /** Stops what Claude is doing. Returns false when the terminal shows something else. */
  interrupt(): boolean {
    if (!this.running || !promptBox(this.#term.buffer.active)) return false
    this.#input.push('\x1b')
    return true
  }

  #look(): void {
    this.#lookTimer ??= setTimeout(() => {
      this.#lookTimer = undefined
      this.atPrompt = this.running && !!promptBox(this.#term.buffer.active)
    }, 250)
  }

  async #until(done: () => boolean): Promise<boolean> {
    for (let i = 0; i < 60; i++) {
      if (done()) return true
      await pause(50)
    }
    return false
  }

  focus(): void {
    this.#term.focus()
  }

  fit(): void {
    if (!this.#opened || !this.element.isConnected || this.element.clientWidth === 0) return
    try {
      this.#fit.fit()
    } catch {
      return
    }
    const size = `${this.#term.cols}x${this.#term.rows}`
    if (size === this.#lastSize) return
    this.#lastSize = size
    clearTimeout(this.#resizeTimer)
    this.#resizeTimer = setTimeout(() => {
      if (this.running) void TerminalService.Resize(this.sessionId, this.#term.cols, this.#term.rows).catch(() => {})
    }, 80)
  }

  setTheme(theme: ITheme): void {
    this.#term.options.theme = theme
  }

  dispose(): void {
    clearTimeout(this.#resizeTimer)
    this.#term.dispose()
    this.element.remove()
  }

  onData(offset: number, b64: string | null): void {
    const data = fromBase64(b64)
    if (!this.#synced) {
      this.#pending.push({ offset, data })
      return
    }
    this.#write(offset, data)
  }

  onExit(code: number): void {
    if (!this.running) return // a process we already let go of (folder change)
    this.running = false
    this.exitCode = code
    this.#term.write('\r\n\x1b[2m— session ended —\x1b[0m\r\n')
  }

  #apply(st: TermState): void {
    this.running = st.running
    this.started = st.exists
    this.exitCode = st.exitCode
    if (!this.#synced) {
      this.#synced = true
      this.#have = st.offset
      this.#write(st.offset, fromBase64(st.data))
      for (const p of this.#pending) this.#write(p.offset, p.data)
      this.#pending = []
    }
  }

  #write(offset: number, data: Uint8Array): void {
    const part = newPart(this.#have, offset, data)
    if (!part) return
    this.#have = offset + data.length
    this.#term.write(part)
  }

  /** Clipboard and newline shortcuts. Returning false stops xterm from handling the key. */
  #onKey(e: KeyboardEvent): boolean {
    if (e.type !== 'keydown') return true
    const cmd = e.metaKey && !e.ctrlKey && !e.altKey
    if (cmd && e.key === 'c') {
      if (this.#term.hasSelection()) void Clipboard.SetText(this.#term.getSelection())
      e.preventDefault()
      return false
    }
    if (cmd && e.key === 'v') {
      e.preventDefault()
      void Clipboard.Text().then((t) => t && this.#term.paste(t))
      return false
    }
    if (cmd && e.key === 'a') {
      e.preventDefault()
      this.#term.selectAll()
      return false
    }
    if (e.metaKey) return false // leave other ⌘ shortcuts to the app
    if (e.key === 'Enter' && e.shiftKey && !e.ctrlKey && !e.altKey) {
      // Newline without sending, as Claude Code's terminal setup does.
      e.preventDefault()
      this.#input.push('\x1b\r')
      return false
    }
    return true
  }
}

class Terminals {
  #entries = new Map<string, TopicTerminal>()
  #listening = false

  get(sessionId: string): TopicTerminal {
    this.#listen()
    let t = this.#entries.get(sessionId)
    if (!t) {
      t = new TopicTerminal(sessionId)
      this.#entries.set(sessionId, t)
    }
    return t
  }

  /** Drops the views of sessions that were closed, or whose topic left the greenhouse. */
  retain(sessionIds: Set<string>): void {
    for (const [id, t] of this.#entries) {
      if (!sessionIds.has(id)) {
        t.dispose()
        this.#entries.delete(id)
      }
    }
  }

  #listen(): void {
    if (this.#listening) return
    this.#listening = true
    Events.On(EVENT_TERM_DATA, (ev: { data: { sessionId: string; offset: number; data: string | null } }) => {
      this.#entries.get(ev.data.sessionId)?.onData(ev.data.offset, ev.data.data)
    })
    Events.On(EVENT_TERM_EXIT, (ev: { data: { sessionId: string; code: number } }) => {
      this.#entries.get(ev.data.sessionId)?.onExit(ev.data.code)
    })
    darkQuery.addEventListener('change', () => {
      for (const t of this.#entries.values()) t.setTheme(currentTheme())
    })
  }
}

export const terminals = new Terminals()
