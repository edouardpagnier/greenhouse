<!-- The next time to work on a topic: a day, or something looser. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dayLabel, HORIZONS, localDay } from '../format'

  let { topic, onplan }: { topic: TopicView; onplan: (next: string) => void } = $props()

  let picking = $state(false)
  let day = $state('')
  let value = $derived(topic.next || topic.horizon)

  function choose(e: Event & { currentTarget: HTMLSelectElement }) {
    const next = e.currentTarget.value
    e.currentTarget.value = value // until the topic changes
    if (next === 'pick') {
      day = topic.next
      picking = true
    } else {
      onplan(next)
    }
  }

  function pick() {
    if (!day) return
    picking = false
    onplan(day)
  }
</script>

{#if picking}
  <form onsubmit={(e) => { e.preventDefault(); pick() }}>
    <input type="date" bind:value={day} min={localDay()} aria-label="Next day" />
    <button type="submit" disabled={!day}>Set</button>
    <button type="button" class="ghost" onclick={() => (picking = false)}>Cancel</button>
  </form>
{:else}
  <select {value} onchange={choose} aria-label="Next">
    {#if topic.next}<option value={topic.next}>{dayLabel(topic.next)}</option>{/if}
    <option value="today">Today</option>
    <option value="tomorrow">Tomorrow</option>
    {#each HORIZONS.slice(1) as h (h.id)}<option value={h.id}>{h.label}</option>{/each}
    <option value="pick">Pick a day…</option>
  </select>
{/if}

<style>
  form { display: flex; gap: 6px; align-items: center; }
</style>
