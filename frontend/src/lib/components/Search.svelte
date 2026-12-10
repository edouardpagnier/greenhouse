<!-- Search in topics, notes, transcripts and minutes, harvested or not. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import type { Part, SearchHit, SearchResult } from '../api'
  import { clockTime, meetingLabel } from '../format'
  import { search } from '../search.svelte'
  import { topics } from '../topics.svelte'

  let { onopen }: { onopen: (r: SearchResult, hit?: SearchHit) => void } = $props()

  let field: HTMLInputElement
  let page: HTMLElement

  onMount(() => {
    focus()
    void search.run() // something may have changed since
  })
  export function focus() {
    field.focus()
    field.select()
  }

  function where(h: SearchHit): string {
    if (h.in === 'notes') return 'Notes'
    const day = meetingLabel(h.startedAt)
    return h.in === 'minutes' ? `Minutes · ${day}` : `Transcript · ${day}, at ${clockTime(h.startMs)}`
  }

  async function keys(e: KeyboardEvent) {
    if (e.isComposing) return
    if (e.key === 'Enter' && e.target === field) {
      e.preventDefault()
      if (search.query.trim() !== search.answered) await search.run()
      const first = search.results[0]
      if (first) onopen(first, first.title?.some((p) => p.hit) ? undefined : first.hits?.[0])
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const stops = [field, ...page.querySelectorAll<HTMLElement>('.results button')]
    const at = stops.indexOf(document.activeElement as HTMLElement)
    stops[Math.max(0, Math.min(stops.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))].focus()
  }
</script>

{#snippet text(parts: Part[] | null)}{#each parts ?? [] as p}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="search" bind:this={page} onkeydown={keys}>
  <header class="drag">
    <h2>Search</h2>
    <input
      bind:this={field}
      class="no-drag"
      type="text"
      aria-label="Search"
      placeholder="Topics, notes, transcripts, minutes…"
      autocomplete="off"
      spellcheck="false"
      value={search.query}
      oninput={(e) => search.type(e.currentTarget.value)}
    />
  </header>
  {#if search.error}<p class="error" role="alert">{search.error}</p>{/if}
  {#if search.results.length}
    <ul class="results">
      {#each search.results as r (r.topicId)}
        <li>
          <button class="ghost title" onclick={() => onopen(r)}>
            <span>{@render text(r.title)}</span>
            {#if topics.greenhouses.length > 1}<span class="faint">{topics.greenhouse(r.greenhouseId)?.name}</span>{/if}
            {#if r.harvested}<span class="chip">harvested</span>{/if}
          </button>
          {#each r.hits ?? [] as h}
            <button class="ghost hit" onclick={() => onopen(r, h)}>
              <span class="faint">{where(h)}</span>
              <span class="excerpt">{@render text(h.excerpt)}</span>
            </button>
          {/each}
        </li>
      {/each}
    </ul>
  {:else if search.answered}
    <p class="faint empty">Nothing found for “{search.answered}”.</p>
  {:else}
    <p class="faint empty">Searches every greenhouse and the herbarium, on this Mac only.</p>
  {/if}
</div>

<style>
  .search { display: flex; flex-direction: column; height: 100%; padding: 22px 20px 0; }
  h2 { margin: 0 0 10px; font-size: 19px; }
  input { width: 100%; padding: 8px 12px; font-size: 15px; }
  .results { list-style: none; flex: 1; margin: 12px 0 0; padding: 2px 2px 16px; overflow: auto; }
  li { padding: 6px 0 8px; border-top: 1px solid var(--line); }
  li:first-child { border-top: 0; }
  li button { display: flex; width: 100%; text-align: left; }
  .title { align-items: center; gap: 8px; font-weight: 600; }
  .title .faint { font-weight: 400; }
  .hit { flex-direction: column; padding-left: 22px; }
  .hit .faint { font-size: 11px; }
  .excerpt { color: var(--text-soft); }
  mark { border-radius: 3px; color: var(--text); background: var(--sun-soft); }
  .empty { margin-top: 40px; text-align: center; }
  .error { color: var(--sun); }
</style>
