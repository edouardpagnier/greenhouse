<!-- The conversation with Claude, over the terminal where it takes place. Always
     dark, like the pane around it. -->
<script lang="ts">
  import { tick, untrack, type Snippet } from 'svelte'
  import { TerminalService, type ConversationFile, type ConversationView, type TopicView } from '../api'
  import { grow } from '../grow'
  import { summary } from '../steps'
  import type { TopicTerminal } from '../terminals.svelte'
  import Markdown from './Markdown.svelte'
  import FileChips from './FileChips.svelte'
  import Images from './Images.svelte'
  import { isTalkKey, Talk } from '../talk.svelte'

  let {
    sessionId, term, claudeState, helpers, drafts, onterminal, children, hidden = false, asking = $bindable(0),
  }: {
    sessionId: string
    term: TopicTerminal
    claudeState: TopicView['claudeState']
    helpers: number
    /** What is being written, by topic. */
    drafts: Record<string, string>
    /** Shows the terminal. */
    onterminal: () => void
    /** What to do when no session runs. */
    children: Snippet
    /** The terminal is shown instead: the conversation still watches for permissions. */
    hidden?: boolean
    /** How many permissions wait for an answer here. */
    asking?: number
  } = $props()

  let view = $state.raw<ConversationView>()
  let sent = $state<{ text: string; before: number; at: number }>()
  let sending = $state(false)
  let problem = $state('')
  let list: HTMLDivElement
  let field = $state<HTMLTextAreaElement>()
  let atEnd = true

  const talk = new Talk((text) => {
    const draft = (drafts[sessionId] ?? '').trimEnd()
    drafts[sessionId] = draft ? `${draft} ${text}` : text
    void tick().then(() => {
      field?.focus()
      field?.setSelectionRange(field.value.length, field.value.length)
    })
  })
  $effect(() => {
    void sessionId
    return () => talk.cancel()
  })

  function onWindowKeydown(e: KeyboardEvent) {
    if (!isTalkKey(e) || !term.running || hidden) return
    e.preventDefault() // no space typed
    if (!e.repeat) talk.start()
  }
  function onWindowKeyup(e: KeyboardEvent) {
    if (e.code === 'Space' || e.key === 'Alt') void talk.stop()
  }

  // A document is shown once in a turn, where it last comes: next to the answer.
  const shown = $derived.by(() => {
    const items = view?.items ?? []
    const later = new Set<string>()
    const out: ConversationFile[][] = []
    for (let n = items.length - 1; n >= 0; n--) {
      out[n] = (items[n].files ?? []).filter((f) => !later.has(f.path) && later.add(f.path))
      if (items[n].kind === 'you') later.clear()
    }
    return out
  })

  const waiting = $derived(claudeState === 'waiting_input')
  const ask = $derived(view?.asks?.[0])
  $effect(() => {
    asking = view?.asks?.length ?? 0
  })
  // The buttons wait a moment: a click meant for something else must not allow.
  let armed = $state(false)
  let answering = $state(false)
  $effect(() => {
    void ask?.id
    armed = false
    const timer = setTimeout(() => (armed = true), 600)
    return () => clearTimeout(timer)
  })
  async function decide(allow: boolean) {
    if (!ask || !armed || answering) return
    answering = true
    problem = ''
    try {
      await TerminalService.Decide(sessionId, ask.id, allow)
    } catch {
      problem = 'Claude no longer asks this: it was answered in the terminal.'
    } finally {
      answering = false
    }
  }
  const working = $derived(claudeState === 'running')
  const same = (a: string, b: string) => a.replace(/\s+/g, ' ').trim() === b.replace(/\s+/g, ' ').trim()
  const told = (v: ConversationView | undefined, text: string) => v?.items?.filter((i) => i.kind === 'you' && same(i.text, text)).length ?? 0

  $effect(() => {
    const id = sessionId
    let gone = false
    let asking = false
    view = undefined
    sent = undefined
    problem = ''
    atEnd = true
    async function refresh() {
      if (asking || document.hidden) return
      asking = true
      try {
        const v = await TerminalService.Conversation(id, view?.revision ?? 0)
        if (!gone && v && v.revision !== view?.revision) {
          view = v
          if (sent && told(v, sent.text) > sent.before) sent = undefined
          await toEnd()
        }
        // Claude Code did not write it as it was sent.
        if (sent && claudeState !== 'running' && Date.now() - sent.at > 10_000) sent = undefined
      } catch {
        // The terminal has it all. Tried again soon.
      } finally {
        asking = false
      }
    }
    untrack(() => void refresh()) // or each answer would start all over
    const timer = setInterval(refresh, 400)
    return () => {
      gone = true
      clearInterval(timer)
    }
  })

  $effect(() => {
    void sessionId
    // Not while the user types somewhere else, such as in the notes.
    const at = document.activeElement
    const elsewhere = at?.matches('input, textarea, select') && !term.element.contains(at)
    if (term.running && !elsewhere && !hidden) field?.focus()
  })

  async function toEnd() {
    await tick()
    if (atEnd && list) list.scrollTop = list.scrollHeight
  }

  async function send() {
    const id = sessionId
    const text = (drafts[id] ?? '').trim()
    if (!text || sending || waiting) return
    sending = true
    problem = ''
    const before = told(view, text)
    const ok = await term.say(text).catch(() => false)
    sending = false
    if (ok) drafts[id] = ''
    if (id !== sessionId) return
    if (!ok) {
      problem = 'Not sent: the terminal is showing something else, or already has some text.'
      return
    }
    if (/^[/!]/.test(text)) return onterminal() // a command, which may open a menu
    sent = { text, before, at: Date.now() }
    atEnd = true
    await toEnd()
    field?.focus()
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      void send()
    }
  }
