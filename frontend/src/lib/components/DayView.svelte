<!-- The topics of the day, and what each one waits for. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dayLabel, dueLabel, horizonLabel } from '../format'
  import type { Layout } from '../calendar'
  import { drag, draggable } from '../drag.svelte'
  import { planner } from '../planner.svelte'
  import { topics } from '../topics.svelte'
  import Flag from './Flag.svelte'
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

  function why(t: TopicView): { text: string; action?: string } {
    if (t.claudeState === 'waiting_input') return { text: 'Claude has a question', action: 'Answer' }
    if (t.claudeState === 'done_unread') return { text: 'Claude has finished', action: 'See' }
    if (t.minutesReady) return { text: 'Minutes to read', action: 'Read' }
    if (t.claudeState === 'running') return { text: 'Claude is working' }
    if (t.next) return { text: `Planned for ${dayLabel(t.next)}, back before that` }
    return { text: t.late ? 'Left from an earlier day' : 'Planned for today' }
  }
</script>

<ul data-drop={planner.today} class:over={drag.over === planner.today}>
  {#each plan.today as t (t.id)}
    {@const w = why(t)}
    <li>
      <div class="topic" use:draggable={t}>
        <span class="plant"><Plant topic={t} height={96} pot /></span>
        <div class="info">
          <button class="title" onclick={() => onopen(t)}>{t.title}</button>
          <p class:hot={w.action}><GreenhouseDot topic={t} /> {w.text}</p>
          {#if t.dueDate}<Flag label={dueLabel(t.dueDate)} />{/if}
        </div>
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
        <div class="info">
          <button class="title" onclick={() => onopen(t)}>{t.title}</button>
          <p>{t.status === 'harvested' ? 'Harvested' : `Next: ${t.next ? dayLabel(t.next) : horizonLabel(t.horizon)}`}</p>
        </div>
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
  .topic { flex: 1 1 260px; min-width: 0; display: flex; align-items: center; gap: 12px; cursor: grab; }
  .dealt .topic { cursor: default; }
  .plant { flex: 0 0 80px; display: flex; justify-content: center; }
  .info { min-width: 0; }
  .title { max-width: 100%; padding: 0; border: 0; background: none; font-size: 19px; line-height: 1.2; font-weight: 600; text-align: left; overflow-wrap: anywhere; }
  .title:hover { background: none; text-decoration: underline; }
  p { display: flex; align-items: center; gap: 6px; margin: 3px 0; color: var(--text-soft); font-size: 14px; }
  .hot { color: var(--bud); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .actions > button { padding: 6px 12px; }
  .answer { background: var(--bud); border-color: var(--bud); color: var(--bg); font-weight: 600; }
  .answer:hover { background: var(--bud); filter: brightness(1.08); }
  .dealt .plant, .dealt .info { opacity: .65; }
  .dealt .title { font-size: 16px; }
  .empty { justify-content: flex-start; padding: 40px 0; color: var(--text-soft); font-size: 16px; }
</style>
