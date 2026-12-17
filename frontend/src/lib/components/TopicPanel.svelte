<!-- One topic: its story on the left, its Claude session on the right. In a
     small window, one or the other. -->
<script lang="ts">
  import { Events } from '@wailsio/runtime'
  import GreenhousePicker from './GreenhousePicker.svelte'
  import TopicFiles from './TopicFiles.svelte'
  import { FilesService, MeetingService, TerminalService, TopicService, type MeetingInfo, type TopicFile, type SearchHit, type TopicPatch, type TopicView } from '../api'
  import { ago, dayLabel, dayOf, dueLabel, dueStatus, horizonLabel, reason } from '../format'
  import { grow } from '../grow'
  import Cuttings from './Cuttings.svelte'
  import Meetings from './Meetings.svelte'
  import Minutes from './Minutes.svelte'
  import NextField from './NextField.svelte'
  import Plant from './Plant.svelte'
  import RecordMeeting from './RecordMeeting.svelte'
  import Transcript from './Transcript.svelte'
  import TopicTerminal from './TopicTerminal.svelte'
  import SessionTabs from './SessionTabs.svelte'
  import { topics } from '../topics.svelte'
  import { terminals } from '../terminals.svelte'
  import { sessions } from '../sessions.svelte'
  import { tick } from 'svelte'

  let {
    topic, found, onreplanted,
  }: { topic: TopicView; found?: SearchHit; onreplanted?: (id: string) => void } = $props()

  let error = $state('')
  /** What a small window shows. */
  let side = $state<'story' | 'claude'>('story')
  let choosingFolder = $state(false)
  let title = $state('')
  let notes = $state('')
  let done = $state<{ next: string; before: string }>()
  let suggestion = $state('')
  let shown = $state<{ meeting: MeetingInfo; view: 'transcript' | 'minutes'; segment?: number }>()
  let editingId = ''
  /** The left side: notes and meetings, or the files. */
  let tab = $state<'notes' | 'files'>('notes')
  let files = $state.raw<TopicFile[]>([])
  let filesOf = ''
  async function loadFiles(id: string) {
    try {
      const list = (await FilesService.List(id)) ?? []
      if (id === topic.id) files = list
    } catch {
      // The tab says nothing new.
    }
  }
  $effect(() => {
    const id = topic.id
    if (id !== filesOf) {
      filesOf = id
      files = []
    }
    void loadFiles(id)
    return Events.On('files:changed', (ev: { data: string }) => {
      if (ev.data === id) void loadFiles(id)
    })
  })
  let notesTimer: ReturnType<typeof setTimeout> | undefined

  // Load the editable copies when switching topics, not on every refresh,
  // so typing is never overwritten.
  $effect.pre(() => {
    if (topic.id !== editingId) {
      flushNotes()
      editingId = topic.id
      title = topic.title
      notes = topic.notes
      side = ['waiting_input', 'done_unread'].includes(topic.claudeState) ? 'claude' : 'story'
      choosingFolder = false
      error = ''
      done = undefined
      suggestion = ''
      shown = undefined
      tab = 'notes'
    }
  })

  // Opens what the search found.
  let id = $derived(topic.id)
  $effect(() => {
    const hit = found
    const topicId = id
    if (!hit) return
    side = 'story'
    tab = 'notes'
    if (hit.in === 'notes') {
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

  /** A new folder means new Claude sessions there (sessions are per folder). */
  async function setFolder(folder: string) {
    choosingFolder = false
    if (folder === topic.folder) return
    const all = sessions.of(topic).map((s) => terminals.get(s.id))
    const wasRunning = all.some((t) => t.running)
    if (!(await save({ folder }))) return
    for (const t of all) if (t.sessionId !== topic.id) await t.folderChanged(false)
    await terminals.get(topic.id).folderChanged(wasRunning)
  }

  // The session shown, and its own state.
  const list = $derived(sessions.of(topic))
  const sessionId = $derived(sessions.shown(topic))
  const session = $derived(list.find((s) => s.id === sessionId) ?? list[0])
  $effect(() => sessions.listed(topic))

  /** Opens one more Claude session, in a tab, and starts it. */
  async function addSession() {
    try {
      const id = await TerminalService.Add(topic.id)
      sessions.added(topic.id, id)
      await tick()
      await terminals.get(id).start()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
  }

  function saveTitle() {
    title = title.replace(/\s+/g, ' ').trim()
    if (title && title !== topic.title) save({ title })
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

  async function plan(next: string) {
    const id = topic.id
    try {
      await TopicService.PlanNext(id, next)
      if (id !== topic.id) return
      error = suggestion = ''
      done = undefined
    } catch (e) {
      error = String(e)
    }
  }

  async function doneForToday() {
    const id = topic.id
    const before = topic.next || topic.horizon
    try {
      const t = await TopicService.DoneForToday(id)
      if (id !== topic.id) return
      error = suggestion = ''
      done = { next: t.next || t.horizon, before }
    } catch (e) {
      error = String(e)
    }
  }

  /** A due date does not say when to start: propose a day, unless there is one. */
  async function setDueDate(dueDate: string) {
    const id = topic.id
    const open = !topic.next && topic.horizon !== 'today'
    suggestion = ''
    if (!(await save({ dueDate })) || !dueDate || !open) return
    try {
      const day = await TopicService.SuggestFirst(id)
      if (id === topic.id) suggestion = day
    } catch (e) {
      error = String(e)
    }
  }

  let active = $derived(topic.status === 'active')
  let why = $derived(reason(topic))
  let late = $derived(['overdue', 'today'].includes(dueStatus(topic.dueDate)))
  let folderName = $derived(topic.folder.split(/[/\\]/).filter(Boolean).pop() ?? '')

  async function harvest() {
    try {
      await TopicService.Harvest(topic.id)
    } catch (e) {
      error = String(e)
    }
  }
</script>

{#snippet tabs()}
  {#if list.length > 1}<SessionTabs {topic} />{/if}
{/snippet}

{#snippet folder()}
  <button class="folder" onclick={() => (choosingFolder = !choosingFolder)} aria-expanded={choosingFolder} title={topic.folder || 'A folder of its own'}>
    {folderName ? `in ${folderName}` : 'in its own folder'}
  </button>
{/snippet}

<article class:alone={!active} class:claude={side === 'claude'}>
  {#if active}
    <div class="sides" role="group" aria-label="Show">
      <button class:on={side === 'story'} aria-pressed={side === 'story'} onclick={() => (side = 'story')}>Topic</button>
      <button class:on={side === 'claude'} aria-pressed={side === 'claude'} onclick={() => (side = 'claude')}>Claude</button>
    </div>
  {/if}

  <div class="story">
    <header>
      <Plant {topic} height={shown ? 64 : 104} pot />
      <div class="heading">
        <textarea
          class="title"
          rows="1"
          bind:value={title}
          use:grow={title}
          onblur={saveTitle}
          onkeydown={(e) => {
            if (e.key !== 'Enter') return
            e.preventDefault()
            e.currentTarget.blur()
          }}
          aria-label="Title"
          maxlength="200"
          readonly={!active}
        ></textarea>
        {#if active}
          {#if why.text}<p class:hot={why.action}>{why.text}</p>{/if}
          <div class="greenhouse"><GreenhousePicker greenhouses={topics.greenhouses} current={topic.greenhouseId} onmove={(id) => save({ greenhouseId: id })} /></div>
        {:else}
          <p>Harvested {dayOf(topic.harvestedAt)}</p>
        {/if}
      </div>
    </header>

    {#if active}
      <section class="dates" aria-label="Dates">
        <div class="when">
          <span>Next</span>
          {#key topic.id}<NextField {topic} onplan={plan} />{/key}
        </div>
        <label>
          <span class:late>{late ? dueLabel(topic.dueDate) : 'Due'}</span>
          <input type="date" aria-label="Due" value={topic.dueDate} onchange={(e) => setDueDate(e.currentTarget.value)} />
        </label>
        {#if done && done.next === (topic.next || topic.horizon)}
          <div class="done">
            <span role="status">Next: {topic.next ? dayLabel(topic.next) : horizonLabel(topic.horizon)}</span>
            <button class="ghost" onclick={() => done && plan(done.before)}>Undo</button>
          </div>
        {:else if topic.horizon === 'today'}
          <button class="primary" onclick={doneForToday} title="Leave it until the next time, which Greenhouse proposes">Done for today</button>
        {/if}
        {#if suggestion}<button onclick={() => plan(suggestion)}>Start on {dayLabel(suggestion)}</button>{/if}
      </section>
    {/if}

    {#if shown}
      {#key shown}
        {#if shown.view === 'minutes'}
          <Minutes meeting={shown.meeting} {topic} onclose={() => (shown = undefined)} />
        {:else}
          <Transcript meeting={shown.meeting} segment={shown.segment} onclose={() => (shown = undefined)} />
        {/if}
      {/key}
    {:else}
      <div class="tabs" role="tablist" aria-label="Topic">
        <button role="tab" aria-selected={tab === 'notes'} onclick={() => (tab = 'notes')}>Notes</button>
        <button role="tab" aria-selected={tab === 'files'} onclick={() => (tab = 'files')}>Files{#if files.length}<span class="count">{files.length}</span>{/if}</button>
      </div>
      {#if tab === 'files'}
        <div class="scroll"><TopicFiles topicId={topic.id} {files} onchange={() => loadFiles(topic.id)} /></div>
      {:else}
      <div class="scroll">
        <Cuttings topicId={topic.id} {active} revision={topic.updatedAt} />
        <section class="notes">
          <textarea
            bind:value={notes}
            use:grow={notes}
            oninput={onNotesInput}
            onblur={flushNotes}
            aria-label="Notes"
            placeholder="What to remember about it. Claude reads it too."
            readonly={!active}
          ></textarea>
        </section>
        <Meetings {topic} onshow={(meeting, view) => (shown = { meeting, view })} />
        <p class="faint">Planted {dayOf(topic.createdAt)}, tended {ago(topic.lastUserActivityAt)}</p>
      </div>
      {/if}
    {/if}

    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <footer>
      {#if active}
        {#key topic.id}<RecordMeeting topicId={topic.id} />{/key}
        <button onclick={harvest} title="It is finished: to the herbarium">Harvest</button>
      {:else}
        <span class="muted">Replant it to work on it again.</span>
        <button class="primary" onclick={replant}>Replant</button>
      {/if}
    </footer>
  </div>

  {#if active}
    <div class="pane">
      <TopicTerminal {sessionId} hasSession={(topic.sessions ?? []).some((s) => s.id === sessionId)} claudeState={session.claudeState} helpers={session.helpers} {folder} {tabs} onadd={addSession} />
      {#if choosingFolder}
        <div class="choose" role="dialog" aria-label="Folder">
          <p>Claude works in {topic.folder ? '' : 'a folder of its own, made for this topic.'}</p>
          {#if topic.folder}<code class="mono">{topic.folder}</code>{/if}
          {#if topic.sessions?.length}<p class="muted">Another folder starts new conversations.</p>{/if}
          <div>
            <button onclick={chooseFolder}>Choose a folder…</button>
            {#if topic.folder}<button onclick={() => setFolder('')}>Use its own folder</button>{/if}
            <button class="ghost" onclick={() => (choosingFolder = false)}>Close</button>
          </div>
        </div>
      {/if}
    </div>
  {/if}
</article>

<style>
  article { height: 100%; display: grid; grid-template-columns: clamp(360px, 40%, 560px) minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); }
  .alone { grid-template-columns: minmax(0, 820px); }
  .sides { display: none; }
  .story { min-width: 0; min-height: 0; display: flex; flex-direction: column; gap: 14px; padding: 52px 20px 14px 24px; }
  header { display: flex; align-items: flex-end; gap: 14px; }
  .heading { flex: 1; min-width: 0; }
  .heading p { margin: 2px 0; color: var(--text-soft); font-size: 15px; }
  .heading .hot { color: var(--bud); }
  .title { display: block; width: calc(100% + 8px); margin-left: -8px; padding: 2px 7px; resize: none; overflow: hidden; border-color: transparent; background: transparent; font-size: 28px; line-height: 1.1; font-weight: 700; letter-spacing: -.02em; }
  .title:not([readonly]):hover, .title:focus { border-color: var(--line); background: var(--bg-elev); }
  .greenhouse { margin-top: 4px; }
  .dates { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 10px; padding: 12px 14px; border-radius: 12px; background: var(--pale); }
  .dates label, .when { display: grid; gap: 4px; justify-items: start; }
  .dates label > span, .when > span { font-size: 13px; color: var(--text-soft); }
  .dates label > .late { color: var(--sun); font-weight: 600; }
  .dates :global(select) { width: 124px; }
  .dates :global(select), .dates label input { height: 32px; }
  .dates > button { margin-left: auto; }
  .done { margin-left: auto; display: flex; align-items: center; gap: 4px; }
  .tabs { display: flex; gap: 4px; margin-bottom: -4px; }
  .tabs button { display: inline-flex; align-items: center; gap: 6px; padding: 4px 12px; border: 0; border-radius: 8px; background: none; color: var(--text-soft); font-weight: 600; font-size: 15px; }
  .tabs button:hover { background: var(--hover); color: var(--text); }
  .tabs [aria-selected='true'] { background: var(--pale); color: var(--text); }
  .count { min-width: 18px; padding: 0 5px; border-radius: 9px; background: var(--leaf-soft); font-size: 12px; line-height: 18px; text-align: center; }
  .scroll { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 18px; margin: 0 -6px; padding: 0 6px; overflow: auto; }
  .scroll > :global(*) { flex: none; }
  .scroll > p { margin: 0; }
  .notes textarea { display: block; width: 100%; min-height: 96px; resize: none; overflow: hidden; padding: 10px 12px; font-family: var(--font); font-size: 15px; line-height: 1.45; }
  footer { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-end; gap: 8px; }
  footer > button, footer :global(.record) { padding: 8px 14px; border-radius: 10px; font-weight: 600; }
  footer :global(.record) { background: var(--leaf); color: var(--on-leaf); }
  .error { margin: 0; color: var(--sun); }

  /* Dark in both appearances. */
  .pane { position: relative; min-width: 0; min-height: 0; display: flex; flex-direction: column; padding-top: 52px; background: var(--pane); color: #eaf3ed; --leaf: #7fd6a0; --on-leaf: #06301b; --sun: #ffc76b; }
  .folder { min-width: 0; padding: 2px 8px; border: 0; background: none; color: var(--tray-soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .folder:hover { background: var(--cell); }
  .choose { position: absolute; z-index: 6; top: 94px; left: 20px; right: 20px; max-width: 460px; padding: 14px; border-radius: 12px; background: var(--bg-elev); color: var(--text); box-shadow: 0 10px 34px #0007; }
  .choose p { margin: 0 0 8px; }
  .choose code { display: block; margin-bottom: 8px; overflow-wrap: anywhere; }
  .choose div { display: flex; flex-wrap: wrap; gap: 6px; }

  @media (max-width: 900px) {
    article, .alone { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); }
    .alone { grid-template-rows: minmax(0, 1fr); }
    .sides { display: flex; justify-self: center; margin: 2px 0 6px; padding: 3px; border-radius: 10px; background: var(--pale); }
    .sides button { padding: 4px 18px; border: 0; border-radius: 8px; background: none; font-weight: 600; }
    .sides .on { background: var(--leaf); color: var(--on-leaf); }
    .story { padding-top: 0; }
    .pane { padding-top: 10px; }
    .choose { top: 52px; }
    article:not(.claude) .pane, .claude .story { display: none; }
  }
</style>
