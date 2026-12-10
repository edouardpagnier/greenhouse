<!-- The review of the day: one decision for each topic that needs one. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import type { TopicView } from '../api'
  import { ago, dueLabel, HORIZONS } from '../format'
  import { review, type Choice } from '../review.svelte'
  import { topics } from '../topics.svelte'
  import Plant from './Plant.svelte'

  let { onopen, onclose }: { onopen: (t: TopicView) => void; onclose: () => void } = $props()

  let postponing = $state('')

  onMount(() => void review.load())

  // A topic may have been deleted meanwhile.
  let rows = $derived(
    review.items.flatMap((i) => {
      const topic = topics.byId(i.topicId)
      return topic ? [{ topic, reasons: (i.reasons ?? []) as string[], choice: review.decided[topic.id] }] : []
    }),
  )
  let left = $derived(rows.filter((r) => !r.choice).length)
  let today = $derived(rows.filter((r) => r.choice === 'today').length)

  const LATER: { id: Choice; label: string }[] = [
    { id: 'tomorrow', label: 'Tomorrow' },
    ...HORIZONS.filter((h) => h.id !== 'today').map((h) => ({ id: h.id as Choice, label: h.label })),
  ]
  const DECIDED: Record<Choice, string> = {
    today: 'Today', tomorrow: 'Rests until tomorrow', week: 'This week', month: 'This month', someday: 'Someday', harvest: 'Harvested',
  }

  function why(reason: string, t: TopicView): string {
    switch (reason) {
      case 'waiting': return 'Claude is waiting for you'
      case 'finished': return 'Claude has finished'
      case 'minutes': return 'minutes to read'
      case 'awake': return 'its rest is over'
      case 'planned': return 'was planned for today'
      case 'wilting': return `left aside, tended ${ago(t.lastUserActivityAt)}`
      default: return dueLabel(t.dueDate)
    }
  }
  const tone = (reason: string) =>
    ['waiting', 'finished', 'minutes'].includes(reason) ? 'bud' : ['overdue', 'due_today'].includes(reason) ? 'sun' : ''

  async function decide(t: TopicView, choice: Choice) {
    postponing = ''
    await review.decide(t, choice)
  }
</script>

<div class="review">
  <header class="drag">
    <h2>{new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' })}</h2>
    <p class="muted">
      {#if !review.loaded}&nbsp;{:else if !rows.length}Nothing needs a decision. Enjoy the garden.
      {:else if left}{left} {left === 1 ? 'topic needs' : 'topics need'} a decision.
      {:else}All done{today ? `, with ${today} for today` : ''}.{/if}
    </p>
  </header>
  {#if review.error}<p class="error" role="alert">{review.error}</p>{/if}
  <ul>
    {#each rows as { topic: t, reasons, choice } (t.id)}
      <li class:decided={choice}>
        <Plant topic={t} height={36} />
        <div class="info">
          <button class="ghost title" onclick={() => onopen(t)}>{t.title}</button>
          <div class="why">
            {#each reasons as r (r)}<span class="chip {tone(r)}">{why(r, t)}</span>{/each}
            {#if topics.greenhouses.length > 1}<span class="faint">{topics.greenhouse(t.greenhouseId)?.name}</span>{/if}
          </div>
        </div>
        <div class="choices" role="group" aria-label={t.title}>
          {#if choice}
            <span class="muted">{DECIDED[choice]}</span>
            <button class="ghost" onclick={() => review.undo(t)}>Undo</button>
          {:else if postponing === t.id}
            {#each LATER as l (l.id)}<button onclick={() => decide(t, l.id)}>{l.label}</button>{/each}
            <button class="ghost" onclick={() => (postponing = '')}>Cancel</button>
          {:else}
            <button onclick={() => decide(t, 'today')}>Today</button>
            <button onclick={() => (postponing = t.id)}>Later…</button>
            <button onclick={() => decide(t, 'harvest')}>Harvest</button>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
  <footer>
    <button class:primary={!left} onclick={onclose}>{left ? 'Leave the rest' : 'Go to the greenhouse'}</button>
  </footer>
</div>

<style>
  .review { display: flex; flex-direction: column; height: 100%; padding: 22px 20px 16px; }
  h2 { margin: 0; font-size: 19px; }
  header p { margin: 2px 0 12px; }
  ul { flex: 1; list-style: none; margin: 0; padding: 2px; overflow: auto; }
  li { display: flex; align-items: center; gap: 10px; min-height: 58px; padding: 6px 0; border-bottom: 1px solid var(--line); }
  .decided .info, .decided > :global(svg) { opacity: .5; }
  .info { flex: 1; min-width: 0; }
  .title { max-width: 100%; margin-left: -10px; padding-top: 0; padding-bottom: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .why { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 6px; margin-top: 2px; }
  .choices { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 6px; }
  footer { display: flex; justify-content: flex-end; padding-top: 12px; }
  .error { margin: 0 0 8px; color: var(--sun); }
</style>
