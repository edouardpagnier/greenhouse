<!-- The whole greenhouse: one shelf per horizon, most urgent plants first. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { groupByHorizon } from '../format'
  import GreenhouseDot from './GreenhouseDot.svelte'
  import Plant from './Plant.svelte'
  import TopicChip from './TopicChip.svelte'

  let { items, onselect }: { items: TopicView[]; onselect: (id: string) => void } = $props()

  let shelves = $derived(groupByHorizon(items))
</script>

<div class="greenhouse">
  <div class="top drag"></div>
  {#each shelves as shelf (shelf.id)}
    <section>
      <h3>{shelf.label}</h3>
      <ul>
        {#each shelf.topics as t (t.id)}
          <li>
            <button onclick={() => onselect(t.id)} title={t.title}>
              <Plant topic={t} height={140} pot />
              <span class="title"><GreenhouseDot topic={t} /> {t.title}</span>
              <span class="state"><TopicChip topic={t} /></span>
            </button>
          </li>
        {/each}
      </ul>
    </section>
  {/each}
</div>

<style>
  .greenhouse { height: 100%; overflow: auto; padding: 0 20px 20px; }
  .top { height: 30px; }
  section { margin-bottom: 18px; }
  h3 {
    margin: 0 0 4px;
    padding: 0 8px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: .04em;
    text-transform: uppercase;
    color: var(--text-soft);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(136px, 1fr));
    gap: 8px;
  }
  button {
    position: relative;
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    border-color: transparent;
    background: transparent;
    border-radius: var(--radius);
    padding: 6px 8px 8px;
  }
  button:hover { background: var(--bg-elev); border-color: var(--line); }
  /* The shelf the pots stand on. */
  button::before {
    content: '';
    position: absolute;
    left: -5px;
    right: -5px;
    top: 146px;
    height: 3px;
    background: var(--line);
  }
  .title {
    margin-top: 10px;
    max-width: 100%;
    text-align: center;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .state { min-height: 20px; margin-top: 2px; }
</style>
