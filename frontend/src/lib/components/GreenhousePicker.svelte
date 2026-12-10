<!-- A topic's greenhouse, as the lists show it: its dot and name. A click offers
     the other greenhouses, to move the topic. -->
<script lang="ts">
  import { tick } from 'svelte'
  import type { GreenhouseInfo } from '../api'

  let { greenhouses, current, onmove }: {
    greenhouses: GreenhouseInfo[]
    current: string
    onmove: (greenhouseId: string) => void
  } = $props()

  const here = $derived(greenhouses.find((g) => g.id === current))
  const others = $derived(greenhouses.filter((g) => g.id !== current))
  let open = $state(false)
  let root = $state<HTMLElement>()
  let toggle = $state<HTMLButtonElement>()

  async function show() {
    open = !open
    if (!open) return
    await tick()
    root?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus()
  }
  function close(refocus = false) {
    open = false
    if (refocus) toggle?.focus()
  }
  function move(id: string) {
    close(true)
    onmove(id)
  }
  function onkeydown(e: KeyboardEvent) {
    if (!open) return
    const items = [...(root?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? [])]
    const i = items.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      close(true)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const step = e.key === 'ArrowDown' ? 1 : -1
      items[(i + step + items.length) % items.length]?.focus()
    }
  }
</script>

<svelte:window onclick={(e) => { if (open && !root?.contains(e.target as Node)) close() }} />

{#if here}
  <div class="picker" bind:this={root} {onkeydown} role="presentation">
    {#if others.length}
      <button bind:this={toggle} class="current" aria-haspopup="menu" aria-expanded={open} title="Move to another greenhouse" onclick={show}>
        <span class="dot {here.color}"></span><span class="name">{here.name}</span><span class="chevron" aria-hidden="true">⌄</span>
      </button>
      {#if open}
        <div class="menu" role="menu" aria-label="Move to">
          <p class="label">Move to</p>
          {#each others as g (g.id)}
            <button role="menuitem" onclick={() => move(g.id)}><span class="dot {g.color}"></span><span class="name">{g.name}</span></button>
          {/each}
        </div>
      {/if}
    {:else}
      <span class="current alone"><span class="dot {here.color}"></span><span class="name">{here.name}</span></span>
    {/if}
  </div>
{/if}

<style>
  .picker { position: relative; display: inline-block; }
  .current { display: inline-flex; align-items: center; gap: 7px; padding: 3px 8px 3px 6px; margin-left: -6px; border: 1px solid transparent; border-radius: 8px; background: transparent; color: var(--text-soft); font-size: 14px; }
  button.current:hover, button.current[aria-expanded='true'] { background: var(--bg-elev); border-color: var(--line); color: var(--text); }
  .chevron { color: var(--text-faint); font-size: 12px; line-height: 1; margin-top: -4px; }
  .alone { cursor: default; }
  .menu { position: absolute; z-index: 20; top: calc(100% + 4px); left: -6px; min-width: 180px; padding: 6px; border-radius: 10px; background: var(--bg-elev); border: 1px solid var(--line); box-shadow: 0 8px 24px #0004; display: flex; flex-direction: column; gap: 2px; }
  .label { margin: 2px 8px 4px; font-size: 12px; color: var(--text-faint); }
  .menu button { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--text); text-align: left; font-size: 14px; }
  .menu button:hover, .menu button:focus-visible { background: var(--leaf-soft); outline: none; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 220px; }
</style>
