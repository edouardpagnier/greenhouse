<!-- The topics of the day, and what each one waits for. The plant is the handle
     to drag a topic; everything next to it opens it. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dayLabel, dueLabel, horizonLabel, reason } from '../format'
  import type { Layout } from '../calendar'
  import { drag, draggable } from '../drag.svelte'
  import { planner } from '../planner.svelte'
  import { topics } from '../topics.svelte'
  import Flag from './Flag.svelte'
  import CuttingLine from './CuttingLine.svelte'
  import GreenhouseDot from './GreenhouseDot.svelte'
  import NextField from './NextField.svelte'
  import Plant from './Plant.svelte'

  let { plan, onopen }: { plan: Layout; onopen: (t: TopicView, minutes?: boolean) => void } = $props()

  // Topics dealt with stay below the others, until the next day.
  let dealt = $derived(
    Object.keys(planner.decided).flatMap((id) => {
      const t = topics.byId(id)
      const shown = t && (topics.current === '' || t.greenhouseId === topics.current)
      return shown && !plan.today.includes(t) ? [t] : []
    }),
  )
</script>

<ul data-drop={planner.today} class:over={drag.over === planner.today}>
  {#each plan.today as t (t.id)}
    {@const w = reason(t)}
    <li>
      <div class="topic">
        <span class="plant handle" use:draggable={t} title="Drag it to another day"><Plant topic={t} height={96} pot /></span>
        <button class="info" onclick={() => onopen(t)}>
          <span class="title">{t.title}</span>
          <span class="why" class:hot={w.action}><GreenhouseDot topic={t} /> {w.text}</span>
          {#if t.cutting}<CuttingLine topic={t} />{/if}
          {#if t.dueDate}<Flag label={dueLabel(t.dueDate)} />{/if}
        </button>
      </div>
      <div class="actions">
        {#if w.action}<button class="answer" onclick={() => onopen(t, w.action === 'Read')}>{w.action}</button>{/if}
        <button onclick={() => planner.done(t)}>Done for today</button>
        <button class="ghost" onclick={() => planner.harvest(t)} title="It is finished: to the herbarium">Harvest</button>
      </div>
    </li>
  {/each}
  {#each dealt as t (t.id)}
    <li class="dealt">
      <div class="topic">
        <span class="plant"><Plant topic={t} height={56} pot /></span>
        <button class="info" onclick={() => onopen(t)}>
          <span class="title">{t.title}</span>
          <span class="why">{t.status === 'harvested' ? 'Harvested' : `Next: ${t.next ? dayLabel(t.next) : horizonLabel(t.horizon)}`}</span>
        </button>
      </div>
      <div class="actions">
        {#if t.status === 'active'}<NextField topic={t} onplan={(next) => planner.change(t, next)} />{/if}
        <button class="ghost" onclick={() => planner.undo(t)}>Undo</button>
      </div>
    </li>
  {/each}
  {#if !plan.today.length && !dealt.length}
    <li class="empty">
      {topics.visible.length ? 'Nothing is planned for today. Drag a plant here, or enjoy the garden.' : 'Plant a topic below to start this greenhouse.'}
    </li>
  {/if}
</ul>

<style>
  ul { flex: 1; min-height: 0; margin: 0 -10px; padding: 0 10px; overflow: auto; list-style: none; border-radius: 12px; }
  ul.over { background: var(--leaf-soft); }
  li { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 6px 14px; padding: 8px 0; border-bottom: 1px solid var(--line); }
  li:last-child { border-bottom: 0; }
  .topic { flex: 1 1 260px; min-width: 0; display: flex; gap: 8px; }
  .plant { flex: 0 0 84px; display: flex; justify-content: center; align-items: center; border-radius: 10px; }
  .handle { cursor: grab; }
  .handle:hover, .info:hover { background: var(--hover); }
  .info { flex: 1; min-width: 0; display: flex; flex-direction: column; justify-content: center; align-items: flex-start; padding: 6px 12px; border: 0; border-radius: 10px; background: none; text-align: left; cursor: pointer; }
  .title { max-width: 100%; font-size: 19px; line-height: 1.2; font-weight: 600; overflow-wrap: anywhere; }
  .why { display: flex; align-items: center; gap: 6px; margin: 3px 0; color: var(--text-soft); font-size: 14px; }
  .hot { color: var(--bud); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .actions > button { padding: 6px 12px; }
  .answer { background: var(--bud); border-color: var(--bud); color: var(--bg); font-weight: 600; }
  .answer:hover { background: var(--bud); filter: brightness(1.08); }
  .dealt .plant, .dealt .info { opacity: .65; }
  .dealt .title { font-size: 16px; }
  .empty { justify-content: flex-start; padding: 40px 0; color: var(--text-soft); font-size: 16px; }
</style>
