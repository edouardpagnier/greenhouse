<!-- Which greenhouse is on screen: one of them, or all. -->
<script lang="ts">
  import { topics } from '../topics.svelte'

  let { onedit, onchosen }: { onedit?: () => void; onchosen?: () => void } = $props()

  let withBud = $derived(new Set(topics.active.filter((t) => t.bud).map((t) => t.greenhouseId)))

  function choose(id: string) {
    void topics.choose(id)
    onchosen?.()
  }
</script>

{#if topics.greenhouses.length > 1 || onedit}
  <div class="switcher" role="group" aria-label="Greenhouses">
    {#if topics.greenhouses.length > 1}
      <button class:active={topics.current === ''} aria-pressed={topics.current === ''} onclick={() => choose('')}>All</button>
      {#each topics.greenhouses as g (g.id)}
        <button class:active={topics.current === g.id} aria-pressed={topics.current === g.id} onclick={() => choose(g.id)}>
          <span class="dot {g.color}"></span><span class="name">{g.name}</span>
          {#if withBud.has(g.id)}<span class="waiting" title="Claude has something for you here"></span>{/if}
        </button>
      {/each}
    {/if}
    {#if onedit}
      <button class="edit" onclick={onedit} title="Add or edit greenhouses">
        {topics.greenhouses.length > 1 ? 'Edit' : 'Add a greenhouse'}
      </button>
    {/if}
  </div>
{/if}

<style>
  .switcher { display: flex; flex-wrap: wrap; gap: 4px; }
  button {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 100%;
    padding: 2px 9px;
    border-color: transparent;
    border-radius: 999px;
    background: transparent;
    color: var(--text-soft);
    font-size: 12px;
  }
  button:hover, .active { background: var(--bg-elev); border-color: var(--line); }
  .active { color: var(--text); }
  .edit { color: var(--text-faint); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .waiting { width: 6px; height: 6px; border-radius: 50%; background: var(--bud); flex: none; }
</style>
