<!-- The gardener's window, opened from anywhere by the global shortcut. The
     microphone starts at once: the user speaks, then presses the shortcut again
     or Enter. Typing works too. The gardener acts, says what it did, and its
     changes can be undone. Escape closes. -->
<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { Events, Window } from '@wailsio/runtime'
  import {
    AppService, DictationService, GardenerService, EVENT_GARDENER_SHORTCUT, EVENT_GARDENER_SHOWN, type GardenerReply,
  } from '../lib/api'
  import { grow } from '../lib/grow'

  type Phase = 'idle' | 'listening' | 'hearing' | 'thinking' | 'reply'
  let phase = $state<Phase>('idle')
  let text = $state('')
  let asked = $state('')
  let reply = $state<GardenerReply>()
  let error = $state('')
  let busy = $state(false)
  let field = $state<HTMLTextAreaElement>()
  let box = $state<HTMLDivElement>()

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e))

  function reset() {
    reply = undefined
    error = ''
    text = ''
    asked = ''
    phase = 'idle'
  }

  async function listen() {
    reset()
    try {
      await DictationService.Start()
      phase = 'listening'
    } catch (e) {
      error = `The microphone is off: ${message(e)}. Type instead.`
    }
    await tick()
    field?.focus()
  }

  async function send() {
    if (phase === 'thinking' || phase === 'hearing') return
    let request = text.trim()
    if (phase === 'listening') {
      phase = 'hearing'
      try {
        request = [request, (await DictationService.Stop()).trim()].filter(Boolean).join(' ')
      } catch (e) {
        error = message(e)
        phase = 'idle'
        return
      }
    }
    if (!request) {
      phase = 'idle'
      error = 'Nothing was heard.'
      return
    }
    asked = request
    text = ''
    error = ''
    phase = 'thinking'
    try {
      reply = await GardenerService.Ask(request)
      phase = 'reply'
    } catch (e) {
      error = message(e)
      text = request // nothing is lost
      phase = 'idle'
    }
  }

  function close() {
    if (phase === 'listening') DictationService.Cancel()
    if (phase !== 'thinking') reset()
    void AppService.HideGardener()
  }

  /** Typing while listening: the keyboard wins. */
  function oninput() {
    if (phase === 'listening') {
      DictationService.Cancel()
      phase = 'idle'
    }
    if (phase === 'reply') phase = 'idle'
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      void send()
    }
  }

  async function act(call: () => Promise<GardenerReply | null>) {
    busy = true
    error = ''
    try {
      reply = (await call()) ?? reply
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  onMount(() => {
    const offShown = Events.On(EVENT_GARDENER_SHOWN, (ev: { data: boolean }) => {
      if (phase === 'thinking') return // the answer is on its way
      if (ev.data) void listen()
      else {
        reset()
        void tick().then(() => field?.focus())
      }
    })
    const offShortcut = Events.On(EVENT_GARDENER_SHORTCUT, () => {
      if (phase === 'listening' || (phase === 'idle' && text.trim())) void send()
      else if (phase === 'idle' || phase === 'reply') void listen()
    })
    const onEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        close()
      }
    }
    window.addEventListener('keydown', onEscape)
    return () => {
      offShown()
      offShortcut()
      window.removeEventListener('keydown', onEscape)
    }
  })

  // The window fits what it shows.
  $effect(() => {
    void phase
    void reply
    void error
    void text
    void tick().then(() => {
      if (box) void Window.SetSize(560, Math.min(560, Math.max(150, Math.ceil(box.scrollHeight) + 2))).catch(() => {})
    })
  })

  const undoable = $derived(!!reply && !reply.undone && (reply.changes ?? []).some((c) => c.undoable))
</script>

<div class="gardener drag" bind:this={box}>
  <div class="head">
    <strong>Gardener</strong>
    {#if phase === 'listening'}<span class="live"><span class="dot"></span>Listening</span>{/if}
    <span class="spacer"></span>
    <button class="ghost close" onclick={close} aria-label="Close">Esc</button>
  </div>
  <textarea
    rows="1"
    bind:this={field}
    bind:value={text}
    use:grow={text}
    {oninput}
    {onkeydown}
    disabled={phase === 'thinking' || phase === 'hearing'}
    aria-label="Ask the gardener"
    placeholder={phase === 'listening' ? 'Speak, then press the shortcut or Enter…' : 'Plant a topic, move a due date, ask where something stands…'}
  ></textarea>

  {#if phase === 'hearing'}
    <p class="muted">Writing down what you said…</p>
  {:else if phase === 'thinking'}
    <p class="asked">“{asked}”</p>
    <p class="muted">The gardener is on it…</p>
  {:else if phase === 'reply' && reply}
    <p class="asked">“{asked}”</p>
    {#if reply.text}<p class="said">{reply.text}</p>{/if}
    {#if reply.changes?.length}
      <ul class:undone={reply.undone}>
        {#each reply.changes as c, i (i)}<li>{c.text}</li>{/each}
      </ul>
    {/if}
    {#each reply.harvest ?? [] as h (h.topicId)}
      <div class="harvest">
        <span>Harvest “{h.title}”?</span>
        <button class="primary" disabled={busy} onclick={() => act(() => GardenerService.Harvest(reply!.id, h.topicId))}>Harvest</button>
      </div>
    {/each}
    <div class="actions">
      {#if reply.undone}<span class="muted">Undone.</span>{/if}
      {#if undoable}<button disabled={busy} onclick={() => act(() => GardenerService.Undo(reply!.id))}>Undo</button>{/if}
    </div>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <p class="faint hint">Enter or the shortcut to send · Esc to close</p>
</div>

<style>
  .gardener {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px 16px 10px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: 12px;
    min-height: 100vh;
  }
  .head { display: flex; align-items: center; gap: 10px; font-size: 13px; }
  .spacer { flex: 1; }
  .close { padding: 1px 8px; font-size: 11px; }
  .live { display: inline-flex; align-items: center; gap: 6px; color: var(--bud); font-size: 12px; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--bud); animation: pulse 1.2s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  @media (prefers-reduced-motion: reduce) { .dot { animation: none; } }
  textarea { font-size: 17px; padding: 7px 10px; resize: none; overflow: hidden; width: 100%; }
  p { margin: 0; }
  .asked { color: var(--text-faint); font-size: 13px; }
  .said { font-size: 15px; user-select: text; -webkit-user-select: text; }
  ul { margin: 0; padding-left: 18px; font-size: 13px; }
  ul.undone { text-decoration: line-through; opacity: 0.6; }
  .harvest { display: flex; align-items: center; gap: 10px; }
  .harvest span { flex: 1; }
  .actions { display: flex; align-items: center; justify-content: flex-end; gap: 8px; }
  .actions:empty { display: none; }
  .error { color: var(--sun); }
  .hint { font-size: 11px; }
</style>
