<!-- Harvested topics: a positive archive, never a trash bin. -->
<script lang="ts">
  import { TopicService } from '../api'
  import { dayOf as day } from '../format'
  import GreenhouseDot from './GreenhouseDot.svelte'
  import { topics } from '../topics.svelte'

  let { onreplanted, onopen }: { onreplanted: (id: string) => void; onopen: (id: string) => void } = $props()

  let confirming = $state<string | null>(null)
  let error = $state('')

  async function replant(id: string) {
    try {
      await TopicService.Replant(id)
      onreplanted(id)
    } catch (e) {
      error = String(e)
    }
  }

  async function purge(id: string) {
    try {
      await TopicService.Purge(id)
      confirming = null
    } catch (e) {
      error = String(e)
    }
  }
</script>

<div class="herbarium">
  <header class="drag">
    <h2>Herbarium</h2>
    <p class="muted">Everything you have harvested. Replant a topic to pick it up again.</p>
  </header>

  {#if topics.visibleHerbarium.length === 0}
    <p class="faint empty">Nothing harvested yet. Finished topics will be pressed here.</p>
  {:else}
    <ul>
      {#each topics.visibleHerbarium as t (t.id)}
        <li>
          <GreenhouseDot topic={t} />
          <div class="info">
            <button class="ghost title" onclick={() => onopen(t.id)}>{t.title}</button>
            <span class="faint">planted {day(t.createdAt)} · harvested {day(t.harvestedAt)}</span>
          </div>
          {#if confirming === t.id}
            <span class="muted confirm">
              Remove for good, with its recordings{t.folder ? '' : ' and scratch folder'}?
            </span>
            <button onclick={() => purge(t.id)}>Remove</button>
            <button class="ghost" onclick={() => (confirming = null)}>Keep</button>
          {:else}
            <button onclick={() => replant(t.id)}>Replant</button>
            <button class="ghost" onclick={() => (confirming = t.id)}>Remove…</button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
</div>

<style>
  .herbarium { padding: 22px 20px; height: 100%; overflow: auto; }
  h2 { margin: 0; font-size: 19px; }
  header p { margin: 2px 0 16px; }
  ul { list-style: none; margin: 0; padding: 0; }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 0;
    border-bottom: 1px solid var(--line);
  }
  .info { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .title { align-self: flex-start; max-width: 100%; margin-left: -10px; padding-top: 0; padding-bottom: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .confirm { font-size: 12px; }
  .empty { margin-top: 40px; text-align: center; }
  .error { color: var(--sun); }
</style>
