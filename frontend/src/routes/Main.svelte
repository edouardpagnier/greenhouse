<!-- Main window: topic list on the left, selected topic on the right. -->
<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, EVENT_OPEN_SEARCH, EVENT_OPEN_SETTINGS, EVENT_OPEN_TOPIC, TopicService, type SearchHit } from '../lib/api'
  import { topics } from '../lib/topics.svelte'
  import { terminals } from '../lib/terminals.svelte'
  import TopicList from '../lib/components/TopicList.svelte'
  import TopicPanel from '../lib/components/TopicPanel.svelte'
  import GreenhouseView from '../lib/components/GreenhouseView.svelte'
  import Greenhouses from '../lib/components/Greenhouses.svelte'
  import GreenhouseSwitcher from '../lib/components/GreenhouseSwitcher.svelte'
  import Herbarium from '../lib/components/Herbarium.svelte'
  import RecordingBar from '../lib/components/RecordingBar.svelte'
  import Search from '../lib/components/Search.svelte'
  import Settings from '../lib/components/Settings.svelte'
  import PlantInput from '../lib/components/PlantInput.svelte'

  let view = $state<'greenhouse' | 'herbarium' | 'harvested' | 'search' | 'settings' | 'greenhouses'>('greenhouse')
  let selected = $state<string | null>(null)
  let current = $derived(topics.byId(selected))
  /** What the search found in the selected topic. */
  let found = $state.raw<SearchHit>()
  let searching = $state<Search>()

  function select(id: string, hit?: SearchHit) {
    view = 'greenhouse'
    selected = id
    found = hit
    // Opened from elsewhere (a reminder, say): follow it to its greenhouse.
    const t = topics.byId(id)
    if (t && topics.current && t.greenhouseId !== topics.current) void topics.choose(t.greenhouseId)
    // Opening a topic counts as tending it.
    TopicService.Tend(id).catch(() => {})
  }

  /** A harvested topic can be read. */
  function read(id: string, hit?: SearchHit) {
    view = 'harvested'
    selected = id
    found = hit
  }

  async function showSearch() {
    view = 'search'
    await tick()
    searching?.focus()
  }

  /** Back to the whole greenhouse, with no topic open. */
  function showGreenhouse() {
    view = 'greenhouse'
    selected = null
  }

  /** Choosing a greenhouse shows it, or its herbarium if that is on screen. */
  function greenhouseChosen() {
    if (view !== 'herbarium') showGreenhouse()
  }

  // The backend needs to know what is on screen: Claude finishing in the
  // topic being looked at leaves no bud. Calls are chained to stay in order.
  let shown = $derived(view === 'greenhouse' && current?.status === 'active' ? current.id : '')
  let reported: Promise<unknown> = Promise.resolve()
  $effect(() => {
    const id = shown
    reported = reported.then(() => AppService.ShowingTopic(id)).catch(() => {})
  })

  // Terminal views of harvested topics are released.
  $effect(() => {
    if (topics.loaded) terminals.retain(new Set(topics.active.map((t) => t.id)))
  })

  onMount(() => {
    const offTopic = Events.On(EVENT_OPEN_TOPIC, (ev: { data: string }) => {
      if (ev.data) select(ev.data)
    })
    const offSearch = Events.On(EVENT_OPEN_SEARCH, showSearch)
    const offSettings = Events.On(EVENT_OPEN_SETTINGS, () => (view = 'settings'))
    return () => {
      offTopic()
      offSearch()
      offSettings()
    }
  })
</script>

<div class="layout">
  <aside>
    <div class="top drag">
      <nav class="no-drag">
        <button class="ghost" class:active={view === 'greenhouse'} onclick={showGreenhouse}>Greenhouse</button>
        <button class="ghost" class:active={view === 'herbarium' || view === 'harvested'} onclick={() => (view = 'herbarium')}>
          Herbarium {#if topics.visibleHerbarium.length}<span class="faint">{topics.visibleHerbarium.length}</span>{/if}
        </button>
      </nav>
    </div>
    <div class="switch"><GreenhouseSwitcher onchosen={greenhouseChosen} onedit={() => (view = 'greenhouses')} /></div>
    <div class="plant-box"><PlantInput onplanted={(id) => select(id)} /></div>
    <div class="list">
      {#if topics.loaded && topics.visible.length === 0}
        <p class="faint empty">This greenhouse is empty. Plant a topic above.</p>
      {/if}
      <TopicList items={topics.visible} {selected} onselect={(id) => select(id)} />
    </div>
    <div class="recording"><RecordingBar onopen={(id) => select(id)} /></div>
    <footer>
      <button class="ghost" class:active={view === 'search'} onclick={showSearch} title="⌘F">Search</button>
      <button class="ghost" class:active={view === 'settings'} onclick={() => (view = 'settings')}>Settings</button>
    </footer>
  </aside>

  <main>
    {#if view === 'herbarium'}
      <Herbarium onreplanted={(id) => select(id)} onopen={(id) => read(id)} />
    {:else if view === 'search'}
      <Search bind:this={searching} onopen={(r, hit) => (r.harvested ? read : select)(r.topicId, hit)} />
    {:else if view === 'settings'}
      <Settings />
    {:else if view === 'greenhouses'}
      <Greenhouses />
    {:else if current && (current.status === 'active' || view === 'harvested')}
      <TopicPanel topic={current} {found} onreplanted={(id) => select(id)} />
    {:else if topics.visible.length}
      <GreenhouseView items={topics.visible} onselect={(id) => select(id)} />
    {:else}
      <div class="placeholder drag">
        <p class="faint">Plant a topic to start this greenhouse.</p>
      </div>
    {/if}
    {#if topics.error}<p class="error">{topics.error}</p>{/if}
  </main>
</div>

<style>
  .layout { display: grid; grid-template-columns: 290px 1fr; height: 100%; }
  aside {
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--line);
    background: var(--bg-sunken);
    min-height: 0;
  }
  .top { height: 52px; display: flex; align-items: flex-end; padding: 0 10px 6px 80px; }
  nav { display: flex; gap: 2px; }
  .recording { padding: 0 10px 8px; }
  .recording:empty { display: none; }
  footer { padding: 6px 10px; border-top: 1px solid var(--line); }
  nav button, footer button { padding: 3px 8px; color: var(--text-soft); }
  nav button.active, footer button.active { color: var(--text); background: var(--bg-elev); border-color: var(--line); }
  .switch { padding: 6px 10px 0; }
  .plant-box { padding: 8px 10px 12px; }
  .list { flex: 1; overflow: auto; padding: 0 6px 12px; }
  .empty { padding: 0 10px; }
  main { min-width: 0; min-height: 0; position: relative; background: var(--bg); }
  .placeholder { height: 100%; display: grid; place-items: center; }
  .error { position: absolute; bottom: 8px; left: 20px; color: var(--sun); }
</style>
