<!-- What is further away than the zoom of the home screen. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { needsDay, type Section } from '../calendar'
  import { dayLabel } from '../format'
  import { drag, draggable } from '../drag.svelte'
  import { planner } from '../planner.svelte'
  import GreenhouseDot from './GreenhouseDot.svelte'
  import Plant from './Plant.svelte'

  let { sections, onopen }: { sections: Section[]; onopen: (t: TopicView) => void } = $props()

  function ask(t: TopicView, e: MouseEvent & { currentTarget: HTMLElement }) {
    const { left, width, top } = e.currentTarget.getBoundingClientRect()
    planner.drop(t, t.horizon, left + width / 2, top)
  }
  const when = (t: TopicView) => (t.next ? dayLabel(t.next) : t.wilting ? 'wilting' : '')
</script>

<div class="sections">
  {#each sections as s (s.title)}
    <section data-drop={s.drop || undefined} class:over={s.drop && drag.over === s.drop} aria-label={s.title}>
      <h2>{s.title}</h2>
      <ul>
        {#each s.topics as t (t.id)}
          <li class="cell" use:draggable={t}>
            <button class="topic" onclick={() => onopen(t)} title={t.title}>
              <Plant topic={t} height={50} />
              <span class="title"><GreenhouseDot topic={t} /> {t.title}</span>
              {#if when(t)}<span class="when">{when(t)}</span>{/if}
            </button>
            {#if needsDay(t)}
              <button class="choose" onclick={(e) => ask(t, e)} aria-label="Choose a day for {t.title}">Choose a day</button>
            {/if}
          </li>
        {:else}
          <li class="empty">Nothing here.</li>
        {/each}
      </ul>
    </section>
  {/each}
</div>

<style>
  .sections { flex: 1; min-height: 0; margin: 0 -6px; overflow: auto; }
  section { padding: 6px 6px 10px; border-radius: 12px; }
  .over { background: var(--cell); outline: 2px solid var(--tray-soft); outline-offset: -2px; }
  h2 { margin: 0 0 7px; font-size: 15px; font-weight: 600; }
  ul { margin: 0; padding: 0; list-style: none; display: grid; grid-template-columns: repeat(auto-fill, minmax(86px, 1fr)); gap: 7px; }
  .cell { display: flex; flex-direction: column; border-radius: 10px; background: var(--cell); cursor: grab; }
  .cell:hover { background: var(--cell-hover); }
  .topic { width: 100%; flex: 1; display: flex; flex-direction: column; align-items: center; gap: 4px; padding: 8px 4px; border: 0; border-radius: 10px; background: none; color: inherit; text-align: center; cursor: grab; }
  .topic:hover { background: none; }
  .choose { margin: 0 5px 6px; padding: 2px; border: 1px solid var(--tray-soft); border-radius: 7px; background: none; color: inherit; font-size: 12px; }
  .choose:hover { background: var(--tray); }
  .title { max-width: 100%; line-height: 1.2; overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; }
  .when, .empty { font-size: 12px; color: var(--tray-soft); }
  .empty { grid-column: 1 / -1; }
</style>
