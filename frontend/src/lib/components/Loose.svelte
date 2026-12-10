<!-- Topics of the period on screen that have no day yet. They need one. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { horizonLabel } from '../format'
  import { draggable } from '../drag.svelte'
  import Plant from './Plant.svelte'

  let { items, onopen }: { items: TopicView[]; onopen: (t: TopicView) => void } = $props()
</script>

{#if items.length}
  <section aria-label="No day yet">
    <h2>No day yet<small>Drag them to a day</small></h2>
    <ul>
      {#each items as t (t.id)}
        <li>
          <button use:draggable={t} onclick={() => onopen(t)}>
            <Plant topic={t} height={40} />
            <span class="title">{t.title}<small>{horizonLabel(t.horizon)}</small></span>
          </button>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section { flex: none; display: flex; align-items: center; gap: 16px; min-height: 58px; margin-top: 10px; padding: 4px 14px; border-radius: 12px; background: var(--pale); }
  h2 { flex: none; margin: 0; font-size: 14px; font-weight: 600; }
  ul { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; margin: 0; padding: 0; overflow-x: auto; list-style: none; }
  li { flex: none; }
  button { display: flex; align-items: center; gap: 8px; padding: 4px 8px; border: 0; background: none; text-align: left; cursor: grab; }
  button:hover { background: var(--hover); }
  .title { max-width: 180px; font-weight: 600; line-height: 1.2; }
  small { display: block; font-size: 12px; font-weight: 400; color: var(--text-soft); }
</style>
