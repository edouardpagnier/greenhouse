<!-- Right-hand panel of the main window: one topic, editable. -->
<script lang="ts">
  import { MeetingService, TopicService, type MeetingInfo, type SearchHit, type TopicPatch, type TopicView } from '../api'
  import { ago, claudeStateLabel, dayOf, dueLabel, HORIZONS, snoozeLabel, toDateTimeInput, tomorrowMorning } from '../format'
  import Meetings from './Meetings.svelte'
  import Minutes from './Minutes.svelte'
  import Plant from './Plant.svelte'
  import Transcript from './Transcript.svelte'
  import TopicTerminal from './TopicTerminal.svelte'
  import { topics } from '../topics.svelte'
  import { terminals } from '../terminals.svelte'

  let {
    topic, found, onreplanted,
  }: { topic: TopicView; found?: SearchHit; onreplanted?: (id: string) => void } = $props()

  let error = $state('')
  let showNotes = $state(true)
  let title = $state('')
  let notes = $state('')
  let pickingSnooze = $state(false)
  let shown = $state<{ meeting: MeetingInfo; view: 'transcript' | 'minutes'; segment?: number }>()
  let snoozeDate = $state('')
  let editingId = ''
  let notesTimer: ReturnType<typeof setTimeout> | undefined

  // Load the editable copies when switching topics, not on every refresh,
  // so typing is never overwritten.
  $effect.pre(() => {
    if (topic.id !== editingId) {
      flushNotes()
      editingId = topic.id
      title = topic.title
      notes = topic.notes
      showNotes = topic.notes.trim() !== ''
      error = ''
      pickingSnooze = false
      shown = undefined
    }
  })

  // Opens what the search found.
  let id = $derived(topic.id)
  $effect(() => {
    const hit = found
    const topicId = id
    if (!hit) return
    if (hit.in === 'notes') {
      showNotes = true
      shown = undefined
      return
    }
    let gone = false
    MeetingService.List(topicId)
      .then((list) => {
        const meeting = list?.find((m) => m.id === hit.meetingId)
        if (gone || !meeting) return
        if (hit.in === 'minutes') shown = { meeting, view: 'minutes' }
        else shown = { meeting, view: 'transcript', segment: hit.segment }
      })
      .catch((e) => (error = String(e)))
    return () => (gone = true)
  })

  async function replant() {
    try {
      await TopicService.Replant(topic.id)
      onreplanted?.(topic.id)
    } catch (e) {
      error = String(e)
    }
  }

  async function save(patch: TopicPatch): Promise<boolean> {
    try {
      await TopicService.Update(topic.id, patch)
      error = ''
      return true
    } catch (e) {
      error = String(e)
      return false
    }
  }

  /** A new folder means a new Claude session there (sessions are per folder). */
  async function setFolder(folder: string) {
    if (folder === topic.folder) return
    const term = terminals.get(topic.id)
    const wasRunning = term.running
    if (await save({ folder })) await term.folderChanged(wasRunning)
  }

  function saveTitle() {
    if (title.trim() && title !== topic.title) save({ title })
    else title = topic.title
  }

  function onNotesInput() {
    clearTimeout(notesTimer)
    const id = topic.id
    notesTimer = setTimeout(() => {
      notesTimer = undefined
      TopicService.Update(id, { notes }).catch((e) => (error = String(e)))
    }, 600)
  }

  function flushNotes() {
    if (notesTimer && editingId) {
      clearTimeout(notesTimer)
      notesTimer = undefined
      TopicService.Update(editingId, { notes }).catch(() => {})
    }
  }

  async function chooseFolder() {
    try {
      const path = await TopicService.PickFolder()
      if (path) await setFolder(path)
    } catch (e) {
      error = String(e)
    }
  }

  async function snooze(until: number) {
    try {
      await TopicService.Snooze(topic.id, until)
    } catch (e) {
      error = String(e)
    }
  }

  function pickSnooze() {
    snoozeDate = toDateTimeInput(tomorrowMorning())
    pickingSnooze = true
  }

  async function snoozeUntilDate() {
    const until = new Date(snoozeDate).getTime() // local time
    if (!(until > Date.now())) {
      error = 'Choose a time in the future.'
      return
    }
    error = ''
    pickingSnooze = false
    await snooze(until)
  }

  async function harvest() {
    try {
      await TopicService.Harvest(topic.id)
    } catch (e) {
      error = String(e)
    }
  }

  const snoozeOptions = [
    { label: '30 min', at: () => Date.now() + 30 * 60_000 },
    { label: '1 hour', at: () => Date.now() + 60 * 60_000 },
    { label: 'Tomorrow morning', at: () => tomorrowMorning() },
  ]
</script>

