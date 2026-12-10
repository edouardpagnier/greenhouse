<!-- Asks when a topic comes back, where it was dropped. Every topic left for
     later gets a day: without one it would never come back by itself. -->
<script lang="ts">
  import { addDays, daysAhead, isWeekend, weeksAhead } from '../calendar'
  import { dayLabel } from '../format'
  import { planner, type Question } from '../planner.svelte'

  let { question }: { question: Question } = $props()

  let picked = $state('')
  let box: HTMLElement
  const close = () => (planner.asking = undefined)
  const label = (day: string) => (day === addDays(planner.today, 1) ? 'Tomorrow' : dayLabel(day))

  $effect(() => {
    const before = document.activeElement
    box.querySelector('button')?.focus()
    return () => {
      if (before instanceof HTMLElement && before.isConnected) before.focus()
    }
  })

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Escape') return
    e.preventDefault()
    close()
  }
</script>

<svelte:window onkeydown={keys} onpointerdown={(e) => { if (!box.contains(e.target as Node)) close() }} />

<div bind:this={box} class="ask" role="dialog" aria-label="When will you work on it?" style:--x="{question.x}px" style:--y="{question.y}px">
  <p><strong>{question.topic.title}</strong> When will you work on it?</p>
  <div class="days">
    {#if question.period === 'week'}
      {#each daysAhead(planner.today) as day (day)}
        <button class:off={isWeekend(day)} onclick={() => planner.answer(day)}>{label(day)}</button>
      {/each}
    {:else}
      {#each weeksAhead(planner.today) as day, i (day)}
        <button onclick={() => planner.answer(day)}>In {i + 1} {i ? 'weeks' : 'week'} <small>{dayLabel(day)}</small></button>
      {/each}
    {/if}
  </div>
  <form onsubmit={(e) => { e.preventDefault(); if (picked) planner.answer(picked) }}>
    <input type="date" bind:value={picked} min={addDays(planner.today, 1)} aria-label="Another day" />
    <button type="submit" disabled={!picked}>Set</button>
    <button type="button" class="ghost" onclick={close}>Cancel</button>
  </form>
</div>

<style>
  .ask { position: fixed; z-index: 9; width: 270px; left: clamp(8px, calc(var(--x) - 135px), calc(100vw - 278px)); top: clamp(8px, calc(var(--y) - 40px), calc(100vh - 290px)); padding: 12px; border: 1px solid var(--line); border-radius: 14px; background: var(--bg-elev); color: var(--text); box-shadow: 0 10px 34px #0005; }
  p { margin: 0 0 10px; }
  strong { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 16px; }
  .days { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
  .days button { padding: 8px 6px; font-weight: 600; }
  .days button:hover { background: var(--leaf-soft); border-color: var(--leaf-line); }
  .off { color: var(--text-soft); background: var(--bg-sunken); }
  small { display: block; font-size: 12px; font-weight: 400; color: var(--text-soft); }
  form { display: flex; gap: 4px; margin-top: 10px; }
  input { flex: 1; min-width: 0; }
</style>
