<!-- The topic's Claude Code session: the conversation, or the terminal under it.
     The xterm view itself lives in terminals.svelte.ts and survives topic
     switches. It stays in place under the conversation, to keep its size. -->
<script module lang="ts">
  const key = 'greenhouse.claude'
  /** What the user prefers to see, for every topic. */
  const pane = $state({ terminal: globalThis.localStorage?.getItem(key) === 'terminal' })
  /** Messages not sent yet, by session. */
  const drafts = $state<Record<string, string>>({})
</script>

<script lang="ts">
  import { tick, untrack, type Snippet } from 'svelte'
  import type { TopicView } from '../api'
  import { terminals } from '../terminals.svelte'
  import Conversation from './Conversation.svelte'

  let {
    sessionId, hasSession, claudeState = 'none', helpers = 0, folder, tabs, onadd,
  }: {
    sessionId: string; hasSession: boolean; claudeState?: TopicView['claudeState']; helpers?: number; folder?: Snippet
    /** The topic's sessions, when it has several. */
    tabs?: Snippet
    /** Opens one more session in the topic. */
    onadd?: () => void
  } = $props()

  let container: HTMLDivElement
  let term = $derived(terminals.get(sessionId))

  $effect(() => {
    const t = term
    t.mount(container)
    void t.sync().then(() => {
      if (t.running && untrack(() => terminal)) t.focus()
    })
    const ro = new ResizeObserver(() => t.fit())
    ro.observe(container)
    return () => {
      ro.disconnect()
      t.element.remove()
    }
  })

  // Questions, and whatever comes before a session is ready, such as whether to
  // trust a folder, are answered in the terminal.
  let slow = $state(false)
  $effect(() => {
    void sessionId
    slow = false
    if (!term.running || claudeState !== 'none') return
    const timer = setTimeout(() => (slow = true), 4000)
    return () => clearTimeout(timer)
  })
  // A permission that the conversation shows is answered there: the terminal
  // only comes when none came, after a moment.
  let permissions = $state(0)
  let late = $state(false)
  $effect(() => {
    void sessionId
    late = false
    if (claudeState !== 'waiting_input') return
    const timer = setTimeout(() => (late = true), 900)
    return () => clearTimeout(timer)
  })
  const asked = $derived(term.running && ((claudeState === 'waiting_input' && late && permissions === 0) || (claudeState === 'none' && slow && !term.atPrompt)))
  // The first key typed ends waiting_input, before the answer is complete: the
  // terminal stays until Claude Code takes messages again.
  let needed = $state(false)
  let neededBy = ''
  $effect.pre(() => {
    if (asked) needed = true
    else if (!term.running || term.atPrompt || neededBy !== sessionId || permissions > 0) needed = false
    neededBy = sessionId
  })
  /** What the user chose to see while the terminal is needed, or for a command. */
  let chosen = $state<'terminal' | 'conversation'>()
  $effect(() => {
    void sessionId
    void needed
    chosen = undefined
  })
  const terminal = $derived(chosen ? chosen === 'terminal' : pane.terminal || needed)

  // A question never takes the keyboard by itself: what the user was typing
  // elsewhere, and Enter above all, would answer it.
  async function answer() {
    chosen = 'terminal'
    await tick()
    term.focus()
  }

  function show(what: 'terminal' | 'conversation') {
    if (needed) {
      if (what === 'terminal') void answer()
      else chosen = what
      return
    }
    chosen = undefined
    pane.terminal = what === 'terminal'
    globalThis.localStorage?.setItem(key, what)
    if (what === 'terminal' && term.running) void tick().then(() => term.focus())
  }

  let asking = $state(false)
  $effect(() => {
    void sessionId
    void term.running
    asking = false
  })

  const startLabel = $derived(term.started || hasSession ? 'Resume Claude session' : 'Start Claude')
</script>

