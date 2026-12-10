<!-- Seven days from today. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { isWeekend, weekOf, type Layout } from '../calendar'
  import { dayLabel } from '../format'
  import { drag, draggable } from '../drag.svelte'
  import { planner } from '../planner.svelte'
  import Flag from './Flag.svelte'
  import GreenhouseDot from './GreenhouseDot.svelte'
  import Loose from './Loose.svelte'
  import Plant from './Plant.svelte'

  let { plan, onopen }: { plan: Layout; onopen: (t: TopicView) => void } = $props()

  let days = $derived(
    weekOf(planner.today).map((day) => {
      const items = plan.days.get(day) ?? []
      const due = plan.due.get(day) ?? []
      const now = day === planner.today
      return { day, items, due, now, narrow: !now && isWeekend(day) && !items.length && !due.length }
    }),
  )
  let columns = $derived(
    days.map((d) => `minmax(0, ${d.now && d.items.length > 1 ? 2 : d.narrow ? 0.5 : 1}fr)`).join(' '),
  )
  const news = (t: TopicView) =>
    t.claudeState === 'waiting_input' ? 'Question' : t.claudeState === 'done_unread' ? 'Finished' : t.minutesReady ? 'Minutes' : ''
</script>

<div class="week" style:grid-template-columns={columns}>
  {#each days as d (d.day)}
    <section class:now={d.now} class:off={d.narrow} class:over={drag.over === d.day} data-drop={d.day} aria-label={dayLabel(d.day)}>
      <h2>
        {#if d.now}
          <button onclick={() => (planner.zoom = 'day')}>Today</button>
        {:else}
          {dayLabel(d.day).split(' ').slice(0, 2).join(' ')}
        {/if}
      </h2>
      <ul class:two={d.now && d.items.length > 1}>
        {#each d.items as t (t.id)}
          <li>
            <button class="card" use:draggable={t} onclick={() => onopen(t)} title={t.title}>
              <Plant topic={t} height={84} pot />
              <span class="title"><GreenhouseDot topic={t} /> {t.title}</span>
              {#if news(t)}<span class="news">{news(t)}</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
      {#if d.due.length}
        <div class="due">
          {#each d.due as t (t.id)}
            <Flag label="{t.title}, {t.dueDate < planner.today ? 'overdue' : 'due'}" text={t.title} onclick={() => onopen(t)} />
          {/each}
        </div>
      {/if}
    </section>
  {/each}
</div>
<Loose items={plan.loose} {onopen} />

<style>
  .week { flex: 1; min-height: 0; display: grid; gap: 6px; }
  section { min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 8px 5px; border: 1px solid var(--line); border-radius: 12px; background: var(--bg); }
  .off { background: var(--bg-sunken); }
  .now { background: var(--leaf-soft); border-color: var(--leaf-line); }
  .over { outline: 2px solid var(--leaf); outline-offset: -2px; background: var(--leaf-soft); }
  h2 { margin: 0 -4px 6px; font-size: 14px; font-weight: 600; text-align: center; white-space: nowrap; }
  .off h2 { font-size: 12px; line-height: 20px; }
  h2 button { padding: 0 6px; border: 0; background: none; color: var(--leaf); font-weight: 700; }
  h2 button:hover { background: none; text-decoration: underline; }
  ul { flex: 1; min-height: 0; margin: 0; padding: 0; overflow: auto; list-style: none; display: grid; align-content: start; gap: 8px 2px; grid-template-columns: minmax(0, 1fr); }
  .two { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .card { width: 100%; display: flex; flex-direction: column; align-items: center; padding: 4px 2px; border: 0; background: none; border-radius: 8px; cursor: grab; }
  .card:hover { background: var(--hover); }
  .title { margin-top: 5px; max-width: 100%; font-size: 14px; line-height: 1.2; font-weight: 600; text-align: center; overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; }
  .news { font-size: 12px; color: var(--bud); }
  .due { display: grid; gap: 4px; margin-top: 6px; padding: 7px 3px 0; border-top: 1px solid var(--line); }
  .due :global(.flag span) { white-space: normal; }
  .now .due { border-color: var(--leaf-line); }
  @media (max-width: 900px) {
    h2, .off h2 { white-space: normal; font-size: 12px; line-height: 16px; }
    .title { font-size: 12px; }
  }
</style>
