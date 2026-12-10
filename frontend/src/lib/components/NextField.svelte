<!-- The next time to work on a topic: a day, or someday. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { currentDay, daysAhead, needsDay, weeksAhead } from '../calendar'
  import { dayLabel, horizonLabel } from '../format'

  let { topic, onplan }: { topic: TopicView; onplan: (next: string) => void } = $props()

  let picking = $state(false)
  let day = $state('')
  let today = $derived((void topic, currentDay()))
  let days = $derived(daysAhead(today))
  let weeks = $derived(weeksAhead(today))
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
    <input type="date" bind:value={day} min={today} aria-label="Next day" />
    <button type="submit" disabled={!day}>Set</button>
    <button type="button" class="ghost" onclick={() => (picking = false)}>Cancel</button>
  </form>
{:else}
  <select {value} onchange={choose} aria-label="Next">
    {#if needsDay(topic)}<option value={topic.horizon}>{horizonLabel(topic.horizon)}, no day yet</option>{/if}
    {#if topic.next && ![...days, ...weeks].includes(topic.next)}<option value={topic.next}>{dayLabel(topic.next)}</option>{/if}
    <option value="today">Today</option>
    {#each days as day, i (day)}<option value={day}>{i ? dayLabel(day) : 'Tomorrow'}</option>{/each}
    {#each weeks as day, i (day)}<option value={day}>{dayLabel(day)}, in {i + 1} {i ? 'weeks' : 'week'}</option>{/each}
    <option value="someday">Someday</option>
    <option value="pick">Pick a day…</option>
  </select>
{/if}

<style>
  form { display: flex; gap: 6px; align-items: center; }
</style>