{#snippet start()}
  {#if term.started}
    <p>The session ended{term.exitCode > 0 && term.exitCode !== 129 ? ` (exit ${term.exitCode})` : ''}. The conversation is kept.</p>
  {/if}
  {#if asking}
    <p class="ask">Start a new conversation here? This session lets go of the previous one. The files Claude made stay.</p>
    <div class="choices">
      <button class="primary" onclick={() => term.startNew()} disabled={term.busy}>{term.busy ? 'Starting…' : 'Start fresh'}</button>
      <button class="second" onclick={() => (asking = false)} disabled={term.busy}>Cancel</button>
    </div>
  {:else}
    <div class="choices">
      <button class="primary" onclick={() => term.start()} disabled={term.busy}>
        {term.busy ? 'Starting…' : startLabel}
      </button>
      {#if term.started || hasSession}
        <button class="second" onclick={() => (asking = true)} disabled={term.busy}>New session…</button>
      {/if}
    </div>
  {/if}
  {#if term.error}<p class="error">{term.error}</p>{/if}
{/snippet}

<div class="terminal">
  <div class="bar">
    <h2>Claude</h2>
    {#if onadd}<button class="add" onclick={onadd} aria-label="New session" title="Open another Claude session in this topic, next to this one">+</button>{/if}
    <div class="folder">{@render folder?.()}</div>
    {#if needed && terminal}<button class="primary answer" onclick={answer} title="Type in the terminal">Answer Claude</button>{/if}
    <div class="switch" role="group" aria-label="Show">
      <button aria-pressed={!terminal} onclick={() => show('conversation')}>Conversation</button>
      <button aria-pressed={terminal} onclick={() => show('terminal')}>Terminal</button>
    </div>
    {#if term.running}
      <button class="end" onclick={() => term.stop()} disabled={term.busy} title="End the Claude Code process. The conversation can be resumed.">End session</button>
    {/if}
  </div>
  {@render tabs?.()}
  <div class="screen">
    <div class="host" bind:this={container}></div>
    <Conversation {sessionId} {term} {claudeState} {helpers} {drafts} onterminal={answer} hidden={terminal} bind:asking={permissions}>{@render start()}</Conversation>
    {#if terminal && !term.running}
      <div class="overlay">{@render start()}</div>
    {/if}
  </div>
</div>

<style>
  .terminal { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .bar { display: flex; align-items: center; gap: 12px; min-height: 40px; padding: 0 16px 6px 20px; }
  h2 { margin: 0; font-size: 17px; font-weight: 600; }
  .folder { flex: 1; min-width: 0; display: flex; }
  .bar > .add { padding: 1px 9px; font-size: 16px; line-height: 1.2; margin-left: -6px; }
  .bar > button:not(.primary) { background: var(--cell); border-color: transparent; color: inherit; }
  .bar > button:not(.primary):hover { background: var(--cell-hover); }
  .switch { background: var(--cell); display: flex; gap: 2px; padding: 2px; border-radius: 9px; }
  .switch button { border: 0; border-radius: 7px; background: none; color: inherit; padding: 4px 10px; }
  .switch button:hover { background: var(--cell-hover); }
  .switch button[aria-pressed='true'] { background: #fff; color: #10231a; }
  .screen { flex: 1; position: relative; min-height: 0; }
  .host { position: absolute; inset: 4px 4px 10px 20px; }
  .screen :global(.xterm-host) { height: 100%; width: 100%; }
  .screen :global(.xterm) { height: 100%; }
  .screen :global(.xterm-viewport) { background: none !important; } /* black around the last line */
  .overlay { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; background: color-mix(in srgb, var(--pane) 75%, transparent); z-index: 5; }
  .screen p { margin: 0; }
  .choices button { padding: 10px 20px; border-radius: 10px; font-size: 15px; font-weight: 600; }
  .ask { max-width: 380px; text-align: center; font-size: 15px; }
  .choices { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
  .second { background: var(--cell); border-color: transparent; color: inherit; }
  .second:hover { background: var(--cell-hover); }
  .error { color: var(--sun); max-width: 80%; text-align: center; user-select: text; -webkit-user-select: text; }
</style>