<article>
  <header class="drag">
    <Plant {topic} height={72} pot />
    <div class="heading">
      <input
        class="title no-drag"
        type="text"
        bind:value={title}
        onblur={saveTitle}
        onkeydown={(e) => e.key === 'Enter' && (e.currentTarget as HTMLInputElement).blur()}
        aria-label="Title"
        maxlength="200"
        readonly={topic.status !== 'active'}
      />
      <div class="meta">
        {#if claudeStateLabel(topic.claudeState)}
          <span class="chip" class:bud={['done_unread', 'waiting_input'].includes(topic.claudeState)}>{claudeStateLabel(topic.claudeState)}</span>
        {/if}
        {#if topic.minutesReady}<span class="chip bud">minutes ready</span>{/if}
        {#if topic.dormant}
          <span class="chip frost">snoozed until {snoozeLabel(topic.dormantUntil)}</span>
        {/if}
        {#if topic.dueDate}<span class="chip">{dueLabel(topic.dueDate)}</span>{/if}
        <span class="faint">planted {dayOf(topic.createdAt)} · tended {ago(topic.lastUserActivityAt)}</span>
      </div>
    </div>
  </header>

  {#if topic.status === 'active'}
    <div class="fields">
      <label>
        <span>Greenhouse</span>
        <select value={topic.greenhouseId} onchange={(e) => save({ greenhouseId: e.currentTarget.value })}>
          {#each topics.greenhouses as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
        </select>
      </label>
      <label>
        <span>Horizon</span>
        <select value={topic.horizon} onchange={(e) => save({ horizon: e.currentTarget.value })}>
          {#each HORIZONS as h (h.id)}<option value={h.id}>{h.label}</option>{/each}
        </select>
      </label>
      <label>
        <span>Due</span>
        <input type="date" value={topic.dueDate} onchange={(e) => save({ dueDate: e.currentTarget.value })} />
      </label>
      <div class="folder">
        <span>Folder</span>
        {#if topic.folder}
          <code class="mono" title={topic.folder}>{topic.folder}</code>
          <button class="ghost" onclick={() => setFolder('')} title="Use the topic's own scratch folder">Use scratch</button>
        {:else}
          <span class="muted">Scratch folder</span>
        {/if}
        <button onclick={chooseFolder}>Choose…</button>
      </div>
    </div>
    {#if topic.hasSession}
      <p class="faint hint">Changing the folder starts a new Claude session in that folder (sessions are stored per folder).</p>
    {/if}
  {/if}

  <section class="notes">
    <button class="ghost toggle" onclick={() => (showNotes = !showNotes)} aria-expanded={showNotes}>
      {showNotes ? '▾' : '▸'} Notes
    </button>
    {#if showNotes}
      <textarea
        bind:value={notes}
        oninput={onNotesInput}
        onblur={flushNotes}
        placeholder="Markdown notes…"
        readonly={topic.status !== 'active'}
      ></textarea>
    {/if}
  </section>

  <Meetings
    {topic}
    shown={shown?.meeting.id}
    view={shown?.view}
    onshow={(meeting, view) => (shown = shown?.meeting.id === meeting.id && shown.view === view ? undefined : { meeting, view })}
  />
  {#if shown}
    {#key shown}
      {#if shown.view === 'minutes'}
        <Minutes meeting={shown.meeting} {topic} onclose={() => (shown = undefined)} />
      {:else}
        <Transcript meeting={shown.meeting} segment={shown.segment} onclose={() => (shown = undefined)} />
      {/if}
    {/key}
  {:else if topic.status === 'active'}
    <TopicTerminal topicId={topic.id} hasSession={topic.hasSession} />
  {/if}

  {#if topic.status === 'active'}
    <footer>
      <div class="snooze">
        <span class="muted">Let it rest:</span>
        {#each snoozeOptions as o (o.label)}
          <button onclick={() => snooze(o.at())}>{o.label}</button>
        {/each}
        {#if pickingSnooze}
          <input type="datetime-local" bind:value={snoozeDate} aria-label="Snooze until" />
          <button onclick={snoozeUntilDate}>Snooze</button>
          <button class="ghost" onclick={() => (pickingSnooze = false)}>Cancel</button>
        {:else}
          <button onclick={pickSnooze}>Pick a date…</button>
        {/if}
        {#if topic.dormant}<button class="ghost" onclick={() => snooze(0)}>Wake up</button>{/if}
      </div>
      <button class="primary" onclick={harvest}>Harvest</button>
    </footer>
  {:else}
    <footer>
      <span class="muted">Harvested {dayOf(topic.harvestedAt)}. Replant it to work on it again.</span>
      <button onclick={replant}>Replant</button>
    </footer>
  {/if}

  {#if error}<p class="error">{error}</p>{/if}
</article>

<style>
  article { display: flex; flex-direction: column; height: 100%; padding: 0 20px 16px; gap: 12px; }
  header { display: flex; align-items: center; gap: 12px; padding-top: 22px; }
  .heading { flex: 1; min-width: 0; }
  .title {
    width: 100%;
    font-size: 19px;
    font-weight: 600;
    border-color: transparent;
    background: transparent;
    padding: 2px 6px;
    margin-left: -6px;
  }
  .title:hover, .title:focus { border-color: var(--line); background: var(--bg-elev); }
  .meta { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-top: 2px; }
  .fields { display: flex; flex-wrap: wrap; gap: 14px; align-items: center; }
  .fields label, .folder { display: flex; align-items: center; gap: 6px; }
  .fields span:first-child { color: var(--text-soft); }
  .folder code { max-width: 320px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; direction: rtl; }
  .hint { margin: -6px 0 0; font-size: 11px; }
  .notes textarea { width: 100%; min-height: 70px; max-height: 30vh; resize: vertical; margin-top: 4px; font-family: var(--font); }
  .toggle { padding-left: 0; color: var(--text-soft); }
  footer { margin-top: auto; display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
  .snooze { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
  .error { margin: 0; color: var(--sun); }
</style>
