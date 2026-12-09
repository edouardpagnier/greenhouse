<!-- A delay in minutes, edited as a number and a unit. -->
<script lang="ts">
  import { joinDelay, splitDelay, UNITS, type Unit } from '../settings'

  let { minutes, label, onchange }: { minutes: number; label: string; onchange: (minutes: number) => void } = $props()

  let delay = $derived(splitDelay(minutes))
</script>

<span class="delay">
  <input
    type="number"
    min="1"
    step="1"
    aria-label={label}
    value={delay.count}
    onchange={(e) => onchange(joinDelay(Number(e.currentTarget.value), delay.unit))}
  />
  <select
    aria-label="{label}, unit"
    value={delay.unit}
    onchange={(e) => onchange(joinDelay(delay.count, e.currentTarget.value as Unit))}
  >
    {#each UNITS as u (u.id)}<option value={u.id}>{u.id}</option>{/each}
  </select>
</span>

<style>
  .delay { display: inline-flex; gap: 6px; }
  input { width: 70px; }
</style>
