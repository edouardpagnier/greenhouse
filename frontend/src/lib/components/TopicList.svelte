<!-- Topics grouped by horizon, most urgent first. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dueLabel, dueStatus, groupByHorizon } from '../format'
  import Sprout from './Sprout.svelte'

  let {
    items,
    selected = null,
    onselect,
    compact = false,
  }: { items: TopicView[]; selected?: string | null; onselect: (id: string) => void; compact?: boolean } = $props()

  let groups = $derived(groupByHorizon(items))
</script>

{#each groups as g (g.id)}
  <section class:compact>
    <h3>{g.label} <span class="faint">{g.topics.length}</span></h3>
    <ul>
      {#each g.topics as t (t.id)}
        <li>
          <button class="row" class:selected={t.id === selected} onclick={() => onselect(t.id)}>
            <Sprout size={compact ? 18 : 20} bud={t.bud} dormant={t.dormant} />
            <span class="title">{t.title}</span>
            {#if t.claudeState === 'waiting_input'}
              <span class="chip bud">waiting</span>
            {:else if t.claudeState === 'done_unread'}
              <span class="chip bud">done</span>
            {:else if t.dormant}
              <span class="chip frost">dormant</span>
            {:else if t.dueDate}
              {@const st = dueStatus(t.dueDate)}
              <span class="chip" class:sun={st === 'overdue' || st === 'today'}>{dueLabel(t.dueDate)}</span>
            {/if}
          </button>
        </li>
      {/each}
    </ul>
  </section>
{/each}

<style>
  section { margin-bottom: 14px; }
  h3 {
    margin: 0 0 4px;
    padding: 0 8px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: .04em;
    text-transform: uppercase;
    color: var(--text-soft);
  }
  ul { list-style: none; margin: 0; padding: 0; }
  .row {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 8px;
    border: none;
    background: transparent;
    padding: 6px 8px;
    border-radius: 8px;
    text-align: left;
  }
  .row:hover { background: var(--bg-sunken); }
  .row.selected { background: var(--leaf-soft); }
  .title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .compact .row { padding: 5px 8px; }
</style>
