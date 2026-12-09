<!-- Quick "plant a seed" field: type a title, press Enter. When the greenhouse
     is not obvious it is shown below; the up and down arrows change it. -->
<script lang="ts">
  import { TopicService } from '../api'
  import { topics } from '../topics.svelte'

  let {
    horizon = 'today',
    onplanted,
    autofocus = false,
    anywhere = false,
  }: {
    horizon?: string
    onplanted?: (id: string) => void
    autofocus?: boolean
    /** The field stands alone, away from the greenhouse on screen. */
    anywhere?: boolean
  } = $props()

  let title = $state('')
  let busy = $state(false)
  let error = $state('')
  let picked = $state('')
  let input: HTMLInputElement

  let choosing = $derived(topics.greenhouses.length > 1 && (anywhere || topics.current === ''))
  let target = $derived(
    choosing ? (topics.greenhouse(picked) ?? topics.greenhouse(topics.plantIn)) : topics.greenhouse(topics.current),
  )

  function cycle(by: number) {
    const all = topics.greenhouses
    const i = all.findIndex((g) => g.id === target?.id)
    picked = all[(i + by + all.length) % all.length].id
  }

  function onkeydown(e: KeyboardEvent) {
    if (!choosing || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return
    e.preventDefault()
    cycle(e.key === 'ArrowDown' ? 1 : -1)
  }

  $effect(() => {
    if (autofocus) input?.focus()
  })

  /** Empties the field and gives it the keyboard. */
  export function reset() {
    title = ''
    error = ''
    picked = ''
    input?.focus()
  }

  async function plant(e: SubmitEvent) {
    e.preventDefault()
    if (!title.trim() || busy) return
    busy = true
    try {
      const t = await TopicService.Plant(target?.id ?? '', title, horizon)
      if (target) topics.plantIn = target.id
      picked = ''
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
    {onkeydown}
    type="text"
    placeholder="Plant a new topic…"
    aria-label="New topic title"
    maxlength="200"
  />
  {#if choosing && target}
    <button type="button" class="ghost target" onclick={() => cycle(1)} title="Change with ↑ and ↓">
      in <span class="dot {target.color}"></span> <span class="name">{target.name}</span> <span class="faint">↑↓</span>
    </button>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
</form>

<style>
  .plant input { width: 100%; }
  .target { display: flex; align-items: center; gap: 5px; max-width: 100%; margin-top: 3px; padding: 1px 6px; font-size: 11px; color: var(--text-soft); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .error { margin: 4px 0 0; font-size: 11px; color: var(--sun); }
</style>
