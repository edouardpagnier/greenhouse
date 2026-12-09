<!-- Quick "plant a seed" field: type a title, press Enter. -->
<script lang="ts">
  import { TopicService } from '../api'

  let {
    horizon = 'today',
    onplanted,
    autofocus = false,
  }: { horizon?: string; onplanted?: (id: string) => void; autofocus?: boolean } = $props()

  let title = $state('')
  let busy = $state(false)
  let error = $state('')
  let input: HTMLInputElement

  $effect(() => {
    if (autofocus) input?.focus()
  })

  /** Empties the field and gives it the keyboard. */
  export function reset() {
    title = ''
    error = ''
    input?.focus()
  }

  async function plant(e: SubmitEvent) {
    e.preventDefault()
    if (!title.trim() || busy) return
    busy = true
    try {
      const t = await TopicService.Plant(title, horizon)
      title = ''
      error = ''
      onplanted?.(t.id)
    } catch (err) {
      error = String(err)
    } finally {
      busy = false
    }
  }
</script>

<form onsubmit={plant} class="plant no-drag">
  <input
    bind:this={input}
    bind:value={title}
    type="text"
    placeholder="Plant a new topic…"
    aria-label="New topic title"
    maxlength="200"
  />
  {#if error}<p class="error">{error}</p>{/if}
</form>

<style>
  .plant input { width: 100%; }
  .error { margin: 4px 0 0; font-size: 11px; color: var(--sun); }
</style>
