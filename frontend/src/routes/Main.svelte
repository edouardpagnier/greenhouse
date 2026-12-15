<!-- Main window: the home screen, or one page with a way back. -->
<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, EVENT_GARDENER_SAY, EVENT_UPDATE, UpdateService, EVENT_OPEN_SEARCH, EVENT_OPEN_SETTINGS, EVENT_OPEN_TOPIC, MeetingService, TopicService, type SearchHit } from '../lib/api'
  import { meeting } from '../lib/meeting.svelte'
  import { currentDay } from '../lib/calendar'
  import { planner } from '../lib/planner.svelte'
  import { topics } from '../lib/topics.svelte'
  import { terminals } from '../lib/terminals.svelte'
  import { sessions } from '../lib/sessions.svelte'
  import { deliver } from '../lib/gardener'
  import TopicPanel from '../lib/components/TopicPanel.svelte'
  import Greenhouses from '../lib/components/Greenhouses.svelte'
  import Herbarium from '../lib/components/Herbarium.svelte'
  import RecordingBar from '../lib/components/RecordingBar.svelte'
  import Search from '../lib/components/Search.svelte'
  import Settings from '../lib/components/Settings.svelte'
  import Home from '../lib/components/Home.svelte'

  let view = $state<'home' | 'topic' | 'herbarium' | 'harvested' | 'search' | 'settings' | 'greenhouses'>('home')
  let selected = $state<string | null>(null)
  let current = $derived(topics.byId(selected))
  /** What the search found in the selected topic. */
  let found = $state.raw<SearchHit>()
  let searching = $state<Search>()

  // The first time the window comes to the front each day, it goes back to the
  // topics of the day. Not when the user is going somewhere, nor during a meeting.
  let moves = 0
  let lastMove = 0
  function moving() {
    moves++
    lastMove = Date.now()
  }
  let greeted = '' // the last day the backend was asked about
  async function greet() {
    if (!document.hasFocus() || meeting.state?.recording || Date.now() - lastMove < 500) return
    const before = moves
    try {
      const first = await TopicService.NewDay()
      greeted = currentDay()
      if (!first) return
      await new Promise((r) => setTimeout(r, 300)) // a request to open a topic may follow
      if (moves !== before) return
      planner.zoom = 'day'
      showHome()
    } catch {
      // The user can go there by hand.
    }
  }

  /** The window can stay in front overnight. Never once the user did something that day. */
  function dawn() {
    const today = currentDay()
    if (greeted !== today && currentDay(lastMove) !== today && Date.now() - lastMove > 5 * 60_000) void greet()
  }

  function select(id: string, hit?: SearchHit) {
    moving()
    view = 'topic'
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
    moving()
    view = 'harvested'
    selected = id
    found = hit
  }

  async function showSearch() {
    moving()
    view = 'search'
    await tick()
    searching?.focus()
  }

  function showHome() {
    view = 'home'
    selected = null
  }

  /** Opens a topic on the minutes the user has not read. */
  async function openFromHome(id: string, minutes = false) {
    moving()
    if (topics.byId(id)?.status === 'harvested') return read(id)
    const before = moves
    let hit: SearchHit | undefined
    if (minutes) {
      const list = await MeetingService.List(id).catch(() => null)
      if (moves !== before) return
      const m = list?.find((m) => m.minutesUnread)
      if (m) hit = { in: 'minutes', meetingId: m.id, startedAt: m.startedAt, segment: 0, startMs: 0, excerpt: [] }
    }
    select(id, hit)
  }

  /** ⌘1, ⌘2 and ⌘3 zoom from anywhere. By position: the digits need Shift on some keyboards. */
  function keys(e: KeyboardEvent) {
    moving()
    const zoom = ({ Digit1: 'day', Digit2: 'week', Digit3: 'month' } as const)[e.code]
    if (!zoom || !e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return
    e.preventDefault()
    e.stopPropagation()
    planner.zoom = zoom
    showHome()
  }

  // A topic harvested or deleted leaves its page.
  $effect(() => {
    if (view === 'topic' && topics.loaded && topics.byId(selected)?.status === 'harvested') showHome()
  })

  // The backend needs to know what is on screen: Claude finishing in the
  // topic being looked at leaves no bud. Calls are chained to stay in order.
  let shown = $derived(view === 'topic' && current?.status === 'active' ? current.id : '')
  let shownSession = $derived(shown && current ? sessions.shown(current) : '')
  let reported: Promise<unknown> = Promise.resolve()
  $effect(() => {
    const id = shown
    const session = shownSession
    reported = reported.then(() => AppService.ShowingTopic(id, session)).catch(() => {})
  })

  // Terminal views of closed sessions and harvested topics are released.
  $effect(() => {
    if (topics.loaded) terminals.retain(new Set(topics.active.flatMap((t) => [t.id, ...sessions.of(t).map((s) => s.id), ...sessions.fresh(t)])))
  })

  /** A new version is out: the settings show it. */
  let newer = $state(false)

  onMount(() => {
    const offTopic = Events.On(EVENT_OPEN_TOPIC, (ev: { data: string }) => {
      if (ev.data) select(ev.data)
    })
    const offSearch = Events.On(EVENT_OPEN_SEARCH, showSearch)
    void UpdateService.Status()
      .then((s) => (newer = s.available))
      .catch(() => {})
    const offUpdate = Events.On(EVENT_UPDATE, (ev: { data: { available: boolean } }) => (newer = ev.data.available))
    const offSay = Events.On(EVENT_GARDENER_SAY, (ev: { data: { topicId: string; message: string } }) => {
      void deliver(topics.byId(ev.data.topicId), ev.data.topicId, ev.data.message)
    })
    const offSettings = Events.On(EVENT_OPEN_SETTINGS, () => {
      moving()
      view = 'settings'
    })
    void greet()
    window.addEventListener('focus', greet)
    const timer = setInterval(dawn, 5000)
    return () => {
      window.removeEventListener('focus', greet)
      clearInterval(timer)
      offTopic()
      offSearch()
      offSettings()
      offSay()
      offUpdate()
    }
  })
</script>

<!-- A click or a key means that the user is doing something. -->
<svelte:window onpointerdowncapture={moving} onkeydowncapture={keys} />

{#snippet menu()}
  <nav>
    <button class="ghost" class:active={view === 'search'} onclick={showSearch} title="⌘F">Search</button>
    <button class="ghost" class:active={view === 'herbarium' || view === 'harvested'} onclick={() => (view = 'herbarium')}>Herbarium</button>
    <button class="ghost" class:active={view === 'settings'} onclick={() => (view = 'settings')}>
      Settings{#if newer}<span class="dot" title="A new version is out"></span>{/if}
    </button>
  </nav>
{/snippet}

<div class="window">
  <div class="page">
    {#if view === 'home'}
      <Home onopen={openFromHome} onedit={() => (view = 'greenhouses')} {menu} />
    {:else}
      <header class="drag" class:over={view === 'topic' || view === 'harvested'} class:pane={view === 'topic'}>
        <button class="back no-drag" onclick={showHome}>‹ {{ day: 'Today', week: 'Week', month: 'Month' }[planner.zoom]}</button>
        <div class="no-drag">{@render menu()}</div>
      </header>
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
        {/if}
      </main>
    {/if}
  </div>
  <div class="recording"><RecordingBar onopen={(id) => select(id)} /></div>
  {#if topics.error}<p class="error" role="alert">{topics.error}</p>{/if}
</div>

<style>
  .window { display: flex; flex-direction: column; height: 100%; background: var(--bg); }
  .page { position: relative; flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .page > :global(.home) { flex: 1; min-height: 0; }
  header { flex: none; display: flex; align-items: center; justify-content: space-between; min-height: 48px; padding: 6px 16px 0 84px; }
  .back { border: 0; background: none; color: var(--leaf); font-size: 15px; font-weight: 600; }
  nav { display: flex; gap: 2px; }
  nav button { padding: 5px 8px; }
  nav button:hover, nav .active { background: var(--hover); }
  /* The panes of a topic go up to the top of the window. */
  @media (min-width: 901px) {
    .over { position: absolute; z-index: 2; inset: 0 0 auto; }
    .pane nav { color: #fff; --hover: #ffffff24; }
    .pane nav button { color: inherit; }
  }
  main { flex: 1; min-width: 0; min-height: 0; }
  .recording { flex: none; padding: 8px 16px; border-top: 1px solid var(--line); }
  .recording:empty { display: none; }
  .error { position: fixed; bottom: 4px; left: 28px; margin: 0; color: var(--sun); }
  .dot { display: inline-block; width: 6px; height: 6px; margin-left: 5px; border-radius: 50%; background: var(--bud); vertical-align: middle; }
</style>
