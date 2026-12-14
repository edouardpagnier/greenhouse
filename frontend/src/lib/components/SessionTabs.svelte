<!-- The Claude sessions of a topic, one tab each, when it has several. A tab is
     named after the user's first message in it, and shows whether Claude works,
     waits or finished there. -->
<script lang="ts">
  import { TerminalService, type TopicView } from '../api'
  import { sessions } from '../sessions.svelte'
  import { terminals } from '../terminals.svelte'

  let { topic }: { topic: TopicView } = $props()

  const list = $derived(sessions.of(topic))
  const shown = $derived(sessions.shown(topic))
  let titles = $state<Record<string, string>>({})
  /** The session whose close waits for a confirmation, as Claude is busy there. */
  let closing = $state('')
  let error = $state('')

  // Titles come once the user said something: asked again when a state changes.
  const key = $derived(topic.id + ' ' + list.map((s) => s.id + s.claudeState).join(' '))
  $effect(() => {
    const id = topic.id
    void key
    TerminalService.Sessions(id)
      .then((all) => {
        if (id !== topic.id) return
        titles = Object.fromEntries((all ?? []).map((s) => [s.id, s.title]))
      })
      .catch(() => {})
  })

  const label = (id: string, i: number) => titles[id] || `Session ${i + 1}`
  const states: Record<string, string> = { running: 'Claude is working', waiting_input: 'Claude waits for you', done_unread: 'Claude finished' }

  async function close(id: string) {
    const s = list.find((s) => s.id === id)
    if (closing !== id && (s?.claudeState === 'running' || s?.claudeState === 'waiting_input' || terminals.get(id).running)) {
      closing = id
      return
    }
    closing = ''
    error = ''
    try {
      await TerminalService.Close(id)
      sessions.closed(topic.id, id)
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
  }
</script>

<div class="tabs" role="tablist" aria-label="Sessions">
  {#each list as s, i (s.id)}
    <div class="tab" class:shown={s.id === shown}>
      <button role="tab" aria-selected={s.id === shown} title={label(s.id, i)} onclick={() => sessions.show(topic.id, s.id)}>
        {#if states[s.claudeState]}<span class="dot {s.claudeState}" title={states[s.claudeState]} aria-label={states[s.claudeState]}></span>{/if}
        <span class="name">{label(s.id, i)}</span>
      </button>
      {#if closing === s.id}
        <span class="confirm">Claude stops.</span>
        <button class="yes" onclick={() => close(s.id)}>Close</button>
        <button class="close" aria-label="Keep {label(s.id, i)}" onclick={() => (closing = '')}>Keep</button>
      {:else}
        <button class="close x" aria-label="Close {label(s.id, i)}" title="Close this session. Claude Code keeps the conversation." onclick={() => close(s.id)}>×</button>
      {/if}
    </div>
  {/each}
  {#if error}<span class="error" role="alert">{error}</span>{/if}
</div>

<style>
  .tabs { display: flex; align-items: center; gap: 4px; padding: 0 16px 6px 20px; overflow-x: auto; scrollbar-width: none; }
  .tab { display: flex; align-items: center; min-width: 0; max-width: 240px; flex-shrink: 0; border-radius: 8px; background: var(--cell); }
  .tab.shown { background: #fff; color: #10231a; }
  .tab button { border: 0; background: none; color: inherit; }
  [role='tab'] { display: flex; align-items: center; gap: 6px; min-width: 0; padding: 4px 4px 4px 10px; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 180px; }
  .x { padding: 2px 8px; opacity: 0.55; }
  .x:hover, .tab.shown .x { opacity: 1; }
  .confirm { padding: 0 2px 0 6px; font-size: 12px; white-space: nowrap; }
  .yes, .close:not(.x) { padding: 2px 8px; font-size: 12px; font-weight: 600; }
  .dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; }
  .dot.running { background: var(--leaf-line); animation: pulse 1.4s ease-in-out infinite; }
  .dot.waiting_input { background: var(--bud); }
  .dot.done_unread { border: 2px solid var(--bud); }
  @keyframes pulse { 50% { opacity: 0.35; } }
  @media (prefers-reduced-motion: reduce) { .dot.running { animation: none; } }
  .error { color: var(--sun); font-size: 12px; }
</style>
