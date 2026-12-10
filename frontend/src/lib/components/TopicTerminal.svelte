<!-- The topic's Claude Code terminal. The xterm view itself lives in
     terminals.svelte.ts and survives topic switches. -->
<script lang="ts">
  import { terminals } from '../terminals.svelte'

  let { topicId, hasSession }: { topicId: string; hasSession: boolean } = $props()

  let container: HTMLDivElement
  let term = $derived(terminals.get(topicId))

  $effect(() => {
    const t = term
    t.mount(container)
    void t.sync().then(() => {
      if (t.running) t.focus()
    })
    const ro = new ResizeObserver(() => t.fit())
    ro.observe(container)
    return () => {
      ro.disconnect()
      t.element.remove()
    }
  })

  const startLabel = $derived(term.started || hasSession ? 'Resume Claude session' : 'Start Claude')
</script>

<div class="terminal">
  <div class="bar">
    <span class="faint">Claude Code</span>
    {#if term.running}
      <span class="chip leaf">running</span>
      <span class="spacer"></span>
      <button class="ghost" onclick={() => term.stop()} disabled={term.busy} title="End the Claude Code process. The conversation can be resumed.">
        End session
      </button>
    {:else}
      <span class="spacer"></span>
    {/if}
  </div>
  <div class="screen">
    <div class="host" bind:this={container}></div>
    {#if !term.running}
      <div class="overlay">
        {#if term.started}
          <p class="muted">The session ended{term.exitCode > 0 && term.exitCode !== 129 ? ` (exit ${term.exitCode})` : ''}. The conversation is kept.</p>
        {/if}
        <button class="primary" onclick={() => term.start()} disabled={term.busy}>
          {term.busy ? 'Starting…' : startLabel}
        </button>
        {#if term.error}<p class="error">{term.error}</p>{/if}
      </div>
    {/if}
  </div>
</div>

<style>
  .terminal {
    flex: 1;
    min-height: 160px;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    overflow: hidden;
    background: #f3f7f4;
  }
  @media (prefers-color-scheme: dark) {
    .terminal { background: #0b130e; }
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px 4px 12px;
    border-bottom: 1px solid var(--line);
    background: var(--bg-sunken);
    min-height: 32px;
  }
  .spacer { flex: 1; }
  .screen { flex: 1; position: relative; min-height: 0; }
  .host { position: absolute; inset: 6px 0 0 10px; }
  .screen :global(.xterm-host) { height: 100%; width: 100%; }
  .screen :global(.xterm) { height: 100%; }
  .overlay {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    background: color-mix(in srgb, var(--bg) 70%, transparent);
    z-index: 5;
  }
  .overlay p { margin: 0; }
  .error { color: var(--sun); max-width: 80%; text-align: center; user-select: text; -webkit-user-select: text; }
</style>
