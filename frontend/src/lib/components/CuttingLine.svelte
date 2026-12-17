<!-- The most urgent cutting of a topic, under its title. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dayLabel, dueLabel, localDay } from '../format'

  let { topic }: { topic: TopicView } = $props()

  const c = $derived(topic.cutting!)
  const when = $derived(c.due ? dueLabel(c.due) : c.next && c.next > localDay() ? dayLabel(c.next) : '')
</script>

<span class="cutting" class:now={c.now}>
  <span class="mark" aria-hidden="true">↳</span>
  <span class="text">{c.title}</span>
  {#if when}<small>{when}</small>{/if}
  {#if topic.openCuttings > 1}<small class="more">+{topic.openCuttings - 1}</small>{/if}
</span>

<style>
  .cutting { display: flex; align-items: baseline; gap: 5px; font-size: 12px; color: var(--text-soft); min-width: 0; }
  .text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  small { font-size: 11px; color: var(--text-faint); white-space: nowrap; }
  .now small:not(.more) { color: var(--sun); }
  .mark { color: var(--leaf); }
</style>