</script>

<svelte:window onkeydown={onWindowKeydown} onkeyup={onWindowKeyup} onblur={() => talk.cancel()} />

<div class="talk" class:hidden>
  <div class="list" bind:this={list} onscroll={() => (atEnd = list.scrollHeight - list.scrollTop - list.clientHeight < 60)}>
    {#if view?.cut}<p class="note">The beginning is not shown.</p>{/if}
    {#if view?.unreadable}
      <p class="note">This version of Claude Code keeps conversations in a way Greenhouse cannot read. Use the terminal.</p>
    {/if}
    {#each view?.items ?? [] as item, n}
      {#if item.kind === 'you'}<p class="you">{item.text}</p>
      {:else if item.kind === 'claude'}<Markdown text={item.text} />
      {:else if item.kind === 'steps'}
        <details class="steps">
          <summary>{summary(item.steps ?? [])}</summary>
          <ul>
            {#each item.steps ?? [] as s}<li class:failed={s.failed}><span>{s.tool}</span> <code>{s.detail}</code>{s.failed ? ' failed' : ''}</li>{/each}
          </ul>
        </details>
      {:else}<p class="note">{item.text}</p>{/if}
      {@const images = shown[n]?.filter((f) => f.kind === 'image') ?? []}
      {@const documents = shown[n]?.filter((f) => f.kind !== 'image') ?? []}
      {#if documents.length}<div class:mine={item.kind === 'you'}><FileChips {sessionId} files={documents} onproblem={(t) => (problem = t)} /></div>{/if}
      {#if images.length}<div class:mine={item.kind === 'you'}><Images {sessionId} {images} onproblem={(t) => (problem = t)} onshown={toEnd} /></div>{/if}
    {/each}
    {#if sent}<p class="you pending">{sent.text}</p>{/if}
    {#if view?.live}<Markdown text={view.live} />{/if}
    {#if term.running && view && !view.items?.length && !sent && !view.live}
      <p class="note">Claude is ready. What should you work on together?</p>
    {/if}
  </div>

  {#if term.running}
    {#if ask}
      <div class="ask" role="alertdialog" aria-label={ask.title}>
        <p class="ask-title">{ask.title}{#if (view?.asks?.length ?? 0) > 1}<span class="count"> · 1 of {view?.asks?.length}</span>{/if}</p>
        {#if ask.subject}<pre class="subject">{ask.subject}</pre>{/if}
        {#if ask.lines?.length}<pre class="diff">{#each ask.lines as l}<span class={l.added ? 'add' : 'del'}>{l.added ? '+ ' : '- '}{l.text}{'\n'}</span>{/each}{#if ask.more}<span class="more">… {ask.more} more lines</span>{/if}</pre>{/if}
        {#if ask.detail}<pre class="detail">{ask.detail}</pre>{/if}
        <div class="ask-actions">
          <button class="primary" onclick={() => decide(true)} disabled={!armed || answering}>Allow once</button>
          <button onclick={() => decide(false)} disabled={!armed || answering}>Refuse</button>
          <button class="more-choices" onclick={onterminal}>More choices in the terminal</button>
        </div>
      </div>
    {:else if waiting}
      <div class="status question"><span>Claude has a question</span><button class="primary" onclick={onterminal}>Answer in the terminal</button></div>
    {:else if working}
      <div class="status">
        <span aria-live="polite">Claude is working{helpers ? `, with ${helpers} ${helpers === 1 ? 'helper' : 'helpers'}` : ''}…</span>
        <button onclick={() => { if (!term.interrupt()) onterminal() }}>Stop</button>
      </div>
    {/if}
    {#if talk.state === 'listening'}<div class="status listening" aria-live="polite"><span class="mic-dot"></span><span>Listening… release to stop</span></div>
    {:else if talk.state === 'transcribing'}<div class="status" aria-live="polite"><span>Transcribing…</span></div>
    {:else if talk.problem}<div class="status"><span>{talk.problem}</span><button onclick={() => (talk.problem = '')}>OK</button></div>{/if}
    {#if problem}<div class="status"><span>{problem}</span><button onclick={onterminal}>Show the terminal</button></div>{/if}
    <div class="write">
      <textarea rows="1" bind:this={field} bind:value={drafts[sessionId]} use:grow={drafts[sessionId]} {onkeydown} aria-label="Write to Claude" placeholder="Write to Claude, or hold ⌥ Space to talk"></textarea>
      <button class="mic" class:on={talk.state === 'listening'} aria-label="Hold to talk" title="Hold to talk (⌥ Space)" disabled={talk.state === 'transcribing'}
        onpointerdown={(e) => { e.preventDefault(); talk.start() }} onpointerup={() => void talk.stop()} onpointerleave={() => void talk.stop()}>
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><rect x="9" y="3" width="6" height="12" rx="3" fill="currentColor" /><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21" stroke="currentColor" stroke-width="1.8" fill="none" stroke-linecap="round" /></svg>
      </button>
      <button class="primary" onclick={send} disabled={sending || waiting || !drafts[sessionId]?.trim()}>{sending ? 'Sending…' : 'Send'}</button>
    </div>
  {:else}
    <div class="closed">{@render children()}</div>
  {/if}
</div>

<style>
  .talk {
    --bg: #101a14; --bg-elev: #18251d; --bg-sunken: #152019; --pale: #213128; --hover: #ffffff1a; --line: #2f4036;
    --text: #eaf3ed; --text-soft: #a9bcb0; --text-faint: #9aaea2; --leaf: #7fd6a0; --on-leaf: #06301b; --leaf-soft: #17382a;
    --bud: #ff9cc4; --bud-soft: #43202f; --sun: #ffc76b; --focus: #7fd6a080;
    color-scheme: dark; color: var(--text); background: var(--bg);
    position: absolute; inset: 0 12px 12px; z-index: 4; border-radius: 14px; display: flex; flex-direction: column; overflow: hidden;
  }
  .list { flex: 1; min-height: 0; overflow-y: auto; padding: 18px 22px; display: flex; flex-direction: column; gap: 12px; font-size: 15px; line-height: 1.5; user-select: text; -webkit-user-select: text; }
  .list > :global(*) { flex: none; }
  p { margin: 0; }
  .you { align-self: flex-end; max-width: 82%; background: var(--leaf-soft); border-radius: 14px 14px 4px 14px; padding: 9px 14px; white-space: pre-wrap; overflow-wrap: anywhere; }
  .pending { opacity: 0.7; }
  .mine { align-self: flex-end; }
  .note, .steps { color: var(--text-faint); font-size: 13px; }
  .steps summary { cursor: pointer; }
  .steps ul { margin: 6px 0 0; padding: 0 0 0 14px; list-style: none; }
  .steps li { margin: 3px 0; overflow-wrap: anywhere; }
  .steps code { font-family: var(--mono); font-size: 12px; color: var(--text-soft); white-space: pre-wrap; }
  .steps .failed { color: var(--sun); }
  .hidden { display: none; }
  .ask { margin: 0 14px 10px; padding: 12px 14px; border-radius: 12px; background: var(--bud-soft); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--bud) 45%, transparent); display: flex; flex-direction: column; gap: 8px; max-height: 55%; overflow-y: auto; }
  .ask-title { font-weight: 600; font-size: 15px; }
  .count { font-weight: 400; color: var(--text-soft); }
  .ask pre { margin: 0; padding: 8px 10px; border-radius: 8px; background: #0006; font-family: var(--mono); font-size: 12.5px; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  .ask .diff { max-height: 220px; overflow-y: auto; }
  .diff .add { color: #9be3b4; }
  .diff .del { color: #ff9e9e; }
  .diff .more, .ask .detail { color: var(--text-soft); }
  .ask .detail { background: none; padding: 0; font-family: var(--font); font-size: 13px; }
  .ask-actions { display: flex; align-items: center; gap: 8px; }
  .ask-actions button { padding: 6px 14px; border-radius: 8px; font-weight: 500; }
  .ask-actions .more-choices { margin-left: auto; border: 0; background: none; color: var(--text-soft); text-decoration: underline; padding: 6px 4px; }
  .ask-actions .more-choices:hover { color: var(--text); background: none; }
  .status { display: flex; align-items: center; gap: 12px; padding: 6px 14px 10px 22px; font-size: 14px; color: var(--text-soft); }
  .status span { flex: 1; min-width: 0; }
  .question { margin: 0 14px 10px; padding: 10px 12px 10px 14px; border-radius: 12px; background: var(--bud-soft); color: var(--text); font-weight: 600; }
  .write { display: flex; align-items: flex-end; gap: 8px; margin: 0 14px 14px; padding: 6px 6px 6px 14px; border: 1px solid var(--text-faint); border-radius: 12px; }
  .write:focus-within { border-color: var(--leaf); }
  textarea { flex: 1; min-width: 0; max-height: 200px; overflow-y: auto; resize: none; border: 0; background: none; color: inherit; font: inherit; font-size: 15px; line-height: 1.45; padding: 6px 0; outline: none; box-shadow: none; }
  .write button { padding: 7px 16px; border-radius: 8px; font-weight: 500; }
  .mic { display: grid; place-items: center; width: 36px; height: 34px; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--text-soft); }
  .mic:hover { background: var(--hover); color: var(--text); }
  .mic.on { background: var(--bud-soft); color: var(--bud); }
  .listening { color: var(--text); }
  .status .mic-dot { flex: none; width: 9px; height: 9px; border-radius: 50%; background: var(--bud); animation: pulse 1s ease-in-out infinite alternate; }
  @keyframes pulse { from { opacity: 1; } to { opacity: 0.35; } }
  @media (prefers-reduced-motion: reduce) { .mic-dot { animation: none; } }
  .closed { padding: 14px; border-top: 1px solid var(--line); display: flex; flex-direction: column; align-items: center; gap: 10px; }
</style>
