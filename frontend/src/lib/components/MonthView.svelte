<!-- Five weeks, from the Monday of this one. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { isWeekend, monthOf, type Layout } from '../calendar'
  import { dayLabel, shortDate } from '../format'
  import { drag, draggable } from '../drag.svelte'
  import { planner } from '../planner.svelte'
  import Flag from './Flag.svelte'
  import Loose from './Loose.svelte'
  import Plant from './Plant.svelte'

  let { plan, onopen }: { plan: Layout; onopen: (t: TopicView) => void } = $props()

  /** What fits in a day; the rest is counted. */
  const MAX = 4
  let days = $derived(
    monthOf(planner.today).map((day, i) => ({
      day,
      items: plan.days.get(day) ?? [],
      due: plan.due.get(day) ?? [],
      now: day === planner.today,
      past: day < planner.today,
      label: day === planner.today ? 'Today' : i === 0 || day.endsWith('-01') ? shortDate(day) : String(Number(day.slice(8))),
    })),
  )
  const dueOf = (t: TopicView) => `${t.title}, ${t.dueDate < planner.today ? 'overdue' : 'due'}`
</script>

<div class="names" aria-hidden="true">
  {#each ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as d (d)}<span>{d}</span>{/each}
</div>
<ul class="month">
  {#each days as d (d.day)}
    {@const flagsAside = d.items.length > 0}
    <li
      class:now={d.now}
      class:off={d.past || isWeekend(d.day)}
      class:over={drag.over === d.day}
      data-drop={d.past ? undefined : d.day}
      aria-label={dayLabel(d.day)}
    >
      <div class="head">
        {#if d.now}
          <button class="today" onclick={() => (planner.zoom = 'day')}>Today</button>
        {:else}
          <span class="number">{d.label}</span>
        {/if}
        {#if flagsAside}
          <span class="flags">
            {#each d.due.slice(0, MAX) as t (t.id)}<Flag label={dueOf(t)} text="" onclick={() => onopen(t)} />{/each}
          </span>
        {/if}
      </div>
      {#if d.items.length === 1}
        {@const t = d.items[0]}
        <button class="one" use:draggable={t} onclick={() => onopen(t)} title={t.title}>
          <Plant topic={t} height={34} /><span>{t.title}</span>
        </button>
      {:else if d.items.length}
        <div class="many">
          {#each d.items.slice(0, MAX) as t (t.id)}
            <button use:draggable={t} onclick={() => onopen(t)} aria-label={t.title} title={t.title}><Plant topic={t} height={24} /></button>
          {/each}
          {#if d.items.length > MAX}
            <span class="more" title={d.items.slice(MAX).map((t) => t.title).join(', ')}>+{d.items.length - MAX}</span>
          {/if}
        </div>
      {:else}
        {#each d.due.slice(0, 2) as t (t.id)}<Flag label={dueOf(t)} text={t.title} onclick={() => onopen(t)} />{/each}
        {#if d.due.length > 2}<span class="more" title={d.due.slice(2).map((t) => t.title).join(', ')}>+{d.due.length - 2}</span>{/if}
      {/if}
    </li>
  {/each}
</ul>
<Loose items={plan.loose} {onopen} />

<style>
  .names, .month { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 4px; }
  .names { flex: none; margin-bottom: 3px; color: var(--text-soft); }
  .names span { padding-left: 7px; }
  .month { flex: 1; min-height: 0; margin: 0; padding: 0; grid-template-rows: repeat(5, minmax(66px, 1fr)); overflow: auto; list-style: none; }
  li { min-width: 0; min-height: 0; display: flex; flex-direction: column; gap: 3px; padding: 4px 6px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); overflow: hidden; }
  .off { background: var(--bg-sunken); }
  .now { background: var(--leaf-soft); border-color: var(--leaf-line); }
  .over { outline: 2px solid var(--leaf); outline-offset: -2px; background: var(--leaf-soft); }
  .head { display: flex; justify-content: space-between; min-height: 16px; font-size: 12px; line-height: 16px; }
  .number { color: var(--text-soft); }
  .flags { display: flex; gap: 2px; }
  button { border: 0; background: none; padding: 0; }
  .today { color: var(--leaf); font-weight: 700; }
  .one { display: flex; align-items: center; gap: 5px; min-width: 0; max-width: 100%; border-radius: 6px; font-size: 13px; line-height: 1.15; font-weight: 600; text-align: left; cursor: grab; }
  .one span { min-width: 0; overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
  .many { display: flex; flex-wrap: wrap; align-items: center; gap: 1px; }
  .many button { border-radius: 6px; cursor: grab; }
  .one:hover, .many button:hover { background: var(--hover); }
  .more { font-size: 12px; color: var(--text-soft); }
  @media (max-width: 900px) {
    .one span { display: none; }
  }
</style>
